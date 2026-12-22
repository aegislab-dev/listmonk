package core

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// MaxEmptyAttribKeys is how many attribute paths the pre-send window counts empty values of (AXM,
// LST-127). The query has as many columns.
const MaxEmptyAttribKeys = 10

// EmptyAttribs is how many of the people a campaign will send to have nothing in attribute paths:
// Total is how many people were counted (the window's "will send", which the caller compares),
// AnyEmpty how many have nothing in at least one path, PerKey how many in each path, in order.
type EmptyAttribs struct {
	Total    int           `db:"total"`
	AnyEmpty int           `db:"any_empty"`
	PerKey   pq.Int64Array `db:"per_key"`
}

// CountEmptyAttribs counts, for the pre-send window (AXM, LST-127), the people campaign id will send
// to that have nothing in each of paths (at most MaxEmptyAttribKeys): with resume, those after the
// checkpoint afterID not yet sent. It gives up after timeout (an error).
func (c *Core) CountEmptyAttribs(ctx context.Context, id, afterID int, resume bool, paths [][]string, timeout time.Duration) (EmptyAttribs, error) {
	var out EmptyAttribs
	if len(paths) > MaxEmptyAttribKeys {
		paths = paths[:MaxEmptyAttribKeys]
	}
	tx, err := c.db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	// As preflightAudience: the grouping keeps to memory at 400k people.
	if _, err := tx.ExecContext(ctx, `SELECT set_config('work_mem', '24MB', true)
		WHERE pg_size_bytes(current_setting('work_mem')) < pg_size_bytes('24MB')`); err != nil {
		return out, err
	}
	if _, err := tx.ExecContext(ctx, `SELECT set_config('statement_timeout', $1, true)`, strconv.FormatInt(timeout.Milliseconds(), 10)); err != nil {
		return out, err
	}
	listID, err := c.preflightFollowupList(ctx, func(st *sqlx.Stmt) *sqlx.Stmt { return tx.Stmtx(st) }, id)
	if err != nil {
		return out, err
	}
	args := []any{id, afterID, resume}
	for i := range MaxEmptyAttribKeys {
		var p pq.StringArray // NULL: not used
		if i < len(paths) {
			p = pq.StringArray(paths[i])
		}
		args = append(args, p)
	}
	args = append(args, listID, c.tracking())
	if err := tx.Stmtx(c.q.AxmPreflightEmptyAttribs).GetContext(ctx, &out, args...); err != nil {
		return out, err
	}
	out.PerKey = out.PerKey[:len(paths)]
	return out, nil
}
