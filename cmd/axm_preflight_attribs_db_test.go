package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/models"
)

// LST-127: the pre-send window counts the people with nothing in the attributes the mail reads,
// over the very people it says it sends to, and reads the 24-hour sending quota from the send
// ledger.

// wantEmptyAttribsOver checks that the empty-attribute count of campaign camp runs over want
// people, the window's "will send".
func wantEmptyAttribsOver(t *testing.T, c *core.Core, camp, after int, resume bool, want int) {
	t.Helper()
	got, err := c.CountEmptyAttribs(context.Background(), camp, after, resume, [][]string{{"plan"}}, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != want {
		t.Fatalf("the empty attributes are counted over %d people, the window sends to %d", got.Total, want)
	}
}

func (e *sendsEnv) attribSub(attribs string, memberships map[int]string) int {
	e.t.Helper()
	var id int
	e.get(&id, `INSERT INTO subscribers(uuid,email,name,status,attribs) VALUES(gen_random_uuid(),gen_random_uuid()::TEXT||'@example.invalid','S','enabled',$1::jsonb) RETURNING id`, attribs)
	for l, st := range memberships {
		e.db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,$3::subscription_status)`, id, l, st)
	}
	return id
}

// What counts as nothing: no key, null, "", blanks, [] and, for a nested path, a parent that is
// missing or not an object. 0, false and {} are values.
func TestEmptyAttribsCount(t *testing.T) {
	e := newSendsEnv(t, 0)
	ctx := context.Background()
	e.db.MustExec(`UPDATE campaigns SET status='finished' WHERE id=$1`, e.campID)
	l := e.pfList("single", "")
	for _, a := range []string{
		`{}`,
		`{"company":null,"a":{"b":""}}`,
		`{"company":"","a":"text"}`,
		`{"company":"  \t","a":{"b":[]}}`,
		`{"company":[],"a":{"b":"x"}}`,
		`{"company":"Acme","follower":0,"a":{"b":0}}`,
		`{"company":"Acme","follower":false,"a":{"b":{}}}`,
		`{"company":{},"follower":12}`,
	} {
		e.attribSub(a, map[int]string{l: "confirmed"})
	}
	// Left out of the send: not counted, whatever they have.
	e.attribSub(`{}`, map[int]string{l: "unsubscribed"})
	b := e.attribSub(`{}`, map[int]string{l: "confirmed"})
	e.db.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, b)

	camp := e.pfCampaign("regular", "draft", l)
	got, err := e.core.CountEmptyAttribs(ctx, camp, 0, false, [][]string{{"company"}, {"follower"}, {"a", "b"}}, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 8 || got.AnyEmpty != 6 || !slices.Equal([]int64(got.PerKey), []int64{5, 5, 5}) {
		t.Fatalf("%+v", got)
	}
	got, err = e.core.CountEmptyAttribs(ctx, camp, 0, false, [][]string{{"company"}}, 10*time.Second)
	if err != nil || got.AnyEmpty != 5 || len(got.PerKey) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	// Eleven paths: the first ten are counted.
	var many [][]string
	for i := range 11 {
		many = append(many, []string{fmt.Sprintf("k%d", i)})
	}
	if got, err = e.core.CountEmptyAttribs(ctx, camp, 0, false, many, 10*time.Second); err != nil || len(got.PerKey) != 10 || got.PerKey[9] != 8 {
		t.Fatalf("%+v %v", got, err)
	}
	// Cancelled: an error, never a number.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := e.core.CountEmptyAttribs(cctx, camp, 0, false, many, time.Second); err == nil {
		t.Fatal("a cancelled count gave a number")
	}
}

// The window's lines about the attributes, read through the handler.
func TestCampaignPreflightAttribLines(t *testing.T) {
	e := newPreflightAppScan(t, false)
	id := strconv.Itoa(e.campID)
	target := fmt.Sprintf("/api/campaigns/%d/preflight", e.campID)
	// Four people: two without company, one without follower.
	for _, a := range []string{`{"company":"Acme","follower":1500}`, `{"follower":20}`, `{"company":"","follower":3000}`, `{"company":"B"}`} {
		var sid int
		e.get(&sid, `INSERT INTO subscribers(uuid,email,name,status,attribs) VALUES(gen_random_uuid(),gen_random_uuid()::TEXT||'@example.invalid','S','enabled',$1::jsonb) RETURNING id`, a)
		e.db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'confirmed')`, sid, e.aList)
	}
	read := func() preflightResponse {
		t.Helper()
		var out preflightResponse
		if err := json.Unmarshal(pfRead(t, e, e.as(e.superAdmin), target, id), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	line := func(out preflightResponse, key string) *models.PreflightCheck {
		for i, c := range out.Checks {
			if c.Key == key {
				return &out.Checks[i]
			}
		}
		return nil
	}
	set := func(subject, body string) {
		t.Helper()
		e.db.MustExec(`UPDATE campaigns SET subject=$2, body=$3, content_type='html' WHERE id=$1`, e.campID, subject, body)
	}
	unsub := `<a href="{{ UnsubscribeURL }}">x</a>`

	t.Run("empty, no value and a render error", func(t *testing.T) {
		set(`{{ .Subscriber.Attribs.company }} 님`, `{{ if gt .Subscriber.Attribs.follower 1000.0 }}VIP{{ end }}`+unsub)
		out := read()
		m := line(out, "attribs.missing")
		if m == nil || m.Level != models.PreflightWarn || m.Params["n"] != float64(3) {
			t.Fatalf("attribs.missing: %+v", out.Checks)
		}
		items, _ := json.Marshal(m.Params["items"])
		if string(items) != `[{"key":"company","n":2},{"key":"follower","n":1}]` {
			t.Fatalf("items %s", items)
		}
		nv := line(out, "subject.novalue")
		if nv == nil || nv.Params["key"] != "company" || !strings.Contains(nv.Params["sample"].(string), "<no value>") {
			t.Fatalf("subject.novalue: %+v", out.Checks)
		}
		rs := line(out, "render.skip")
		if rs == nil || rs.Params["func"] != "gt" || rs.Params["key"] != "follower" || rs.Params["n"] != float64(1) || rs.Params["k"] != float64(4) {
			t.Fatalf("render.skip: %+v", out.Checks)
		}
		if rs.Params["where"] != "본문 1행" {
			t.Fatalf("where %q", rs.Params["where"])
		}
	})

	t.Run("defaults guard", func(t *testing.T) {
		set(`{{ .Subscriber.Attribs.company | default "고객" }} 님`, `{{ if .Subscriber.Attribs.follower }}{{ if gt .Subscriber.Attribs.follower 1000.0 }}VIP{{ end }}{{ end }}`+unsub)
		out := read()
		m := line(out, "attribs.missing")
		if m == nil || m.Level != models.PreflightOK || line(out, "subject.novalue") != nil || line(out, "render.skip") != nil {
			t.Fatalf("%+v", out.Checks)
		}
	})

	t.Run("nested, the parent missing prints no value", func(t *testing.T) {
		set(`{{ .Subscriber.Attribs.org.name }} 님`, `Hi`+unsub)
		out := read()
		m := line(out, "attribs.missing")
		items, _ := json.Marshal(m.Params["items"])
		if m.Level != models.PreflightWarn || m.Params["n"] != float64(4) || string(items) != `[{"key":"org.name","n":4}]` || line(out, "subject.novalue") == nil {
			t.Fatalf("%+v %s", out.Checks, items)
		}
	})

	t.Run("cannot tell what is read", func(t *testing.T) {
		set(`Hello`, `{{ range $k, $v := .Subscriber.Attribs }}{{ $k }}{{ end }}`+unsub)
		out := read()
		u := line(out, "attribs.unknown")
		if u == nil || u.Params["part"] != "본문" || line(out, "attribs.missing") != nil {
			t.Fatalf("%+v", out.Checks)
		}
	})

	t.Run("nothing read", func(t *testing.T) {
		set(`Hello`, `Hi`+unsub)
		out := read()
		for _, c := range out.Checks {
			if strings.HasPrefix(c.Key, "attribs.") || strings.HasPrefix(c.Key, "render.") || strings.HasSuffix(c.Key, ".novalue") {
				t.Fatalf("%+v", out.Checks)
			}
		}
	})

	t.Run("a count that fails says so, with no number", func(t *testing.T) {
		set(`{{ .Subscriber.Attribs.company }} 님`, `Hi`+unsub)
		camp, err := e.a.core.GetCampaign(e.campID, "", "")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		f := e.a.preflightAttribs(context.Background(), e.a.startAttribCount(ctx, &camp, 0, false), &camp, []string{"enabled"}, nil, 4)
		cs := attribChecks(f)
		if len(cs) == 0 || cs[0].Key != "attribs.uncounted" || f.CountError == "" {
			t.Fatalf("%+v", cs)
		}
	})
}

// The quota: the ledger's last 24 hours before the moment, the other campaigns sending now and the
// ones scheduled around it, as counts only.
func TestSendQuotaUse(t *testing.T) {
	e := newPreflightAppScan(t, false)
	ctx := context.Background()
	var subs []int
	for range 10 {
		subs = append(subs, e.pfSub("enabled", "", map[int]string{e.aList: "confirmed"}))
	}
	eligible := len(e.ids(`SELECT subscriber_id FROM subscriber_lists WHERE list_id=$1 AND status!='unsubscribed'`, e.aList))
	prior := e.pfCampaign("regular", "finished", e.aList)
	ledger := func(camp int, ago time.Duration, ids ...int) {
		for _, s := range ids {
			e.db.MustExec(`INSERT INTO axm_campaign_sends(campaign_id,subscriber_id,sent_at) VALUES($1,$2,NOW()-$3::INTERVAL)`,
				camp, s, fmt.Sprintf("%d seconds", int(ago.Seconds())))
		}
	}
	ledger(prior, time.Hour, subs[:5]...)
	ledger(prior, 23*time.Hour, subs[5:7]...)
	ledger(prior, 25*time.Hour, subs[7:]...)
	now := time.Now()
	use, err := e.a.core.SendQuotaUse(ctx, e.campID, now, false, 5*time.Second)
	if err != nil || use.Used != 7 || use.Running != 0 || use.Cairn != 0 || use.Scheduled != 0 {
		t.Fatalf("%+v %v", use, err)
	}
	if use, _ = e.a.core.SendQuotaUse(ctx, e.campID, now.Add(2*time.Hour), true, 5*time.Second); use.Used != 5 {
		t.Fatalf("at a later moment: %+v", use)
	}

	// Others sending now: a running one with what it has left, a Cairn one by its records.
	running := e.pfCampaign("regular", "running", e.aList)
	e.db.MustExec(`UPDATE campaigns SET to_send=100, sent=40 WHERE id=$1`, running)
	cairn := e.pfCampaign("regular", "paused", e.aList)
	e.db.MustExec(`UPDATE campaigns SET started_at=NOW(), tags=$2 WHERE id=$1`, cairn, "{"+models.CairnSendTag+"}")
	ledger(cairn, time.Minute, subs[:3]...)
	// A paused one that is not Cairn's, a stopped Cairn one that never started: not counted.
	e.pfCampaign("regular", "paused", e.aList)
	never := e.pfCampaign("regular", "paused", e.aList)
	e.db.MustExec(`UPDATE campaigns SET tags=$2 WHERE id=$1`, never, "{"+models.CairnSendTag+"}")

	// Scheduled ones: within 24 hours either side of the moment, not Cairn's.
	sched := func(in time.Duration, tags string) int {
		id := e.pfCampaign("regular", "scheduled", e.aList)
		e.db.MustExec(`UPDATE campaigns SET send_at=$2, tags=$3 WHERE id=$1`, id, now.Add(in), tags)
		return id
	}
	sched(5*time.Hour, "{}")
	sched(30*time.Hour, "{}")
	sched(6*time.Hour, "{"+models.CairnSendTag+"}")

	use, err = e.a.core.SendQuotaUse(ctx, e.campID, now, false, 5*time.Second)
	want := core.SendQuotaUse{At: now, Used: 10, Running: 1, RunningLeft: 60, Cairn: 1, CairnLeft: eligible - 3, Scheduled: 1}
	if err != nil || use != want {
		t.Fatalf("now: %+v, want %+v: %v", use, want, err)
	}
	// A scheduled send counts the people of the campaigns scheduled around it, not what the ones
	// sending now have left.
	use, err = e.a.core.SendQuotaUse(ctx, e.campID, now, true, 5*time.Second)
	want = core.SendQuotaUse{At: now, Used: 10, Running: 1, RunningLeft: 60, Cairn: 1, Scheduled: 1, ScheduledPeople: eligible}
	if err != nil || use != want {
		t.Fatalf("scheduled: %+v, want %+v: %v", use, want, err)
	}
	if use, _ = e.a.core.SendQuotaUse(ctx, e.campID, now.Add(10*time.Hour), true, 5*time.Second); use.Scheduled != 2 || use.ScheduledPeople != 2*eligible {
		t.Fatalf("at a later moment: %+v", use)
	}
	// A campaign does not count itself.
	if use, _ = e.a.core.SendQuotaUse(ctx, running, now, false, 5*time.Second); use.Running != 0 {
		t.Fatalf("itself: %+v", use)
	}

	// Through the window.
	target := fmt.Sprintf("/api/campaigns/%d/preflight", e.campID)
	id := strconv.Itoa(e.campID)
	read := func() (preflightResponse, string) {
		t.Helper()
		raw := pfRead(t, e, e.as(e.superAdmin), target, id)
		var out preflightResponse
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out, string(raw)
	}
	quotaLine := func(out preflightResponse) (lines []models.PreflightCheck) {
		for _, c := range out.Checks {
			if strings.HasPrefix(c.Key, "quota.") || c.Key == "window.limit" {
				lines = append(lines, c)
			}
		}
		return lines
	}
	out, raw := read()
	q := quotaLine(out)
	if len(q) != 1 || q[0].Key != "quota.unknown" || q[0].Level != models.PreflightInfo || q[0].Params["used"] != float64(10) ||
		q[0].Params["mails"] != float64(out.WillSend) {
		t.Fatalf("no quota set: %+v", q)
	}
	var names []string
	if err := e.db.Select(&names, `SELECT name FROM campaigns WHERE id != $1`, e.campID); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if strings.Contains(raw, n) {
			t.Fatalf("another campaign's name %q is in the window: %s", n, raw)
		}
	}

	others := 60 + eligible - 3
	e.a.cfg.AxmDailySendQuota = 10 + out.WillSend + others
	if q = quotaLine(func() preflightResponse { o, _ := read(); return o }()); q[0].Key != "quota.ok" || q[0].Params["others"] != float64(others) {
		t.Fatalf("within: %+v", q)
	}
	e.a.cfg.AxmDailySendQuota--
	if q = quotaLine(func() preflightResponse { o, _ := read(); return o }()); q[0].Key != "quota.overWithOthers" || q[0].Params["over"] != float64(1) {
		t.Fatalf("over with others: %+v", q)
	}
	e.a.cfg.AxmDailySendQuota = 10 + out.WillSend - 1
	if q = quotaLine(func() preflightResponse { o, _ := read(); return o }()); q[0].Key != "quota.over" || q[0].Level != models.PreflightWarn {
		t.Fatalf("over: %+v", q)
	}

	// A Cc on every mail: each recipient is two mails.
	e.db.MustExec(`UPDATE campaigns SET headers='[{"Cc":"Desk <desk@crevasse.ai>"}]'::jsonb WHERE id=$1`, e.campID)
	out, _ = read()
	if q = quotaLine(out); q[0].Params["mails"] != float64(2*out.WillSend) {
		t.Fatalf("with a Cc: %+v", q)
	}
	e.db.MustExec(`UPDATE campaigns SET headers='[]'::jsonb WHERE id=$1`, e.campID)

	// Scheduled: the moment is the send time, with the campaigns scheduled around it.
	e.a.cfg.AxmDailySendQuota = 1000000
	e.db.MustExec(`UPDATE campaigns SET send_at=$2 WHERE id=$1`, e.campID, now.Add(3*time.Hour))
	out, _ = read()
	q = quotaLine(out)
	if out.Mode != models.PreflightModeSchedule || q[0].Key != "quota.scheduled" || q[0].Level != models.PreflightInfo ||
		q[0].Params["k"] != float64(1) || q[0].Params["scheduled"] != float64(eligible) || q[0].Params["used"] != float64(8) {
		t.Fatalf("scheduled: %s %+v", out.Mode, q)
	}
	e.a.cfg.AxmDailySendQuota = 8 + out.WillSend + eligible - 1
	if q = quotaLine(func() preflightResponse { o, _ := read(); return o }()); q[0].Key != "quota.scheduled" || q[0].Level != models.PreflightWarn {
		t.Fatalf("scheduled over: %+v", q)
	}

	// A read that fails says so and never fails the window.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	f := e.a.preflightQuota(context.Background(), e.a.startQuota(cctx, e.campID, nil), e.campID, 5)
	if q = quotaChecks(f); f.Failed == "" || q[0].Key != "quota.unknown" || q[0].Level != models.PreflightWarn {
		t.Fatalf("failed read: %+v %+v", f, q)
	}
}

// Wherever the window counts "will send", the empty-attribute count runs over the same people: a
// recent rule, a resume after the checkpoint and the follow-up holds.
func TestEmptyAttribsOverTheWindowsPeople(t *testing.T) {
	e := newSendsEnv(t, 0)
	ctx := context.Background()
	e.db.MustExec(`UPDATE campaigns SET status='finished' WHERE id=$1`, e.campID)
	l := e.pfList("single", "")
	var subs []int
	for i := range 10 {
		subs = append(subs, e.pfSub("enabled", map[bool]string{true: "pro", false: ""}[i%2 == 0], map[int]string{l: "confirmed"}))
	}
	e.pfSub("enabled", "", map[int]string{l: "unsubscribed"})
	// Resume: five done, two after the checkpoint already have a record.
	camp := e.pfCampaign("regular", "paused", l)
	e.db.MustExec(`UPDATE campaigns SET last_subscriber_id=$2 WHERE id=$1`, camp, subs[4])
	for _, s := range append(slices.Clone(subs[:5]), subs[6], subs[7]) {
		e.db.MustExec(`INSERT INTO axm_campaign_sends(campaign_id,subscriber_id) VALUES($1,$2)`, camp, s)
	}
	_, aud, err := e.core.GetPreflightAudience(ctx, camp, subs[4], true)
	if err != nil {
		t.Fatal(err)
	}
	wantEmptyAttribsOver(t, e.core, camp, subs[4], true, aud.Remaining)
	got, _ := e.core.CountEmptyAttribs(ctx, camp, subs[4], true, [][]string{{"plan"}}, 10*time.Second)
	// Left: subs 5, 8, 9; plan is empty for the odd ones (5, 9).
	if aud.Remaining != 3 || got.PerKey[0] != 2 {
		t.Fatalf("remaining %d, empty %v", aud.Remaining, got.PerKey)
	}

	// A recent rule: those who received another campaign lately are left out of both.
	prior := e.pfCampaign("regular", "finished", l)
	fresh := e.pfCampaign("regular", "draft", l)
	if _, err := e.core.SaveRecentRule(ctx, fresh, models.RecentRule{Enabled: true, Days: 14, Scope: models.RecentScopeCampaigns,
		CampaignIDs: []int64{int64(prior)}}, 0); err != nil {
		t.Fatalf("recent rule: %v", err)
	}
	for _, s := range subs[:4] {
		e.db.MustExec(`INSERT INTO axm_campaign_sends(campaign_id,subscriber_id) VALUES($1,$2)`, prior, s)
	}
	_, aud, err = e.core.GetPreflightAudience(ctx, fresh, 0, false)
	if err != nil || aud.Recent != 4 {
		t.Fatalf("%+v %v", aud, err)
	}
	wantEmptyAttribsOver(t, e.core, fresh, 0, false, aud.Total-aud.Recent)
}
