-- name: axm-stats-campaigns
-- Statistics dashboard (LST-64): one row per campaign that started in [$1, $2), read-only.
-- $3 and $4 are the team and source tag prefixes. Unique viewers and clickers are counted as the campaign
-- analytics count them (a view or click without a subscriber counts as one person) - except that a
-- campaign whose send ledger covers it (at least 95% of sent) counts only the people it was sent to:
-- views and clicks of test sends, forwarded mail and deleted subscribers then stay out, so a rate
-- out of the recipients cannot pass 100%. Older campaigns, sent before the ledger, count as before.
SELECT c.id, c.name, c.subject, c.status::TEXT AS status, c.started_at, c.sent, c.to_send,
    COALESCE((SELECT ARRAY_AGG(cl.list_id ORDER BY cl.list_id) FROM campaign_lists cl
        WHERE cl.campaign_id = c.id AND cl.list_id IS NOT NULL), '{}')::INT[] AS list_ids,
    COALESCE((SELECT ARRAY_AGG(cl.list_name ORDER BY cl.list_id) FROM campaign_lists cl
        WHERE cl.campaign_id = c.id AND cl.list_id IS NOT NULL), '{}')::TEXT[] AS list_names,
    COALESCE((SELECT ARRAY_AGG(COALESCE((SELECT MIN(NULLIF(TRIM(SUBSTRING(t FROM CHAR_LENGTH($4) + 1)), ''))
            FROM UNNEST(l.tags) t WHERE STARTS_WITH(t, $4)), '') ORDER BY cl.list_id)
        FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id WHERE cl.campaign_id = c.id), '{}')::TEXT[] AS list_sources,
    COALESCE((SELECT ARRAY_AGG((TO_JSON(l.created_at) #>> '{}') ORDER BY cl.list_id)
        FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id WHERE cl.campaign_id = c.id), '{}')::TEXT[] AS list_created_at,
    (SELECT COUNT(*) FROM campaign_lists cl WHERE cl.campaign_id = c.id)::INT AS lists_n,
    COALESCE((SELECT ARRAY_AGG(DISTINCT t ORDER BY t) FROM campaign_lists cl
        JOIN lists l ON l.id = cl.list_id CROSS JOIN LATERAL UNNEST(l.tags) AS t
        WHERE cl.campaign_id = c.id AND STARTS_WITH(t, $3)), '{}')::TEXT[] AS team_tags,
    (CASE WHEN led.covered THEN
        (SELECT COUNT(DISTINCT v.subscriber_id) FROM campaign_views v
         JOIN axm_campaign_sends s ON s.campaign_id = c.id AND s.subscriber_id = v.subscriber_id
         WHERE v.campaign_id = c.id)
     ELSE
        (SELECT COUNT(DISTINCT v.subscriber_id) + (CASE WHEN BOOL_OR(v.subscriber_id IS NULL) THEN 1 ELSE 0 END)
         FROM campaign_views v WHERE v.campaign_id = c.id)
     END)::INT AS viewers,
    (CASE WHEN led.covered THEN
        (SELECT COUNT(DISTINCT k.subscriber_id) FROM link_clicks k
         JOIN axm_campaign_sends s ON s.campaign_id = c.id AND s.subscriber_id = k.subscriber_id
         WHERE k.campaign_id = c.id)
     ELSE
        (SELECT COUNT(DISTINCT k.subscriber_id) + (CASE WHEN BOOL_OR(k.subscriber_id IS NULL) THEN 1 ELSE 0 END)
         FROM link_clicks k WHERE k.campaign_id = c.id)
     END)::INT AS clickers,
    (SELECT COUNT(*) FROM bounces b WHERE b.campaign_id = c.id AND b.type = 'hard')::INT AS hard,
    (SELECT COUNT(*) FROM bounces b WHERE b.campaign_id = c.id AND b.type = 'soft')::INT AS soft,
    (SELECT COUNT(*) FROM bounces b WHERE b.campaign_id = c.id AND b.type = 'complaint')::INT AS complaint,
    led.n::INT AS ledger_rows,
    EXISTS (SELECT 1 FROM axm_tracking_off o WHERE o.started_at <= COALESCE(c.started_at, c.created_at)
        AND (o.ended_at IS NULL OR o.ended_at > COALESCE(c.started_at, c.created_at))) AS tracking_off,
    f.parent_campaign_id AS followup_of,
    CASE WHEN f.campaign_id IS NOT NULL THEN
        JSONB_BUILD_OBJECT('open', f.condition->>'open', 'click', f.condition->>'click')
    END AS followup_condition,
    parent.sent AS followup_parent_sent,
    CASE WHEN c.status = 'finished' AND parent.status = 'finished' THEN
        (SELECT COUNT(DISTINCT v.subscriber_id) + CASE WHEN BOOL_OR(v.subscriber_id IS NULL) THEN 1 ELSE 0 END
         FROM campaign_views v WHERE v.campaign_id IN (c.id, parent.id))::INT
    END AS combined_viewers,
    CASE WHEN c.status = 'finished' AND parent.status = 'finished' THEN
        (SELECT COUNT(DISTINCT k.subscriber_id) + CASE WHEN BOOL_OR(k.subscriber_id IS NULL) THEN 1 ELSE 0 END
         FROM link_clicks k WHERE k.campaign_id IN (c.id, parent.id))::INT
    END AS combined_clickers
FROM campaigns c
CROSS JOIN LATERAL (SELECT COUNT(*) AS n, COUNT(*) > 0 AND COUNT(*) >= 0.95 * c.sent AS covered
    FROM axm_campaign_sends s WHERE s.campaign_id = c.id) led
LEFT JOIN axm_campaign_followups f ON f.campaign_id = c.id
LEFT JOIN campaigns parent ON parent.id = f.parent_campaign_id
WHERE c.type = 'regular' AND (c.messenger = 'email' OR STARTS_WITH(c.messenger, 'email-')) AND c.status IN ('finished', 'running', 'paused', 'cancelled')
    AND c.started_at >= $1 AND c.started_at < $2 AND (c.sent > 0 OR c.status = 'running')
ORDER BY c.started_at DESC, c.id DESC;

-- name: axm-stats-followup-version
-- The completed follow-ups in the campaign result. This reads no send or tracking logs.
SELECT COALESCE(MD5(STRING_AGG(CONCAT_WS(':', c.id, f.parent_campaign_id, c.sent), ',' ORDER BY c.id)), '')
FROM axm_campaign_followups f JOIN campaigns c ON c.id = f.campaign_id
WHERE c.status = 'finished' AND c.sent > 0 AND c.started_at >= $1 AND c.started_at < $2;

-- name: axm-stats-overlap
-- $3 selects a single campaign. For a period request, also count distinct people
-- across campaigns, once for the company and once per campaign team.
WITH eligible AS MATERIALIZED (
    SELECT c.id, ARRAY(
        SELECT DISTINCT t FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id
        CROSS JOIN LATERAL UNNEST(l.tags) AS t
        WHERE cl.campaign_id = c.id AND STARTS_WITH(t, $4)
    ) AS tags
    FROM campaigns c
    WHERE c.type = 'regular' AND (c.messenger = 'email' OR STARTS_WITH(c.messenger, 'email-')) AND c.status = 'finished'
        AND c.started_at >= $1 AND c.started_at < $2 AND c.started_at <= NOW() - INTERVAL '3 days'
        AND ($3::INT = 0 OR c.id = $3)
        AND c.sent > 0 AND 0.95 * c.sent <= (
            SELECT COUNT(*) FROM axm_campaign_sends l WHERE l.campaign_id = c.id)
), overlap AS MATERIALIZED (
    SELECT c.id, s.subscriber_id, p.sent_at >= s.sent_at - INTERVAL '7 days' AS recent,
        p.sent_at IS NOT NULL AS within_month
    FROM eligible c
    JOIN axm_campaign_sends s ON s.campaign_id = c.id
    LEFT JOIN LATERAL (
        SELECT prior.sent_at FROM axm_campaign_sends prior
        WHERE prior.subscriber_id = s.subscriber_id AND prior.campaign_id <> s.campaign_id
            AND prior.sent_at < s.sent_at AND prior.sent_at >= s.sent_at - INTERVAL '30 days'
        ORDER BY prior.sent_at DESC LIMIT 1
    ) p ON TRUE
), period_people AS (
    SELECT t.team, o.subscriber_id, BOOL_OR(o.recent) AS recent, BOOL_OR(o.within_month) AS within_month
    FROM overlap o JOIN eligible c USING (id)
    CROSS JOIN LATERAL UNNEST(ARRAY[''] || CASE WHEN CARDINALITY(c.tags) = 0 THEN ARRAY[$5::TEXT] ELSE c.tags END) AS t(team)
    WHERE $3 = 0
    GROUP BY t.team, o.subscriber_id
)
SELECT id, '' AS team, COUNT(*)::INT AS ledger_rows, 0 AS recipients,
    COUNT(*) FILTER (WHERE recent)::INT AS overlap7,
    COUNT(*) FILTER (WHERE within_month)::INT AS overlap30
FROM overlap
GROUP BY id
UNION ALL
SELECT 0 AS id, team, 0 AS ledger_rows, COUNT(*)::INT AS recipients,
    COUNT(*) FILTER (WHERE recent)::INT AS overlap7,
    COUNT(*) FILTER (WHERE within_month)::INT AS overlap30
FROM period_people
GROUP BY team;

-- name: axm-stats-recipients
-- Scope each send to the company and each campaign team (including no team).
-- Count distinct people per scope and group before replacing small group labels.
WITH campaign_teams AS MATERIALIZED (
    SELECT c.id, ARRAY(
        SELECT DISTINCT t FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id
        CROSS JOIN LATERAL UNNEST(l.tags) AS t
        WHERE cl.campaign_id = c.id AND STARTS_WITH(t, $4) ORDER BY t
    ) AS tags,
    $8::BOOLEAN AND (
        EXISTS (SELECT 1 FROM campaign_views v WHERE v.campaign_id = c.id)
        OR EXISTS (SELECT 1 FROM link_clicks k WHERE k.campaign_id = c.id)
    ) AS tracked
    FROM campaigns c
    WHERE c.type = 'regular' AND (c.messenger = 'email' OR STARTS_WITH(c.messenger, 'email-')) AND c.status = 'finished'
        AND c.started_at >= $1 AND c.started_at < $2 AND c.started_at <= NOW() - INTERVAL '3 days'
), by_audience AS (
    SELECT c.tags, s.subscriber_id,
        CASE
            WHEN $3 = 'age' THEN CASE
                WHEN s.sent_at - u.created_at < INTERVAL '7 days' THEN 'new7'
                WHEN s.sent_at - u.created_at < INTERVAL '30 days' THEN 'new30'
                ELSE 'older' END
            ELSE COALESCE(NULLIF(UPPER(TRIM(u.attribs->>'country')), ''), '(none)')
        END AS key,
        COUNT(*) AS sent, COUNT(*) FILTER (WHERE c.tracked) AS tracked_sent,
        COUNT(s.opened_at) FILTER (WHERE c.tracked) AS opened,
        COUNT(s.clicked_at) FILTER (WHERE c.tracked) AS clicked,
        COUNT(*) FILTER (WHERE b.subscriber_id IS NOT NULL) AS bounced
    FROM campaign_teams c
    JOIN axm_campaign_sends s ON s.campaign_id = c.id
    JOIN subscribers u ON u.id = s.subscriber_id
    LEFT JOIN (
        SELECT DISTINCT campaign_id, subscriber_id FROM bounces WHERE type IN ('hard', 'soft')
    ) b ON b.campaign_id = s.campaign_id AND b.subscriber_id = s.subscriber_id
    GROUP BY c.tags, s.subscriber_id, key
), by_person AS MATERIALIZED (
    SELECT t.team, g.key, g.subscriber_id, SUM(g.sent) AS sent, SUM(g.tracked_sent) AS tracked_sent,
        SUM(g.opened) AS opened, SUM(g.clicked) AS clicked, SUM(g.bounced) AS bounced
    FROM by_audience g
    CROSS JOIN LATERAL UNNEST(ARRAY[''] || CASE WHEN CARDINALITY(g.tags) = 0 THEN ARRAY[$6::TEXT] ELSE g.tags END) AS t(team)
    GROUP BY t.team, g.key, g.subscriber_id
), public_keys AS (
    SELECT team, key FROM by_person GROUP BY team, key HAVING COUNT(*) >= $5
)
SELECT s.team, COALESCE(p.key, $7) AS key, SUM(s.sent)::INT AS sent,
    COUNT(DISTINCT s.subscriber_id)::INT AS recipients, SUM(s.tracked_sent)::INT AS tracked_sent,
    COUNT(DISTINCT s.subscriber_id) FILTER (WHERE s.tracked_sent > 0)::INT AS tracked_recipients,
    SUM(s.opened)::INT AS opened,
    SUM(s.clicked)::INT AS clicked, SUM(s.bounced)::INT AS bounced
FROM by_person s LEFT JOIN public_keys p ON p.team = s.team AND p.key = s.key
GROUP BY s.team, COALESCE(p.key, $7)
ORDER BY s.team, sent DESC, key;

-- name: axm-stats-teams
-- Every team role with the number of lists that carry its tag.
SELECT r.name, r.axm_team_tag AS tag,
    (SELECT COUNT(*) FROM lists l WHERE r.axm_team_tag = ANY(l.tags))::INT AS lists
FROM roles r
WHERE r.parent_id IS NULL AND r.type = 'list' AND r.axm_team_tag IS NOT NULL
ORDER BY r.name;

-- name: axm-stats-flow-target
-- Campaign analytics (LST-88): what the flow chart needs to know about its campaign. $2 = team tag prefix (the first team of the campaign is named in the answer).
SELECT c.sent, c.status::TEXT AS status, c.started_at,
    EXISTS (SELECT 1 FROM campaign_views v WHERE v.campaign_id = c.id)
        OR EXISTS (SELECT 1 FROM link_clicks k WHERE k.campaign_id = c.id) AS tracked,
    EXISTS (SELECT 1 FROM axm_tracking_off o WHERE o.started_at <= COALESCE(c.started_at, c.created_at)
        AND (o.ended_at IS NULL OR o.ended_at > COALESCE(c.started_at, c.created_at))) AS tracking_off,
    COALESCE(ARRAY(SELECT DISTINCT x FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id CROSS JOIN LATERAL UNNEST(l.tags) x
        WHERE cl.campaign_id = c.id AND STARTS_WITH(x, $2) ORDER BY x), '{}')::TEXT[] AS teams
FROM campaigns c WHERE c.id = $1;

-- name: axm-stats-flow
-- Campaign analytics (LST-88): the share of the recipients that opened (or clicked, or bounced) by N hours
-- after the send, N = 0..72, for one campaign and for the middle value and the middle half (25-75%) of a
-- comparison group. One row.
-- $1 campaign, $2 views|clicks|bounces, $3 same team only, $4 size window (0.5 = +-50% of the sent count),
-- $5 look-back in months, $6 follow-ups are in the group, $7 team tag prefix, $8 smallest sent count of a campaign
-- in the group (and of the campaign), $9 days a campaign must be old to be in the group, $10 hours to count,
-- $11 longest list of the group's campaigns, $12 there is a group at all (a bounce curve and a request for
-- several campaigns have none).
-- The group is the campaigns the statistics dashboard counts in its rates: finished, tracked, settled, email.
WITH t AS (
    SELECT c.id, c.sent, c.started_at,
        COALESCE(ARRAY(SELECT DISTINCT x FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id CROSS JOIN LATERAL UNNEST(l.tags) x
            WHERE cl.campaign_id = c.id AND STARTS_WITH(x, $7)), '{}')::TEXT[] AS teams
    FROM campaigns c WHERE c.id = $1
), cmp AS (
    SELECT c.id, c.name, c.sent, c.started_at FROM campaigns c CROSS JOIN t
    CROSS JOIN LATERAL (SELECT COALESCE(ARRAY(SELECT DISTINCT x FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id CROSS JOIN LATERAL UNNEST(l.tags) x
        WHERE cl.campaign_id = c.id AND STARTS_WITH(x, $7)), '{}')::TEXT[] AS teams) ct
    WHERE $12::BOOL AND c.type = 'regular' AND (c.messenger = 'email' OR STARTS_WITH(c.messenger, 'email-')) AND c.status = 'finished'
        AND c.id <> t.id AND c.sent >= $8::INT AND t.sent >= $8::INT
        AND c.sent BETWEEN t.sent * (1 - $4::FLOAT8) AND t.sent * (1 + $4::FLOAT8)
        AND c.started_at >= NOW() - MAKE_INTERVAL(months => $5::INT) AND c.started_at <= NOW() - MAKE_INTERVAL(days => $9::INT)
        AND ($6::BOOL OR NOT EXISTS (SELECT 1 FROM axm_campaign_followups f WHERE f.campaign_id = c.id))
        AND (NOT $3::BOOL OR ct.teams && t.teams OR (CARDINALITY(ct.teams) = 0 AND CARDINALITY(t.teams) = 0))
        AND (EXISTS (SELECT 1 FROM campaign_views v WHERE v.campaign_id = c.id) OR EXISTS (SELECT 1 FROM link_clicks k WHERE k.campaign_id = c.id))
        AND NOT EXISTS (SELECT 1 FROM axm_tracking_off o WHERE o.started_at <= c.started_at AND (o.ended_at IS NULL OR o.ended_at > c.started_at))
), cs AS (
    SELECT id, sent, started_at FROM cmp UNION ALL SELECT id, sent, started_at FROM t
), firsts AS (
    -- One person counts once, at the first time: a row without a subscriber is one person, as everywhere else.
    SELECT e.campaign_id, MIN(e.created_at) AS first_at FROM (
        SELECT campaign_id, subscriber_id, created_at FROM campaign_views WHERE $2 = 'views' AND campaign_id IN (SELECT id FROM cs)
        UNION ALL SELECT campaign_id, subscriber_id, created_at FROM link_clicks WHERE $2 = 'clicks' AND campaign_id IN (SELECT id FROM cs)
        UNION ALL SELECT campaign_id, subscriber_id, created_at FROM bounces WHERE $2 = 'bounces' AND campaign_id = $1
    ) e GROUP BY e.campaign_id, e.subscriber_id
), buckets AS (
    -- Count by the hour after the send first, then add up: far cheaper than counting again for every hour.
    SELECT f.campaign_id AS id, LEAST(GREATEST(FLOOR(EXTRACT(EPOCH FROM f.first_at - cs.started_at) / 3600), 0), $10::INT + 1)::INT AS b, COUNT(*) AS n
    FROM firsts f JOIN cs ON cs.id = f.campaign_id GROUP BY 1, 2
), per AS (
    SELECT cs.id, h, COALESCE(SUM(b.n), 0)::INT AS cnt, COALESCE(SUM(b.n), 0)::FLOAT8 / NULLIF(cs.sent, 0) * 100 AS rate
    FROM cs CROSS JOIN GENERATE_SERIES(0, $10::INT) h LEFT JOIN buckets b ON b.id = cs.id AND b.b < h
    GROUP BY cs.id, cs.sent, h
), pts AS (
    SELECT h,
        PERCENTILE_CONT(0.25) WITHIN GROUP (ORDER BY rate) FILTER (WHERE id <> $1) AS p25,
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY rate) FILTER (WHERE id <> $1) AS p50,
        PERCENTILE_CONT(0.75) WITHIN GROUP (ORDER BY rate) FILTER (WHERE id <> $1) AS p75,
        -- The campaign's own line stops where its time has not come yet.
        MAX(rate) FILTER (WHERE id = $1 AND h <= (SELECT EXTRACT(EPOCH FROM NOW() - started_at) / 3600 FROM t)) AS target,
        -- The same as people, not rounded: a bounce is told as a count.
        MAX(cnt) FILTER (WHERE id = $1 AND h <= (SELECT EXTRACT(EPOCH FROM NOW() - started_at) / 3600 FROM t)) AS target_n
    FROM per GROUP BY h
)
SELECT (SELECT COUNT(*) FROM cmp)::INT AS group_n,
    COALESCE((SELECT SUM(sent) FROM cmp), 0)::INT AS group_sent,
    COALESCE((SELECT MIN(sent) FROM cmp), 0)::INT AS group_sent_min,
    COALESCE((SELECT MAX(sent) FROM cmp), 0)::INT AS group_sent_max,
    COALESCE((SELECT JSON_AGG(JSON_BUILD_OBJECT('id', x.id, 'name', x.name, 'sent', x.sent, 'started_at', x.started_at) ORDER BY x.started_at DESC)
        FROM (SELECT * FROM cmp ORDER BY started_at DESC LIMIT $11::INT) x), '[]')::JSON AS campaigns,
    COALESCE((SELECT JSON_AGG(JSON_BUILD_OBJECT('h', h, 'p25', ROUND(p25::NUMERIC, 2), 'p50', ROUND(p50::NUMERIC, 2),
        'p75', ROUND(p75::NUMERIC, 2), 'target', ROUND(target::NUMERIC, 2), 'target_n', target_n) ORDER BY h) FROM pts), '[]')::JSON AS points;

-- name: axm-stats-flow-daily
-- Campaign analytics (LST-88): how many people reacted (opened, clicked, bounced) for the first time on each day, a day
-- being Korea time 0-24h. $1 campaign, $2 views|clicks|bounces, $3 and $4 the dates (NULL = no limit). The dates
-- limit the day of the first reaction: someone who opened before $3 is not counted again for opening after it.
SELECT TO_CHAR((f.first_at AT TIME ZONE 'Asia/Seoul')::DATE, 'YYYY-MM-DD') AS day, COUNT(*)::INT AS count FROM (
    SELECT MIN(e.created_at) AS first_at FROM (
        SELECT subscriber_id, created_at FROM campaign_views WHERE $2 = 'views' AND campaign_id = $1
        UNION ALL SELECT subscriber_id, created_at FROM link_clicks WHERE $2 = 'clicks' AND campaign_id = $1
        UNION ALL SELECT subscriber_id, created_at FROM bounces WHERE $2 = 'bounces' AND campaign_id = $1
    ) e GROUP BY e.subscriber_id
) f WHERE ($3::TIMESTAMPTZ IS NULL OR f.first_at >= $3::TIMESTAMPTZ) AND ($4::TIMESTAMPTZ IS NULL OR f.first_at <= $4::TIMESTAMPTZ)
GROUP BY 1 ORDER BY 1;
