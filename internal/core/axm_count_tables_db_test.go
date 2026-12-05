package core

import (
	"errors"
	"net/http"
	urlpkg "net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sqlx "github.com/jmoiron/sqlx"
	"github.com/knadh/listmonk/internal/i18n"
	"github.com/lib/pq"
)

// LST-106: the COUNT of a subscriber query checks its tables before it runs, in its own
// transaction, and fails closed. The messages are read with the real English texts, because an
// empty I18n answers with the bare key and hides what the error said.

func realI18n(t *testing.T) *i18n.I18n {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../i18n/en.json"))
	if err != nil {
		t.Fatal(err)
	}
	i, err := i18n.New(b)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

// failExplainAt makes the n-th table check (1 = the first) fail with a statement timeout, after it has
// put its transaction into the aborted state. It returns a pointer to the number of checks so far.
func failExplainAt(t *testing.T, n int) *int {
	t.Helper()
	calls := 0
	t.Cleanup(WrapCountTableCheck(func(orig CheckSubCountTablesFunc) CheckSubCountTablesFunc {
		return func(tx *sqlx.Tx, stmt string, args ...any) (error, error) {
			calls++
			if calls == n {
				// The transaction is aborted: a COUNT that still ran in it would answer "current transaction is aborted".
				_, _ = tx.Exec("SELECT 1/0")
				return nil, &pq.Error{Code: "57014", Message: "canceling statement due to statement timeout"}
			}
			return orig(tx, stmt, args...)
		}
	}))
	return &calls
}

func wantHTTP(t *testing.T, err error, code int, text string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want %d %q", code, text)
	}
	if got := httpStatus(err); got != code {
		t.Fatalf("status %d (%v), want %d %q", got, err, code, text)
	}
	if !strings.Contains(err.Error(), text) {
		t.Fatalf("error %q does not contain %q", err.Error(), text)
	}
}

// A condition that reads a table the conditions may not read is refused before the COUNT runs,
// whichever lists are given. A condition on the allowed tables counts what it did before.
func TestCountSubscribersMatchingTables(t *testing.T) {
	e := newBulkEnv(t)
	e.c.i18n = realI18n(t)
	lists := map[string][]int{"A": {e.listA}, "A,B": {e.listA, e.listB}, "empty": {}, "nil": nil}
	for _, exp := range []string{
		`EXISTS (SELECT 1 FROM users)`,
		`subscribers.id IN (SELECT id FROM bulk_secret)`,
		`(SELECT COUNT(*) FROM settings) >= 0`,
		`EXISTS (SELECT 1 FROM sessions)`,
	} {
		for name, ids := range lists {
			n, err := e.c.CountSubscribersMatching("", exp, ids, "")
			if err == nil {
				t.Errorf("%q on lists %s: counted %d", exp, name, n)
				continue
			}
			wantHTTP(t, err, http.StatusBadRequest, "is not allowed")
		}
	}

	const seoul = `subscribers.attribs->>'city' = 'Seoul'`
	for _, c := range []struct {
		name string
		ids  []int
		want int
	}{{"A", []int{e.listA}, 1}, {"A,B", []int{e.listA, e.listB}, 2}, {"empty", []int{}, 3}, {"nil", nil, 3}} {
		if n, err := e.c.CountSubscribersMatching("", seoul, c.ids, ""); err != nil || n != c.want {
			t.Errorf("Seoul on lists %s: %d %v, want %d", c.name, n, err, c.want)
		}
	}
	// What a team member's bulk action adds to a condition stays countable.
	if n, err := e.c.CountSubscribersMatching("", AndSQLExp(seoul, SharedSubscriberExclusion([]int{e.listA})), []int{e.listA}, ""); err != nil || n != 1 {
		t.Errorf("Seoul without the shared: %d %v", n, err)
	}
	exp := `subscribers.id IN (SELECT subscriber_id FROM subscriber_lists sl JOIN lists l ON l.id = sl.list_id WHERE l.name = 'A')
		AND NOT EXISTS (SELECT 1 FROM bounces b WHERE b.subscriber_id = subscribers.id)
		AND NOT EXISTS (SELECT 1 FROM campaign_views v JOIN campaigns c ON c.id = v.campaign_id WHERE v.subscriber_id = subscribers.id)
		AND NOT EXISTS (SELECT 1 FROM link_clicks k JOIN links ON links.id = k.link_id WHERE k.subscriber_id = subscribers.id)`
	if n, err := e.c.CountSubscribersMatching("", exp, nil, ""); err != nil || n != 2 {
		t.Errorf("allowed tables: %d %v", n, err)
	}
}

// A condition that names a parameter the COUNT does not have is the writer's mistake: a 400 with the
// database's own words, from the screen, the export and the count of a bulk action (LST-111; it was
// a 500).
func TestCountCallersKeepPlanErrors(t *testing.T) {
	e := newBulkEnv(t)
	e.c.i18n = realI18n(t)
	for _, ids := range [][]int{{e.listA}, {e.listA, e.listB}} {
		_, _, err := e.c.QuerySubscribers("", "subscribers.id >= $4", ids, "", "asc", "", 0, 100)
		wantHTTP(t, err, http.StatusBadRequest, "got 3 parameters but the statement requires 4")
		// A number left out is the server's own error (42P18).
		_, _, err = e.c.QuerySubscribers("", "subscribers.id >= $5", ids, "", "asc", "", 0, 100)
		wantHTTP(t, err, http.StatusBadRequest, "parameter")
	}
	_, err := e.c.ExportSubscribers("", "subscribers.id >= $6", nil, []int{e.listA}, "", 100)
	wantHTTP(t, err, http.StatusBadRequest, "could not determine data type of parameter $4")
	_, err = e.c.CountSubscribersMatching("", "subscribers.id >= $4", []int{e.listA}, "")
	wantHTTP(t, err, http.StatusBadRequest, "got 3 parameters but the statement requires 4")
}

// Only the writer's parameter mistakes are told apart: a cancelled statement, a lost connection and
// the like stay the server's.
func TestIsParamBindError(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{errors.New("pq: got 3 parameters but the statement requires 4"), true},
		{&pq.Error{Code: "42P18"}, true},
		{&pq.Error{Code: "42P02"}, true},
		{&pq.Error{Code: "57014"}, false}, // query_canceled
		{&pq.Error{Code: "42601"}, false}, // syntax_error
		{errors.New("driver: bad connection"), false},
		{errors.New("canceling statement due to statement timeout"), false},
	} {
		if got := isParamBindError(c.err); got != c.want {
			t.Errorf("%v: %v, want %v", c.err, got, c.want)
		}
	}
}

// A COUNT whose table check fails does not run: the check and the COUNT share a transaction, and
// the check's failure ends the call with a 500.
func TestCountCheckFailureStopsTheCount(t *testing.T) {
	e := newBulkEnv(t)
	e.c.i18n = realI18n(t)
	const seoul = `subscribers.attribs->>'city' = 'Seoul'`
	run := map[string]func() error{
		"count": func() error { _, err := e.c.CountSubscribersMatching("", seoul, []int{e.listA}, ""); return err },
		"count of a refused condition": func() error {
			_, err := e.c.CountSubscribersMatching("", `EXISTS (SELECT 1 FROM users)`, []int{e.listA}, "")
			return err
		},
		"screen": func() error {
			_, _, err := e.c.QuerySubscribers("", seoul, []int{e.listA}, "", "asc", "", 0, 100)
			return err
		},
		"export": func() error {
			_, err := e.c.ExportSubscribers("", seoul, nil, []int{e.listA}, "", 100)
			return err
		},
	}
	for name, f := range run {
		calls := failExplainAt(t, 1)
		err := f()
		wantHTTP(t, err, http.StatusInternalServerError, "canceling statement")
		if strings.Contains(err.Error(), "aborted") {
			t.Errorf("%s: the COUNT ran after the failed check: %v", name, err)
		}
		if *calls != 1 {
			t.Errorf("%s: %d plan reads, want 1", name, *calls)
		}
	}
}

// lockTimeoutDB opens another connection pool to the test schema where a statement waits at most
// 100 ms for a lock.
func lockTimeoutDB(t *testing.T, db *sqlx.DB) *sqlx.DB {
	t.Helper()
	var schema string
	if err := db.Get(&schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	dsn := os.Getenv("AXM_TEST_DB_URL")
	if strings.HasPrefix(dsn, "postgres") {
		u, err := urlpkg.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		v := u.Query()
		v.Set("search_path", schema+",public")
		v.Set("lock_timeout", "100ms")
		u.RawQuery = v.Encode()
		dsn = u.String()
	} else {
		dsn += " search_path=" + schema + ",public lock_timeout=100ms"
	}
	d, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(2)
	t.Cleanup(func() { d.Close() })
	return d
}

// A bulk action with no condition counts from the cached totals, which are refreshed first. When
// the refresh fails the count does not go on with the old numbers: it fails, so the action is
// refused (LST-106). The screen's count is not touched by this, and neither is a site that keeps
// its cache on purpose (CacheSlowQueries).
func TestCountStaleCacheRefusesBulkCount(t *testing.T) {
	e := newBulkEnv(t)
	e.c.i18n = realI18n(t)
	c := testCore(t, lockTimeoutDB(t, e.db), e.q)
	c.i18n = e.c.i18n

	e.db.MustExec(`REFRESH MATERIALIZED VIEW mat_list_subscriber_stats`)
	testSub(e.db, `{}`, "enabled") // the cache is one person behind
	var cached int
	if err := e.db.Get(&cached, `SELECT COALESCE(SUM(subscriber_count), 0) FROM mat_list_subscriber_stats WHERE list_id = 0`); err != nil {
		t.Fatal(err)
	}

	// Somebody reads the cache and holds the read: the refresh cannot get its lock.
	tx, err := e.db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }() // a failed check must not leave the lock to block the schema's drop
	if _, err := tx.Exec(`SELECT 1 FROM mat_list_subscriber_stats LIMIT 1`); err != nil {
		t.Fatal(err)
	}
	n, err := c.CountSubscribersMatching("", "", nil, "")
	wantHTTP(t, err, http.StatusInternalServerError, "lock timeout")
	if n != 0 {
		t.Errorf("counted %d with a cache that could not be refreshed", n)
	}
	// What the screen asks (a count with the cache) is not made to fail by it: it uses what is there.
	if got, err := c.getSubscriberCount("", "", "", nil); err != nil || got != cached {
		t.Errorf("screen count: %d %v, want the cached %d", got, err, cached)
	}
	// A site that keeps its cache on purpose is not refreshed and so never refused.
	c.consts.CacheSlowQueries = true
	if got, err := c.CountSubscribersMatching("", "", nil, ""); err != nil || got != cached {
		t.Errorf("kept cache: %d %v, want %d", got, err, cached)
	}
	c.consts.CacheSlowQueries = false

	// Without the other reader the refresh works and the count is current.
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got, err := c.CountSubscribersMatching("", "", nil, ""); err != nil || got != cached+1 {
		t.Errorf("after the refresh: %d %v, want %d", got, err, cached+1)
	}
}

// The relations a COUNT's check names stay locked until the COUNT is done: a change of their
// definition has to wait for it (LST-106). Right after the check, a schema change on another
// connection cannot get its lock; once the COUNT has ended it can.
func TestCountKeepsCheckedRelationsLocked(t *testing.T) {
	e := newBulkEnv(t)
	e.c.i18n = realI18n(t)
	alter := func() error {
		tx, err := e.db.Beginx()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`SET LOCAL lock_timeout = '150ms'`); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(`ALTER TABLE subscribers ADD COLUMN lst106_probe INT`)
		return err
	}
	var duringCheck error
	t.Cleanup(WrapCountTableCheck(func(orig CheckSubCountTablesFunc) CheckSubCountTablesFunc {
		return func(tx *sqlx.Tx, stmt string, args ...any) (error, error) {
			refused, planErr := orig(tx, stmt, args...)
			duringCheck = alter()
			return refused, planErr
		}
	}))
	n, err := e.c.CountSubscribersMatching("", `subscribers.attribs->>'city' = 'Seoul'`, []int{e.listA}, "")
	if err != nil || n != 1 {
		t.Fatalf("count: %d %v", n, err)
	}
	if duringCheck == nil || !strings.Contains(duringCheck.Error(), "lock timeout") {
		t.Errorf("a schema change got through while the COUNT's transaction was open: %v", duringCheck)
	}
	if err := alter(); err != nil {
		t.Errorf("a schema change still waits after the COUNT: %v", err)
	}
}
