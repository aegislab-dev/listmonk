package core

import (
	"fmt"
	"strings"
	"testing"
	"time"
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

// status is the status of a row; a row that a block ended reads "blocked:<the status it had>" (LST-117).
func (e *drawEnv) status(list, sub int) string {
	var s string
	e.db.Get(&s, `SELECT COALESCE((SELECT CASE WHEN axm_inactive_by_block THEN 'blocked:'||axm_block_prev_status ELSE status::text END FROM subscriber_lists WHERE list_id=$1 AND subscriber_id=$2),'none')`, list, sub)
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
	if e.status(g2.ID, p) != "none" || e.status(src, p) != "blocked:confirmed" || e.status(g1.ID, p) != "blocked:confirmed" {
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
	if e.status(g2.ID, blocked) != "none" || e.status(src, blocked) != "blocked:confirmed" || e.status(g1.ID, blocked) != "blocked:confirmed" {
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

// A person is blocked while the by-query add is running. Both trigger orders and both kinds
// of block (a hard bounce, which only sets the status; the admin's block, which also
// unsubscribes every subscription) must leave the subscriptions as the block left them:
// no new row for the blocked person, no unsubscribe spreading to the source. The add is
// held at a row trigger of its own insert (a test trigger on the table, waiting for an
// advisory lock this test holds), so the block commits at exactly that point.
func TestBulkAddBlockedWhileRunning(t *testing.T) {
	for _, when := range []string{"BEFORE", "AFTER"} {
		for _, kind := range []string{"bounce", "admin"} {
			t.Run(when+"/"+kind, func(t *testing.T) {
				e := newDrawEnv(t)
				src := e.list("S", "single")
				e.subs(src, 10, "confirmed", `{}`)
				g1, _, _ := e.draw(src, count(4))
				g2, _, _ := e.draw(src, count(4))
				p := e.members(g1.ID)[0]
				// The pause comes after the setup, so that only the add stops at it.
				e.db.MustExec(`CREATE FUNCTION axm_test_pause() RETURNS TRIGGER LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_advisory_xact_lock(777109); RETURN NEW; END $$`)
				if when == "BEFORE" {
					// Fires before axm_block_subscription, which reads the status.
					e.db.MustExec(`CREATE TRIGGER a_pause BEFORE INSERT ON subscriber_lists FOR EACH ROW EXECUTE FUNCTION axm_test_pause()`)
				} else {
					e.db.MustExec(`CREATE TRIGGER zz_pause AFTER INSERT ON subscriber_lists FOR EACH ROW EXECUTE FUNCTION axm_test_pause()`)
				}
				hold, err := e.db.Beginx()
				if err != nil {
					t.Fatal(err)
				}
				defer hold.Rollback()
				if _, err := hold.Exec(`SELECT pg_advisory_xact_lock(777109)`); err != nil {
					t.Fatal(err)
				}
				added := make(chan error, 1)
				go func() { added <- e.c.AddSubscriptionsByQuery("", e.only(p), nil, []int{g2.ID}, "confirmed", "") }()
				waiting := func() bool {
					var n int
					e.db.Get(&n, `SELECT COUNT(*) FROM pg_locks WHERE locktype='advisory' AND objid=777109 AND NOT granted`)
					return n > 0
				}
				for i := 0; !waiting(); i++ {
					if i > 100 {
						t.Fatal("the add never reached its insert")
					}
					time.Sleep(50 * time.Millisecond)
				}
				blocked := make(chan error, 1)
				go func() {
					if kind == "bounce" {
						_, err := e.db.Exec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, p)
						blocked <- err
					} else {
						blocked <- e.c.BlocklistSubscribers([]int{p})
					}
				}()
				// A block that has to wait for the add would be missing the add's rows. Give
				// it time, then let the add go on either way, so the failure shows in the rows.
				var blockErr error
				blockDone := false
				select {
				case blockErr = <-blocked:
					blockDone = true
				case <-time.After(1500 * time.Millisecond):
					t.Log("the block had to wait for the add")
				}
				afterBlock := e.dump()
				hold.Rollback()
				if err := <-added; err != nil {
					t.Fatal(err)
				}
				if !blockDone {
					blockErr = <-blocked
				}
				if blockErr != nil {
					t.Fatal(blockErr)
				}
				// LST-117: both kinds of block end the person's active rows when they commit, and the
				// commit waits for an add that has written its row and not committed it. Whichever way the add and
				// the block interleave, the person has no active row, the new row (if any) is a row that the block
				// ended, and nothing of it is a real refusal that could spread to the source.
				var active, real int
				e.db.Get(&active, `SELECT COUNT(*) FROM subscriber_lists WHERE subscriber_id=$1 AND status != 'unsubscribed'`, p)
				e.db.Get(&real, `SELECT COUNT(*) FROM subscriber_lists WHERE subscriber_id=$1 AND status = 'unsubscribed' AND NOT axm_inactive_by_block`, p)
				if active != 0 || real != 0 {
					t.Fatalf("%d active and %d real-refusal rows of the blocked person", active, real)
				}
				if s := e.status(g2.ID, p); s != "none" && s != "blocked:confirmed" {
					t.Fatalf("g2 row for the blocked person: %s", s)
				}
				if e.status(src, p) != "blocked:confirmed" || e.status(g1.ID, p) != "blocked:confirmed" {
					t.Fatalf("src %s g1 %s", e.status(src, p), e.status(g1.ID, p))
				}
				_ = afterBlock
			})
		}
	}
}

// A big add while people of it keep being blocked by bounces (a campaign to the same people
// does that all the time) must finish, and no block may reach the drawn list's source.
func TestBulkAddUnderContinuousBounces(t *testing.T) {
	for _, every := range []time.Duration{60 * time.Millisecond, 15 * time.Millisecond} {
		t.Run(every.String(), func(t *testing.T) {
			e := newDrawEnv(t)
			src := e.list("S", "single")
			e.db.MustExec(`INSERT INTO subscribers(uuid,email,name,status,attribs) SELECT gen_random_uuid(), 'b'||i||'@example.invalid','x','enabled','{}' FROM generate_series(1, 12000) i`)
			e.db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) SELECT id, $1, 'confirmed' FROM subscribers`, src)
			g1, _, err := e.draw(src, count(6000))
			if err != nil {
				t.Fatal(err)
			}
			g2, _, err := e.draw(src, count(3000))
			if err != nil {
				t.Fatal(err)
			}
			victims := e.members(g1.ID)
			stop := make(chan struct{})
			stopped := make(chan int)
			go func() {
				n := 0
				for i := 0; ; i++ {
					select {
					case <-stop:
						stopped <- n
						return
					case <-time.After(every):
					}
					e.db.Exec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, victims[(i*37)%len(victims)])
					n++
				}
			}()
			err = e.c.AddSubscriptionsByQuery("", "", []int{src}, []int{g2.ID}, "confirmed", "")
			close(stop)
			blocks := <-stopped
			if err != nil {
				t.Fatalf("the add failed after %d blocks: %v", blocks, err)
			}
			if n := len(dbIDs(t, e.db, `SELECT subscriber_id FROM subscriber_lists WHERE status='unsubscribed' AND NOT axm_inactive_by_block`)); n != 0 {
				t.Fatalf("%d subscriptions were really unsubscribed (a block must not spread)", n)
			}
			if n := len(dbIDs(t, e.db, `SELECT sl.subscriber_id FROM subscriber_lists sl JOIN subscribers s ON s.id=sl.subscriber_id WHERE s.status='blocklisted' AND sl.status != 'unsubscribed'`)); n != 0 {
				t.Fatalf("%d active rows of blocked people", n)
			}
			if n := len(e.members(g2.ID)); n < 9000 {
				t.Fatalf("only %d people on the list", n)
			}
			t.Logf("%d blocks while adding", blocks)
		})
	}
}
