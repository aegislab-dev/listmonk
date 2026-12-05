package core

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// checkSubCountTables checks the tables of a subscriber COUNT before it runs (LST-106), inside the
// read-only transaction the COUNT runs in, with the check the screen and the export use for their
// own statements (validateQueryTablesIn): no second place reads the plan of a user's condition. The
// relations the plan names stay locked until that transaction ends. It fails closed: the COUNT may
// run only when both results are nil.
// refused: a table outside allowedSubQueryTables, a plan that could not be read, or a condition
// whose parameters do not fit the statement (isParamBindError: the user's mistake, a 400).
// planErr: the EXPLAIN itself failed for another reason (answered as a failed COUNT is).
// This is a table check, not a team check: the allowed tables include subscriber_lists and lists.
// A variable so that a test can make the check fail on its own.
var checkSubCountTables = func(tx *sqlx.Tx, stmt string, args ...any) (refused, planErr error) {
	err := validateQueryTablesIn(tx, stmt, allowedSubQueryTables, args...)
	if err == nil {
		return nil, nil
	}
	if msg := err.Error(); strings.HasPrefix(msg, "table '") || strings.HasPrefix(msg, "error getting tables from query") {
		return fmt.Errorf("%s", msg), nil
	}
	if isParamBindError(err) {
		return err, nil
	}
	return nil, err
}

// isParamBindError tells whether the EXPLAIN failed because the condition names a parameter the
// COUNT does not have ($4 or more, or a number left out), which is the writer's mistake and not
// a failure of the server (LST-111). Two errors say this: the lib/pq client's own "got N
// parameters but the statement requires M" (a plain error, not a *pq.Error), and the server's
// undefined_parameter (42P02) and indeterminate_datatype (42P18). Nothing else counts: a
// cancelled statement or a lost connection stays a 500.
func isParamBindError(err error) bool {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Code == "42P18" || pqErr.Code == "42P02"
	}
	msg := err.Error()
	return strings.HasPrefix(msg, "pq: got ") && strings.Contains(msg, " parameters but the statement requires ")
}

// CheckSubCountTablesFunc is the type of the COUNT's table check.
type CheckSubCountTablesFunc = func(tx *sqlx.Tx, stmt string, args ...any) (refused, planErr error)

// WrapCountTableCheck lets a test wrap the check (to count its calls or make it fail) and returns
// what puts the original back. Tests only: nothing in the program calls it.
func WrapCountTableCheck(wrap func(orig CheckSubCountTablesFunc) CheckSubCountTablesFunc) (restore func()) {
	orig := checkSubCountTables
	checkSubCountTables = wrap(orig)
	return func() { checkSubCountTables = orig }
}
