package migrations

import (
	"log"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V6_2_1_axm_29 is the common state of a block (LST-117, step 0 of LST-113): the two columns that
// say a subscription row was ended by a block (live and trash), the guards that write them, the
// deferred cleanup that ends the active rows of a blocked person, the propagation of real
// refusals only, and the backfill of people who are blocked now. There is no way back except a
// restore of the backup taken before it ("다운그레이드 불가, 백업 복원으로 복구").
func V6_2_1_axm_29(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf, lo *log.Logger) error {
	_, err := db.Exec(`-- AXM block state (LST-117). Keep this block identical to V6_2_1_axm_29.
-- The state of a subscription row that a block ended, kept in both subscriber_lists and
-- axm_deleted_list_subs: axm_inactive_by_block = true means the row is 'unsubscribed' only because
-- the person is blocklisted, and axm_block_prev_status keeps what it was. A real refusal of the
-- person is 'unsubscribed' with the flag false and no previous status. Once a block commits,
-- a blocklisted person has no active row, live or in the trash; unblocking alone brings none back.
--   - axm_block_subscription / axm_block_trash_subscription guard every write of a row,
--   - axm_block_cleanup (deferred, at commit) ends the active rows of somebody who was blocked,
--   - axm_propagate_draw_unsub passes on only a real refusal (the flag is false).
-- A guard locks the person FOR KEY SHARE and reads their status in the NEXT statement: a select
-- that waited on a non-key update returns the old row version.
-- A person who is already blocked: an old row is kept as it is. A real refusal row is not
-- overwritten by an end-by-block. The old trigger axm_unsubscribe_blocked_email is dropped; the
-- cleanup does its job without losing the previous status.
-- No downgrade: the way back is a restore of the backup taken before this migration.
ALTER TABLE subscriber_lists ADD COLUMN IF NOT EXISTS axm_inactive_by_block BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE subscriber_lists ADD COLUMN IF NOT EXISTS axm_block_prev_status subscription_status NULL;
ALTER TABLE axm_deleted_list_subs ADD COLUMN IF NOT EXISTS axm_inactive_by_block BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE axm_deleted_list_subs ADD COLUMN IF NOT EXISTS axm_block_prev_status subscription_status NULL;

-- live guard (replaces .28)
CREATE OR REPLACE FUNCTION axm_block_subscription()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    v_status subscriber_status;
BEGIN
    IF TG_OP = 'INSERT' OR NEW.subscriber_id IS DISTINCT FROM OLD.subscriber_id THEN
        -- lock first, read in a NEW statement: a FOR KEY SHARE select that waited on a non-key
        -- update returns the old row version, so the status must be read after the lock is held
        PERFORM 1 FROM subscribers WHERE id = NEW.subscriber_id FOR KEY SHARE;
        SELECT status INTO v_status FROM subscribers WHERE id = NEW.subscriber_id;
    ELSE
        SELECT status INTO v_status FROM subscribers WHERE id = NEW.subscriber_id;
    END IF;
    IF v_status IS DISTINCT FROM 'blocklisted' THEN
        IF NEW.status != 'unsubscribed' THEN
            NEW.axm_inactive_by_block = false;
            NEW.axm_block_prev_status = NULL;
        END IF;
        RETURN NEW;
    END IF;
    IF TG_OP = 'INSERT' THEN
        IF current_setting('axm.restore_list', true) = NEW.list_id::text THEN
            IF NEW.status != 'unsubscribed' THEN
                NEW.axm_block_prev_status = NEW.status;
                NEW.axm_inactive_by_block = true;
                NEW.status = 'unsubscribed';
            END IF;
            RETURN NEW;
        END IF;
        IF EXISTS (SELECT 1 FROM subscriber_lists WHERE subscriber_id = NEW.subscriber_id AND list_id = NEW.list_id) THEN
            RETURN NEW;
        END IF;
        IF NEW.status = 'unsubscribed' AND EXISTS (SELECT 1 FROM lists WHERE id = NEW.list_id AND axm_filter IS NOT NULL) THEN
            RETURN NEW;
        END IF;
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.status = 'unsubscribed' THEN
        -- an inactive row follows a changed key of the person (ON UPDATE CASCADE); skipping it would orphan it
        RETURN NEW;
    END IF;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_block_subscription ON subscriber_lists;
DROP TRIGGER IF EXISTS axm_block_subscription_ins ON subscriber_lists;
CREATE TRIGGER axm_block_subscription_ins BEFORE INSERT ON subscriber_lists
    FOR EACH ROW EXECUTE FUNCTION axm_block_subscription();
CREATE TRIGGER axm_block_subscription BEFORE UPDATE ON subscriber_lists
    FOR EACH ROW WHEN (NEW.status != 'unsubscribed' OR NEW.subscriber_id != OLD.subscriber_id) EXECUTE FUNCTION axm_block_subscription();

-- trash guard
CREATE OR REPLACE FUNCTION axm_block_trash_subscription()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    v_status subscriber_status;
BEGIN
    IF TG_OP = 'INSERT' OR NEW.subscriber_id IS DISTINCT FROM OLD.subscriber_id THEN
        -- lock first, read in a NEW statement: a FOR KEY SHARE select that waited on a non-key
        -- update returns the old row version, so the status must be read after the lock is held
        PERFORM 1 FROM subscribers WHERE id = NEW.subscriber_id FOR KEY SHARE;
        SELECT status INTO v_status FROM subscribers WHERE id = NEW.subscriber_id;
    ELSE
        SELECT status INTO v_status FROM subscribers WHERE id = NEW.subscriber_id;
    END IF;
    IF NEW.status != 'unsubscribed' AND v_status = 'blocklisted' AND TG_OP = 'UPDATE'
        AND OLD.status = 'unsubscribed' AND NOT OLD.axm_inactive_by_block THEN
        -- a real refusal of a blocked person is not turned into an end-by-block
        RETURN NULL;
    END IF;
    IF NEW.status != 'unsubscribed' THEN
        IF v_status = 'blocklisted' THEN
            NEW.axm_block_prev_status = NEW.status;
            NEW.axm_inactive_by_block = true;
            NEW.status = 'unsubscribed';
        ELSE
            NEW.axm_inactive_by_block = false;
            NEW.axm_block_prev_status = NULL;
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS axm_block_trash_subscription ON axm_deleted_list_subs;
CREATE TRIGGER axm_block_trash_subscription BEFORE INSERT OR UPDATE ON axm_deleted_list_subs
    FOR EACH ROW EXECUTE FUNCTION axm_block_trash_subscription();

-- deferred cleanup
CREATE OR REPLACE FUNCTION axm_block_cleanup()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM 1 FROM subscribers WHERE id = NEW.id FOR UPDATE;
    PERFORM 1 FROM subscriber_lists WHERE subscriber_id = NEW.id ORDER BY list_id FOR UPDATE;
    PERFORM 1 FROM axm_deleted_list_subs WHERE subscriber_id = NEW.id ORDER BY list_id FOR UPDATE;
    UPDATE subscriber_lists SET axm_block_prev_status = status, axm_inactive_by_block = true, status = 'unsubscribed', updated_at = NOW()
        WHERE subscriber_id = NEW.id AND status != 'unsubscribed';
    UPDATE axm_deleted_list_subs SET axm_block_prev_status = status, axm_inactive_by_block = true, status = 'unsubscribed'
        WHERE subscriber_id = NEW.id AND status != 'unsubscribed';
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_unsubscribe_blocked_email ON subscribers;
DROP FUNCTION IF EXISTS axm_unsubscribe_blocked_email();
DROP TRIGGER IF EXISTS axm_block_cleanup_ins ON subscribers;
DROP TRIGGER IF EXISTS axm_block_cleanup_upd ON subscribers;
CREATE CONSTRAINT TRIGGER axm_block_cleanup_ins AFTER INSERT ON subscribers
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.status = 'blocklisted') EXECUTE FUNCTION axm_block_cleanup();
CREATE CONSTRAINT TRIGGER axm_block_cleanup_upd AFTER UPDATE OF status, email ON subscribers
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.status = 'blocklisted' AND OLD.status != 'blocklisted') EXECUTE FUNCTION axm_block_cleanup();

-- propagation
CREATE OR REPLACE FUNCTION axm_propagate_draw_unsub()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    d RECORD;
BEGIN
    IF current_setting('axm.restore_list', true) = NEW.list_id::text THEN RETURN NULL; END IF;
    IF TG_OP = 'UPDATE' AND OLD.status = 'unsubscribed' AND NOT OLD.axm_inactive_by_block THEN RETURN NULL; END IF;
    IF NOT EXISTS (SELECT 1 FROM axm_list_draws) THEN RETURN NULL; END IF;
    UPDATE subscriber_lists dl SET status = 'unsubscribed', axm_inactive_by_block = false, axm_block_prev_status = NULL, updated_at = NOW()
    FROM axm_list_draws dr JOIN lists sl ON sl.id = dr.source_list_id
    WHERE dr.list_id = dl.list_id AND dl.subscriber_id = NEW.subscriber_id
        AND (dl.status != 'unsubscribed' OR dl.axm_inactive_by_block) AND dr.list_id != NEW.list_id
        AND (
            (sl.axm_filter IS NULL AND sl.id = NEW.list_id)
            OR (sl.axm_filter IS NOT NULL AND NOT (
                EXISTS (
                    SELECT 1 FROM subscriber_lists bl JOIN lists l ON l.id = bl.list_id
                    WHERE bl.subscriber_id = NEW.subscriber_id AND l.axm_filter IS NULL
                        AND NOT EXISTS (SELECT 1 FROM axm_list_draws xd WHERE xd.list_id = l.id)
                        AND (sl.axm_filter->'base'->>'type' = 'all' OR
                            (sl.axm_filter->'base'->>'type' = 'lists' AND
                                COALESCE(sl.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
                        AND CASE WHEN l.optin = 'double'
                            THEN (CASE WHEN bl.axm_inactive_by_block THEN bl.axm_block_prev_status ELSE bl.status END) = 'confirmed'
                            ELSE (CASE WHEN bl.axm_inactive_by_block THEN bl.axm_block_prev_status ELSE bl.status END) != 'unsubscribed' END
                )
                AND NOT EXISTS (
                    SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = NEW.subscriber_id
                        AND ex.list_id = sl.id AND ex.status = 'unsubscribed' AND NOT ex.axm_inactive_by_block
                )
            ))
        );
    FOR d IN SELECT dr.source_list_id, sl.axm_filter FROM axm_list_draws dr
        JOIN lists sl ON sl.id = dr.source_list_id WHERE dr.list_id = NEW.list_id
    LOOP
        IF d.axm_filter IS NULL THEN
            UPDATE subscriber_lists SET status = 'unsubscribed', axm_inactive_by_block = false, axm_block_prev_status = NULL, updated_at = NOW()
            WHERE list_id = d.source_list_id AND subscriber_id = NEW.subscriber_id AND (status != 'unsubscribed' OR axm_inactive_by_block);
        ELSE
            INSERT INTO subscriber_lists (subscriber_id, list_id, status)
            VALUES (NEW.subscriber_id, d.source_list_id, 'unsubscribed')
            ON CONFLICT (subscriber_id, list_id) DO UPDATE SET status = 'unsubscribed', axm_inactive_by_block = false, axm_block_prev_status = NULL, updated_at = NOW()
            WHERE subscriber_lists.status != 'unsubscribed' OR subscriber_lists.axm_inactive_by_block;
            UPDATE subscriber_lists SET status = 'unsubscribed', axm_inactive_by_block = false, axm_block_prev_status = NULL, updated_at = NOW()
            WHERE subscriber_id = NEW.subscriber_id AND (status != 'unsubscribed' OR axm_inactive_by_block) AND list_id IN (
                SELECT l.id FROM lists l WHERE l.axm_filter IS NULL
                    AND (d.axm_filter->'base'->>'type' = 'all' OR
                        (d.axm_filter->'base'->>'type' = 'lists' AND
                            COALESCE(d.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
            );
        END IF;
    END LOOP;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_propagate_draw_unsub ON subscriber_lists;
CREATE TRIGGER axm_propagate_draw_unsub AFTER INSERT OR UPDATE OF status, axm_inactive_by_block ON subscriber_lists
    FOR EACH ROW WHEN (NEW.status = 'unsubscribed' AND NOT NEW.axm_inactive_by_block) EXECUTE FUNCTION axm_propagate_draw_unsub();

-- Existing rows of blocked people: end the active ones, keep the status they had.
UPDATE subscriber_lists SET axm_block_prev_status = status, axm_inactive_by_block = true, status = 'unsubscribed', updated_at = NOW()
    WHERE status != 'unsubscribed' AND subscriber_id IN (SELECT id FROM subscribers WHERE status = 'blocklisted');
UPDATE axm_deleted_list_subs SET axm_block_prev_status = status, axm_inactive_by_block = true, status = 'unsubscribed'
    WHERE status != 'unsubscribed' AND subscriber_id IN (SELECT id FROM subscribers WHERE status = 'blocklisted');

ALTER TABLE subscriber_lists DROP CONSTRAINT IF EXISTS axm_inactive_by_block_unsub;
ALTER TABLE subscriber_lists ADD CONSTRAINT axm_inactive_by_block_unsub CHECK (
    (axm_inactive_by_block AND status = 'unsubscribed' AND axm_block_prev_status IS NOT NULL)
    OR (NOT axm_inactive_by_block AND axm_block_prev_status IS NULL)) NOT VALID;
ALTER TABLE axm_deleted_list_subs DROP CONSTRAINT IF EXISTS axm_inactive_by_block_unsub;
ALTER TABLE axm_deleted_list_subs ADD CONSTRAINT axm_inactive_by_block_unsub CHECK (
    (axm_inactive_by_block AND status = 'unsubscribed' AND axm_block_prev_status IS NOT NULL)
    OR (NOT axm_inactive_by_block AND axm_block_prev_status IS NULL)) NOT VALID;
ALTER TABLE subscriber_lists VALIDATE CONSTRAINT axm_inactive_by_block_unsub;
ALTER TABLE axm_deleted_list_subs VALIDATE CONSTRAINT axm_inactive_by_block_unsub;

INSERT INTO settings (key, value) VALUES ('axm.block_state_since', to_jsonb(to_char(NOW() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')))
    ON CONFLICT DO NOTHING;
-- End of AXM block state.`)
	return err
}
