package migrations

import (
	"log"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V6_2_1_axm_26 adds the drawn people of dynamic lists with a size limit (LST-101): the table
// that keeps them, the function that reads them still passing the rule, and the one reader every
// consumer of dynamic list members goes through.
func V6_2_1_axm_26(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf, lo *log.Logger) error {
	_, err := db.Exec(`-- AXM dynamic list picks (LST-101). Keep this block identical to V6_2_1_axm_26.
-- The people drawn for a dynamic list with a size limit (filter "pick"). They stay the list's
-- members while they still pass the rule; nobody is added in their place.
CREATE TABLE IF NOT EXISTS axm_dynamic_picks (
    list_id       INTEGER NOT NULL REFERENCES lists(id) ON DELETE CASCADE ON UPDATE CASCADE,
    subscriber_id INTEGER NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE ON UPDATE CASCADE,
    PRIMARY KEY (list_id, subscriber_id)
);
CREATE INDEX IF NOT EXISTS idx_axm_dynamic_picks_sub ON axm_dynamic_picks (subscriber_id);

-- The same picks of a list in the trash, until it is restored or purged.
CREATE TABLE IF NOT EXISTS axm_deleted_list_picks (
    list_id       INTEGER NOT NULL REFERENCES axm_deleted_lists(list_id) ON DELETE CASCADE ON UPDATE CASCADE,
    subscriber_id INTEGER NOT NULL,
    PRIMARY KEY (list_id, subscriber_id)
);

-- The drawn people of a dynamic list that are still members: the conditions of
-- axm_filter_members(), read for the picked people only, so the work is the size of the pick.
-- The SET clause keeps the function from being inlined: the table of picks then stays out of the
-- plan that the subscribers query checks against its list of tables a user's query may read.
CREATE OR REPLACE FUNCTION axm_pinned_members(p_list_id INT,
    p_after INT DEFAULT 0, p_upto INT DEFAULT 2147483647, p_limit INT DEFAULT NULL)
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE PARALLEL SAFE SET jit = off AS $$
    SELECT s.id FROM lists dl
    JOIN axm_dynamic_picks pk ON pk.list_id = dl.id
    JOIN subscribers s ON s.id = pk.subscriber_id
    WHERE dl.id = p_list_id AND dl.axm_filter IS NOT NULL
        AND s.status != 'blocklisted' AND s.id > p_after AND s.id <= p_upto
        AND CASE
            WHEN dl.axm_filter->>'version' IS DISTINCT FROM '2' THEN axm_filter_match(s.attribs, dl.axm_filter)
            WHEN dl.axm_filter->'conditions' = '[]'::JSONB THEN TRUE
            ELSE axm_filter_match(s.attribs, jsonb_set(dl.axm_filter, '{version}', '1'::JSONB))
        END
        AND EXISTS (
            SELECT 1 FROM subscriber_lists sl JOIN lists l ON l.id = sl.list_id
            WHERE sl.subscriber_id = s.id AND l.axm_filter IS NULL
                AND (dl.axm_filter->'base'->>'type' = 'all' OR
                    (dl.axm_filter->'base'->>'type' = 'lists' AND
                        COALESCE(dl.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
                AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed'
                    ELSE sl.status != 'unsubscribed' END
        )
        AND (dl.axm_filter->>'version' IS DISTINCT FROM '2' OR NOT EXISTS (
            SELECT 1 FROM subscriber_lists xl WHERE xl.subscriber_id = s.id
                AND COALESCE(dl.axm_filter->'exclude'->'lists', '[]'::JSONB) @> to_jsonb(xl.list_id)
        ))
        AND NOT EXISTS (
            SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = s.id
                AND ex.list_id = dl.id AND ex.status = 'unsubscribed'
        )
    ORDER BY s.id LIMIT p_limit;
$$;

-- Every reader of dynamic list members goes through this function: a list with a pick reads
-- its drawn people, any other list reads its rule exactly as before (the bounded query for
-- batches and samples, the unbounded one for a whole enumeration).
CREATE OR REPLACE FUNCTION axm_dynamic_list_members(p_list_id INT,
    p_after INT DEFAULT 0, p_upto INT DEFAULT 2147483647, p_limit INT DEFAULT NULL)
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE PARALLEL SAFE AS $$
    SELECT m.subscriber_id FROM lists l
    CROSS JOIN LATERAL axm_filter_members_unlimited(l.axm_filter, l.id, p_after, p_upto) m
    WHERE l.id = p_list_id AND l.axm_filter IS NOT NULL AND l.axm_filter->'pick' IS NULL AND p_limit IS NULL
    UNION ALL
    SELECT m.subscriber_id FROM lists l
    CROSS JOIN LATERAL axm_filter_members(l.axm_filter, l.id, p_after, p_upto, p_limit) m
    WHERE l.id = p_list_id AND l.axm_filter IS NOT NULL AND l.axm_filter->'pick' IS NULL AND p_limit IS NOT NULL
    UNION ALL
    SELECT m.subscriber_id FROM lists l
    CROSS JOIN LATERAL axm_pinned_members(l.id, p_after, p_upto, p_limit) m
    WHERE l.id = p_list_id AND l.axm_filter IS NOT NULL AND l.axm_filter->'pick' IS NOT NULL;
$$;
-- End of AXM dynamic list picks.`)
	return err
}
