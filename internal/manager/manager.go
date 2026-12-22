package manager

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"log"
	"mime"
	"net/mail"
	"net/textproto"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"maps"

	"github.com/Masterminds/sprig/v3"
	"github.com/knadh/listmonk/internal/i18n"
	"github.com/knadh/listmonk/internal/notifs"
	"github.com/knadh/listmonk/models"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// attribInlineEmbed is the HTML attrib used to mark <img> tags whose source
// should be embedded as a multipart cid inline attachment.
const attribInlineEmbed = "data-embed"

var (
	reInlineImage = regexp.MustCompile(`(?is)<img\b[^>]*\b` + attribInlineEmbed + `\b[^>]*>`)
	reImgSrc      = regexp.MustCompile(`(?is)(\s)src\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

const (
	// BaseTPL is the name of the base template.
	BaseTPL = "base"

	// ContentTpl is the name of the compiled message.
	ContentTpl = "content"

	dummyUUID = "00000000-0000-0000-0000-000000000000"
)

// ErrCampaignNotRunning is what Store.NextSubscribers returns for a campaign that is
// not 'running' in the data source any more (paused, cancelled, finished). It is
// not the same as a campaign with no subscribers left (AXM, LST-25): the pipe is
// stopped and the campaign is not finished.
var ErrCampaignNotRunning = errors.New("campaign is not running")

// Store represents a data backend, such as a database,
// that provides subscriber and campaign records.
type Store interface {
	// NextCampaigns discovers campaigns excluding currentIDs. Sent counts are
	// saved separately; a query error may occur after its SQL has committed.
	NextCampaigns(currentIDs []int64) ([]*models.Campaign, error)

	// NextSubscribers returns the next batch of a running campaign's subscribers
	// after the subscriber ID lastSubID, in ascending ID order. AXM (LST-20): the
	// caller keeps the read position. Upstream kept it in the DB and moved it on
	// every read. An empty result means the campaign has no subscribers left;
	// ErrCampaignNotRunning means it is not running.
	NextSubscribers(campID, lastSubID, limit int) ([]models.Subscriber, error)
	GetCampaign(campID int) (*models.Campaign, error)
	GetAttachment(mediaID int) (models.Attachment, error)
	GetInlineAttachmentByFilename(filename string) (models.Attachment, string, error)
	UpdateCampaignStatus(campID int, status string) error
	UpdateCampaignCounts(campID int, toSend int, sent int, lastSubID int) error
	CreateLink(url string) (string, error)
	BlocklistSubscriber(id int64) error
	DeleteSubscriber(id int64) error

	// RecordCampaignSends saves the records of campaign messages that were sent.
	RecordCampaignSends(sends []models.CampaignSend) error

	// CountCampaignSends returns the number of send records of a campaign.
	CountCampaignSends(campID int) (int, error)

	// GetCampaignSentIDs returns the subscribers above the ID lastSubID that have a
	// send record for a campaign (AXM, LST-20).
	GetCampaignSentIDs(campID, lastSubID int) ([]int, error)

	// HoldCampaignLock reports whether this app instance may send campaigns. It takes
	// the lock if it is free and checks that a lock taken earlier is still held. Only
	// one instance holds it at a time, and it is released when the instance goes away
	// (AXM, LST-20).
	HoldCampaignLock() (bool, error)

	// ReleaseCampaignLock gives the lock up.
	ReleaseCampaignLock()
}

// Messenger is an interface for a generic messaging backend,
// for instance, e-mail, SMS etc.
type Messenger interface {
	Name() string
	Push(models.Message) error
	Flush() error
	Close() error
}

// CampStats contains campaign stats like per minute send rate.
type CampStats struct {
	SendRate int
}

// Manager handles the scheduling, processing, and queuing of campaigns
// and message pushes.
type Manager struct {
	cfg        Config
	store      Store
	i18n       *i18n.I18n
	messengers map[string]Messenger
	fnNotify   func(subject string, data any) error
	log        *log.Logger

	// Campaigns that are currently running.
	pipes    map[int]*pipe
	pipesMut sync.RWMutex

	tpls    map[int]*models.Template
	tplsMut sync.RWMutex

	// Links generated using Track() are cached here so as to not query
	// the database for the link UUID for every message sent. This has to
	// be locked as it may be used externally when previewing campaigns.
	links    map[string]string
	linksMut sync.RWMutex

	nextPipes chan *pipe
	campMsgQ  chan CampaignMessage
	msgQ      chan models.Message

	// Sliding window keeps track of the total number of messages sent in a period
	// and on reaching the specified limit, waits until the window is over before
	// sending further messages.
	slidingCount int
	slidingStart time.Time

	// Records who was sent which campaign. Nil in a Manager that was not built by New().
	sends *sendLog

	// AXM (LST-20). closing is set once Close() is called: no campaign message is
	// handed to a messenger after that. inflight counts the campaign messages that
	// are with a messenger right now. lockHeld and lockWaiting belong to the
	// scanCampaigns goroutine.
	closing     atomic.Bool
	inflight    atomic.Int64
	lockHeld    bool
	lockWaiting bool
	saveEvery   time.Duration
	drainWait   time.Duration

	tplFuncs template.FuncMap
}

// CampaignMessage represents an instance of campaign message to be pushed out,
// specific to a subscriber, via the campaign's messenger.
type CampaignMessage struct {
	Campaign   *models.Campaign
	Subscriber models.Subscriber

	from     string
	to       string
	subject  string
	body     []byte
	altBody  []byte
	unsubURL string
	headers  models.Headers

	pipe *pipe
}

// Config has parameters for configuring the manager.
type Config struct {
	// Number of subscribers to pull from the DB in a single iteration.
	BatchSize             int
	Concurrency           int
	MessageRate           int
	MaxSendErrors         int
	SlidingWindow         bool
	SlidingWindowDuration time.Duration
	SlidingWindowRate     int
	RequeueOnError        bool
	FromEmail             string
	IndividualTracking    bool
	DisableTracking       bool
	LinkTrackURL          string
	UnsubURL              string
	OptinURL              string
	MessageURL            string
	ViewTrackURL          string
	ArchiveURL            string
	RootURL               string
	SenderPolicyEnabled   bool
	UnsubHeader           bool

	// MaxMessageBytes is the largest mail (AXM, LST-126), in bytes as the SMTP server gets it
	// (attachments base64 encoded, headers included). A value below 1 is DefaultMaxMessageBytes.
	MaxMessageBytes int64

	// SkipRecordEvery is how often at most a running campaign records the people it skipped
	// (AXM, LST-127). A value below 1 is 5 minutes; tests set it shorter.
	SkipRecordEvery time.Duration

	// Pre-rendered business footer. Empty bodies disable insertion.
	BusinessFooterHTML   []byte
	BusinessFooterText   []byte
	BusinessFooterMarker string

	// Interval to scan the DB for active campaign checkpoints.
	ScanInterval time.Duration

	// ScanCampaigns indicates whether this instance of manager will scan the DB
	// for active campaigns and process them.
	// This can be used to run multiple instances of listmonk
	// (exposed to the internet, private etc.) where only one does campaign
	// processing while the others handle other kinds of traffic.
	ScanCampaigns bool
}

var pushTimeout = time.Second * 3

// New returns a new instance of Mailer.
func New(cfg Config, store Store, i *i18n.I18n, l *log.Logger) *Manager {
	if cfg.BatchSize < 1 {
		cfg.BatchSize = 1000
	}
	if cfg.Concurrency < 1 {
		cfg.Concurrency = 1
	}
	if cfg.MessageRate < 1 {
		cfg.MessageRate = 1
	}
	if cfg.MaxMessageBytes < 1 {
		cfg.MaxMessageBytes = DefaultMaxMessageBytes
	}

	m := &Manager{
		cfg:   cfg,
		store: store,
		i18n:  i,
		fnNotify: func(subject string, data any) error {
			return notifs.NotifySystem(subject, notifs.TplCampaignStatus, data, nil)
		},
		log:          l,
		messengers:   make(map[string]Messenger),
		pipes:        make(map[int]*pipe),
		tpls:         make(map[int]*models.Template),
		links:        make(map[string]string),
		nextPipes:    make(chan *pipe, 1000),
		campMsgQ:     make(chan CampaignMessage, cfg.Concurrency*cfg.MessageRate*2),
		msgQ:         make(chan models.Message, cfg.Concurrency*cfg.MessageRate*2),
		slidingStart: time.Now(),
		sends:        newSendLog(store, l),
		saveEvery:    progressSaveInterval,
		drainWait:    closeDrainWait,
	}
	m.tplFuncs = m.makeGnericFuncMap()

	return m
}

// AddMessenger adds a Messenger messaging backend to the manager.
func (m *Manager) AddMessenger(msg Messenger) error {
	id := msg.Name()
	if _, ok := m.messengers[id]; ok {
		return fmt.Errorf("messenger '%s' is already loaded", id)
	}
	m.messengers[id] = msg

	return nil
}

// PushMessage pushes an arbitrary non-campaign Message to be sent out by the workers.
// It times out if the queue is busy.
func (m *Manager) PushMessage(msg models.Message) error {
	t := time.NewTicker(pushTimeout)
	defer t.Stop()

	select {
	case m.msgQ <- msg:
	case <-t.C:
		m.log.Printf("message push timed out: '%s'", msg.Subject)
		return errors.New("message push timed out")
	}

	return nil
}

// PushCampaignMessage pushes a campaign messages into a queue to be sent out by the workers.
// It times out if the queue is busy.
func (m *Manager) PushCampaignMessage(msg CampaignMessage) error {
	t := time.NewTicker(pushTimeout)
	defer t.Stop()

	// Load any media/attachments.
	if err := m.attachMedia(msg.Campaign); err != nil {
		return err
	}

	select {
	case m.campMsgQ <- msg:
	case <-t.C:
		m.log.Printf("message push timed out: '%s'", msg.Subject())
		return errors.New("message push timed out")
	}

	return nil
}

// HasMessenger checks if a given messenger is registered.
func (m *Manager) HasMessenger(id string) bool {
	_, ok := m.messengers[id]

	return ok
}

// HasRunningCampaigns checks if there are any active campaigns.
func (m *Manager) HasRunningCampaigns() bool {
	m.pipesMut.Lock()
	defer m.pipesMut.Unlock()

	return len(m.pipes) > 0
}

// GetCampaignStats returns campaign statistics.
func (m *Manager) GetCampaignStats(id int) CampStats {
	n := 0

	m.pipesMut.Lock()
	if c, ok := m.pipes[id]; ok {
		n = int(c.rate.Rate())
	}
	m.pipesMut.Unlock()

	return CampStats{SendRate: n}
}

// Run is a blocking function (that should be invoked as a goroutine)
// that scans the data source at regular intervals for pending campaigns,
// and queues them for processing. The process queue fetches batches of
// subscribers and pushes messages to them for each queued campaign
// until all subscribers are exhausted, at which point, a campaign is marked
// as "finished".
func (m *Manager) Run() {
	if m.cfg.ScanCampaigns {
		// Periodically scan campaigns and push running campaigns to nextPipes
		// to fetch subscribers from the campaign.
		go m.scanCampaigns(m.cfg.ScanInterval)
	}

	// Start the writer of campaign send records.
	if m.sends != nil {
		go m.sends.run()
	}

	// AXM (LST-20): keep the checkpoints of the running campaigns saved.
	if m.saveEvery > 0 {
		go m.saveProgress(m.saveEvery)
	}

	// Spawn N message workers.
	for i := 0; i < m.cfg.Concurrency; i++ {
		go m.worker()
	}

	// Indefinitely wait on the pipe queue to fetch the next set of subscribers
	// for any active campaigns.
	for p := range m.nextPipes {
		// AXM (LST-20): the app is going down, or the pipe was stopped (too many
		// errors, a lost lock). Read nothing more and let the pipe go. Upstream kept
		// reading a stopped campaign that was still 'running' in the DB to its end,
		// dropping every message.
		if m.closing.Load() || p.stopped.Load() {
			p.Stop(false)
			p.wg.Done()
			continue
		}

		has, err := p.NextSubscribers()
		if err != nil {
			m.log.Printf("error processing campaign batch (%s): %v", p.camp.Name, err)

			// If the batch fails, stop the pipe and release it so that it doesn't hang forever.
			// The cleanup() records the state in DB and scanCampaigns() picks it up at a later point.
			p.Stop(false)
			p.wg.Done()
			continue
		}

		if has {
			// There are more subscribers to fetch. Queue again.
			select {
			case m.nextPipes <- p:
			default:
				// If the queue is full for any reason, stop the pipe and release it.
				// The cleanup() records the state in DB and scanCampaigns() picks it up
				// at a later point.
				p.Stop(false)
				p.wg.Done()
			}
		} else {
			// The pipe is created with a +1 on the waitgroup pseudo counter
			// so that it immediately waits. Subsequently, every message created
			// is incremented in the counter in pipe.newMessage(), and when it's'
			// processed (or ignored when a campaign is paused or cancelled),
			// the count is's reduced in worker().
			//
			// This marks down the original non-message +1, causing the waitgroup
			// to be released and the pipe to end, triggering the pg.Wait()
			// in newPipe() that calls pipe.cleanup().
			p.wg.Done()
		}
	}
}

// CacheTpl caches a template for ad-hoc use. This is currently only used by tx templates.
func (m *Manager) CacheTpl(id int, tpl *models.Template) {
	if body, atts := m.ApplyInlineImages(tpl.Body); len(atts) > 0 {
		tpl.Body = body
		tpl.Attachments = atts
		if err := tpl.Compile(m.GenericTemplateFuncs()); err != nil {
			m.log.Printf("error recompiling tx template %d after inline image: %v", id, err)
			return
		}
	}

	m.tplsMut.Lock()
	m.tpls[id] = tpl
	m.tplsMut.Unlock()
}

// DeleteTpl deletes a cached template.
func (m *Manager) DeleteTpl(id int) {
	m.tplsMut.Lock()
	delete(m.tpls, id)
	m.tplsMut.Unlock()
}

// GetTpl returns a cached template.
func (m *Manager) GetTpl(id int) (*models.Template, error) {
	m.tplsMut.RLock()
	tpl, ok := m.tpls[id]
	m.tplsMut.RUnlock()

	if !ok {
		return nil, fmt.Errorf("template %d not found", id)
	}

	return tpl, nil
}

// TemplateFuncs returns the template functions to be applied into
// compiled campaign templates.
func (m *Manager) TemplateFuncs(c *models.Campaign) template.FuncMap {
	f := template.FuncMap{
		"TrackLink": m.trackMessageLink,
		"TrackView": m.trackMessageView,
		"UnsubscribeURL": func(msg *CampaignMessage) string {
			return msg.unsubURL
		},
		"ManageURL": func(msg *CampaignMessage) string {
			return msg.unsubURL + "?manage=true"
		},
		"OptinURL": func(msg *CampaignMessage) string {
			// Add list IDs.
			// TODO: Show private lists list on optin e-mail
			return fmt.Sprintf(m.cfg.OptinURL, msg.Subscriber.UUID, "")
		},
		"MessageURL": func(msg *CampaignMessage) string {
			return fmt.Sprintf(m.cfg.MessageURL, c.UUID, msg.Subscriber.UUID)
		},
		"ArchiveURL": func() string {
			return m.cfg.ArchiveURL
		},
		"RootURL": func() string {
			return m.cfg.RootURL
		},
	}

	maps.Copy(f, m.tplFuncs)

	return f
}

func (m *Manager) GenericTemplateFuncs() template.FuncMap {
	return m.tplFuncs
}

// StopCampaign marks a running campaign as stopped so that all its queued messages are ignored.
func (m *Manager) StopCampaign(id int) {
	m.pipesMut.RLock()
	if p, ok := m.pipes[id]; ok {
		p.Stop(false)
	}
	m.pipesMut.RUnlock()
}

// SendLimits is what the sender does when sending fails or goes fast (AXM, LST-127): the number of
// errors that pauses a campaign (0: never), and the send limit of the sliding window (on, how many
// mails per how long).
func (m *Manager) SendLimits() (maxErrors int, window bool, rate int, every time.Duration) {
	on := m.cfg.SlidingWindow && m.cfg.SlidingWindowRate > 0 && m.cfg.SlidingWindowDuration.Seconds() > 1
	return m.cfg.MaxSendErrors, on, m.cfg.SlidingWindowRate, m.cfg.SlidingWindowDuration
}

// SendRun is the ID of the run that sends campaign id in this app now, "" when none (AXM, LST-127):
// the run whose skip records are not yet closed because it is sending.
func (m *Manager) SendRun(id int) string {
	m.pipesMut.RLock()
	defer m.pipesMut.RUnlock()
	if p, ok := m.pipes[id]; ok {
		return p.skips.run
	}
	return ""
}

// Close closes and exits the campaign manager.
//
// AXM (LST-20): it first stops the running campaigns the way a pause does, waits for
// the messages that are with a messenger, and saves the send records, the checkpoints
// and the sent counts, so that the next start continues exactly where this one stopped.
// The campaigns stay 'running' in the DB.
func (m *Manager) Close() {
	m.closing.Store(true)
	pipes := m.stopPipes()

	deadline := time.Now().Add(m.drainWait)
	for m.inflight.Load() > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if n := m.inflight.Load(); n > 0 {
		m.log.Printf("%d campaign messages were still being sent when closing. they may be sent again on the next start", n)
	}

	// AXM (LST-20): nextPipes is not closed any more. The reader loop in Run() puts a
	// pipe back on it after every batch and would panic on a closed channel in the
	// middle of this shutdown. The loop stops reading on the closing mark instead.
	close(m.msgQ)

	// Write the send records that are still queued. The caller closes the DB next.
	if m.sends != nil && !m.sends.flush(1500*time.Millisecond) {
		m.log.Printf("error recording campaign sends: queued send records were not written before closing")
	}

	for _, p := range pipes {
		// AXM (LST-127): and the end of the run's record of the people it skipped.
		p.save(skipWriteFinal)
	}
	if len(pipes) > 0 {
		m.log.Printf("stopped %d running campaigns for closing. they continue on the next start", len(pipes))
	}

	if m.store != nil {
		m.store.ReleaseCampaignLock()
	}
}

// stopPipes marks every campaign that is being processed as stopped, like a pause does,
// and returns them (AXM, LST-20). Queued messages of a stopped campaign are dropped,
// which leaves them above the checkpoint, and its cleanup() does not finish the campaign.
func (m *Manager) stopPipes() []*pipe {
	m.pipesMut.RLock()
	defer m.pipesMut.RUnlock()

	out := make([]*pipe, 0, len(m.pipes))
	for _, p := range m.pipes {
		p.Stop(false)
		out = append(out, p)
	}
	return out
}

// saveProgress is a blocking function that saves the checkpoint and the sent count of
// every campaign that is being processed, at an interval (AXM, LST-20). After the app
// is killed, a campaign continues from the checkpoint that was saved last, and the
// send records above it tell who was already sent.
func (m *Manager) saveProgress(every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()

	for range t.C {
		if m.closing.Load() {
			return
		}

		m.pipesMut.RLock()
		pipes := make([]*pipe, 0, len(m.pipes))
		for _, p := range m.pipes {
			pipes = append(pipes, p)
		}
		m.pipesMut.RUnlock()

		for _, p := range pipes {
			p.saveProgress()
		}
	}
}

// holdCampaignLock reports whether this instance may send campaigns now (AXM, LST-20).
// A campaign continues from its saved checkpoint, so two instances that both process
// campaigns, like the old and the new one during a redeploy, would send every message
// twice. The store's lock lets one instance in. When the lock is lost, the campaigns
// that are being processed here are stopped and continue once it is held again.
func (m *Manager) holdCampaignLock() bool {
	held, err := m.store.HoldCampaignLock()
	if held {
		if m.lockWaiting {
			m.log.Printf("this instance sends campaigns now")
		}
		m.lockHeld, m.lockWaiting = true, false
		return true
	}

	if m.lockHeld {
		m.lockHeld = false
		n := len(m.stopPipes())
		m.log.Printf("lost the campaign sending lock (%v). stopped %d running campaigns. they continue when the lock is held again", err, n)
		return false
	}

	if !m.lockWaiting {
		m.lockWaiting = true
		if err != nil {
			m.log.Printf("error taking the campaign sending lock: %v. no campaign is sent until it is held", err)
		} else {
			m.log.Printf("another instance is sending campaigns. this one starts when that one stops")
		}
	}
	return false
}

// scanCampaigns is a blocking function that periodically scans the data source
// for campaigns to process and dispatches them to the manager. It feeds campaigns
// into nextPipes.
func (m *Manager) scanCampaigns(tick time.Duration) {
	t := time.NewTicker(tick)
	defer t.Stop()

	// Periodically scan the data source for campaigns to process.
	for range t.C {
		// AXM (LST-20): nothing is started while closing, or while another
		// instance is the one sending campaigns.
		if m.closing.Load() {
			return
		}
		if !m.holdCampaignLock() {
			continue
		}

		campaigns, err := m.nextCampaigns()
		if err != nil {
			m.log.Printf("error fetching campaigns: %v", err)
			continue
		}

		for _, c := range campaigns {
			// Create a new pipe that'll handle this campaign's states.
			p, err := m.newPipe(c)
			if err != nil {
				m.log.Printf("error processing campaign (%s): %v", c.Name, err)
				continue
			}
			m.log.Printf("start processing campaign (%s)", c.Name)

			// If subscriber processing is busy, move on. Blocking and waiting
			// can end up in a race condition where the waiting campaign's
			// state in the data source has changed.
			select {
			case m.nextPipes <- p:
			default:
				// If the queue is full for any reason, stop the pipe and release it.
				// The cleanup() records the state in DB and scanCampaigns() picks it up
				// at a later point.
				p.Stop(false)
				p.wg.Done()
			}
		}
	}
}

// worker is a blocking function that perpetually listents to events (message) on different
// queues and processes them.
func (m *Manager) worker() {
	// Counter to keep track of the message / sec rate limit.
	numMsg := 0
	for {
		select {
		// Campaign message.
		case msg, ok := <-m.campMsgQ:
			if !ok {
				return
			}

			// If the campaign has ended or stopped, ignore the message.
			if msg.pipe != nil && msg.pipe.stopped.Load() {
				// Reduce the message counter on the pipe.
				msg.pipe.wg.Done()
				continue
			}

			// Pause on hitting the message rate.
			if numMsg >= m.cfg.MessageRate {
				time.Sleep(time.Second)
				numMsg = 0
			}
			numMsg++

			// AXM (LST-20): from here on the message counts as being with the
			// messenger, and Close() waits for it. The stop mark is looked at
			// once more after counting, so that a message is either dropped
			// here or seen by Close().
			m.inflight.Add(1)
			if msg.pipe != nil && msg.pipe.stopped.Load() {
				m.inflight.Add(-1)
				msg.pipe.wg.Done()
				continue
			}

			// Outgoing message.
			out := m.outMessage(&msg)

			// AXM (LST-108): the tenant goes with the message if the switch is on now, at the moment
			// it is handed to the messenger. This line stays right before Push.
			out.AxmSESTenant = m.sesTenantFor(msg.Campaign)

			// Push the message to the messenger.
			err := m.messengers[msg.Campaign.Messenger].Push(out)
			if err != nil {
				m.log.Printf("error sending message in campaign %s: subscriber %d%s: %v", msg.Campaign.Name, msg.Subscriber.ID, sesTenantLog(out.AxmSESTenant), err)
			}

			// Increment the send rate or the error counter if there was an error.
			if msg.pipe != nil {
				// AXM: record who was sent this campaign. This only queues the
				// record, so it can neither wait nor fail. It is queued before
				// the message is marked as done so that the campaign's cleanup
				// never runs ahead of its last record.
				if err == nil && m.sends != nil {
					m.sends.add(msg.Campaign.ID, msg.Subscriber.ID)
				}

				// AXM (LST-20): settle the message for the checkpoint and count
				// it before it is marked as done, so that the campaign's cleanup
				// saves both. Upstream kept the highest subscriber ID that was
				// sent, with a load and a store that two workers could interleave,
				// and counted the message after marking it as done.
				// AXM (LST-127): with why it was refused, for the record of who was skipped.
				if err == nil {
					msg.pipe.prog.done(msg.Subscriber.ID, true)
				} else {
					msg.pipe.prog.doneWith(msg.Subscriber.ID, false, sendReason(err))
				}
				if err == nil {
					msg.pipe.sent.Add(1)
					msg.pipe.rate.Incr(1)
				} else {
					// Settle the error threshold before releasing cleanup. The
					// last message may be the one that pauses the campaign.
					msg.pipe.OnError()
				}

				// Test seam (AXM, LST-25): the point where the campaign's cleanup
				// may start. Always nil in the app.
				if msg.pipe.beforeDone != nil {
					msg.pipe.beforeDone(msg.pipe, msg.Subscriber.ID)
				}

				// Mark the message as done.
				msg.pipe.wg.Done()
			}
			m.inflight.Add(-1)

		// Arbitrary message.
		case msg, ok := <-m.msgQ:
			if !ok {
				return
			}

			// Push the message to the messenger.
			if err := m.messengers[msg.Messenger].Push(msg); err != nil {
				m.log.Printf("error sending message '%s': %v", msg.Subject, err)
			}
		}
	}
}

// outMessage is the message a worker hands to the messenger for a campaign message, but for the
// SES tenant, which is decided at the moment it is handed over. AXM (LST-126): the size check
// measures the message made here.
func (m *Manager) outMessage(msg *CampaignMessage) models.Message {
	out := models.Message{
		From:        msg.from,
		To:          []string{msg.to},
		Subject:     msg.subject,
		ContentType: msg.Campaign.ContentType,
		Body:        msg.body,
		AltBody:     msg.altBody,
		Subscriber:  msg.Subscriber,
		Campaign:    msg.Campaign,
		Attachments: msg.Campaign.Attachments,
	}

	h := textproto.MIMEHeader{}
	h.Set(models.EmailHeaderCampaignUUID, msg.Campaign.UUID)
	h.Set(models.EmailHeaderSubscriberUUID, msg.Subscriber.UUID)

	// Attach List-Unsubscribe headers?
	if m.cfg.UnsubHeader {
		h.Set("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
		h.Set("List-Unsubscribe", `<`+msg.unsubURL+`>`)
	}

	// Attach any custom headers.
	for _, set := range msg.headers {
		for hdr, val := range set {
			h.Add(hdr, val)
		}
	}

	if m.cfg.SenderPolicyEnabled && msg.Campaign.ReplyTo != "" && (msg.Campaign.Messenger == "email" || strings.HasPrefix(msg.Campaign.Messenger, "email-")) {
		replyTo := msg.Campaign.ReplyTo
		if address, err := mail.ParseAddress(replyTo); err == nil && address.Name != "" {
			replyTo = address.String()
		}
		h.Set("Reply-To", replyTo)
	}
	// Set the headers.
	out.Headers = h
	return out
}

// nextCampaigns discovers campaigns without taking any sent counts. The periodic
// progress saver, cleanup and Close own those counts, so even a query that commits
// and then fails while reading rows cannot lose or replay a sent increment.
func (m *Manager) nextCampaigns() ([]*models.Campaign, error) {
	m.pipesMut.RLock()
	// The query needs an empty slice rather than NULL when no campaigns run.
	ids := make([]int64, 0, len(m.pipes))
	for _, p := range m.pipes {
		ids = append(ids, int64(p.camp.ID))
	}
	m.pipesMut.RUnlock()

	// AXM (LST-126): the size of the mail of each campaign that is due is checked before it is
	// started, and only the versions that were checked are started.
	cs, ok := m.store.(CandidateStore)
	if !ok {
		return m.store.NextCampaigns(ids)
	}
	cands, err := cs.NextCampaignCandidates(ids)
	if err != nil {
		return nil, err
	}
	versions := make([]string, 0, len(cands))
	for _, c := range cands {
		if m.checkCandidate(c) {
			versions = append(versions, fmt.Sprintf("%d:%s", c.ID, c.AxmRowVersion))
		}
	}
	if len(versions) == 0 {
		return nil, nil
	}
	return cs.NextCampaignsChecked(ids, versions)
}

// trackLink register a URL and return its UUID to be used in message templates
// for tracking links.
func (m *Manager) trackLink(url, campUUID, subUUID string) string {
	if m.cfg.DisableTracking {
		return url
	}

	m.linksMut.RLock()
	if uu, ok := m.links[url]; ok {
		m.linksMut.RUnlock()
		return fmt.Sprintf(m.cfg.LinkTrackURL, uu, campUUID, subUUID)
	}
	m.linksMut.RUnlock()

	// Register link.
	uu, err := m.store.CreateLink(url)
	if err != nil {
		m.log.Printf("error registering tracking for link '%s': %v", url, err)

		// If the registration fails, fail over to the original URL.
		return url
	}

	m.linksMut.Lock()
	m.links[url] = uu
	m.linksMut.Unlock()

	return fmt.Sprintf(m.cfg.LinkTrackURL, uu, campUUID, subUUID)
}

// sendNotif sends a notification to registered admin e-mails.
func (m *Manager) sendNotif(c *models.Campaign, status, reason string) error {
	var (
		subject = fmt.Sprintf("%s: %s", cases.Title(language.Und).String(status), c.Name)
		data    = map[string]any{
			"ID":     c.ID,
			"Name":   c.Name,
			"Status": status,
			"Sent":   c.Sent,
			"ToSend": c.ToSend,
			"Reason": reason,
		}
	)

	return m.fnNotify(subject, data)
}

// makeGnericFuncMap returns a generic template func map with custom template
// functions and sprig template functions.
func (m *Manager) makeGnericFuncMap() template.FuncMap {
	funcs := template.FuncMap{
		"Date": func(layout string) string {
			if layout == "" {
				layout = time.ANSIC
			}
			return time.Now().Format(layout)
		},
		"L": func() *i18n.I18n {
			return m.i18n
		},
		"Safe": func(safeHTML string) template.HTML {
			return template.HTML(safeHTML)
		},
	}

	// Copy spring functions.
	sprigFuncs := sprig.GenericFuncMap()
	delete(sprigFuncs, "env")
	delete(sprigFuncs, "expandenv")
	delete(sprigFuncs, "getHostByName")

	maps.Copy(funcs, sprigFuncs)

	// AXM (LST-22): attribute numbers reach templates as models.Number.
	numberFuncs(funcs)

	return funcs
}

// AttachMedia loads the campaign's media before its messages are rendered, as a send
// does (AXM LST-44: a test send rendered its first message without them and the rest
// with them, since pushing the first one attached them to the shared campaign).
func (m *Manager) AttachMedia(c *models.Campaign) error {
	return m.attachMedia(c)
}

// attachMedia loads any media/attachments from the media store and attaches
// the byte blobs to the campaign. Inline attachments are skipped as they're
// loaded earlier by LoadInlineImages().
func (m *Manager) attachMedia(c *models.Campaign) error {
	return m.attachMediaWith(c, m.store.GetAttachment)
}

// attachMediaWith is attachMedia with the function that reads a media file (AXM, LST-126: the
// size check reads only the sizes).
func (m *Manager) attachMediaWith(c *models.Campaign, get func(mediaID int) (models.Attachment, error)) error {
	// Already loaded if any non-inline attachment is present.
	for _, a := range c.Attachments {
		if !a.IsInline {
			return nil
		}
	}

	for _, mid := range []int64(c.MediaIDs) {
		a, err := get(int(mid))
		if err != nil {
			return fmt.Errorf("error fetching attachment %d on campaign %s: %v", mid, c.Name, err)
		}
		c.Attachments = append(c.Attachments, a)
	}

	return nil
}

// LoadInlineImages resolves any <img ... data-embed ...> tags in the campaign
// body and template body one time before CompileTemplate.
func (m *Manager) LoadInlineImages(c *models.Campaign) error {
	return m.loadInlineImagesWith(c, m.store.GetInlineAttachmentByFilename)
}

// loadInlineImagesWith is LoadInlineImages with the function that reads an image (AXM, LST-126:
// the size check reads only the sizes).
func (m *Manager) loadInlineImagesWith(c *models.Campaign, get func(filename string) (models.Attachment, string, error)) error {
	if c.ContentType == models.CampaignContentTypePlain {
		return nil
	}

	cidCache := make(map[string]string)
	body, atts := m.applyInlineImagesWith(c.Body, cidCache, get)
	c.Body = body

	// AXM (LST-44): a visual campaign does not use the template (CompileTemplate), so its
	// images are not embedded. The send reads the default template for a visual
	// campaign without one and attached its unseen images, unlike a test send; the
	// attachments are visible to templates (.Campaign.Attachments).
	if c.ContentType != models.CampaignContentTypeVisual {
		tplBody, tplAtts := m.applyInlineImagesWith(c.TemplateBody, cidCache, get)
		c.TemplateBody = tplBody
		atts = append(atts, tplAtts...)
	}

	c.Attachments = append(c.Attachments, atts...)
	return nil
}

// ApplyInlineImages scans body for <img ... data-embed ...> tags, resolves
// each unique src filename to a media item, attaches it as an inline part, and
// rewrites the matched img src to cid.
func (m *Manager) ApplyInlineImages(body string) (string, []models.Attachment) {
	return m.applyInlineImages(body, make(map[string]string))
}

func (m *Manager) applyInlineImages(body string, cache map[string]string) (string, []models.Attachment) {
	return m.applyInlineImagesWith(body, cache, m.store.GetInlineAttachmentByFilename)
}

func (m *Manager) applyInlineImagesWith(body string, cache map[string]string, get func(filename string) (models.Attachment, string, error)) (string, []models.Attachment) {
	if !strings.Contains(body, attribInlineEmbed) {
		return body, nil
	}

	var atts []models.Attachment
	out := reInlineImage.ReplaceAllStringFunc(body, func(tag string) string {
		src := extractSrc(tag)
		if src == "" || strings.HasPrefix(strings.ToLower(src), "cid:") {
			return tag
		}

		fname := filenameFromSrc(src)
		if fname == "" {
			return tag
		}

		cid, ok := cache[src]
		if !ok {
			if a, c, err := get(fname); err == nil {
				atts = append(atts, a)
				cid = c
			} else {
				m.log.Printf("inline image %q not embedded: %v", src, err)
			}
			cache[src] = cid
		}
		if cid == "" {
			return tag
		}
		return reImgSrc.ReplaceAllString(tag, `${1}src="cid:`+cid+`"`)
	})

	return out, atts
}

// MakeContentID returns a standard `Content-ID` value (without  the angle brackets).
func MakeContentID(key string) string {
	sum := sha1.Sum([]byte(key))
	return hex.EncodeToString(sum[:8]) + "@email"
}

// filenameFromSrc extracts a media filename from an <img src> value (ignoring
// any URLs and just capturing the filename.
func filenameFromSrc(src string) string {
	if src == "" {
		return ""
	}
	p := src
	if u, err := url.Parse(src); err == nil && u.Path != "" {
		p = u.Path
	}
	return path.Base(p)
}

// MakeAttachmentHeader returns a textproto.MIMEHeader for an email
// attachment. Default encoding is base64  and contentType is application/octet-stream.
func MakeAttachmentHeader(filename, encoding, contentType string) textproto.MIMEHeader {
	return makeAttachmentHeader("attachment", filename, encoding, contentType, "")
}

// MakeInlineAttachmentHeader returns a textproto.MIMEHeader for an inline
// image attachment referenced from the HTML body via a cid URL.
func MakeInlineAttachmentHeader(filename, encoding, contentType, contentID string) textproto.MIMEHeader {
	return makeAttachmentHeader("inline", filename, encoding, contentType, contentID)
}

func makeAttachmentHeader(disposition, filename, encoding, contentType, contentID string) textproto.MIMEHeader {
	if encoding == "" {
		encoding = "base64"
	}

	// AXM (LST-124): the file name goes in as a MIME parameter value, never pasted into the
	// header. Names with tspecials or spaces are quoted (RFC 2045/2183), non-ASCII names are sent
	// as RFC 2231 UTF-8 (name*=utf-8''...), and a name too long for one SMTP line is split into
	// RFC 2231 continuations. A bare "filename=[...]" made SES refuse every mail of campaigns
	// #134/#136 (2026-12-16).
	typ, params := axmAttachmentMediaType(contentType)
	params["name"] = filename

	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", axmFormatHeaderValue("Content-Disposition", disposition, map[string]string{"filename": filename}))
	h.Set("Content-Type", axmFormatHeaderValue("Content-Type", typ, params))
	h.Set("Content-Transfer-Encoding", encoding)
	if contentID != "" {
		h.Set("Content-ID", "<"+contentID+">")
	}
	return h
}

// axmAttachmentMediaType splits the given attachment content type into its media type and its
// parameters, without any name parameter (the caller sets it). A content type that cannot be
// read falls back to application/octet-stream; one with unreadable parameters keeps its type.
func axmAttachmentMediaType(contentType string) (string, map[string]string) {
	params := map[string]string{}
	typ, p, err := mime.ParseMediaType(contentType)
	switch {
	case err == nil:
		for k, v := range p {
			if k != "name" {
				params[k] = v
			}
		}
	case errors.Is(err, mime.ErrInvalidMediaParameter) && typ != "":
	default:
		typ = ""
	}
	// A media type is at most 127+1+127 characters (RFC 6838 4.2); parameter names are kept short
	// enough that every parameter fits on a line of its own.
	if typ == "" || !strings.Contains(typ, "/") || len(typ) > 255 {
		typ = "application/octet-stream"
	}
	for k := range params {
		if len(k) > 127 {
			delete(params, k)
		}
	}
	return typ, params
}

const (
	// axmHeaderLineMax is the longest line SMTP and RFC 5322 allow, without CRLF
	// (RFC 5321 4.5.3.1.6, RFC 5322 2.1.1).
	axmHeaderLineMax = 998
	// axmHeaderLineFold is the line length RFC 5322 2.1.1 asks for: parameters are folded onto
	// their own lines beyond it.
	axmHeaderLineFold = 78
)

// axmFormatHeaderValue writes the value of the header key: typ (a media type or a disposition)
// and its parameters, sorted by name like mime.FormatMediaType. A parameter that does not fit on
// the current line starts a folded line (CRLF + space), so every physical line of "key: value"
// stays within axmHeaderLineMax.
func axmFormatHeaderValue(key, typ string, params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString(typ)
	line := len(key) + 2 + len(typ)
	for _, k := range keys {
		for _, s := range axmParamSegments(k, params[k]) {
			// "; " + s, and room for the ";" that a following parameter puts at the line end.
			if line+2+len(s)+1 <= axmHeaderLineFold {
				b.WriteString("; ")
				line += 2 + len(s)
			} else {
				b.WriteString(";\r\n ")
				line = 1 + len(s)
			}
			b.WriteString(s)
		}
	}
	return b.String()
}

// axmParamSegments returns the parameter k=v as written by mime.FormatMediaType: a token, a
// quoted string or the RFC 2231 extended form (k*= with charset utf-8 and percent-encoded octets).
// When that does not fit on one folded line within axmHeaderLineMax, it is split into RFC 2231
// continuations (k*0*=, k*1*=, ... for the extended form, k*0="...", k*1="...", ... for a quoted
// string), each short enough for a line of axmHeaderLineFold. mime.ParseMediaType and other
// RFC 2231 readers join them back into the same value.
func axmParamSegments(k, v string) []string {
	one := mime.FormatMediaType("x/x", map[string]string{k: v})
	if one == "" {
		return nil
	}
	one = strings.TrimPrefix(one, "x/x; ")
	if 1+len(one)+1 <= axmHeaderLineMax {
		return []string{one}
	}
	k = strings.ToLower(k)

	// The value as atoms that a split must not cut: a percent-encoded octet or a quoted-string
	// escape pair stays whole.
	encoded := strings.IndexFunc(v, func(r rune) bool { return (r < ' ' && r != '\t') || r > '~' }) >= 0
	var atoms []string
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case encoded && (c <= ' ' || c >= 0x7f || strings.IndexByte("*'%()<>@,;:\\\"/[]?=", c) >= 0):
			atoms = append(atoms, fmt.Sprintf("%%%02X", c))
		case !encoded && (c == '"' || c == '\\'):
			atoms = append(atoms, "\\"+string(c))
		default:
			atoms = append(atoms, string(c))
		}
	}

	var (
		out   []string
		chunk strings.Builder
	)
	prefix := func(n int) (string, string) {
		switch {
		case encoded && n == 0:
			return k + "*0*=utf-8''", ""
		case encoded:
			return fmt.Sprintf("%s*%d*=", k, n), ""
		default:
			return fmt.Sprintf("%s*%d=\"", k, n), "\""
		}
	}
	pre, post := prefix(0)
	for _, a := range atoms {
		// " " + pre + chunk + post + ";" on a line of its own.
		if chunk.Len() > 0 && 1+len(pre)+chunk.Len()+len(a)+len(post)+1 > axmHeaderLineFold {
			out = append(out, pre+chunk.String()+post)
			chunk.Reset()
			pre, post = prefix(len(out))
		}
		chunk.WriteString(a)
	}
	return append(out, pre+chunk.String()+post)
}

func extractSrc(tag string) string {
	m := reImgSrc.FindStringSubmatch(tag)
	if len(m) == 0 {
		return ""
	}
	if m[2] != "" {
		return m[2]
	}
	return m[3]
}
