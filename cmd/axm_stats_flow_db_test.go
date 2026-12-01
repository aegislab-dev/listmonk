package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
	null "gopkg.in/volatiletech/null.v6"
)

// LST-88: the flow chart of the campaign analytics screen and its comparison group.

func (e *reactionEnv) flowCampaign(name, status string, sent int, hoursAgo float64, list int, subs []int, openedAtHour float64) int {
	e.t.Helper()
	var id int
	e.get(&id, `INSERT INTO campaigns(uuid,name,subject,from_email,body,status,messenger,to_send,sent,started_at)
		VALUES(gen_random_uuid(),$1,'Subject of '||$1,'Synthetic <sender@synthetic-sender.dev>','<p>x</p>',$2,'email',$3,$3,NOW()-$4::FLOAT8*INTERVAL '1 hour') RETURNING id`, name, status, sent, hoursAgo)
	e.db.MustExec(`INSERT INTO campaign_lists(campaign_id,list_id,list_name) SELECT $1,id,name FROM lists WHERE id=$2`, id, list)
	if len(subs) > 0 {
		e.db.MustExec(`INSERT INTO campaign_views(campaign_id,subscriber_id,created_at)
			SELECT c.id, s, c.started_at + $3::FLOAT8*INTERVAL '1 hour' FROM UNNEST($2::INT[]) s, campaigns c WHERE c.id=$1`, id, pq.Array(subs), openedAtHour)
	}
	return id
}

type flowOut struct {
	Team      string `json:"team"`
	State     string `json:"state"`
	Sent      int    `json:"sent"`
	GroupN    int    `json:"group_n"`
	GroupSent int    `json:"group_sent"`
	GroupMin  int    `json:"group_sent_min"`
	GroupMax  int    `json:"group_sent_max"`
	Group     []struct {
		ID int `json:"id"`
	} `json:"group"`
	Points []struct {
		H       int      `json:"h"`
		P25     *float64 `json:"p25"`
		P50     *float64 `json:"p50"`
		P75     *float64 `json:"p75"`
		Target  *float64 `json:"target"`
		TargetN *int     `json:"target_n"`
	} `json:"points"`
	Daily []models.StatsFlowDay `json:"daily"`
}

func TestStatsFlowGroupAndCurve(t *testing.T) {
	e := newReactionEnv(t)
	e.db.MustExec(`DELETE FROM campaigns WHERE id = $1`, e.campID)
	subs := make([]int, 30)
	for i := range subs {
		subs[i] = e.addSub("enabled", "confirmed")
	}

	// The campaign: 1000 sent five days ago, 10 people open it after half an hour and 10 more after 12 hours.
	target := e.flowCampaign("Target", "finished", 1000, 120, e.aList, subs[:10], 0.5)
	e.db.MustExec(`INSERT INTO campaign_views(campaign_id,subscriber_id,created_at)
		SELECT c.id, s, c.started_at + INTERVAL '12 hours' FROM UNNEST($2::INT[]) s, campaigns c WHERE c.id=$1`, target, pq.Array(subs[10:20]))
	// The group: the same team, a similar size, settled and tracked. After half an hour 1%, 2% and 3% had opened.
	g1 := e.flowCampaign("G1", "finished", 1000, 240, e.aList, subs[:10], 0.5)
	e.flowCampaign("G2", "finished", 1000, 240, e.aList, subs[:20], 0.5)
	e.flowCampaign("G3", "finished", 1000, 240, e.aList, subs[:30], 0.5)
	// Left out of it: another team, too big, too young, no tracking, a follow-up, still running.
	other := e.flowCampaign("Other team", "finished", 1000, 240, e.bList, subs[:30], 0.5)
	e.flowCampaign("Too big", "finished", 3000, 240, e.aList, subs[:30], 0.5)
	e.flowCampaign("Too young", "finished", 1000, 24, e.aList, subs[:30], 0.5)
	e.flowCampaign("Untracked", "finished", 1000, 240, e.aList, nil, 0)
	e.flowCampaign("Running", "running", 1000, 240, e.aList, subs[:30], 0.5)
	followup := e.flowCampaign("Follow-up", "finished", 1000, 240, e.aList, subs[:30], 0.5)
	e.db.MustExec(`INSERT INTO axm_campaign_followups(campaign_id,parent_campaign_id,list_uuid,condition) VALUES($1,$2,gen_random_uuid(),'{"open":"any","click":"any"}')`, followup, g1)

	router := echo.New()
	initHTTPHandlers(router, e.a)
	const token = "synthetic-token"
	member := e.member
	member.Password = null.StringFrom(auth.HashAPIToken(token))
	e.a.auth.CacheAPIUsers([]auth.User{member})
	get := func(path string) (int, flowOut) {
		t.Helper()
		core.ResetStatsCache()
		req := httptest.NewRequest(http.MethodGet, path, strings.NewReader(""))
		req.SetBasicAuth(member.Username, token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var res struct{ Data flowOut }
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Code, res.Data
	}
	url := func(id int, q string) string { return fmt.Sprintf("/api/stats/campaigns/%d/flow?%s", id, q) }
	near := func(got *float64, want float64) bool { return got != nil && math.Abs(*got-want) < 0.01 }

	code, out := get(url(target, "type=views"))
	if code != http.StatusOK || out.State != "ok" || out.Sent != 1000 || out.Team != "팀:가" {
		t.Fatalf("flow: %d %+v", code, out)
	}
	if out.GroupN != 3 || out.GroupSent != 3000 || out.GroupMin != 1000 || out.GroupMax != 1000 || len(out.Group) != 3 {
		t.Errorf("the group is the three comparable campaigns: %+v", out)
	}
	for _, g := range out.Group {
		if g.ID == other || g.ID == followup {
			t.Errorf("campaign %d is not comparable", g.ID)
		}
	}
	if len(out.Points) != models.StatsFlowHours+1 {
		t.Fatalf("hours 0..72: %d points", len(out.Points))
	}
	p := out.Points
	if !near(p[0].P50, 0) || !near(p[0].Target, 0) {
		t.Errorf("nobody has opened at hour 0: %+v", p[0])
	}
	// Half an hour: the middle of 1%, 2%, 3% and the half of them between 1.5% and 2.5%. The campaign has 1% at hour 1, 2% by hour 13.
	if !near(p[1].P50, 2) || !near(p[1].P25, 1.5) || !near(p[1].P75, 2.5) || !near(p[1].Target, 1) {
		t.Errorf("hour 1: %+v", p[1])
	}
	if !near(p[24].Target, 2) || !near(p[72].Target, 2) {
		t.Errorf("the campaign's own line: %+v %+v", p[24], p[72])
	}

	// Everyone, not only the team: the other team's campaign joins. Follow-ups join when asked for.
	if _, all := get(url(target, "type=views&team=0")); all.GroupN != 4 || !near(all.Points[1].P50, 2.5) {
		t.Errorf("all teams: %+v", all)
	}
	if _, fu := get(url(target, "type=views&followups=1")); fu.GroupN != 4 {
		t.Errorf("with follow-ups: %+v", fu)
	}
	// Ten percent either way still takes the 1000s, none of the 3000 one.
	if _, narrow := get(url(target, "type=views&ratio=0.1")); narrow.GroupN != 3 {
		t.Errorf("narrow window: %+v", narrow)
	}
	// Several campaigns on one screen ask without a group.
	if _, alone := get(url(target, "type=views&group=0")); alone.GroupN != 0 || alone.Points[1].P50 != nil || !near(alone.Points[1].Target, 1) {
		t.Errorf("without a group: %+v", alone.Points[1])
	}
	// Clicks use the clicks. Nobody clicked, so every curve is flat at 0 and the group has no campaign with a click or a view... views make them tracked.
	if _, clicks := get(url(target, "type=clicks")); clicks.State != "ok" || !near(clicks.Points[24].Target, 0) || clicks.GroupN != 3 {
		t.Errorf("clicks: %+v", clicks)
	}

	// Bounces: the campaign's own line, no group.
	e.db.MustExec(`INSERT INTO bounces(subscriber_id,campaign_id,type,source,created_at)
		SELECT s, c.id, 'hard', 'api', c.started_at + INTERVAL '2 hours' FROM UNNEST($2::INT[]) s, campaigns c WHERE c.id=$1`, target, pq.Array(subs[:2]))
	if _, b := get(url(target, "type=bounces")); b.GroupN != 0 || !near(b.Points[1].Target, 0) || !near(b.Points[3].Target, 0.2) {
		t.Errorf("bounces: %+v %+v", b.GroupN, b.Points[3])
	}

	// A bounce is told as a count: exact, not got back from a rounded share (50,000 sent, 26 bounced: 0.052%).
	big := e.flowCampaign("Big", "finished", 50000, 120, e.aList, nil, 0)
	e.db.MustExec(`INSERT INTO bounces(subscriber_id,campaign_id,type,source,created_at)
		SELECT s, c.id, 'hard', 'api', c.started_at + INTERVAL '2 hours' FROM UNNEST($2::INT[]) s, campaigns c WHERE c.id=$1`, big, pq.Array(subs[:26]))
	if _, b := get(url(big, "type=bounces")); b.Points[3].TargetN == nil || *b.Points[3].TargetN != 26 || b.Points[1].TargetN == nil || *b.Points[1].TargetN != 0 {
		t.Errorf("bounce count: %+v", b.Points[3])
	}

	// Days are Korea time days, whatever the hour the test runs at: this campaign went out at 23:50 Korea time on
	// 2026-02-10 (14:50 UTC). Five people opened at 23:56 that day and three at 00:20 the next; one of the first five
	// opened again the day after. Counted by the UTC day they would all be one day.
	fixed := e.flowCampaign("Fixed days", "finished", 1000, 120, e.aList, nil, 0)
	e.db.MustExec(`UPDATE campaigns SET started_at = '2026-02-10 14:50:00+00' WHERE id = $1`, fixed)
	e.db.MustExec(`INSERT INTO campaign_views(campaign_id,subscriber_id,created_at)
		SELECT $1, s, '2026-02-10 14:56:00+00'::TIMESTAMPTZ FROM UNNEST($2::INT[]) s`, fixed, pq.Array(subs[:5]))
	e.db.MustExec(`INSERT INTO campaign_views(campaign_id,subscriber_id,created_at)
		SELECT $1, s, '2026-02-10 15:20:00+00'::TIMESTAMPTZ FROM UNNEST($2::INT[]) s`, fixed, pq.Array(subs[5:8]))
	e.db.MustExec(`INSERT INTO campaign_views(campaign_id,subscriber_id,created_at) VALUES ($1,$2,'2026-02-11 21:50:00+00')`, fixed, subs[0])
	days := func(q string) map[string]int {
		t.Helper()
		_, d := get(url(fixed, "type=views&view=daily"+q))
		got := map[string]int{}
		for _, x := range d.Daily {
			got[x.Day] = x.Count
		}
		return got
	}
	if got := days(""); len(got) != 2 || got["2026-02-10"] != 5 || got["2026-02-11"] != 3 {
		t.Errorf("days in Korea time, a person once: %v", got)
	}
	// Dates limit the day of the first reaction: the one who opened before them and again after is not new.
	if got := days("&from=2026-02-10T15:00:00Z"); len(got) != 1 || got["2026-02-11"] != 3 {
		t.Errorf("from the 11th: %v", got)
	}
	if got := days("&from=2026-02-10T15:00:00Z&to=2026-02-10T15:10:00Z"); len(got) != 0 {
		t.Errorf("nobody reacted for the first time in that gap: %v", got)
	}

	// A campaign sent while tracking was off is in nobody's group and gets no line of its own.
	offCampaign := e.flowCampaign("Sent with tracking off", "finished", 1000, 300, e.aList, subs[:30], 0.5)
	offTarget := e.flowCampaign("Target with tracking off", "finished", 1000, 200, e.aList, subs[:10], 0.5)
	e.db.MustExec(`INSERT INTO axm_tracking_off(started_at, ended_at) SELECT started_at - INTERVAL '1 hour', started_at + INTERVAL '1 hour' FROM campaigns WHERE id IN ($1, $2)`, offCampaign, offTarget)
	if _, o := get(url(target, "type=views")); o.GroupN != 3 {
		t.Errorf("a campaign sent with tracking off is not in the group: %+v", o)
	}
	if _, o := get(url(offTarget, "type=views")); o.State != "untracked" || len(o.Points) != 0 {
		t.Errorf("a campaign sent with tracking off has no line: %+v", o)
	}

	// States of the campaign itself.
	draft := e.flowCampaign("Draft", "draft", 0, 1, e.aList, nil, 0)
	e.db.MustExec(`UPDATE campaigns SET started_at = NULL WHERE id = $1`, draft)
	small := e.flowCampaign("Small", "finished", 150, 240, e.aList, subs[:5], 0.5)
	untracked := e.flowCampaign("Untracked target", "finished", 1000, 240, e.aList, nil, 0)
	for id, state := range map[int]string{draft: "notSent", small: "small", untracked: "untracked"} {
		if code, o := get(url(id, "type=views")); code != http.StatusOK || o.State != state || len(o.Points) != 0 {
			t.Errorf("campaign %d: %d %+v, want %s", id, code, o, state)
		}
	}
	e.a.cfg.Privacy.DisableTracking = true
	if _, o := get(url(target, "type=views")); o.State != "untracked" {
		t.Errorf("tracking off for everyone: %+v", o)
	}
	e.a.cfg.Privacy.DisableTracking = false

	// What may not be asked.
	if code, _ := get(url(target, "type=nope")); code != http.StatusBadRequest {
		t.Errorf("type: %d", code)
	}
	if code, _ := get(url(target, "type=views&ratio=2")); code != http.StatusBadRequest {
		t.Errorf("ratio: %d", code)
	}
	if code, _ := get(url(target, "type=views&months=99")); code != http.StatusBadRequest {
		t.Errorf("months: %d", code)
	}
	if code, _ := get(url(other, "type=views")); code != http.StatusForbidden {
		t.Errorf("another team's campaign: %d", code)
	}
}
