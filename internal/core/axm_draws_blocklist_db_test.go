package core

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"
)

// LST-109: adding people by query to a list must skip blocklisted people. A forced
// 'unsubscribed' row for a blocklisted person is read by the draw unsubscribe sync as
// the person's own unsubscribe and spreads to the source list.

// dump is every subscription row with its update time, so a test can tell nothing moved.
func (e *drawEnv) dump() string {
	var rows []struct {
		Sub, List int
		Status    string
		At        time.Time
	}
	if err := e.db.Select(&rows, `SELECT subscriber_id AS sub, list_id AS list, status::text AS status, updated_at AS at FROM subscriber_lists ORDER BY 1, 2`); err != nil {
		e.t.Fatal(err)
	}
	var sb strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&sb, "%d/%d=%s@%s\n", r.Sub, r.List, r.Status, r.At.Format(time.RFC3339Nano))
	}
	return sb.String()
}

func (e *drawEnv) status(list, sub int) string {
	var s string
	e.db.Get(&s, `SELECT COALESCE((SELECT status::text FROM subscriber_lists WHERE list_id=$1 AND subscriber_id=$2),'none')`, list, sub)
	return s
}

// bounceBlock is how a hard bounce blocks a person: the status changes and the
// subscriptions stay as they are.
func (e *drawEnv) bounceBlock(sub int) {
	e.db.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, sub)
}

func (e *drawEnv) only(sub int) string { return fmt.Sprintf("subscribers.id = %d", sub) }

func (e *drawEnv) mustDump(want string, what string) {
	e.t.Helper()
	if got := e.dump(); got != want {
		e.t.Fatalf("%s: subscriptions changed\nbefore:\n%s\nafter:\n%s", what, want, got)
	}
}

// A blocklisted person on a drawn list is not added to another drawn list of the same
// source, and the source and the first drawn list keep their subscription. A later
// unsubscribe by an admin does not break that.
func TestBulkAddSkipsBlocklistedKeepsSource(t *testing.T) {
	e := newDrawEnv(t)
	src := e.list("S", "single")
	e.subs(src, 10, "confirmed", `{}`)
	g1, _, err := e.draw(src, count(4))
	if err != nil {
		t.Fatal(err)
	}
	g2, _, err := e.draw(src, count(4))
	if err != nil {
		t.Fatal(err)
	}
	p := e.members(g1.ID)[0]
	e.bounceBlock(p)
	before := e.dump()
	if err := e.c.AddSubscriptionsByQuery("", e.only(p), nil, []int{g2.ID}, "confirmed", ""); err != nil {
		t.Fatal(err)
	}
	e.mustDump(before, "add")
	if e.status(g2.ID, p) != "none" || e.status(src, p) != "confirmed" || e.status(g1.ID, p) != "confirmed" {
		t.Fatalf("g2 %s src %s g1 %s", e.status(g2.ID, p), e.status(src, p), e.status(g1.ID, p))
	}
	// The admin unsubscribes the person from that list: nothing to change, nothing spreads.
	if err := e.c.UnsubscribeListsByQuery("", e.only(p), nil, []int{g2.ID}, ""); err != nil {
		t.Fatal(err)
	}
	e.mustDump(before, "admin unsubscribe")
}

// A blocklisted person on a drawn list of a dynamic source, added to a list that has
// nothing to do with it: the dynamic source's base lists stay, and no exclusion row appears.
func TestBulkAddSkipsBlocklistedUnrelatedList(t *testing.T) {
	e := newDrawEnv(t)
	b1, b2 := e.list("B1", "single"), e.list("B2", "single")
	x := e.list("X", "single")
	for _, id := range e.subs(b1, 6, "confirmed", `{"plan":"pro"}`) {
		e.join(b2, id, "confirmed")
	}
	ds := testList(e.db, testFilter("lists", []int{b1, b2}), "single")
	g, _, err := e.draw(ds, count(3))
	if err != nil {
		t.Fatal(err)
	}
	q := e.members(g.ID)[0]
	e.bounceBlock(q)
	before := e.dump()
	if err := e.c.AddSubscriptionsByQuery("", e.only(q), nil, []int{x}, "confirmed", ""); err != nil {
		t.Fatal(err)
	}
	e.mustDump(before, "add")
	if e.status(x, q) != "none" || e.status(ds, q) != "none" {
		t.Fatalf("x %s ds %s", e.status(x, q), e.status(ds, q))
	}
}

// A blocklisted person who is a candidate of a dynamic source but is not on its drawn
// list is added to the drawn list: nothing happens to the base lists.
func TestBulkAddSkipsBlocklistedDynamicDrawn(t *testing.T) {
	e := newDrawEnv(t)
	b1, b2 := e.list("B1", "single"), e.list("B2", "double")
	ids := e.subs(b1, 6, "confirmed", `{"plan":"pro"}`)
	ds := testList(e.db, testFilter("lists", []int{b1, b2}), "single")
	g, _, err := e.draw(ds, count(3))
	if err != nil {
		t.Fatal(err)
	}
	in := map[int]bool{}
	for _, id := range e.members(g.ID) {
		in[id] = true
	}
	r := 0
	for _, id := range ids {
		if !in[id] {
			r = id
			break
		}
	}
	if r == 0 {
		t.Fatal("no candidate left")
	}
	e.join(b2, r, "unconfirmed")
	e.bounceBlock(r)
	before := e.dump()
	if err := e.c.AddSubscriptionsByQuery("", e.only(r), nil, []int{g.ID}, "confirmed", ""); err != nil {
		t.Fatal(err)
	}
	e.mustDump(before, "add")
}

// One blocklisted person among others: the others are added, a later unsubscribe of one
// of them from the drawn list still reaches the source.
func TestBulkAddMixedKeepsOthers(t *testing.T) {
	e := newDrawEnv(t)
	src := e.list("S", "single")
	e.subs(src, 10, "confirmed", `{"grp":"m"}`)
	g1, _, err := e.draw(src, count(3))
	if err != nil {
		t.Fatal(err)
	}
	g2, _, err := e.draw(src, count(4))
	if err != nil {
		t.Fatal(err)
	}
	on2 := e.members(g2.ID)
	g1m := e.members(g1.ID)
	// Two people who are on neither drawn list and one who is on g1 and blocklisted.
	rest := dbIDs(t, e.db, `SELECT subscriber_id FROM subscriber_lists WHERE list_id=$1 AND subscriber_id NOT IN (SELECT subscriber_id FROM subscriber_lists WHERE list_id IN ($2,$3)) ORDER BY 1`, src, g1.ID, g2.ID)
	if len(rest) < 2 || len(on2) == 0 {
		t.Fatal("setup")
	}
	blocked := g1m[0]
	e.bounceBlock(blocked)
	ids := []int{blocked, rest[0], rest[1]}
	exp := fmt.Sprintf("subscribers.id IN (%d,%d,%d)", ids[0], ids[1], ids[2])
	if err := e.c.AddSubscriptionsByQuery("", exp, nil, []int{g2.ID}, "confirmed", ""); err != nil {
		t.Fatal(err)
	}
	if e.status(g2.ID, blocked) != "none" || e.status(src, blocked) != "confirmed" || e.status(g1.ID, blocked) != "confirmed" {
		t.Fatalf("blocked: g2 %s src %s g1 %s", e.status(g2.ID, blocked), e.status(src, blocked), e.status(g1.ID, blocked))
	}
	for _, id := range ids[1:] {
		if e.status(g2.ID, id) != "confirmed" || e.status(src, id) != "confirmed" {
			t.Fatalf("%d: g2 %s src %s", id, e.status(g2.ID, id), e.status(src, id))
		}
	}
	// A person added by the query is still unsubscribed from the source with their drawn list.
	if err := e.c.UnsubscribeListsByQuery("", e.only(rest[0]), nil, []int{g2.ID}, ""); err != nil {
		t.Fatal(err)
	}
	if e.status(g2.ID, rest[0]) != "unsubscribed" || e.status(src, rest[0]) != "unsubscribed" || e.status(src, rest[1]) != "confirmed" {
		t.Fatalf("propagation: g2 %s src %s other %s", e.status(g2.ID, rest[0]), e.status(src, rest[0]), e.status(src, rest[1]))
	}
}

// addStmt is the write statement of the by-query add, the way the core builds it.
func (e *drawEnv) addStmt() string {
	return strings.ReplaceAll(e.q["add-subscribers-to-lists-by-query"], "%query%", "SELECT UNNEST($1::INT[]) AS id")
}

// While the add is running, a hard bounce must not block the person half way: the bounce
// waits for the add to finish, so the person's row is written while they still are active,
// and the blocklist that follows does not turn it into an unsubscribe of the source.
func TestBulkAddHoldsStatusWhileRunning(t *testing.T) {
	e := newDrawEnv(t)
	src := e.list("S", "single")
	e.subs(src, 10, "confirmed", `{}`)
	g1, _, _ := e.draw(src, count(4))
	g2, _, _ := e.draw(src, count(4))
	p := e.members(g1.ID)[0]
	before := e.dump()

	tx, err := e.db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(e.addStmt(), pq.Array([]int{p}), pq.Array([]int{g2.ID}), "confirmed"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.db.Exec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, p)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the bounce blocked the person while the add was running (%v)", err)
	case <-time.After(700 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if e.status(src, p) != "confirmed" || e.status(g1.ID, p) != "confirmed" {
		t.Fatalf("src %s g1 %s", e.status(src, p), e.status(g1.ID, p))
	}
	// The person was active when the add wrote the row, so the row is a normal one.
	if e.status(g2.ID, p) != "confirmed" {
		t.Fatalf("g2 %s", e.status(g2.ID, p))
	}
	if e.dump() == before {
		t.Fatal("the add did nothing")
	}
}

// A bounce that is not yet committed when the add starts: the add waits for it, then
// sees the person blocklisted and skips them.
func TestBulkAddWaitsForRunningBlock(t *testing.T) {
	e := newDrawEnv(t)
	src := e.list("S", "single")
	e.subs(src, 10, "confirmed", `{}`)
	g1, _, _ := e.draw(src, count(4))
	g2, _, _ := e.draw(src, count(4))
	p := e.members(g1.ID)[0]
	before := e.dump()

	tx, err := e.db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, p); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- e.c.AddSubscriptionsByQuery("", e.only(p), nil, []int{g2.ID}, "confirmed", "") }()
	select {
	case err := <-done:
		t.Fatalf("the add did not wait for the running block (%v)", err)
	case <-time.After(700 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	e.mustDump(before, "add after a running block")
}
