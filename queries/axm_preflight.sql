-- Pre-send confirmation (LST-48), how many people a campaign would reach and who.
--
-- The eligibility rule below is COPIED from next-campaigns (the to_send count and the
-- dynamic counts) and from the batch queries next-campaign-subscribers and
-- next-campaign-subscribers-dynamic. If one of those changes, change these the same way
-- (axm-preflight-audience, axm-preflight-sample, and axm-preflight-empty-attribs of LST-127).
-- cmd/axm_preflight_db_test.go compares them with what a running campaign really reaches.
--
--   * An optin campaign reaches only 'unconfirmed' subscribers of double opt-in lists
--     (dynamic lists are not a target of an optin campaign).
--   * A regular campaign reaches only 'confirmed' subscribers of a double opt-in list and
--     everyone who is not 'unsubscribed' on any other list.
--   * A dynamic list gives the members of axm_dynamic_list_members (regular campaigns only).
--   * Blocklisted subscribers are always left out.
--   * (LST-65) A regular campaign with a recent-send rule leaves out, as the sender does in
--     NextSubscribers, the people axm_recent_received names and the people it kept out before
--     (axm_campaign_recent_holds, while the rule is on). The count is `recent`; the remaining
--     count also leaves them out.

-- name: axm-preflight-audience
-- One row per list of campaign $1 with the people that list alone would reach (a deleted
-- list keeps its row, list_id NULL in campaign_lists, with 0). Every row also carries the
-- same totals for all lists together.
--   total      the people reached, each counted once
--   multi      how many of them are on more than one of the lists
--   excluded   people on the lists of a regular campaign who are not reached (blocklisted,
--              unsubscribed, not yet confirmed on a double opt-in list)
--   recent     (LST-65) the people already excluded who are still eligible for the lists,
--              plus new matches to the rule among candidates the sender will consider.
--              For a continuation, only IDs after the checkpoint can be newly excluded.
--   remaining  with $3 (resume) true, how many of total are still to be sent after the
--              checkpoint $2 (campaigns.last_subscriber_id). A resumed campaign recounts its
--              upper bound, so there is none here, and a person above the checkpoint who
--              already has a send record is skipped by the sender (internal/manager/pipe.go,
--              axm-get-campaign-sent-ids, and for a follow-up its decisions marked sent), also
--              when the checkpoint is 0. Otherwise total.
-- A list contributes at most one row per subscriber: subscriber_lists has a primary key
-- on (subscriber_id, list_id), and dynamic lists select subscribers by primary key.
-- Group the same stream by list and by subscriber so per-list counts, overlap and exclusions
-- do not need separate DISTINCT passes or a join between eligible and excluded members.
WITH c AS (
    SELECT id, type FROM campaigns WHERE id = $1
),
campLists AS (
    SELECT cl.list_id, COALESCE(l.name, cl.list_name) AS name, l.optin,
        COALESCE(l.axm_filter IS NOT NULL, false) AS is_dynamic, l.id IS NOT NULL AS live
    FROM c JOIN campaign_lists cl ON cl.campaign_id = c.id
    LEFT JOIN lists l ON l.id = cl.list_id
),
members AS (
    SELECT cl.list_id, s.id, s.status != 'blocklisted' AND CASE
        WHEN c.type = 'optin' THEN sl.status = 'unconfirmed' AND cl.optin = 'double'
        WHEN cl.optin = 'double' THEN sl.status = 'confirmed'
        ELSE sl.status != 'unsubscribed'
    END AS eligible
    FROM c, campLists cl
    JOIN subscriber_lists sl ON sl.list_id = cl.list_id
    JOIN subscribers s ON s.id = sl.subscriber_id
    WHERE cl.live AND NOT cl.is_dynamic
    UNION ALL
    SELECT cl.list_id, m.subscriber_id, TRUE FROM c, campLists cl
    CROSS JOIN LATERAL axm_dynamic_list_members(cl.list_id) m
    WHERE cl.live AND cl.is_dynamic AND c.type != 'optin'
),
counts AS (
    SELECT list_id, id, COUNT(*) FILTER (WHERE eligible) AS n
    FROM members
    GROUP BY GROUPING SETS ((list_id), (id))
),
totals AS (
    SELECT COUNT(*) FILTER (WHERE n > 0) AS n,
        COUNT(*) FILTER (WHERE n > 1) AS multi,
        COUNT(*) FILTER (WHERE n = 0) AS excluded,
        COUNT(*) FILTER (WHERE n > 0 AND id > $2) AS after_checkpoint
    FROM counts WHERE id IS NOT NULL
),
recent_rule AS MATERIALIZED (
    SELECT axm_recent_rule_on($1) AS enabled
),
held AS (
    SELECT h.subscriber_id AS id
    FROM recent_rule CROSS JOIN axm_campaign_recent_holds h
    WHERE recent_rule.enabled AND h.campaign_id = $1
),
fresh AS (
    SELECT r.subscriber_id AS id
    FROM recent_rule
    CROSS JOIN LATERAL axm_recent_received($1, ARRAY(
        SELECT id FROM counts WHERE id IS NOT NULL AND n > 0 AND (NOT $3::BOOLEAN OR id > $2)
    )) r
    WHERE recent_rule.enabled
        AND NOT EXISTS (SELECT 1 FROM held h WHERE h.id = r.subscriber_id)
),
recent_out AS (
    SELECT id, FALSE AS held FROM fresh
    UNION ALL
    SELECT h.id, TRUE AS held FROM held h JOIN counts e ON e.id = h.id WHERE e.n > 0
),
pending_exclusions AS (
    SELECT subscriber_id AS id FROM axm_campaign_sends WHERE campaign_id = $1 AND subscriber_id > $2
    UNION
    SELECT subscriber_id FROM axm_campaign_followup_claims WHERE campaign_id = $1 AND subscriber_id > $2 AND sent
    UNION
    SELECT id FROM recent_out WHERE id > $2
)
SELECT cl.list_id AS id, cl.name, COALESCE(cl.optin::TEXT, '') AS optin, cl.is_dynamic AS dynamic, NOT cl.live AS deleted,
    COALESCE(per.n, 0) AS count,
    totals.n AS total,
    totals.multi,
    (SELECT COUNT(*) FROM recent_out) AS recent,
    (SELECT COUNT(*) FROM recent_out WHERE held) AS recent_held_in_audience,
    (SELECT COUNT(*) FROM fresh) AS recent_fresh,
    CASE WHEN c.type = 'regular' THEN totals.excluded ELSE 0 END AS excluded,
    CASE WHEN $3::BOOLEAN THEN totals.after_checkpoint - (
        -- Count a past delivery or a recent exclusion only once, even if several records match.
        SELECT COUNT(*) FROM pending_exclusions x JOIN counts e ON e.id = x.id WHERE e.n > 0
    ) ELSE totals.n END AS remaining,
    NOW() AS as_of
FROM c CROSS JOIN totals CROSS JOIN campLists cl
LEFT JOIN counts per ON per.list_id = cl.list_id
ORDER BY cl.name, cl.list_id;

-- name: axm-preflight-empty-attribs
-- AXM (LST-127). Of the people campaign $1 will send to, how many have nothing in each of the
-- attribute paths $4 to $13 (each a path of keys, NULL when not used), and in any of them.
-- The people are those the window counts as "will send", by the rule of axm-preflight-audience
-- (keep the two the same) written for speed. A person with an eligible membership of a regular
-- list (not blocklisted) or a member of a dynamic list (not for opt-in campaigns), with $3 (resume)
-- after the checkpoint $2 and without a send record or a recent exclusion, else all less the
-- recent exclusions. A follow-up's people that a check would hold now (list $14, 0 when none, $15
-- individual tracking) are left out as the window leaves them out. total is how many were counted,
-- which the caller compares with the window's count. Empty is what axm_filter_match calls empty
-- (missing, null, []) and a text of blanks only, read at any depth (axm_filter_match reads
-- top-level keys only). Each value is read once as text with #>> (NULL when missing or null, '' for
-- a text of blanks after BTRIM, '[]' for an empty array, told apart from the text "[]" by its type
-- only then): three times faster than reading it as JSONB and comparing (LST-127 review, 1.9 s ->
-- 0.65 s for 10 paths at 400,000 people with values). Each person is read once, the lists through
-- hashed lookups (a join per person and a subquery per path took 30 seconds at 400,000 people).
WITH c AS (
    SELECT id, type FROM campaigns WHERE id = $1
),
campLists AS (
    SELECT cl.list_id, l.optin,
        COALESCE(l.axm_filter IS NOT NULL, false) AS is_dynamic, l.id IS NOT NULL AS live
    FROM c JOIN campaign_lists cl ON cl.campaign_id = c.id
    LEFT JOIN lists l ON l.id = cl.list_id
),
people AS MATERIALIZED (
    SELECT s.id, s.attribs FROM subscribers s
    WHERE (s.status != 'blocklisted' AND s.id IN (
            SELECT sl.subscriber_id FROM c, campLists cl
            JOIN subscriber_lists sl ON sl.list_id = cl.list_id
            WHERE cl.live AND NOT cl.is_dynamic AND CASE
                WHEN c.type = 'optin' THEN sl.status = 'unconfirmed' AND cl.optin = 'double'
                WHEN cl.optin = 'double' THEN sl.status = 'confirmed'
                ELSE sl.status != 'unsubscribed'
            END))
        OR s.id IN (
            SELECT m.subscriber_id FROM c, campLists cl
            CROSS JOIN LATERAL axm_dynamic_list_members(cl.list_id) m
            WHERE cl.live AND cl.is_dynamic AND c.type != 'optin')
),
recent_rule AS MATERIALIZED (
    SELECT axm_recent_rule_on($1) AS enabled
),
held AS (
    SELECT h.subscriber_id AS id
    FROM recent_rule CROSS JOIN axm_campaign_recent_holds h
    WHERE recent_rule.enabled AND h.campaign_id = $1
),
fresh AS (
    SELECT r.subscriber_id AS id
    FROM recent_rule
    CROSS JOIN LATERAL axm_recent_received($1, ARRAY(
        SELECT id FROM people WHERE NOT $3::BOOLEAN OR id > $2
    )) r
    WHERE recent_rule.enabled
        AND NOT EXISTS (SELECT 1 FROM held h WHERE h.id = r.subscriber_id)
),
recent_out AS (
    SELECT id FROM fresh
    UNION
    SELECT id FROM held
),
pending_exclusions AS (
    SELECT subscriber_id AS id FROM axm_campaign_sends WHERE campaign_id = $1 AND subscriber_id > $2
    UNION
    SELECT subscriber_id FROM axm_campaign_followup_claims WHERE campaign_id = $1 AND subscriber_id > $2 AND sent
    UNION
    SELECT id FROM recent_out WHERE id > $2
),
followup_held AS (
    SELECT j.subscriber_id AS id FROM axm_followup_judge($1, NULL, $15::BOOLEAN) j
    WHERE $14::INT > 0 AND j.reason NOT IN (0, 1)
        AND CASE WHEN j.optin = 'double' THEN j.sub_status = 'confirmed' ELSE j.sub_status != 'unsubscribed' END
),
recips AS (
    SELECT p.id, p.attribs FROM people p
    WHERE $3::BOOLEAN AND p.id > $2 AND p.id NOT IN (SELECT id FROM pending_exclusions)
    UNION ALL
    SELECT p.id, p.attribs FROM people p
    WHERE NOT $3::BOOLEAN AND p.id NOT IN (SELECT id FROM recent_out)
),
flags AS (
    SELECT x.* FROM recips p
    CROSS JOIN LATERAL (SELECT
        p.attribs #>> $4::TEXT[] AS t1,
        p.attribs #>> $5::TEXT[] AS t2,
        p.attribs #>> $6::TEXT[] AS t3,
        p.attribs #>> $7::TEXT[] AS t4,
        p.attribs #>> $8::TEXT[] AS t5,
        p.attribs #>> $9::TEXT[] AS t6,
        p.attribs #>> $10::TEXT[] AS t7,
        p.attribs #>> $11::TEXT[] AS t8,
        p.attribs #>> $12::TEXT[] AS t9,
        p.attribs #>> $13::TEXT[] AS t10 OFFSET 0) v
    CROSS JOIN LATERAL (SELECT
        $4::TEXT[] IS NOT NULL AND (v.t1 IS NULL OR BTRIM(v.t1, E' \t\r\n') = ''
            OR (v.t1 = '[]' AND JSONB_TYPEOF(p.attribs #> $4::TEXT[]) = 'array')) AS e1,
        $5::TEXT[] IS NOT NULL AND (v.t2 IS NULL OR BTRIM(v.t2, E' \t\r\n') = ''
            OR (v.t2 = '[]' AND JSONB_TYPEOF(p.attribs #> $5::TEXT[]) = 'array')) AS e2,
        $6::TEXT[] IS NOT NULL AND (v.t3 IS NULL OR BTRIM(v.t3, E' \t\r\n') = ''
            OR (v.t3 = '[]' AND JSONB_TYPEOF(p.attribs #> $6::TEXT[]) = 'array')) AS e3,
        $7::TEXT[] IS NOT NULL AND (v.t4 IS NULL OR BTRIM(v.t4, E' \t\r\n') = ''
            OR (v.t4 = '[]' AND JSONB_TYPEOF(p.attribs #> $7::TEXT[]) = 'array')) AS e4,
        $8::TEXT[] IS NOT NULL AND (v.t5 IS NULL OR BTRIM(v.t5, E' \t\r\n') = ''
            OR (v.t5 = '[]' AND JSONB_TYPEOF(p.attribs #> $8::TEXT[]) = 'array')) AS e5,
        $9::TEXT[] IS NOT NULL AND (v.t6 IS NULL OR BTRIM(v.t6, E' \t\r\n') = ''
            OR (v.t6 = '[]' AND JSONB_TYPEOF(p.attribs #> $9::TEXT[]) = 'array')) AS e6,
        $10::TEXT[] IS NOT NULL AND (v.t7 IS NULL OR BTRIM(v.t7, E' \t\r\n') = ''
            OR (v.t7 = '[]' AND JSONB_TYPEOF(p.attribs #> $10::TEXT[]) = 'array')) AS e7,
        $11::TEXT[] IS NOT NULL AND (v.t8 IS NULL OR BTRIM(v.t8, E' \t\r\n') = ''
            OR (v.t8 = '[]' AND JSONB_TYPEOF(p.attribs #> $11::TEXT[]) = 'array')) AS e8,
        $12::TEXT[] IS NOT NULL AND (v.t9 IS NULL OR BTRIM(v.t9, E' \t\r\n') = ''
            OR (v.t9 = '[]' AND JSONB_TYPEOF(p.attribs #> $12::TEXT[]) = 'array')) AS e9,
        $13::TEXT[] IS NOT NULL AND (v.t10 IS NULL OR BTRIM(v.t10, E' \t\r\n') = ''
            OR (v.t10 = '[]' AND JSONB_TYPEOF(p.attribs #> $13::TEXT[]) = 'array')) AS e10 OFFSET 0) x
    WHERE p.id NOT IN (SELECT id FROM followup_held)
)
SELECT COUNT(*) AS total,
    COUNT(*) FILTER (WHERE e1 OR e2 OR e3 OR e4 OR e5 OR e6 OR e7 OR e8 OR e9 OR e10) AS any_empty,
    ARRAY[COUNT(*) FILTER (WHERE e1), COUNT(*) FILTER (WHERE e2), COUNT(*) FILTER (WHERE e3), COUNT(*) FILTER (WHERE e4), COUNT(*) FILTER (WHERE e5), COUNT(*) FILTER (WHERE e6), COUNT(*) FILTER (WHERE e7), COUNT(*) FILTER (WHERE e8), COUNT(*) FILTER (WHERE e9), COUNT(*) FILTER (WHERE e10)] AS per_key
FROM flags;

-- name: axm-send-quota-usage
-- AXM (LST-127). How many campaign mails the send ledger holds in the 24 hours before $1 (the
-- moving window SES counts in). Both senders (listmonk and Cairn) write the ledger. Test sends,
-- transactional and system mails are not in it.
SELECT COUNT(*) FROM axm_campaign_sends WHERE sent_at > $1::TIMESTAMPTZ - INTERVAL '24 hours' AND sent_at <= $1::TIMESTAMPTZ;

-- name: axm-send-quota-others
-- AXM (LST-127). The other campaigns that are being sent now, campaign $1 left out, as counts only.
-- running and running_left are the ones listmonk sends and what they have left (to_send less sent).
-- cairn are the ones the Cairn sender holds (paused with the tag $2, started), which do not fill
-- to_send while they send; their ids go to axm-send-quota-left. scheduled are the campaigns
-- scheduled in listmonk within 24 hours either side of $3, also as ids for axm-send-quota-left.
SELECT
    (SELECT COUNT(*) FROM campaigns WHERE id <> $1 AND status = 'running') AS running,
    (SELECT COALESCE(SUM(GREATEST(to_send - sent, 0)), 0) FROM campaigns WHERE id <> $1 AND status = 'running') AS running_left,
    ARRAY(SELECT id FROM campaigns WHERE id <> $1 AND status = 'paused' AND started_at IS NOT NULL
        AND $2::TEXT = ANY(tags) ORDER BY id) AS cairn,
    ARRAY(SELECT id FROM campaigns WHERE id <> $1 AND status = 'scheduled' AND send_at IS NOT NULL
        AND send_at > $3::TIMESTAMPTZ - INTERVAL '24 hours' AND send_at < $3::TIMESTAMPTZ + INTERVAL '24 hours'
        AND NOT ($2::TEXT = ANY(COALESCE(tags, '{}'))) ORDER BY id) AS scheduled;

-- name: axm-send-quota-left
-- AXM (LST-127). How many people the campaigns $1 still have to send to, all together: for each
-- campaign the people it would reach by the sender's rule (as axm-preflight-audience, opt-in
-- campaigns only the unconfirmed of double opt-in lists, dynamic lists for regular campaigns),
-- each once, less those with a send record of that campaign. Exclusions by the recent-send rule
-- and follow-up holds are not taken off (a little more than will go). One pass over the
-- subscribers per campaign with hashed lookups (about 0.4 seconds per 400,000 people).
SELECT COALESCE(SUM(x.n), 0) FROM campaigns c
CROSS JOIN LATERAL (
    SELECT COUNT(*) AS n FROM subscribers s
    WHERE ((s.status != 'blocklisted' AND s.id IN (
            SELECT sl.subscriber_id FROM campaign_lists cl
            JOIN lists l ON l.id = cl.list_id AND l.axm_filter IS NULL
            JOIN subscriber_lists sl ON sl.list_id = l.id
            WHERE cl.campaign_id = c.id AND CASE
                WHEN c.type = 'optin' THEN sl.status = 'unconfirmed' AND l.optin = 'double'
                WHEN l.optin = 'double' THEN sl.status = 'confirmed'
                ELSE sl.status != 'unsubscribed'
            END))
        OR s.id IN (
            SELECT m.subscriber_id FROM campaign_lists cl
            JOIN lists l ON l.id = cl.list_id AND l.axm_filter IS NOT NULL
            CROSS JOIN LATERAL axm_dynamic_list_members(l.id) m
            WHERE cl.campaign_id = c.id AND c.type != 'optin'))
        AND s.id NOT IN (SELECT x.subscriber_id FROM axm_campaign_sends x WHERE x.campaign_id = c.id)
) x
WHERE c.id = ANY($1::INT[]);
-- name: axm-preflight-has-recipient
-- For a regular campaign during a scheduled save, only ask if the edited lists
-- include anyone it can still send to. $2 is its checkpoint, $3 its active
-- follow-up list (0 otherwise), and $4 is individual tracking.
-- Use the same eligibility and exclusions as the remaining count above and
-- axm-followup-pending. Duplicates across lists do not change EXISTS.
WITH live_lists AS MATERIALIZED (
    SELECT l.id, l.optin, l.axm_filter IS NOT NULL AS dynamic
    FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id
    WHERE cl.campaign_id = $1
),
candidates AS (
    SELECT l.id AS list_id, s.id AS subscriber_id
    FROM live_lists l
    JOIN subscriber_lists sl ON sl.list_id = l.id AND sl.subscriber_id > $2
    JOIN subscribers s ON s.id = sl.subscriber_id
    WHERE NOT l.dynamic AND s.status != 'blocklisted'
        AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed' ELSE sl.status != 'unsubscribed' END
    UNION ALL
    SELECT l.id, m.subscriber_id
    FROM (SELECT id FROM live_lists WHERE dynamic) l
    CROSS JOIN LATERAL axm_dynamic_list_members(l.id, $2) m
),
followup_held AS MATERIALIZED (
    SELECT j.subscriber_id FROM axm_followup_judge($1, NULL, $4) j
    WHERE $3::INT > 0 AND j.reason NOT IN (0, 1)
),
pending AS NOT MATERIALIZED (
    SELECT e.subscriber_id FROM candidates e
    WHERE NOT EXISTS (SELECT 1 FROM axm_campaign_sends s WHERE s.campaign_id = $1 AND s.subscriber_id = e.subscriber_id)
      AND NOT EXISTS (SELECT 1 FROM axm_campaign_followup_claims k
          WHERE k.campaign_id = $1 AND k.subscriber_id = e.subscriber_id AND k.sent)
      AND (e.list_id <> $3 OR NOT EXISTS (SELECT 1 FROM followup_held h WHERE h.subscriber_id = e.subscriber_id))
),
recent_candidates AS MATERIALIZED (
    SELECT DISTINCT p.subscriber_id FROM pending p
    WHERE NOT EXISTS (
        SELECT 1 FROM axm_campaign_recent_holds h
        WHERE h.campaign_id = $1 AND h.subscriber_id = p.subscriber_id
    )
)
SELECT EXISTS (SELECT 1 FROM live_lists) AS has_lists,
    CASE WHEN axm_recent_rule_on($1) THEN EXISTS (
        -- Check the saved rule against the edited lists inside the save transaction.
        -- Send the candidate IDs together so the rule scopes its campaigns once.
        SELECT 1 FROM recent_candidates e
        WHERE NOT EXISTS (
            SELECT 1 FROM axm_recent_received($1, ARRAY(SELECT subscriber_id FROM recent_candidates)) r
            WHERE r.subscriber_id = e.subscriber_id
        )
    ) ELSE EXISTS (SELECT 1 FROM pending) END AS has_recipients;

-- name: axm-preflight-sample
-- Up to $2 of the people campaign $1 would reach, the lowest IDs first, by the same rule as
-- axm-preflight-audience (keep the two the same). The pre-send check renders the mail for them.
-- With $4 (resume) true, only those still to be sent: after the checkpoint $3 and without a send
-- record or a sent follow-up decision, as in the remaining count of axm-preflight-audience.
-- Leave out the people excluded by the recent-send rule in both modes.
WITH c AS (
    SELECT id, type FROM campaigns WHERE id = $1
),
campLists AS (
    SELECT cl.list_id, COALESCE(l.optin::TEXT, '') AS optin,
        COALESCE(l.axm_filter IS NOT NULL, false) AS is_dynamic, l.id IS NOT NULL AS live
    FROM c JOIN campaign_lists cl ON cl.campaign_id = c.id
    LEFT JOIN lists l ON l.id = cl.list_id
),
memb AS (
    SELECT s.id, s.status = 'blocklisted' AS blocked, sl.status AS sub_status, cl.optin
    FROM campLists cl
    JOIN subscriber_lists sl ON sl.list_id = cl.list_id
    JOIN subscribers s ON s.id = sl.subscriber_id
    WHERE cl.live AND NOT cl.is_dynamic
),
eligible AS (
    SELECT m.id FROM c, memb m
    WHERE NOT m.blocked
        AND CASE
            WHEN c.type = 'optin' THEN m.sub_status = 'unconfirmed' AND m.optin = 'double'
            WHEN m.optin = 'double' THEN m.sub_status = 'confirmed'
            ELSE m.sub_status != 'unsubscribed'
        END
    UNION
    SELECT m.subscriber_id FROM c, campLists cl
    CROSS JOIN LATERAL axm_dynamic_list_members(cl.list_id) m
    WHERE cl.live AND cl.is_dynamic AND c.type != 'optin'
)
SELECT s.* FROM subscribers s WHERE s.id IN (SELECT id FROM eligible)
    AND (NOT $4::BOOLEAN OR (s.id > $3
        AND NOT EXISTS (SELECT 1 FROM axm_campaign_sends x WHERE x.campaign_id = $1 AND x.subscriber_id = s.id)
        AND NOT EXISTS (SELECT 1 FROM axm_campaign_followup_claims k WHERE k.campaign_id = $1 AND k.subscriber_id = s.id AND k.sent)))
    AND NOT EXISTS (SELECT 1 FROM axm_recent_received($1, ARRAY[s.id]))
    AND NOT EXISTS (
        SELECT 1 FROM axm_campaign_recent_holds h
        WHERE h.campaign_id = $1 AND h.subscriber_id = s.id
            AND axm_recent_rule_on($1))
ORDER BY s.id LIMIT $2;

-- name: axm-preflight-listed-recipient
-- The least a regular campaign needs to be started or scheduled (LST-71): a list that still
-- exists and someone on it that the sender could send to. It reads no send ledger, so a draft
-- that was never sent can still be started when the ledger cannot be read. It is only a
-- necessary condition: exclusions, checkpoints and follow-up holds are judged by
-- axm-preflight-audience / axm-preflight-has-recipient where they apply. Eligibility as above.
WITH live_lists AS MATERIALIZED (
    SELECT l.id, l.optin, l.axm_filter IS NOT NULL AS dynamic
    FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id
    WHERE cl.campaign_id = $1
)
SELECT EXISTS (SELECT 1 FROM live_lists) AS has_lists,
    EXISTS (
        SELECT 1 FROM live_lists l
        JOIN subscriber_lists sl ON sl.list_id = l.id
        JOIN subscribers s ON s.id = sl.subscriber_id
        WHERE NOT l.dynamic AND s.status != 'blocklisted'
            AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed' ELSE sl.status != 'unsubscribed' END
        UNION ALL
        SELECT 1 FROM (SELECT id FROM live_lists WHERE dynamic) l
        CROSS JOIN LATERAL axm_dynamic_list_members(l.id, 0) m
    ) AS has_recipients;

-- name: axm-revert-empty-scheduled
-- A regular campaign that is scheduled and due, and that the sender did not start because
-- nobody is on its lists (next-campaigns leaves such a campaign as it is), is taken back out of
-- the schedule (LST-71). Left scheduled it would go later to whoever subscribed, without a new
-- schedule, and look scheduled forever. $1 are the campaigns the sender just found due.
-- A campaign that never started becomes a draft. One that started before (paused, then resumed
-- with a send time) becomes paused again, and only when none of its lists is left: what it
-- still owes is counted by the sender's ledger rules, which this does not repeat.
-- Follow-ups are ended by axm-followup-finish-empty, and a dynamic list is counted (zero) by the
-- sender, which finishes the campaign. A row that changed or is locked meanwhile is left alone.
WITH due AS MATERIALIZED (
    SELECT c.id FROM campaigns c
    WHERE c.id = ANY($1::INT[]) AND c.status = 'scheduled' AND c.type = 'regular' AND NOW() >= c.send_at
        AND NOT EXISTS (SELECT 1 FROM axm_campaign_followups f WHERE f.campaign_id = c.id)
        AND NOT EXISTS (SELECT 1 FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id
            WHERE cl.campaign_id = c.id AND l.axm_filter IS NOT NULL)
        AND (c.started_at IS NULL OR NOT EXISTS (SELECT 1 FROM campaign_lists cl WHERE cl.campaign_id = c.id AND cl.list_id IS NOT NULL))
        AND NOT EXISTS (SELECT 1 FROM axm_campaign_recent_holds h WHERE h.campaign_id = c.id)
        AND NOT EXISTS (
            SELECT 1 FROM campaign_lists cl
            JOIN lists l ON l.id = cl.list_id
            JOIN subscriber_lists sl ON sl.list_id = l.id
            JOIN subscribers s ON s.id = sl.subscriber_id
            WHERE cl.campaign_id = c.id AND s.status != 'blocklisted'
                AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed' ELSE sl.status != 'unsubscribed' END)
    FOR NO KEY UPDATE OF c SKIP LOCKED
)
UPDATE campaigns c SET status = (CASE WHEN c.started_at IS NULL THEN 'draft' ELSE 'paused' END)::campaign_status,
    updated_at = NOW()
FROM due WHERE c.id = due.id
RETURNING c.id, c.name, c.status::TEXT AS status;

-- name: axm-scheduled-by-template
-- The scheduled regular campaigns that go out with template $1: the ones that use it, and, when
-- it is the default template, the ones with no template left (the sender uses the default then).
SELECT c.id, c.name FROM campaigns c
WHERE c.status = 'scheduled' AND c.type = 'regular'
    AND (c.template_id = $1 OR (
        (c.template_id IS NULL OR NOT EXISTS (SELECT 1 FROM templates t WHERE t.id = c.template_id))
        AND EXISTS (SELECT 1 FROM templates d WHERE d.id = $1 AND d.is_default)))
ORDER BY c.send_at, c.id;

-- name: axm-scheduled-senders
-- The scheduled campaigns and the sender each has, to read against a changed From list.
SELECT id, name, from_email FROM campaigns WHERE status = 'scheduled' ORDER BY send_at, id;

-- name: axm-last-size-block
-- AXM (LST-126): the last time the sender stopped campaign $1 (UUID $2) for the size of its mail,
-- while that is the last status event of the campaign in the audit log: a start, resume, schedule,
-- pause or cancel after it makes it the past, and nothing is returned. An edit does not.
SELECT l.created_at, l.detail FROM axm_audit_log l
WHERE l.target_type = 'campaign' AND l.target_id = $1 AND l.user_type = 'system'
    AND l.detail->>'reason' = 'message_size_exceeded' AND l.detail->>'uuid' = $2::TEXT
    AND NOT EXISTS (
        SELECT 1 FROM axm_audit_log n
        WHERE n.target_type = 'campaign' AND n.target_id = $1 AND n.id > l.id
            AND n.action IN ('campaign.start', 'campaign.schedule', 'campaign.pause', 'campaign.cancel', 'campaign.unschedule')
    )
ORDER BY l.id DESC LIMIT 1;
