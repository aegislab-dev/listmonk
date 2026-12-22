package main

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// LST-127: the whole pre-send window at a large list (AXM_PREFLIGHT_BENCH people), with the mail
// reading 0, 1, 5 and 10 attributes and three other campaigns scheduled the same day. Every person
// has a value in k2..k9 and most in company and follower (an attribute nobody has is cheaper to
// read and measured the window too fast, LST-127 review 2). With
// AXM_QUOTA_BENCH_ROWS the send ledger gets that many rows over 30 days first (the quota read
// at production size). The lines marked "after only" are left out to time the window before
// LST-127 on the base commit.
func TestPreflightWindowSpeed(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("AXM_PREFLIGHT_BENCH"))
	if n <= 0 {
		t.Skip("AXM_PREFLIGHT_BENCH not set")
	}
	e := newPreflightAppScan(t, false)
	e.a.cfg.AxmDailySendQuota = 100000 // after only
	e.db.MustExec(`INSERT INTO subscribers(uuid,email,name,status,attribs)
		SELECT gen_random_uuid(), 'w'||g||'@example.invalid', 'S', 'enabled',
			jsonb_build_object('plan', 'x')
			|| CASE WHEN g % 5 = 0 THEN '{}'::jsonb ELSE jsonb_build_object('company', 'Acme') END
			|| CASE WHEN g % 2 = 0 THEN jsonb_build_object('follower', g) ELSE '{}'::jsonb END
			|| jsonb_build_object('k2', 'a', 'k3', 'b', 'k4', 'c', 'k5', 'd', 'k6', 'e', 'k7', 'f', 'k8', 'g', 'k9', 'h')
		FROM generate_series(1, $1) g`, n)
	e.db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status)
		SELECT id, $1, 'confirmed' FROM subscribers WHERE email LIKE 'w%@example.invalid'`, e.aList)
	for i := range 3 {
		id := e.pfCampaign("regular", "scheduled", e.aList)
		e.db.MustExec(`UPDATE campaigns SET send_at=NOW()+$2::INTERVAL WHERE id=$1`, id, fmt.Sprintf("%d hours", i+1))
	}
	if rows, _ := strconv.Atoi(os.Getenv("AXM_QUOTA_BENCH_ROWS")); rows > 0 {
		// Finished campaigns of all n people each, sent one after another over 30 days, in time order
		// (rows is rounded up to whole campaigns).
		camps := (rows + n - 1) / n
		start := time.Now()
		for c := range camps {
			id := e.pfCampaign("regular", "finished", e.aList)
			e.db.MustExec(`INSERT INTO axm_campaign_sends(campaign_id, subscriber_id, sent_at)
				SELECT $1, s.id, NOW() - INTERVAL '30 days' + ($2::FLOAT8 * INTERVAL '30 days') + (s.id * INTERVAL '50 milliseconds')
				FROM subscribers s WHERE s.email LIKE 'w%@example.invalid' ORDER BY s.id`, id, float64(c)/float64(camps))
		}
		rows = camps * n
		t.Logf("ledger: %d rows in %s", rows, time.Since(start).Round(time.Second))
	}
	e.db.MustExec(`ANALYZE`)

	target := fmt.Sprintf("/api/campaigns/%d/preflight", e.campID)
	id := strconv.Itoa(e.campID)
	keys := []string{"company", "follower", "k2", "k3", "k4", "k5", "k6", "k7", "k8", "k9"}
	const runs = 5
	for _, k := range []int{0, 1, 5, 10} {
		var b strings.Builder
		b.WriteString(`<p>Hi <a href="{{ UnsubscribeURL }}">x</a></p>`)
		for _, key := range keys[:k] {
			fmt.Fprintf(&b, "<p>{{ .Subscriber.Attribs.%s }}</p>", key)
		}
		e.db.MustExec(`UPDATE campaigns SET body=$2, content_type='html' WHERE id=$1`, e.campID, b.String())
		var times []time.Duration
		for i := 1; i <= runs; i++ {
			start := time.Now()
			pfRead(t, e, e.as(e.superAdmin), target, id)
			times = append(times, time.Since(start))
		}
		sorted := append([]time.Duration{}, times...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		t.Logf("window, %2d attributes read: median %s, runs %v", k, sorted[runs/2].Round(time.Millisecond), roundAll(times))
	}

	// The window of a scheduled campaign (the quota line counts the three scheduled beside it), one
	// attribute read.
	e.db.MustExec(`UPDATE campaigns SET send_at=NOW()+INTERVAL '2 hours' WHERE id=$1`, e.campID)
	{
		var times []time.Duration
		for range runs {
			start := time.Now()
			pfRead(t, e, e.as(e.superAdmin), target, id)
			times = append(times, time.Since(start))
		}
		sorted := append([]time.Duration{}, times...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		t.Logf("window, scheduled, 10 attributes read: median %s, runs %v", sorted[runs/2].Round(time.Millisecond), roundAll(times))
	}
	e.db.MustExec(`UPDATE campaigns SET send_at=NULL WHERE id=$1`, e.campID)

	// The new parts by themselves. after only
	ctx := context.Background()         // after only
	for _, k := range []int{1, 5, 10} { // after only
		var paths [][]string           // after only
		for _, key := range keys[:k] { // after only
			paths = append(paths, []string{key}) // after only
		} // after only
		var times []time.Duration // after only
		for range runs {          // after only
			start := time.Now()                                                                                   // after only
			if _, err := e.a.core.CountEmptyAttribs(ctx, e.campID, 0, false, paths, 10*time.Second); err != nil { // after only
				t.Fatal(err) // after only
			} // after only
			times = append(times, time.Since(start)) // after only
		} // after only
		t.Logf("empty attributes, %2d paths: runs %v", k, roundAll(times)) // after only
	} // after only
	var qt []time.Duration // after only
	for range runs {       // after only
		start := time.Now()                                                                               // after only
		use, err := e.a.core.SendQuotaUse(ctx, e.campID, time.Now().Add(time.Hour), true, 10*time.Second) // after only
		if err != nil || use.Scheduled != 3 {                                                             // after only
			t.Fatalf("%+v %v", use, err) // after only
		} // after only
		qt = append(qt, time.Since(start)) // after only
	} // after only
	t.Logf("quota read (3 scheduled, ledger rows in the window): runs %v", roundAll(qt)) // after only
}

func roundAll(ds []time.Duration) []string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = d.Round(time.Millisecond).String()
	}
	return out
}
