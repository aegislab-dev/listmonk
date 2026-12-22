package manager

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/knadh/listmonk/models"
	"github.com/paulbellamy/ratecounter"
)

type pipe struct {
	camp       *models.Campaign
	rate       *ratecounter.RateCounter
	wg         *sync.WaitGroup
	sent       atomic.Int64
	errors     atomic.Uint64
	stopped    atomic.Bool
	withErrors atomic.Bool

	// AXM (LST-20). readID is the subscriber ID that this run has read up to. Only the
	// reader loop in Run() touches it. prog keeps the checkpoint, which trails readID
	// by the messages that are queued or being sent. alreadySent holds the subscribers
	// above the checkpoint that an earlier run already sent the campaign to.
	readID      int
	prog        *progress
	alreadySent map[int]struct{}

	// beforeDone, when set by a test, is called by the worker right before it marks a
	// message of the pipe as done (AXM, LST-25).
	beforeDone func(p *pipe, subID int)

	// saved is the checkpoint that was last written to the store.
	saveMut sync.Mutex
	saved   int

	// AXM (LST-127): the people the send passes over without a mail (see axm_send_skips.go).
	// skipMu guards skips.rendered and skips.causes; saveMut the rest.
	skipMu sync.Mutex
	skips  pipeSkips

	// AXM (LST-126): the size of the first message that was over the limit, and when it was
	// found. The reader loop stops there and cleanup() pauses the campaign for it.
	sizeBlock *MessageSize
	sizeAt    time.Time

	m *Manager
}

// newPipe adds a campaign to the process queue.
func (m *Manager) newPipe(c *models.Campaign) (*pipe, error) {
	// Validate messenger.
	if _, ok := m.messengers[c.Messenger]; !ok {
		m.store.UpdateCampaignStatus(c.ID, models.CampaignStatusCancelled)
		return nil, fmt.Errorf("unknown messenger %s on campaign %s", c.Messenger, c.Name)
	}

	// Resolve any inline images before compiling the template.
	if err := m.LoadInlineImages(c); err != nil {
		return nil, err
	}

	// Load the template.
	if err := c.CompileTemplate(m.TemplateFuncs(c)); err != nil {
		return nil, err
	}

	// Load any media/attachments.
	if err := m.attachMedia(c); err != nil {
		return nil, err
	}

	// AXM (LST-126): the size of the mail with the files as read now, before anyone is read. One
	// over the limit is not started: it goes back to a draft (never started) or is paused. c is
	// the campaign as it was found, before next-campaigns marked it running.
	size, err := m.checkPrepared(c)
	if err != nil {
		return nil, err
	}
	if size.Exceeded {
		m.blockForSize(c, SizePhaseBeforeSend, size, time.Now(), statusBeforeStart(c), []string{models.CampaignStatusRunning}, "")
		return nil, fmt.Errorf("campaign %s: %w (%d bytes, limit %d)", c.Name, ErrMessageTooLarge, size.Estimated, size.Limit)
	}

	// AXM (LST-20): the campaign continues after its checkpoint. Find out who above
	// the checkpoint already got it.
	alreadySent, err := m.sentAfterCheckpoint(c)
	if err != nil {
		return nil, err
	}

	// Add the campaign to the active map.
	p := &pipe{
		camp: c,
		rate: ratecounter.NewRateCounter(time.Minute),
		wg:   &sync.WaitGroup{},
		m:    m,

		readID:      c.LastSubscriberID,
		prog:        newProgress(c.LastSubscriberID),
		alreadySent: alreadySent,
		saved:       c.LastSubscriberID,
		// The first skips of a run are recorded at the first save after them (lastWrite zero), so
		// that a run cut off later is known to have skipped someone; then at most every
		// SkipRecordEvery.
		skips: pipeSkips{run: newRunID()},
	}

	// Increment the waitgroup so that Wait() blocks immediately. This is necessary
	// as a campaign pipe is created first and subscribers/messages under it are
	// fetched asynchronolusly later. The messages each add to the wg and that
	// count is used to determine the exhaustion/completion of all messages.
	p.wg.Add(1)

	go func() {
		// Wait for all the messages in the campaign to be processed
		// (successfully or skipped after errors or cancellation).
		p.wg.Wait()

		p.cleanup()
	}()

	m.pipesMut.Lock()
	m.pipes[c.ID] = p

	// AXM (LST-20): Close() has stopped the pipes that existed when it was called.
	// One that is created after that starts out stopped.
	if m.closing.Load() {
		p.Stop(false)
	}
	m.pipesMut.Unlock()
	return p, nil
}

// NextSubscribers processes the next batch of subscribers in a given campaign.
// It returns a bool indicating whether any subscribers were processed
// in the current batch or not. A false indicates that all subscribers
// have been processed, or that a campaign has been paused or cancelled.
func (p *pipe) NextSubscribers() (bool, error) {
	// Fetch the next batch of subscribers from a 'running' campaign.
	// AXM (LST-20): after the position this run has read up to. The fetch no longer
	// moves the campaign's checkpoint in the DB.
	subs, err := p.m.store.NextSubscribers(p.camp.ID, p.readID, p.m.cfg.BatchSize)

	// AXM (LST-25): the campaign was paused or cancelled while this pipe was being
	// picked up or read. Stop the pipe without finishing the campaign. Reading
	// nothing used to mean "done", and a campaign that was resumed right after was
	// finished with its recipients unsent. The next scan picks it up if it runs.
	if errors.Is(err, ErrCampaignNotRunning) {
		p.Stop(false)
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("error fetching campaign subscribers (%s): %v", p.camp.Name, err)
	}

	// There are no subscribers from the query. Either all subscribers on the campaign
	// have been processed, or the campaign has changed from 'running' to 'paused' or 'cancelled'.
	if len(subs) == 0 {
		return false, nil
	}

	// Is there a sliding window limit configured?
	hasSliding := p.m.cfg.SlidingWindow &&
		p.m.cfg.SlidingWindowRate > 0 &&
		p.m.cfg.SlidingWindowDuration.Seconds() > 1

	// AXM (LST-20): the batch is in ascending subscriber ID order.
	p.readID = subs[len(subs)-1].ID

	// Push messages.
	for _, s := range subs {
		// AXM (LST-20): an earlier run of the campaign already sent this subscriber.
		if _, ok := p.alreadySent[s.ID]; ok {
			continue
		}

		msg, err := p.newMessage(s)
		if se := (*sizeError)(nil); errors.As(err, &se) {
			// AXM (LST-126): this message is over the size limit. Nothing more is read or queued,
			// this subscriber and the ones after stay unsent, the messages already queued go out,
			// and cleanup() pauses the campaign. Not a render error: those skip one subscriber.
			p.sizeBlock, p.sizeAt = &se.size, time.Now()
			p.m.log.Printf("campaign (%s): the message to subscriber %d is %d bytes, over the limit of %d bytes. stopping the campaign",
				p.camp.Name, s.ID, se.size.Estimated, se.size.Limit)
			return false, nil
		}
		if err != nil {
			p.m.log.Printf("error rendering message (%s) (%s): %v", p.camp.Name, s.Email, err)
			// AXM (LST-127): counted once the campaign will not read this subscriber again.
			p.noteRenderSkip(s.ID, err)
			continue
		}

		// Push the message to the queue while blocking and waiting until
		// the queue is drained.
		p.m.campMsgQ <- msg

		// Check if the sliding window is active.
		if hasSliding {
			diff := time.Since(p.m.slidingStart)

			// Window has expired. Reset the clock.
			if diff >= p.m.cfg.SlidingWindowDuration {
				p.m.slidingStart = time.Now()
				p.m.slidingCount = 0
			}

			// Have the messages exceeded the limit?
			p.m.slidingCount++
			if p.m.slidingCount >= p.m.cfg.SlidingWindowRate {
				wait := p.m.cfg.SlidingWindowDuration - diff

				p.m.log.Printf("messages exceeded (%d) for the window (%v since %s). Sleeping for %s.",
					p.m.slidingCount,
					p.m.cfg.SlidingWindowDuration,
					p.m.slidingStart.Format(time.RFC822Z),
					wait.Round(time.Second)*1)

				p.m.slidingCount = 0
				time.Sleep(wait)
			}
		}
	}

	return true, nil
}

// OnError keeps track of the number of errors that occur while sending messages
// and pauses the campaign if the error threshold is met.
func (p *pipe) OnError() {
	if p.m.cfg.MaxSendErrors < 1 {
		return
	}

	// If the error threshold is met, pause the campaign.
	count := p.errors.Add(1)
	if int(count) < p.m.cfg.MaxSendErrors {
		return
	}

	p.Stop(true)
	p.m.log.Printf("error count exceeded %d. pausing campaign %s%s", p.m.cfg.MaxSendErrors, p.camp.Name, sesTenantLog(p.camp.AxmSESTenant))
}

// Stop "marks" a campaign as stopped. It doesn't actually stop the processing
// of messages. That happens when every queued message in the campaign is processed,
// marking .wg, the waitgroup counter as done. That triggers cleanup().
func (p *pipe) Stop(withErrors bool) {
	// Already stopped.
	if p.stopped.Load() {
		return
	}

	if withErrors {
		p.withErrors.Store(true)
	}

	p.stopped.Store(true)
}

// newMessage returns a campaign message while internally incrementing the
// number of messages in the pipe wait group so that the status of every
// message can be atomically tracked.
func (p *pipe) newMessage(s models.Subscriber) (CampaignMessage, error) {
	msg, err := p.m.NewCampaignMessage(p.camp, s)
	if err != nil {
		return msg, err
	}

	// AXM (LST-126): the size of this very message, before it counts in the pipe.
	if size, over := p.personalSize(&msg); over {
		return msg, &sizeError{size: size}
	}

	msg.pipe = p
	p.wg.Add(1)

	// AXM (LST-20): the checkpoint waits for this message from here on.
	p.prog.queued(s.ID)

	return msg, nil
}

// sizeError is a message over the size limit (AXM, LST-126).
type sizeError struct{ size MessageSize }

func (e *sizeError) Error() string {
	return fmt.Sprintf("message of %d bytes is over the size limit of %d bytes", e.size.Estimated, e.size.Limit)
}

func (e *sizeError) Unwrap() error { return ErrMessageTooLarge }

// sentAfterCheckpoint returns the subscribers above a campaign's checkpoint who already
// have a send record for it (AXM, LST-20). When a campaign is picked up again after a
// restart, a pause or a stop, it reads from the checkpoint, and messages that went out
// ahead of the checkpoint must not go out twice. An error means it is not known who
// was sent, and the campaign must not start.
func (m *Manager) sentAfterCheckpoint(c *models.Campaign) (map[int]struct{}, error) {
	if m.sends == nil {
		return nil, nil
	}

	// The records of an earlier run in this process may still be queued.
	if !m.sends.flush(sentIDsFlushWait) {
		return nil, fmt.Errorf("send records are still being written. campaign %s starts once they are", c.Name)
	}

	ids, err := m.store.GetCampaignSentIDs(c.ID, c.LastSubscriberID)
	if err != nil {
		return nil, fmt.Errorf("error reading send records of campaign %s: %v", c.Name, err)
	}

	// An app that was killed did not save the count of its last moment, and the
	// campaign would end with fewer "sent" than recipients although everyone got it.
	// The records are per person, so raise the count to their number. It is never
	// lowered: a campaign can have fewer records than messages (records that could
	// not be written, a campaign that began before records existed).
	if n, err := m.store.CountCampaignSends(c.ID); err == nil && n > c.Sent {
		if err := m.store.UpdateCampaignCounts(c.ID, 0, n-c.Sent, 0); err != nil {
			m.log.Printf("error updating campaign counts (%s): %v", c.Name, err)
		} else {
			m.log.Printf("campaign (%s) sent count raised from %d to its %d send records", c.Name, c.Sent, n)
		}
	}

	if len(ids) == 0 {
		return nil, nil
	}

	out := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		out[id] = struct{}{}
	}
	m.log.Printf("campaign (%s) continues after subscriber %d. %d subscribers above it were already sent and are left out",
		c.Name, c.LastSubscriberID, len(out))
	return out, nil
}

// saveProgress writes the campaign's checkpoint and the number of messages sent since
// the last save to the store (AXM, LST-20). The periodic saver, cleanup() and
// Manager.Close() all go through it, so no count is written twice and the checkpoint
// in the store never moves back.
func (p *pipe) saveProgress() {
	p.save(skipWriteIfDue)
}

// save is saveProgress that records the skipped people as skips says (AXM, LST-127): once the
// checkpoint is in the store, the skips at or below it are confirmed, as the next run reads after
// it. The checkpoint goes first so that a crash in between counts fewer, never twice.
func (p *pipe) save(skips int) {
	p.saveMut.Lock()
	defer p.saveMut.Unlock()

	var (
		checkpoint = p.prog.get()
		sent       = p.sent.Swap(0)
	)
	if sent != 0 || checkpoint != p.saved {
		// The store leaves last_subscriber_id alone when it is given 0.
		lastID := 0
		if checkpoint != p.saved {
			lastID = checkpoint
		}
		if err := p.m.store.UpdateCampaignCounts(p.camp.ID, 0, int(sent), lastID); err != nil {
			p.sent.Add(sent)
			p.m.log.Printf("error updating campaign counts (%s): %v", p.camp.Name, err)
		} else {
			p.saved = checkpoint
		}
	}

	p.confirmSkips(p.saved, false)
	p.writeSkips(skips)
}

// endSkips records the rest of this run's skips when the run ends (AXM, LST-127). finished: the
// campaign was finished, so everyone it skipped is confirmed, above the checkpoint too.
func (p *pipe) endSkips(finished bool) {
	p.saveMut.Lock()
	defer p.saveMut.Unlock()
	p.confirmSkips(p.saved, finished)
	p.writeSkips(skipWriteFinal)
}

// logSendRecords logs, for a campaign that just finished, how many send records it has
// next to its sent and to-send counts. Fewer records than messages sent means records
// were lost. Fewer messages sent than there were to send means recipients were skipped,
// and the records tell which ones.
func (p *pipe) logSendRecords(c *models.Campaign) {
	if p.m.sends == nil {
		return
	}

	// Let the records of the last messages reach the DB first.
	if !p.m.sends.flush(5 * time.Second) {
		p.m.log.Printf("campaign (%s) send records are still being written", c.Name)
	}

	n, err := p.m.store.CountCampaignSends(c.ID)
	if err != nil {
		p.m.log.Printf("error counting send records of campaign (%s): %v", c.Name, err)
		return
	}

	p.m.log.Printf("campaign (%s) send records: %d recorded, %d sent, %d to send", c.Name, n, c.Sent, c.ToSend)
}

// cleanup finishes the campaign and updates the campaign status in the DB
// and also triggers a notification to the admin. This only triggers once
// a pipe's wg counter is fully exhausted, draining all messages in its queue.
func (p *pipe) cleanup() {
	defer func() {
		p.m.pipesMut.Lock()
		delete(p.m.pipes, p.camp.ID)
		p.m.pipesMut.Unlock()
	}()

	// Update campaign's 'sent count.
	// AXM (LST-20): and its checkpoint, which only covers subscribers the campaign is
	// done with. Upstream wrote the highest subscriber ID that was sent, and nothing
	// when no message had gone out, which left the read-ahead position in the DB.
	p.save(skipWriteNone)

	// AXM (LST-127): whichever way the run ends, the people it skipped are recorded, before the
	// pipe is let go (this runs before the deferred delete above).
	finished := false
	defer func() { p.endSkips(finished) }()

	// AXM (LST-126): a message was over the size limit. The campaign is paused for it, whatever
	// the error count, and the total and the limit are recorded.
	if p.sizeBlock != nil {
		p.m.blockForSize(p.camp, SizePhasePersonal, *p.sizeBlock, p.sizeAt, models.CampaignStatusPaused, []string{models.CampaignStatusRunning}, "")
		return
	}

	// The campaign was auto-paused due to errors.
	if p.withErrors.Load() {
		err := p.m.store.UpdateCampaignStatus(p.camp.ID, models.CampaignStatusPaused)
		if errors.Is(err, ErrCampaignNotRunning) {
			// AXM (LST-72): an operator cancelled or paused it meanwhile. That state stays and
			// is not reported as a pause after errors.
			p.m.log.Printf("campaign (%s) is no longer running, not setting it to %s", p.camp.Name, models.CampaignStatusPaused)
			return
		}
		if err != nil {
			p.m.log.Printf("error updating campaign (%s) status to %s: %v", p.camp.Name, models.CampaignStatusPaused, err)
		} else {
			p.m.log.Printf("set campaign (%s) to %s", p.camp.Name, models.CampaignStatusPaused)
		}

		_ = p.m.sendNotif(p.camp, models.CampaignStatusPaused, "Too many errors")
		return
	}

	// The campaign was manually stopped (pause, cancel).
	if p.stopped.Load() {
		p.m.log.Printf("stop processing campaign (%s)", p.camp.Name)
		return
	}

	// Campaign wasn't manually stopped and subscribers were naturally exhausted.
	// Fetch the up-to-date campaign status from the DB.
	c, err := p.m.store.GetCampaign(p.camp.ID)
	if err != nil {
		p.m.log.Printf("error fetching campaign (%s) for ending: %v", p.camp.Name, err)
		return
	}

	// If a running campaign has exhausted subscribers, it's finished.
	if c.Status == models.CampaignStatusRunning || c.Status == models.CampaignStatusScheduled {
		c.Status = models.CampaignStatusFinished
		err := p.m.store.UpdateCampaignStatus(p.camp.ID, models.CampaignStatusFinished)
		if errors.Is(err, ErrCampaignNotRunning) {
			// AXM (LST-72): cancelled or paused after the status was read.
			p.m.log.Printf("campaign (%s) is no longer running, not finishing it", p.camp.Name)
			return
		}
		if err != nil {
			p.m.log.Printf("error finishing campaign (%s): %v", p.camp.Name, err)
		} else {
			p.m.log.Printf("campaign (%s) finished", p.camp.Name)
			finished = true
		}

		// Off this goroutine: cleanup must not take longer because of it.
		go p.logSendRecords(c)
	} else {
		p.m.log.Printf("finish processing campaign (%s)", p.camp.Name)
	}

	// Notify admin.
	_ = p.m.sendNotif(c, c.Status, "")
}
