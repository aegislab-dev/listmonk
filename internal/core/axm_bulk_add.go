package core

import (
	"fmt"
	"strings"

	"github.com/lib/pq"
)

// LST-109: adding people to lists by query, safe against somebody being blocked while it runs.
//
// The write statement skips blocklisted people. A block that commits after the statement
// took its snapshot is not seen by it, and the trigger that reads the status (axm_block_subscription)
// then writes the row as 'unsubscribed', which axm_propagate_draw_unsub reads as the person's
// own unsubscribe of a drawn list and spreads to the source. The other way round (the
// block commits after the row is written) the block's own statement does not see the row,
// so the row stays active for a blocked person.
//
// Locking the people (FOR SHARE) is no answer: the block then waits for the add and, with
// its older snapshot, misses the added rows. So the add runs in one transaction, reads who
// is blocklisted among its people before and after the statement (each read is a new
// statement, so it sees the commits in between), and when the two differ rolls the
// statement back (that undoes what the triggers did) and runs it again, now seeing the block.
// A block that commits after the last read, before the commit, is as concurrent as any
// other block against a write that has not committed yet.
const bulkAddAttempts = 10

// blockedAmong returns the blocklisted ones of the IDs, sorted.
func blockedAmong(q interface {
	Get(dest interface{}, query string, args ...interface{}) error
}, ids []int) (string, error) {
	var s string
	err := q.Get(&s, `SELECT COALESCE(string_agg(id::text, ',' ORDER BY id), '') FROM subscribers WHERE id = ANY($1::INT[]) AND status = 'blocklisted'`, pq.Array(ids))
	return s, err
}

// execBulkAdd adds the subscribers the query selects to the lists, skipping blocklisted ones.
func (c *Core) execBulkAdd(searchStr, queryExp string, sourceListIDs []int, subStatus string, targetListIDs []int, status string) error {
	ids, err := c.querySubscriberIDs(searchStr, queryExp, sourceListIDs, subStatus)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}

	// Never interpolate the user expression into a writable statement.
	stmt := strings.ReplaceAll(c.q.AddSubscribersToListsByQuery, "%query%", "SELECT UNNEST($1::INT[]) AS id")

	tx, err := c.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	before, err := blockedAmong(tx, ids)
	if err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		if _, err := tx.Exec("SAVEPOINT axm_bulk_add"); err != nil {
			return err
		}
		if _, err := tx.Exec(stmt, pq.Array(ids), pq.Array(targetListIDs), status); err != nil {
			return err
		}
		after, err := blockedAmong(tx, ids)
		if err != nil {
			return err
		}
		if after == before {
			return tx.Commit()
		}
		if attempt+1 >= bulkAddAttempts {
			return fmt.Errorf("subscribers keep being blocklisted while they are added to lists, try again")
		}
		if _, err := tx.Exec("ROLLBACK TO SAVEPOINT axm_bulk_add"); err != nil {
			return err
		}
		before = after
	}
}
