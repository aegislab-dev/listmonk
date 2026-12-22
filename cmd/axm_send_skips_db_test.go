package main

import (
	"errors"
	"io"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
)

// AXM (LST-127): the people a send passed over without a mail are counted once each, whatever
// pauses, restarts and closes happen in between, and the count matches the people of the campaign
// who have no send record (sendGapSQL), which is what FORK.md tells to look for.

// badBody fails for the subscribers whose attribute bad is set, with a text that holds their
// address: the record must keep neither.
const badBody = `<p>Hello</p>
{{ if .Subscriber.Attribs.bad }}{{ fail (printf "%s 값" .Subscriber.Email) }}{{ end }}`

// markBad makes the mail fail for these subscribers.
func (e *sendsEnv) markBad(ids ...int) {
	e.t.Helper()
	e.db.MustExec(`UPDATE campaigns SET body = $2 WHERE id = $1`, e.campID, badBody)
	e.db.MustExec(`UPDATE subscribers SET attribs = '{"bad": true}' WHERE id = ANY($1)`, pq.Array(ids))
}

// skips reads what the campaign's records add up to, as the campaign page shows it.
func (e *sendsEnv) skips() *models.SendSkips {
	e.t.Helper()
	status, _, _ := e.campaign()
	s, err := e.core.GetSendSkips(e.campID, e.campUUID, status, "")
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

// wantSkips checks the sums and that they are the people without a send record.
func (e *sendsEnv) wantSkips(render, send int, minimum bool) *models.SendSkips {
	e.t.Helper()
	gap := e.ids(sendGapSQL, e.campID)
	s := e.skips()
	if render+send == 0 {
		if s != nil {
			e.t.Fatalf("skips %+v, want none", s)
		}
		return nil
	}
	if s == nil || s.Render != render || s.Send != send || s.Total != render+send || s.Minimum != minimum {
		e.t.Fatalf("skips %+v, want render %d send %d minimum %v", s, render, send, minimum)
	}
	if !minimum && s.Total != len(gap) {
		e.t.Fatalf("skips %d, but %d recipients have no send record: %v", s.Total, len(gap), gap)
	}
	return s
}

// skipRows are the records of the campaign: run, final, render, send.
func (e *sendsEnv) skipRows() []struct {
	Run    string `db:"run"`
	Final  bool   `db:"final"`
	Render int    `db:"render"`
	Send   int    `db:"send"`
	Detail string `db:"detail"`
} {
	e.t.Helper()
	var out []struct {
		Run    string `db:"run"`
		Final  bool   `db:"final"`
		Render int    `db:"render"`
		Send   int    `db:"send"`
		Detail string `db:"detail"`
	}
	if err := e.db.Select(&out, `SELECT detail->>'run' AS run, (detail->>'final')::BOOLEAN AS final,
		(detail->>'render')::INT AS render, (detail->>'send')::INT AS send, detail::TEXT AS detail
		FROM axm_audit_log WHERE action = 'campaign.send_skips' AND target_id = $1 ORDER BY id`, e.campID); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *sendsEnv) waitFinished(m *manager.Manager, logs *syncBuffer) {
	e.t.Helper()
	waitFor(e.t, "the finished campaign's send record summary", func() bool {
		return strings.Contains(logs.String(), "send records:")
	})
	// The last record is written by cleanup after the status, before it lets the pipe go.
	waitFor(e.t, "the campaign's pipe to be let go", func() bool { return !m.HasRunningCampaigns() })
}

// quotaMessenger refuses the mail of the failing subscribers as SES does at the daily quota.
type quotaMessenger struct{ *gateMessenger }

func (q quotaMessenger) Push(m models.Message) error {
	if err := q.gateMessenger.Push(m); err != nil {
		return &textproto.Error{Code: 454, Msg: "Throttling failure: Daily message quota exceeded."}
	}
	return nil
}

// ① Render errors in one run: counted, with the reason, and nothing of the subscriber kept (⑩).
func TestSendSkipsRenderErrors(t *testing.T) {
	e := newSendsEnv(t, 57)
	bad := []int{e.eligible[3], e.eligible[20], e.eligible[56]}
	e.markBad(bad...)
	msgr := &gateMessenger{}
	logs := &syncBuffer{}
	m := e.startManager(e.store, msgr, logs)
	e.waitFinished(m, logs)

	wantSame(t, "delivered", msgr.sentIDs(), minus(e.eligible, bad))
	s := e.wantSkips(3, 0, false)
	if len(s.Reasons) != 1 || s.Reasons[0].Kind != "render" || s.Reasons[0].Func != "fail" || s.Reasons[0].Part != "body" ||
		s.Reasons[0].Line != 2 || s.Reasons[0].N != 3 {
		t.Fatalf("reasons %+v", s.Reasons)
	}
	if s.LastAt.IsZero() {
		t.Fatal("no time of the last record")
	}
	for _, r := range e.skipRows() {
		if strings.Contains(r.Detail, "@") || strings.Contains(r.Detail, "값") || strings.Contains(r.Detail, "example.invalid") {
			t.Fatalf("a record keeps a subscriber's value: %s", r.Detail)
		}
	}
	var name string
	e.get(&name, `SELECT target_name FROM axm_audit_log WHERE action = 'campaign.send_skips' AND target_id = $1 LIMIT 1`, e.campID)
	if !strings.HasPrefix(name, "Synthetic") {
		t.Fatalf("target name %q", name)
	}
}

// ② ③ Paused twice by errors and resumed: a person skipped above the checkpoint of a pause is
// skipped again by the next run and counted once; the failures at the end of a paused run are
// sent by the resume and not counted.
func TestSendSkipsAcrossPauses(t *testing.T) {
	e := newSendsEnv(t, 57)
	bad := e.eligible[22]
	e.markBad(bad)
	msgr := &gateMessenger{}
	msgr.setFail(e.eligible[20:]...)
	logs := &syncBuffer{}
	m := e.startManagerWith(e.store, msgr, logs, func(c *manager.Config) { c.MaxSendErrors = 3 })
	paused := func() {
		t.Helper()
		waitFor(t, "the campaign to pause itself", func() bool {
			status, _, _ := e.campaign()
			return status == "paused" && !m.HasRunningCampaigns()
		})
	}
	paused()
	if s := e.skips(); s != nil {
		t.Fatalf("skips after the first pause: %+v, want none (all above the checkpoint)", s)
	}

	msgr.setFail(e.eligible[30:]...)
	e.setStatus(models.CampaignStatusRunning)
	waitFor(t, "the second run to start", func() bool { return m.HasRunningCampaigns() })
	paused()

	msgr.setFail()
	e.setStatus(models.CampaignStatusRunning)
	e.waitFinished(m, logs)
	wantSame(t, "delivered", msgr.sentIDs(), minus(e.eligible, []int{bad}))
	e.wantSkips(1, 0, false)
}

// ④ ⑤ Refusals: one in the middle that a later send passed over counts; refusals to the end of a
// campaign that finishes without pausing (the daily quota with fewer people left than the error
// limit) all count, with the reply code and the SES text.
func TestSendSkipsRefusals(t *testing.T) {
	e := newSendsEnv(t, 57)
	g := &gateMessenger{}
	failed := append([]int{e.eligible[5]}, e.eligible[30:]...)
	g.setFail(failed...)
	logs := &syncBuffer{}
	m := e.startManagerWith(e.store, quotaMessenger{g}, logs, func(c *manager.Config) { c.MaxSendErrors = 1000 })
	e.waitFinished(m, logs)
	if status, _, _ := e.campaign(); status != "finished" {
		t.Fatalf("campaign is %s, want finished (fewer refusals than the error limit)", status)
	}
	s := e.wantSkips(0, len(failed), false)
	if len(s.Reasons) != 1 || s.Reasons[0].Kind != "send" || s.Reasons[0].Code != "454" ||
		s.Reasons[0].Text != "Throttling failure: Daily message quota exceeded." || s.Reasons[0].N != len(failed) {
		t.Fatalf("reasons %+v", s.Reasons)
	}
}

// ⑥ SIGTERM (Close) in the middle, a new instance finishes: each part counted once, and the
// closed run has its last record before Close returns.
func TestSendSkipsCloseThenRestart(t *testing.T) {
	e := newSendsEnv(t, 57)
	bad := []int{e.eligible[5], e.eligible[40]}
	e.markBad(bad...)
	first := &gateMessenger{allow: make(chan struct{})}
	dying := e.dyingInstance(first)
	logs := &syncBuffer{}
	m := e.startManager(dying, first, logs)
	for i := 0; i < 15; i++ {
		select {
		case first.allow <- struct{}{}:
		case <-time.After(20 * time.Second):
			t.Fatalf("the campaign did not start sending:\n%s", logs.String())
		}
	}
	waitFor(t, "15 deliveries", func() bool { return len(first.sentIDs()) == 15 })
	closed := make(chan struct{})
	go func() {
		m.Close()
		close(closed)
	}()
	time.Sleep(50 * time.Millisecond)
	close(first.allow)
	<-closed
	rows := e.skipRows()
	if len(rows) != 1 || !rows[0].Final || rows[0].Render != 1 {
		t.Fatalf("records when closed: %+v, want one last record of 1", rows)
	}
	dying.kill()

	before := first.sentIDs()
	second := &gateMessenger{}
	logs2 := &syncBuffer{}
	m2 := e.startManager(e.newStore(), second, logs2)
	e.waitFinished(m2, logs2)
	noRepeats(t, append(before, second.sentIDs()...))
	e.wantSkips(2, 0, false)
}

// ⑦ A cancelled campaign counts only what was confirmed before the cancel.
func TestSendSkipsCancelled(t *testing.T) {
	e := newSendsEnv(t, 57)
	e.markBad(e.eligible[3], e.eligible[50])
	msgr := &gateMessenger{allow: make(chan struct{})}
	logs := &syncBuffer{}
	m := e.startManager(e.store, msgr, logs)
	for i := 0; i < 20; i++ {
		msgr.allow <- struct{}{}
	}
	waitFor(t, "20 deliveries", func() bool { return len(msgr.sentIDs()) == 20 })
	e.setStatus(models.CampaignStatusCancelled)
	m.StopCampaign(e.campID)
	close(msgr.allow)
	waitFor(t, "the cancelled campaign to wind down", func() bool { return !m.HasRunningCampaigns() })
	waitFor(t, "the run's last record", func() bool {
		rows := e.skipRows()
		return len(rows) > 0 && rows[len(rows)-1].Final
	})
	s := e.skips()
	if s == nil || s.Render != 1 || s.Send != 0 || s.Minimum {
		t.Fatalf("skips %+v, want the one below the checkpoint", s)
	}
}

// ⑧ A campaign the sender started from its schedule (no campaign.start row) is read too.
func TestSendSkipsScheduledStart(t *testing.T) {
	e := newSendsEnv(t, 20)
	e.markBad(e.eligible[2])
	e.db.MustExec(`UPDATE campaigns SET status = 'scheduled', send_at = NOW() - INTERVAL '1 minute' WHERE id = $1`, e.campID)
	msgr := &gateMessenger{}
	logs := &syncBuffer{}
	m := e.startManager(e.store, msgr, logs)
	e.waitFinished(m, logs)
	var starts int
	e.get(&starts, `SELECT COUNT(*) FROM axm_audit_log WHERE action = 'campaign.start' AND target_id = $1`, e.campID)
	if starts != 0 {
		t.Fatalf("%d start rows", starts)
	}
	e.wantSkips(1, 0, false)
}

// ⑨ "At least": a run killed after a record of its own leaves it open, and the sum is a minimum
// once another run goes on; a run that recorded and was closed (also with nothing new) is not.
func TestSendSkipsMinimum(t *testing.T) {
	often := func(c *manager.Config) { c.SkipRecordEvery = time.Millisecond }

	// A run's first skips are recorded at the first save after them, not after SkipRecordEvery
	// (5 minutes): a run killed a few seconds in still says it skipped someone, as a minimum.
	t.Run("the first record comes at the first save", func(t *testing.T) {
		e := newSendsEnv(t, 57)
		e.markBad(e.eligible[3], e.eligible[50])
		first := &gateMessenger{hangAfter: 13}
		dying := e.dyingInstance(first)
		e.startManagerWith(dying, first, io.Discard, nil)
		waitFor(t, "a record of the first run with the default interval", func() bool { return len(e.skipRows()) == 1 })
		dying.kill()
		// Running again in a new run that has not recorded yet: the killed run is the latest, and
		// still a minimum when the sender's own run is known.
		if s, err := e.core.GetSendSkips(e.campID, e.campUUID, "running", "a-new-run"); err != nil || s == nil || !s.Minimum {
			t.Fatalf("killed, a new run sends: %+v %v, want a minimum", s, err)
		}
		second := &gateMessenger{}
		logs := &syncBuffer{}
		m2 := e.startManagerWith(e.newStore(), second, logs, nil)
		e.waitFinished(m2, logs)
		e.wantSkips(2, 0, true)
	})

	t.Run("killed after a record", func(t *testing.T) {
		e := newSendsEnv(t, 57)
		e.markBad(e.eligible[3], e.eligible[50])
		first := &gateMessenger{hangAfter: 13}
		dying := e.dyingInstance(first)
		e.startManagerWith(dying, first, io.Discard, often)
		waitFor(t, "a record of the first run", func() bool { return len(e.skipRows()) == 1 })
		if s := e.skips(); s == nil || s.Minimum || s.Render != 1 {
			t.Fatalf("while it runs: %+v, want 1 and not a minimum", s)
		}
		dying.kill()
		// Killed: the campaign is still "running", the latest run is the dead one until another
		// writes; once a later run records, the dead one is an open run that is not the latest.
		second := &gateMessenger{}
		logs := &syncBuffer{}
		m2 := e.startManagerWith(e.newStore(), second, logs, often)
		e.waitFinished(m2, logs)
		e.wantSkips(2, 0, true)
	})

	t.Run("closed after a record with nothing new", func(t *testing.T) {
		e := newSendsEnv(t, 57)
		e.markBad(e.eligible[3])
		first := &gateMessenger{allow: make(chan struct{})}
		dying := e.dyingInstance(first)
		m := e.startManagerWith(dying, first, io.Discard, often)
		for i := 0; i < 15; i++ {
			first.allow <- struct{}{}
		}
		waitFor(t, "a record of the first run", func() bool { return len(e.skipRows()) == 1 })
		closed := make(chan struct{})
		go func() {
			m.Close()
			close(closed)
		}()
		time.Sleep(50 * time.Millisecond)
		close(first.allow)
		<-closed
		rows := e.skipRows()
		if len(rows) != 2 || rows[0].Final || !rows[1].Final || rows[1].Render != 0 {
			t.Fatalf("records %+v, want a record and an empty last one", rows)
		}
		dying.kill()
		second := &gateMessenger{}
		logs := &syncBuffer{}
		m2 := e.startManagerWith(e.newStore(), second, logs, often)
		e.waitFinished(m2, logs)
		e.wantSkips(1, 0, false)
	})

	t.Run("read rules", func(t *testing.T) {
		e := newSendsEnv(t, 0)
		camp := &models.Campaign{Name: "Synthetic"}
		camp.ID = e.campID
		rec := func(run string, final bool, n int) {
			t.Helper()
			if err := e.store.RecordSendSkips(camp, manager.SendSkips{Run: run, Final: final, Render: n,
				Reasons: []manager.SkipReason{{Kind: "render", Func: "gt", Part: "body", Line: 1, N: n}}}); err != nil {
				t.Fatal(err)
			}
		}
		read := func(status string) *models.SendSkips {
			t.Helper()
			s, err := e.core.GetSendSkips(e.campID, e.campUUID, status, "")
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		rec("a", false, 2)
		if s := read("running"); s == nil || s.Minimum || s.Total != 2 {
			t.Fatalf("running, latest run open: %+v", s)
		}
		if s := read("paused"); s == nil || !s.Minimum {
			t.Fatalf("paused, a run open: %+v", s)
		}
		rec("a", true, 0)
		rec("b", false, 3)
		if s := read("running"); s == nil || s.Minimum || s.Total != 5 || len(s.Reasons) != 1 || s.Reasons[0].N != 5 {
			t.Fatalf("running, older run closed: %+v", s)
		}
		rec("c", false, 1)
		if s := read("running"); s == nil || !s.Minimum {
			t.Fatalf("running, an older run open: %+v", s)
		}
		// Another campaign that got the same ID later does not read these.
		if s, err := e.core.GetSendSkips(e.campID, "00000000-0000-0000-0000-000000000000", "finished", ""); err != nil || s != nil {
			t.Fatalf("another UUID: %+v %v", s, err)
		}
	})
}

// failSkipStore cannot write the records.
type failSkipStore struct{ *store }

func (failSkipStore) RecordSendSkips(*models.Campaign, manager.SendSkips) error {
	return errors.New("test: the audit log cannot be written")
}

// ⑪ A record that cannot be written stops nothing.
func TestSendSkipsWriteFailureKeepsSending(t *testing.T) {
	e := newSendsEnv(t, 30)
	bad := []int{e.eligible[4]}
	e.markBad(bad...)
	msgr := &gateMessenger{}
	logs := &syncBuffer{}
	e.startManagerWith(failSkipStore{e.store}, msgr, logs, func(c *manager.Config) { c.SkipRecordEvery = time.Millisecond })
	waitFor(t, "the finished campaign's send record summary", func() bool { return strings.Contains(logs.String(), "send records:") })
	e.waitCampaign("finished", len(e.eligible)-1)
	wantSame(t, "delivered", msgr.sentIDs(), minus(e.eligible, bad))
	waitFor(t, "the logged failure", func() bool { return strings.Contains(logs.String(), "error recording the skipped recipients") })
	if s := e.skips(); s != nil {
		t.Fatalf("skips %+v", s)
	}
}

// The dead instance writes no record either.
func (d *deadStore) RecordSendSkips(c *models.Campaign, s manager.SendSkips) error {
	if d.dead.Load() {
		return errDead
	}
	return d.store.RecordSendSkips(c, s)
}
