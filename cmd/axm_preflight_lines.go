package main

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
)

// AXM (LST-127): the lines of the pre-send window about the subscriber attributes the mail reads
// (empty values, "<no value>", mails that cannot be rendered) and about the account's 24-hour
// sending quota, and the people a send already passed over. All of them are warnings or
// information: none stops the send.

// preflightAttribTimeout and preflightQuotaTimeout bound the counts of the window. A count that
// takes longer is not given: the line says it could not be counted.
const (
	preflightAttribTimeout = 4 * time.Second
	preflightQuotaTimeout  = 3 * time.Second
)

// attribItem is one attribute path the mail reads and how many of the recipients have nothing in
// it (N, when counted). Guarded: it is read only with a default or under a condition on itself.
type attribItem struct {
	Key     string `json:"key"`
	N       int    `json:"n"`
	Guarded bool   `json:"guarded,omitempty"`
}

// attribFacts is what the window says about the attributes.
type attribFacts struct {
	// Unknown names the parts that read the attributes in a way that cannot be told.
	Unknown string
	// Items are the paths read without a guard (and their counts when Counted), Guarded the rest;
	// More how many paths past the ones counted.
	Items, Guarded []attribItem
	More           int
	Counted        bool
	CountError     string
	AnyEmpty       int

	NoValue *noValueFacts
	Skip    *renderSkipFacts
}

type noValueFacts struct {
	Header string
	Keys   string
	Text   string
}

type renderSkipFacts struct {
	Where, Func, Key string
	K, N             int
}

// quotaFacts is what the window says about the sending quota.
type quotaFacts struct {
	Limit int
	// Mails are the mails of this send (recipients times the copies of each).
	Mails int
	// Scheduled: the send goes out later (at Use.At), so the quota then cannot be known now.
	Scheduled bool
	Use       core.SendQuotaUse
	Failed    string
	MaxErrors int

	Window      bool
	WindowRate  int
	WindowEvery time.Duration
}

// pathText is an attribute path as a template writes it after .Subscriber.Attribs.
func pathText(p []string) string { return strings.Join(p, ".") }

// attribCount is the count of the people with nothing in the attributes the mail reads. It runs
// beside the window's other reads (at 400,000 people it takes about as long as the audience count).
type attribCount struct {
	// unknown names the parts read in a way that cannot be told; keys are the paths read without a
	// guard in the others (at most core.MaxEmptyAttribKeys; more is how many past them), guarded
	// the guarded ones.
	unknown       []string
	keys, guarded [][]string
	more          int

	done chan struct{}
	res  core.EmptyAttribs
	err  error
}

// countUnusable says why the count of empty attributes cannot be shown: "countFailed" (it failed
// or ran out of time) or "countMismatch" (it counted other people than the window's willSend: no
// number is better than a wrong one). "" when it can.
func countUnusable(ac *attribCount, willSend int) string {
	switch {
	case ac.err != nil:
		return "countFailed"
	case ac.res.Total != willSend:
		return "countMismatch"
	}
	return ""
}

// startAttribCount reads what the mail of camp reads and starts counting the empty values among
// its recipients (with resume, those after the checkpoint not yet sent). nil when the campaign
// cannot be compiled (the tracking and unsubscribe lines say so).
func (a *App) startAttribCount(ctx context.Context, camp *models.Campaign, checkpoint int, resume bool) *attribCount {
	parts, err := a.manager.AttribReads(camp)
	if err != nil {
		return nil
	}
	ac := &attribCount{done: make(chan struct{})}
	for _, p := range parts {
		if p.Unknown {
			name := p.Part
			if p.Part == manager.AttribPartHeader {
				name += ":" + p.Header
			}
			ac.unknown = append(ac.unknown, name)
			continue
		}
		ac.keys = mergeAttribPaths(ac.keys, p.Keys)
		ac.guarded = mergeAttribPaths(ac.guarded, p.Guarded)
	}
	ac.guarded = dropAttribPaths(ac.guarded, ac.keys)
	if len(ac.keys) > core.MaxEmptyAttribKeys {
		ac.more = len(ac.keys) - core.MaxEmptyAttribKeys
		ac.keys = ac.keys[:core.MaxEmptyAttribKeys]
	}
	if len(ac.keys) == 0 {
		close(ac.done)
		return ac
	}
	go func() {
		defer close(ac.done)
		ac.res, ac.err = a.core.CountEmptyAttribs(ctx, camp.ID, checkpoint, resume, ac.keys, preflightAttribTimeout)
	}()
	return ac
}

// preflightAttribs waits for the count and checks the mail of camp for "<no value>" and render
// errors (see manager.CheckAttribs). willSend is the window's count of recipients; a count over
// other people is not given.
func (a *App) preflightAttribs(ctx context.Context, ac *attribCount, camp *models.Campaign, statuses []string,
	sample []models.Subscriber, willSend int) *attribFacts {
	if ac == nil {
		return nil
	}
	select {
	case <-ac.done:
	case <-ctx.Done():
		return nil
	}
	chk, err := a.manager.CheckAttribs(camp, bareSubscriber, sample, statuses)
	if err != nil {
		return nil
	}
	out := &attribFacts{More: ac.more}
	partName := func(p string) string {
		if name, ok := strings.CutPrefix(p, manager.AttribPartHeader+":"); ok {
			return a.i18n.Ts("campaigns.sendConfirm.part.header", "name", name)
		}
		return a.i18n.T("campaigns.sendConfirm.part." + p)
	}
	var unknown []string
	for _, p := range ac.unknown {
		unknown = append(unknown, partName(p))
	}
	out.Unknown = strings.Join(unknown, ", ")
	for _, g := range ac.guarded {
		out.Guarded = append(out.Guarded, attribItem{Key: pathText(g), Guarded: true})
	}
	for _, k := range ac.keys {
		out.Items = append(out.Items, attribItem{Key: pathText(k)})
	}
	if len(ac.keys) > 0 {
		switch why := countUnusable(ac, willSend); why {
		case "countFailed":
			a.log.Printf("error counting empty attributes of campaign %d: %v", camp.ID, ac.err)
			out.CountError = a.i18n.T("campaigns.sendConfirm." + why)
		case "countMismatch":
			a.log.Printf("empty attributes of campaign %d counted over %d people, the window has %d", camp.ID, ac.res.Total, willSend)
			out.CountError = a.i18n.T("campaigns.sendConfirm." + why)
		default:
			out.Counted, out.AnyEmpty = true, ac.res.AnyEmpty
			for i := range out.Items {
				out.Items[i].N = int(ac.res.PerKey[i])
			}
		}
	}

	if nv := chk.NoValue; nv != nil {
		// Say it when someone gets it: a recipient of the sample did, or the paths it prints are
		// empty for someone, or that cannot be counted.
		show := nv.Sampled || !out.Counted || len(nv.Keys) == 0
		for _, k := range nv.Keys {
			for _, it := range out.Items {
				if it.Key == pathText(k) && it.N > 0 {
					show = true
				}
			}
		}
		if show {
			var ks []string
			for _, k := range nv.Keys {
				ks = append(ks, pathText(k))
			}
			out.NoValue = &noValueFacts{Header: nv.Header, Keys: strings.Join(ks, ", "), Text: nv.Text}
		}
	}

	if sk := chk.Skip; sk != nil {
		part := sk.Cause.Part
		if part == manager.AttribPartHeader {
			part += ":" + sk.Cause.Header
		}
		where := partName(part)
		if sk.Cause.Line > 0 {
			where = a.i18n.Ts("campaigns.sendConfirm.where", "part", where, "line", strconv.Itoa(sk.Cause.Line))
		}
		out.Skip = &renderSkipFacts{Where: where, Func: sk.Cause.Func, Key: pathText(sk.Missing), K: sk.Sampled, N: sk.Failed}
	}
	return out
}

func mergeAttribPaths(a, b [][]string) [][]string {
	seen := map[string]bool{}
	var out [][]string
	for _, p := range append(append([][]string{}, a...), b...) {
		if k := pathText(p); !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}

func dropAttribPaths(a, drop [][]string) [][]string {
	d := map[string]bool{}
	for _, p := range drop {
		d[pathText(p)] = true
	}
	var out [][]string
	for _, p := range a {
		if !d[pathText(p)] {
			out = append(out, p)
		}
	}
	return out
}

// quotaRead is the read of the sending quota, run beside the window's other reads.
type quotaRead struct {
	at        time.Time
	scheduled bool
	done      chan struct{}
	use       core.SendQuotaUse
	err       error
}

// startQuota starts reading the sending quota for campaign campID: now, or at the send time of a
// scheduled one.
func (a *App) startQuota(ctx context.Context, campID int, sendAt *time.Time) *quotaRead {
	q := &quotaRead{at: time.Now(), done: make(chan struct{})}
	if sendAt != nil && sendAt.After(q.at) {
		q.at, q.scheduled = *sendAt, true
	}
	go func() {
		defer close(q.done)
		q.use, q.err = a.core.SendQuotaUse(ctx, campID, q.at, q.scheduled, preflightQuotaTimeout)
	}()
	return q
}

// preflightQuota waits for the quota read, for a send of mails mails. A failure is in the facts,
// never an error of the window.
func (a *App) preflightQuota(ctx context.Context, q *quotaRead, campID, mails int) *quotaFacts {
	out := &quotaFacts{Limit: a.cfg.AxmDailySendQuota, Mails: mails, Scheduled: q.scheduled}
	out.MaxErrors, out.Window, out.WindowRate, out.WindowEvery = a.manager.SendLimits()
	// The read's own fields are its goroutine's until done is closed.
	var err error
	select {
	case <-q.done:
		err = q.err
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		a.log.Printf("error reading the send quota use for campaign %d: %v", campID, err)
		out.Failed = a.i18n.T("campaigns.sendConfirm." + quotaFailReason(err))
		return out
	}
	out.Use = q.use
	return out
}

// quotaFailReason is the text key of why the quota could not be read: "quotaTimeout" when the
// read ran out of time (its statement timeout or the window's), else "quotaFailed".
func quotaFailReason(err error) string {
	var pqErr *pq.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &pqErr) && pqErr.Code == "57014" {
		return "quotaTimeout"
	}
	return "quotaFailed"
}

// attribChecks are the attribute lines, after the unsubscribe line.
func attribChecks(f *attribFacts) []models.PreflightCheck {
	if f == nil {
		return nil
	}
	var out []models.PreflightCheck
	add := func(key, level string, params map[string]any) {
		out = append(out, models.PreflightCheck{Key: key, Level: level, Params: params})
	}
	items := append(append([]attribItem{}, f.Items...), f.Guarded...)
	switch {
	case len(f.Items) > 0 && f.Counted && f.AnyEmpty > 0:
		add("attribs.missing", models.PreflightWarn, map[string]any{"n": f.AnyEmpty, "items": items, "more": f.More})
	case len(f.Items) > 0 && f.Counted, len(f.Items) == 0 && len(f.Guarded) > 0:
		add("attribs.missing", models.PreflightOK, map[string]any{"items": items, "more": f.More})
	case len(f.Items) > 0:
		// Not counted: no number at all.
		for i := range items {
			items[i].N = 0
		}
		add("attribs.uncounted", models.PreflightInfo, map[string]any{"items": items, "more": f.More, "error": f.CountError})
	}
	if f.Unknown != "" {
		add("attribs.unknown", models.PreflightInfo, map[string]any{"part": f.Unknown})
	}
	if nv := f.NoValue; nv != nil {
		if nv.Header != "" {
			add("header.novalue", models.PreflightWarn, map[string]any{"header": nv.Header, "key": nv.Keys, "sample": nv.Text})
		} else {
			add("subject.novalue", models.PreflightWarn, map[string]any{"key": nv.Keys, "sample": nv.Text})
		}
	}
	if s := f.Skip; s != nil {
		p := map[string]any{"where": s.Where, "func": s.Func, "key": s.Key, "k": s.K, "n": s.N}
		switch {
		case s.Func != "" && s.Key != "":
			add("render.skip", models.PreflightWarn, p)
		case s.Key != "":
			add("render.skipKey", models.PreflightWarn, p)
		case s.Func != "":
			add("render.skipFunc", models.PreflightWarn, p)
		default:
			add("render.skipAny", models.PreflightWarn, p)
		}
	}
	return out
}

// quotaChecks are the quota lines, at the end.
func quotaChecks(f *quotaFacts) []models.PreflightCheck {
	if f == nil {
		return nil
	}
	var out []models.PreflightCheck
	add := func(key, level string, params map[string]any) {
		out = append(out, models.PreflightCheck{Key: key, Level: level, Params: params})
	}
	u := f.Use
	switch {
	case f.Failed != "":
		add("quota.unknown", models.PreflightWarn, map[string]any{"error": f.Failed, "mails": f.Mails})
	case f.Limit < 1:
		add("quota.unknown", models.PreflightInfo, map[string]any{"used": u.Used, "mails": f.Mails, "total": u.Used + f.Mails})
	case f.Scheduled:
		total := u.Used + f.Mails + u.ScheduledPeople
		level := models.PreflightInfo
		if total > f.Limit {
			level = models.PreflightWarn
		}
		add("quota.scheduled", level, map[string]any{"used": u.Used, "mails": f.Mails, "k": u.Scheduled,
			"scheduled": u.ScheduledPeople, "total": total, "limit": f.Limit, "over": max(0, total-f.Limit),
			"left": max(0, f.Limit-total)})
	default:
		others := u.RunningLeft + u.CairnLeft
		switch {
		case u.Used+f.Mails > f.Limit:
			add("quota.over", models.PreflightWarn, map[string]any{"used": u.Used, "mails": f.Mails, "total": u.Used + f.Mails,
				"limit": f.Limit, "over": u.Used + f.Mails - f.Limit, "max": f.MaxErrors})
		case u.Used+f.Mails+others > f.Limit:
			add("quota.overWithOthers", models.PreflightWarn, map[string]any{"used": u.Used, "mails": f.Mails,
				"k": u.Running + u.Cairn, "cairn": u.Cairn, "others": others, "total": u.Used + f.Mails + others,
				"limit": f.Limit, "over": u.Used + f.Mails + others - f.Limit})
		default:
			add("quota.ok", models.PreflightOK, map[string]any{"used": u.Used, "mails": f.Mails, "others": others,
				"total": u.Used + f.Mails + others, "limit": f.Limit})
		}
	}
	if f.Window {
		add("window.limit", models.PreflightInfo, map[string]any{"n": f.WindowRate, "seconds": int(f.WindowEvery.Seconds())})
	}
	return out
}

// sendSkipsView is the people a campaign's send passed over, as the campaign page and the resume
// window show them (nil when none were recorded or they cannot be read).
func (a *App) sendSkips(id int, uuid, status string) *models.SendSkips {
	run := ""
	if status == models.CampaignStatusRunning && a.manager != nil {
		run = a.manager.SendRun(id)
	}
	s, err := a.core.GetSendSkips(id, uuid, status, run)
	if err != nil {
		a.log.Printf("error reading the skipped recipients of campaign %d: %v", id, err)
		return nil
	}
	return s
}

// dailySendQuota reads [app] axm_daily_send_quota (LISTMONK_app__axm_daily_send_quota). Not set, or
// not a whole number above 0 (logged): 0, no limit is compared.
func dailySendQuota(v string) int {
	v = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(v, "_", ""), ",", ""))
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		lo.Printf("app.axm_daily_send_quota %q is not a number of mails above 0, no quota is shown", v)
		return 0
	}
	return n
}
