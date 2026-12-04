-- Subscribers per country for the statistics dashboard (LST-99). Counted when asked (no view,
-- no migration) - the dashboard card calls these through a cache that keeps the answer for
-- ten minutes and runs one count at a time (internal/core/axm_subscriber_countries.go).
--
-- The country key is attribs.country, trimmed of blanks, tabs and line breaks and upper-cased - NULL or empty is '' (unspecified),
-- two letters A-Z is the code, anything else is '__invalid__'. The text of such a value is never
-- returned - only the key and the count leave the database.

-- name: axm-subscriber-countries-all
-- Every subscriber, by subscriber status. The sum is the subscriber total of the dashboard counts.
SELECT CASE WHEN COALESCE(k.c, '') = '' THEN ''
         WHEN k.c ~ '^[A-Z]{2}$' THEN k.c
         ELSE '__invalid__' END AS country, s.status::TEXT AS status, COUNT(*) AS count
FROM subscribers s CROSS JOIN LATERAL (SELECT UPPER(BTRIM(s.attribs->>'country', E' \t\r\n\f\v')) AS c) k
GROUP BY 1, 2;

-- name: axm-subscriber-countries-list
-- An ordinary list - its subscriptions by subscription status. The sum is the subscriber_count of
-- the list screen (query-lists) and of GET /api/lists/ID, which is the number of rows of
-- subscriber_lists of the list.
SELECT CASE WHEN COALESCE(k.c, '') = '' THEN ''
         WHEN k.c ~ '^[A-Z]{2}$' THEN k.c
         ELSE '__invalid__' END AS country, sl.status::TEXT AS status, COUNT(*) AS count
FROM subscriber_lists sl JOIN subscribers s ON s.id = sl.subscriber_id CROSS JOIN LATERAL (SELECT UPPER(BTRIM(s.attribs->>'country', E' \t\r\n\f\v')) AS c) k
WHERE sl.list_id = $1 GROUP BY 1, 2;

-- name: axm-subscriber-countries-dynamic
-- A dynamic list - its current members, read through the same function as the list screen
-- (axm-dynamic-list-counts). The list has no subscription statuses of its own to show.
SELECT CASE WHEN COALESCE(k.c, '') = '' THEN ''
         WHEN k.c ~ '^[A-Z]{2}$' THEN k.c
         ELSE '__invalid__' END AS country, '' AS status, COUNT(*) AS count
FROM axm_dynamic_list_members($1::INT) m JOIN subscribers s ON s.id = m.subscriber_id CROSS JOIN LATERAL (SELECT UPPER(BTRIM(s.attribs->>'country', E' \t\r\n\f\v')) AS c) k
GROUP BY 1, 2;

-- name: axm-subscriber-countries-list-head
-- What the card shows about the list, read on every request (a primary key lookup), so that a
-- deleted list or a new name is never served from the cache.
SELECT id, name, status::TEXT AS status, axm_filter IS NOT NULL AS dynamic FROM lists WHERE id = $1;

-- name: axm-subscriber-countries-choices
-- The scope selector - every list the caller may count (all when $1), archived ones included, newest first.
SELECT id, name, status::TEXT AS status, axm_filter IS NOT NULL AS dynamic
FROM lists WHERE $1::BOOL OR id = ANY($2::INT[]) ORDER BY created_at DESC, id DESC;
