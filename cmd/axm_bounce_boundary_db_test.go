package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/core"
	"github.com/lib/pq"
)

// LST-73: a user who may not manage all lists deletes or blocks only the bounces of people
// who are on no list outside their own. Reading stays company-wide.

type bounceEnv struct {
	*boundaryEnv
	none int // a subscriber with no subscription at all
}

// newBounceEnv adds two bounces to every subscriber of the boundary environment: one from the
// API and one from SES. Locked for the team 가 member (ua): s2, s3, s4.
func newBounceEnv(t *testing.T) *bounceEnv {
	e := &bounceEnv{boundaryEnv: newBoundaryEnv(t)}
	e.none = e.person("none")
	e.db.MustExec(`DELETE FROM bounces`)
	e.seed()
	return e
}

func (e *bounceEnv) seed() {
	e.db.MustExec(`DELETE FROM bounces`)
	for _, id := range []int{e.s1, e.s2, e.s3, e.s4, e.s5, e.s6, e.none} {
		e.db.MustExec(`INSERT INTO bounces (subscriber_id, type, source) VALUES ($1, 'hard', 'api'), ($1, 'soft', 'ses')`, id)
	}
}

func (e *bounceEnv) left(id int) int {
	var n int
	e.get(&n, `SELECT COUNT(*) FROM bounces WHERE subscriber_id = $1`, id)
	return n
}

// bounceIDs are the IDs of the bounces of the subscribers.
func (e *bounceEnv) bounceIDs(subs ...int) []int {
	out := []int{}
	for _, s := range subs {
		var ids []int
		if err := e.db.Select(&ids, `SELECT id FROM bounces WHERE subscriber_id = $1 ORDER BY id`, s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, ids...)
	}
	return out
}

func idQuery(prefix string, ids []int) string {
	q := prefix
	for _, id := range ids {
		q += "&id=" + strconv.Itoa(id)
	}
	return q
}

type bounceResp struct{ Done, Skipped int }

func parseResp(t *testing.T, data json.RawMessage) (bounceResp, bool) {
	var r bounceResp
	if err := json.Unmarshal(data, &r); err != nil {
		return r, false
	}
	return r, true
}

func TestBounceDeleteStaysInsideTheTeam(t *testing.T) {
	e := newBounceEnv(t)
	ua := e.as(e.ua)
	locked := map[int]bool{e.s2: true, e.s3: true, e.s4: true}

	// One bounce at a time: a locked person's bounce is refused, the others are deleted.
	for _, id := range []int{e.s1, e.s2, e.s3, e.s4, e.s5, e.s6, e.none} {
		b := e.bounceIDs(id)[0]
		want := 200
		if locked[id] {
			want = http.StatusForbidden
		}
		if code, _ := e.call(e.a.DeleteBounce, ua, "DELETE", "/x", itoa(b), ""); code != want {
			t.Fatalf("delete one bounce of %d: %d, want %d", id, code, want)
		}
		wantLeft := 1
		if locked[id] {
			wantLeft = 2
		}
		if got := e.left(id); got != wantLeft {
			t.Fatalf("bounces of %d left: %d, want %d", id, got, wantLeft)
		}
	}

	// By ID, all or nothing: one locked person refuses the whole request.
	e.seed()
	mixed := e.bounceIDs(e.s1, e.s2, e.s5)
	if code, _ := e.call(e.a.DeleteBounces, ua, "DELETE", idQuery("/x?", mixed), "", ""); code != http.StatusForbidden {
		t.Fatalf("mixed ids: %d, want 403", code)
	}
	for _, id := range []int{e.s1, e.s2, e.s5} {
		if e.left(id) != 2 {
			t.Fatalf("a refused request deleted bounces of %d", id)
		}
	}
	// Only own people: all deleted, and the answer says so.
	own := e.bounceIDs(e.s1, e.s5, e.s6, e.none)
	code, data := e.call(e.a.DeleteBounces, ua, "DELETE", idQuery("/x?", own), "", "")
	if r, ok := parseResp(t, data); code != 200 || !ok || r.Done != len(own) || r.Skipped != 0 {
		t.Fatalf("own ids: %d %s", code, data)
	}
	for _, id := range []int{e.s1, e.s5, e.s6, e.none} {
		if e.left(id) != 0 {
			t.Fatalf("bounces of %d left: %d", id, e.left(id))
		}
	}
	// A bounce that does not exist is nobody's: nothing happens, nothing fails.
	if code, _ := e.call(e.a.DeleteBounces, ua, "DELETE", "/x?id=999999", "", ""); code != 200 {
		t.Fatalf("unknown id: %d", code)
	}

	// "Select all": the bounces of locked people are left out and counted.
	e.seed()
	code, data = e.call(e.a.DeleteBounces, ua, "DELETE", "/x?all=true", "", "")
	r, ok := parseResp(t, data)
	if code != 200 || !ok || r.Done != 8 || r.Skipped != 6 {
		t.Fatalf("all: %d %s, want done 8 skipped 6", code, data)
	}
	for _, id := range []int{e.s1, e.s5, e.s6, e.none} {
		if e.left(id) != 0 {
			t.Fatalf("all: bounces of %d left: %d", id, e.left(id))
		}
	}
	for id := range locked {
		if e.left(id) != 2 {
			t.Fatalf("all: bounces of locked %d: %d, want 2", id, e.left(id))
		}
	}

	// The filter of the screen still narrows it (LST-70): only the SES bounces of own people.
	e.seed()
	code, data = e.call(e.a.DeleteBounces, ua, "DELETE", "/x?all=true&source=ses", "", "")
	r, ok = parseResp(t, data)
	if code != 200 || !ok || r.Done != 4 || r.Skipped != 3 {
		t.Fatalf("all, source: %d %s, want done 4 skipped 3", code, data)
	}
	if e.left(e.s1) != 1 || e.left(e.s2) != 2 {
		t.Fatalf("all, source: left %d / %d, want 1 / 2", e.left(e.s1), e.left(e.s2))
	}

	// Somebody who only reads every list (lists:get_all) is not an administrator either.
	// A person with a subscription on a list nobody on the user's team manages is locked.
	e.seed()
	other := e.person("other-team-only", e.bList, "confirmed")
	e.db.MustExec(`INSERT INTO bounces (subscriber_id, type, source) VALUES ($1, 'hard', 'api')`, other)
	if code, _ := e.call(e.a.DeleteBounce, ua, "DELETE", "/x", itoa(e.bounceIDs(other)[0]), ""); code != http.StatusForbidden {
		t.Fatalf("a bounce of the other team's person: %d, want 403", code)
	}
}

func TestBounceDeleteByAdministrator(t *testing.T) {
	e := newBounceEnv(t)
	for name, user := range map[string]int{"administrator": e.admin, "super admin": e.superAdmin} {
		e.seed()
		admin := e.as(user)
		code, data := e.call(e.a.DeleteBounces, admin, "DELETE", idQuery("/x?", e.bounceIDs(e.s2, e.s3, e.s4)), "", "")
		if code != 200 || string(data) != "true" {
			t.Fatalf("%s by id: %d %s, want 200 true", name, code, data)
		}
		if e.left(e.s2)+e.left(e.s3)+e.left(e.s4) != 0 {
			t.Fatalf("%s: bounces left after delete by id", name)
		}
		if code, data = e.call(e.a.DeleteBounce, admin, "DELETE", "/x", itoa(e.bounceIDs(e.s5)[0]), ""); code != 200 || string(data) != "true" {
			t.Fatalf("%s one: %d %s", name, code, data)
		}
		if code, data = e.call(e.a.DeleteBounces, admin, "DELETE", "/x?all=true", "", ""); code != 200 || string(data) != "true" {
			t.Fatalf("%s all: %d %s", name, code, data)
		}
		var n int
		e.get(&n, `SELECT COUNT(*) FROM bounces`)
		if n != 0 {
			t.Fatalf("%s: %d bounces left, want 0", name, n)
		}
	}
}

func TestBounceBlocklistAllStaysInsideTheTeam(t *testing.T) {
	e := newBounceEnv(t)
	ua := e.as(e.ua)
	status := func(id int) string { return e.row(id).Status }

	code, data := e.call(e.a.BlocklistBouncedSubscribers, ua, "PUT", "/x", "", "")
	r, ok := parseResp(t, data)
	if code != 200 || !ok || r.Done != 4 || r.Skipped != 3 {
		t.Fatalf("block all: %d %s, want done 4 skipped 3", code, data)
	}
	for _, id := range []int{e.s1, e.s5, e.s6, e.none} {
		if status(id) != "blocklisted" {
			t.Fatalf("subscriber %d: %s, want blocklisted", id, status(id))
		}
	}
	for _, id := range []int{e.s2, e.s3, e.s4} {
		if status(id) != "enabled" {
			t.Fatalf("locked subscriber %d: %s, want enabled", id, status(id))
		}
	}
	// The blocked people's subscriptions are unsubscribed, the locked person's are untouched.
	e.wantLists(e.s1, "blocked person", "A1:unsubscribed")
	e.wantLists(e.s2, "locked person", "A1:confirmed", "B1:confirmed")
	// The audit row says how many and how many were left out.
	rows := e.audits("action = 'subscriber.blocklist'")
	if len(rows) != 1 || rows[0].Count == nil || *rows[0].Count != 4 || string(rows[0].Detail) == "" {
		t.Fatalf("audit: %+v", rows)
	}
	var detail map[string]any
	json.Unmarshal(rows[0].Detail, &detail)
	if detail["skipped_shared"] != float64(3) || detail["via"] != "bounces" {
		t.Fatalf("audit detail: %v", detail)
	}

	// An administrator blocks everybody who bounced, as before.
	e.db.MustExec(`UPDATE subscribers SET status = 'enabled'`)
	code, data = e.call(e.a.BlocklistBouncedSubscribers, e.as(e.admin), "PUT", "/x", "", "")
	if code != 200 || string(data) != "true" {
		t.Fatalf("administrator: %d %s", code, data)
	}
	for _, id := range []int{e.s1, e.s2, e.s3, e.s4, e.s5, e.s6, e.none} {
		if status(id) != "blocklisted" {
			t.Fatalf("administrator: subscriber %d: %s", id, status(id))
		}
	}
}

// The bounce list is still read by everybody who may read bounces.
func TestBounceReadStaysCompanyWide(t *testing.T) {
	e := newBounceEnv(t)
	code, data := e.call(e.a.GetBounces, e.as(e.ua), "GET", "/x?per_page=all", "", "")
	var page struct {
		Total int `json:"total"`
	}
	json.Unmarshal(data, &page)
	if code != 200 || page.Total != 14 {
		t.Fatalf("read: %d total %d, want 14", code, page.Total)
	}
}

// "Block everyone who bounced" reads who has bounces before it takes the locks. Somebody whose
// last bounce is cleared in that gap (and who was set right again) is not blocked.
func TestBounceBlocklistAllLooksAgainUnderTheLocks(t *testing.T) {
	e := newBounceEnv(t)
	ua := e.as(e.ua)
	core.AfterBouncedRead = func() {
		// s1 (own) and s2 (locked) lose their last bounce after the candidates were read.
		e.db.MustExec(`DELETE FROM bounces WHERE subscriber_id = ANY($1)`, pq.Array([]int{e.s1, e.s2}))
	}
	defer func() { core.AfterBouncedRead = nil }()

	code, data := e.call(e.a.BlocklistBouncedSubscribers, ua, "PUT", "/x", "", "")
	r, ok := parseResp(t, data)
	// Own and still bounced: s5, s6, none. Locked and still bounced: s3, s4. s1 and s2 are gone.
	if code != 200 || !ok || r.Done != 3 || r.Skipped != 2 {
		t.Fatalf("block all: %d %s, want done 3 skipped 2", code, data)
	}
	if got := e.row(e.s1).Status; got != "enabled" {
		t.Fatalf("s1 had no bounce left and is %s, want enabled", got)
	}
	for _, id := range []int{e.s5, e.s6, e.none} {
		if e.row(id).Status != "blocklisted" {
			t.Fatalf("subscriber %d: %s, want blocklisted", id, e.row(id).Status)
		}
	}
}

// Somebody else (an administrator) clears bounces after the owners were read: what is gone is
// neither counted as left out nor does it refuse a delete by ID, and "done" is what was deleted.
func TestBounceDeleteCountsOnlyWhatIsStillThere(t *testing.T) {
	e := newBounceEnv(t)
	ua := e.as(e.ua)
	defer func() { core.AfterBounceOwnersRead = nil }()

	// "Select all": the locked people s2 and s3 and the own person s1 are cleared by the
	// administrator first. Left: s4 (2, locked) is left out; s5, s6, none (6) are deleted.
	core.AfterBounceOwnersRead = func() {
		e.db.MustExec(`DELETE FROM bounces WHERE subscriber_id = ANY($1)`, pq.Array([]int{e.s1, e.s2, e.s3}))
	}
	code, data := e.call(e.a.DeleteBounces, ua, "DELETE", "/x?all=true", "", "")
	r, ok := parseResp(t, data)
	if code != 200 || !ok || r.Done != 6 || r.Skipped != 2 {
		t.Fatalf("all: %d %s, want done 6 skipped 2", code, data)
	}

	// Everything the request reached is gone already: nothing was deleted, nothing was left out.
	e.seed()
	core.AfterBounceOwnersRead = func() { e.db.MustExec(`DELETE FROM bounces`) }
	code, data = e.call(e.a.DeleteBounces, ua, "DELETE", "/x?all=true", "", "")
	r, ok = parseResp(t, data)
	if code != 200 || !ok || r.Done != 0 || r.Skipped != 0 {
		t.Fatalf("all, already gone: %d %s, want done 0 skipped 0", code, data)
	}

	// By ID: the locked person's bounces were cleared by the administrator, so nothing refuses
	// the request any more and the own person's are deleted.
	e.seed()
	mixed := e.bounceIDs(e.s1, e.s2)
	core.AfterBounceOwnersRead = func() { e.db.MustExec(`DELETE FROM bounces WHERE subscriber_id = $1`, e.s2) }
	code, data = e.call(e.a.DeleteBounces, ua, "DELETE", idQuery("/x?", mixed), "", "")
	r, ok = parseResp(t, data)
	if code != 200 || !ok || r.Done != 2 || r.Skipped != 0 {
		t.Fatalf("by id, locked ones gone: %d %s, want done 2 skipped 0", code, data)
	}

	// By ID, the locked person's bounces are still there: refused, nothing deleted.
	e.seed()
	core.AfterBounceOwnersRead = nil
	mixed = e.bounceIDs(e.s1, e.s2)
	if code, _ := e.call(e.a.DeleteBounces, ua, "DELETE", idQuery("/x?", mixed), "", ""); code != http.StatusForbidden {
		t.Fatalf("by id, locked ones there: %d, want 403", code)
	}
}

// An administrator's delete that is not committed yet when the re-count runs: the count waits
// for it and then does not see the bounces it deleted.
func TestBounceDeleteWaitsForAnUncommittedDelete(t *testing.T) {
	e := newBounceEnv(t)
	ua := e.as(e.ua)
	tx, err := e.db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`DELETE FROM bounces WHERE subscriber_id = ANY($1)`, pq.Array([]int{e.s1, e.s2})); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(700 * time.Millisecond)
		tx.Commit()
	}()
	start := time.Now()
	// s1 (own) and s2 (locked) are cleared by the administrator: left out are s3, s4 (4 records),
	// deleted are s5, s6, none (6).
	code, data := e.call(e.a.DeleteBounces, ua, "DELETE", "/x?all=true", "", "")
	r, ok := parseResp(t, data)
	if code != 200 || !ok || r.Done != 6 || r.Skipped != 4 {
		t.Fatalf("all: %d %s, want done 6 skipped 4", code, data)
	}
	if time.Since(start) < 600*time.Millisecond {
		t.Fatalf("the delete did not wait for the uncommitted delete (%v)", time.Since(start))
	}
}

// An administrator's delete that comes after the re-count waits for the transaction (the bounce
// rows are locked), so the counts of the answer are what was there when they were taken.
func TestBounceDeleteHoldsTheBouncesUntilItIsDone(t *testing.T) {
	e := newBounceEnv(t)
	ua := e.as(e.ua)
	done := make(chan struct{})
	core.AfterBounceRecount = func() {
		go func() {
			e.db.MustExec(`DELETE FROM bounces WHERE subscriber_id = ANY($1)`, pq.Array([]int{e.s1, e.s2}))
			close(done)
		}()
		select {
		case <-done:
			t.Error("a bounce was deleted while the delete held its rows")
		case <-time.After(700 * time.Millisecond):
		}
	}
	defer func() { core.AfterBounceRecount = nil }()

	code, data := e.call(e.a.DeleteBounces, ua, "DELETE", "/x?all=true", "", "")
	r, ok := parseResp(t, data)
	if code != 200 || !ok || r.Done != 8 || r.Skipped != 6 {
		t.Fatalf("all: %d %s, want done 8 skipped 6", code, data)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the administrator's delete never went through")
	}
	if e.left(e.s2) != 0 {
		t.Fatalf("the administrator's delete did not run: %d bounces of s2 left", e.left(e.s2))
	}
}

// Clearing a bounce does not lock the subscriber, so the re-check also locks the bounce rows:
// an administrator's delete in the gap before the blocklist waits until it is done, instead of
// leaving a person with no bounce blocked.
func TestBounceBlocklistAllHoldsTheBouncesUntilItIsDone(t *testing.T) {
	e := newBounceEnv(t)
	ua := e.as(e.ua)
	done := make(chan struct{})
	core.AfterBouncedRecheck = func() {
		go func() {
			e.db.MustExec(`DELETE FROM bounces WHERE subscriber_id = $1`, e.s1)
			close(done)
		}()
		select {
		case <-done:
			t.Error("a bounce was deleted while the blocklist held its rows")
		case <-time.After(700 * time.Millisecond):
		}
	}
	defer func() { core.AfterBouncedRecheck = nil }()

	if code, _ := e.call(e.a.BlocklistBouncedSubscribers, ua, "PUT", "/x", "", ""); code != 200 {
		t.Fatalf("block all: %d", code)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the delete never went through after the blocklist finished")
	}
	// The delete came after the blocklist: s1 was blocked while it still had its bounces.
	if got := e.row(e.s1).Status; got != "blocklisted" {
		t.Fatalf("s1: %s, want blocklisted (it had bounces when it was blocked)", got)
	}
	if e.left(e.s1) != 0 {
		t.Fatalf("the delete did not run: %d bounces left", e.left(e.s1))
	}
}

// LST-107: without lists:manage_all, "block all" on a filtered bounces screen blocks the people
// who have a bounce inside the filter and are not locked, and counts the locked ones among
// those only. The filter is applied to the first read of the people and again under the locks.
func TestBounceBlocklistAllStaysInsideFilter(t *testing.T) {
	e := newBounceEnv(t)
	ua := e.as(e.ua)
	var campC, campD int
	e.get(&campC, `INSERT INTO campaigns(uuid,name,subject,from_email,body,messenger) VALUES(gen_random_uuid(),'C','S','test@example.invalid.example.net','b','email') RETURNING id`)
	e.get(&campD, `INSERT INTO campaigns(uuid,name,subject,from_email,body,messenger) VALUES(gen_random_uuid(),'D','S','test@example.invalid.example.net','b','email') RETURNING id`)
	// The default bounces (api and ses, no campaign) plus: s1 C/x, s2 (locked) C/x, s5 D/x,
	// s6 no campaign/x.
	seed := func() {
		e.seed()
		for _, r := range []struct {
			who  int
			camp any
		}{{e.s1, campC}, {e.s2, campC}, {e.s5, campD}, {e.s6, nil}} {
			e.db.MustExec(`INSERT INTO bounces (subscriber_id, campaign_id, type, source, meta) VALUES ($1, $2, 'soft', 'x', '{}')`, r.who, r.camp)
		}
	}
	all := []int{e.s1, e.s2, e.s3, e.s4, e.s5, e.s6, e.none}

	// The subscribers and subscriptions as the environment made them (s4's B1 is unsubscribed
	// from the start): every case begins from this.
	type sub struct {
		ID     int
		Status string
	}
	type subscription struct {
		Sub, List int
		Status    string
	}
	var subs []sub
	var subscriptions []subscription
	if err := e.db.Select(&subs, `SELECT id AS "id", status::TEXT AS "status" FROM subscribers WHERE id = ANY($1)`, pq.Array(all)); err != nil {
		t.Fatal(err)
	}
	rows, err := e.db.Query(`SELECT subscriber_id, list_id, status::TEXT FROM subscriber_lists WHERE subscriber_id = ANY($1)`, pq.Array(all))
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s subscription
		if err := rows.Scan(&s.Sub, &s.List, &s.Status); err != nil {
			t.Fatal(err)
		}
		subscriptions = append(subscriptions, s)
	}
	rows.Close()
	restore := func() {
		for _, s := range subs {
			e.db.MustExec(`UPDATE subscribers SET status = $2::subscriber_status WHERE id = $1`, s.ID, s.Status)
		}
		for _, s := range subscriptions {
			e.db.MustExec(`UPDATE subscriber_lists SET status = $3::subscription_status WHERE subscriber_id = $1 AND list_id = $2`, s.Sub, s.List, s.Status)
		}
		e.db.MustExec(`DELETE FROM axm_audit_log WHERE action = 'subscriber.blocklist'`)
		seed()
		for _, s := range subs {
			if got := e.row(s.ID).Status; got != s.Status {
				t.Fatalf("restore: subscriber %d is %s, want %s", s.ID, got, s.Status)
			}
		}
	}

	var candidates []int
	var called bool
	core.AfterBouncedCandidates = func(ids []int) {
		called = true
		candidates = append([]int{}, ids...)
		sort.Ints(candidates)
	}
	defer func() { core.AfterBouncedCandidates, core.AfterBouncedRead = nil, nil }()

	for _, c := range []struct {
		name       string
		raw        string
		gap        func() // what happens between the first read and the locks
		candidates []int
		done, skip int
		blocked    []int
	}{
		{"source only", "source=x", nil,
			[]int{e.s1, e.s2, e.s5, e.s6}, 3, 1, []int{e.s1, e.s5, e.s6}},
		{"campaign only (the source is the same x for everybody)", "campaign_id=" + itoa(campC), nil,
			[]int{e.s1, e.s2}, 1, 1, []int{e.s1}},
		{"campaign and source", "campaign_id=" + itoa(campD) + "&source=x", nil,
			[]int{e.s5}, 1, 0, []int{e.s5}},
		{"campaign with a source it has no bounce of", "campaign_id=" + itoa(campC) + "&source=api", nil,
			[]int{}, 0, 0, nil},
		{"no filter is everybody who bounced", "", nil,
			all, 4, 3, []int{e.s1, e.s5, e.s6, e.none}},
		{"the last bounce of the campaign is cleared in the gap", "campaign_id=" + itoa(campC),
			func() { e.db.MustExec(`DELETE FROM bounces WHERE subscriber_id = $1 AND campaign_id = $2`, e.s1, campC) },
			[]int{e.s1, e.s2}, 0, 1, nil},
		{"the last bounce of the source is cleared in the gap", "source=x",
			func() { e.db.MustExec(`DELETE FROM bounces WHERE subscriber_id = $1 AND source = 'x'`, e.s6) },
			[]int{e.s1, e.s2, e.s5, e.s6}, 2, 1, []int{e.s1, e.s5}},
	} {
		restore()
		candidates, called = nil, false
		core.AfterBouncedRead = c.gap
		code, data := e.call(e.a.BlocklistBouncedSubscribers, ua, "PUT", "/x?"+c.raw, "", "")
		r, ok := parseResp(t, data)
		if code != 200 || !ok || r.Done != c.done || r.Skipped != c.skip {
			t.Errorf("%s: %d %s, want done %d skipped %d", c.name, code, data, c.done, c.skip)
		}
		if !called || fmt.Sprint(candidates) != fmt.Sprint(c.candidates) {
			t.Errorf("%s: the first read found %v (read: %v), want %v", c.name, candidates, called, c.candidates)
		}
		want := map[int]bool{}
		for _, id := range c.blocked {
			want[id] = true
		}
		for _, id := range all {
			st := e.row(id).Status
			if want[id] != (st == "blocklisted") {
				t.Errorf("%s: subscriber %d is %s (blocked wanted: %v)", c.name, id, st, want[id])
			}
		}
		audit := e.audits("action = 'subscriber.blocklist'")
		if len(audit) != 1 || audit[0].Count == nil || *audit[0].Count != c.done {
			t.Errorf("%s: audit %+v, want one row with count %d", c.name, audit, c.done)
		}
	}
	core.AfterBouncedRead = nil

	// A filter that cannot be read is refused before the core is reached: nobody changes.
	for _, raw := range []string{"campaign_id=abc", "campaign_id=0", "source=", "campaign_id=%zz"} {
		restore()
		candidates, called = nil, false
		if code, _ := e.call(e.a.BlocklistBouncedSubscribers, ua, "PUT", "/x?"+raw, "", ""); code != http.StatusBadRequest {
			t.Errorf("?%s: %d, want 400", raw, code)
		}
		if called {
			t.Errorf("?%s: the request reached the core", raw)
		}
		for _, id := range all {
			if st := e.row(id).Status; st == "blocklisted" {
				t.Errorf("?%s: subscriber %d was blocklisted", raw, id)
			}
		}
	}
}
