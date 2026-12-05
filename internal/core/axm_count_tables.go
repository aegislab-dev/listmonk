package core

import (
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
)

// checkSubCountTables checks the tables of a subscriber COUNT before it runs (LST-106), inside the
// read-only transaction the COUNT runs in, with the check the screen and the export use for their
// own statements (validateQueryTablesIn): no second place reads the plan of a user's condition. The
// relations the plan names stay locked until that transaction ends. It fails closed: the COUNT may
// run only when both results are nil.
// refused: a table outside allowedSubQueryTables, or a plan that could not be read.
// planErr: the EXPLAIN itself failed (answered as a failed COUNT is).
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
	return nil, err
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
