package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/internal/messenger/email"
	"github.com/knadh/listmonk/internal/testutil/fakesmtp"
	"github.com/knadh/listmonk/models"
	"github.com/knadh/smtppool/v2"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

func sesStatus(err error) int {
	if he, ok := err.(*echo.HTTPError); ok {
		return he.Code
	}
	return 0
}

func httptestReq(method, body string) *http.Request {
	req := httptest.NewRequest(method, "/x", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	return req
}

// LST-108: the SES tenant of a team's campaign mail, with the real queries, core, handlers and
// manager against the disposable Postgres.

// sesEnv is the preflight app with the tenant switch on, team 가 on tenant-a, team 나 on tenant-b and
// a second list that both teams share.
type sesEnv struct {
	*teamsEnv
	shared2 int
}

func newSESEnv(t *testing.T) *sesEnv {
	e := &sesEnv{teamsEnv: newPreflightAppScan(t, false)}
	e.db.MustExec(`UPDATE roles SET axm_ses_tenant = 'tenant-a' WHERE id = $1`, e.team1)
	e.db.MustExec(`UPDATE roles SET axm_ses_tenant = 'tenant-b' WHERE id = $1`, e.team2)
	e.setSwitch(true, "")
	e.get(&e.shared2, `INSERT INTO lists(uuid,name,type,optin,tags) VALUES(gen_random_uuid(),'Shared2','private','single',$1) RETURNING id`, pq.StringArray{"팀:가", "팀:나"})
	// Somebody on every list: a campaign nobody can receive is refused (campaigns.start.zero).
	for _, l := range []int{e.aList, e.bList, e.bothList, e.plainList, e.shared2} {
		e.pfSub("enabled", "", map[int]string{l: "confirmed"})
	}
	return e
}

// setSwitch writes the switch and the default as the database holds them.
func (e *sesEnv) setSwitch(on bool, def string) {
	e.t.Helper()
	v, _ := json.Marshal(def)
	e.db.MustExec(`UPDATE settings SET value = $1::JSONB, updated_at = NOW() WHERE key = 'axm.ses_tenant_enabled'`, fmt.Sprint(on))
	e.db.MustExec(`UPDATE settings SET value = $1::JSONB, updated_at = NOW() WHERE key = 'axm.ses_tenant_default'`, string(v))
}

// draft makes a draft campaign on the lists.
func (e *sesEnv) draft(lists ...int) int {
	e.t.Helper()
	return e.pfCampaign("regular", "draft", lists...)
}

// start starts (or schedules) campaign id as a user.
func (e *sesEnv) start(id int, status string, user int) error {
	e.t.Helper()
	if status == models.CampaignStatusScheduled {
		e.db.MustExec(`UPDATE campaigns SET send_at = NOW() + INTERVAL '1 day' WHERE id = $1`, id)
	}
	_, err := e.core.UpdateCampaignStatusBy(id, status, "", "", false, user)
	return err
}

type sesRec struct {
	Team   *int    `db:"team_role_id"`
	Tenant *string `db:"tenant"`
	Source string  `db:"tenant_source"`
}

func (e *sesEnv) record(id int) (sesRec, bool) {
	e.t.Helper()
	var r []sesRec
	if err := e.db.Select(&r, `SELECT team_role_id, tenant, tenant_source FROM axm_campaign_ses_tenants WHERE campaign_id = $1`, id); err != nil {
		e.t.Fatal(err)
	}
	if len(r) == 0 {
		return sesRec{}, false
	}
	return r[0], true
}

func str(s string) *string { return &s }

func (e *sesEnv) tenantFor(id, user int) core.SESTenantInfo {
	e.t.Helper()
	info, err := e.core.SESTenantFor(id, user)
	if err != nil {
		e.t.Fatal(err)
	}
	return info
}

// The mail of a campaign goes out with the tenant of whoever starts it, not of the lists: two
// campaigns on the very same lists, started by two teams, get two tenants (R1).
func TestSESTenantIsTheStartersTeam(t *testing.T) {
	e := newSESEnv(t)
	c1, c2 := e.draft(e.bothList, e.shared2), e.draft(e.bothList, e.shared2)
	if err := e.start(c1, models.CampaignStatusRunning, e.ub); err != nil {
		t.Fatal(err)
	}
	if err := e.start(c2, models.CampaignStatusRunning, e.ua); err != nil {
		t.Fatal(err)
	}
	r1, _ := e.record(c1)
	r2, _ := e.record(c2)
	if r1.Tenant == nil || *r1.Tenant != "tenant-b" || r1.Source != core.SESTenantTeam || r1.Team == nil || *r1.Team != e.team2 {
		t.Fatalf("c1 (team 나 starts): %+v", r1)
	}
	if r2.Tenant == nil || *r2.Tenant != "tenant-a" || r2.Team == nil || *r2.Team != e.team1 {
		t.Fatalf("c2 (team 가 starts): %+v", r2)
	}
	// What the sender reads for them.
	got, err := e.core.NextSESTenants([]int{c1, c2})
	if err != nil || got[c1] != "tenant-b" || got[c2] != "tenant-a" {
		t.Fatalf("the sender reads %v %v", got, err)
	}
	// A running campaign shows what it was confirmed with.
	if info := e.tenantFor(c1, e.ua); info.Name != "tenant-b" || info.Source != core.SESTenantTeam {
		t.Fatalf("running: %+v", info)
	}
}

// Someone with no team (Super Admin, manage_all) sends with the default, and with none when there
// is no default, whatever the lists are (R2). A team with no tenant of its own uses the default.
func TestSESTenantNoTeamAndEmptyTeam(t *testing.T) {
	e := newSESEnv(t)
	onlyA := e.draft(e.aList)
	mixed := e.draft(e.aList, e.plainList, e.bList)

	if info := e.tenantFor(onlyA, e.superAdmin); info.Name != "" || info.Source != core.SESTenantNone {
		t.Fatalf("no default, super admin, lists of team 가 only: %+v", info)
	}
	e.setSwitch(true, "default-t")
	if info := e.tenantFor(onlyA, e.superAdmin); info.Name != "default-t" || info.Source != core.SESTenantDefaultNoTeam {
		t.Fatalf("super admin: %+v", info)
	}
	if info := e.tenantFor(mixed, e.admin); info.Name != "default-t" || info.Source != core.SESTenantDefaultNoTeam {
		t.Fatalf("manage_all user, mixed lists: %+v", info)
	}
	e.db.MustExec(`UPDATE roles SET axm_ses_tenant = NULL WHERE id = $1`, e.team2)
	if info := e.tenantFor(onlyA, e.ub); info.Name != "default-t" || info.Source != core.SESTenantDefaultEmptyTeam || info.TeamName != "나" {
		t.Fatalf("team without tenant: %+v", info)
	}
	if err := e.start(mixed, models.CampaignStatusRunning, e.admin); err != nil {
		t.Fatal(err)
	}
	if r, ok := e.record(mixed); !ok || r.Team != nil || r.Tenant == nil || *r.Tenant != "default-t" {
		t.Fatalf("record %+v", r)
	}
	// Off: nothing, whoever starts.
	e.setSwitch(false, "default-t")
	if info := e.tenantFor(onlyA, e.ua); info.Name != "" || info.Source != core.SESTenantOff {
		t.Fatalf("off: %+v", info)
	}
}

// The tenant is recorded when the campaign is started, and what is recorded is what the sender
// uses: a change of the team's tenant afterwards does not move a running or scheduled campaign, a
// restart (resume) settles it again, and a status change that starts nothing records nothing (R3, R6).
func TestSESTenantConfirmedIsWhatIsSent(t *testing.T) {
	e := newSESEnv(t)
	id := e.draft(e.aList)
	if got := e.tenantFor(id, e.ua).Name; got != "tenant-a" {
		t.Fatal(got)
	}
	e.db.MustExec(`UPDATE roles SET axm_ses_tenant = 'tenant-z' WHERE id = $1`, e.team1)
	if err := e.start(id, models.CampaignStatusScheduled, e.ua); err != nil {
		t.Fatal(err)
	}
	// The team's tenant changes after the start: the scheduled campaign keeps its own.
	e.db.MustExec(`UPDATE roles SET axm_ses_tenant = 'tenant-y' WHERE id = $1`, e.team1)
	got, _ := e.core.NextSESTenants([]int{id})
	if got[id] != "tenant-z" {
		t.Fatalf("snapshot %v", got)
	}
	// The campaign is read by the rule too: a scheduled one answers with its snapshot.
	if info := e.tenantFor(id, e.ua); info.Name != "tenant-z" {
		t.Fatalf("rule for a scheduled campaign: %+v", info)
	}
	// A status check that is not a start records nothing.
	other := e.draft(e.aList)
	if _, err := e.core.UpdateCampaignStatusBy(other, models.CampaignStatusDraft, "", "", false, e.ua); err == nil {
		t.Fatal("draft to draft")
	}
	if _, ok := e.record(other); ok {
		t.Fatal("recorded without a start")
	}
}

// A paused campaign with no record (started before the feature) is confirmed and resumed by the
// user who resumes it; one with a record keeps the team it was started with (R4, R5).
func TestSESTenantPausedAndDraftAgain(t *testing.T) {
	e := newSESEnv(t)
	old := e.draft(e.aList)
	e.db.MustExec(`UPDATE campaigns SET status = 'paused' WHERE id = $1`, old)
	info := e.tenantFor(old, e.ua)
	if info.Name != "tenant-a" || info.Source != core.SESTenantTeam {
		t.Fatalf("paused without a record: %+v", info)
	}
	if err := e.start(old, models.CampaignStatusRunning, e.ua); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.record(old); r.Team == nil || *r.Team != e.team1 {
		t.Fatalf("%+v", r)
	}
	// Pause it again; the other team's user resumes it with the tenant it was started with.
	e.db.MustExec(`UPDATE campaigns SET status = 'paused' WHERE id = $1`, old)
	if got := e.tenantFor(old, e.ub); got.Name != "tenant-a" {
		t.Fatalf("a record keeps its team: %+v", got)
	}
	if err := e.start(old, models.CampaignStatusRunning, e.ub); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.record(old); r.Team == nil || *r.Team != e.team1 {
		t.Fatalf("the team changed on resume: %+v", r)
	}

	// Scheduled by 가, taken back to draft: a draft reads no record, 나 starts it with its own.
	id := e.draft(e.aList)
	if err := e.start(id, models.CampaignStatusScheduled, e.ua); err != nil {
		t.Fatal(err)
	}
	if _, err := e.core.UpdateCampaignStatusBy(id, models.CampaignStatusDraft, "", "", false, e.ua); err != nil {
		t.Fatal(err)
	}
	if got := e.tenantFor(id, e.ub); got.Name != "tenant-b" {
		t.Fatalf("a draft: %+v", got)
	}
	if err := e.start(id, models.CampaignStatusRunning, e.ub); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.record(id); r.Team == nil || *r.Team != e.team2 || *r.Tenant != "tenant-b" {
		t.Fatalf("%+v", r)
	}
}

// The status change through the HTTP handler, for the SMTP messenger and a named one, a draft and a
// paused campaign with and without a record (R7). A campaign that does not go by SMTP has no tenant.
// The test send uses the same rule (R8).
func TestSESTenantStatusHandlers(t *testing.T) {
	e := newSESEnv(t)
	ua := e.as(e.ua)
	for _, tc := range []struct {
		name, messenger, status string
		record                  bool
		want                    string
	}{
		{"draft", "email", "draft", false, "tenant-a"},
		{"named", "email-main", "draft", false, "tenant-a"},
		{"paused no record", "email", "paused", false, "tenant-a"},
		{"paused with record", "email-main", "paused", true, "tenant-b"},
		{"postback", "webhook", "draft", false, ""},
	} {
		id := e.draft(e.aList)
		e.db.MustExec(`UPDATE campaigns SET messenger = $2, status = $3::campaign_status WHERE id = $1`, id, tc.messenger, tc.status)
		if tc.record {
			e.db.MustExec(`INSERT INTO axm_campaign_ses_tenants (campaign_id, team_role_id, tenant, tenant_source) VALUES ($1, $2, 'tenant-b', 'team')`, id, e.team2)
		}
		// What the sender would settle, read before the start by the rule everyone uses.
		if got := e.tenantFor(id, e.ua); got.Name != tc.want {
			t.Fatalf("%s: the rule says %+v", tc.name, got)
		}
		code, _ := e.call(e.a.UpdateCampaignStatus, ua, http.MethodPut, fmt.Sprintf("/api/campaigns/%d/status", id), fmt.Sprint(id), `{"status":"running"}`)
		if code != http.StatusOK {
			t.Fatalf("%s: the start answered %d", tc.name, code)
		}
		if tc.want == "" {
			if r, ok := e.record(id); ok && r.Tenant != nil {
				t.Fatalf("%s: a tenant was recorded: %+v", tc.name, r)
			}
			continue
		}
		if r, ok := e.record(id); !ok || strDeref(r.Tenant) != tc.want {
			t.Fatalf("%s: the record is %+v %v", tc.name, r, ok)
		}
	}
}

// One rule: what the status change records is what the rule says before it, for every state
// (R8, P1), and the audit row of the start carries the same name and source.
func TestSESTenantOneRuleEverywhere(t *testing.T) {
	e := newSESEnv(t)
	for _, st := range []string{"draft", "paused"} {
		id := e.draft(e.bList)
		e.db.MustExec(`UPDATE campaigns SET status = $2::campaign_status WHERE id = $1`, id, st)
		info := e.tenantFor(id, e.ub)
		if err := e.start(id, models.CampaignStatusRunning, e.ub); err != nil {
			t.Fatalf("%s: %v", st, err)
		}
		if r, _ := e.record(id); strDeref(r.Tenant) != info.Name || r.Source != info.Source {
			t.Fatalf("%s: recorded %+v, rule %+v", st, r, info)
		}
	}
	// With the switch on and no tenant that applies, the mail goes out for the account and the
	// record says why (the only place a person can see it).
	e.setSwitch(true, "")
	e.db.MustExec(`UPDATE roles SET axm_ses_tenant = NULL WHERE id = $1`, e.team1)
	none := e.draft(e.aList)
	if err := e.start(none, models.CampaignStatusRunning, e.ua); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.record(none); r.Tenant != nil || r.Source != core.SESTenantNone {
		t.Fatalf("no tenant: %+v", r)
	}
}

// Teams hold a tenant name: saved, kept when the team is renamed or saved without it, taken off
// with an empty one, and refused when it cannot be an SES tenant (T1).
func TestTeamSESTenant(t *testing.T) {
	e := newTeamsEnv(t)
	tn := func(s string) *string { return &s }
	team, err := e.core.UpdateTeamTenant(e.team1, "가", e.memberRole, false, tn(" tenant-a "))
	if err != nil || team.SESTenant == nil || *team.SESTenant != "tenant-a" {
		t.Fatalf("%+v %v", team, err)
	}
	team, err = e.core.UpdateTeamTenant(e.team1, "새 이름", e.memberRole, false, nil)
	if err != nil || team.SESTenant == nil || *team.SESTenant != "tenant-a" || team.Name != "새 이름" {
		t.Fatalf("a rename keeps the tenant: %+v %v", team, err)
	}
	for _, bad := range []string{strings.Repeat("a", 65), "a b", "a.b", "가나", "a\nb", "a:b"} {
		if _, err := e.core.UpdateTeamTenant(e.team1, "새 이름", e.memberRole, false, tn(bad)); sesStatus(err) != http.StatusBadRequest {
			t.Errorf("%q was accepted: %v", bad, err)
		}
	}
	team, err = e.core.UpdateTeamTenant(e.team1, "새 이름", e.memberRole, false, tn(strings.Repeat("a", 64)))
	if err != nil || team.SESTenant == nil || len(*team.SESTenant) != 64 {
		t.Fatalf("64 characters: %v", err)
	}
	team, err = e.core.UpdateTeamTenant(e.team1, "새 이름", e.memberRole, false, tn(" "))
	if err != nil || team.SESTenant != nil {
		t.Fatalf("an empty name takes it off: %+v %v", team, err)
	}
	made, err := e.core.CreateTeamTenant("다", 0, tn("T_3-x"))
	if err != nil || made.SESTenant == nil || *made.SESTenant != "T_3-x" {
		t.Fatalf("%+v %v", made, err)
	}
}

// Campaign headers: the SES headers and anything that is not a header are refused by the API; a
// stored one stops the start (H1). The SMTP server may not set the tenant either.
func TestCampaignHeadersRefused(t *testing.T) {
	e := newSESEnv(t)
	for name, h := range map[string]map[string]string{
		"tenant": {"X-SES-TENANT": "tenant-b"}, "lower": {"x-ses-configuration-set": "evil"},
		"space": {"X-SES-TENANT ": "x"}, "crlf name": {"X-A: 1\r\nX-B": "x"}, "crlf value": {"X-A": "x\r\nX-B: 1"},
	} {
		if badCampaignHeader([]map[string]string{h}) == "" {
			t.Errorf("%s: %v was accepted", name, h)
		}
	}
	for _, h := range []map[string]string{{"X-Mailer": "x"}, {"X-A": "{{ .Subscriber.Name }}"}, {"List-ID": "a <b.test>"}} {
		if name := badCampaignHeader([]map[string]string{h}); name != "" {
			t.Errorf("%v was refused", h)
		}
	}
	if !badServerHeaders([]map[string]string{{"x-ses-tenant": "x"}}) || badServerHeaders([]map[string]string{{"X-SES-CONFIGURATION-SET": "x"}}) {
		t.Error("server headers")
	}
	// A stored header stops the start.
	id := e.draft(e.aList)
	e.db.MustExec(`UPDATE campaigns SET headers = '[{"X-SES-TENANT":"tenant-b"}]'::JSONB WHERE id = $1`, id)
	code, _ := e.call(e.a.UpdateCampaignStatus, e.as(e.ua), http.MethodPut, "/x", fmt.Sprint(id), `{"status":"running"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("start with a tenant header: %d", code)
	}
	if _, ok := e.record(id); ok {
		t.Fatal("recorded")
	}
}

// The general settings form cannot write the switch or the default; the keyed API refuses them;
// the dedicated update has revisions and the off needs none (S1, S2).
func TestSESTenantSettingsOwnAPI(t *testing.T) {
	e := newSESEnv(t)
	e.setSwitch(false, "")
	// A full save of the general settings leaves them alone.
	set, err := e.core.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.core.UpdateSettings(set); err != nil {
		t.Fatal(err)
	}
	var on string
	e.get(&on, `SELECT value::TEXT FROM settings WHERE key = 'axm.ses_tenant_enabled'`)
	if on != "false" {
		t.Fatal(on)
	}
	b, _ := json.Marshal(map[string]any{"axm.ses_tenant_enabled": true})
	e.db.MustExec(`UPDATE settings AS s SET value = c.value FROM (SELECT * FROM JSONB_EACH($1::JSONB)) AS c(key, value) WHERE s.key = c.key AND s.key LIKE 'app.%'`, string(b))
	e.get(&on, `SELECT value::TEXT FROM settings WHERE key = 'axm.ses_tenant_enabled'`)
	if on != "false" {
		t.Fatal(on)
	}
	// The keyed API refuses both.
	for _, k := range []string{"axm.ses_tenant_enabled", "axm.ses_tenant_default"} {
		rec, he := (&testSendEnv{teamsEnv: e.teamsEnv}).do(e.a.UpdateSettingsByKey, e.as(e.superAdmin), httptestReq("PUT", "true"), 0, map[string]string{"key": k})
		_ = rec
		if he == nil || he.Code != http.StatusBadRequest {
			t.Fatalf("%s: %v", k, he)
		}
	}

	cur, err := e.core.GetSESTenantSettings()
	if err != nil || cur.Enabled || cur.Revision == "" {
		t.Fatalf("%+v %v", cur, err)
	}
	// Turning on needs the revision that was read.
	if _, err := e.core.UpdateSESTenantSettings(true, str("dflt"), "2000-01-01T00:00:00.000000Z"); sesStatus(err) != http.StatusConflict {
		t.Fatalf("an old revision: %v", err)
	}
	on1, err := e.core.UpdateSESTenantSettings(true, str("dflt"), cur.Revision)
	if err != nil || !on1.Enabled || on1.Default != "dflt" {
		t.Fatalf("%+v %v", on1, err)
	}
	// A default that cannot be a tenant is refused.
	if _, err := e.core.UpdateSESTenantSettings(true, str("a b"), on1.Revision); sesStatus(err) != http.StatusBadRequest {
		t.Fatalf("%v", err)
	}
	// Off with an old revision and no default works, and leaves the default.
	off, err := e.core.UpdateSESTenantSettings(false, nil, "2000-01-01T00:00:00.000000Z")
	if err != nil || off.Enabled || off.Default != "dflt" {
		t.Fatalf("%+v %v", off, err)
	}
	// Changing the default needs the revision.
	if _, err := e.core.UpdateSESTenantSettings(false, str("other"), cur.Revision); sesStatus(err) != http.StatusConflict {
		t.Fatalf("%v", err)
	}
}

// tenantMessenger keeps the tenant each message was handed over with, and can hold the worker.
type tenantMessenger struct {
	mu    sync.Mutex
	got   []string
	allow chan struct{}
	seen  chan struct{}
}

func (g *tenantMessenger) Name() string { return "email" }
func (g *tenantMessenger) Flush() error { return nil }
func (g *tenantMessenger) Close() error { return nil }
func (g *tenantMessenger) Push(m models.Message) error {
	g.mu.Lock()
	g.got = append(g.got, m.AxmSESTenant)
	n := len(g.got)
	g.mu.Unlock()
	if g.seen != nil && n == 1 {
		close(g.seen)
	}
	if g.allow != nil {
		<-g.allow
	}
	return nil
}
func (g *tenantMessenger) tenants() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.got...)
}

func sesManager(e *sesEnv, msgr manager.Messenger, scan bool) *manager.Manager {
	m := e.startManagerWith(e.store, msgr, io.Discard, func(c *manager.Config) {
		c.ScanCampaigns = scan
		c.Concurrency = 1
	})
	e.t.Cleanup(m.Close)
	return m
}

// Messages that wait in the queue while the switch is turned off go out without the tenant: the
// switch is read when the worker hands a message over (Q1). Before it, they carry it.
func TestSESTenantSwitchOffReachesQueuedMessages(t *testing.T) {
	e := newSESEnv(t)
	for i := 0; i < 6; i++ {
		e.pfSub("enabled", "", map[int]string{e.aList: "confirmed"})
	}
	id := e.draft(e.aList)
	if err := e.start(id, models.CampaignStatusRunning, e.ua); err != nil {
		t.Fatal(err)
	}
	msgr := &tenantMessenger{allow: make(chan struct{}), seen: make(chan struct{})}
	sesManager(e, msgr, true)
	select {
	case <-msgr.seen:
	case <-time.After(10 * time.Second):
		t.Fatal("no message")
	}
	// The worker holds the first message; the rest wait. Turn the switch off from another "instance".
	// The off has succeeded: the very next message handed over is already without the tenant.
	e.setSwitch(false, "")
	close(msgr.allow)
	waitFor(t, "all messages", func() bool { return len(msgr.tenants()) >= 6 })
	got := msgr.tenants()
	if got[0] != "tenant-a" {
		t.Fatalf("the first went out with the switch on: %q", got)
	}
	for i, tn := range got[1:] {
		if tn != "" {
			t.Fatalf("message %d went out with %q after the switch was off: %q", i+2, tn, got)
		}
	}
}

// The switch is read from the database for every message that is handed over: the first hand-over
// after an off (set by another instance) has no tenant, with no wait in between, and a switch that
// cannot be read counts as off and comes back when it can be read (S3, S4).
func TestSESTenantSwitchIsReadAtHandOver(t *testing.T) {
	e := newSESEnv(t)
	flaky := &flakyStore{store: e.store}
	m := e.startManagerWith(flaky, &tenantMessenger{}, io.Discard, func(c *manager.Config) {
		c.ScanCampaigns = false
	})
	defer m.Close()
	camp := &models.Campaign{AxmSESTenant: "tenant-a"}
	if got := m.SESTenantAttached(camp); got != "tenant-a" {
		t.Fatalf("on: %q", got)
	}
	// The database cannot be read: off.
	flaky.fail.Store(true)
	if got := m.SESTenantAttached(camp); got != "" {
		t.Fatalf("unreadable: %q", got)
	}
	flaky.fail.Store(false)
	if got := m.SESTenantAttached(camp); got != "tenant-a" {
		t.Fatalf("readable again: %q", got)
	}
	// Another instance turns it off in the database: the very next hand-over has none.
	e.setSwitch(false, "")
	if got := m.SESTenantAttached(camp); got != "" {
		t.Fatalf("off, the next hand-over: %q", got)
	}
	// A campaign with no confirmed tenant never has one.
	e.setSwitch(true, "")
	if got := m.SESTenantAttached(&models.Campaign{}); got != "" {
		t.Fatalf("no snapshot: %q", got)
	}
}

// A test message that waits in the queue (the test send pushes a campaign message with the tenant
// the rule gave) goes out without it when the switch was turned off while it waited (Q2).
func TestSESTenantQueuedTestMessages(t *testing.T) {
	e := newSESEnv(t)
	id := e.draft(e.aList)
	e.db.MustExec(`UPDATE campaigns SET content_type = 'html', body = '<p>Hi</p>' WHERE id = $1`, id)
	msgr := &tenantMessenger{allow: make(chan struct{}), seen: make(chan struct{})}
	m := sesManager(e, msgr, false)
	camp, err := e.core.GetCampaignForPreview(id, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, err := e.core.SESTenantFor(id, e.ua)
	if err != nil || info.Name != "tenant-a" {
		t.Fatalf("%+v %v", info, err)
	}
	camp.AxmSESTenant = info.Name
	camp.Messenger = "email"
	if err := camp.CompileTemplate(m.TemplateFuncs(&camp)); err != nil {
		t.Fatal(err)
	}
	push := func(n int) {
		sub := models.Subscriber{Base: models.Base{ID: n}, UUID: "11111111-1111-1111-1111-11111111111" + fmt.Sprint(n), Email: fmt.Sprintf("q%d@example.invalid", n), Name: "Q"}
		msg, err := m.NewCampaignMessage(&camp, sub)
		if err != nil {
			t.Fatal(err)
		}
		if err := m.PushCampaignMessage(msg); err != nil {
			t.Fatal(err)
		}
	}
	for n := 1; n <= 4; n++ {
		push(n)
	}
	select {
	case <-msgr.seen:
	case <-time.After(10 * time.Second):
		t.Fatal("no message")
	}
	// The worker holds message 1 (handed over with the tenant); 2-4 wait in the queue.
	e.setSwitch(false, "")
	close(msgr.allow)
	waitFor(t, "all messages", func() bool { return len(msgr.tenants()) >= 4 })
	got := msgr.tenants()
	if got[0] != "tenant-a" {
		t.Fatalf("the first: %q", got)
	}
	for _, tn := range got[1:] {
		if tn != "" {
			t.Fatalf("a queued test message went out with %q after the off: %q", tn, got)
		}
	}
}

// The switch is off when a campaign is started: the sender's team is still recorded, so that a campaign
// that is paused and resumed after the switch was turned on goes out with that team's tenant, not the
// default (R9).
func TestSESTenantStartedWhileOffKeepsItsTeam(t *testing.T) {
	e := newSESEnv(t)
	e.setSwitch(false, "")
	e.db.MustExec(`UPDATE settings SET value = '"review-default"'::JSONB WHERE key = 'axm.ses_tenant_default'`)
	id := e.draft(e.aList)
	if err := e.start(id, models.CampaignStatusScheduled, e.ua); err != nil {
		t.Fatal(err)
	}
	r, ok := e.record(id)
	if !ok || r.Team == nil || *r.Team != e.team1 || r.Tenant != nil || r.Source != core.SESTenantOff {
		t.Fatalf("started while off: %+v %v", r, ok)
	}
	if got, _ := e.core.NextSESTenants([]int{id}); got[id] != "" {
		t.Fatalf("a snapshot with the switch off: %v", got)
	}
	// Paused, the switch is turned on, and the same member resumes it: team 가's tenant.
	e.db.MustExec(`UPDATE campaigns SET status = 'paused' WHERE id = $1`, id)
	e.setSwitch(true, "review-default")
	if err := e.start(id, models.CampaignStatusRunning, e.ua); err != nil {
		t.Fatal(err)
	}
	r, _ = e.record(id)
	if r.Tenant == nil || *r.Tenant != "tenant-a" || r.Source != core.SESTenantTeam || r.Team == nil || *r.Team != e.team1 {
		t.Fatalf("resumed after the switch was turned on: %+v", r)
	}
	// Somebody else resuming it keeps the recorded team too.
	id2 := e.draft(e.aList)
	e.setSwitch(false, "review-default")
	if err := e.start(id2, models.CampaignStatusRunning, e.ua); err != nil {
		t.Fatal(err)
	}
	e.db.MustExec(`UPDATE campaigns SET status = 'paused' WHERE id = $1`, id2)
	e.setSwitch(true, "review-default")
	if err := e.start(id2, models.CampaignStatusRunning, e.admin); err != nil {
		t.Fatal(err)
	}
	if r, _ = e.record(id2); r.Tenant == nil || *r.Tenant != "tenant-a" {
		t.Fatalf("resumed by another user: %+v", r)
	}
}

// A test send whose request names SMTP for a draft saved for another messenger gets the tenant by the
// messenger of the request (R10); the stored one decides when the request names none.
func TestSESTenantTestSendMessengerOfTheRequest(t *testing.T) {
	e := newSESEnv(t)
	id := e.draft(e.aList)
	e.db.MustExec(`UPDATE campaigns SET messenger = 'webhook' WHERE id = $1`, id)
	if info, err := e.core.SESTenantFor(id, e.ua); err != nil || info.Source != core.SESTenantNotEmail || info.Name != "" {
		t.Fatalf("stored postback: %+v %v", info, err)
	}
	if info, err := e.core.SESTenantForMessenger(id, e.ua, "email"); err != nil || info.Name != "tenant-a" || info.Source != core.SESTenantTeam {
		t.Fatalf("request names SMTP: %+v %v", info, err)
	}
	if info, err := e.core.SESTenantForMessenger(id, e.ua, "email-main"); err != nil || info.Name != "tenant-a" {
		t.Fatalf("request names a named SMTP: %+v %v", info, err)
	}
	e.db.MustExec(`UPDATE campaigns SET messenger = 'email' WHERE id = $1`, id)
	if info, err := e.core.SESTenantForMessenger(id, e.ua, "webhook"); err != nil || info.Source != core.SESTenantNotEmail {
		t.Fatalf("request names postback: %+v %v", info, err)
	}
}

// The keyed settings API refuses a server header that sets the tenant, as the full save does (H2), and
// the dedicated API takes no body that does not name the switch (S5).
func TestSESTenantSettingsEdges(t *testing.T) {
	e := newSESEnv(t)
	te := &testSendEnv{teamsEnv: e.teamsEnv}
	for _, body := range []string{
		`[{"name":"x","email_headers":[{"X-SES-TENANT":"server-test"}]}]`,
		`[{"name":"x","email_headers":[{"x-ses-tenant ":"server-test"}]}]`,
	} {
		_, he := te.do(e.a.UpdateSettingsByKey, e.as(e.superAdmin), httptestReq("PUT", body), 0, map[string]string{"key": "smtp"})
		if he == nil || he.Code != http.StatusBadRequest {
			t.Fatalf("keyed smtp %s: %v", body, he)
		}
	}
	// An empty object or a body without the switch changes nothing.
	for _, body := range []string{`{}`, `{"default":"x"}`, `{"revision":"r"}`} {
		e.setSwitch(true, "keep")
		_, he := te.do(e.a.UpdateSESTenantSettings, e.as(e.superAdmin), httptestReq("PUT", body), 0, nil)
		if he == nil || he.Code != http.StatusBadRequest {
			t.Fatalf("body %s: %v", body, he)
		}
		cur, err := e.core.GetSESTenantSettings()
		if err != nil || !cur.Enabled || cur.Default != "keep" {
			t.Fatalf("body %s changed the settings: %+v %v", body, cur, err)
		}
	}
}

// flakyStore fails the switch reading on demand.
type flakyStore struct {
	*store
	fail atomic.Bool
}

func (f *flakyStore) SESTenantEnabled() (bool, error) {
	if f.fail.Load() {
		return false, fmt.Errorf("the database cannot be read")
	}
	return f.store.SESTenantEnabled()
}

// From the manager to the SMTP wire (X1): a campaign whose stored headers name another tenant and
// another configuration set, started by team 가, goes out with tenant-a once and the server's
// configuration set; with the switch off the next campaign has no tenant header at all.
func TestSESTenantEndToEndSMTP(t *testing.T) {
	e := newSESEnv(t)
	fake := fakesmtp.New(t)
	emailer, err := email.New("email", email.Server{
		Name: "fake", TLSType: "none", AuthProtocol: "none",
		EmailHeaders: map[string]string{"X-SES-CONFIGURATION-SET": "newsletter", "X-SES-TENANT": "server-x"},
		Opt:          smtppool.Opt{Host: fake.Host, Port: fake.Port, MaxConns: 2, IdleTimeout: time.Second, PoolWaitTimeout: 5 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer emailer.Close()
	for i := 0; i < 3; i++ {
		e.pfSub("enabled", "", map[int]string{e.aList: "confirmed"})
	}
	m := e.startManagerWith(e.store, emailer, io.Discard, nil)
	defer m.Close()

	id := e.draft(e.aList)
	// Headers that the API refuses, put in by SQL.
	e.db.MustExec(`UPDATE campaigns SET headers = '[{"X-SES-TENANT":"tenant-b"},{"x-ses-configuration-set":"evil"}]'::JSONB WHERE id = $1`, id)
	// The API would refuse this start; the core does not look at headers, so go through it.
	if err := e.start(id, models.CampaignStatusRunning, e.ua); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "3 mails", func() bool { return len(fake.Mails()) >= 3 })
	for _, raw := range fake.Mails() {
		var lines []string
		for _, l := range strings.Split(raw, "\n") {
			if strings.HasPrefix(strings.ToLower(l), "x-ses-tenant:") {
				lines = append(lines, strings.TrimSpace(l))
			}
		}
		if len(lines) != 1 || !strings.HasSuffix(lines[0], ": tenant-a") {
			t.Fatalf("tenant lines %q\n%s", lines, raw)
		}
		cs := 0
		for _, l := range strings.Split(raw, "\n") {
			if strings.HasPrefix(strings.ToLower(l), "x-ses-configuration-set:") {
				cs++
				if !strings.Contains(l, "newsletter") {
					t.Fatalf("configuration set: %s", l)
				}
			}
		}
		if cs != 1 {
			t.Fatalf("configuration set lines: %d\n%s", cs, raw)
		}
	}

	// Off: the next campaign carries no tenant, and the server's tenant header is gone too.
	e.setSwitch(false, "")
	fake.Reset()
	id2 := e.draft(e.aList)
	if err := e.start(id2, models.CampaignStatusRunning, e.ua); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "3 more mails", func() bool { return len(fake.Mails()) >= 3 })
	for _, raw := range fake.Mails() {
		if strings.Contains(strings.ToLower(raw), "x-ses-tenant:") {
			t.Fatalf("a tenant header with the switch off:\n%s", raw)
		}
	}
}

// A campaign scheduled for a postback messenger and then saved for SMTP gets its tenant: the snapshot is
// settled again by the save, with the team of whoever scheduled it (LST-108 review 3).
func TestSESTenantScheduledMessengerChange(t *testing.T) {
	e := newSESEnv(t)
	id := e.draft(e.aList)
	e.db.MustExec(`UPDATE campaigns SET messenger = 'webhook' WHERE id = $1`, id)
	if err := e.start(id, models.CampaignStatusScheduled, e.ua); err != nil {
		t.Fatal(err)
	}
	r, ok := e.record(id)
	if !ok || r.Source != core.SESTenantNotEmail || r.Team == nil || *r.Team != e.team1 {
		t.Fatalf("scheduled for a webhook keeps the team: %+v %v", r, ok)
	}
	// Saved for SMTP (the save is by another member of the same team's admin: the team stays).
	var o models.Campaign
	o.Name, o.Subject, o.FromEmail, o.Body, o.ContentType, o.Messenger = "N", "S", "Team <team@crevasse.ai>", "<p>x</p>", "richtext", "email"
	o.SendAt.Valid, o.SendAt.Time = true, time.Now().Add(time.Hour)
	o.ArchiveMeta = json.RawMessage("{}")
	o.Headers, o.Attribs = models.Headers{}, models.JSON{}
	if _, err := e.core.UpdateScheduledCampaignBy(context.Background(), id, o, []int{e.aList}, nil, e.admin, nil, models.TagsInput{}); err != nil {
		t.Fatal(err)
	}
	r, _ = e.record(id)
	if r.Tenant == nil || *r.Tenant != "tenant-a" || r.Source != core.SESTenantTeam || r.Team == nil || *r.Team != e.team1 {
		t.Fatalf("after the save for SMTP: %+v", r)
	}
	if got, _ := e.core.NextSESTenants([]int{id}); got[id] != "tenant-a" {
		t.Fatalf("the sender's snapshot: %v", got)
	}
	// And back to a postback messenger.
	o.Messenger = "webhook"
	if _, err := e.core.UpdateScheduledCampaignBy(context.Background(), id, o, []int{e.aList}, nil, e.ua, nil, models.TagsInput{}); err != nil {
		t.Fatal(err)
	}
	// The snapshot is not touched (only the SMTP messenger ever reads it).
	if got, _ := e.core.NextSESTenants([]int{id}); got[id] != "tenant-a" {
		t.Fatalf("webhook: %v", got)
	}
}

// Saving a scheduled SMTP campaign (a title, by another team's user, with the switch off for a moment)
// leaves the tenant confirmed when it was scheduled as it is (LST-108 review 4).
func TestSESTenantScheduledSaveKeepsTheConfirmedTenant(t *testing.T) {
	e := newSESEnv(t)
	e.setSwitch(true, "review-default")
	id := e.draft(e.aList)
	if err := e.start(id, models.CampaignStatusScheduled, e.admin); err != nil {
		t.Fatal(err)
	}
	before, _ := e.record(id)
	if before.Tenant == nil || *before.Tenant != "review-default" || before.Source != core.SESTenantDefaultNoTeam {
		t.Fatalf("scheduled by the admin: %+v", before)
	}
	var o models.Campaign
	o.Name, o.Subject, o.FromEmail, o.Body, o.ContentType, o.Messenger = "N", "New title", "Team <team@crevasse.ai>", "<p>x</p>", "richtext", "email"
	o.SendAt.Valid, o.SendAt.Time = true, time.Now().Add(time.Hour)
	o.ArchiveMeta = json.RawMessage("{}")
	o.Headers, o.Attribs = models.Headers{}, models.JSON{}
	// Team 나's user saves the title.
	if _, err := e.core.UpdateScheduledCampaignBy(context.Background(), id, o, []int{e.aList}, nil, e.ub, nil, models.TagsInput{}); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.record(id); r.Tenant == nil || *r.Tenant != "review-default" || r.Source != core.SESTenantDefaultNoTeam || r.Team != nil {
		t.Fatalf("another team's save changed it: %+v", r)
	}
	// Team 가 schedules with the switch on; a save while it is off meanwhile keeps the tenant.
	id2 := e.draft(e.aList)
	if err := e.start(id2, models.CampaignStatusScheduled, e.ua); err != nil {
		t.Fatal(err)
	}
	e.setSwitch(false, "review-default")
	if _, err := e.core.UpdateScheduledCampaignBy(context.Background(), id2, o, []int{e.aList}, nil, e.ua, nil, models.TagsInput{}); err != nil {
		t.Fatal(err)
	}
	e.setSwitch(true, "review-default")
	if r, _ := e.record(id2); r.Tenant == nil || *r.Tenant != "tenant-a" || r.Source != core.SESTenantTeam {
		t.Fatalf("a save with the switch off changed it: %+v", r)
	}
}

// A campaign scheduled by SMTP before the tenant existed (no snapshot) keeps having none when its title is
// saved by a user of a team (LST-108 review 5).
func TestSESTenantScheduledBeforeTheFeatureStaysSo(t *testing.T) {
	e := newSESEnv(t)
	id := e.draft(e.aList)
	e.db.MustExec(`UPDATE campaigns SET status = 'scheduled', send_at = NOW() + INTERVAL '1 day' WHERE id = $1`, id)
	if _, ok := e.record(id); ok {
		t.Fatal("a record")
	}
	var o models.Campaign
	o.Name, o.Subject, o.FromEmail, o.Body, o.ContentType, o.Messenger = "N", "New title", "Team <team@crevasse.ai>", "<p>x</p>", "richtext", "email"
	o.SendAt.Valid, o.SendAt.Time = true, time.Now().Add(time.Hour)
	o.ArchiveMeta = json.RawMessage("{}")
	o.Headers, o.Attribs = models.Headers{}, models.JSON{}
	if _, err := e.core.UpdateScheduledCampaignBy(context.Background(), id, o, []int{e.aList}, nil, e.ub, nil, models.TagsInput{}); err != nil {
		t.Fatal(err)
	}
	if r, ok := e.record(id); ok {
		t.Fatalf("a title save made a record: %+v", r)
	}
	if got, _ := e.core.NextSESTenants([]int{id}); got[id] != "" {
		t.Fatalf("%v", got)
	}
}
