package manager

import (
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/listmonk/models"
)

// AXM (LST-126): the size of a campaign's mail is checked before it is sent. SES takes a message
// of up to 40 MB (after base64) and refuses every recipient of a larger one; the campaign then
// ends "finished, sent 0" (2026-12-16, the shape of the #134/#136 incident). The editor, the
// pre-send window, the status change, the sender's pick-up of a campaign and every message it
// renders check the size here, by the code that builds the mail (the e-mail messenger).
//
// What decides is one calculation (JudgeCampaignSize): a change that leaves a campaign to be sent
// (a save that keeps a schedule, a start, a resume, a schedule) makes it on the campaign as the
// change leaves it, read under the campaign's lock in the change's transaction, and the sender
// makes it again on the campaign as it picks it up. The editor and the pre-send window show the
// same calculation on what they have; they decide nothing.

// DefaultMaxMessageBytes is the limit when none is set: the SES limit of 40,000,000 bytes less
// 2,000,000 (5%) for what SES and the relays add and for what an estimate does not see.
const DefaultMaxMessageBytes int64 = 38_000_000

// Phases of a block by the sender (MessageSizeBlock.Phase).
const (
	SizePhaseBeforeSend = "before_send"
	SizePhasePersonal   = "after_personalization"
)

// ErrMessageTooLarge is the error of a mail over the limit.
var ErrMessageTooLarge = errors.New("the mail is larger than the size limit")

// MessageSizer is what a messenger offers to measure its mail. The e-mail messenger (SMTP) has
// it; a messenger without it (an HTTP postback) is not checked.
type MessageSizer interface {
	// MessageSize is the size of the mail in bytes as the server gets it.
	MessageSize(models.Message) (int64, error)
	// MessageSizeAtMost is a bound that MessageSize never exceeds, found without building the mail.
	MessageSizeAtMost(models.Message) int64
}

// MessageSize is the result of a size check. A mail with no file (no attachment and no inline
// image) is never over: its size is what it was before LST-126, and there is no file to take off.
type MessageSize struct {
	// Applies is false when the messenger is not checked (not SMTP).
	Applies   bool  `json:"applies"`
	Estimated int64 `json:"estimated_bytes"`
	Limit     int64 `json:"limit_bytes"`
	Exceeded  bool  `json:"exceeded"`
}

// MessageSizeBlock is a campaign that the sender stopped for the size of its mail.
type MessageSizeBlock struct {
	CampaignID int
	UUID       string
	Name       string
	Phase      string
	BlockedAt  time.Time
	Estimated  int64
	Limit      int64
	// Status is the status it goes back to: draft (never started) or paused.
	Status string
	// From are the statuses it may be in to be set to Status; Version, when not empty, the row
	// version (xmin) it must still have. A campaign that changed meanwhile is left as it is.
	From    []string
	Version string
}

// SizeStore is what a Store may offer to the size check. Without it the check reads the whole
// files and the sender pauses a blocked campaign without recording why.
type SizeStore interface {
	// AttachmentSize is GetAttachment with the size of the file and without its content.
	AttachmentSize(mediaID int) (models.Attachment, error)
	// InlineAttachmentSize is GetInlineAttachmentByFilename with the size and without the content.
	InlineAttachmentSize(filename string) (models.Attachment, string, error)
	// SizeSample is the example subscriber the pre-send checks render a campaign for (ok false
	// when there is none).
	SizeSample(c *models.Campaign) (models.Subscriber, bool)
	// BlockCampaignForSize sets the campaign back to b.Status and records why, in one transaction.
	// It reports whether the campaign was changed (false: it changed or was locked meanwhile).
	BlockCampaignForSize(b MessageSizeBlock) (bool, error)
}

// SizeFiles reads the sizes of the files of a size check (SizeStore's two readers).
type SizeFiles interface {
	AttachmentSize(mediaID int) (models.Attachment, error)
	InlineAttachmentSize(filename string) (models.Attachment, string, error)
}

// TxSizeStore is what a Store may offer to read the files of a size check in the transaction of
// the change that is judged, on its own connection (a second connection from a small pool could
// wait for the one the change holds).
type TxSizeStore interface {
	SizeFilesIn(tx *sqlx.Tx) SizeFiles
}

// CandidateStore is what a Store may offer to check the campaigns the sender is about to start
// before it starts them: NextCampaignCandidates reads them without changing anything, and
// NextCampaignsChecked starts only the given versions ("<id>:<xmin>") of them.
type CandidateStore interface {
	NextCampaignCandidates(currentIDs []int64) ([]*models.Campaign, error)
	NextCampaignsChecked(currentIDs []int64, versions []string) ([]*models.Campaign, error)
}

// MaxMessageBytes is the size limit of a mail.
func (m *Manager) MaxMessageBytes() int64 { return m.cfg.MaxMessageBytes }

// sizerFor is the sizer of a messenger, nil when its mail is not checked.
func (m *Manager) sizerFor(name string) MessageSizer {
	s, _ := m.messengers[name].(MessageSizer)
	return s
}

// SizeMessage measures a message that is not a campaign's (a transactional mail) for the
// messenger that sends it.
func (m *Manager) SizeMessage(msg models.Message) (MessageSize, error) {
	out := MessageSize{Limit: m.cfg.MaxMessageBytes}
	s := m.sizerFor(msg.Messenger)
	if s == nil {
		return out, nil
	}
	if len(msg.Attachments) == 0 {
		// No file: nothing to measure or to refuse (the message is sent as before LST-126).
		return out, nil
	}
	n, err := s.MessageSize(msg)
	if err != nil {
		return out, err
	}
	out.Applies, out.Estimated, out.Exceeded = true, n, n > out.Limit
	return out, nil
}

// MessageSizeOf measures a rendered campaign message (a test send) as a worker hands it over.
func (m *Manager) MessageSizeOf(msg CampaignMessage) (MessageSize, error) {
	out := MessageSize{Limit: m.cfg.MaxMessageBytes}
	s := m.sizerFor(msg.Campaign.Messenger)
	if s == nil {
		return out, nil
	}
	n, files, err := m.measure(&msg, s)
	if err != nil {
		return out, err
	}
	out.Applies, out.Estimated, out.Exceeded = true, n, files && n > out.Limit
	return out, nil
}

// sizeLoader reads the sizes of the files of a check, without their content when the store can.
func (m *Manager) sizeLoader() *loader {
	if s, ok := m.store.(SizeStore); ok {
		return &loader{media: s.AttachmentSize, inline: s.InlineAttachmentSize}
	}
	return &loader{media: m.store.GetAttachment, inline: m.store.GetInlineAttachmentByFilename}
}

// sizeTrackLink is the tracking URL of a link as the send writes it, with the nil UUID in place
// of the link's ID (the same length): the check registers no link.
func (m *Manager) sizeTrackLink(url, campUUID, subUUID string) string {
	if m.cfg.DisableTracking {
		return url
	}
	return fmt.Sprintf(m.cfg.LinkTrackURL, dummyUUID, campUUID, subUUID)
}

// measure is the size of a finished campaign message for the messenger of its campaign, and
// whether it has a file (an attachment or an inline image). The SES tenant of the campaign is
// counted as if it were attached.
func (m *Manager) measure(msg *CampaignMessage, s MessageSizer) (int64, bool, error) {
	out := m.outMessage(msg)
	out.AxmSESTenant = msg.Campaign.AxmSESTenant
	n, err := s.MessageSize(out)
	return n, len(out.Attachments) > 0, err
}

// CampaignMessageSize checks the size of the campaign's mail to sub, the example subscriber of
// the pre-send checks, in each state the sender may read the campaign in (SendStatuses), and gives
// the largest. The campaign is compiled on a copy, its files are read for their sizes and links
// are not registered. The mail is rendered as the sender renders it (tracking, business footer,
// headers of the SMTP servers that may send it).
//
// When the mail cannot be rendered for sub (an attribute that sub does not have), the parts that
// cannot be are counted as written: the subject and each header on its own, the body as the
// template around the campaign's body, the alt body as it is. The attachments are counted in
// full either way, so a campaign whose files alone are over the limit is over whatever its
// example subscriber is like. An error is a file or a template that cannot be read.
func (m *Manager) CampaignMessageSize(c *models.Campaign, sub models.Subscriber) (MessageSize, error) {
	return m.campaignMessageSize(c, sub, m.sizeLoader())
}

// JudgeCampaignSize is the size check that decides whether campaign c may be sent: the sender's,
// before it starts a campaign it picked up, and the one of every change that leaves a campaign to
// be sent (JudgeCampaignSizeIn). c is the campaign as the sender reads it, with its recorded SES
// tenant; it is measured for its example subscriber.
func (m *Manager) JudgeCampaignSize(c *models.Campaign) (MessageSize, error) {
	return m.campaignMessageSize(c, m.sizeSample(c), m.sizeLoader())
}

// JudgeCampaignSizeIn is JudgeCampaignSize for a change in transaction tx, under the campaign's
// lock: c is the campaign as the change leaves it, read in tx, and its files are read in tx.
func (m *Manager) JudgeCampaignSizeIn(c *models.Campaign, tx *sqlx.Tx) (MessageSize, error) {
	ld := m.sizeLoader()
	if ts, ok := m.store.(TxSizeStore); ok && tx != nil {
		f := ts.SizeFilesIn(tx)
		ld = &loader{media: f.AttachmentSize, inline: f.InlineAttachmentSize}
	}
	return m.campaignMessageSize(c, m.sizeSample(c), ld)
}

func (m *Manager) campaignMessageSize(c *models.Campaign, sub models.Subscriber, ld *loader) (MessageSize, error) {
	out := MessageSize{Limit: m.cfg.MaxMessageBytes}
	s := m.sizerFor(c.Messenger)
	if s == nil {
		return out, nil
	}
	out.Applies = true
	files := false
	for _, status := range SendStatuses(c.SendAt) {
		msg, err := m.prepareWith(c, sub, status, nil, ld, true)
		if err != nil {
			return out, err
		}
		n, has, err := m.sizeOf(msg, s)
		if err != nil {
			return out, err
		}
		out.Estimated = max(out.Estimated, n)
		files = files || has
	}
	out.Exceeded = files && out.Estimated > out.Limit
	return out, nil
}

// sizeOf renders a prepared check message, with the stand-ins of CampaignMessageSize for the
// parts that cannot be rendered, and measures it.
func (m *Manager) sizeOf(msg *CampaignMessage, s MessageSizer) (int64, bool, error) {
	if err := msg.render(); err != nil {
		c := msg.Campaign
		env := envelopeParts(msg)
		msg.subject, msg.headers = env.Subject, env.Headers
		body := c.Body
		if c.TemplateBody != "" && c.ContentType != models.CampaignContentTypeVisual {
			body = c.TemplateBody + body
		}
		msg.body = []byte(body)
		msg.altBody = nil
		if c.ContentType != models.CampaignContentTypePlain && c.AltBody.Valid {
			msg.altBody = []byte(c.AltBody.String)
		}
	}
	m.finishMessage(msg, m.sizeTrackLink)
	return m.measure(msg, s)
}

// checkPrepared checks a campaign whose files the sender has read (newPipe) for its example
// subscriber, or a stand-in when it has none.
func (m *Manager) checkPrepared(c *models.Campaign) (MessageSize, error) {
	out := MessageSize{Limit: m.cfg.MaxMessageBytes}
	s := m.sizerFor(c.Messenger)
	if s == nil {
		return out, nil
	}
	out.Applies = true
	files := false
	sub := m.sizeSample(c)
	for _, status := range SendStatuses(c.SendAt) {
		msg, err := m.prepareWith(c, sub, status, nil, nil, true)
		if err != nil {
			return out, err
		}
		n, has, err := m.sizeOf(msg, s)
		if err != nil {
			return out, err
		}
		out.Estimated = max(out.Estimated, n)
		files = files || has
	}
	out.Exceeded = files && out.Estimated > out.Limit
	return out, nil
}

// sizeSample is the example subscriber of a campaign, or a stand-in with the length of a real one.
func (m *Manager) sizeSample(c *models.Campaign) models.Subscriber {
	if s, ok := m.store.(SizeStore); ok {
		if sub, ok := s.SizeSample(c); ok {
			return sub
		}
	}
	return models.Subscriber{UUID: dummyUUID, Email: "subscriber@example.com", Name: "Subscriber"}
}

// checkCandidate checks a campaign the sender is about to start. It tells whether it may start;
// a campaign over the limit is set back and recorded (blockForSize).
func (m *Manager) checkCandidate(c *models.Campaign) bool {
	size, err := m.JudgeCampaignSize(c)
	if err != nil {
		// As newPipe does with a file that cannot be read: not started, read again at the next scan.
		m.log.Printf("error checking the mail size of campaign (%s): %v", c.Name, err)
		return false
	}
	if !size.Exceeded {
		return true
	}
	from := []string{models.CampaignStatusRunning, models.CampaignStatusScheduled}
	m.blockForSize(c, SizePhaseBeforeSend, size, time.Now(), statusBeforeStart(c), from, c.AxmRowVersion)
	return false
}

// statusBeforeStart is the status a campaign stopped before its send goes back to: a draft when
// it never started, else paused.
func statusBeforeStart(c *models.Campaign) string {
	if c.StartedAt.Valid {
		return models.CampaignStatusPaused
	}
	return models.CampaignStatusDraft
}

// blockForSize sets a campaign back for the size of its mail and records it, as the system.
func (m *Manager) blockForSize(c *models.Campaign, phase string, size MessageSize, at time.Time, status string, from []string, version string) {
	b := MessageSizeBlock{
		CampaignID: c.ID, UUID: c.UUID, Name: c.Name, Phase: phase, BlockedAt: at,
		Estimated: size.Estimated, Limit: size.Limit, Status: status, From: from, Version: version,
	}
	m.log.Printf("campaign (%s) not sent: its mail is %d bytes, over the limit of %d bytes (%s). setting it to %s",
		c.Name, size.Estimated, size.Limit, phase, status)
	s, ok := m.store.(SizeStore)
	if !ok {
		if err := m.store.UpdateCampaignStatus(c.ID, status); err != nil {
			m.log.Printf("error updating campaign (%s) status to %s: %v", c.Name, status, err)
		}
		return
	}
	changed, err := s.BlockCampaignForSize(b)
	if err != nil {
		m.log.Printf("error stopping campaign (%s) for its mail size: %v", c.Name, err)
		return
	}
	if !changed {
		m.log.Printf("campaign (%s) changed meanwhile, its status is left as it is", c.Name)
		return
	}
	_ = m.sendNotif(c, status, fmt.Sprintf("The mail is %d bytes, over the limit of %d bytes", size.Estimated, size.Limit))
}

// personalSize is the size check of every message the sender renders, right after it is rendered
// and before it is queued. The bound is compared first; the mail is built only when it may be
// over. It returns the size when the message is over the limit. A message with no file is not
// checked.
func (p *pipe) personalSize(msg *CampaignMessage) (MessageSize, bool) {
	s := p.m.sizerFor(p.camp.Messenger)
	if s == nil {
		return MessageSize{}, false
	}
	limit := p.m.cfg.MaxMessageBytes
	out := p.m.outMessage(msg)
	out.AxmSESTenant = p.camp.AxmSESTenant
	if len(out.Attachments) == 0 || s.MessageSizeAtMost(out) <= limit {
		return MessageSize{}, false
	}
	n, err := s.MessageSize(out)
	if err != nil {
		// The messenger cannot build it: Push fails the same way and counts the error.
		return MessageSize{}, false
	}
	if n <= limit {
		return MessageSize{}, false
	}
	return MessageSize{Applies: true, Estimated: n, Limit: limit, Exceeded: true}, true
}
