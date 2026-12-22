package main

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
)

// LST-127: the attribute and quota lines of the pre-send window, from their facts.

func lineKeys(cs []models.PreflightCheck) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Key+"."+c.Level)
	}
	return out
}

func TestAttribChecks(t *testing.T) {
	items := []attribItem{{Key: "company", N: 3}, {Key: "follower", N: 0}}
	cases := []struct {
		name string
		f    *attribFacts
		want []string
	}{
		{"nothing read", &attribFacts{}, nil},
		{"some empty", &attribFacts{Items: items, Counted: true, AnyEmpty: 3}, []string{"attribs.missing.warn"}},
		{"none empty", &attribFacts{Items: items, Counted: true}, []string{"attribs.missing.ok"}},
		{"only guarded", &attribFacts{Guarded: []attribItem{{Key: "company", Guarded: true}}}, []string{"attribs.missing.ok"}},
		{"count failed: no number", &attribFacts{Items: items, CountError: "시간 초과"}, []string{"attribs.uncounted.info"}},
		{"cannot tell", &attribFacts{Unknown: "본문"}, []string{"attribs.unknown.info"}},
		{"subject no value", &attribFacts{NoValue: &noValueFacts{Keys: "company", Text: "<no value> 님"}}, []string{"subject.novalue.warn"}},
		{"header no value", &attribFacts{NoValue: &noValueFacts{Header: "X-Tag", Keys: "tag"}}, []string{"header.novalue.warn"}},
		{"render skip", &attribFacts{Skip: &renderSkipFacts{Where: "본문 1행", Func: "gt", Key: "follower", K: 10, N: 1}}, []string{"render.skip.warn"}},
		{"render skip, no key", &attribFacts{Skip: &renderSkipFacts{Where: "본문", Func: "gt"}}, []string{"render.skipFunc.warn"}},
		{"render skip, no func", &attribFacts{Skip: &renderSkipFacts{Where: "본문", Key: "a.b"}}, []string{"render.skipKey.warn"}},
		{"render skip, neither", &attribFacts{Skip: &renderSkipFacts{Where: "본문"}}, []string{"render.skipAny.warn"}},
		{"not an e-mail campaign that compiles", nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := lineKeys(attribChecks(c.f)); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("%v, want %v", got, c.want)
			}
		})
	}
	// An uncounted line carries no count, a counted one the counts.
	cs := attribChecks(&attribFacts{Items: items, CountError: "x"})
	if got := cs[0].Params["items"].([]attribItem); got[0].N != 0 || got[1].N != 0 {
		t.Fatalf("uncounted items carry numbers: %+v", got)
	}
	cs = attribChecks(&attribFacts{Items: items, Counted: true, AnyEmpty: 3, More: 2})
	if cs[0].Params["n"] != 3 || cs[0].Params["more"] != 2 {
		t.Fatalf("%+v", cs[0].Params)
	}
}

func TestQuotaChecks(t *testing.T) {
	use := core.SendQuotaUse{Used: 60, Running: 1, RunningLeft: 10, Cairn: 1, CairnLeft: 5, Scheduled: 2, ScheduledPeople: 20}
	cases := []struct {
		name string
		f    quotaFacts
		want []string
		p    map[string]any
	}{
		{"within", quotaFacts{Limit: 100, Mails: 20, Use: use, MaxErrors: 1000}, []string{"quota.ok.ok"},
			map[string]any{"used": 60, "mails": 20, "others": 15, "total": 95, "limit": 100}},
		{"exactly at the limit is within", quotaFacts{Limit: 95, Mails: 20, Use: use}, []string{"quota.ok.ok"}, nil},
		{"over by itself", quotaFacts{Limit: 70, Mails: 20, Use: use, MaxErrors: 1000}, []string{"quota.over.warn"},
			map[string]any{"total": 80, "over": 10, "max": 1000}},
		{"over with the others", quotaFacts{Limit: 90, Mails: 20, Use: use}, []string{"quota.overWithOthers.warn"},
			map[string]any{"k": 2, "cairn": 1, "others": 15, "total": 95, "over": 5}},
		{"scheduled, within", quotaFacts{Limit: 200, Mails: 20, Use: use, Scheduled: true}, []string{"quota.scheduled.info"},
			map[string]any{"k": 2, "scheduled": 20, "total": 100, "left": 100}},
		{"scheduled, over", quotaFacts{Limit: 90, Mails: 20, Use: use, Scheduled: true}, []string{"quota.scheduled.warn"},
			map[string]any{"total": 100, "over": 10}},
		{"no quota set", quotaFacts{Mails: 20, Use: use}, []string{"quota.unknown.info"},
			map[string]any{"used": 60, "mails": 20, "total": 80}},
		{"read failed", quotaFacts{Limit: 100, Mails: 20, Failed: "조회 실패"}, []string{"quota.unknown.warn"},
			map[string]any{"error": "조회 실패", "mails": 20}},
		{"window on", quotaFacts{Limit: 100, Mails: 1, Window: true, WindowRate: 500, WindowEvery: time.Hour}, []string{"quota.ok.ok", "window.limit.info"},
			nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cs := quotaChecks(&c.f)
			if got := lineKeys(cs); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("%v, want %v", got, c.want)
			}
			for k, v := range c.p {
				if cs[0].Params[k] != v {
					t.Fatalf("%s = %v, want %v (%+v)", k, cs[0].Params[k], v, cs[0].Params)
				}
			}
		})
	}
	if quotaChecks(nil) != nil {
		t.Fatal("no facts, no lines")
	}
	if cs := quotaChecks(&quotaFacts{Window: true, WindowRate: 500, WindowEvery: 90 * time.Second}); cs[1].Params["seconds"] != 90 {
		t.Fatalf("%+v", cs[1].Params)
	}
}

// A count of empty attributes over other people than the window's is not shown (no number is
// better than a wrong one), nor one that failed.
func TestCountUnusable(t *testing.T) {
	for _, tc := range []struct {
		ac       attribCount
		willSend int
		want     string
	}{
		{attribCount{res: core.EmptyAttribs{Total: 8}}, 8, ""},
		{attribCount{res: core.EmptyAttribs{Total: 8}}, 7, "countMismatch"},
		{attribCount{res: core.EmptyAttribs{Total: 0}}, 3, "countMismatch"},
		{attribCount{err: context.DeadlineExceeded, res: core.EmptyAttribs{Total: 8}}, 8, "countFailed"},
	} {
		if got := countUnusable(&tc.ac, tc.willSend); got != tc.want {
			t.Errorf("%+v over %d: %q, want %q", tc.ac.res, tc.willSend, got, tc.want)
		}
	}
}

// A quota read that ran out of time says so (approved design v1 ④-2), other failures say they failed.
func TestQuotaFailReason(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&pq.Error{Code: "57014", Message: "canceling statement due to statement timeout"}, "quotaTimeout"},
		{fmt.Errorf("reading: %w", context.DeadlineExceeded), "quotaTimeout"},
		{&pq.Error{Code: "42P01"}, "quotaFailed"},
		{errors.New("connection refused"), "quotaFailed"},
	} {
		if got := quotaFailReason(tc.err); got != tc.want {
			t.Errorf("%v: %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestDailySendQuota(t *testing.T) {
	for in, want := range map[string]int{"": 0, " ": 0, "100000": 100000, "100_000": 100000, "100,000": 100000, "0": 0, "-5": 0, "lots": 0} {
		if got := dailySendQuota(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
}
