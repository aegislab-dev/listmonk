-- AXM (LST-127). The people a campaign's send passed over without a mail (its body could not be
-- rendered for them, or the messenger refused it), as the sender records them in the audit log.
-- Each row is what one run of the campaign confirmed since its last row (detail.run names the run,
-- detail.final marks the run's last row). See internal/manager/axm_send_skips.go.

-- name: axm-record-send-skips
-- A system row ($9, campaign.send_skips) for campaign $1 (named $2 as the audit log keeps it), $3 people in all, the run $4,
-- whether it is the run's last row $5, the render and send counts $6, $7 and the reasons $8 (kind,
-- part, line, function, reply code, never a value of a subscriber). Nothing for a campaign that no
-- longer exists.
INSERT INTO axm_audit_log (user_id, username, user_name, user_type, action, target_type, target_id, target_name, count, detail)
SELECT NULL, 'system', 'system', 'system', $9::TEXT, 'campaign', c.id, $2, $3,
    JSONB_BUILD_OBJECT('uuid', c.uuid::TEXT, 'run', $4::TEXT, 'final', $5::BOOLEAN,
        'render', $6::INT, 'send', $7::INT, 'reasons', $8::JSONB)
FROM campaigns c WHERE c.id = $1;

-- name: axm-send-skips
-- All the rows of campaign $1 (UUID $2, so that a campaign made again with the same ID does not
-- read another's) summed. A campaign is sent once (it cannot start again once finished or
-- cancelled), so every run counts. runs lists the runs that wrote a row and whether each ended with its
-- last row, the latest first.
WITH r AS (
    SELECT l.id, l.created_at, l.detail FROM axm_audit_log l
    WHERE l.target_type = 'campaign' AND l.target_id = $1 AND l.action = 'campaign.send_skips'
        AND l.user_type = 'system' AND l.detail->>'uuid' = $2::TEXT
)
SELECT COALESCE(SUM((r.detail->>'render')::INT), 0) AS render,
    COALESCE(SUM((r.detail->>'send')::INT), 0) AS send,
    MAX(r.created_at) AS last_at,
    COALESCE((SELECT JSONB_AGG(x.reason) FROM r r2 CROSS JOIN JSONB_ARRAY_ELEMENTS(r2.detail->'reasons') x(reason)), '[]'::JSONB) AS reasons,
    COALESCE((SELECT JSONB_AGG(JSONB_BUILD_OBJECT('run', g.run, 'closed', g.closed) ORDER BY g.last_id DESC)
        FROM (SELECT r3.detail->>'run' AS run, BOOL_OR((r3.detail->>'final')::BOOLEAN) AS closed, MAX(r3.id) AS last_id
            FROM r r3 GROUP BY 1) g), '[]'::JSONB) AS runs
FROM r;
