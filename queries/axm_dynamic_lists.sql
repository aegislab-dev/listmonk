-- name: axm-get-dynamic-list-ids
SELECT id FROM lists WHERE id = ANY($1::INT[]) AND axm_filter IS NOT NULL;

-- name: axm-dynamic-list-counts
SELECT l.id, (SELECT COUNT(*) FROM axm_dynamic_list_members(l.id)) AS count
FROM lists l WHERE l.id = ANY($1::INT[]) AND l.axm_filter IS NOT NULL;

-- name: axm-preview-dynamic-filter
SELECT COUNT(*) FROM axm_filter_members($1::JSONB, $2::INT);

-- name: axm-preview-dynamic-sample
-- The first members by ID, read through the same function as every other member query.
SELECT s.id, s.email, s.name, s.attribs FROM axm_filter_members($1::JSONB, $2::INT, 0, 2147483647, $3::INT) m
JOIN subscribers s ON s.id = m.subscriber_id ORDER BY s.id;

-- name: axm-preview-dynamic-excluded
-- Explains who the conditions match but the list leaves out. It counts, in this order,
-- blocklisted subscribers, those with no valid subscription to a base list (unsubscribed, or
-- unconfirmed on a double opt-in list), those who unsubscribed from this dynamic list, and
-- those on an exclude list of a version 2 rule.
-- The four add up to the matching subscribers of the base minus axm_filter_members().
-- A version 2 rule is matched as version 1 (axm_filter_match reads that), and one with no
-- conditions matches everyone of the base.
WITH f AS (
    SELECT $1::JSONB->>'version' = '2' AS v2, $1::JSONB->'conditions' = '[]'::JSONB AS none,
        CASE WHEN $1::JSONB->>'version' = '2' THEN jsonb_set($1::JSONB, '{version}', '1'::JSONB) ELSE $1::JSONB END AS j,
        CASE WHEN $1::JSONB->>'version' = '2' THEN COALESCE($1::JSONB->'exclude'->'lists', '[]'::JSONB) ELSE '[]'::JSONB END AS excl
),
-- Each fact about a subscriber is read once for the whole base (a set to join), not asked again
-- for every matching subscriber: with 400,000 matches the per-subscriber form took seconds.
base_any AS (
    SELECT DISTINCT sl.subscriber_id FROM subscriber_lists sl JOIN lists l ON l.id = sl.list_id
    WHERE l.axm_filter IS NULL
        AND ($1::JSONB->'base'->>'type' = 'all' OR
            ($1::JSONB->'base'->>'type' = 'lists' AND
                COALESCE($1::JSONB->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
),
valid AS (
    SELECT DISTINCT sl.subscriber_id FROM subscriber_lists sl JOIN lists l ON l.id = sl.list_id
    WHERE l.axm_filter IS NULL
        AND ($1::JSONB->'base'->>'type' = 'all' OR
            ($1::JSONB->'base'->>'type' = 'lists' AND
                COALESCE($1::JSONB->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
        AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed'
            ELSE sl.status != 'unsubscribed' END
),
opted AS (
    SELECT ex.subscriber_id FROM subscriber_lists ex
    WHERE $2::INT IS NOT NULL AND ex.list_id = $2::INT AND ex.status = 'unsubscribed'
),
on_excl AS (
    SELECT DISTINCT xl.subscriber_id FROM subscriber_lists xl
    WHERE xl.list_id IN (
        SELECT t.n::INT FROM (
            SELECT (e.value #>> '{}')::BIGINT AS n FROM f,
                jsonb_array_elements(CASE WHEN jsonb_typeof(f.excl) = 'array' THEN f.excl ELSE '[]'::JSONB END) e
            WHERE jsonb_typeof(e.value) = 'number' AND (e.value #>> '{}') ~ '^[0-9]{1,10}$'
        ) t WHERE t.n BETWEEN 1 AND 2147483647)
),
c AS (
    SELECT s.status = 'blocklisted' AS blocked,
        v.subscriber_id IS NOT NULL AS valid,
        o.subscriber_id IS NOT NULL AS opted_out,
        x.subscriber_id IS NOT NULL AS on_exclude
    FROM subscribers s CROSS JOIN f
    JOIN base_any b ON b.subscriber_id = s.id
    LEFT JOIN valid v ON v.subscriber_id = s.id
    LEFT JOIN opted o ON o.subscriber_id = s.id
    LEFT JOIN on_excl x ON x.subscriber_id = s.id
    WHERE (f.none OR axm_filter_match(s.attribs, f.j))
)
SELECT COUNT(*) FILTER (WHERE blocked) AS blocklisted,
    COUNT(*) FILTER (WHERE NOT blocked AND NOT valid) AS unsubscribed,
    COUNT(*) FILTER (WHERE NOT blocked AND valid AND opted_out) AS opted_out,
    COUNT(*) FILTER (WHERE NOT blocked AND valid AND NOT opted_out AND on_exclude) AS exclude_list
FROM c;

-- name: next-campaign-subscribers-dynamic
-- Like next-campaign-subscribers, it reads after $3 and leaves the campaign's
-- checkpoint alone (LST-20).
WITH campLists AS (
    SELECT l.id AS list_id, l.optin, l.axm_filter FROM lists l
    JOIN campaign_lists cl ON cl.list_id = l.id WHERE cl.campaign_id = $1
),
regular AS (
    SELECT DISTINCT member.id
    FROM campLists cl
    CROSS JOIN LATERAL (
        SELECT sl.subscriber_id AS id
        FROM subscriber_lists sl
        JOIN LATERAL (
            SELECT status FROM subscribers WHERE id = sl.subscriber_id OFFSET 0
        ) s ON TRUE
        WHERE sl.list_id = cl.list_id
            AND sl.subscriber_id > $3 AND sl.subscriber_id <= $4
            AND s.status != 'blocklisted'
            AND CASE WHEN $2 = 'optin' THEN sl.status = 'unconfirmed' AND cl.optin = 'double'
                WHEN cl.optin = 'double' THEN sl.status = 'confirmed'
                ELSE sl.status != 'unsubscribed' END
        ORDER BY sl.subscriber_id LIMIT $6
    ) member
    WHERE cl.axm_filter IS NULL AND cl.list_id = ANY($5::INT[])
    ORDER BY member.id LIMIT $6
),
dynamic AS (
    SELECT m.subscriber_id AS id FROM campLists cl
    CROSS JOIN LATERAL axm_dynamic_list_members(cl.list_id, $3::INT, $4::INT, $6::INT) m
    WHERE cl.axm_filter IS NOT NULL AND $2 != 'optin' AND cl.list_id = ANY($5::INT[])
),
ids AS (SELECT id FROM regular UNION SELECT id FROM dynamic ORDER BY id LIMIT $6),
subs AS (SELECT s.* FROM subscribers s JOIN ids ON ids.id = s.id ORDER BY s.id)
SELECT * FROM subs ORDER BY id;
