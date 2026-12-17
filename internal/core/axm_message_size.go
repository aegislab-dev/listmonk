package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
)

// AXM (LST-126): the size of a campaign's mail decides whether it may be sent. It is judged on one
// state of the campaign only: the one a change leaves, read under the campaign's lock in the
// change's transaction, after the change was written, the way the sender reads it (its query, its
// recorded SES tenant). A save that keeps a schedule, a start, a resume and a schedule are judged
// so; what a request said is never measured for the verdict. Over the limit (or a mail that cannot
// be measured) the change is refused and nothing of it is kept. The sender judges again, with the
// same calculation, when it picks the campaign up.

// SizeJudge judges the mail of camp, a campaign as a change leaves it, read in tx under its lock:
// nil lets the change through, an error (400) refuses it.
type SizeJudge func(tx *sqlx.Tx, camp models.Campaign) error

// SetSizeJudge sets the judge of the size of the mail (nil: nothing is judged, as without a sender).
func (c *Core) SetSizeJudge(j SizeJudge) { c.sizeJudge = j }

// judgeSending judges campaign id as the change in tx left it, when it is left to be sent
// (scheduled or running): the campaign is read in tx as the sender reads it.
func (c *Core) judgeSending(ctx context.Context, tx *sqlx.Tx, id int) error {
	if c.sizeJudge == nil {
		return nil
	}
	// Unsafe as the prepared queries (the sender's query has columns the model does not keep; a
	// statement taken into a transaction does not keep that).
	var camp models.Campaign
	if err := tx.StmtxContext(ctx, c.q.AxmCampaignForSendCheck).Unsafe().GetContext(ctx, &camp, id, 0); err != nil {
		return err
	}
	if camp.Status != models.CampaignStatusScheduled && camp.Status != models.CampaignStatusRunning {
		return nil
	}
	var tenants []struct {
		CampaignID int    `db:"campaign_id"`
		Tenant     string `db:"tenant"`
	}
	if err := tx.StmtxContext(ctx, c.q.AxmNextSESTenants).Unsafe().SelectContext(ctx, &tenants, pq.Array([]int{id})); err != nil {
		return err
	}
	for _, t := range tenants {
		camp.AxmSESTenant = t.Tenant
	}
	return c.sizeJudge(tx, camp)
}

// SendFields are the tags and the files of a campaign as a save stores them and the sender reads
// them back: the tags normalized, the files each once, sorted, only those that exist. None is nil
// (stored NULL; the sender reads nil, and a template can tell nil from an empty list).
type SendFields struct {
	Tags  pq.StringArray
	Media pq.Int64Array
}

// NormalizeSendFields is the one normalization of the tags and the files a request gives (LST-126):
// a save writes what it gives, and the editor's size estimate counts it. q reads the media (the
// save's transaction; nil: the database).
func (c *Core) NormalizeSendFields(ctx context.Context, q sqlx.QueryerContext, tags []string, mediaIDs []int) (SendFields, error) {
	if q == nil {
		q = c.db
	}
	out := SendFields{Tags: sendTags(tags)}
	if len(mediaIDs) == 0 {
		return out, nil
	}
	if err := sqlx.SelectContext(ctx, q, &out.Media, `SELECT id FROM media WHERE id = ANY($1::INT[]) ORDER BY id`, pq.Array(mediaIDs)); err != nil {
		return SendFields{}, err
	}
	if len(out.Media) == 0 {
		out.Media = nil
	}
	return out, nil
}

// sendTags is the tags as a save stores them (none: nil, stored NULL).
func sendTags(tags []string) pq.StringArray {
	out := normalizeTags(tags)
	if len(out) == 0 {
		return nil
	}
	return out
}

// mediaArg is the media argument of update-campaign for a save that gives the files ids (nil: it
// does not, and the stored ones stay): the normalized files, and an empty list for none.
func mediaArg(f SendFields, given bool) []int {
	if !given {
		return nil
	}
	out := make([]int, 0, len(f.Media))
	for _, m := range f.Media {
		out = append(out, int(m))
	}
	return out
}

// SizeBlock is the last time the sender stopped a campaign for the size of its mail.
type SizeBlock struct {
	BlockedAt time.Time
	Phase     string
	Estimated int64
	Limit     int64
}

// LastSizeBlock is the last time the sender stopped campaign id (with uuid) for the size of its
// mail, while nothing started, scheduled, paused or cancelled it since. nil when there is none
// (or it was purged with the audit log, after AuditRetentionMonths).
func (c *Core) LastSizeBlock(id int, uuid string) (*SizeBlock, error) {
	var row struct {
		CreatedAt time.Time       `db:"created_at"`
		Detail    json.RawMessage `db:"detail"`
	}
	if err := c.q.AxmLastSizeBlock.Get(&row, id, uuid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	var d struct {
		Phase     string    `json:"phase"`
		BlockedAt time.Time `json:"blocked_at"`
		Estimated int64     `json:"estimated_bytes"`
		Limit     int64     `json:"limit_bytes"`
	}
	if err := json.Unmarshal(row.Detail, &d); err != nil {
		return nil, err
	}
	if d.BlockedAt.IsZero() {
		d.BlockedAt = row.CreatedAt
	}
	return &SizeBlock{BlockedAt: d.BlockedAt, Phase: d.Phase, Estimated: d.Estimated, Limit: d.Limit}, nil
}
