package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

// LST-70: "select all, delete" on a bounces screen that is filtered by campaign or source
// deletes what the screen shows, not every bounce.
func TestDeleteAllBouncesStaysInsideFilter(t *testing.T) {
	e := newRulesEnv(t)
	var campA, campB, sub int
	e.get(&campA, `INSERT INTO campaigns(uuid,name,subject,from_email,body,messenger) VALUES(gen_random_uuid(),'A','S','test@example.invalid.example.net','b','email') RETURNING id`)
	e.get(&campB, `INSERT INTO campaigns(uuid,name,subject,from_email,body,messenger) VALUES(gen_random_uuid(),'B','S','test@example.invalid.example.net','b','email') RETURNING id`)
	e.get(&sub, `INSERT INTO subscribers (uuid, email, name, status) VALUES (gen_random_uuid(), 'bf@example.invalid.example.net', 'P', 'enabled') RETURNING id`)

	// campaign, source: A/api x2, A/ses, B/api, no campaign/api.
	seed := func() {
		e.db.MustExec(`DELETE FROM bounces`)
		for _, r := range []struct {
			camp   any
			source string
		}{{campA, "api"}, {campA, "api"}, {campA, "ses"}, {campB, "api"}, {nil, "api"}} {
			e.db.MustExec(`INSERT INTO bounces (subscriber_id, campaign_id, type, source, meta) VALUES ($1, $2, 'soft', $3, '{}')`, sub, r.camp, r.source)
		}
	}
	total := func() int {
		var n int
		e.get(&n, `SELECT COUNT(*) FROM bounces`)
		return n
	}
	// delRaw sends DELETE /api/bounces?raw and returns the status and the message of the error
	// (empty on success): the wording is pinned so a change to how the filter is read cannot
	// change what the screen is told.
	delRaw := func(raw string) (int, string) {
		req := httptest.NewRequest(http.MethodDelete, "/api/bounces?"+raw, nil)
		c := echo.New().NewContext(req, httptest.NewRecorder())
		c.Set(auth.UserHTTPCtxKey, e.as(e.superAdmin)) // the route always has a user (LST-73)
		if err := e.a.DeleteBounces(c); err != nil {
			he, ok := err.(*echo.HTTPError)
			if !ok {
				t.Fatal(err)
			}
			return he.Code, fmt.Sprint(he.Message)
		}
		return http.StatusOK, ""
	}
	del := func(q url.Values) (int, string) { return delRaw(q.Encode()) }
	badCamp := e.a.i18n.Ts("globals.messages.invalidID", "error", "campaign_id")
	badSource := e.a.i18n.Ts("globals.messages.invalidFields", "name", "source")
	badQuery := e.a.i18n.Ts("globals.messages.invalidFields", "name", "query")
	needIDs := e.a.i18n.Ts("globals.messages.invalidID")
	camp := func(id int) url.Values { return url.Values{"all": {"true"}, "campaign_id": {itoa(id)}} }

	for _, c := range []struct {
		name string
		q    url.Values
		code int
		msg  string
		left int
	}{
		{"no filter still deletes everything", url.Values{"all": {"true"}}, 200, "", 0},
		{"campaign filter", camp(campA), 200, "", 2},
		{"source filter", url.Values{"all": {"true"}, "source": {"api"}}, 200, "", 1},
		{"campaign and source", url.Values{"all": {"true"}, "campaign_id": {itoa(campA)}, "source": {"api"}}, 200, "", 3},
		{"other campaign", camp(campB), 200, "", 4},
		{"unknown campaign deletes nothing", camp(campB + 1000), 200, "", 5},
		{"unreadable campaign is refused, nothing deleted", url.Values{"all": {"true"}, "campaign_id": {"abc"}}, 400, badCamp, 5},
		{"zero campaign is refused, nothing deleted", url.Values{"all": {"true"}, "campaign_id": {"0"}}, 400, badCamp, 5},
		{"empty campaign is refused, nothing deleted", url.Values{"all": {"true"}, "campaign_id": {""}}, 400, badCamp, 5},
		{"empty source is refused, nothing deleted", url.Values{"all": {"true"}, "source": {""}}, 400, badSource, 5},
		{"two campaigns are refused, nothing deleted", url.Values{"all": {"true"}, "campaign_id": {itoa(campA), itoa(campB)}}, 400, badCamp, 5},
		{"two sources are refused, nothing deleted", url.Values{"all": {"true"}, "source": {"api", "ses"}}, 400, badSource, 5},
		{"filter without all deletes nothing and wants ids", url.Values{"campaign_id": {itoa(campA)}}, 400, needIDs, 5},
	} {
		seed()
		if code, msg := del(c.q); code != c.code || msg != c.msg || total() != c.left {
			t.Errorf("%s: code %d %q (want %d %q), %d bounces left (want %d)", c.name, code, msg, c.code, c.msg, total(), c.left)
		}
	}

	// The core call itself: all = true with ids given still deletes by the filter only.
	seed()
	var campBRows []int
	if err := e.db.Select(&campBRows, `SELECT id FROM bounces WHERE campaign_id = $1`, campB); err != nil {
		t.Fatal(err)
	}
	if err := e.a.core.DeleteBouncesFiltered(campBRows, true, campA, "ses"); err != nil {
		t.Fatal(err)
	}
	if total() != 4 {
		t.Errorf("all with ids and a filter: %d left (want 4: only A/ses deleted)", total())
	}

	// A filter that is not encoded right is dropped by URL.Query() without a word: it must not
	// read as "no filter". These are built by hand, url.Values.Encode() never writes them.
	for _, raw := range []string{
		"all=true&campaign_id=%zz",
		"all=true&campaign_id=1%",
		"all=true&source=%zz",
		"all=true&source=a%2",
		"all=true&campaign_id=7;x=1",
		"campaign_id=%zz&all=true",
		"all=true&campaign_id=%zz&source=ses",
	} {
		seed()
		if code, msg := delRaw(raw); code != 400 || msg != badQuery || total() != 5 {
			t.Errorf("%s: code %d %q (want 400 %q), %d bounces left (want 5)", raw, code, msg, badQuery, total())
		}
	}
	// By id, a pair that is not encoded right is still ignored as before.
	seed()
	var first []int
	if err := e.db.Select(&first, `SELECT id FROM bounces ORDER BY id LIMIT 1`); err != nil {
		t.Fatal(err)
	}
	if code, _ := delRaw("id=" + itoa(first[0]) + "&campaign_id=%zz"); code != 200 || total() != 4 {
		t.Errorf("by id with a bad pair: code %d, %d left (want 4)", code, total())
	}

	// Ids given with a filter: the ids win, the filter only narrows "all".
	seed()
	var ids []int
	if err := e.db.Select(&ids, `SELECT id FROM bounces WHERE campaign_id = $1 ORDER BY id LIMIT 1`, campB); err != nil {
		t.Fatal(err)
	}
	if code, _ := del(url.Values{"id": {itoa(ids[0])}, "campaign_id": {itoa(campA)}}); code != 200 || total() != 4 {
		t.Errorf("by id: code %d, %d left (want 4)", code, total())
	}
	// Without "all" the filters are not read at all, so what worked before still works.
	for _, f := range []url.Values{{"campaign_id": {"0"}}, {"campaign_id": {""}}, {"campaign_id": {"abc"}}, {"source": {""}}} {
		seed()
		ids = nil
		if err := e.db.Select(&ids, `SELECT id FROM bounces ORDER BY id LIMIT 1`); err != nil {
			t.Fatal(err)
		}
		q := url.Values{"id": {itoa(ids[0])}}
		for k, v := range f {
			q[k] = v
		}
		if code, _ := del(q); code != 200 || total() != 4 {
			t.Errorf("by id with %v: code %d, %d left (want 4)", f, code, total())
		}
	}
}

// LST-107: "select all, block" on a bounces screen that is filtered by campaign or source blocks
// the people who have a bounce inside the filter, not everybody who ever bounced.
func TestBlocklistAllBouncedStaysInsideFilter(t *testing.T) {
	e := newRulesEnv(t)
	var campA, campB int
	e.get(&campA, `INSERT INTO campaigns(uuid,name,subject,from_email,body,messenger) VALUES(gen_random_uuid(),'A','S','test@example.invalid.example.net','b','email') RETURNING id`)
	e.get(&campB, `INSERT INTO campaigns(uuid,name,subject,from_email,body,messenger) VALUES(gen_random_uuid(),'B','S','test@example.invalid.example.net','b','email') RETURNING id`)

	// Five people on one list. Bounces: p1 A/api, p2 A/ses, p3 B/api, p4 no campaign/api, p5 none.
	p := make([]int, 5)
	for i := range p {
		p[i] = e.person("bl"+itoa(i+1), e.aList, "confirmed")
	}
	e.db.MustExec(`DELETE FROM bounces`)
	for _, r := range []struct {
		who    int
		camp   any
		source string
	}{{p[0], campA, "api"}, {p[1], campA, "ses"}, {p[2], campB, "api"}, {p[3], nil, "api"}} {
		e.db.MustExec(`INSERT INTO bounces (subscriber_id, campaign_id, type, source, meta) VALUES ($1, $2, 'soft', $3, '{}')`, r.who, r.camp, r.source)
	}
	reset := func() {
		e.db.MustExec(`UPDATE subscribers SET status = 'enabled' WHERE id = ANY($1)`, pq.Array(p))
		e.db.MustExec(`UPDATE subscriber_lists SET status = 'confirmed' WHERE subscriber_id = ANY($1)`, pq.Array(p))
		e.db.MustExec(`DELETE FROM axm_audit_log WHERE action = 'subscriber.blocklist'`)
		for i, id := range p {
			var n int
			e.get(&n, `SELECT COUNT(*) FROM subscribers s JOIN subscriber_lists sl ON sl.subscriber_id = s.id
				WHERE s.id = $1 AND s.status = 'enabled' AND sl.status = 'confirmed'`, id)
			if n != 1 {
				t.Fatalf("reset: p%d is not enabled and confirmed", i+1)
			}
		}
	}
	put := func(raw string) (int, string) {
		req := httptest.NewRequest(http.MethodPut, "/api/bounces/blocklist?"+raw, nil)
		c := echo.New().NewContext(req, httptest.NewRecorder())
		c.Set(auth.UserHTTPCtxKey, e.as(e.superAdmin))
		if err := e.a.BlocklistBouncedSubscribers(c); err != nil {
			he, ok := err.(*echo.HTTPError)
			if !ok {
				t.Fatal(err)
			}
			return he.Code, fmt.Sprint(he.Message)
		}
		return http.StatusOK, ""
	}
	// who is blocked after the request: blocked people are blocklisted and unsubscribed from the
	// list, everybody else is enabled and still confirmed.
	check := func(name string, blocked ...int) {
		t.Helper()
		want := map[int]bool{}
		for _, i := range blocked {
			want[p[i-1]] = true
		}
		for i, id := range p {
			var st, sl string
			e.get(&st, `SELECT status::TEXT FROM subscribers WHERE id = $1`, id)
			e.get(&sl, `SELECT status::TEXT FROM subscriber_lists WHERE subscriber_id = $1`, id)
			ws, wl := "enabled", "confirmed"
			if want[id] {
				ws, wl = "blocklisted", "unsubscribed"
			}
			if st != ws || sl != wl {
				t.Errorf("%s: p%d is %s / %s, want %s / %s", name, i+1, st, sl, ws, wl)
			}
		}
	}

	camp := func(id int) string { return "campaign_id=" + itoa(id) }
	for _, c := range []struct {
		name    string
		raw     string
		blocked []int
		filter  map[string]any
	}{
		{"no filter blocks everybody who bounced", "", []int{1, 2, 3, 4}, nil},
		{"campaign filter", camp(campA), []int{1, 2}, map[string]any{"campaign_id": float64(campA)}},
		{"source filter", "source=api", []int{1, 3, 4}, map[string]any{"source": "api"}},
		{"campaign and source", camp(campA) + "&source=ses", []int{2}, map[string]any{"campaign_id": float64(campA), "source": "ses"}},
		{"unknown campaign blocks nobody", camp(campB + 1000), nil, map[string]any{"campaign_id": float64(campB + 1000)}},
		{"unknown source blocks nobody", "source=nope", nil, map[string]any{"source": "nope"}},
	} {
		reset()
		if code, msg := put(c.raw); code != 200 {
			t.Errorf("%s: code %d %q", c.name, code, msg)
			continue
		}
		check(c.name, c.blocked...)
		rows := e.audits("action = 'subscriber.blocklist'")
		if len(rows) != 1 || rows[0].Count == nil || *rows[0].Count != len(c.blocked) {
			t.Errorf("%s: audit %+v, want one row with count %d", c.name, rows, len(c.blocked))
			continue
		}
		var detail map[string]any
		json.Unmarshal(rows[0].Detail, &detail)
		if detail["via"] != "bounces" {
			t.Errorf("%s: audit detail %v", c.name, detail)
		}
		for _, k := range []string{"campaign_id", "source"} {
			if detail[k] != c.filter[k] {
				t.Errorf("%s: audit detail %s = %v, want %v", c.name, k, detail[k], c.filter[k])
			}
		}
	}

	// A filter that cannot be read is refused with the wording the delete uses, and nobody is
	// blocked: it must never read as "no filter".
	badCamp := e.a.i18n.Ts("globals.messages.invalidID", "error", "campaign_id")
	badSource := e.a.i18n.Ts("globals.messages.invalidFields", "name", "source")
	badQuery := e.a.i18n.Ts("globals.messages.invalidFields", "name", "query")
	for _, c := range []struct{ raw, msg string }{
		{"campaign_id=abc", badCamp},
		{"campaign_id=0", badCamp},
		{"campaign_id=", badCamp},
		{"campaign_id=" + itoa(campA) + "&campaign_id=" + itoa(campB), badCamp},
		{"source=", badSource},
		{"source=api&source=ses", badSource},
		{"campaign_id=%zz", badQuery},
		{"campaign_id=1%", badQuery},
		{"source=%zz", badQuery},
		{"source=a%2", badQuery},
		{"campaign_id=7;x=1", badQuery},
		{"source=api&campaign_id=%zz", badQuery},
	} {
		reset()
		if code, msg := put(c.raw); code != 400 || msg != c.msg {
			t.Errorf("?%s: code %d %q (want 400 %q)", c.raw, code, msg, c.msg)
		}
		check("refused ?" + c.raw)
		if rows := e.audits("action = 'subscriber.blocklist'"); len(rows) != 0 {
			t.Errorf("?%s: a refused request wrote an audit row: %+v", c.raw, rows)
		}
	}
}
