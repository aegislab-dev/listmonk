package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gofrs/uuid/v5"
	"github.com/jmoiron/sqlx"
	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/internal/media"
	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
	null "gopkg.in/volatiletech/null.v6"
)

// store implements DataSource over the primary
// database.
type store struct {
	queries *models.Queries
	core    *core.Core
	media   media.Store

	// AXM (LST-20): the connection that holds the campaign sending lock.
	db       *sqlx.DB
	lockMut  sync.Mutex
	lockConn *sql.Conn
}

// campaignLockSQL takes the lock that lets one app instance send campaigns (AXM,
// LST-20). It is a session lock: it stays with the connection it was taken on and
// Postgres releases it when that connection ends, however the app went away. The key
// is per schema, so installs that share a database do not block each other.
const (
	campaignLockSQL     = `SELECT pg_try_advisory_lock(4282445, hashtext(current_schema()::TEXT))`
	campaignLockTimeout = 5 * time.Second

	// AXM (LST-65): cap the candidates read at once when recording recent exclusions.
	recentSendBatchLimit = 500

	// pgUndefinedTable is the Postgres error code for a relation that does not exist.
	pgUndefinedTable = "42P01"
)

type runningCamp struct {
	IsDynamic        bool   `db:"is_dynamic"`
	IsFollowup       bool   `db:"is_followup"`
	HasRecentRule    bool   `db:"has_recent_rule"`
	CampaignID       int    `db:"campaign_id"`
	CampaignType     string `db:"campaign_type"`
	LastSubscriberID int    `db:"last_subscriber_id"`
	MaxSubscriberID  int    `db:"max_subscriber_id"`
	ListID           int    `db:"list_id"`
}

func newManagerStore(q *models.Queries, c *core.Core, m media.Store, db *sqlx.DB) *store {
	return &store{
		queries: q,
		core:    c,
		media:   m,
		db:      db,
	}
}

// NextCampaigns retrieves active campaigns ready to be processed excluding
// campaigns that are also being processed. Progress saves own sent counts;
// discovery must not update them, as Select can fail after the SQL commits.
func (s *store) NextCampaigns(currentIDs []int64) ([]*models.Campaign, error) {
	return s.NextCampaignsChecked(currentIDs, nil)
}

// NextCampaignCandidates reads the campaigns NextCampaigns would pick up, without changing them,
// for the sender to check the size of their mail first (AXM, LST-126).
func (s *store) NextCampaignCandidates(currentIDs []int64) ([]*models.Campaign, error) {
	var out []*models.Campaign
	if err := s.queries.AxmNextCampaignCandidates.Select(&out, pq.Int64Array(currentIDs)); err != nil {
		return nil, err
	}
	if len(out) > 0 {
		ids := make([]int, len(out))
		for i, c := range out {
			ids[i] = c.ID
		}
		tenants, err := s.core.NextSESTenants(ids)
		if err != nil {
			return nil, err
		}
		for _, c := range out {
			c.AxmSESTenant = tenants[c.ID]
		}
	}
	return out, nil
}

// NextCampaignsChecked is NextCampaigns for only the given versions ("<id>:<xmin>") of the
// campaigns, the ones whose size the sender checked (nil: all, as before LST-126).
func (s *store) NextCampaignsChecked(currentIDs []int64, versions []string) ([]*models.Campaign, error) {
	var out []*models.Campaign
	var vs any
	if versions != nil {
		vs = pq.StringArray(versions)
	}
	err := s.queries.NextCampaigns.Select(&out, pq.Int64Array(currentIDs), vs)
	if err != nil {
		return out, err
	}

	// AXM (LST-108): the tenant that was confirmed when each campaign was started or scheduled. A
	// campaign that cannot be read with its tenant is not handed over (it is read again at the
	// next scan), so mail never goes out for a different account than the one that was confirmed.
	if len(out) > 0 {
		ids := make([]int, len(out))
		for i, c := range out {
			ids[i] = c.ID
		}
		tenants, err := s.core.NextSESTenants(ids)
		if err != nil {
			return nil, err
		}
		for _, c := range out {
			c.AxmSESTenant = tenants[c.ID]
		}
	}

	// AXM (LST-71): a regular campaign that is due and has nobody on its lists was not started
	// above (it keeps its state). It is taken out of the schedule instead of being found again at
	// every scan, and sent to whoever subscribes later. It is not handed to the manager.
	var due []int
	for _, c := range out {
		if c.Status == models.CampaignStatusScheduled && c.Type == models.CampaignTypeRegular {
			due = append(due, c.ID)
		}
	}
	if len(due) == 0 {
		return out, nil
	}
	back, err := s.core.RevertEmptyScheduled(due)
	if err != nil {
		// The campaigns were read as they always were: this only did not take some of them
		// out of the schedule, and it is tried again at the next scan.
		lo.Printf("error returning empty scheduled campaigns to draft: %v", err)
		return out, nil
	}
	if len(back) == 0 {
		return out, nil
	}
	gone := make(map[int]bool, len(back))
	for _, r := range back {
		gone[r.ID] = true
		// Written as the server itself, as the rows of auditSystem.
		if err := s.core.AddAudit(models.AuditEntry{
			UserType: models.AuditUserTypeSystem, Username: "system", UserName: "system",
			Action: auditCampaignUnschedule, TargetType: auditTargetCampaign,
			TargetID: null.IntFrom(r.ID), TargetName: cutName(scrubAuditText(r.Name)),
		}, map[string]any{"status": r.Status, "reason": "no_recipients"}); err != nil {
			lo.Printf("error writing the audit log (%s): %v", auditCampaignUnschedule, err)
		}
	}
	kept := out[:0]
	for _, c := range out {
		if !gone[c.ID] {
			kept = append(kept, c)
		}
	}
	return kept, nil
}

// SESTenantEnabled reads the SES tenant switch for the manager (AXM, LST-108).
func (s *store) SESTenantEnabled() (bool, error) {
	return s.core.SESTenantEnabled()
}

// NextSubscribers retrieves a subset of subscribers of a given campaign.
// Since batches are processed sequentially, the retrieval is ordered by ID,
// and every batch takes the last ID of the last batch and fetches the next
// batch above that.
//
// AXM (LST-20): the caller passes the last ID it has read (lastSubID). The campaign's
// last_subscriber_id in the DB is not the read position any more, and reading a batch
// does not change it.
func (s *store) NextSubscribers(campID, lastSubID, limit int) ([]models.Subscriber, error) {
	var camps []runningCamp
	if err := s.queries.GetRunningCampaign.Select(&camps, campID); err != nil {
		return nil, err
	}

	// AXM (LST-25): no row means the campaign is not running. That is not the same
	// as having no subscribers left, which would finish it.
	if len(camps) == 0 {
		// AXM (LST-47): a follow-up that is due with nobody on its lists is not started by the
		// sender; it is ended here instead of staying scheduled.
		if _, err := s.core.FinishEmptyFollowup(campID); err != nil {
			return nil, err
		}
		return nil, manager.ErrCampaignNotRunning
	}

	query := s.queries.NextCampaignSubscribers
	var listIDs []int
	for _, c := range camps {
		if c.ListID == 0 {
			continue
		}
		listIDs = append(listIDs, c.ListID)
		if c.IsDynamic {
			query = s.queries.NextCampaignSubscribersDynamic
		}
	}

	if len(listIDs) == 0 {
		return nil, nil
	}

	// AXM (LST-20): read after the caller's position, not after the campaign's
	// checkpoint in the DB.
	camps[0].LastSubscriberID = lastSubID

	// AXM (LST-47): a follow-up campaign decides who of each batch it leaves out just before the
	// batch is used (core.ClaimFollowupBatch: the people who reacted to the original, opted out of
	// it, are blocked, or whose reactions cannot be seen), and the batch is given back without them.
	// A batch of only such people is read past, so the position always moves on. Any other campaign
	// is read as before, except for its recent-send rule (LST-65, below).
	isFollowup := camps[0].IsFollowup
	ctx := context.Background()
	hasRecentRule := camps[0].HasRecentRule
	if hasRecentRule {
		// The rule is locked while the campaign is running. Cap the batch before reading it.
		limit = min(limit, recentSendBatchLimit)
	}
	after := camps[0].LastSubscriberID
	for {
		var out []models.Subscriber
		if err := query.Select(&out, camps[0].CampaignID, camps[0].CampaignType, after, camps[0].MaxSubscriberID, pq.Array(listIDs), limit); err != nil {
			return out, err
		}
		if len(out) == 0 || (!isFollowup && !hasRecentRule) {
			return out, nil
		}
		ids := make([]int, len(out))
		for i, sub := range out {
			ids[i] = sub.ID
		}

		// AXM (LST-65): any other campaign with a recent-send rule leaves out, as it reads each batch,
		// the people who got a campaign of the rule's scope within the rule's days (and keeps leaving
		// out whom it left out before, whatever the send records say later). A failure to decide
		// returns the error: the batch is not sent, and the next scan reads it again. A batch of only
		// such people is read past too, but the campaign is looked at again first: it may have been
		// paused or cancelled meanwhile, and the sender must not read on to the end of the list.
		var left map[int]bool
		if isFollowup {
			var err error
			if left, _, err = s.core.ClaimFollowupBatch(ctx, campID, ids); err != nil {
				return nil, err
			}
		} else {
			var err error
			if left, err = s.core.HoldRecentBatch(ctx, campID, ids); err != nil {
				return nil, err
			}
		}
		if len(left) == 0 {
			return out, nil
		}
		kept := out[:0]
		for _, sub := range out {
			if !left[sub.ID] {
				kept = append(kept, sub)
			}
		}
		if len(kept) > 0 {
			return kept, nil
		}
		after = out[len(out)-1].ID

		if !isFollowup {
			var again []runningCamp
			if err := s.queries.GetRunningCampaign.Select(&again, campID); err != nil {
				return nil, err
			}
			if len(again) == 0 {
				return nil, manager.ErrCampaignNotRunning
			}
		}
	}
}

// GetCampaign fetches a campaign from the database.
func (s *store) GetCampaign(campID int) (*models.Campaign, error) {
	var out = &models.Campaign{}
	err := s.queries.GetCampaign.Get(out, campID, nil, nil, "default")
	return out, err
}

// UpdateCampaignStatus updates a campaign's status.
func (s *store) UpdateCampaignStatus(campID int, status string) error {
	// AXM (LST-72): the sender moves a campaign it is sending, and never one that was
	// paused, cancelled or finished meanwhile.
	res, err := s.queries.AxmSenderCampaignStatus.Exec(campID, status)
	if err != nil {
		return err
	}
	// Nothing was written: the caller must not report a change that did not happen.
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return manager.ErrCampaignNotRunning
	}
	return nil
}

// UpdateCampaignCounts updates a campaign's status.
func (s *store) UpdateCampaignCounts(campID int, toSend int, sent int, lastSubID int) error {
	_, err := s.queries.UpdateCampaignCounts.Exec(campID, toSend, sent, lastSubID)
	return err
}

// GetAttachment fetches a media attachment blob.
func (s *store) GetAttachment(mediaID int) (models.Attachment, error) {
	m, err := s.core.GetMedia(mediaID, "", "", s.media)
	if err != nil {
		return models.Attachment{}, err
	}

	b, err := s.media.GetBlob(m.URL)
	if err != nil {
		return models.Attachment{}, err
	}

	return models.Attachment{
		Name:    m.Filename,
		Content: b,
		Header:  manager.MakeAttachmentHeader(m.Filename, "base64", m.ContentType),
	}, nil
}

// GetInlineAttachmentByFilename fetches a media item by filename and returns
// it as an inline attachment along with the Content-ID value. The lookup is
// uniform across filesystem and S3 providers because both use the same media
// store interface; the first match for a given filename is returned.
func (s *store) GetInlineAttachmentByFilename(filename string) (models.Attachment, string, error) {
	m, err := s.core.GetMedia(0, "", filename, s.media)
	if err != nil {
		return models.Attachment{}, "", err
	}

	b, err := s.media.GetBlob(m.URL)
	if err != nil {
		return models.Attachment{}, "", err
	}

	cid := manager.MakeContentID(m.Filename)
	return models.Attachment{
		Name:     m.Filename,
		Content:  b,
		Header:   manager.MakeInlineAttachmentHeader(m.Filename, "", m.ContentType, cid),
		IsInline: true,
	}, cid, nil
}

// AttachmentSize is GetAttachment with the size of the file and without its content (AXM,
// LST-126). The size of a media file is read once: a media row's file never changes.
func (s *store) AttachmentSize(mediaID int) (models.Attachment, error) {
	m, err := s.core.GetMedia(mediaID, "", "", s.media)
	if err != nil {
		return models.Attachment{}, err
	}
	return s.attachmentSize(m)
}

func (s *store) attachmentSize(m media.Media) (models.Attachment, error) {
	n, err := s.mediaSize(m)
	if err != nil {
		return models.Attachment{}, err
	}
	return models.Attachment{
		Name:   m.Filename,
		Size:   n,
		Header: manager.MakeAttachmentHeader(m.Filename, "base64", m.ContentType),
	}, nil
}

// InlineAttachmentSize is GetInlineAttachmentByFilename with the size and without the content.
func (s *store) InlineAttachmentSize(filename string) (models.Attachment, string, error) {
	m, err := s.core.GetMedia(0, "", filename, s.media)
	if err != nil {
		return models.Attachment{}, "", err
	}
	return s.inlineSize(m)
}

func (s *store) inlineSize(m media.Media) (models.Attachment, string, error) {
	n, err := s.mediaSize(m)
	if err != nil {
		return models.Attachment{}, "", err
	}
	cid := manager.MakeContentID(m.Filename)
	return models.Attachment{
		Name:     m.Filename,
		Size:     n,
		Header:   manager.MakeInlineAttachmentHeader(m.Filename, "", m.ContentType, cid),
		IsInline: true,
	}, cid, nil
}

// SizeFilesIn reads the files of a size judgment in tx (manager.TxSizeStore): the media rows on the
// connection of the change that holds the campaign's lock.
func (s *store) SizeFilesIn(tx *sqlx.Tx) manager.SizeFiles { return txSizeFiles{s: s, tx: tx} }

type txSizeFiles struct {
	s  *store
	tx *sqlx.Tx
}

func (f txSizeFiles) AttachmentSize(mediaID int) (models.Attachment, error) {
	m, err := f.s.core.GetMediaIn(f.tx, mediaID, "", f.s.media)
	if err != nil {
		return models.Attachment{}, err
	}
	return f.s.attachmentSize(m)
}

func (f txSizeFiles) InlineAttachmentSize(filename string) (models.Attachment, string, error) {
	m, err := f.s.core.GetMediaIn(f.tx, 0, filename, f.s.media)
	if err != nil {
		return models.Attachment{}, "", err
	}
	return f.s.inlineSize(m)
}

// mediaSize is the size of a media file. The store has no way to ask for it, so the file is read
// once and its size kept by the media's UUID.
func (s *store) mediaSize(m media.Media) (int64, error) {
	if v, ok := mediaSizes.Load(m.UUID); ok {
		return v.(int64), nil
	}
	b, err := s.media.GetBlob(m.URL)
	if err != nil {
		return 0, err
	}
	n := int64(len(b))
	mediaSizes.Store(m.UUID, n)
	return n, nil
}

// mediaSizes holds the sizes of the media files read so far (UUID: size).
var mediaSizes sync.Map

// SizeSample is the example subscriber of the size checks: the one of the pre-send checks.
func (s *store) SizeSample(*models.Campaign) (models.Subscriber, bool) {
	return dummySubscriber, true
}

// BlockCampaignForSize sets a campaign back for the size of its mail and records why, as the
// system, in one statement (AXM, LST-126). When the record cannot be written the campaign is set
// back all the same.
func (s *store) BlockCampaignForSize(b manager.MessageSizeBlock) (bool, error) {
	action := auditCampaignPause
	if b.Status == models.CampaignStatusDraft {
		action = auditCampaignUnschedule
	}
	var changed bool
	err := s.queries.AxmSizeBlock.Get(&changed, b.CampaignID, b.Status, pq.StringArray(b.From), b.Version,
		action, cutName(scrubAuditText(b.Name)), b.Phase, b.BlockedAt, b.Estimated, b.Limit)
	if err == nil {
		return changed, nil
	}
	lo.Printf("error recording the size block of campaign %d, setting its status without the record: %v", b.CampaignID, err)
	res, err2 := s.queries.AxmSizeBlockStatus.Exec(b.CampaignID, b.Status, pq.StringArray(b.From), b.Version)
	if err2 != nil {
		return false, errors.Join(err, err2)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RecordSendSkips records, as the system, the people a run of campaign c skipped (AXM, LST-127).
// The reasons hold no value of a subscriber; their texts are scrubbed of addresses all the same.
func (s *store) RecordSendSkips(c *models.Campaign, r manager.SendSkips) error {
	for i := range r.Reasons {
		r.Reasons[i].Header = cutName(scrubAuditText(r.Reasons[i].Header))
		r.Reasons[i].Func = cutName(scrubAuditText(r.Reasons[i].Func))
		r.Reasons[i].Text = scrubAuditText(r.Reasons[i].Text)
	}
	reasons, err := json.Marshal(r.Reasons)
	if err != nil {
		return err
	}
	_, err = s.queries.AxmRecordSendSkips.Exec(c.ID, cutName(scrubAuditText(c.Name)), r.Render+r.Send, r.Run, r.Final,
		r.Render, r.Send, string(reasons), auditCampaignSendSkips)
	return err
}

// CreateLink registers a URL with a UUID for tracking clicks and returns the UUID.
func (s *store) CreateLink(url string) (string, error) {
	// Create a new UUID for the URL. If the URL already exists in the DB
	// the UUID in the database is returned.
	uu, err := uuid.NewV4()
	if err != nil {
		return "", err
	}

	var out string
	if err := s.queries.CreateLink.Get(&out, uu, url); err != nil {
		return "", err
	}

	return out, nil
}

// RecordCampaignSends saves the send records of delivered campaign messages in one
// statement. The age of every message is taken here, at write time, so that a queued or
// retried record still gets the time it was sent at.
func (s *store) RecordCampaignSends(sends []models.CampaignSend) error {
	var (
		campIDs = make(pq.Int64Array, len(sends))
		subIDs  = make(pq.Int64Array, len(sends))
		ages    = make(pq.Int64Array, len(sends))
	)
	for i, r := range sends {
		campIDs[i] = int64(r.CampaignID)
		subIDs[i] = int64(r.SubscriberID)
		ages[i] = max(time.Since(r.SentAt).Milliseconds(), 0)
	}

	_, err := s.queries.AxmRecordCampaignSends.Exec(campIDs, subIDs, ages)
	return err
}

// CountCampaignSends returns the number of send records of a campaign.
func (s *store) CountCampaignSends(campID int) (int, error) {
	var n int
	err := s.queries.AxmCountCampaignSends.Get(&n, campID)
	return n, err
}

// GetCampaignSentIDs returns the subscribers above the ID lastSubID that have a send
// record for the campaign. A send records table that does not exist (it was dropped
// while the app runs) holds no record of anyone, so that case is an empty result and
// not an error: the campaign goes out, as it does when records cannot be written.
func (s *store) GetCampaignSentIDs(campID, lastSubID int) ([]int, error) {
	// AXM (LST-47): a follow-up takes back what it decided for messages that did not go out.
	if err := s.core.PickUpFollowup(campID, lastSubID); err != nil {
		return nil, err
	}

	var out []int
	err := s.queries.AxmGetCampaignSentIDs.Select(&out, campID, lastSubID)

	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == pgUndefinedTable {
		out, err = nil, nil
	}
	if err != nil {
		return nil, err
	}

	// AXM (LST-47): a follow-up also leaves out whom its decisions say it was sent to, so that a
	// send record that expired while it was paused does not send it to them again.
	var sent []int
	if err := s.queries.AxmFollowupSentIDs.Select(&sent, campID, lastSubID); err != nil {
		return nil, err
	}
	return append(out, sent...), nil
}

// HoldCampaignLock reports whether this app instance holds the campaign sending lock.
// It takes the lock if it is free. A lock taken earlier is checked by using its
// connection: if the connection is gone, so is the lock, and another instance may
// have it by now.
func (s *store) HoldCampaignLock() (bool, error) {
	s.lockMut.Lock()
	defer s.lockMut.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), campaignLockTimeout)
	defer cancel()

	if s.lockConn != nil {
		var one int
		err := s.lockConn.QueryRowContext(ctx, `SELECT 1`).Scan(&one)
		if err == nil {
			return true, nil
		}

		// The check can also fail on a connection that is alive (a timeout).
		// End the session so that the lock is certainly free.
		s.dropLockConn()
		return false, err
	}

	conn, err := s.db.Conn(ctx)
	if err != nil {
		return false, err
	}

	var ok bool
	if err := conn.QueryRowContext(ctx, campaignLockSQL).Scan(&ok); err != nil || !ok {
		conn.Close()
		return false, err
	}

	s.lockConn = conn
	return true, nil
}

// ReleaseCampaignLock gives the campaign sending lock up by ending its session.
func (s *store) ReleaseCampaignLock() {
	s.lockMut.Lock()
	defer s.lockMut.Unlock()

	if s.lockConn != nil {
		s.dropLockConn()
	}
}

// dropLockConn ends the session that holds the lock. Closing a pooled connection would
// only hand it back to the pool with the lock still on it, so the pool is told to
// discard it.
func (s *store) dropLockConn() {
	s.lockConn.Raw(func(any) error { return driver.ErrBadConn })
	s.lockConn.Close()
	s.lockConn = nil
}

// BlocklistSubscriber blocklists a subscriber permanently.
func (s *store) BlocklistSubscriber(id int64) error {
	// AXM (LST-112): the person is locked first, so that the block sees the rows of a running add.
	return s.core.BlocklistSubscribers([]int{int(id)})
}

// DeleteSubscriber deletes a subscriber from the DB.
func (s *store) DeleteSubscriber(id int64) error {
	// The query takes the IDs and the UUIDs as two arguments (AXM, LST-25: it was given one).
	_, err := s.queries.DeleteSubscribers.Exec(pq.Int64Array{id}, pq.StringArray{})
	return err
}
