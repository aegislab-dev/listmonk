package core

import (
	"sort"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// LST-112: a block that sees the rows of a running add.
//
// A statement that blocks people (blocklist-subscribers and the others) updates their rows and
// unsubscribes the subscriptions its own snapshot shows. An add that has written a row and has
// not committed yet is not in that snapshot, so the new row stayed active for a blocked person.
// The trigger that guards subscriptions (axm_block_subscription) reads the person's status with
// FOR KEY SHARE, which conflicts with FOR UPDATE. So a block first locks the people in a statement
// of its own (FOR UPDATE, in ID order, which waits for such an add), and blocks in the next
// statement, which takes a new snapshot and sees what the add committed. A hard bounce does a plain
// UPDATE of the status, which does not conflict, so it never waits.
//
// People are always locked in ID order, and the adds that write many rows write them in ID order,
// so two statements cannot wait for each other in a ring. A deadlock that remains (an import batch
// is in file order) is retried a few times.
const blockLockedAttempts = 3

// sortedIDs returns a sorted copy.
func sortedIDs(ids []int) []int {
	out := append([]int{}, ids...)
	sort.Ints(out)
	return out
}

// isDeadlock tells a deadlock (or a serialization failure) the transaction can be retried after.
func isDeadlock(err error) bool {
	pe, ok := err.(*pq.Error)
	return ok && (pe.Code == "40P01" || pe.Code == "40001")
}

// blockLockedTx locks the people, then blocks them in a new statement, inside tx.
func (c *Core) blockLockedTx(tx *sqlx.Tx, ids []int) error {
	ids = sortedIDs(ids)
	if _, err := tx.Exec(c.q.AxmLockSubscribersSQL, pq.Array(ids)); err != nil {
		return err
	}
	_, err := tx.Exec(c.q.BlocklistSubscribersSQL, pq.Array(ids))
	return err
}

// inRetriedTx runs fn in a transaction and runs it again when it was chosen as the victim of a deadlock.
func (c *Core) inRetriedTx(fn func(tx *sqlx.Tx) error) error {
	var err error
	for attempt := 0; attempt < blockLockedAttempts; attempt++ {
		err = func() error {
			tx, err := c.db.Beginx()
			if err != nil {
				return err
			}
			defer tx.Rollback()
			if err := fn(tx); err != nil {
				return err
			}
			return tx.Commit()
		}()
		if err == nil || !isDeadlock(err) {
			return err
		}
	}
	return err
}

// keyShareTx takes the lock a subscription write needs on the people (FOR KEY SHARE, ID order) as the
// first statement of tx. See FORK.md (LST-117): a write that updates rows it has and then adds
// new ones would otherwise wait for a block in a ring.
func (c *Core) keyShareTx(tx *sqlx.Tx, ids []int) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Exec(c.q.AxmKeyShareSubscribersSQL, pq.Array(sortedIDs(ids)))
	return err
}

// blockLocked blocks the people the way the admin's block does, after waiting for the adds that run.
func (c *Core) blockLocked(ids []int) error {
	if len(ids) == 0 {
		return nil
	}
	return c.inRetriedTx(func(tx *sqlx.Tx) error { return c.blockLockedTx(tx, ids) })
}
