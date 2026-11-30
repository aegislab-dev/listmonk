package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
	null "gopkg.in/volatiletech/null.v6"
)

// Statistics dashboard (LST-64). Results are public to everyone who may see analytics, in
// every team: counts, rates, the name and the subject of a campaign. List details are scoped
// to the caller's own campaigns. Subscriber identities and message bodies stay behind their
// existing permissions.

const statsDefaultDays = 90

// statsRange reads ?from=&to= (RFC 3339 or YYYY-MM-DD); the default is the last 90 days.
func statsRange(c echo.Context) (time.Time, time.Time, error) {
	to := time.Now().UTC().Truncate(5 * time.Minute).Add(5 * time.Minute)
	from := to.AddDate(0, 0, -statsDefaultDays)
	parse := func(s string) (time.Time, error) {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t, nil
		}
		return time.Parse("2006-01-02", s)
	}
	if s := c.QueryParam("from"); s == "all" {
		from = time.Time{}
	} else if s != "" {
		t, err := parse(s)
		if err != nil {
			return from, to, echo.NewHTTPError(http.StatusBadRequest, "invalid from")
		}
		from = t
	}
	if s := c.QueryParam("to"); s != "" {
		t, err := parse(s)
		if err != nil {
			return from, to, echo.NewHTTPError(http.StatusBadRequest, "invalid to")
		}
		to = t
	}
	if !to.After(from) {
		return from, to, echo.NewHTTPError(http.StatusBadRequest, "invalid range")
	}
	return from, to, nil
}

// statsOwn limits dashboard details to campaigns the caller can read whose live
// recipient lists are all in their list scope.
func statsOwn(user auth.User, campaign models.StatsCampaign) bool {
	if !user.HasPerm(auth.PermCampaignsGet) && !user.HasPerm(auth.PermCampaignsGetAll) {
		return false
	}
	ids := make([]int, len(campaign.ListIDs))
	for i, id := range campaign.ListIDs {
		ids[i] = int(id)
	}
	return campaignIsOwn(user, ids)
}

// GetStatsCampaigns returns the campaigns of the range with their counts and the teams.
func (a *App) GetStatsCampaigns(c echo.Context) error {
	user := auth.GetUser(c)
	from, to, err := statsRange(c)
	if err != nil {
		return err
	}
	if c.QueryParam("overlap") == "true" {
		id := 0
		if raw := c.QueryParam("id"); raw != "" {
			id, err = strconv.Atoi(raw)
			if err != nil || id <= 0 {
				return echo.NewHTTPError(http.StatusBadRequest, "invalid campaign id")
			}
		}
		overlap, err := a.core.StatsOverlap(from, to, id)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, okResp{overlap})
	}
	camps, generatedAt, err := a.core.StatsCampaigns(from, to)
	if err != nil {
		return err
	}
	teams, err := a.core.StatsTeams()
	if err != nil {
		return err
	}
	for i := range camps {
		ca := &camps[i]
		ca.Own = statsOwn(user, *ca)
		if ca.Own {
			for j, id := range ca.ListIDs {
				ca.Lists = append(ca.Lists, models.StatsList{
					ID: int(id), Name: ca.ListNames[j], Source: ca.ListSources[j], CreatedAt: ca.ListCreatedAt[j],
				})
			}
		}
		// Proof v1 uses the current tracking configuration and whole-campaign event counts.
		historicalOff := ca.TrackingOff && ca.Viewers == 0 && ca.Clickers == 0
		ca.TrackingOff = historicalOff || !a.cfg.Privacy.IndividualTracking || a.cfg.Privacy.DisableTracking
		if !a.cfg.Privacy.IndividualTracking || a.cfg.Privacy.DisableTracking {
			ca.CombinedViewers, ca.CombinedClickers = null.Int{}, null.Int{}
		}
	}
	return c.JSON(http.StatusOK, okResp{struct {
		GeneratedAt time.Time              `json:"generated_at"`
		From        time.Time              `json:"from"`
		To          time.Time              `json:"to"`
		MyTeam      string                 `json:"my_team"`
		Teams       []models.StatsTeam     `json:"teams"`
		Campaigns   []models.StatsCampaign `json:"campaigns"`
	}{generatedAt, from, to, a.teamTagOf(user), teams, camps}})
}

// GetStatsRecipients returns the recipient groups (by=age|country) for everyone and for each
// team. Groups of fewer than 30 recipients are merged into "other" by the server.
func (a *App) GetStatsRecipients(c echo.Context) error {
	from, to, err := statsRange(c)
	if err != nil {
		return err
	}
	groups, err := a.core.StatsRecipients(from, to, c.QueryParam("by"), a.cfg.Privacy.IndividualTracking && !a.cfg.Privacy.DisableTracking)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, okResp{groups})
}

// GetStatsFlow returns the flow chart of one campaign (LST-88): the share of its recipients that opened, clicked
// or bounced by N hours after the send, next to the middle value and the middle half of comparable campaigns, or
// (view=daily) how many people did so for the first time on each day. Like the campaign analytics it asks for the
// right to read this campaign; the comparison group is made of aggregates only, as the dashboard's are.
func (a *App) GetStatsFlow(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id < 1 {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("globals.messages.invalidID"))
	}
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, c); err != nil {
		return err
	}

	q := c.QueryParams()
	o := models.StatsFlowOptions{
		Type: q.Get("type"), SameTeam: q.Get("team") != "0", Ratio: 0.5, Months: 6,
		Followups: q.Get("followups") == "1", Group: q.Get("group") != "0",
	}
	if o.Type != "views" && o.Type != "clicks" && o.Type != "bounces" {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "type"))
	}
	if s := q.Get("ratio"); s != "" {
		if o.Ratio, err = strconv.ParseFloat(s, 64); err != nil || o.Ratio < 0.05 || o.Ratio > 1 {
			return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "ratio"))
		}
	}
	if s := q.Get("months"); s != "" {
		if o.Months, err = strconv.Atoi(s); err != nil || o.Months < 1 || o.Months > 24 {
			return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "months"))
		}
	}

	var from, to *time.Time
	for name, dst := range map[string]**time.Time{"from": &from, "to": &to} {
		if s := q.Get(name); s != "" {
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", name))
			}
			*dst = &t
		}
	}

	tracking := a.cfg.Privacy.IndividualTracking && !a.cfg.Privacy.DisableTracking
	out, err := a.core.StatsFlow(id, o, tracking, q.Get("view") == "daily", from, to)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, okResp{out})
}
