package core

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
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

// failExplainAt makes the n-th plan read (1 = the first) fail with a statement timeout, after it
// has put its transaction into the aborted state: a COUNT that still ran would then answer
// "current transaction is aborted". It returns a pointer to the number of plan reads so far.
func failExplainAt(t *testing.T, n int) *int {
	t.Helper()
	calls := 0
	t.Cleanup(WrapExplainSubCount(func(orig ExplainSubCountFunc) ExplainSubCountFunc {
		return func(tx *sqlx.Tx, stmt string, args ...any) (string, error) {
			calls++
			if calls == n {
				_, _ = tx.Exec("SELECT 1/0")
				return "", &pq.Error{Code: "57014", Message: "canceling statement due to statement timeout"}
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

// What the screen and the export do with a condition whose statement is wrong stays as it was: the
// COUNT's own error, as a 500.
func TestCountCallersKeepPlanErrors(t *testing.T) {
	e := newBulkEnv(t)
	e.c.i18n = realI18n(t)
	for _, ids := range [][]int{{e.listA}, {e.listA, e.listB}} {
		_, _, err := e.c.QuerySubscribers("", "subscribers.id >= $4", ids, "", "asc", "", 0, 100)
		wantHTTP(t, err, http.StatusInternalServerError, "got 3 parameters but the statement requires 4")
	}
	_, err := e.c.ExportSubscribers("", "subscribers.id >= $6", nil, []int{e.listA}, "", 100)
	wantHTTP(t, err, http.StatusInternalServerError, "could not determine data type of parameter $4")
}

// A COUNT whose plan check fails does not run: the check and the COUNT share a transaction, and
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
