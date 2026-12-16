-- name: axm-record-campaign-sends
-- Records a batch of delivered campaign messages. $3 holds, per message, how many
-- milliseconds ago it was handed to the messenger when this statement runs, so sent_at
-- is on the database clock like opened_at, clicked_at and every other timestamp here.
-- A message whose campaign or subscriber was deleted meanwhile is skipped rather than
-- failing the batch, and a repeated (campaign, subscriber) keeps its first record.
INSERT INTO axm_campaign_sends (campaign_id, subscriber_id, sent_at)
SELECT u.campaign_id, u.subscriber_id, NOW() - (u.age_ms * INTERVAL '1 millisecond')
FROM UNNEST($1::INT[], $2::INT[], $3::BIGINT[]) AS u(campaign_id, subscriber_id, age_ms)
JOIN campaigns c ON c.id = u.campaign_id
JOIN subscribers s ON s.id = u.subscriber_id
ON CONFLICT (campaign_id, subscriber_id) DO NOTHING;

-- name: axm-mark-send-opened
-- Marks a view on the send record of ($1 campaign UUID, $2 subscriber UUID). $3 is the
-- client class of this request (models.AgentKind*). Does nothing when the message has no
-- send record, e.g. it went out before records existed.
UPDATE axm_campaign_sends cs SET
    opened_at = COALESCE(cs.opened_at, NOW()),
    last_opened_at = NOW(),
    open_count = LEAST(COALESCE(cs.open_count, 0), 2147483646) + 1,
    open_kind = COALESCE(cs.open_kind, $3::SMALLINT),
    open_kinds = (COALESCE(cs.open_kinds, 0) | (1 << $3::INT))::SMALLINT
FROM campaigns c, subscribers s
WHERE c.uuid = $1::UUID AND s.uuid = $2::UUID
    AND cs.campaign_id = c.id AND cs.subscriber_id = s.id;

-- name: axm-mark-send-clicked
-- Same as axm-mark-send-opened, for a tracked link click.
UPDATE axm_campaign_sends cs SET
    clicked_at = COALESCE(cs.clicked_at, NOW()),
    last_clicked_at = NOW(),
    click_count = LEAST(COALESCE(cs.click_count, 0), 2147483646) + 1,
    click_kind = COALESCE(cs.click_kind, $3::SMALLINT),
    click_kinds = (COALESCE(cs.click_kinds, 0) | (1 << $3::INT))::SMALLINT
FROM campaigns c, subscribers s
WHERE c.uuid = $1::UUID AND s.uuid = $2::UUID
    AND cs.campaign_id = c.id AND cs.subscriber_id = s.id;

-- name: axm-get-campaign-sent-ids
-- The subscribers above ID $2 who were already sent campaign $1. A campaign that is
-- picked up again reads from its checkpoint and leaves these out, so that nobody
-- gets it twice (LST-20).
SELECT subscriber_id FROM axm_campaign_sends WHERE campaign_id = $1 AND subscriber_id > $2;

-- name: axm-sender-campaign-status
-- (LST-72) The sender's own status writes (auto-pause after errors, finish, cancel for an
-- unknown messenger), as update-campaign-status but only for a campaign that is still being
-- sent (running or scheduled). An operator who cancelled or paused the campaign while the pipe
-- wound down keeps that state: the pause after errors used to turn a cancelled campaign into a
-- paused one, which can be resumed, and a resume after the retention cleanup deleted records of
-- a cancelled campaign would send to the people it had already reached.
UPDATE campaigns SET status = $2::campaign_status, updated_at = NOW()
WHERE id = $1 AND status IN ('running', 'scheduled')
    -- AXM (LST-123): never into running or scheduled for a campaign that the Cairn sender sends.
    AND NOT ($2::TEXT IN ('running', 'scheduled') AND COALESCE('발송:cairn' = ANY(tags), FALSE));

-- name: axm-count-campaign-sends
SELECT COUNT(*) FROM axm_campaign_sends WHERE campaign_id = $1;

-- name: axm-delete-campaign-sends
-- Delete a batch. The ledger's delete trigger carries its count forward.
-- (LST-72) A record that the sender can still need is kept however old it is: one of a
-- campaign that has not ended (anything but finished or cancelled, which cannot start again)
-- for a subscriber above the campaign's checkpoint. A campaign that is picked up again reads
-- from its checkpoint and leaves out the people above it who already got the mail by these
-- records (axm-get-campaign-sent-ids). Deleted, they would get it a second time, and only a
-- per-campaign count would be left of who they were. Once the campaign ends, or its checkpoint
-- passes them, they are deleted like any other. The checkpoint only moves up and a finished or
-- cancelled campaign never runs again, so a status or checkpoint read while this statement
-- runs cannot make a kept record deletable too early.
WITH due AS MATERIALIZED (
    -- Lock the parent before its send records. Deleting a campaign takes the same
    -- locks in that order. Apply the limit to rows whose parent can be locked so a
    -- busy campaign does not use up the batch before other campaigns are reached.
    SELECT s.ctid, s.campaign_id
    FROM axm_campaign_sends s JOIN campaigns c ON c.id = s.campaign_id
    WHERE s.sent_at < $1
        AND (c.status IN ('finished', 'cancelled') OR s.subscriber_id <= c.last_subscriber_id)
    LIMIT $2
    FOR KEY SHARE OF c SKIP LOCKED
),
d AS (
    DELETE FROM axm_campaign_sends s USING due
    WHERE s.ctid = due.ctid AND s.campaign_id = due.campaign_id
    RETURNING 1
)
SELECT (SELECT COUNT(*) FROM due) AS selected, (SELECT COUNT(*) FROM d) AS deleted;
