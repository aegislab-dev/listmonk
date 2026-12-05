package core

import (
	"fmt"

	"github.com/jmoiron/sqlx"
)

// explainSubCount reads the plan of a subscriber COUNT inside the COUNT's own transaction.
// A variable so that a test can make the check fail on its own (LST-106).
var explainSubCount = func(tx *sqlx.Tx, stmt string, args ...any) (string, error) {
	var plan string
	err := tx.QueryRow("EXPLAIN (FORMAT JSON) "+stmt, args...).Scan(&plan)
	return plan, err
}

// ExplainSubCountFunc reads the plan of a subscriber COUNT.
type ExplainSubCountFunc = func(tx *sqlx.Tx, stmt string, args ...any) (string, error)

// WrapExplainSubCount lets a test wrap the plan reader (to count its calls or make it fail) and
// returns what puts the original back. Tests only: nothing in the program calls it.
func WrapExplainSubCount(wrap func(orig ExplainSubCountFunc) ExplainSubCountFunc) (restore func()) {
	orig := explainSubCount
	explainSubCount = wrap(orig)
	return func() { explainSubCount = orig }
}

// checkCountTables checks the plan of a subscriber COUNT before it runs, in the same read-only
// transaction (LST-106). It fails closed: the COUNT may run only when both results are nil.
// refused: a table outside allowedSubQueryTables, or a plan that could not be read.
// planErr: the EXPLAIN itself failed (answered as a failed COUNT is).
// This is a table check, not a team check: the allowed tables include subscriber_lists and lists.
func (c *Core) checkCountTables(tx *sqlx.Tx, stmt string, args ...any) (refused, planErr error) {
	plan, err := explainSubCount(tx, stmt, args...)
	if err != nil {
		return nil, err
	}
	tables, err := getTablesFromQueryPlan(plan)
	if err != nil {
		return fmt.Errorf("error getting tables from query: %v", err), nil
	}
	for _, table := range tables {
		if _, ok := allowedSubQueryTables[table]; !ok {
			return fmt.Errorf("table '%s' is not allowed", table), nil
		}
	}
	return nil, nil
}
