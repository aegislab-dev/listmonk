package manager

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"net/textproto"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/knadh/listmonk/models"
)

// AXM (LST-127): the people a campaign's send passed over without a mail — the mail could not be
// rendered for them (NextSubscribers skips them and only logs it), or the messenger refused it
// (the checkpoint moves over a failure once a later message is sent) — counted once each and
// recorded as the campaign goes.
//
// Only people the campaign will not read again are counted: at or below the checkpoint saved in
// the store (the next run reads after it), or all of them once the campaign is finished. What a run
// that stops (pause, cancel, close) holds above the checkpoint is dropped: the next run judges
// those people again, and a cancelled campaign did not skip them, it did not send to them.

// Kinds of a skip.
const (
	SkipRender = "render"
	SkipSend   = "send"
)

// skipWriteEvery is how often at most a running campaign records what it skipped, after the
// first record (written at the first save after the first skip). Close() and cleanup() record the
// rest at once.
const skipWriteEvery = 5 * time.Minute

// maxSkipReasons is how many reasons a record keeps, the most frequent first. The rest are
// counted as one "other" reason.
const maxSkipReasons = 5

// SkipReason is why people were skipped: where a render failed and in which function, or the
// reply code of the mail server and, when it is one of the fixed texts of SES, that text. Never
// the rest of an error, which can hold a subscriber's values.
type SkipReason struct {
	Kind   string `json:"kind"`
	Part   string `json:"part,omitempty"`
	Header string `json:"header,omitempty"`
	Line   int    `json:"line,omitempty"`
	Col    int    `json:"col,omitempty"`
	Func   string `json:"func,omitempty"`
	Code   string `json:"code,omitempty"`
	Text   string `json:"text,omitempty"`
	Other  bool   `json:"other,omitempty"`
	N      int    `json:"n"`
}

// SendSkips is one record of a campaign's run: the people confirmed as skipped since its last
// record. Final: the run ended (closed, paused, cancelled or finished) with this record.
type SendSkips struct {
	Run     string
	Final   bool
	Render  int
	Send    int
	Reasons []SkipReason
}

// SkipStore records what a campaign skipped (optional, AXM LST-127).
type SkipStore interface {
	RecordSendSkips(c *models.Campaign, s SendSkips) error
}

// skipEntry is a skipped subscriber and why.
type skipEntry struct {
	id     int
	reason SkipReason
}

// skipTally is the people confirmed as skipped that are not recorded yet.
type skipTally struct {
	render, send int
	reasons      map[SkipReason]int
}

func (t *skipTally) add(e skipEntry) {
	if t.reasons == nil {
		t.reasons = map[SkipReason]int{}
	}
	if e.reason.Kind == SkipRender {
		t.render++
	} else {
		t.send++
	}
	t.reasons[e.reason]++
}

func (t *skipTally) empty() bool { return t.render == 0 && t.send == 0 }

// record is the tally as a record: the reasons by count, the most frequent first, at most
// maxSkipReasons and an "other" for the rest of each kind.
func (t *skipTally) record(run string, final bool) SendSkips {
	out := SendSkips{Run: run, Final: final, Render: t.render, Send: t.send, Reasons: []SkipReason{}}
	for r, n := range t.reasons {
		r.N = n
		out.Reasons = append(out.Reasons, r)
	}
	slices.SortFunc(out.Reasons, func(a, b SkipReason) int {
		if a.N != b.N {
			return b.N - a.N
		}
		return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
	})
	if len(out.Reasons) > maxSkipReasons {
		rest := map[string]int{}
		for _, r := range out.Reasons[maxSkipReasons:] {
			rest[r.Kind] += r.N
		}
		out.Reasons = out.Reasons[:maxSkipReasons]
		for _, k := range []string{SkipRender, SkipSend} {
			if rest[k] > 0 {
				out.Reasons = append(out.Reasons, SkipReason{Kind: k, Other: true, N: rest[k]})
			}
		}
	}
	return out
}

// sesTexts are fixed reply texts of SES (https://docs.aws.amazon.com/ses/latest/dg/troubleshoot-smtp.html)
// that a reason may keep. They hold no address.
var sesTexts = []string{
	"Throttling failure: Daily message quota exceeded.",
	"Throttling failure: Maximum sending rate exceeded.",
	"Sending paused for this account.",
	"Account is paused.",
	"Daily message quota exceeded.",
	"Maximum sending rate exceeded.",
}

var reReplyCode = regexp.MustCompile(`(?:^|[:\s])([45][0-9][0-9])[ -]`)

// sendReason is why the messenger refused a mail: its reply code and a fixed SES text.
func sendReason(err error) SkipReason {
	r := SkipReason{Kind: SkipSend}
	if err == nil {
		return r
	}
	var te *textproto.Error
	if errors.As(err, &te) && te.Code >= 400 && te.Code < 600 {
		r.Code = fmt.Sprintf("%03d", te.Code)
	}
	msg := err.Error()
	if r.Code == "" {
		if m := reReplyCode.FindStringSubmatch(msg); m != nil {
			r.Code = m[1]
		}
	}
	low := strings.ToLower(msg)
	for _, t := range sesTexts {
		if strings.Contains(low, strings.ToLower(strings.TrimSuffix(t, "."))) {
			r.Text = t
			break
		}
	}
	return r
}

// renderReason is why a mail could not be rendered.
func renderReason(c RenderCause) SkipReason {
	return SkipReason{Kind: SkipRender, Part: c.Part, Header: c.Header, Line: c.Line, Col: c.Col, Func: c.Func}
}

// newRunID names one run of a campaign in its records.
func newRunID() string {
	return fmt.Sprintf("%016x", rand.Uint64())
}

// pipeSkips is a pipe's part in this (AXM, LST-127).
type pipeSkips struct {
	// rendered are the people whose mail could not be rendered, in the order read (ascending).
	// The reader adds them; the saver takes them.
	rendered []skipEntry
	// causes keeps the reason of each render error text, so the tree is looked up once.
	causes map[string]SkipReason

	// Under saveMut: the confirmed tally not yet written, and the state of this run's records.
	pending   skipTally
	run       string
	wrote     bool
	finalDone bool
	lastWrite time.Time
}

// noteRenderSkip notes a subscriber that NextSubscribers skips because the mail cannot be
// rendered for them.
func (p *pipe) noteRenderSkip(subID int, err error) {
	p.skipMu.Lock()
	defer p.skipMu.Unlock()
	key := err.Error()
	var re *RenderError
	if errors.As(err, &re) {
		key = re.Part + "\x00" + re.Header + "\x00" + key
	}
	r, ok := p.skips.causes[key]
	if !ok {
		r = renderReason(CauseOf(err).In(p.camp))
		if p.skips.causes == nil {
			p.skips.causes = map[string]SkipReason{}
		}
		// A text per subscriber (one that holds their values) would grow without end.
		if len(p.skips.causes) < 1000 {
			p.skips.causes[key] = r
		}
	}
	p.skips.rendered = append(p.skips.rendered, skipEntry{id: subID, reason: r})
}

// confirmSkips moves what is confirmed into the pending tally: everyone at or below upto, or
// everyone when all (the campaign is finished). Call with saveMut held.
func (p *pipe) confirmSkips(upto int, all bool) {
	p.skipMu.Lock()
	n := len(p.skips.rendered)
	if !all {
		n = 0
		for n < len(p.skips.rendered) && p.skips.rendered[n].id <= upto {
			n++
		}
	}
	for _, e := range p.skips.rendered[:n] {
		p.skips.pending.add(e)
	}
	p.skips.rendered = p.skips.rendered[n:]
	p.skipMu.Unlock()

	for _, e := range p.prog.takeFailed(upto, all) {
		p.skips.pending.add(e)
	}
}

// Ways saveProgress records the skips.
const (
	skipWriteNone  = iota // only confirm them
	skipWriteIfDue        // record them when skipWriteEvery has passed
	skipWriteFinal        // the run ends: record them, and mark the end
)

// writeSkips records the pending tally. Call with saveMut held. A record that cannot be written
// is logged and tried again with the next one; the send goes on.
func (p *pipe) writeSkips(mode int) {
	s := &p.skips
	switch mode {
	case skipWriteNone:
		return
	case skipWriteIfDue:
		every := p.m.cfg.SkipRecordEvery
		if every < 1 {
			every = skipWriteEvery
		}
		if s.pending.empty() || time.Since(s.lastWrite) < every {
			return
		}
	case skipWriteFinal:
		// A run that recorded something ends with a record, also an empty one, so that a run
		// without one is known to have been cut off.
		if s.pending.empty() && (!s.wrote || s.finalDone) {
			return
		}
	}
	st, ok := p.m.store.(SkipStore)
	if !ok {
		return
	}
	final := mode == skipWriteFinal
	if err := st.RecordSendSkips(p.camp, s.pending.record(s.run, final)); err != nil {
		p.m.log.Printf("error recording the skipped recipients of campaign (%s): %v", p.camp.Name, err)
		return
	}
	if !s.pending.empty() {
		p.m.log.Printf("campaign (%s): %d recipients skipped (mail not rendered: %d, refused by the messenger: %d) recorded",
			p.camp.Name, s.pending.render+s.pending.send, s.pending.render, s.pending.send)
	}
	s.pending = skipTally{}
	s.wrote = true
	s.lastWrite = time.Now()
	if final {
		s.finalDone = true
	}
}
