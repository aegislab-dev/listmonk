package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/internal/i18n"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

// LST-106: a bulk action by query counts the people it reaches before it changes anything
// (for its audit row and for the numbers it answers). When that count cannot be made, or
// the condition reads a table the conditions may not read, the whole action is refused:
// an error answer, no subscriber or subscription changed, no audit row.

// countEnv is the boundary database with the real English texts in the core's errors, the
// SQL condition permission for both a user who manages all lists and a team member, and the
// two users.
type countEnv struct {
	*boundaryEnv
	adminU, memberU auth.User
}

func newCountEnv(t *testing.T) *countEnv {
	e := &countEnv{boundaryEnv: newBoundaryEnv(t)}
	_, file, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../i18n/en.json"))
	if err != nil {
		t.Fatal(err)
	}
	texts, err := i18n.New(b)
	if err != nil {
		t.Fatal(err)
	}
	e.a.core = core.New(&core.Opt{DB: e.db, Queries: e.q, Log: log.New(io.Discard, "", 0), I18n: texts}, nil)
	e.a.i18n = texts
	e.db.MustExec(`UPDATE roles SET permissions = permissions || '{subscribers:sql_query}' WHERE id IN (1, $1)`, e.memberRole)
	e.adminU, e.memberU = e.as(e.superAdmin), e.as(e.ua)
	return e
}

// reply runs a handler and returns the status and the text of its answer (the error text when
// it answered with an error).
func (e *teamsEnv) reply(h echo.HandlerFunc, user auth.User, method, target, body string) (int, string) {
	e.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set(auth.UserHTTPCtxKey, user)
	if err := h(c); err != nil {
		if he, ok := err.(*echo.HTTPError); ok {
			return he.Code, fmt.Sprint(he.Message)
		}
		if err == auth.ErrPermDenied {
			return http.StatusForbidden, ""
		}
		e.t.Fatal(err)
	}
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

// state is every subscriber and subscription as text, to see that a request changed nothing.
func (e *teamsEnv) state() string {
	e.t.Helper()
	var subs, lists string
	e.get(&subs, `SELECT COALESCE(string_agg(id || ':' || name || ':' || status::TEXT, ',' ORDER BY id), '') FROM subscribers`)
	e.get(&lists, `SELECT COALESCE(string_agg(subscriber_id || ':' || list_id || ':' || status::TEXT, ',' ORDER BY subscriber_id, list_id), '') FROM subscriber_lists`)
	return subs + "|" + lists
}

func (e *teamsEnv) subAudits() int {
	e.t.Helper()
	var n int
	e.get(&n, `SELECT COUNT(*) FROM axm_audit_log WHERE action LIKE 'subscriber.%'`)
	return n
}

// readPlans counts the table checks of the subscriber COUNTs. With failAt > 0 the check with that
// number fails with a statement timeout, after it has put its transaction into the aborted state.
func readPlans(t *testing.T, failAt int) *int {
	t.Helper()
	calls := 0
	t.Cleanup(core.WrapCountTableCheck(func(orig core.CheckSubCountTablesFunc) core.CheckSubCountTablesFunc {
		return func(tx *sqlx.Tx, stmt string, args ...any) (error, error) {
			calls++
			if calls == failAt {
				// The transaction is aborted: a COUNT that still ran in it would answer "current transaction is aborted".
				_, _ = tx.Exec("SELECT 1/0")
				return nil, &pq.Error{Code: "57014", Message: "canceling statement due to statement timeout"}
			}
			return orig(tx, stmt, args...)
		}
	}))
	return &calls
}

// bulkAction is one of the five bulk actions by query, as a request.
type bulkAction struct {
	name, method, target string
	h                    func(a *App) echo.HandlerFunc
	body                 func(e *countEnv, cond string) string
	// reads is how many plan reads a normal run makes for a user who manages all lists and for
	// a team member.
	readsAll, readsMember int
}

func bulkActions() []bulkAction {
	lists := func(action string) func(e *countEnv, cond string) string {
		return func(e *countEnv, cond string) string {
			return fmt.Sprintf(`{"query":%q,"list_ids":[%d],"action":%q,"target_list_ids":[%d],"status":"confirmed"}`, cond, e.aList, action, e.bothList)
		}
	}
	plain := func(e *countEnv, cond string) string {
		return fmt.Sprintf(`{"query":%q,"list_ids":[%d]}`, cond, e.aList)
	}
	return []bulkAction{
		{"delete", "POST", "/api/subscribers/query/delete", func(a *App) echo.HandlerFunc { return a.DeleteSubscribersByQuery }, plain, 1, 4},
		{"blocklist", "PUT", "/api/subscribers/query/blocklist", func(a *App) echo.HandlerFunc { return a.BlocklistSubscribersByQuery }, plain, 1, 4},
		{"add", "PUT", "/api/subscribers/query/lists", func(a *App) echo.HandlerFunc { return a.ManageSubscriberListsByQuery }, lists("add"), 1, 1},
		{"remove", "PUT", "/api/subscribers/query/lists", func(a *App) echo.HandlerFunc { return a.ManageSubscriberListsByQuery }, lists("remove"), 1, 1},
		{"unsubscribe", "PUT", "/api/subscribers/query/lists", func(a *App) echo.HandlerFunc { return a.ManageSubscriberListsByQuery }, lists("unsubscribe"), 1, 1},
	}
}

func (e *countEnv) users() map[string]auth.User {
	return map[string]auth.User{"admin": e.adminU, "member": e.memberU}
}

func (b bulkAction) reads(user string) int {
	if user == "admin" {
		return b.readsAll
	}
	return b.readsMember
}

const sqlAllowedCond = `subscribers.attribs->>'city' = 'Seoul'`

// A condition that reads a table the conditions may not read is refused when the action counts,
// by every action and for both users: 400 with the table named, nothing changed, no audit row.
func TestBulkQueryPrecheckRefusesForbiddenTable(t *testing.T) {
	e := newCountEnv(t)
	before := e.state()
	for _, cond := range []string{`EXISTS (SELECT 1 FROM users)`, `subscribers.id IN (SELECT id FROM settings)`} {
		for user, u := range e.users() {
			for _, act := range bulkActions() {
				code, msg := e.reply(act.h(e.a), u, act.method, act.target, act.body(e, cond))
				if code != http.StatusBadRequest || !strings.Contains(msg, "is not allowed") {
					t.Errorf("%s %s %q: %d %q", user, act.name, cond, code, msg)
				}
				if e.state() != before || e.subAudits() != 0 {
					t.Fatalf("%s %s %q: something changed (audit rows %d)", user, act.name, cond, e.subAudits())
				}
			}
		}
	}
}

// A condition that only the COUNT cannot run (its statement has fewer parameters than the
// condition names) refuses the whole action, for every action and both users. The writer's
// mistake is a 400 (LST-111); it was a 500 before.
func TestBulkQueryPrecheckRefusesUncountableCondition(t *testing.T) {
	e := newCountEnv(t)
	before := e.state()
	for user, u := range e.users() {
		for _, act := range bulkActions() {
			code, msg := e.reply(act.h(e.a), u, act.method, act.target, act.body(e, "subscribers.email >= $4"))
			t.Logf("%s %s: %d %s", user, act.name, code, msg)
			if code != http.StatusBadRequest {
				t.Errorf("%s %s: %d %q", user, act.name, code, msg)
			}
			if e.state() != before || e.subAudits() != 0 {
				t.Fatalf("%s %s: something changed (audit rows %d)", user, act.name, e.subAudits())
			}
		}
	}
}

// Any one of the plan reads before the action fails: the answer is a 500, the COUNT of that read
// and every step after it do not run, nothing is changed, and no audit row is written. The
// member's delete and blocklist read four times (the audit count, the two numbers of the
// locked people, and the export that picks the people); everything else reads once.
func TestBulkQueryPrecheckFailureRefusesWholeAction(t *testing.T) {
	e := newCountEnv(t)
	before := e.state()
	for user, u := range e.users() {
		for _, act := range bulkActions() {
			for n := 1; n <= act.reads(user); n++ {
				calls := readPlans(t, n)
				code, msg := e.reply(act.h(e.a), u, act.method, act.target, act.body(e, sqlAllowedCond))
				if code != http.StatusInternalServerError || !strings.Contains(msg, "canceling statement") || strings.Contains(msg, "aborted") {
					t.Errorf("%s %s read %d: %d %q", user, act.name, n, code, msg)
				}
				if *calls != n {
					t.Errorf("%s %s read %d: %d plan reads", user, act.name, n, *calls)
				}
				if e.state() != before || e.subAudits() != 0 {
					t.Fatalf("%s %s read %d: something changed (audit rows %d)", user, act.name, n, e.subAudits())
				}
			}
		}
	}
}

// A normal condition does what it did: the answer, the changed rows and the audit row are the
// same as before (the transcript is logged to compare with the base branch), and the plan is
// read as many times as the failure test expects.
func TestBulkQueryPrecheckNormalRunsAreUnchanged(t *testing.T) {
	for _, user := range []string{"admin", "member"} {
		for _, act := range bulkActions() {
			t.Run(user+"/"+act.name, func(t *testing.T) {
				e := newCountEnv(t)
				calls := readPlans(t, 0)
				code, msg := e.reply(act.h(e.a), e.users()[user], act.method, act.target, act.body(e, sqlAllowedCond))
				if code != 200 {
					t.Fatalf("%d %s", code, msg)
				}
				var detail string
				var count int
				e.get(&detail, `SELECT COALESCE((SELECT detail::TEXT FROM axm_audit_log WHERE action LIKE 'subscriber.%' ORDER BY id DESC LIMIT 1), 'none')`)
				e.get(&count, `SELECT COALESCE((SELECT count FROM axm_audit_log WHERE action LIKE 'subscriber.%' ORDER BY id DESC LIMIT 1), -1)`)
				t.Logf("TRANSCRIPT %s/%s\nanswer: %s\nreads: %d\naudit rows: %d count: %d detail: %s\nstate: %s", user, act.name, msg, *calls, e.subAudits(), count, detail, e.state())
				if e.subAudits() != 1 {
					t.Errorf("audit rows: %d", e.subAudits())
				}
				if *calls != act.reads(user) {
					t.Errorf("%d plan reads, the failure test expects %d", *calls, act.reads(user))
				}
			})
		}
	}
}

// Without any condition ("all") the action counts from the cached total and still runs.
func TestBulkQueryPrecheckAllRunsAreUnchanged(t *testing.T) {
	for _, user := range []string{"admin", "member"} {
		for _, act := range bulkActions()[:2] {
			t.Run(user+"/"+act.name, func(t *testing.T) {
				e := newCountEnv(t)
				calls := readPlans(t, 0)
				body := fmt.Sprintf(`{"all":true,"list_ids":[%d]}`, e.aList)
				code, msg := e.reply(act.h(e.a), e.users()[user], act.method, act.target, body)
				if code != 200 {
					t.Fatalf("%d %s", code, msg)
				}
				var detail string
				var count int
				e.get(&detail, `SELECT COALESCE((SELECT detail::TEXT FROM axm_audit_log WHERE action LIKE 'subscriber.%' ORDER BY id DESC LIMIT 1), 'none')`)
				e.get(&count, `SELECT COALESCE((SELECT count FROM axm_audit_log WHERE action LIKE 'subscriber.%' ORDER BY id DESC LIMIT 1), -1)`)
				t.Logf("TRANSCRIPT %s/%s all\nanswer: %s\nreads: %d\naudit rows: %d count: %d detail: %s\nstate: %s", user, act.name, msg, *calls, e.subAudits(), count, detail, e.state())
				if e.subAudits() != 1 {
					t.Errorf("audit rows: %d", e.subAudits())
				}
			})
		}
	}
}

// The subscribers screen and the export keep answering a condition whose statement is wrong
// with the COUNT's own error, a 500.
func TestQueryAndExportKeepErrors(t *testing.T) {
	e := newCountEnv(t)
	code, msg := e.reply(e.a.QuerySubscribers, e.adminU, "GET", fmt.Sprintf("/api/subscribers?query=subscribers.id%%20%%3E%%3D%%20%%244&list_id=%d", e.aList), "")
	t.Logf("screen: %d %s", code, msg)
	if code != http.StatusBadRequest || !strings.Contains(msg, "got 3 parameters but the statement requires 4") {
		t.Errorf("screen: %d %q", code, msg)
	}
	code, msg = e.reply(e.a.ExportSubscribers, e.adminU, "GET", fmt.Sprintf("/api/subscribers/export?query=subscribers.id%%20%%3E%%3D%%20%%246&list_id=%d", e.aList), "")
	t.Logf("export: %d %s", code, msg)
	if code != http.StatusBadRequest || !strings.Contains(msg, "could not determine data type of parameter $4") {
		t.Errorf("export: %d %q", code, msg)
	}
	// A plan read that fails ends them the same way, before the COUNT.
	calls := readPlans(t, 1)
	code, msg = e.reply(e.a.QuerySubscribers, e.adminU, "GET", fmt.Sprintf("/api/subscribers?query=%s&list_id=%d", "subscribers.id%20%3E%200", e.aList), "")
	if code != http.StatusInternalServerError || !strings.Contains(msg, "canceling statement") || strings.Contains(msg, "aborted") || *calls != 1 {
		t.Errorf("screen with a failed plan read: %d %q (%d reads)", code, msg, *calls)
	}
}

// The same for "all, with no condition": the audit count and the people reached come from the cached
// totals, which are refreshed first. A refresh that fails refuses the action: before this a
// delete went on with a number that was one person behind (LST-106).
func TestBulkQueryAllRefusedWhenCacheCannotBeRefreshed(t *testing.T) {
	for _, act := range bulkActions()[:2] {
		t.Run(act.name, func(t *testing.T) {
			e := newCountEnv(t)
			db := withSearchPath(t, e.dsn, e.schema+",public")
			if strings.HasPrefix(db, "postgres") {
				db += "&lock_timeout=100ms"
			} else {
				db += " lock_timeout=100ms"
			}
			d, err := sqlx.Connect("postgres", db)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			e.a.core = core.New(&core.Opt{DB: d.Unsafe(), Queries: e.q, Log: log.New(io.Discard, "", 0), I18n: e.a.i18n}, nil)

			e.db.MustExec(`REFRESH MATERIALIZED VIEW mat_list_subscriber_stats`)
			e.person("late", e.aList, "confirmed") // the cache is one person behind
			before := e.state()

			tx, err := e.db.Beginx()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if _, err := tx.Exec(`SELECT 1 FROM mat_list_subscriber_stats LIMIT 1`); err != nil {
				t.Fatal(err)
			}
			code, msg := e.reply(act.h(e.a), e.adminU, act.method, act.target, `{"all":true}`)
			if code != http.StatusInternalServerError || !strings.Contains(msg, "lock timeout") {
				t.Errorf("%d %q", code, msg)
			}
			if e.state() != before || e.subAudits() != 0 {
				t.Fatalf("something changed (audit rows %d)", e.subAudits())
			}

			// The reader is gone: the cache is refreshed, the action runs, and its count is the real one.
			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}
			var total int
			e.get(&total, `SELECT COUNT(*) FROM subscribers`)
			if code, msg := e.reply(act.h(e.a), e.adminU, act.method, act.target, `{"all":true}`); code != 200 {
				t.Fatalf("%d %s", code, msg)
			}
			var count int
			e.get(&count, `SELECT count FROM axm_audit_log WHERE action LIKE 'subscriber.%'`)
			if count != total {
				t.Errorf("audit count %d, the action reached %d", count, total)
			}
		})
	}
}
