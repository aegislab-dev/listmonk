package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
)

// LST-71: scheduled sending safety. Starting or scheduling with nobody to send to is refused by
// the server (not only by the confirmation window), a due scheduled campaign with nobody on its
// lists leaves the schedule, a draft's save is made under the campaign lock, and a template or
// the From list of the settings is not changed under a scheduled campaign that needs it.

// statusErr puts a status change as the API does and returns the HTTP code and the error text.
func (e *teamsEnv) statusErr(id int, body string) (int, string) {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/campaigns/%d/status", id), strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("id", id)
	c.Set(auth.UserHTTPCtxKey, e.as(e.superAdmin))
	if err := e.a.UpdateCampaignStatus(c); err != nil {
		if he, ok := err.(*echo.HTTPError); ok {
			return he.Code, fmt.Sprint(he.Message)
		}
		e.t.Fatal(err)
	}
	return rec.Code, rec.Body.String()
}

func (e *teamsEnv) statusOf(id int) string {
	var s string
	e.get(&s, `SELECT status::TEXT FROM campaigns WHERE id=$1`, id)
	return s
}

func TestStatusRefusesNobodyToSendTo(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	empty := e.pfList("single", "")
	left := e.pfList("single", "")
	e.pfSub("enabled", "", map[int]string{left: "unsubscribed"})
	blocked := e.pfList("single", "")
	e.pfSub("blocklisted", "", map[int]string{blocked: "confirmed"})
	double := e.pfList("double", "")
	e.pfSub("enabled", "", map[int]string{double: "unconfirmed"})
	withOne := e.pfList("single", "")
	e.pfSub("enabled", "", map[int]string{withOne: "confirmed"})

	for _, status := range []string{"running", "scheduled"} {
		for name, lists := range map[string][]int{"empty list": {empty}, "only unsubscribed": {left},
			"only blocklisted": {blocked}, "only unconfirmed on a double list": {double}, "no list": {}} {
			t.Run(status+" "+name, func(t *testing.T) {
				id := e.pfCampaign("regular", "draft", lists...)
				if status == "scheduled" {
					e.db.MustExec(`UPDATE campaigns SET send_at=NOW() + INTERVAL '1 day' WHERE id=$1`, id)
				}
				code, msg := e.statusErr(id, fmt.Sprintf(`{"status":%q}`, status))
				want := "campaigns.start.zero"
				if len(lists) == 0 {
					want = "campaigns.start.noLists"
				}
				if code != http.StatusBadRequest || !strings.Contains(msg, want) {
					t.Fatalf("got HTTP %d %q, want 400 %s", code, msg, want)
				}
				if s := e.statusOf(id); s != "draft" {
					t.Fatalf("the refused change left status %s", s)
				}
			})
		}
	}

	// A list that was deleted: the campaign keeps its row with no list.
	gone := e.pfCampaign("regular", "draft", withOne)
	e.db.MustExec(`UPDATE campaign_lists SET list_id=NULL WHERE campaign_id=$1`, gone)
	if code, msg := e.statusErr(gone, `{"status":"running"}`); code != http.StatusBadRequest || !strings.Contains(msg, "listsGone") { // LST-96: the cause is named
		t.Fatalf("deleted list: HTTP %d %q", code, msg)
	}

	// Somebody to send to: started and scheduled as before.
	run := e.pfCampaign("regular", "draft", withOne)
	if code, msg := e.statusErr(run, `{"status":"running"}`); code != http.StatusOK {
		t.Fatalf("start: HTTP %d %q", code, msg)
	}
	sched := e.pfCampaign("regular", "draft", withOne, empty)
	e.db.MustExec(`UPDATE campaigns SET send_at=NOW() + INTERVAL '1 day' WHERE id=$1`, sched)
	if code, msg := e.statusErr(sched, `{"status":"scheduled"}`); code != http.StatusOK || e.statusOf(sched) != "scheduled" {
		t.Fatalf("schedule: HTTP %d %q status %s", code, msg, e.statusOf(sched))
	}

	// An opt-in campaign is not judged by people (the confirmation only warns), nor is a resume.
	optin := e.pfCampaign("optin", "draft", empty)
	if code, msg := e.statusErr(optin, `{"status":"running"}`); code != http.StatusOK {
		t.Fatalf("opt-in start: HTTP %d %q", code, msg)
	}
}

// A campaign started from the window carries the version it showed: the check does not depend on it.
func TestStatusRefusesNobodyWithConfirmationVersion(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	e.db.MustExec(`UPDATE campaign_lists SET list_id=$2 WHERE campaign_id=$1`, e.campID, e.pfList("single", ""))
	var seen string
	e.get(&seen, `SELECT updated_at::TEXT FROM campaigns WHERE id=$1`, e.campID)
	code, msg := e.statusErr(e.campID, fmt.Sprintf(`{"status":"running","updated_at":%q}`, seen))
	if code != http.StatusBadRequest || !strings.Contains(msg, "campaigns.start.zero") {
		t.Fatalf("HTTP %d %q", code, msg)
	}
}

// A due campaign with nobody on its lists leaves the schedule instead of being found again at
// every scan and going to whoever subscribes later.
func TestDueScheduledWithNobodyReturnsToDraft(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	due := func(c int) { e.db.MustExec(`UPDATE campaigns SET status='scheduled', send_at=NOW() - INTERVAL '1 minute' WHERE id=$1`, c) }
	count := func(action string, id int) (n int) {
		e.get(&n, `SELECT COUNT(*) FROM axm_audit_log WHERE action=$1 AND target_id=$2 AND user_type='system'`, action, id)
		return n
	}

	left := e.pfList("single", "")
	e.pfSub("enabled", "", map[int]string{left: "unsubscribed"})
	withOne := e.pfList("single", "")
	e.pfSub("enabled", "", map[int]string{withOne: "confirmed"})

	noList := e.pfCampaign("regular", "draft", withOne)
	e.db.MustExec(`UPDATE campaign_lists SET list_id=NULL WHERE campaign_id=$1`, noList) // the list was deleted
	nobody := e.pfCampaign("regular", "draft", left)
	someone := e.pfCampaign("regular", "draft", withOne)
	later := e.pfCampaign("regular", "draft", left)
	e.db.MustExec(`UPDATE campaigns SET status='scheduled', send_at=NOW() + INTERVAL '1 hour' WHERE id=$1`, later)
	optin := e.pfCampaign("optin", "draft", left)
	resumed := e.pfCampaign("regular", "draft", withOne)
	e.db.MustExec(`UPDATE campaign_lists SET list_id=NULL WHERE campaign_id=$1`, resumed)
	e.db.MustExec(`UPDATE campaigns SET started_at=NOW() - INTERVAL '1 day' WHERE id=$1`, resumed)
	resumedLeft := e.pfCampaign("regular", "draft", left)
	e.db.MustExec(`UPDATE campaigns SET started_at=NOW() - INTERVAL '1 day' WHERE id=$1`, resumedLeft)
	for _, c := range []int{noList, nobody, someone, optin, resumed, resumedLeft} {
		due(c)
	}

	got, err := e.store.NextCampaigns([]int64{})
	if err != nil {
		t.Fatal(err)
	}
	picked := map[int]bool{}
	for _, c := range got {
		picked[c.ID] = true
	}
	for id, want := range map[int]bool{noList: false, nobody: false, someone: true, later: false, optin: true, resumed: false, resumedLeft: true} {
		if picked[id] != want {
			t.Errorf("campaign %d handed to the manager: %v, want %v", id, picked[id], want)
		}
	}
	for id, want := range map[int]string{noList: "draft", nobody: "draft", someone: "running", later: "scheduled",
		resumed: "paused", resumedLeft: "scheduled"} {
		if s := e.statusOf(id); s != want {
			t.Errorf("campaign %d is %s, want %s", id, s, want)
		}
	}
	for id, want := range map[int]int{noList: 1, nobody: 1, resumed: 1, someone: 0, later: 0, resumedLeft: 0} {
		if n := count("campaign.unschedule", id); n != want {
			t.Errorf("campaign %d: %d audit rows, want %d", id, n, want)
		}
	}

	// A scan again finds nothing to return: they do not come back.
	again, err := e.store.NextCampaigns([]int64{int64(someone), int64(optin)})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range again {
		if c.ID == noList || c.ID == nobody || c.ID == resumed {
			t.Errorf("campaign %d found again", c.ID)
		}
	}
	// Somebody subscribes afterwards: the campaign is a draft, nothing goes out until it is scheduled again.
	e.pfSub("enabled", "", map[int]string{left: "confirmed"})
	if got, err := e.store.NextCampaigns([]int64{}); err != nil {
		t.Fatal(err)
	} else {
		for _, c := range got {
			if c.ID == nobody {
				t.Errorf("the draft was sent when somebody subscribed")
			}
		}
	}
}

// An edit judged for a draft is not saved into a campaign that is no longer a draft.
func TestDraftSaveUnderLock(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	ctx := context.Background()
	camp, err := e.core.GetCampaign(e.campID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	lists := []int{e.aList}
	camp.Subject = "Edited"
	subject := func() (s string) { e.get(&s, `SELECT subject FROM campaigns WHERE id=$1`, e.campID); return }

	// The campaign was scheduled or started after the handler read it.
	for status, wantCode := range map[string]int{"scheduled": http.StatusConflict, "running": http.StatusBadRequest, "finished": http.StatusBadRequest} {
		e.db.MustExec(`UPDATE campaigns SET status=$2::campaign_status WHERE id=$1`, e.campID, status)
		_, err := e.core.UpdateDraftCampaign(ctx, e.campID, camp, lists, nil, "draft", models.TagsInput{})
		he, ok := err.(*echo.HTTPError)
		if !ok || he.Code != wantCode {
			t.Fatalf("%s: %v, want HTTP %d", status, err, wantCode)
		}
		if s := subject(); s != "Subject" {
			t.Fatalf("%s: the refused edit was saved (%q)", status, s)
		}
	}

	// Still a draft (or paused, as read): saved.
	for _, status := range []string{"draft", "paused"} {
		e.db.MustExec(`UPDATE campaigns SET status=$2::campaign_status WHERE id=$1`, e.campID, status)
		if _, err := e.core.UpdateDraftCampaign(ctx, e.campID, camp, lists, nil, status, models.TagsInput{}); err != nil {
			t.Fatalf("%s: %v", status, err)
		}
		if s := subject(); s != "Edited" {
			t.Fatalf("%s: %q", status, s)
		}
		e.db.MustExec(`UPDATE campaigns SET subject='Subject' WHERE id=$1`, e.campID)
	}

	// It is serialized with the status change: a save that waits for the lock sees the new status.
	e.db.MustExec(`UPDATE campaigns SET status='draft' WHERE id=$1`, e.campID)
	tx := e.db.MustBegin()
	if _, err := tx.Exec(`SELECT id FROM campaigns WHERE id=$1 FOR UPDATE`, e.campID); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var saveErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, saveErr = e.core.UpdateDraftCampaign(ctx, e.campID, camp, lists, nil, "draft", models.TagsInput{})
	}()
	time.Sleep(300 * time.Millisecond)
	tx.MustExec(`UPDATE campaigns SET status='scheduled', send_at=NOW() + INTERVAL '1 day' WHERE id=$1`, e.campID)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if he, ok := saveErr.(*echo.HTTPError); !ok || he.Code != http.StatusConflict {
		t.Fatalf("the save that waited for the status change: %v, want 409", saveErr)
	}
	if s := subject(); s != "Subject" {
		t.Fatalf("saved into the scheduled campaign: %q", s)
	}
}

// The handler's draft save goes through the locked path and still saves and reports as before.
func TestDraftSaveThroughHandler(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	code, data := e.save("Draft edit", []int{e.aList}, nil, "regular")
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, data)
	}
	if subject, status, _ := e.saved(); subject != "Draft edit" || status != "draft" {
		t.Fatalf("%q %s", subject, status)
	}
	e.db.MustExec(`UPDATE campaigns SET status='running' WHERE id=$1`, e.campID)
	if code, _ := e.save("Running edit", []int{e.aList}, nil, "regular"); code != http.StatusBadRequest {
		t.Fatalf("a running campaign was saved: %d", code)
	}
	if subject, _, _ := e.saved(); subject != "Draft edit" {
		t.Fatalf("%q", subject)
	}
}

// The handler's save of a draft waits for a status change that holds the row, and then refuses
// (409) instead of writing the draft's edit into the scheduled campaign. A handler that wrote
// without the lock would save it (200).
func TestDraftSaveHandlerWaitsForTheLock(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	tx := e.db.MustBegin()
	if _, err := tx.Exec(`SELECT id FROM campaigns WHERE id=$1 FOR UPDATE`, e.campID); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var code int
	wg.Add(1)
	go func() {
		defer wg.Done()
		code, _ = e.save("Late edit", []int{e.aList}, nil, "regular")
	}()
	time.Sleep(700 * time.Millisecond) // the handler has read the campaign as a draft and waits
	tx.MustExec(`UPDATE campaigns SET status='scheduled', send_at=NOW() + INTERVAL '1 day' WHERE id=$1`, e.campID)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if code != http.StatusConflict {
		t.Fatalf("HTTP %d, want 409", code)
	}
	if subject, status, _ := e.saved(); subject != "Subject" || status != "scheduled" {
		t.Fatalf("%q %s", subject, status)
	}
}

func TestTemplateSaveKeepsScheduledUnsubscribeLink(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	link := `{{ template "content" . }}<a href="{{ UnsubscribeURL }}">x</a>`
	var tpl int
	e.get(&tpl, `INSERT INTO templates(name,type,subject,body,is_default) VALUES('T','campaign','', $1, false) RETURNING id`, link)
	// The campaign's own body has no link: the template carries it.
	e.db.MustExec(`UPDATE campaigns SET template_id=$2, body='<p>Hi</p>', status='scheduled', send_at=NOW() + INTERVAL '1 day' WHERE id=$1`, e.campID, tpl)
	var already int
	e.get(&already, `INSERT INTO templates(name,type,subject,body,is_default) VALUES('Bare','campaign','', '{{ template "content" . }}', false) RETURNING id`)
	other := e.pfCampaign("regular", "scheduled", e.aList)
	e.db.MustExec(`UPDATE campaigns SET template_id=$2, body='<p>Hi</p>', send_at=NOW() + INTERVAL '1 day' WHERE id=$1`, other, already)

	typed := `"type":"campaign",`
	put := func(id int, body string) (int, string) {
		req := httptest.NewRequest(http.MethodPut, "/api/templates/"+strconv.Itoa(id),
			strings.NewReader(fmt.Sprintf(`{"name":"T",%s"body":%q}`, typed, body)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		c := echo.New().NewContext(req, httptest.NewRecorder())
		c.Set("id", id)
		if err := e.a.UpdateTemplate(c); err != nil {
			if he, ok := err.(*echo.HTTPError); ok {
				return he.Code, fmt.Sprint(he.Message)
			}
			t.Fatal(err)
		}
		return http.StatusOK, ""
	}
	bodyOf := func(id int) (b string) { e.get(&b, `SELECT body FROM templates WHERE id=$1`, id); return }

	// Taking the link away from a scheduled campaign: refused, and it names the campaign.
	code, msg := put(tpl, `{{ template "content" . }}<p>no link</p>`)
	if code != http.StatusBadRequest || !strings.Contains(msg, "#"+strconv.Itoa(e.campID)) || strings.Contains(msg, "#"+strconv.Itoa(other)) {
		t.Fatalf("HTTP %d %q", code, msg)
	}
	if bodyOf(tpl) != link {
		t.Fatalf("the refused template was saved: %q", bodyOf(tpl))
	}
	// The same refusal when the request leaves "type" out (the API): the stored template decides.
	typed = ""
	if code, msg := put(tpl, `{{ template "content" . }}<p>no link</p>`); code != http.StatusBadRequest || !strings.Contains(msg, "#"+strconv.Itoa(e.campID)) {
		t.Fatalf("no type: HTTP %d %q", code, msg)
	}
	typed = `"type":"campaign",`
	// A change that keeps the link: saved.
	keep := `<div>{{ template "content" . }}</div><a href="{{ UnsubscribeURL }}">leave</a>`
	if code, msg := put(tpl, keep); code != http.StatusOK || bodyOf(tpl) != keep {
		t.Fatalf("HTTP %d %q", code, msg)
	}
	// A campaign that does not have the link already is not a reason to refuse a template change.
	if code, msg := put(already, `<div>{{ template "content" . }}</div>`); code != http.StatusOK {
		t.Fatalf("HTTP %d %q", code, msg)
	}
	// Once nothing is scheduled with it, any change is saved.
	e.db.MustExec(`UPDATE campaigns SET status='draft' WHERE id=$1`, e.campID)
	if code, msg := put(tpl, `{{ template "content" . }}`); code != http.StatusOK {
		t.Fatalf("HTTP %d %q", code, msg)
	}
}

func TestFromListChangeKeepsScheduledSenders(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	e.db.MustExec(`UPDATE campaigns SET status='scheduled', send_at=NOW() + INTERVAL '1 day', from_email='Team <team@crevasse.ai>' WHERE id=$1`, e.campID)
	draft := e.pfCampaign("regular", "draft", e.aList)
	e.db.MustExec(`UPDATE campaigns SET from_email='Draft <draft@crevasse.ai>' WHERE id=$1`, draft)

	team, other := "Team <team@crevasse.ai>", "News <news@crevasse.ai>"
	for _, c := range []struct {
		name                string
		oldDomains, oldList []string
		newDomains, newList []string
		refused             bool
	}{
		{"the scheduled From leaves the list", nil, []string{team}, nil, []string{other}, true},
		{"the same address in another spelling stays", nil, []string{team}, nil, []string{"team@crevasse.ai", other}, false},
		{"a list where there was none", nil, nil, nil, []string{other}, false},
		{"the list is taken away", nil, []string{team}, nil, nil, false},
		{"account senders on", nil, []string{team}, []string{"crevasse.ai"}, []string{other}, false},
		{"account senders off with a list", []string{"crevasse.ai"}, nil, nil, []string{other}, false},
		{"a list that never had it is not a reason to refuse", nil, []string{other}, nil, []string{other, "Z <z@crevasse.ai>"}, false},
		{"an old list that did not have it, changed", nil, []string{other}, nil, []string{"Z <z@crevasse.ai>"}, false},
	} {
		err := e.a.checkScheduledSenders(c.oldDomains, c.oldList, c.newDomains, c.newList)
		he, ok := err.(*echo.HTTPError)
		if c.refused {
			if !ok || he.Code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(he.Message), "#"+strconv.Itoa(e.campID)) ||
				strings.Contains(fmt.Sprint(he.Message), "#"+strconv.Itoa(draft)) {
				t.Errorf("%s: %v, want a refusal that names the scheduled campaign only", c.name, err)
			}
		} else if err != nil {
			t.Errorf("%s: %v, want it saved", c.name, err)
		}
	}
}


// LST-123: Cairn tags a campaign it sends ("발송:cairn") and keeps it paused here. A save from a page
// or a client that read the campaign before that must not take the tag off: the campaign could then
// be resumed here while Cairn sends it.

// koCore gives the app a core that answers in Korean, as the app's does: the fixture's core has no
// messages (it answers with the keys), and these tests check the text a person reads.
func (e *teamsEnv) koCore() {
	e.a.core = core.New(&core.Opt{DB: e.db, Queries: e.q, Log: e.a.log, I18n: e.a.i18n}, nil)
	e.core = e.a.core
}

// cairnMark tags campaign id as the Cairn sender does when it starts (newsletter apps/cairn
// MarkCampaign): its tags with the tag added, the status, started_at and updated_at, in one write.
func (e *teamsEnv) cairnMark(id int, status string) {
	e.t.Helper()
	e.db.MustExec(`UPDATE campaigns SET tags = array_append(COALESCE(tags, '{}'), '발송:cairn'),
		status = $2::campaign_status, started_at = COALESCE(started_at, NOW()), updated_at = NOW() WHERE id = $1`, id, status)
}

// cairnBody is what the campaign page saves, without the tags (the page leaves them out when they
// did not change). more replaces or adds fields.
func cairnBody(subject string, lists []int, more map[string]any) map[string]any {
	b := map[string]any{
		"name": "Renamed", "subject": subject, "lists": lists, "type": "regular", "content_type": "richtext",
		"messenger": "email", "from_email": "Team <team@crevasse.ai>", "attribs": map[string]any{}, "headers": []any{},
		"body": `<p>Edited <a href="{{ UnsubscribeURL }}">x</a></p>`, "send_at": nil,
	}
	for k, v := range more {
		b[k] = v
	}
	return b
}

// putCampaign saves campaign id through the handler and returns the HTTP code and the message of
// a refusal (the body of a success).
func (e *teamsEnv) putCampaign(id int, body map[string]any) (int, string) {
	e.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/campaigns/%d", id), strings.NewReader(string(raw)))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set(auth.UserHTTPCtxKey, e.as(e.superAdmin))
	c.Set("id", id)
	if err := e.a.UpdateCampaign(c); err != nil {
		if he, ok := err.(*echo.HTTPError); ok {
			return he.Code, fmt.Sprint(he.Message)
		}
		e.t.Fatal(err)
	}
	return rec.Code, rec.Body.String()
}

// apiVersion is the campaign's updated_at as the API gives it to the page.
func (e *teamsEnv) apiVersion(id int) string {
	e.t.Helper()
	code, data := e.call(e.a.GetCampaign, e.as(e.superAdmin), http.MethodGet, "/", strconv.Itoa(id), "")
	var out struct {
		UpdatedAt string `json:"updated_at"`
	}
	if code != http.StatusOK || json.Unmarshal(data, &out) != nil || out.UpdatedAt == "" {
		e.t.Fatalf("GET %d: %d %s", id, code, data)
	}
	return out.UpdatedAt
}

func (e *teamsEnv) campTags(id int) string {
	e.t.Helper()
	var s string
	e.get(&s, `SELECT COALESCE(array_to_string(tags, ',', '∅'), 'NULL') FROM campaigns WHERE id = $1`, id)
	return s
}

func (e *teamsEnv) subjectOf(id int) string {
	e.t.Helper()
	var s string
	e.get(&s, `SELECT subject FROM campaigns WHERE id = $1`, id)
	return s
}

// wantCairnRefusal asks to start (or schedule) campaign id and wants the Cairn refusal, with nothing changed.
func (e *teamsEnv) wantCairnRefusal(id int, status string) {
	e.t.Helper()
	before := e.statusOf(id)
	code, msg := e.statusErr(id, fmt.Sprintf(`{"status":%q}`, status))
	if code != http.StatusBadRequest || msg != e.a.i18n.T("campaigns.cairn.blocked") {
		e.t.Fatalf("%s of campaign %d: HTTP %d %q, want 400 with the Cairn reason", status, id, code, msg)
	}
	if s := e.statusOf(id); s != before {
		e.t.Fatalf("the refused %s left status %s (was %s)", status, s, before)
	}
}

// A page that read the campaign before Cairn tagged it (and paused it) saves after the server
// already reads it paused: the title alone, the target after a list was made (the automatic save),
// and the save before starting. The tag stays and the resume is refused.
func TestCairnTagSurvivesSavesOfAnOldPage(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	e.koCore()
	e.pfSub("enabled", "", map[int]string{e.aList: "confirmed"})
	made := e.pfList("single", "")
	e.pfSub("enabled", "", map[int]string{made: "confirmed"})

	for name, body := range map[string]map[string]any{
		"title only":                  cairnBody("Title only", []int{e.aList}, nil),
		"target of a made list":       cairnBody("Subject", []int{made}, nil),
		"saved on the way to a start": cairnBody("Before start", []int{e.aList}, nil),
	} {
		t.Run(name, func(t *testing.T) {
			id := e.pfCampaign("regular", "draft", e.aList)
			e.db.MustExec(`UPDATE campaigns SET tags = '{팀:가}' WHERE id = $1`, id)
			e.cairnMark(id, "paused")
			if code, msg := e.putCampaign(id, body); code != http.StatusOK {
				t.Fatalf("save: %d %s", code, msg)
			}
			if tags, s := e.campTags(id), e.statusOf(id); tags != "팀:가,발송:cairn" || s != "paused" {
				t.Fatalf("after the save: tags %q status %s", tags, s)
			}
			e.wantCairnRefusal(id, "running")
		})
	}
}

// What a request says about the tags of a campaign that Cairn tagged.
func TestCairnTagRemovalNeedsTheStoredVersion(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	e.koCore()
	e.pfSub("enabled", "", map[int]string{e.aList: "confirmed"})
	other := e.pfList("single", "")
	id := e.pfCampaign("regular", "draft", e.aList)
	e.db.MustExec(`UPDATE campaigns SET tags = '{팀:가}' WHERE id = $1`, id)
	// The version an old page read: before Cairn tagged it.
	old := e.apiVersion(id)
	e.cairnMark(id, "paused")
	kept := e.a.i18n.T("campaigns.cairn.tagKept")

	// Refused with nothing saved: the old page's tags, no tags, null, the old version.
	for name, more := range map[string]map[string]any{
		"old tags, no version":   {"tags": []string{"팀:가"}},
		"empty, no version":      {"tags": []string{}},
		"null":                   {"tags": nil},
		"null with the version":  {"tags": nil, "updated_at": e.apiVersion(id)},
		"empty, the old version": {"tags": []string{}, "updated_at": old},
		"old tags, old version":  {"tags": []string{"팀:가"}, "updated_at": old},
	} {
		t.Run(name, func(t *testing.T) {
			code, msg := e.putCampaign(id, cairnBody("Changed", []int{other}, more))
			if code != http.StatusConflict || msg != kept {
				t.Fatalf("HTTP %d %q, want 409 %q", code, msg, kept)
			}
			if subject, lists := e.subjectOf(id), e.sendsEnv.ids(`SELECT list_id FROM campaign_lists WHERE campaign_id = $1`, id); subject != "Subject" || len(lists) != 1 || lists[0] != e.aList {
				t.Fatalf("a part was saved: %q %v", subject, lists)
			}
			if tags := e.campTags(id); tags != "팀:가,발송:cairn" {
				t.Fatalf("tags %q", tags)
			}
		})
	}

	// Left out: kept. Another tag edited with the Cairn tag kept: saved as edited.
	if code, msg := e.putCampaign(id, cairnBody("Omitted", []int{e.aList}, nil)); code != http.StatusOK || e.campTags(id) != "팀:가,발송:cairn" {
		t.Fatalf("omitted: %d %s %q", code, msg, e.campTags(id))
	}
	if code, msg := e.putCampaign(id, cairnBody("More", []int{e.aList}, map[string]any{"tags": []string{"팀:가", "발송:cairn", "새"}})); code != http.StatusOK || e.campTags(id) != "팀:가,발송:cairn,새" {
		t.Fatalf("another tag: %d %s %q", code, msg, e.campTags(id))
	}
	e.wantCairnRefusal(id, "running")

	// Taken off by a person who saw the latest version: saved, and then it can be resumed.
	if code, msg := e.putCampaign(id, cairnBody("Removed", []int{e.aList}, map[string]any{"tags": []string{"팀:가"}, "updated_at": e.apiVersion(id)})); code != http.StatusOK {
		t.Fatalf("removal with the version: %d %s", code, msg)
	}
	if tags := e.campTags(id); tags != "팀:가" {
		t.Fatalf("after the removal: %q", tags)
	}
	if code, msg := e.statusErr(id, `{"status":"running"}`); code != http.StatusOK {
		t.Fatalf("resume after the removal: %d %s", code, msg)
	}

	// A campaign without the tag: tags are saved as before, null clears them.
	plain := e.pfCampaign("regular", "draft", e.aList)
	if code, _ := e.putCampaign(plain, cairnBody("Plain", []int{e.aList}, map[string]any{"tags": []string{"a", "b"}})); code != http.StatusOK || e.campTags(plain) != "a,b" {
		t.Fatalf("plain tags: %d %q", code, e.campTags(plain))
	}
	if code, _ := e.putCampaign(plain, cairnBody("Plain", []int{e.aList}, nil)); code != http.StatusOK || e.campTags(plain) != "a,b" {
		t.Fatalf("plain omitted: %d %q", code, e.campTags(plain))
	}
	if code, _ := e.putCampaign(plain, cairnBody("Plain", []int{e.aList}, map[string]any{"tags": nil})); code != http.StatusOK || e.campTags(plain) != "NULL" {
		t.Fatalf("plain null: %d %q", code, e.campTags(plain))
	}

	// The core's own save without a lock (Core.UpdateCampaign) cannot take the tag off either.
	e.cairnMark(plain, "paused")
	camp, err := e.core.GetCampaign(plain, "", "")
	if err != nil {
		t.Fatal(err)
	}
	camp.Tags = nil
	if _, err := e.core.UpdateCampaign(plain, camp, []int{e.aList}, nil); err != nil {
		t.Fatal(err)
	}
	if tags := e.campTags(plain); tags != "발송:cairn" {
		t.Fatalf("core save: %q", tags)
	}
}

// The tag is added while a save waits for the campaign lock, the status unchanged: a draft, a
// draft with a rule change, and a scheduled campaign. A save that leaves the tags out keeps it;
// one that sends the old tags is refused; the start, the schedule and the sender then refuse it.
func TestCairnTagAddedWhileASaveWaits(t *testing.T) {
	e := newPreflightAppScan(t, false)
	t.Cleanup(e.a.manager.Close)
	e.koCore()
	e.pfSub("enabled", "", map[int]string{e.aList: "confirmed"})
	rule := models.RecentRule{Enabled: true, Days: models.RecentDays[0], Scope: models.RecentScopeAll}
	later := time.Now().Add(24 * time.Hour).Format(time.RFC3339)

	type tc struct {
		status string
		rule   bool
		old    bool // the request sends the tags it read before
	}
	for _, c := range []tc{{"draft", false, false}, {"draft", true, false}, {"scheduled", false, false},
		{"draft", false, true}, {"draft", true, true}, {"scheduled", false, true}} {
		t.Run(fmt.Sprintf("%s rule=%v old=%v", c.status, c.rule, c.old), func(t *testing.T) {
			id := e.pfCampaign("regular", "draft", e.aList)
			more := map[string]any{}
			if c.status == "scheduled" {
				e.db.MustExec(`UPDATE campaigns SET status = 'scheduled', send_at = $2 WHERE id = $1`, id, later)
				more["send_at"] = later
			}
			if c.rule {
				more["recent_rule"] = rule
			}
			if c.old {
				more["tags"] = []string{}
			}
			tx := e.db.MustBegin()
			if _, err := tx.Exec(`SELECT id FROM campaigns WHERE id = $1 FOR UPDATE`, id); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			var code int
			var msg string
			wg.Add(1)
			go func() {
				defer wg.Done()
				code, msg = e.putCampaign(id, cairnBody("Late edit", []int{e.aList}, more))
			}()
			time.Sleep(700 * time.Millisecond) // the handler has read the campaign without the tag and waits
			tx.MustExec(`UPDATE campaigns SET tags = '{발송:cairn}', updated_at = NOW() WHERE id = $1`, id)
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			wg.Wait()
			var rules int
			e.get(&rules, `SELECT COUNT(*) FROM axm_campaign_recent_rules WHERE campaign_id = $1`, id)
			if c.old {
				if code != http.StatusConflict || msg != e.a.i18n.T("campaigns.cairn.tagKept") {
					t.Fatalf("HTTP %d %q, want 409", code, msg)
				}
				if e.subjectOf(id) != "Subject" || rules != 0 {
					t.Fatalf("a part was saved: %q, %d rules", e.subjectOf(id), rules)
				}
			} else {
				if code != http.StatusOK {
					t.Fatalf("HTTP %d %s", code, msg)
				}
				if c.rule && rules != 1 {
					t.Fatalf("the rule was not saved with the campaign")
				}
			}
			if tags, s := e.campTags(id), e.statusOf(id); tags != "발송:cairn" || s != c.status {
				t.Fatalf("tags %q status %s", tags, s)
			}
			if c.status == "scheduled" {
				// Due now: the sender does not take it up, and it cannot be scheduled again.
				e.db.MustExec(`UPDATE campaigns SET send_at = NOW() - INTERVAL '1 minute' WHERE id = $1`, id)
				got, err := e.store.NextCampaigns([]int64{})
				if err != nil {
					t.Fatal(err)
				}
				for _, g := range got {
					if g.ID == id {
						t.Fatalf("the sender took up the Cairn campaign")
					}
				}
				if s := e.statusOf(id); s != "scheduled" {
					t.Fatalf("status %s after the scan", s)
				}
				return
			}
			e.wantCairnRefusal(id, "running")
		})
	}
}
