package core

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

// LST-110: the check of a user's condition (CheckSQLExp) against a real database.

// chkKinds are the five kinds of request, each with the lists and the conditions the handler
// would pass: one list and two lists (the multi statements).
var chkKinds = []struct {
	name string
	kind SQLExpKind
}{
	{"search", SQLExpSearch}, {"export", SQLExpExport}, {"bulk-all", SQLExpBulkAll},
	{"bulk-part", SQLExpBulkPart}, {"list-change", SQLExpListChange},
}

// The check passes what a statement takes as its own, and stops a condition that leaves its
// parentheses or never ends what it started. The first four rows are the ones a plain `ARRAY[]`
// would refuse (a scalar SELECT, a WITH query, VALUES, a UNION).
func TestSQLExpCheckVerdicts(t *testing.T) {
	e := newScopeEnv(t)
	for _, tc := range []struct {
		exp    string
		refuse bool
	}{
		{"SELECT TRUE", false},
		{"WITH x AS (SELECT TRUE AS b) SELECT b FROM x", false},
		{"VALUES (TRUE)", false},
		{"SELECT TRUE UNION SELECT FALSE", false},
		{"SELECT count(*) > 0 FROM subscriber_lists sl WHERE sl.subscriber_id = subscribers.id", false},
		{"subscribers.name = 's1'", false},
		{"subscribers.name = $$)$$", false},
		{"subscribers.name = $t$)$t$", false},
		{"subscribers.name = E'\n)'", false},
		{"subscribers.name = 'a' -- ) memo", false},
		{"/* ( /* ) */ ) */ TRUE", false},
		{"subscribers.\"na)me\" IS NULL OR TRUE", false},
		{"subscribers.id IN (SELECT id FROM subscribers)", false},
		// An escape out of the parentheses (LST-105 review).
		{"TRUE) OR (TRUE", true},
		{"SELECT TRUE) OR (TRUE", true},
		{"TRUE)) OR ((TRUE", true},
		{"SELECT TRUE)) OR ((TRUE", true},
		{"SELECT TRUE) UNION (SELECT TRUE", true},
		{"TRUE) UNION (SELECT subscribers.* FROM subscribers", true},
		// Never ended.
		{"TRUE OR $$", true},
		{"TRUE OR '", true},
		{"TRUE /* x", true},
		// A WITH query that goes on after its closing parenthesis fails in the statement itself.
		{"SELECT TRUE), d AS (SELECT TRUE", false},
		{"TRUE] IS NOT NULL OR ARRAY[TRUE", false},
	} {
		for _, k := range chkKinds {
			for _, lists := range [][]int{{e.listA}, {e.listA, e.listB}} {
				err := e.c.CheckSQLExp(SQLExpCheck{Kind: k.kind, Exp: tc.exp, ListIDs: lists, BatchSize: 2})
				if (err != nil) != tc.refuse {
					t.Errorf("%s %v %q: refused %v, want %v (%v)", k.name, lists, tc.exp, err != nil, tc.refuse, err)
				}
			}
		}
	}
}

// No condition: nothing to check and no plan.
func TestSQLExpCheckNothing(t *testing.T) {
	e := newScopeEnv(t)
	plans := 0
	t.Cleanup(WrapSQLExpExplain(func(orig func(*Core, string, ...any) error) func(*Core, string, ...any) error {
		return func(c *Core, stmt string, args ...any) error { plans++; return orig(c, stmt, args...) }
	}))
	for _, exp := range []string{"", " \n "} {
		if err := e.c.CheckSQLExp(SQLExpCheck{Kind: SQLExpSearch, Exp: exp, ListIDs: []int{e.listA}}); err != nil || plans != 0 {
			t.Fatalf("%q: %v, %d plans", exp, err, plans)
		}
	}
}

// stmtSeen is a statement the check planned and the values it was planned with.
type stmtSeen struct {
	stmt string
	args []string
}

func (e *scopeEnv) seen(t *testing.T) *[]stmtSeen {
	var out []stmtSeen
	t.Cleanup(WrapSQLExpExplain(func(orig func(*Core, string, ...any) error) func(*Core, string, ...any) error {
		return func(c *Core, stmt string, args ...any) error {
			s := stmtSeen{stmt: stmt}
			for _, a := range args {
				if v, ok := a.(driver.Valuer); ok {
					a, _ = v.Value()
				}
				s.args = append(s.args, fmt.Sprint(a))
			}
			out = append(out, s)
			return orig(c, stmt, args...)
		}
	}))
	return &out
}

// The check plans the statements the request runs, with the values the request gives them
// (the position of $3 and $5 of the export included), and the statement differs from the
// template only in the slot of the condition and in the order.
func TestSQLExpCheckStatements(t *testing.T) {
	e := newScopeEnv(t)
	seen := e.seen(t)
	a, b := fmt.Sprint(e.listA), fmt.Sprint(e.listB)
	ab := "{" + a + "," + b + "}"
	const exp = "subscribers.id > 0"
	slot := "ARRAY[\n" + exp + "\n] IS NOT NULL"
	q := e.c.q
	for _, tc := range []struct {
		name string
		in   SQLExpCheck
		want []stmtSeen // the template and the values, in order
	}{
		{"search", SQLExpCheck{Kind: SQLExpSearch, Search: "s", SubStatus: "confirmed", Offset: 20, Limit: 10}, []stmtSeen{
			{q.AxmQuerySubscribersMulti, []string{ab, "confirmed", "s", "20", "10"}},
			{q.AxmQuerySubscribersMultiCount, []string{ab, "confirmed", "s"}}}},
		{"search of one list", SQLExpCheck{Kind: SQLExpSearch, ListIDs: []int{e.listA}, Offset: 2, Limit: 2}, []stmtSeen{
			{q.QuerySubscribers, []string{"{" + a + "}", "", "", "2", "2"}},
			{q.QuerySubscribersCount, []string{"{" + a + "}", "", ""}}}},
		{"export", SQLExpCheck{Kind: SQLExpExport, Search: "s", SubStatus: "confirmed", SubIDs: []int{e.seoul}, BatchSize: 7}, []stmtSeen{
			{q.QuerySubscribersForExport, []string{ab, "0", "{" + fmt.Sprint(e.seoul) + "}", "confirmed", "s", "7"}},
			{q.AxmQuerySubscribersMultiCount, []string{ab, "confirmed", "s"}}}},
		{"bulk by a user of all lists", SQLExpCheck{Kind: SQLExpBulkAll, Search: "s", SubStatus: "confirmed"}, []stmtSeen{
			{q.AxmQuerySubscribersMultiCount, []string{ab, "confirmed", "s"}},
			{q.QuerySubscribersTpl, []string{"false", ab, "confirmed", "s"}}}},
		{"bulk by a user of some lists", SQLExpCheck{Kind: SQLExpBulkPart, Search: "s"}, []stmtSeen{
			{q.AxmQuerySubscribersMultiCount, []string{ab, "", "s"}},
			{q.AxmQuerySubscribersMultiCount, []string{ab, "", "s"}},
			{q.QuerySubscribersForExport, []string{ab, "0", "{}", "", "s", "5000"}},
			{q.AxmQuerySubscribersMultiCount, []string{ab, "", "s"}}}},
		{"list change", SQLExpCheck{Kind: SQLExpListChange, Search: "s", SubStatus: "confirmed"}, []stmtSeen{
			{q.AxmQuerySubscribersMultiCount, []string{ab, "confirmed", "s"}},
			{q.QuerySubscribersTpl, []string{"false", ab, "confirmed", "s"}}}},
	} {
		in := tc.in
		if in.ListIDs == nil {
			in.ListIDs = []int{e.listA, e.listB}
		}
		in.Exp = exp
		*seen = nil
		if err := e.c.CheckSQLExp(in); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := *seen
		if len(got) != len(tc.want) {
			t.Fatalf("%s: %d plans, want %d", tc.name, len(got), len(tc.want))
		}
		for i, w := range tc.want {
			// Put the slot back and the statement is the template with the fixed order.
			back := strings.Replace(got[i].stmt, slot, "%query%", 1)
			if want := strings.NewReplacer("%order%", "subscribers.id").Replace(w.stmt); back != want {
				t.Errorf("%s plan %d: the statement is not the template:\n%s", tc.name, i, got[i].stmt)
			}
			if strings.Join(got[i].args, "|") != strings.Join(w.args, "|") {
				t.Errorf("%s plan %d: values %v, want %v", tc.name, i, got[i].args, w.args)
			}
		}
	}
}

// Once per request, however many batches an export has.
func TestSQLExpCheckPlansDoNotGrowWithBatches(t *testing.T) {
	e := newScopeEnv(t)
	seen := e.seen(t)
	for _, size := range []int{1, 1000} {
		*seen = nil
		if err := e.c.CheckSQLExp(SQLExpCheck{Kind: SQLExpExport, Exp: "TRUE", ListIDs: []int{e.listA}, BatchSize: size}); err != nil {
			t.Fatal(err)
		}
		// The query and its count, once each: the second slot is for a condition the first refuses.
		if len(*seen) != 2 {
			t.Fatalf("batch size %d: %d plans", size, len(*seen))
		}
	}
}

// The statements a request runs trim the condition (one trailing semicolon) a different number
// of times, in the count, in the picking and in the page. The check must refuse exactly what
// a statement would refuse for what is left of the condition: run the real thing and the check
// for a condition with 0 to 3 semicolons, with and without a dynamic list and the conditions the
// program adds.
func TestSQLExpCheckTrimsLikeTheStatements(t *testing.T) {
	e := newScopeEnv(t)
	dyn := testList(e.db, testFilter("lists", []int{e.listA}), "single")
	real := func(kind SQLExpKind, exp string, ids []int) error {
		count := func(x string) error { _, err := e.c.CountSubscribersMatching("", x, ids, ""); return err }
		switch kind {
		case SQLExpSearch:
			_, _, err := e.c.QuerySubscribers("", exp, ids, "", "", "", 0, 10)
			return err
		case SQLExpExport:
			_, err := e.c.ExportSubscribers("", exp, nil, ids, "", 2)
			return err
		case SQLExpBulkAll:
			if err := count(exp); err != nil {
				return err
			}
			return e.c.BlocklistSubscribersByQuery("", exp, ids, "")
		case SQLExpBulkPart:
			g := AndSQLExp(exp, SharedSubscriberExclusion([]int{e.listA}))
			for _, x := range []string{exp, exp, g} {
				if err := count(x); err != nil {
					return err
				}
			}
			_, _, err := e.c.BulkByQueryBounded("", g, ids, "", []int{e.listA}, true)
			return err
		default:
			if err := count(exp); err != nil {
				return err
			}
			return e.c.AddSubscriptionsByQuery("", exp, ids, []int{e.target}, "confirmed", "")
		}
	}
	for _, k := range chkKinds {
		for _, lists := range [][]int{{e.listA}, {dyn}, {dyn, e.listA}} {
			for _, attrib := range []bool{false, true} {
				for semis := 0; semis <= 3; semis++ {
					// What the handler hands over: trimmed, one semicolon off.
					u := strings.TrimSuffix(strings.TrimSpace("subscribers.id > 0"+strings.Repeat(";", semis)), ";")
					if semis == 0 {
						u = "subscribers.id > 0"
					}
					exp := u
					if attrib {
						exp = AndSQLExp(u, "TRUE")
					}
					realErr := real(k.kind, exp, lists)
					err := e.c.CheckSQLExp(SQLExpCheck{Kind: k.kind, Exp: u, WithAttrib: attrib, ListIDs: lists, BatchSize: 2})
					if (err != nil) != (realErr != nil) {
						t.Errorf("%s lists %v attrib %v semicolons %d: check %v, the statements %v", k.name, lists, attrib, semis, err, realErr)
					}
				}
			}
		}
	}
}

// A plan that fails for a reason that is not the condition's (cancelled, a lost connection)
// leaves nothing known about the parentheses: the request is refused (500), not run. The
// statement's own errors (a column that does not exist, a value that does not fit) are the
// statement's to answer and pass.
func TestSQLExpCheckFailsClosed(t *testing.T) {
	e := newScopeEnv(t)
	for _, tc := range []struct {
		name string
		fail error
		code int // 0: passes
	}{
		{"cancelled", &pq.Error{Code: "57014", Message: "canceling statement due to user request"}, 500},
		{"connection", &pq.Error{Code: "08006", Message: "connection failure"}, 500},
		{"not the database's", errors.New("driver: bad connection"), 500},
		{"unknown column", &pq.Error{Code: "42703", Message: "column does not exist"}, 0},
		{"value that does not fit", &pq.Error{Code: "22P02", Message: "invalid input syntax"}, 0},
		{"parameter the statement does not have", errors.New("pq: got 3 parameters but the statement requires 4"), 0},
		{"table not allowed", errors.New("table 'users' is not allowed"), 0},
	} {
		for _, k := range chkKinds {
			// Fail the first plan, or the second (the CTE slot's) when the first says syntax error.
			for _, secondSlot := range []bool{false, true} {
				calls := 0
				restore := WrapSQLExpExplain(func(orig func(*Core, string, ...any) error) func(*Core, string, ...any) error {
					return func(c *Core, stmt string, args ...any) error {
						calls++
						if !secondSlot {
							if calls == 1 {
								return tc.fail
							}
							return orig(c, stmt, args...)
						}
						if calls == 1 {
							return &pq.Error{Code: "42601", Message: "syntax error"}
						}
						if calls == 2 {
							return tc.fail
						}
						return orig(c, stmt, args...)
					}
				})
				err := e.c.CheckSQLExp(SQLExpCheck{Kind: k.kind, Exp: "TRUE", ListIDs: []int{e.listA}, BatchSize: 2})
				restore()
				code := 0
				if he, ok := err.(*echo.HTTPError); ok {
					code = he.Code
				} else if err != nil {
					t.Fatalf("%s %s: %v", tc.name, k.name, err)
				}
				if code != tc.code {
					t.Errorf("%s %s second slot %v: answer %d, want %d", tc.name, k.name, secondSlot, code, tc.code)
				}
			}
		}
	}
}
