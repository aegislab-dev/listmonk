package core

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/migrations"
	"github.com/lib/pq"
)

// LST-117 (LST-113 step 0): the block state. A person who is blocklisted has no active subscription
// in any list (live or trash). What a block ends is kept as a row that is 'unsubscribed' with
// axm_inactive_by_block = true and the status it had (axm_block_prev_status); a person's own
// unsubscribe is 'unsubscribed' with the flag false. The rules and the lock table these tests follow
// are in FORK.md (tables A and B) and in the LST-117 report (stage 0).

const (
	stTrueC  = "unsubscribed/true/confirmed"
	stTrueU  = "unsubscribed/true/unconfirmed"
	stReal   = "unsubscribed/false/-"
	stActC   = "confirmed/false/-"
	stActU   = "unconfirmed/false/-"
	trashOne = 900001
	trashTwo = 900002
)

// stateOf is every row of a person, live ("L<list>") and in the trash ("T<list>"), as
// status/flag/previous status. The flag reads "n/a" while the columns do not exist.
func (e *pathEnv) stateOf(sub int) map[string]string {
	out := map[string]string{}
	for _, q := range []struct{ prefix, table string }{{"L", "subscriber_lists"}, {"T", "axm_deleted_list_subs"}} {
		var rows []struct {
			List   int
			Status string
			Flag   string
			Prev   string
		}
		err := e.db.Select(&rows, fmt.Sprintf(`SELECT list_id AS list, status::text AS status,
			COALESCE(to_jsonb(x)->>'axm_inactive_by_block','n/a') AS flag, COALESCE(to_jsonb(x)->>'axm_block_prev_status','-') AS prev
			FROM %s x WHERE subscriber_id=$1`, q.table), sub)
		if err != nil {
			e.t.Fatal(err)
		}
		for _, r := range rows {
			out[fmt.Sprintf("%s%d", q.prefix, r.List)] = r.Status + "/" + r.Flag + "/" + r.Prev
		}
	}
	return out
}

func (e *pathEnv) mustState(sub int, key string, want, what string) {
	e.t.Helper()
	if got, ok := e.stateOf(sub)[key]; !ok || got != want {
		e.t.Fatalf("%s: %s = %q (present %v), want %q\nrows: %v", what, key, got, ok, want, e.stateOf(sub))
	}
}

// activeRows counts the active (not 'unsubscribed') rows of a person, live and in the trash.
func (e *pathEnv) activeRows(sub int) int {
	var n int
	if err := e.db.Get(&n, `SELECT (SELECT COUNT(*) FROM subscriber_lists WHERE subscriber_id=$1 AND status != 'unsubscribed')
		+ (SELECT COUNT(*) FROM axm_deleted_list_subs WHERE subscriber_id=$1 AND status != 'unsubscribed')`, sub); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *pathEnv) noActive(sub int, what string) {
	e.t.Helper()
	if n := e.activeRows(sub); n != 0 {
		e.t.Fatalf("%s: %d active rows of a blocked person: %v", what, n, e.stateOf(sub))
	}
}

func (e *pathEnv) rowCount(sub int) int {
	var n int
	e.db.Get(&n, `SELECT (SELECT COUNT(*) FROM subscriber_lists WHERE subscriber_id=$1) + (SELECT COUNT(*) FROM axm_deleted_list_subs WHERE subscriber_id=$1)`, sub)
	return n
}

// trashRow puts a person's row into a (made-up) trashed list.
func (e *pathEnv) trashRow(id, sub int, status string) {
	e.db.MustExec(`INSERT INTO axm_deleted_lists(list_id,uuid,name,list) VALUES($1,gen_random_uuid(),'T','{}') ON CONFLICT DO NOTHING`, id)
	e.db.MustExec(`INSERT INTO axm_deleted_list_subs(list_id,subscriber_id,status) VALUES($1,$2,$3)`, id, sub, status)
}

func (e *pathEnv) campUUID(list int) string {
	var cu string
	e.db.Get(&cu, `SELECT uuid::text FROM campaigns WHERE id=$1`, e.campaign(list))
	return cu
}

// prepared gives the person a real refusal (list X), a dynamic exclusion row (DS) and a trash row.
func (e *pathEnv) prepared(sub int) {
	e.join(e.x, sub, "confirmed")
	e.db.MustExec(`UPDATE subscriber_lists SET status='unsubscribed' WHERE subscriber_id=$1 AND list_id=$2`, sub, e.x)
	e.join(e.ds, sub, "unsubscribed")
	e.trashRow(trashOne, sub, "confirmed")
}

func (e *pathEnv) mustBlocked(sub int, what string) {
	e.t.Helper()
	var st string
	e.db.Get(&st, `SELECT status FROM subscribers WHERE id=$1`, sub)
	if st != "blocklisted" {
		e.t.Fatalf("%s: the person is %s", what, st)
	}
}

// Constraint: a row is mechanical (flag, 'unsubscribed', a previous status) or it has neither flag nor previous status.
func TestBlockStateConstraint(t *testing.T) {
	e := newPathEnv(t)
	n := e.list("N", "single")
	p := e.person("c1")
	e.trashRow(trashTwo, e.q, "confirmed")
	for name, q := range map[string]struct {
		sql    string
		target int
	}{
		"flag without a previous status":        {`INSERT INTO subscriber_lists(subscriber_id,list_id,status,axm_inactive_by_block,axm_block_prev_status) VALUES($1,$2,'unsubscribed',true,NULL)`, n},
		"previous status without the flag":      {`INSERT INTO subscriber_lists(subscriber_id,list_id,status,axm_inactive_by_block,axm_block_prev_status) VALUES($1,$2,'unsubscribed',false,'confirmed')`, n},
		"trash: flag without a previous status": {`INSERT INTO axm_deleted_list_subs(list_id,subscriber_id,status,axm_inactive_by_block,axm_block_prev_status) VALUES($2,$1,'unsubscribed',true,NULL)`, trashTwo},
	} {
		_, err := e.db.Exec(q.sql, p, q.target)
		pe, ok := err.(*pq.Error)
		if !ok || pe.Code != "23514" {
			t.Fatalf("%s: want a check violation, got %v", name, err)
		}
	}
	// An active write clears the flag instead of failing.
	if _, err := e.db.Exec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status,axm_inactive_by_block,axm_block_prev_status) VALUES($1,$2,'confirmed',true,'confirmed')`, p, n); err != nil {
		t.Fatal(err)
	}
	e.mustState(p, fmt.Sprintf("L%d", n), stActC, "active write with the flag")
}

// Each way to block somebody: no active row is left, what was active is kept as a mechanical row with
// its status, a real refusal and a dynamic exclusion row do not change, and nothing is passed on to
// the source or the drawn lists.
func TestBlockCleanupBySource(t *testing.T) {
	sources := map[string]func(e *pathEnv) error{
		"hard bounce shape": func(e *pathEnv) error { e.bounceBlock(e.p); return nil },
		"direct SQL in a transaction": func(e *pathEnv) error {
			tx := e.db.MustBegin()
			tx.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, e.p)
			return tx.Commit()
		},
		"BlocklistSubscribers":        func(e *pathEnv) error { return e.c.BlocklistSubscribers([]int{e.p}) },
		"BlocklistSubscribersByQuery": func(e *pathEnv) error { return e.c.BlocklistSubscribersByQuery("", e.only(e.p), nil, "") },
		"BlocklistBouncedSubscribersFiltered": func(e *pathEnv) error {
			e.db.MustExec(`INSERT INTO bounces(subscriber_id,type,source) VALUES($1,'hard','test')`, e.p)
			return e.c.BlocklistBouncedSubscribersFiltered(0, "")
		},
		"BlocklistSubscribersBounded": func(e *pathEnv) error {
			_, err := e.c.BlocklistSubscribersBounded([]int{e.p}, []int{e.src, e.g1, e.g2, e.x, e.d, e.b1, e.gd, e.ds})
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
		"edit screen blocklists": func(e *pathEnv) error {
			s := e.subscriber(e.p)
			s.Status = "blocklisted"
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, s, []int{e.src, e.g1, e.b1, e.gd, e.d}, nil, true, false, false, nil, false)
			return err
		},
		"address changed to a suppressed address": func(e *pathEnv) error {
			e.db.MustExec(`INSERT INTO axm_suppressed_emails(email_hash) VALUES (axm_email_hash('bad@example.invalid'))`)
			s := e.subscriber(e.p)
			s.Email = "bad@example.invalid"
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, s, []int{e.src, e.g1, e.b1, e.gd, e.d}, nil, true, false, false, nil, false)
			return err
		},
	}
	const rowFP = `SELECT status::text||'@'||updated_at::text||'@'||created_at::text||'@'||meta::text FROM subscriber_lists WHERE subscriber_id=$1 AND list_id=$2`
	for name, run := range sources {
		t.Run(name, func(t *testing.T) {
			e := newPathEnv(t)
			e.prepared(e.p)
			beforeQ := e.rowsOf(e.q, true)
			keep := map[int]string{}
			for _, l := range []int{e.x, e.ds} {
				var s string
				e.db.Get(&s, rowFP, e.p, l)
				keep[l] = s
			}
			if err := run(e); err != nil {
				t.Fatal(err)
			}
			e.mustBlocked(e.p, name)
			e.noActive(e.p, name)
			for _, l := range []int{e.src, e.g1} {
				e.mustState(e.p, fmt.Sprintf("L%d", l), stTrueC, name)
			}
			// The exclusion row on DS (prepared) already ended the person's rows on its base list B1 and on
			// the list drawn from it, as a real refusal; a block keeps a real refusal as it is.
			for _, l := range []int{e.b1, e.gd} {
				e.mustState(e.p, fmt.Sprintf("L%d", l), stReal, name)
			}
			e.mustState(e.p, fmt.Sprintf("L%d", e.d), stTrueU, name)
			e.mustState(e.p, fmt.Sprintf("T%d", trashOne), stTrueC, name)
			e.mustState(e.p, fmt.Sprintf("L%d", e.x), stReal, name)
			e.mustState(e.p, fmt.Sprintf("L%d", e.ds), stReal, name)
			for _, l := range []int{e.x, e.ds} {
				var now string
				e.db.Get(&now, rowFP, e.p, l)
				if now != keep[l] {
					t.Fatalf("%s: row of list %d changed: %s -> %s", name, l, keep[l], now)
				}
			}
			if got := e.rowsOf(e.q, true); got != beforeQ {
				t.Fatalf("%s: the other person changed\n%s\n%s", name, beforeQ, got)
			}
		})
	}
}

// An edit that blocks, or edits a blocked person, does not delete the rows it leaves out of its list.
func TestEditBlockKeepsOmittedLists(t *testing.T) {
	cases := map[string]func(e *pathEnv) error{
		"blocks with some lists, replace on": func(e *pathEnv) error {
			s := e.subscriber(e.p)
			s.Status = "blocklisted"
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, s, []int{e.src}, nil, true, true, false, []int{}, false)
			return err
		},
		"saved enabled, address becomes suppressed": func(e *pathEnv) error {
			e.db.MustExec(`INSERT INTO axm_suppressed_emails(email_hash) VALUES (axm_email_hash('bad@example.invalid'))`)
			s := e.subscriber(e.p)
			s.Email, s.Status = "bad@example.invalid", "enabled"
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, s, []int{e.src}, nil, true, true, false, []int{}, false)
			return err
		},
		"already blocked, replace on": func(e *pathEnv) error {
			e.bounceBlock(e.p)
			s := e.subscriber(e.p)
			s.Status = "blocklisted"
			_, _, err := e.c.UpdateSubscriberWithLists(e.p, s, []int{e.src}, nil, true, true, false, []int{}, false)
			return err
		},
		"team path, already blocked, replace on": func(e *pathEnv) error {
			e.bounceBlock(e.p)
			_, err := e.db.Exec(e.drawEnv.q["axm-update-subscriber-lists"], e.p, pq.Array([]int{e.src}), "confirmed", true, pq.Array([]int{e.src, e.g1, e.b1, e.gd, e.d, e.x, e.ds}))
			return err
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			e := newPathEnv(t)
			e.prepared(e.p)
			n := e.rowCount(e.p)
			if err := run(e); err != nil {
				t.Fatal(err)
			}
			if got := e.rowCount(e.p); got != n {
				t.Fatalf("%s: %d rows before, %d after: %v", name, n, got, e.stateOf(e.p))
			}
			e.noActive(e.p, name)
			e.mustState(e.p, fmt.Sprintf("L%d", e.x), stReal, name)
		})
	}
}

// The link "unsubscribe from all mail" blocks and refuses every list for real, also what a block had ended.
func TestMailUnsubscribeAll(t *testing.T) {
	e := newPathEnv(t)
	e.prepared(e.p)
	e.bounceBlock(e.p)
	if err := e.c.UnsubscribeByCampaign(e.uuidOf(e.p), e.campUUID(e.g1), true); err != nil {
		t.Fatal(err)
	}
	e.noActive(e.p, "all mail")
	for _, l := range []int{e.src, e.g1, e.b1, e.gd, e.d, e.x, e.ds} {
		e.mustState(e.p, fmt.Sprintf("L%d", l), stReal, "all mail, was mechanical")
	}
	// A person who was not blocked: the same.
	if err := e.c.UnsubscribeByCampaign(e.uuidOf(e.q), e.campUUID(e.g1), true); err != nil {
		t.Fatal(err)
	}
	e.mustBlocked(e.q, "all mail")
	for _, l := range []int{e.src, e.g1, e.b1, e.gd, e.d} {
		e.mustState(e.q, fmt.Sprintf("L%d", l), stReal, "all mail, was active")
	}
	// Sending the same link again changes nothing.
	before := e.rowsOf(e.q, true)
	if err := e.c.UnsubscribeByCampaign(e.uuidOf(e.q), e.campUUID(e.g1), true); err != nil {
		t.Fatal(err)
	}
	if got := e.rowsOf(e.q, true); got != before {
		t.Fatalf("resent link changed rows\n%s\n%s", before, got)
	}
}

// What the person's own settings page and an admin's unsubscribe do to a row a block ended: nothing.
func TestPublicPrefsKeepInactive(t *testing.T) {
	e := newPathEnv(t)
	e.bounceBlock(e.p)
	e.db.MustExec(`UPDATE subscribers SET status='enabled' WHERE id=$1`, e.p)
	before := e.rowsOf(e.p, true)
	if err := e.c.UnsubscribeLists([]int{e.p}, []int{e.src, e.g1, e.x}, nil); err != nil {
		t.Fatal(err)
	}
	if got := e.rowsOf(e.p, true); got != before {
		t.Fatalf("an unsubscribe changed rows that a block had ended\n%s\n%s", before, got)
	}
	e.mustState(e.p, fmt.Sprintf("L%d", e.src), stTrueC, "after admin unsubscribe")
	e.mustState(e.p, fmt.Sprintf("L%d", e.g1), stTrueC, "after admin unsubscribe")
	// An active person's unsubscribe is a real one and still spreads (source <- drawn list).
	if err := e.c.UnsubscribeLists([]int{e.q}, []int{e.g1}, nil); err != nil {
		t.Fatal(err)
	}
	e.mustState(e.q, fmt.Sprintf("L%d", e.g1), stReal, "real unsubscribe")
	e.mustState(e.q, fmt.Sprintf("L%d", e.src), stReal, "real unsubscribe spreads")
}

// Blocking and unblocking in one transaction revives nothing.
func TestBlockThenUnblockSameTx(t *testing.T) {
	e := newPathEnv(t)
	tx := e.db.MustBegin()
	tx.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, e.p)
	tx.MustExec(`UPDATE subscribers SET status='enabled' WHERE id=$1`, e.p)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	e.noActive(e.p, "block then unblock")
	e.mustState(e.p, fmt.Sprintf("L%d", e.src), stTrueC, "block then unblock")
}

// A link unsubscribe and a block give the same rows in either order, also on a dynamic source whose base is double opt-in.
func TestUnsubOrderEquivalence(t *testing.T) {
	e := newPathEnv(t)
	ds2 := testList(e.db, testFilter("lists", []int{e.d}), "single")
	gd2 := e.list("GD2", "single")
	e.db.MustExec(`INSERT INTO axm_list_draws(list_id, source_list_id, source_name, list_name) VALUES($1,$2,'DS2','GD2')`, gd2, ds2)
	mk := func(name, kind string) int {
		id := e.person(name)
		e.db.MustExec(`DELETE FROM subscriber_lists WHERE subscriber_id=$1`, id)
		switch kind {
		case "p1":
			for _, l := range []int{e.src, e.g1, e.b1, e.gd, e.x} {
				e.join(l, id, "confirmed")
			}
		case "p2": // unconfirmed on the double opt-in base, drawn before
			e.join(e.d, id, "unconfirmed")
			e.join(gd2, id, "confirmed")
			e.join(e.x, id, "confirmed")
		case "p3":
			e.join(e.d, id, "confirmed")
			e.join(gd2, id, "confirmed")
			e.join(e.x, id, "confirmed")
		}
		return id
	}
	for _, list := range []struct {
		name string
		id   int
	}{{"X", e.x}, {"S", e.src}} {
		cu := e.campUUID(list.id)
		for _, kind := range []string{"p1", "p2", "p3"} {
			ub, bu := mk(kind+"ub"+list.name, kind), mk(kind+"bu"+list.name, kind)
			unsub := func(id int) {
				if err := e.c.UnsubscribeByCampaign(e.uuidOf(id), cu, false); err != nil {
					t.Fatal(err)
				}
			}
			unsub(ub)
			e.bounceBlock(ub)
			unsub(ub)
			e.bounceBlock(bu)
			unsub(bu)
			unsub(bu)
			a, b := e.stateOf(ub), e.stateOf(bu)
			if fmt.Sprint(a) != fmt.Sprint(b) {
				t.Fatalf("%s %s: unsubscribe then block %v, block then unsubscribe %v", list.name, kind, a, b)
			}
			e.noActive(ub, kind)
			if kind == "p2" && list.name == "X" {
				e.mustState(ub, fmt.Sprintf("L%d", gd2), stReal, "p2 (unconfirmed on the base) is no member of the source")
			}
			if kind == "p3" && list.name == "X" {
				e.mustState(ub, fmt.Sprintf("L%d", gd2), stTrueC, "p3 (confirmed on the base) keeps the drawn list")
			}
			if kind == "p1" && list.name == "X" {
				e.mustState(ub, fmt.Sprintf("L%d", e.g1), stTrueC, "an unrelated unsubscribe does not reach the drawn list")
				e.mustState(ub, fmt.Sprintf("L%d", e.x), stReal, "X")
			}
			if kind == "p1" && list.name == "S" {
				e.mustState(ub, fmt.Sprintf("L%d", e.g1), stReal, "the unsubscribe from the source reaches the drawn list")
			}
		}
	}
}

// ---- races: the cells of tables A and B (LST-117 stage 0), on the real triggers ----

type rsess struct {
	t    *testing.T
	db   *sql.DB
	conn *sql.Conn
	ctx  context.Context
	pid  int
	done chan error
}

func (e *pathEnv) rsess() *rsess {
	conn, err := e.db.DB.Conn(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &rsess{t: e.t, db: e.db.DB, conn: conn, ctx: ctx, done: make(chan error, 1)}
	if err := conn.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&s.pid); err != nil {
		cancel()
		conn.Close()
		e.t.Fatal(err)
	}
	// A test that fails while a statement waits for a lock must not wait for it on the way out: the
	// statement is cancelled and its backend ended (which also ends its open transaction) before the
	// connection is closed.
	e.t.Cleanup(func() {
		cancel()
		_, _ = e.db.DB.Exec("SELECT pg_terminate_backend($1)", s.pid)
		// the backend is gone: the pool must drop this connection, not hand it to the next case
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		conn.Close()
	})
	return s
}

func (s *rsess) start(q string) {
	go func() { _, err := s.conn.ExecContext(s.ctx, q); s.done <- err }()
}

func (s *rsess) await(d time.Duration, what string) error {
	select {
	case err := <-s.done:
		return err
	case <-time.After(d):
		s.t.Fatalf("%s: did not finish in %s", what, d)
	}
	return nil
}

// now runs q and expects it to finish at once.
func (s *rsess) now(q, what string) error {
	s.t.Helper()
	s.start(q)
	return s.await(10*time.Second, what)
}

func (s *rsess) mustNow(q, what string) {
	s.t.Helper()
	if err := s.now(q, what); err != nil {
		s.t.Fatalf("%s: %v", what, err)
	}
}

// blocked starts q and expects it to wait on a lock; finish() collects it after the other side released.
func (s *rsess) blocked(q, what string) {
	s.t.Helper()
	s.start(q)
	select {
	case err := <-s.done:
		s.t.Fatalf("%s: should have waited for a lock but finished (%v)", what, err)
	case <-time.After(1500 * time.Millisecond):
	}
	for i := 0; ; i++ {
		var n int
		s.db.QueryRow(`SELECT COUNT(*) FROM pg_stat_activity WHERE pid=$1 AND wait_event_type='Lock'`, s.pid).Scan(&n)
		if n == 1 {
			return
		}
		if i > 50 {
			s.t.Fatalf("%s: not waiting for a lock", what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (s *rsess) finish(what string) error {
	s.t.Helper()
	return s.await(20*time.Second, what)
}

type raceW struct {
	setup, op     string
	waitsOnParent bool // takes the parent's key-share lock in a trigger (a new row, a moved row)
	wb, bw, noB   map[string]string
}

func TestBlockRaces(t *testing.T) {
	e := newPathEnv(t)
	n, n2, u := e.list("N", "single"), e.list("N2", "single"), e.list("U", "single")
	gd := e.gd
	e.trashRow(trashOne, e.q, "confirmed")
	e.trashRow(trashTwo, e.q, "confirmed")
	names := map[string]string{"S": fmt.Sprint("L", e.src), "G": fmt.Sprint("L", e.g1), "X": fmt.Sprint("L", e.x), "D": fmt.Sprint("L", e.d),
		"B1": fmt.Sprint("L", e.b1), "GD": fmt.Sprint("L", gd), "DS": fmt.Sprint("L", e.ds), "U": fmt.Sprint("L", u), "N": fmt.Sprint("L", n), "N2": fmt.Sprint("L", n2),
		"T1": fmt.Sprint("T", trashOne), "T2": fmt.Sprint("T", trashTwo)}
	m := func(kv ...string) map[string]string {
		o := map[string]string{}
		for i := 0; i < len(kv); i += 2 {
			o[kv[i]] = kv[i+1]
		}
		return o
	}
	upd := `UPDATE subscriber_lists SET status='unsubscribed',axm_inactive_by_block=false,axm_block_prev_status=NULL WHERE subscriber_id={p} AND list_id={%s};`
	pre := "SELECT 1 FROM subscribers WHERE id={p} FOR KEY SHARE;\n"
	mix := "UPDATE subscriber_lists SET status='confirmed' WHERE subscriber_id={p} AND list_id={D};\nINSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES({p},{N},'confirmed');"
	realGD := m("GD", stReal, "DS", stReal, "B1", stReal)
	cells := map[string]raceW{
		"ins":      {op: "INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES({p},{N},'confirmed');", waitsOnParent: true, wb: m("N", stTrueC), noB: m("N", stActC)},
		"conf":     {op: "UPDATE subscriber_lists SET status='confirmed' WHERE subscriber_id={p} AND list_id={D};", wb: m("D", stTrueC), noB: m("D", stActC)},
		"onc":      {op: "INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES({p},{D},'confirmed') ON CONFLICT (subscriber_id,list_id) DO UPDATE SET status='confirmed';", waitsOnParent: true, wb: m("D", stTrueC), noB: m("D", stActC)},
		"move":     {setup: "INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES({q},{N},'confirmed');", op: "UPDATE subscriber_lists SET subscriber_id={p} WHERE subscriber_id={q} AND list_id={N};", waitsOnParent: true, wb: m("N", stTrueC), noB: m("N", stActC)},
		"tins":     {op: "INSERT INTO axm_deleted_list_subs(list_id,subscriber_id,status) VALUES(900002,{p},'confirmed');", waitsOnParent: true, wb: m("T2", stTrueC), bw: m("T2", stTrueC), noB: m("T2", stActC)},
		"tupd":     {op: "UPDATE axm_deleted_list_subs SET status='unconfirmed' WHERE list_id=900001 AND subscriber_id={p};", wb: m("T1", stTrueU), bw: m("T1", stTrueU), noB: m("T1", stActU)},
		"rest":     {op: "SELECT set_config('axm.restore_list','{N2}',true);\nINSERT INTO subscriber_lists(subscriber_id,list_id,status,axm_inactive_by_block,axm_block_prev_status) VALUES({p},{N2},'unsubscribed',true,'confirmed');", waitsOnParent: true, wb: m("N2", stTrueC), bw: m("N2", stTrueC), noB: m("N2", stTrueC)},
		"unsub":    {op: fmt.Sprintf(upd, "G"), wb: m("G", stReal, "S", stReal), bw: m("G", stReal, "S", stReal), noB: m("G", stReal, "S", stReal)},
		"dynun":    {op: fmt.Sprintf(upd, "GD"), waitsOnParent: true, wb: realGD, bw: realGD, noB: realGD},
		"dynunpre": {op: pre + fmt.Sprintf(upd, "GD"), waitsOnParent: true, wb: realGD, bw: realGD, noB: realGD},
		"mix":      {op: mix, waitsOnParent: true, wb: m("D", stTrueC, "N", stTrueC), noB: m("D", stActC, "N", stActC)},
		"mixpre":   {op: pre + mix, waitsOnParent: true, wb: m("D", stTrueC, "N", stTrueC), noB: m("D", stActC, "N", stActC)},
	}
	baseAfterB := func() map[string]string {
		return m("S", stTrueC, "G", stTrueC, "X", stTrueC, "B1", stTrueC, "GD", stTrueC, "D", stTrueU, "U", stReal, "T1", stTrueC)
	}
	active := func() map[string]string {
		return m("S", stActC, "G", stActC, "X", stActC, "B1", stActC, "GD", stActC, "D", stActU, "U", stReal, "T1", stActC)
	}
	var cellNames []string
	for k := range cells {
		cellNames = append(cellNames, k)
	}
	sort.Strings(cellNames)
	for _, wn := range cellNames {
		for _, bk := range []string{"Bf", "Bn"} {
			for _, variant := range []string{"V1", "V2", "V3", "V4", "R1", "R2"} {
				w, bk, variant, wn := cells[wn], bk, variant, wn
				t.Run(wn+"/"+bk+"/"+variant, func(t *testing.T) {
					e.t = t
					tag := wn + bk + variant
					p, q, c := e.person("rp"+tag), e.person("rq"+tag), e.person("rc"+tag)
					for _, id := range []int{p, c} {
						e.join(e.x, id, "confirmed")
						e.join(u, id, "unsubscribed")
						e.db.MustExec(`INSERT INTO axm_deleted_list_subs(list_id,subscriber_id,status) VALUES($1,$2,'confirmed')`, trashOne, id)
					}
					rep := strings.NewReplacer("{p}", fmt.Sprint(p), "{q}", fmt.Sprint(q), "{N}", fmt.Sprint(n), "{N2}", fmt.Sprint(n2),
						"{D}", fmt.Sprint(e.d), "{G}", fmt.Sprint(e.g1), "{GD}", fmt.Sprint(gd))
					if w.setup != "" {
						e.db.MustExec(rep.Replace(w.setup))
					}
					op := rep.Replace(w.op)
					B, W := e.rsess(), e.rsess()
					lock := fmt.Sprintf("BEGIN;\nSELECT 1 FROM subscribers WHERE id=%d FOR UPDATE;", p)
					block := fmt.Sprintf("UPDATE subscribers SET status='blocklisted' WHERE id=%d;", p)
					bstart := func() {
						if bk == "Bf" {
							B.mustNow(lock, "B.lock")
							B.mustNow(block, "B.block")
						} else {
							B.mustNow("BEGIN;\n"+block, "B.block")
						}
					}
					fin := func(s *rsess, what string) {
						t.Helper()
						if err := s.finish(what); err != nil {
							t.Fatal(err)
						}
					}
					order := ""
					switch variant {
					case "V1": // B holds the parent first
						bstart()
						W.mustNow("BEGIN;", "W.begin")
						if bk == "Bf" && w.waitsOnParent {
							W.blocked(op, "W.op")
							err := B.now("COMMIT;", "B.commit")
							if err != nil && !isDeadlock(err) {
								t.Fatal(err)
							}
							fin(W, "W.op")
							W.mustNow("COMMIT;", "W.commit")
							order = "BW"
							if err != nil { // a direct-SQL shape that PostgreSQL ends: B runs again
								bstart()
								B.mustNow("COMMIT;", "B.commit again")
								order = "WB"
							}
						} else {
							W.mustNow(op, "W.op")
							B.blocked("COMMIT;", "B.commit")
							W.mustNow("COMMIT;", "W.commit")
							fin(B, "B.commit")
							order = "WB"
						}
					case "V2": // W writes first
						W.mustNow("BEGIN;", "W.begin")
						W.mustNow(op, "W.op")
						if bk == "Bf" && w.waitsOnParent {
							B.blocked(lock, "B.lock")
							W.mustNow("COMMIT;", "W.commit")
							fin(B, "B.lock")
							B.mustNow(block, "B.block")
							B.mustNow("COMMIT;", "B.commit")
						} else {
							bstart()
							B.blocked("COMMIT;", "B.commit")
							W.mustNow("COMMIT;", "W.commit")
							fin(B, "B.commit")
						}
						order = "WB"
					case "V3": // B commits before W starts
						bstart()
						B.mustNow("COMMIT;", "B.commit")
						W.mustNow("BEGIN;", "W.begin")
						W.mustNow(op, "W.op")
						W.mustNow("COMMIT;", "W.commit")
						order = "BW"
					case "V4": // B is in its commit-time cleanup: parent and every row locked, nothing changed yet
						bstart()
						B.mustNow(fmt.Sprintf("SELECT 1 FROM subscribers WHERE id=%[1]d FOR UPDATE;\nSELECT 1 FROM subscriber_lists WHERE subscriber_id=%[1]d ORDER BY list_id FOR UPDATE;\nSELECT 1 FROM axm_deleted_list_subs WHERE subscriber_id=%[1]d ORDER BY list_id FOR UPDATE;", p), "B.cleanup locks")
						W.mustNow("BEGIN;", "W.begin")
						W.blocked(op, "W.op")
						B.mustNow(fmt.Sprintf("UPDATE subscriber_lists SET axm_block_prev_status=status, axm_inactive_by_block=true, status='unsubscribed' WHERE subscriber_id=%[1]d AND status!='unsubscribed';\nUPDATE axm_deleted_list_subs SET axm_block_prev_status=status, axm_inactive_by_block=true, status='unsubscribed' WHERE subscriber_id=%[1]d AND status!='unsubscribed';\nCOMMIT;", p), "B.cleanup update + commit")
						fin(W, "W.op")
						W.mustNow("COMMIT;", "W.commit")
						order = "BW"
					case "R1": // W rolls back, B commits
						W.mustNow("BEGIN;", "W.begin")
						W.mustNow(op, "W.op")
						if bk == "Bf" && w.waitsOnParent {
							B.blocked(lock, "B.lock")
							W.mustNow("ROLLBACK;", "W.rollback")
							fin(B, "B.lock")
							B.mustNow(block, "B.block")
							B.mustNow("COMMIT;", "B.commit")
						} else {
							bstart()
							B.blocked("COMMIT;", "B.commit")
							W.mustNow("ROLLBACK;", "W.rollback")
							fin(B, "B.commit")
						}
						order = "noW"
					case "R2": // B rolls back, W commits
						bstart()
						W.mustNow("BEGIN;", "W.begin")
						if bk == "Bf" && w.waitsOnParent {
							W.blocked(op, "W.op")
							B.mustNow("ROLLBACK;", "B.rollback")
							fin(W, "W.op")
						} else {
							W.mustNow(op, "W.op")
							B.mustNow("ROLLBACK;", "B.rollback")
						}
						W.mustNow("COMMIT;", "W.commit")
						order = "noB"
					}
					// Judge from a third connection.
					want := baseAfterB()
					switch order {
					case "noB":
						want = active()
						for k, v := range w.noB {
							want[k] = v
						}
					case "WB":
						for k, v := range w.wb {
							want[k] = v
						}
					case "BW":
						for k, v := range w.bw {
							want[k] = v
						}
					}
					got := e.stateOf(p)
					for name, v := range want {
						if got[names[name]] != v {
							t.Errorf("order %s: %s = %q, want %q (rows %v)", order, name, got[names[name]], v, got)
						}
					}
					if (wn == "ins" || wn == "mix" || wn == "mixpre") && order == "BW" {
						if _, ok := got[names["N"]]; ok {
							t.Errorf("order %s: a new row was written for a blocked person: %v", order, got)
						}
					}
					if wn == "move" {
						_, qHas := e.stateOf(q)[names["N"]]
						if (order == "WB" || order == "noB") == qHas {
							t.Errorf("order %s: the moved row is on the wrong person (q has it: %v)", order, qHas)
						}
					}
					if order != "noB" {
						e.noActive(p, "after "+order)
					}
					for k, v := range e.stateOf(c) {
						if strings.Contains(v, "/true/") {
							t.Errorf("the control person changed: %s=%s", k, v)
						}
					}
				})
			}
		}
	}
}

// A bounce's commit waits for an add that is writing rows; the rows the add wrote end up mechanical.
func TestBounceCommitWaitsForAdd(t *testing.T) {
	e := newPathEnv(t)
	e.pauseAt("AFTER")
	first, addErr, blockErr := e.race(func() error { return e.c.AddSubscriptions([]int{e.p}, []int{e.g2}, "confirmed") }, e.bounceFn(e.p))
	if addErr != nil || blockErr != nil {
		t.Fatal(addErr, blockErr)
	}
	if first {
		t.Fatal("the bounce committed while the add was still writing")
	}
	e.noActive(e.p, "bounce after add")
	e.mustState(e.p, fmt.Sprintf("L%d", e.g2), stTrueC, "the new row")
}

// The link unsubscribe (not blocking) sees the row an add has written and not committed.
func TestLinkUnsubscribeSeesRunningAdd(t *testing.T) {
	e := newPathEnv(t)
	e.pauseAt("AFTER")
	cu := e.campUUID(e.x)
	_, addErr, unErr := e.race(func() error { return e.c.AddSubscriptions([]int{e.p}, []int{e.x}, "confirmed") },
		func() error { return e.c.UnsubscribeByCampaign(e.uuidOf(e.p), cu, false) })
	if addErr != nil || unErr != nil {
		t.Fatal(addErr, unErr)
	}
	e.mustState(e.p, fmt.Sprintf("L%d", e.x), stReal, "the link unsubscribe missed the new row")
}

// The trash holds the same rule: a direct write after the block is stored inactive, and a restore after the unblock brings nothing active back.
func TestTrashGuard(t *testing.T) {
	e := newPathEnv(t)
	z := e.list("Z", "single")
	e.join(z, e.p, "confirmed")
	e.join(z, e.q, "confirmed")
	if _, err := e.c.TrashLists([]int{z}, TrashActor{Username: "tester"}); err != nil {
		t.Fatal(err)
	}
	e.bounceBlock(e.p)
	e.db.MustExec(`UPDATE axm_deleted_list_subs SET status='confirmed' WHERE list_id=$1 AND subscriber_id=$2`, z, e.p)
	e.noActive(e.p, "direct update of a trashed row")
	e.db.MustExec(`DELETE FROM axm_deleted_list_subs WHERE list_id=$1 AND subscriber_id=$2`, z, e.p)
	e.db.MustExec(`INSERT INTO axm_deleted_list_subs(list_id,subscriber_id,status) VALUES($1,$2,'confirmed')`, z, e.p)
	e.mustState(e.p, fmt.Sprintf("T%d", z), stTrueC, "direct write into the trash of a blocked person")
	e.db.MustExec(`UPDATE subscribers SET status='enabled' WHERE id=$1`, e.p)
	if _, err := e.c.RestoreList(z); err != nil {
		t.Fatal(err)
	}
	e.mustState(e.p, fmt.Sprintf("L%d", z), stTrueC, "restore after the unblock")
	e.mustState(e.q, fmt.Sprintf("L%d", z), stActC, "a person who was never blocked is restored as written")
	// Not blocked: the same trash write is stored as it is.
	z2 := e.list("Z2", "single")
	e.join(z2, e.q, "unconfirmed")
	if _, err := e.c.TrashLists([]int{z2}, TrashActor{Username: "tester"}); err != nil {
		t.Fatal(err)
	}
	e.db.MustExec(`UPDATE axm_deleted_list_subs SET status='confirmed' WHERE list_id=$1 AND subscriber_id=$2`, z2, e.q)
	e.mustState(e.q, fmt.Sprintf("T%d", z2), stActC, "unblocked person's trash write")
}

// A real refusal in the trash of a blocked person stays a real refusal when something writes an
// active status over it, also after the person is unblocked and the list is restored (review LST-117).
func TestTrashRealRefusalSurvivesActiveWrite(t *testing.T) {
	e := newPathEnv(t)
	z := e.list("ZR", "single")
	r := e.person("zr")
	e.join(z, r, "confirmed")
	e.db.MustExec(`UPDATE subscriber_lists SET status='unsubscribed' WHERE list_id=$1 AND subscriber_id=$2`, z, r)
	if _, err := e.c.TrashLists([]int{z}, TrashActor{Username: "tester"}); err != nil {
		t.Fatal(err)
	}
	e.mustState(r, fmt.Sprintf("T%d", z), stReal, "the refusal in the trash")
	e.bounceBlock(r)
	e.db.MustExec(`UPDATE axm_deleted_list_subs SET status='confirmed' WHERE list_id=$1 AND subscriber_id=$2`, z, r)
	e.mustState(r, fmt.Sprintf("T%d", z), stReal, "an active write over a real refusal while blocked")
	e.db.MustExec(`UPDATE subscribers SET status='enabled' WHERE id=$1`, r)
	if _, err := e.c.RestoreList(z); err != nil {
		t.Fatal(err)
	}
	e.mustState(r, fmt.Sprintf("L%d", z), stReal, "restore after the unblock keeps the real refusal")
}

// Changing the key of a blocked person moves their inactive rows with it (ON UPDATE CASCADE); the
// rows must not stay behind under the old key, where a new person with that key would inherit them.
func TestBlockedKeyChangeMovesRows(t *testing.T) {
	e := newPathEnv(t)
	z := e.list("ZK", "single")
	r := e.person("zk")
	e.join(z, r, "confirmed")
	y := e.list("ZK2", "single")
	e.join(y, r, "confirmed")
	e.db.MustExec(`UPDATE subscriber_lists SET status='unsubscribed' WHERE list_id=$1 AND subscriber_id=$2`, y, r)
	e.bounceBlock(r)
	count := func(id int, where string) int {
		var n int
		if err := e.db.QueryRow(`SELECT count(*) FROM subscriber_lists WHERE subscriber_id=$1 ` + where, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	all0, real0, mech0 := count(r, ""), count(r, "AND status='unsubscribed' AND NOT axm_inactive_by_block"), count(r, "AND axm_inactive_by_block")
	if real0 < 1 || mech0 < 1 {
		t.Fatalf("setup: real %d by block %d", real0, mech0)
	}
	var nid int
	if err := e.db.QueryRow(`SELECT COALESCE(MAX(id), 0) + 1000 FROM subscribers`).Scan(&nid); err != nil {
		t.Fatal(err)
	}
	e.db.MustExec(`UPDATE subscribers SET id=$1 WHERE id=$2`, nid, r)
	if n := count(r, ""); n != 0 {
		t.Fatalf("%d rows stayed under the old key", n)
	}
	if all, real, mech := count(nid, ""), count(nid, "AND status='unsubscribed' AND NOT axm_inactive_by_block"), count(nid, "AND axm_inactive_by_block"); all != all0 || real != real0 || mech != mech0 {
		t.Fatalf("under the new key: rows %d/%d, real refusals %d/%d, by block %d/%d", all, all0, real, real0, mech, mech0)
	}
}

// Delete, block, restore in every order, and the copies the move and the restore make.
func TestTrashBlockSequential(t *testing.T) {
	e := newPathEnv(t)
	mk := func(name string) (int, int, int) {
		z := e.list(name, "single")
		p, r := e.person(name+"p"), e.person(name+"r")
		e.join(z, p, "confirmed")
		e.join(z, r, "confirmed")
		e.db.MustExec(`UPDATE subscriber_lists SET status='unsubscribed' WHERE list_id=$1 AND subscriber_id=$2`, z, r)
		if _, err := e.c.TrashLists([]int{z}, TrashActor{Username: "tester"}); err != nil {
			t.Fatal(err)
		}
		return z, p, r
	}
	k := func(prefix string, z int) string { return fmt.Sprintf("%s%d", prefix, z) }
	// delete -> block -> restore
	z, p, r := mk("A")
	e.mustState(r, k("T", z), stReal, "a real refusal is copied into the trash as it is")
	e.bounceBlock(p)
	e.mustState(p, k("T", z), stTrueC, "block ends the trashed row")
	if _, err := e.c.RestoreList(z); err != nil {
		t.Fatal(err)
	}
	e.mustState(p, k("L", z), stTrueC, "delete, block, restore")
	e.mustState(r, k("L", z), stReal, "real refusal restored as a real refusal")
	// delete -> restore -> block
	z, p, _ = mk("B")
	if _, err := e.c.RestoreList(z); err != nil {
		t.Fatal(err)
	}
	e.mustState(p, k("L", z), stActC, "restored active")
	e.bounceBlock(p)
	e.mustState(p, k("L", z), stTrueC, "delete, restore, block")
	// delete -> block -> unblock -> restore
	z, p, _ = mk("C")
	e.bounceBlock(p)
	e.db.MustExec(`UPDATE subscribers SET status='enabled' WHERE id=$1`, p)
	if _, err := e.c.RestoreList(z); err != nil {
		t.Fatal(err)
	}
	e.mustState(p, k("L", z), stTrueC, "delete, block, unblock, restore keeps the row ended")
	// a live row that a block ended is copied as it is by the move
	z3 := e.list("D", "single")
	p3 := e.person("Dp")
	e.join(z3, p3, "confirmed")
	e.bounceBlock(p3)
	if _, err := e.c.TrashLists([]int{z3}, TrashActor{Username: "tester"}); err != nil {
		t.Fatal(err)
	}
	e.mustState(p3, k("T", z3), stTrueC, "the move copies the two columns")
}

// No deadlock between the app paths that write and the blocks that run with them.
func TestBlockLockOrder(t *testing.T) {
	rounds := func(t *testing.T, e *pathEnv, n int, ids func() []int, jobs ...func(ids []int) error) {
		for round := 0; round < n; round++ {
			people := ids()
			var wg sync.WaitGroup
			errs := make(chan error, len(jobs))
			for _, j := range jobs {
				j := j
				wg.Add(1)
				go func() {
					defer wg.Done()
					if err := j(people); err != nil {
						errs <- err
					}
				}()
			}
			wg.Wait()
			close(errs)
			for err := range errs {
				t.Fatalf("round %d: %v", round, err)
			}
			var bad int
			e.db.Get(&bad, `SELECT COUNT(*) FROM subscriber_lists sl JOIN subscribers s ON s.id=sl.subscriber_id WHERE s.status='blocklisted' AND sl.status != 'unsubscribed' AND sl.subscriber_id = ANY($1)`, pq.Array(people))
			if bad != 0 {
				t.Fatalf("round %d: %d active rows of blocked people", round, bad)
			}
		}
	}
	fresh := func(e *pathEnv, n int, d bool) func() []int {
		return func() []int {
			var ids []int
			for i := 0; i < n; i++ {
				id := testSub(e.db, `{}`, "enabled")
				if d {
					e.join(e.d, id, "unconfirmed")
				}
				e.join(e.src, id, "confirmed")
				e.join(e.g1, id, "confirmed")
				e.join(e.gd, id, "confirmed")
				ids = append(ids, id)
			}
			return ids
		}
	}
	t.Run("opt-in confirmation x bounce", func(t *testing.T) {
		e := newPathEnv(t)
		rounds(t, e, 30, fresh(e, 6, true), func(ids []int) error {
			for _, id := range ids {
				if err := e.c.ConfirmOptionSubscription(e.uuidOf(id), []string{e.listUUID(e.d)}, nil); err != nil {
					return err
				}
			}
			return nil
		}, func(ids []int) error {
			for _, id := range ids {
				if err := e.bounceFn(id)(); err != nil {
					return err
				}
			}
			return nil
		})
	})
	t.Run("add by ID (rows kept and rows new) x admin block", func(t *testing.T) {
		e := newPathEnv(t)
		rounds(t, e, 30, fresh(e, 20, false), func(ids []int) error { return e.c.AddSubscriptions(ids, []int{e.src, e.x, e.g2}, "confirmed") },
			func(ids []int) error {
				rev := append([]int{}, ids...)
				sort.Sort(sort.Reverse(sort.IntSlice(rev)))
				return e.c.BlocklistSubscribers(rev)
			})
	})
	t.Run("add by query x block by query", func(t *testing.T) {
		e := newPathEnv(t)
		rounds(t, e, 30, fresh(e, 20, false), func(ids []int) error {
			return e.c.AddSubscriptionsByQuery("", "subscribers.id = ANY(ARRAY["+joinInts(ids)+"])", nil, []int{e.x, e.g2}, "confirmed", "")
		}, func(ids []int) error {
			return e.c.BlocklistSubscribersByQuery("", "subscribers.id = ANY(ARRAY["+joinInts(ids)+"])", nil, "")
		})
	})
	t.Run("admin unsubscribe from a drawn list (spreads, writes an exclusion row) x admin block", func(t *testing.T) {
		e := newPathEnv(t)
		rounds(t, e, 30, fresh(e, 10, false), func(ids []int) error { return e.c.UnsubscribeLists(ids, []int{e.gd, e.g1}, nil) },
			func(ids []int) error { return e.c.BlocklistSubscribers(ids) })
	})
	t.Run("draw x import of normal people", func(t *testing.T) {
		e := newPathEnv(t)
		for round := 0; round < 15; round++ {
			src := e.list(fmt.Sprintf("DS%d", round), "single")
			ids := e.subs(src, 40, "confirmed", `{}`)
			var wg sync.WaitGroup
			errs := make(chan error, 2)
			wg.Add(2)
			go func() {
				defer wg.Done()
				if _, _, err := e.draw(src, count(30)); err != nil {
					errs <- err
				}
			}()
			go func() {
				defer wg.Done()
				tx, err := e.db.Beginx()
				if err != nil {
					errs <- err
					return
				}
				defer tx.Rollback()
				for _, id := range ids {
					if _, err := tx.Exec(e.drawEnv.q["upsert-subscriber"], e.uuidOf(id), e.emailOf(id), "x", `{}`, pq.Array([]int{src}), "confirmed", true, true); err != nil {
						errs <- err
						return
					}
				}
				if err := tx.Commit(); err != nil {
					errs <- err
				}
			}()
			wg.Wait()
			close(errs)
			for err := range errs {
				t.Fatalf("round %d: %v", round, err)
			}
		}
	})
}

// The migration on a database that has people who are blocked and still have active rows (what a
// production database looks like before .29): the active rows of the blocked become mechanical, a real
// refusal stays real, everybody else's rows are byte-for-byte as they were, the trash is treated the same,
// and a second run changes nothing.
func TestBlockMigrationBackfill(t *testing.T) {
	db, _, _ := dynamicTestDBUntil(t, "-- AXM block state (LST-117).")
	var cols int
	db.Get(&cols, `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=current_schema() AND column_name='axm_inactive_by_block'`)
	if cols != 0 {
		t.Fatal("the schema before the block already has the columns")
	}
	list := func(name, optin string) int {
		var id int
		db.Get(&id, `INSERT INTO lists(uuid,name,type,optin) VALUES(gen_random_uuid(),$1,'private',$2) RETURNING id`, name, optin)
		return id
	}
	person := func(name, status string) int {
		var id int
		db.Get(&id, `INSERT INTO subscribers(uuid,email,name,status) VALUES(gen_random_uuid(),$1,$1,'enabled') RETURNING id`, name+"@example.invalid")
		_ = status
		return id
	}
	l1, l2, l3 := list("L1", "single"), list("L2", "double"), list("L3", "single")
	blocked, blockedReal, plain, refuser := person("b1", ""), person("b2", ""), person("n1", ""), person("n2", "")
	join := func(p, l int, st string) {
		db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status,meta) VALUES($1,$2,$3,'{"k":1}')`, p, l, st)
	}
	join(blocked, l1, "confirmed")
	join(blocked, l2, "unconfirmed")
	join(blocked, l3, "unsubscribed") // a real refusal before the block
	join(blockedReal, l1, "unsubscribed")
	join(plain, l1, "confirmed")
	join(plain, l2, "unconfirmed")
	join(refuser, l1, "unsubscribed")
	join(refuser, l3, "confirmed")
	// The trash: one list with rows of a blocked and of an active person.
	db.MustExec(`INSERT INTO axm_deleted_lists(list_id,uuid,name,list) VALUES(900001,gen_random_uuid(),'T','{}')`)
	for _, r := range []struct {
		p  int
		st string
	}{{blocked, "confirmed"}, {blocked, "unsubscribed"}, {plain, "confirmed"}} {
		if r.p == blocked && r.st == "unsubscribed" {
			db.MustExec(`INSERT INTO axm_deleted_lists(list_id,uuid,name,list) VALUES(900002,gen_random_uuid(),'T2','{}')`)
			db.MustExec(`INSERT INTO axm_deleted_list_subs(list_id,subscriber_id,status) VALUES(900002,$1,'unsubscribed')`, r.p)
			continue
		}
		db.MustExec(`INSERT INTO axm_deleted_list_subs(list_id,subscriber_id,status) VALUES(900001,$1,$2)`, r.p, r.st)
	}
	// They are blocked the way the version before did it: the status only, rows untouched.
	db.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id IN ($1,$2)`, blocked, blockedReal)
	const fp = `SELECT COALESCE(string_agg(subscriber_id||'/'||list_id||'/'||status||'/'||meta::text||'/'||created_at::text||'/'||updated_at::text, ' ' ORDER BY subscriber_id, list_id), '') FROM subscriber_lists WHERE subscriber_id = ANY($1)`
	var othersBefore string
	db.Get(&othersBefore, fp, pq.Array([]int{plain, refuser}))

	run := func() {
		if err := migrations.V6_2_1_axm_29(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	state := func(table string, sub int) string {
		var rows []string
		db.Select(&rows, fmt.Sprintf(`SELECT list_id||':'||status||'/'||axm_inactive_by_block||'/'||COALESCE(axm_block_prev_status::text,'-') FROM %s WHERE subscriber_id=$1 ORDER BY list_id`, table), sub)
		return strings.Join(rows, " ")
	}
	run()
	want := map[string]string{
		"b1 live":  fmt.Sprintf("%d:unsubscribed/true/confirmed %d:unsubscribed/true/unconfirmed %d:unsubscribed/false/-", l1, l2, l3),
		"b2 live":  fmt.Sprintf("%d:unsubscribed/false/-", l1),
		"n1 live":  fmt.Sprintf("%d:confirmed/false/- %d:unconfirmed/false/-", l1, l2),
		"n2 live":  fmt.Sprintf("%d:unsubscribed/false/- %d:confirmed/false/-", l1, l3),
		"b1 trash": "900001:unsubscribed/true/confirmed 900002:unsubscribed/false/-",
		"n1 trash": "900001:confirmed/false/-",
	}
	got := map[string]string{
		"b1 live": state("subscriber_lists", blocked), "b2 live": state("subscriber_lists", blockedReal),
		"n1 live": state("subscriber_lists", plain), "n2 live": state("subscriber_lists", refuser),
		"b1 trash": state("axm_deleted_list_subs", blocked), "n1 trash": state("axm_deleted_list_subs", plain),
	}
	for k, w := range want {
		if got[k] != w {
			t.Fatalf("%s: got %q want %q", k, got[k], w)
		}
	}
	var othersAfter string
	db.Get(&othersAfter, fp, pq.Array([]int{plain, refuser}))
	if othersAfter != othersBefore {
		t.Fatalf("rows of people who are not blocked changed\n%s\n%s", othersBefore, othersAfter)
	}
	var valid bool
	db.Get(&valid, `SELECT bool_and(convalidated) FROM pg_constraint WHERE conname='axm_inactive_by_block_unsub'`)
	if !valid {
		t.Fatal("the constraint is not validated")
	}
	var all1, since1 string
	db.Get(&all1, `SELECT string_agg(subscriber_id||'/'||list_id||'/'||status||'/'||axm_inactive_by_block||'/'||COALESCE(axm_block_prev_status::text,'-')||'/'||updated_at::text, ' ' ORDER BY subscriber_id, list_id) FROM subscriber_lists`)
	db.Get(&since1, `SELECT value::text FROM settings WHERE key='axm.block_state_since'`)
	run() // again: nothing changes, the date of the setting stays
	var all2, since2 string
	db.Get(&all2, `SELECT string_agg(subscriber_id||'/'||list_id||'/'||status||'/'||axm_inactive_by_block||'/'||COALESCE(axm_block_prev_status::text,'-')||'/'||updated_at::text, ' ' ORDER BY subscriber_id, list_id) FROM subscriber_lists`)
	db.Get(&since2, `SELECT value::text FROM settings WHERE key='axm.block_state_since'`)
	if all1 != all2 || since1 != since2 || since1 == "" {
		t.Fatalf("a second run changed something\n%s\n%s\n%s %s", all1, all2, since1, since2)
	}
	// After the migration a person cannot be given an active row while blocked.
	db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) SELECT $1,$2,'confirmed' ON CONFLICT DO NOTHING`, blockedReal, l2)
	var n int
	db.Get(&n, `SELECT COUNT(*) FROM subscriber_lists WHERE subscriber_id=$1 AND status!='unsubscribed'`, blockedReal)
	if n != 0 {
		t.Fatalf("a blocked person got %d active rows after the migration", n)
	}
}
