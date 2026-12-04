-- name: axm-pick-dynamic
-- $1 the rule (JSONB; its "pick" key is not read by the rule functions), $2 the list (NULL for
-- a list not saved yet), $3 how many, $4 the seed. matched is the number of people the rule matches;
-- ids is the pick: the first $3 by a fixed pseudo-random order that depends on the person and the
-- seed only, so the same seed over the same people gives the same pick (as the list draws do).
WITH m AS MATERIALIZED (SELECT subscriber_id FROM axm_filter_members($1::JSONB, $2::INT))
SELECT (SELECT COUNT(*) FROM m) AS matched,
    ARRAY(SELECT subscriber_id FROM m
        ORDER BY hashint8(subscriber_id::BIGINT * 1000003 + $4::BIGINT), subscriber_id LIMIT $3::INT) AS ids;

-- name: axm-pick-sample
-- The people of a pick shown in a preview: the first $2 by ID.
SELECT s.id, s.email, s.name, s.attribs FROM subscribers s WHERE s.id = ANY($1::INT[]) ORDER BY s.id LIMIT $2::INT;

-- name: axm-pick-state
-- What a saved pick is now: the people stored and those who are still members.
SELECT (SELECT COUNT(*) FROM axm_dynamic_picks WHERE list_id = $1::INT) AS stored,
    (SELECT COUNT(*) FROM axm_pinned_members($1::INT)) AS current,
    (SELECT COUNT(*) FROM axm_dynamic_picks p JOIN subscribers s ON s.id = p.subscriber_id
        WHERE p.list_id = $1::INT AND s.status = 'blocklisted') AS blocklisted;

-- name: axm-pick-current-sample
SELECT s.id, s.email, s.name, s.attribs FROM axm_pinned_members($1::INT, 0, 2147483647, $2::INT) m
JOIN subscribers s ON s.id = m.subscriber_id ORDER BY s.id;

-- name: axm-pick-lock-list
-- The list row, locked for a save that may draw again: its rule as it is now.
SELECT axm_filter::TEXT AS axm_filter FROM lists WHERE id = $1::INT FOR UPDATE;

-- name: axm-pick-old-filter
SELECT axm_filter::TEXT AS axm_filter FROM lists WHERE id = $1::INT;

-- name: axm-pick-clear
DELETE FROM axm_dynamic_picks WHERE list_id = $1::INT;

-- name: axm-pick-prune
-- A new draw keeps the rows it shares with the one before: only those that are not in it go,
-- and axm-pick-insert adds the new ones (a redraw of nearly everyone changes few rows).
-- (NOT EXISTS, not NOT IN: the latter is a repeated scan of the array once it is larger than work_mem.)
DELETE FROM axm_dynamic_picks p WHERE p.list_id = $1::INT
    AND NOT EXISTS (SELECT 1 FROM UNNEST($2::INT[]) u(id) WHERE u.id = p.subscriber_id);

-- name: axm-pick-insert
-- Only the people the list does not have yet (the list row is locked by the save, so nobody
-- else writes its picks; ON CONFLICT DO NOTHING would cost seconds for 400,000 shared rows).
INSERT INTO axm_dynamic_picks (list_id, subscriber_id)
SELECT $1::INT, u.id FROM UNNEST($2::INT[]) u(id)
WHERE NOT EXISTS (SELECT 1 FROM axm_dynamic_picks p WHERE p.list_id = $1::INT AND p.subscriber_id = u.id);

-- name: axm-trash-save-picks
INSERT INTO axm_deleted_list_picks (list_id, subscriber_id)
SELECT list_id, subscriber_id FROM axm_dynamic_picks WHERE list_id = ANY($1::INT[]);

-- name: axm-trash-clear-picks
DELETE FROM axm_deleted_list_picks WHERE list_id = ANY($1::INT[]);

-- name: axm-trash-restore-picks
-- The picks the list had, for the subscribers that still exist.
INSERT INTO axm_dynamic_picks (list_id, subscriber_id)
SELECT p.list_id, p.subscriber_id FROM axm_deleted_list_picks p
JOIN subscribers s ON s.id = p.subscriber_id WHERE p.list_id = $1::INT
ON CONFLICT DO NOTHING;
