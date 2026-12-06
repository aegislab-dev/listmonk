package core

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
)

// LST-112: a blocklisted person gets no new subscription row on any path that adds one, and the
// rows they have are not touched by those paths. A person who is blocklisted *now* (edit screen,
// admin block, unsubscribe link) is unsubscribed everywhere, as before.

// pathEnv is a source S with two drawn lists G1 and G2, a dynamic source DS (base B1, B2) with a
// drawn list GD, an unrelated list X and a double opt-in list D. p is on S, G1, B1, GD (confirmed)
// and on D (unconfirmed); q is another person of the same lists.
type pathEnv struct {
	*drawEnv
	src, g1, g2, x, d, b1, b2, ds, gd int
	p, q                              int
	pEmail                            string
}

func newPathEnv(t *testing.T) *pathEnv {
	e := &pathEnv{drawEnv: newDrawEnv(t)}
	e.src = e.list("S", "single")
	e.x = e.list("X", "single")
	e.d = e.list("D", "double")
	e.b1, e.b2 = e.list("B1", "single"), e.list("B2", "single")
	e.subs(e.src, 12, "confirmed", `{"plan":"pro"}`)
	for _, id := range e.subs(e.b1, 6, "confirmed", `{"plan":"pro"}`) {
		e.join(e.b2, id, "confirmed")
	}
	g1, _, err := e.draw(e.src, count(6))
	if err != nil {
		t.Fatal(err)
	}
	e.g1 = g1.ID
	g2, _, err := e.draw(e.src, count(3))
	if err != nil {
		t.Fatal(err)
	}
	e.g2 = g2.ID
	e.ds = testList(e.db, testFilter("lists", []int{e.b1, e.b2}), "single")
	gd, _, err := e.draw(e.ds, count(6))
	if err != nil {
		t.Fatal(err)
	}
	e.gd = gd.ID
	e.p = e.person("p")
	e.q = e.person("q")
	return e
}

func (e *pathEnv) person(name string) int {
	email := name + "@example.invalid"
	var id int
	if err := e.db.Get(&id, `INSERT INTO subscribers(uuid,email,name,status,attribs) VALUES(gen_random_uuid(),$1,'Synthetic','enabled','{"plan":"pro"}') RETURNING id`, email); err != nil {
		e.t.Fatal(err)
	}
	for _, l := range []int{e.src, e.g1, e.b1, e.gd} {
		e.join(l, id, "confirmed")
	}
	e.join(e.d, id, "unconfirmed")
	if name == "p" {
		e.pEmail = email
	}
	return id
}

func (e *pathEnv) statuses(sub int) string {
	return fmt.Sprintf("S=%s G1=%s G2=%s X=%s D=%s B1=%s B2=%s DS=%s GD=%s", e.status(e.src, sub), e.status(e.g1, sub), e.status(e.g2, sub),
		e.status(e.x, sub), e.status(e.d, sub), e.status(e.b1, sub), e.status(e.b2, sub), e.status(e.ds, sub), e.status(e.gd, sub))
}

// untouched asserts nothing in the subscriptions moved (rows, status and update time).
func (e *pathEnv) untouched(before, what string) {
	e.t.Helper()
	e.mustDump(before, what)
}

// rowsOf is the subscriptions of one person (list, status and update time).
func (e *pathEnv) rowsOf(sub int, times bool) string {
	var rows []struct {
		List   int
		Status string
		At     time.Time
	}
	if err := e.db.Select(&rows, `SELECT list_id AS list, status::text AS status, updated_at AS at FROM subscriber_lists WHERE subscriber_id=$1 ORDER BY 1`, sub); err != nil {
		e.t.Fatal(err)
	}
	s := ""
	for _, r := range rows {
		s += fmt.Sprintf("%d=%s", r.List, r.Status)
		if times {
			s += "@" + r.At.Format(time.RFC3339Nano)
		}
		s += "\n"
	}
	return s
}

// allUnsubscribed asserts every subscription of the person is 'unsubscribed' (none left active).
func (e *pathEnv) allUnsubscribed(sub int, what string) {
	e.t.Helper()
	var n int
	e.db.Get(&n, `SELECT COUNT(*) FROM subscriber_lists WHERE subscriber_id=$1 AND status != 'unsubscribed'`, sub)
	if n != 0 {
		e.t.Fatalf("%s: %d active subscriptions left: %s", what, n, e.statuses(sub))
	}
}

func (e *pathEnv) subscriber(sub int) models.Subscriber {
	return models.Subscriber{Base: models.Base{ID: sub}, Email: e.emailOf(sub), Name: "Synthetic"}
}

func (e *pathEnv) emailOf(sub int) string {
	var s string
	e.db.Get(&s, `SELECT email FROM subscribers WHERE id=$1`, sub)
	return s
}

func (e *pathEnv) uuidOf(sub int) string {
	var s string
	e.db.Get(&s, `SELECT uuid::text FROM subscribers WHERE id=$1`, sub)
	return s
}

func (e *pathEnv) listUUID(list int) string {
	var s string
	e.db.Get(&s, `SELECT uuid::text FROM lists WHERE id=$1`, list)
	return s
}

// Each add path, for a person whose hard bounce blocked them: no new row, no row changed, the
// source and the drawn lists keep their subscriptions.
func TestBlockedPathsLeaveRowsAlone(t *testing.T) {
	paths := map[string]func(e *pathEnv) error{
		"add by ID, status given": func(e *pathEnv) error {
			return e.c.AddSubscriptions([]int{e.p, e.q}, []int{e.x, e.g2, e.g1, e.d, e.b2, e.ds}, "confirmed")
		},
		"add by ID, no status": func(e *pathEnv) error {
			return e.c.AddSubscriptions([]int{e.p}, []int{e.x, e.g2, e.g1, e.d, e.b2, e.ds}, "")
		},
		"import, no overwrite": func(e *pathEnv) error {
			_, err := e.db.Exec(e.drawEnv.q["upsert-subscriber"], "00000000-0000-4000-8000-000000000001", e.pEmail, "x", `{}`, pq.Array([]int{e.x, e.g2, e.g1, e.d, e.b2}), "confirmed", false, false)
			return err
		},
		"import, overwrite": func(e *pathEnv) error {
			_, err := e.db.Exec(e.drawEnv.q["upsert-subscriber"], "00000000-0000-4000-8000-000000000001", e.pEmail, "x", `{}`, pq.Array([]int{e.x, e.g2, e.g1, e.d, e.b2}), "confirmed", true, true)
			return err
		},
		"edit of a blocked person adding lists": func(e *pathEnv) error {
			s := e.subscriber(e.p)
			s.Status = "blocklisted"
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, s, []int{e.x, e.g2, e.g1, e.d, e.b2, e.src}, nil, true, false, false, nil, false)
			return err
		},
		"edit, status left alone": func(e *pathEnv) error {
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, e.subscriber(e.p), []int{e.x, e.g2, e.g1, e.d, e.b2, e.src}, nil, true, false, false, nil, true)
			return err
		},
		"team add": func(e *pathEnv) error {
			_, err := e.db.Exec(e.drawEnv.q["axm-update-subscriber-lists"], e.p, pq.Array([]int{e.x, e.g2, e.g1, e.d, e.b2}), "confirmed", false, pq.Array([]int{0}))
			return err
		},
		"opt-in confirmation": func(e *pathEnv) error {
			return e.c.ConfirmOptionSubscription(e.uuidOf(e.p), []string{e.listUUID(e.d), e.listUUID(e.x), e.listUUID(e.g2)}, nil)
		},
		"add by query": func(e *pathEnv) error {
			return e.c.AddSubscriptionsByQuery("", e.only(e.p), nil, []int{e.x, e.g2, e.g1}, "confirmed", "")
		},
	}
	for name, run := range paths {
		t.Run(name, func(t *testing.T) {
			e := newPathEnv(t)
			e.bounceBlock(e.p)
			before := e.rowsOf(e.p, true)
			beforeQ := e.rowsOf(e.q, true)
			if err := run(e); err != nil {
				t.Fatal(err)
			}
			if got := e.rowsOf(e.p, true); got != before {
				t.Fatalf("%s: the blocked person's subscriptions changed\nbefore:\n%s\nafter:\n%s", name, before, got)
			}
			if name == "add by ID, status given" {
				// The other person in the same call is added as usual.
				if e.status(e.x, e.q) != "confirmed" || e.status(e.g2, e.q) != "confirmed" || e.rowsOf(e.q, true) == beforeQ {
					t.Fatalf("the other person was not added: %s", e.statuses(e.q))
				}
			}
			if e.status(e.src, e.p) != "confirmed" || e.status(e.g1, e.p) != "confirmed" || e.status(e.b1, e.p) != "confirmed" {
				t.Fatalf("the source lost its subscription: %s", e.statuses(e.p))
			}
		})
	}
}

// A new subscriber who is blocklisted from the start (the API's insert, an address that was
// blocklisted before) is on no list.
func TestBlockedNewSubscriberHasNoRows(t *testing.T) {
	e := newPathEnv(t)
	got, _, err := e.c.InsertSubscriber(models.Subscriber{Email: "new@example.invalid", Name: "N", Status: "blocklisted"}, []int{e.x, e.g2, e.src}, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	e.db.Get(&n, `SELECT COUNT(*) FROM subscriber_lists WHERE subscriber_id=$1`, got.ID)
	if n != 0 {
		t.Fatalf("%d rows for a blocklisted new subscriber", n)
	}
	// An address that was blocklisted before and comes back through the API or the importer.
	e.db.MustExec(`INSERT INTO axm_suppressed_emails(email_hash) VALUES (axm_email_hash('back@example.invalid'))`)
	got, _, err = e.c.InsertSubscriber(models.Subscriber{Email: "back@example.invalid", Name: "N", Status: "enabled"}, []int{e.x, e.g2}, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	e.db.Get(&n, `SELECT COUNT(*) FROM subscriber_lists WHERE subscriber_id=$1`, got.ID)
	if n != 0 {
		t.Fatalf("%d rows for a suppressed address through the API", n)
	}
	if _, err := e.db.Exec(e.drawEnv.q["upsert-subscriber"], "00000000-0000-4000-8000-000000000009", "back2@example.invalid", "x", `{}`, pq.Array([]int{e.x}), "confirmed", true, true); err != nil {
		t.Fatal(err)
	}
	e.db.MustExec(`INSERT INTO axm_suppressed_emails(email_hash) VALUES (axm_email_hash('back3@example.invalid'))`)
	if _, err := e.db.Exec(e.drawEnv.q["upsert-subscriber"], "00000000-0000-4000-8000-000000000008", "back3@example.invalid", "x", `{}`, pq.Array([]int{e.x, e.g2}), "confirmed", true, true); err != nil {
		t.Fatal(err)
	}
	e.db.Get(&n, `SELECT COUNT(*) FROM subscriber_lists WHERE subscriber_id = (SELECT id FROM subscribers WHERE email='back3@example.invalid')`)
	if n != 0 {
		t.Fatalf("%d rows for a suppressed address through the importer", n)
	}
}

// What really unsubscribes still does, and spreads to the source and the drawn lists as before.
func TestRealUnsubscribesStillSpread(t *testing.T) {
	check := func(e *pathEnv, sub int, what string) {
		t.Helper()
		e.allUnsubscribed(sub, what)
		if e.status(e.ds, sub) != "unsubscribed" {
			t.Fatalf("%s: no exclusion row on the dynamic source: %s", what, e.statuses(sub))
		}
	}
	cases := map[string]func(e *pathEnv) error{
		"edit screen blocklists": func(e *pathEnv) error {
			s := e.subscriber(e.p)
			s.Status = "blocklisted"
			// The edit form sends every list the person is on.
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, s, []int{e.src, e.g1, e.b1, e.gd, e.d}, nil, true, false, false, nil, false)
			return err
		},
		"edit screen blocklists, with a new list": func(e *pathEnv) error {
			s := e.subscriber(e.p)
			s.Status = "blocklisted"
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, s, []int{e.src, e.g1, e.b1, e.gd, e.d, e.x}, nil, true, false, false, nil, false)
			return err
		},
		"admin blocklists": func(e *pathEnv) error { return e.c.BlocklistSubscribers([]int{e.p}) },
		"admin blocklists by query": func(e *pathEnv) error {
			return e.c.BlocklistSubscribersByQuery("", e.only(e.p), nil, "")
		},
		"unsubscribe link, blocklist": func(e *pathEnv) error {
			camp := e.campaign(e.g1)
			var cu string
			e.db.Get(&cu, `SELECT uuid::text FROM campaigns WHERE id=$1`, camp)
			return e.c.UnsubscribeByCampaign(e.uuidOf(e.p), cu, true)
		},
		"address changed to a blocked address": func(e *pathEnv) error {
			e.db.MustExec(`INSERT INTO axm_suppressed_emails(email_hash) VALUES (axm_email_hash('bad@example.invalid'))`)
			s := e.subscriber(e.p)
			s.Email = "bad@example.invalid"
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, s, []int{e.src, e.g1, e.b1, e.gd, e.d}, nil, true, false, false, nil, false)
			return err
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			e := newPathEnv(t)
			if err := run(e); err != nil {
				t.Fatal(err)
			}
			check(e, e.p, name)
			if e.status(e.src, e.q) != "confirmed" || e.status(e.g1, e.q) != "confirmed" {
				t.Fatalf("the other person was touched: %s", e.statuses(e.q))
			}
		})
	}
	// The admin unsubscribes a person from one drawn list: the source follows, as before.
	e := newPathEnv(t)
	if err := e.c.UnsubscribeLists([]int{e.p}, []int{e.g1}, nil); err != nil {
		t.Fatal(err)
	}
	if e.status(e.g1, e.p) != "unsubscribed" || e.status(e.src, e.p) != "unsubscribed" {
		t.Fatalf("unsubscribe from a drawn list: %s", e.statuses(e.p))
	}
}

// A blocked person who is added again keeps whatever the block left: the unsubscribed rows stay,
// and a later unblock does not bring the subscriptions back (the edit form does not either).
func TestBlockedPersonKeepsUnsubscribedRows(t *testing.T) {
	e := newPathEnv(t)
	if err := e.c.BlocklistSubscribers([]int{e.p}); err != nil {
		t.Fatal(err)
	}
	before := e.rowsOf(e.p, false)
	if err := e.c.AddSubscriptions([]int{e.p}, []int{e.src, e.g1, e.x}, "confirmed"); err != nil {
		t.Fatal(err)
	}
	if got := e.rowsOf(e.p, false); got != before {
		t.Fatalf("re-add of a blocked person\nbefore:\n%s\nafter:\n%s", before, got)
	}
	if _, err := e.db.Exec(e.drawEnv.q["upsert-subscriber"], "00000000-0000-4000-8000-000000000001", e.pEmail, "x", `{}`, pq.Array([]int{e.src, e.x}), "confirmed", true, true); err != nil {
		t.Fatal(err)
	}
	if got := e.rowsOf(e.p, false); got != before {
		t.Fatalf("import of a blocked person\nbefore:\n%s\nafter:\n%s", before, got)
	}
}

// The trash restore: a list comes back with a blocklisted person's rows unsubscribed, and
// nothing spreads to the source or other lists. A row that was unsubscribed in the trash comes
// back unsubscribed without reaching the source either.
func TestRestoreKeepsSourceOfBlocked(t *testing.T) {
	e := newPathEnv(t)
	// q unsubscribed from G1 only (propagation off for this one statement, so that S keeps q).
	e.db.MustExec(`ALTER TABLE subscriber_lists DISABLE TRIGGER axm_propagate_draw_unsub`)
	e.db.MustExec(`UPDATE subscriber_lists SET status='unsubscribed' WHERE subscriber_id=$1 AND list_id=$2`, e.q, e.g1)
	e.db.MustExec(`ALTER TABLE subscriber_lists ENABLE TRIGGER axm_propagate_draw_unsub`)
	if _, err := e.c.TrashLists([]int{e.g1}, TrashActor{Username: "tester"}); err != nil {
		t.Fatal(err)
	}
	e.bounceBlock(e.p)
	beforeS := e.status(e.src, e.p)
	if _, err := e.c.RestoreList(e.g1); err != nil {
		t.Fatal(err)
	}
	if e.status(e.g1, e.p) != "unsubscribed" {
		t.Fatalf("the blocked person's row came back %s", e.status(e.g1, e.p))
	}
	if e.status(e.src, e.p) != beforeS || e.status(e.src, e.p) != "confirmed" {
		t.Fatalf("restore reached the source: %s", e.statuses(e.p))
	}
	if e.status(e.g1, e.q) != "unsubscribed" || e.status(e.src, e.q) != "confirmed" {
		t.Fatalf("restore spread an unsubscribe of another person: %s", e.statuses(e.q))
	}
	// An unblocked person's active row comes back active.
	var n int
	e.db.Get(&n, `SELECT COUNT(*) FROM subscriber_lists WHERE list_id=$1 AND status='confirmed'`, e.g1)
	if n == 0 {
		t.Fatal("nobody active came back")
	}
}

// The base list B1 of a dynamic source comes back from the trash while a drawn list GD of that
// source is alive and has the person. Before LST-112 a blocklisted person's restored B1 row was
// forced to 'unsubscribed' and axm_propagate_draw_unsub read that as the person's own
// unsubscribe: it unsubscribed GD (and the rest of the base). Now the row comes back
// unsubscribed and nothing else moves.
func TestRestoreKeepsDynamicSourceOfBlocked(t *testing.T) {
	e := newPathEnv(t)
	beforeQ := e.statuses(e.q)
	if _, err := e.c.TrashLists([]int{e.b1}, TrashActor{Username: "tester"}); err != nil {
		t.Fatal(err)
	}
	e.bounceBlock(e.p)
	if _, err := e.c.RestoreList(e.b1); err != nil {
		t.Fatal(err)
	}
	t.Logf("p after:  %s", e.statuses(e.p))
	if got := e.status(e.b1, e.p); got != "unsubscribed" {
		t.Fatalf("the blocked person's restored B1 row came back %q: %s", got, e.statuses(e.p))
	}
	for name, l := range map[string]int{"S": e.src, "G1": e.g1, "GD": e.gd} {
		if got := e.status(l, e.p); got != "confirmed" {
			t.Fatalf("the restore reached %s of the blocked person (%s): %s", name, got, e.statuses(e.p))
		}
	}
	if got := e.status(e.ds, e.p); got != "none" {
		t.Fatalf("the restore made a row on the dynamic source DS (%s): %s", got, e.statuses(e.p))
	}
	// Another person's rows are the same as before.
	if after := e.statuses(e.q); after != beforeQ {
		t.Fatalf("the restore changed another person: %s -> %s", beforeQ, after)
	}
}

// pauseAt makes the next insert into subscriber_lists wait for an advisory lock the test holds.
func (e *pathEnv) pauseAt(when string) {
	e.db.MustExec(`CREATE FUNCTION axm_test_pause() RETURNS TRIGGER LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_advisory_xact_lock(777112); RETURN NEW; END $$`)
	if when == "BEFORE" {
		e.db.MustExec(`CREATE TRIGGER a_pause BEFORE INSERT ON subscriber_lists FOR EACH ROW WHEN (NEW.status != 'unsubscribed') EXECUTE FUNCTION axm_test_pause()`)
	} else {
		e.db.MustExec(`CREATE TRIGGER zz_pause AFTER INSERT ON subscriber_lists FOR EACH ROW WHEN (NEW.status != 'unsubscribed') EXECUTE FUNCTION axm_test_pause()`)
	}
}

// race runs add, holds it at its insert, runs block meanwhile, and lets both finish. It returns
// whether the block finished while the add was held.
func (e *pathEnv) race(add, block func() error) (blockedFirst bool, addErr, blockErr error) {
	hold, err := e.db.Beginx()
	if err != nil {
		e.t.Fatal(err)
	}
	defer hold.Rollback()
	if _, err := hold.Exec(`SELECT pg_advisory_xact_lock(777112)`); err != nil {
		e.t.Fatal(err)
	}
	added := make(chan error, 1)
	go func() { added <- add() }()
	for i := 0; ; i++ {
		var n int
		e.db.Get(&n, `SELECT COUNT(*) FROM pg_locks WHERE locktype='advisory' AND objid=777112 AND NOT granted`)
		if n > 0 {
			break
		}
		if i > 200 {
			e.t.Fatal("the add never reached its insert")
		}
		time.Sleep(50 * time.Millisecond)
	}
	blocked := make(chan error, 1)
	go func() { blocked <- block() }()
	select {
	case blockErr = <-blocked:
		blockedFirst = true
	case <-time.After(1500 * time.Millisecond):
	}
	hold.Rollback()
	addErr = <-added
	if !blockedFirst {
		blockErr = <-blocked
	}
	return
}

func (e *pathEnv) bounceFn(sub int) func() error {
	return func() error {
		_, err := e.db.Exec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, sub)
		return err
	}
}

// Every path that adds a row, while the person is blocked at the moment the row is written:
// by a hard bounce (only the status changes) or by the admin (the statement also unsubscribes).
func TestBlockedWhileAddPathRuns(t *testing.T) {
	paths := map[string]func(e *pathEnv) error{
		"add by ID": func(e *pathEnv) error { return e.c.AddSubscriptions([]int{e.p}, []int{e.g2, e.x}, "confirmed") },
		"import": func(e *pathEnv) error {
			_, err := e.db.Exec(e.drawEnv.q["upsert-subscriber"], "00000000-0000-4000-8000-000000000001", e.pEmail, "x", `{}`, pq.Array([]int{e.g2, e.x}), "confirmed", true, true)
			return err
		},
		"edit": func(e *pathEnv) error {
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, models.Subscriber{Base: models.Base{ID: e.p}, Email: e.pEmail}, []int{e.g2, e.x}, nil, true, false, false, nil, false)
			return err
		},
		"team add": func(e *pathEnv) error {
			_, err := e.db.Exec(e.drawEnv.q["axm-update-subscriber-lists"], e.p, pq.Array([]int{e.g2, e.x}), "confirmed", false, pq.Array([]int{0}))
			return err
		},
		"add by query": func(e *pathEnv) error {
			return e.c.AddSubscriptionsByQuery("", e.only(e.p), nil, []int{e.g2, e.x}, "confirmed", "")
		},
		// The base list B1 of the dynamic source comes back from the trash (set up below).
		"trash restore": func(e *pathEnv) error {
			_, err := e.c.RestoreList(e.b1)
			return err
		},
	}
	for name, add := range paths {
		for _, when := range []string{"BEFORE", "AFTER"} {
			for _, kind := range []string{"bounce", "admin"} {
				t.Run(name+"/"+when+"/"+kind, func(t *testing.T) {
					e := newPathEnv(t)
					restore := name == "trash restore"
					if restore {
						if _, err := e.c.TrashLists([]int{e.b1}, TrashActor{Username: "tester"}); err != nil {
							t.Fatal(err)
						}
					}
					e.pauseAt(when)
					block := e.bounceFn(e.p)
					if kind == "admin" {
						block = func() error { return e.c.BlocklistSubscribers([]int{e.p}) }
					}
					_, addErr, blockErr := e.race(func() error { return add(e) }, block)
					if addErr != nil || blockErr != nil {
						t.Fatalf("add: %v, block: %v", addErr, blockErr)
					}
					if kind == "bounce" {
						if e.status(e.src, e.p) != "confirmed" || e.status(e.g1, e.p) != "confirmed" || e.status(e.gd, e.p) != "confirmed" {
							t.Fatalf("a bounce unsubscribed the source: %s", e.statuses(e.p))
						}
						// The restored B1 row comes back unsubscribed when the bounce came first.
						if st := e.status(e.b1, e.p); st != "confirmed" && !(restore && st == "unsubscribed") {
							t.Fatalf("B1 of the bounced person is %s: %s", st, e.statuses(e.p))
						}
						var n int
						e.db.Get(&n, `SELECT COUNT(*) FROM subscriber_lists WHERE subscriber_id=$1 AND status='unsubscribed' AND list_id != $2`, e.p, e.b1)
						if n != 0 {
							t.Fatalf("an unsubscribed row for a bounced person: %s", e.statuses(e.p))
						}
					} else {
						e.allUnsubscribed(e.p, "admin block")
					}
				})
			}
		}
	}
}

// The admin's block must not miss a row that a running add has written and not committed yet
// (#5352): the block waits for the add, then unsubscribes the new row too.
func TestAdminBlockSeesRunningAdd(t *testing.T) {
	blocks := map[string]func(e *pathEnv) error{
		"BlocklistSubscribers": func(e *pathEnv) error { return e.c.BlocklistSubscribers([]int{e.p}) },
		"BlocklistSubscribersByQuery": func(e *pathEnv) error {
			return e.c.BlocklistSubscribersByQuery("", e.only(e.p), nil, "")
		},
		"BlocklistBouncedSubscribersFiltered": func(e *pathEnv) error {
			e.db.MustExec(`INSERT INTO bounces(subscriber_id,type,source) VALUES($1,'hard','test')`, e.p)
			return e.c.BlocklistBouncedSubscribersFiltered(0, "")
		},
		"UnsubscribeByCampaign": func(e *pathEnv) error {
			camp := e.campaign(e.g1)
			var cu string
			e.db.Get(&cu, `SELECT uuid::text FROM campaigns WHERE id=$1`, camp)
			return e.c.UnsubscribeByCampaign(e.uuidOf(e.p), cu, true)
		},
		"BlocklistSubscribersBounded": func(e *pathEnv) error {
			_, err := e.c.BlocklistSubscribersBounded([]int{e.p}, []int{e.src, e.g1, e.g2, e.x, e.d, e.b1, e.gd})
			return err
		},
		"importer block mode": func(e *pathEnv) error {
			tx, err := e.db.Beginx()
			if err != nil {
				return err
			}
			defer tx.Rollback()
			if lock := e.drawEnv.q["axm-lock-subscriber-email"]; lock != "" {
				if _, err := tx.Exec(lock, e.pEmail); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(e.drawEnv.q["upsert-blocklist-subscriber"], "00000000-0000-4000-8000-000000000007", e.pEmail, "x", `{}`); err != nil {
				return err
			}
			return tx.Commit()
		},
	}
	for name, block := range blocks {
		t.Run(name, func(t *testing.T) {
			e := newPathEnv(t)
			e.pauseAt("AFTER")
			_, addErr, blockErr := e.race(func() error { return e.c.AddSubscriptions([]int{e.p}, []int{e.g2, e.x}, "confirmed") }, func() error { return block(e) })
			if addErr != nil || blockErr != nil {
				t.Fatalf("add: %v, block: %v", addErr, blockErr)
			}
			e.allUnsubscribed(e.p, name)
			if e.status(e.g2, e.p) != "unsubscribed" || e.status(e.x, e.p) != "unsubscribed" {
				t.Fatalf("the new rows were missed: %s", e.statuses(e.p))
			}
		})
	}
}

// A bounce does not wait for a running add.
func TestBounceDoesNotWaitForAdd(t *testing.T) {
	e := newPathEnv(t)
	e.pauseAt("AFTER")
	first, addErr, blockErr := e.race(func() error { return e.c.AddSubscriptions([]int{e.p}, []int{e.g2}, "confirmed") }, e.bounceFn(e.p))
	if addErr != nil || blockErr != nil {
		t.Fatal(addErr, blockErr)
	}
	if !first {
		t.Fatal("the bounce had to wait for the add")
	}
}

// Many people added and blocked at once, in different orders: nobody deadlocks.
func TestAddAndBlockManyDoNotDeadlock(t *testing.T) {
	e := newPathEnv(t)
	var ids []int
	for i := 0; i < 60; i++ {
		ids = append(ids, testSub(e.db, `{}`, "enabled"))
	}
	rev := make([]int, len(ids))
	for i, id := range ids {
		rev[len(ids)-1-i] = id
	}
	for round := 0; round < 30; round++ {
		// A list of these people in the trash, restored while the adds and blocks run (its rows go in
		// in ID order, like every add).
		z := e.list(fmt.Sprintf("Z%d", round), "single")
		e.db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) SELECT id,$1,'confirmed' FROM subscribers WHERE id = ANY($2) ORDER BY id`, z, pq.Array(ids))
		if _, err := e.c.TrashLists([]int{z}, TrashActor{Username: "tester"}); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		run := func(f func() error) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := f(); err != nil {
					errs <- err
				}
			}()
		}
		run(func() error { return e.c.AddSubscriptions(ids, []int{e.x, e.g2}, "confirmed") })
		run(func() error { return e.c.AddSubscriptions(rev, []int{e.x, e.g2}, "confirmed") })
		run(func() error { _, err := e.c.RestoreList(z); return err })
		run(func() error { return e.c.BlocklistSubscribers(rev) })
		run(func() error { return e.c.BlocklistSubscribers(ids) })
		run(func() error {
			return e.c.AddSubscriptionsByQuery("", "subscribers.id = ANY(ARRAY["+joinInts(ids)+"])", nil, []int{e.x}, "confirmed", "")
		})
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatalf("round %d: %v", round, err)
		}
		var n int
		e.db.Get(&n, `SELECT COUNT(*) FROM subscriber_lists sl JOIN subscribers s ON s.id=sl.subscriber_id WHERE s.status='blocklisted' AND sl.status != 'unsubscribed' AND sl.subscriber_id = ANY($1)`, pq.Array(ids))
		if n != 0 {
			t.Fatalf("round %d: %d active rows of blocked people", round, n)
		}
		e.db.MustExec(`UPDATE subscribers SET status='enabled' WHERE id = ANY($1)`, pq.Array(ids))
		e.db.MustExec(`DELETE FROM subscriber_lists WHERE subscriber_id = ANY($1)`, pq.Array(ids))
	}
}

func joinInts(ids []int) string {
	s := ""
	for i, id := range ids {
		if i > 0 {
			s += ","
		}
		s += fmt.Sprint(id)
	}
	return s
}
