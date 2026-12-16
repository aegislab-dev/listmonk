package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/labstack/echo/v4"
)

// AXM (LST-126): the size check of a campaign's mail is made before the campaign is locked (it
// reads the files and renders the mail), and its verdict is applied under the lock, to the
// version it was made for.

// SizeVersion is what a size check of a campaign read: the campaign's updated_at and the template
// it is sent with ("<id>@<updated_at>", the default template when it has none).
type SizeVersion struct {
	Campaign string `db:"campaign"`
	Template string `db:"template"`
}

// SizeCheck is the verdict of a size check made before the lock. Err is the refusal (400) when
// the mail is over the limit, nil when it is not. Version is what the check read: under the lock
// a campaign (only for a status change; a save writes the campaign) or a template that is not the
// one that was checked is refused as changed (409).
type SizeCheck struct {
	Version SizeVersion
	Err     error
	// Unchecked: the size could not be checked (a file that cannot be read); Err is the refusal,
	// whatever the version under the lock.
	Unchecked bool

	// For a save: the files (media IDs, sorted) and the tags the check counted. A save that leaves
	// out "media" or "tags" keeps the stored ones, which another save may have changed after the
	// check read them. Under the lock, after the save is written, they are read again; when they are
	// not the ones counted, Recheck checks the mail again with them (nil: refused as changed).
	Media   []int64
	Tags    []string
	Recheck func(media []int64, tags []string) error
}

const sizeVersionSQL = `SELECT c.updated_at::TEXT AS campaign,
	COALESCE((SELECT t.id::TEXT || '@' || t.updated_at::TEXT FROM templates t
		WHERE t.id = COALESCE((SELECT id FROM templates WHERE id = c.template_id),
			(SELECT id FROM templates WHERE is_default = true LIMIT 1))), '') AS template
	FROM campaigns c WHERE c.id = $1`

// GetSizeVersion reads the version a size check of campaign id is made for.
func (c *Core) GetSizeVersion(id int) (SizeVersion, error) {
	var v SizeVersion
	err := c.db.Get(&v, sizeVersionSQL, id)
	return v, err
}

// TemplateSizeVersion is the template part of SizeVersion for template tplID (the default one
// for 0), for a save that sets it.
func (c *Core) TemplateSizeVersion(tplID int) (string, error) {
	var v string
	err := c.db.Get(&v, `SELECT COALESCE((SELECT t.id::TEXT || '@' || t.updated_at::TEXT FROM templates t
		WHERE t.id = COALESCE((SELECT id FROM templates WHERE id = $1),
			(SELECT id FROM templates WHERE is_default = true LIMIT 1))), '')`, tplID)
	return v, err
}

// confirmSize applies a size check under the campaign's lock, in tx. campaign: compare the
// campaign's version too (a status change; a save has just written the campaign).
func (c *Core) confirmSize(ctx context.Context, tx *sqlx.Tx, id int, sc *SizeCheck, campaign bool) error {
	if sc == nil {
		return nil
	}
	if sc.Unchecked {
		return sc.Err
	}
	var v SizeVersion
	if err := tx.GetContext(ctx, &v, sizeVersionSQL, id); err != nil {
		return err
	}
	if v.Template != sc.Version.Template || (campaign && v.Campaign != sc.Version.Campaign) {
		return echo.NewHTTPError(http.StatusConflict, c.i18n.T("campaigns.sendConfirm.changed"))
	}
	if campaign {
		return sc.Err
	}
	// A save: the files and the tags as written now, under the lock.
	// Read as the sender reads them (next-campaigns, axm-campaign-for-send-check): no file and no
	// tag are nil (NULL), not empty, and a template may tell the two apart.
	var saved struct {
		Media pq.Int64Array  `db:"media"`
		Tags  pq.StringArray `db:"tags"`
	}
	if err := tx.GetContext(ctx, &saved, `SELECT
		(SELECT ARRAY_AGG(media_id ORDER BY media_id) FROM campaign_media WHERE campaign_id = $1 AND media_id IS NOT NULL) AS media,
		tags FROM campaigns WHERE id = $1`, id); err != nil {
		return err
	}
	if sameNil(saved.Media, sc.Media) && slices.Equal([]int64(saved.Media), sortedMedia(sc.Media)) &&
		sameNil(saved.Tags, sc.Tags) && slices.Equal([]string(saved.Tags), []string(sc.Tags)) {
		return sc.Err
	}
	if sc.Recheck == nil {
		return echo.NewHTTPError(http.StatusConflict, c.i18n.T("campaigns.sendConfirm.changed"))
	}
	return sc.Recheck(saved.Media, saved.Tags)
}

func sortedMedia(ids []int64) []int64 {
	if ids == nil {
		return nil
	}
	out := append([]int64{}, ids...)
	slices.Sort(out)
	return out
}

// sameNil tells whether a and b are both nil or both not nil.
func sameNil[S ~[]E, T ~[]F, E, F any](a S, b T) bool { return (a == nil) == (b == nil) }

// SavedMediaIDs is the files a save that sets mediaIDs stores (update-campaign): each once, only
// those that exist. A size check of the save counts these.
// None is nil, as the sender reads a campaign with no file (ARRAY_AGG of no row is NULL).
func (c *Core) SavedMediaIDs(mediaIDs []int) (pq.Int64Array, error) {
	var out pq.Int64Array
	if err := c.db.Select(&out, `SELECT id FROM media WHERE id = ANY($1::INT[]) ORDER BY id`, pq.Array(mediaIDs)); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// SavedTags is the tags a save that sets tags stores. None is nil: the column is stored NULL and the
// sender reads nil.
func SavedTags(tags []string) []string {
	out := normalizeTags(tags)
	if len(out) == 0 {
		return nil
	}
	return out
}

type sizeCheckKey struct{}

// WithSizeCheck gives a save of a scheduled campaign that keeps its schedule (UpdateScheduled...)
// the size check of what it saves.
func WithSizeCheck(ctx context.Context, sc *SizeCheck) context.Context {
	return context.WithValue(ctx, sizeCheckKey{}, sc)
}

func sizeCheckFrom(ctx context.Context) *SizeCheck {
	sc, _ := ctx.Value(sizeCheckKey{}).(*SizeCheck)
	return sc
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
