package core

import (
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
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
// its older snapshot, misses the added rows. So the add runs in one transaction, in chunks.
// For each chunk it reads who is blocklisted among the chunk's people before and after the
// statement (each read is a new statement, so it sees the commits in between), and when the
// two differ it rolls the chunk back to its savepoint (that undoes what the triggers did)
// and runs it again, now seeing the block. A chunk that keeps changing is split in halves.
// So a block costs one small chunk, not the whole add, and blocks that keep coming (a
// campaign sent to the same people bounces all the time) cannot starve it. A block that
// commits after a chunk was checked leaves that chunk's rows as they are, which is what
// a hard bounce does to anyone's subscriptions anyway. The same holds for the admin's
// block: its statement cannot see rows that are not committed yet, before or after this change.
const (
	bulkAddChunk    = 2000
	bulkAddMinChunk = 50
	bulkAddAttempts = 20
)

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
	// LST-112: in ID order, the order a block locks the people in, so that the two cannot wait for each other.
	ids = sortedIDs(ids)

	// Never interpolate the user expression into a writable statement.
	stmt := strings.ReplaceAll(c.q.AddSubscribersToListsByQuery, "%query%", "SELECT UNNEST($1::INT[]) AS id")

	tx, err := c.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for start := 0; start < len(ids); start += bulkAddChunk {
		end := start + bulkAddChunk
		if end > len(ids) {
			end = len(ids)
		}
		if err := bulkAddSettled(tx, stmt, ids[start:end], targetListIDs, status); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// bulkAddSettled writes one chunk and keeps it only when nobody was blocked while it was written.
func bulkAddSettled(tx *sqlx.Tx, stmt string, ids, targetListIDs []int, status string) error {
	for attempt := 0; ; attempt++ {
		before, err := blockedAmong(tx, ids)
		if err != nil {
			return err
		}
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
			_, err := tx.Exec("RELEASE SAVEPOINT axm_bulk_add")
			return err
		}
		if _, err := tx.Exec("ROLLBACK TO SAVEPOINT axm_bulk_add; RELEASE SAVEPOINT axm_bulk_add"); err != nil {
			return err
		}
		if len(ids) > bulkAddMinChunk {
			half := len(ids) / 2
			if err := bulkAddSettled(tx, stmt, ids[:half], targetListIDs, status); err != nil {
				return err
			}
			return bulkAddSettled(tx, stmt, ids[half:], targetListIDs, status)
		}
		if attempt+1 >= bulkAddAttempts {
			return fmt.Errorf("subscribers keep being blocklisted while they are added to lists, try again")
		}
	}
}
