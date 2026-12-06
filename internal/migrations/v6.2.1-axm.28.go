package migrations

import (
	"log"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V6_2_1_axm_28 keeps blocklisted people out of new subscription rows (LST-112): the trigger that
// guarded their subscriptions (axm_block_subscription) skips an insert or an activation instead of
// forcing the row to 'unsubscribed', and the trigger that passes a drawn list's unsubscribe on
// (axm_propagate_draw_unsub) ignores a list that is being restored from the trash. It replaces
// two functions and one trigger and adds one trigger; nothing is added to a table.
func V6_2_1_axm_28(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf, lo *log.Logger) error {
	_, err := db.Exec(`-- AXM blocked subscriber rows (LST-112). Keep this block identical to V6_2_1_axm_28.
-- A blocklisted person gets no new subscription row, whichever way it is added, and a path that
-- adds or confirms a subscription does not change the rows they have. Before this, such a row
-- was forced to 'unsubscribed', and axm_propagate_draw_unsub read that as the person's own
-- unsubscribe and spread it to the source list of a drawn list. What stays as it was:
--   - an 'unsubscribed' row on a dynamic list (the exclusion row of a real unsubscribe),
--   - a row that already exists (the statements that unsubscribe write it with ON CONFLICT),
--   - a status change to 'unsubscribed' (the trigger does not run for it),
--   - a list restored from the trash (the restore sets axm.restore_list to the list's ID):
--     the person's rows come back 'unsubscribed' and nothing is passed on.
-- The status is read with FOR KEY SHARE: a statement that blocks somebody with FOR UPDATE first
-- waits for an add that has written a row and not committed, and then sees that row. A hard
-- bounce only updates the status (no key lock), so it never waits.
CREATE OR REPLACE FUNCTION axm_block_subscription()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    v_status subscriber_status;
BEGIN
    SELECT status INTO v_status FROM subscribers WHERE id = NEW.subscriber_id FOR KEY SHARE;
    IF v_status IS DISTINCT FROM 'blocklisted' THEN RETURN NEW; END IF;
    IF TG_OP = 'INSERT' THEN
        IF current_setting('axm.restore_list', true) = NEW.list_id::text THEN
            NEW.status = 'unsubscribed';
            RETURN NEW;
        END IF;
        IF EXISTS (SELECT 1 FROM subscriber_lists WHERE subscriber_id = NEW.subscriber_id AND list_id = NEW.list_id) THEN
            RETURN NEW;
        END IF;
        IF NEW.status = 'unsubscribed' AND EXISTS (SELECT 1 FROM lists WHERE id = NEW.list_id AND axm_filter IS NOT NULL) THEN
            RETURN NEW;
        END IF;
    END IF;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_block_subscription ON subscriber_lists;
DROP TRIGGER IF EXISTS axm_block_subscription_ins ON subscriber_lists;
CREATE TRIGGER axm_block_subscription_ins BEFORE INSERT ON subscriber_lists
    FOR EACH ROW EXECUTE FUNCTION axm_block_subscription();
CREATE TRIGGER axm_block_subscription BEFORE UPDATE ON subscriber_lists
    FOR EACH ROW WHEN (NEW.status != 'unsubscribed') EXECUTE FUNCTION axm_block_subscription();

CREATE OR REPLACE FUNCTION axm_propagate_draw_unsub()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    d RECORD;
BEGIN
    -- A list restored from the trash brings back what it held: no unsubscribe in it is news (LST-112).
    IF current_setting('axm.restore_list', true) = NEW.list_id::text THEN RETURN NULL; END IF;
    IF TG_OP = 'UPDATE' AND OLD.status = 'unsubscribed' THEN RETURN NULL; END IF;
    IF NOT EXISTS (SELECT 1 FROM axm_list_draws) THEN RETURN NULL; END IF;
    UPDATE subscriber_lists dl SET status = 'unsubscribed', updated_at = NOW()
    FROM axm_list_draws dr JOIN lists sl ON sl.id = dr.source_list_id
    WHERE dr.list_id = dl.list_id AND dl.subscriber_id = NEW.subscriber_id
        AND dl.status != 'unsubscribed' AND dr.list_id != NEW.list_id
        AND (
            (sl.axm_filter IS NULL AND sl.id = NEW.list_id)
            OR (sl.axm_filter IS NOT NULL AND NOT (
                EXISTS (SELECT 1 FROM subscribers s WHERE s.id = NEW.subscriber_id AND s.status != 'blocklisted')
                AND EXISTS (
                    SELECT 1 FROM subscriber_lists bl JOIN lists l ON l.id = bl.list_id
                    WHERE bl.subscriber_id = NEW.subscriber_id AND l.axm_filter IS NULL
                        AND NOT EXISTS (SELECT 1 FROM axm_list_draws xd WHERE xd.list_id = l.id)
                        AND (sl.axm_filter->'base'->>'type' = 'all' OR
                            (sl.axm_filter->'base'->>'type' = 'lists' AND
                                COALESCE(sl.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
                        AND CASE WHEN l.optin = 'double' THEN bl.status = 'confirmed'
                            ELSE bl.status != 'unsubscribed' END
                )
                AND NOT EXISTS (
                    SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = NEW.subscriber_id
                        AND ex.list_id = sl.id AND ex.status = 'unsubscribed'
                )
            ))
        );
    FOR d IN SELECT dr.source_list_id, sl.axm_filter FROM axm_list_draws dr
        JOIN lists sl ON sl.id = dr.source_list_id WHERE dr.list_id = NEW.list_id
    LOOP
        IF d.axm_filter IS NULL THEN
            UPDATE subscriber_lists SET status = 'unsubscribed', updated_at = NOW()
            WHERE list_id = d.source_list_id AND subscriber_id = NEW.subscriber_id AND status != 'unsubscribed';
        ELSE
            INSERT INTO subscriber_lists (subscriber_id, list_id, status)
            VALUES (NEW.subscriber_id, d.source_list_id, 'unsubscribed')
            ON CONFLICT (subscriber_id, list_id) DO UPDATE SET status = 'unsubscribed', updated_at = NOW()
            WHERE subscriber_lists.status != 'unsubscribed';
            UPDATE subscriber_lists SET status = 'unsubscribed', updated_at = NOW()
            WHERE subscriber_id = NEW.subscriber_id AND status != 'unsubscribed' AND list_id IN (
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
-- End of AXM blocked subscriber rows.`)
	return err
}
