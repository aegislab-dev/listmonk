package core

import (
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

// LST-110: the condition a user writes for an advanced search is checked before the request
// runs. The condition goes into the WHERE of many statements as `AND (<condition>\n)`. It must
// stay inside its own parentheses: a condition such as `TRUE) OR (TRUE` is a correct SQL text
// after LST-105 and reaches every subscriber. The text of a statement cannot tell where the
// user's part ends, so the check puts the condition alone in a place where a closing
// parenthesis that has no opening one is a syntax error, in the same statement and with the
// same values the request uses, and asks the database to plan it (EXPLAIN, nothing runs).
//
// What differs from the statement that runs (the only differences):
//   - the slot is `ARRAY[\n<condition>\n] IS NOT NULL` and, when that is a syntax error,
//     `EXISTS (WITH axm_chk AS (\n<condition>\n) SELECT 1)` (it lets a scalar SELECT through,
//     which the first does not). The statement that runs has `(<condition>\n)`; with the same
//     parentheses an escape would pass.
//   - the conditions the program adds (attribute conditions, dynamic list members, the
//     exclusion of subscribers of other teams) are left out. They hold text the user chose
//     inside SQL literals; a quote or dollar quote that the user's condition leaves open
//     would close in one of them and the text after it would be read as SQL, in the check as
//     in the real statement, so the check would see nothing wrong. They take no parameter, so
//     they do not change what the condition's types are.
//   - the order is subscribers.id: a sort key of an attribute is a user's text in a literal too.
// The statement as it runs, with all its conditions and the order, is planned by the table
// check (validateQueryTables) as before.

// exportBatchFault lets a test make a batch of an export fail (the one with that number, from 1).
// Nil in the program.
var exportBatchFault = func(batch int) error { return nil }

// FailExportBatch makes the export fail at the batch with the number given (from 1) and returns
// what puts it back. Tests only: nothing in the program calls it.
func FailExportBatch(at int) (restore func()) {
	orig := exportBatchFault
	exportBatchFault = func(batch int) error {
		if batch == at {
			return errors.New("the batch failed (test)")
		}
		return nil
	}
	return func() { exportBatchFault = orig }
}

// SQLExpKind is the request a condition is checked for.
type SQLExpKind int

const (
	SQLExpSearch     SQLExpKind = iota // the subscribers page: the search and its count
	SQLExpExport                       // the CSV export: its query and its count
	SQLExpBulkAll                      // a bulk delete or blocklist by a user who manages all lists
	SQLExpBulkPart                     // the same by a user who manages some lists
	SQLExpListChange                   // a bulk add, remove or unsubscribe of list subscriptions
)

// SQLExpCheck says what a request does with the condition Exp: the condition as the handler
// has it (after trimming and removing one trailing semicolon), without the conditions the
// program adds.
type SQLExpCheck struct {
	Kind       SQLExpKind
	Exp        string
	WithAttrib bool // the program adds attribute conditions after it
	Search     string
	SubStatus  string
	ListIDs    []int
	SubIDs     []int // the export of these subscribers only
	BatchSize  int   // the export
	Offset     int   // the page of a search
	Limit      int
}

// sqlExpStmt is one statement the request runs with the condition in it: the template, its
// values and how many times the program has trimmed the condition (sanitizeSQLExp, which
// removes one trailing semicolon) by the time it is in the statement.
type sqlExpStmt struct {
	name  string
	tpl   string
	args  []any
	trims int
}

// sqlExpExplain plans a statement. A variable so that a test can count the plans.
var sqlExpExplain = func(c *Core, stmt string, args ...any) error {
	return validateQueryTables(c.db, stmt, allowedSubQueryTables, args...)
}

// WrapSQLExpExplain lets a test wrap the planning of the check (to count it) and returns what
// puts the original back. Tests only: nothing in the program calls it.
func WrapSQLExpExplain(wrap func(orig func(c *Core, stmt string, args ...any) error) func(c *Core, stmt string, args ...any) error) (restore func()) {
	orig := sqlExpExplain
	sqlExpExplain = wrap(orig)
	return func() { sqlExpExplain = orig }
}

// CheckSQLExp refuses a condition that gets out of its parentheses (400). It runs once, before
// the request reads or changes anything and before an export sends its first byte: the
// statements of every batch of an export are the same statement with another cursor.
func (c *Core) CheckSQLExp(in SQLExpCheck) error {
	if strings.TrimSpace(in.Exp) == "" {
		return nil
	}
	ids, dynamic, err := c.sqlExpLists(in.ListIDs, in.SubStatus)
	if err != nil {
		return err
	}
	for _, st := range c.sqlExpStatements(in, ids, dynamic) {
		exp := in.Exp
		if !in.WithAttrib {
			for i := 0; i < st.trims; i++ {
				exp = sanitizeSQLExp(exp)
			}
		}
		syntaxErr, failure := c.checkSQLExpIn(st, exp)
		if failure != nil {
			// Fail closed: a check that did not finish lets nothing run.
			c.log.Printf("error checking the SQL expression (%s): %v", st.name, failure)
			return echo.NewHTTPError(http.StatusInternalServerError,
				c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.subscribers}", "error", pqErrMsg(failure)))
		}
		if syntaxErr != nil {
			c.log.Printf("error checking the SQL expression (%s): %v", st.name, syntaxErr)
			return echo.NewHTTPError(http.StatusBadRequest,
				c.i18n.Ts("subscribers.errorPreparingQuery", "error", pqErrMsg(syntaxErr)))
		}
	}
	return nil
}

// sqlExpLists resolves the lists the way the statements do: a dynamic list becomes a condition
// and no list at all (resolveDynamicListQuery).
func (c *Core) sqlExpLists(ids []int, subStatus string) ([]int, bool, error) {
	if ids == nil {
		ids = []int{}
	}
	if subStatus != "" || len(ids) == 0 {
		return ids, false, nil
	}
	dyn, err := c.DynamicListIDs(ids)
	if err != nil {
		return nil, false, err
	}
	if len(dyn) == 0 {
		return ids, false, nil
	}
	ids, _ = dynamicListQuery(ids, dyn, "")
	return ids, true, nil
}

func (c *Core) sqlExpStatements(in SQLExpCheck, ids []int, dynamic bool) []sqlExpStmt {
	search := func(trims int) []sqlExpStmt {
		a := []any{pq.Array(ids), in.SubStatus, in.Search}
		page, count := c.q.QuerySubscribers, c.q.QuerySubscribersCount
		if len(ids) > 1 {
			page, count = c.q.AxmQuerySubscribersMulti, c.q.AxmQuerySubscribersMultiCount
		}
		return []sqlExpStmt{
			{"search", page, append(append([]any{}, a...), in.Offset, in.Limit), trims},
			{"count", count, a, trims},
		}
	}
	// A dynamic list is solved once with the condition trimmed, and a bulk action trims it again
	// when it counts (CountSubscribersMatching), before that.
	d := 0
	if dynamic {
		d = 1
	}
	counted := sqlExpStmt{"count", c.q.QuerySubscribersCount, []any{pq.Array(ids), in.SubStatus, in.Search}, 1 + d}
	if len(ids) > 1 {
		counted.tpl = c.q.AxmQuerySubscribersMultiCount
	}
	pick := func(trims int) sqlExpStmt {
		return sqlExpStmt{"ids", c.q.QuerySubscribersTpl, []any{false, pq.Array(ids), in.SubStatus, in.Search}, trims}
	}
	subIDs := in.SubIDs
	if subIDs == nil {
		subIDs = []int{}
	}
	export := func(batch, trims int) []sqlExpStmt {
		count := c.q.QuerySubscribersCount
		if len(ids) > 1 {
			count = c.q.AxmQuerySubscribersMultiCount
		}
		return []sqlExpStmt{
			{"export", c.q.QuerySubscribersForExport, []any{pq.Array(ids), 0, pq.Array(subIDs), in.SubStatus, in.Search, batch}, trims},
			{"count", count, []any{pq.Array(ids), in.SubStatus, in.Search}, trims},
		}
	}

	switch in.Kind {
	case SQLExpSearch:
		return search(d)
	case SQLExpExport:
		return export(in.BatchSize, d)
	case SQLExpBulkAll:
		// The count for the audit row, then the people picked: a dynamic list is solved before the
		// picking trims the condition, and what the solving wrapped is not trimmed again.
		return []sqlExpStmt{counted, pick(1)}
	case SQLExpBulkPart:
		// The count, the exact count (the same), the count without the subscribers of other teams
		// and the picking of the people with the export query (the exclusion follows the condition,
		// so nothing is trimmed off it).
		guarded := counted
		guarded.name, guarded.trims = "count-guarded", 0
		out := []sqlExpStmt{counted, guarded}
		return append(out, export(5000, 0)...)
	case SQLExpListChange:
		return []sqlExpStmt{counted, pick(d)}
	}
	return nil
}

// checkSQLExpIn plans one statement with the condition in the two slots. It returns a syntax
// error when both slots refuse the condition, and a failure when a plan could not be made
// for a reason that is not the condition's (a cancelled plan, a lost connection): then nothing
// is known about the condition, and the request must not run.
func (c *Core) checkSQLExpIn(st sqlExpStmt, exp string) (syntaxErr, failure error) {
	plan := func(slot string) error {
		stmt := strings.NewReplacer("%query%", slot, "%order%", "subscribers.id").Replace(st.tpl)
		return sqlExpExplain(c, stmt, st.args...)
	}
	err := plan("ARRAY[\n" + exp + "\n] IS NOT NULL")
	if !isSyntaxError(err) {
		return nil, planFailure(err)
	}
	// A scalar SELECT is no array element; the same text is a condition inside EXISTS.
	if err2 := plan("EXISTS (WITH axm_chk AS (\n" + exp + "\n) SELECT 1)"); !isSyntaxError(err2) {
		return nil, planFailure(err2)
	}
	return err, nil
}

// planFailure tells a failed plan that says nothing about the parentheses from one that is the
// statement's own answer. Passed on (nil): no error; a table the conditions may not read (the
// table check); and the database's errors of the statement itself, which the statement gives
// again when it runs (class 42, a name or a type that does not fit; class 22, a value that
// does not fit; a parameter the statement does not have). Everything else (a cancelled plan 57014, a lost connection, a full server,
// an error that is not the database's) is a failure.
func planFailure(err error) error {
	if err == nil || strings.HasPrefix(err.Error(), "table '") {
		return nil
	}
	var pe *pq.Error
	if errors.As(err, &pe) {
		if strings.HasPrefix(string(pe.Code), "42") || strings.HasPrefix(string(pe.Code), "22") {
			return nil
		}
	}
	// A condition that uses a parameter the statement does not have ($4 in a count of three): the
	// driver refuses it before the server sees it, and the statement refuses it again when it runs.
	if strings.HasPrefix(err.Error(), "pq: got ") && strings.Contains(err.Error(), " parameters but the statement requires ") {
		return nil
	}
	return err
}

// isSyntaxError is true for the database's syntax error (42601), and only for it: any other
// error of the plan is the statement's own and is answered by the statement as before.
func isSyntaxError(err error) bool {
	var pe *pq.Error
	return errors.As(err, &pe) && pe.Code == "42601"
}
