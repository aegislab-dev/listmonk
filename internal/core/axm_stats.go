package core

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
)

// Statistics dashboard (LST-64). The numbers are aggregates of every team, the same for
// everyone, so they are cached for a few minutes whoever asks; what a person may see of them
// is decided after the cache, by the handler.
const statsCacheTTL = 5 * time.Minute

type statsCacheEntry struct {
	at   time.Time
	data any
}

var (
	statsCacheMu sync.Mutex
	statsCache   = map[string]statsCacheEntry{}
)

func statsCached(key string, load func() (any, error)) (statsCacheEntry, error) {
	statsCacheMu.Lock()
	e, ok := statsCache[key]
	statsCacheMu.Unlock()
	if ok && time.Since(e.at) < statsCacheTTL {
		return e, nil
	}
	// Run the database query without holding up reads of other cache entries.
	d, err := load()
	if err != nil {
		return statsCacheEntry{}, err
	}
	e = statsCacheEntry{at: time.Now(), data: d}
	statsCacheMu.Lock()
	if len(statsCache) > 64 {
		statsCache = map[string]statsCacheEntry{}
	}
	statsCache[key] = e
	statsCacheMu.Unlock()
	return e, nil
}

// ResetStatsCache forgets the cached statistics (tests).
func ResetStatsCache() {
	statsCacheMu.Lock()
	statsCache = map[string]statsCacheEntry{}
	statsCacheMu.Unlock()
}

// StatsCampaigns returns a copy of the campaign results for [from, to) and their snapshot time.
func (c *Core) StatsCampaigns(from, to time.Time) ([]models.StatsCampaign, time.Time, error) {
	// The sender finishes the campaign in the database. Check completed follow-ups before
	// reusing a period so a request after that commit cannot see the old empty history.
	var followupVersion string
	if err := c.q.AxmStatsFollowupVersion.Get(&followupVersion, from, to); err != nil {
		c.log.Printf("error reading completed follow-ups for campaign statistics: %v", err)
		return nil, time.Time{}, echo.NewHTTPError(http.StatusInternalServerError, c.i18n.T("stats.errorReading"))
	}
	key := "c|" + from.UTC().Format(time.RFC3339Nano) + "|" + to.UTC().Format(time.RFC3339Nano) + "|" + followupVersion
	entry, err := statsCached(key, func() (any, error) {
		out := []models.StatsCampaign{}
		if err := c.q.AxmStatsCampaigns.Select(&out, from, to, models.TeamTagPrefix, models.StatsSourceTagPrefix); err != nil {
			c.log.Printf("error reading campaign statistics: %v", err)
			return nil, echo.NewHTTPError(http.StatusInternalServerError, c.i18n.T("stats.errorReading"))
		}
		return out, nil
	})
	if err != nil {
		return nil, time.Time{}, err
	}
	return slices.Clone(entry.data.([]models.StatsCampaign)), entry.at, nil
}

// StatsOverlap is loaded separately from the campaign results to keep them responsive.
func (c *Core) StatsOverlap(from, to time.Time, id int) ([]models.StatsOverlap, error) {
	key := "o|" + from.UTC().Format(time.RFC3339Nano) + "|" + to.UTC().Format(time.RFC3339Nano) + "|" + strconv.Itoa(id)
	d, err := statsCached(key, func() (any, error) {
		out := []models.StatsOverlap{}
		if err := c.q.AxmStatsOverlap.Select(&out, from, to, id, models.TeamTagPrefix, models.StatsNoTeamKey); err != nil {
			c.log.Printf("error reading send overlap: %v", err)
			return nil, echo.NewHTTPError(http.StatusInternalServerError, c.i18n.T("stats.errorReading"))
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return d.data.([]models.StatsOverlap), nil
}

// StatsTeams returns every team role with its list count.
func (c *Core) StatsTeams() ([]models.StatsTeam, error) {
	out := []models.StatsTeam{}
	if err := c.q.AxmStatsTeams.Select(&out); err != nil {
		c.log.Printf("error reading teams: %v", err)
		return nil, echo.NewHTTPError(http.StatusInternalServerError, c.i18n.T("stats.errorReading"))
	}
	return out, nil
}

// StatsRecipients sums the send records of the finished campaigns by group (by = "age" or
// "country") for everyone (team "") and for each team tag of the campaign, and merges the
// groups of fewer than models.StatsMinGroup recipients into models.StatsOtherKey.
func (c *Core) StatsRecipients(from, to time.Time, by string, tracking bool) ([]models.StatsRecipientGroup, error) {
	if by != "age" && by != "country" {
		return nil, echo.NewHTTPError(http.StatusBadRequest, c.i18n.Ts("globals.messages.invalidFields", "name", "by"))
	}
	d, err := statsCached("r|"+by+"|"+strconv.FormatBool(tracking)+"|"+from.UTC().Format(time.RFC3339Nano)+"|"+to.UTC().Format(time.RFC3339Nano), func() (any, error) {
		groups := []models.StatsRecipientGroup{}
		if err := c.q.AxmStatsRecipients.Select(&groups, from, to, by, models.TeamTagPrefix,
			models.StatsMinGroup, models.StatsNoTeamKey, models.StatsOtherKey, tracking); err != nil {
			c.log.Printf("error reading recipient statistics: %v", err)
			return nil, echo.NewHTTPError(http.StatusInternalServerError, c.i18n.T("stats.errorReading"))
		}
		return groups, nil
	})
	if err != nil {
		return nil, err
	}
	return d.data.([]models.StatsRecipientGroup), nil
}

// StatsFlow answers the campaign analytics flow chart (LST-88). Like the other statistics it is cached for a few
// minutes: it counts the opens of the whole comparison group. daily is the days of the campaign's own events
// (from, to: the picked dates, nil for none) instead of the hours.
func (c *Core) StatsFlow(id int, o models.StatsFlowOptions, trackingOn, daily bool, from, to *time.Time) (models.StatsFlow, error) {
	fail := func(err error) (models.StatsFlow, error) {
		c.log.Printf("error reading the campaign flow: %v", err)
		return models.StatsFlow{}, echo.NewHTTPError(http.StatusInternalServerError, c.i18n.T("stats.errorReading"))
	}
	var t models.StatsFlowTarget
	if err := c.q.AxmStatsFlowTarget.Get(&t, id, models.TeamTagPrefix); err != nil {
		if err == sql.ErrNoRows {
			return models.StatsFlow{}, echo.NewHTTPError(http.StatusBadRequest, c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.campaign}"))
		}
		return fail(err)
	}

	out := models.StatsFlow{State: models.StatsFlowOK, Sent: t.Sent, Group: []models.StatsFlowCampaign{}, Points: []models.StatsFlowPoint{}}
	if len(t.Teams) > 0 {
		out.Team = t.Teams[0]
	}
	switch {
	case !t.StartedAt.Valid || t.Sent == 0 || t.Status == "draft" || t.Status == "scheduled":
		out.State = models.StatsFlowNotSent
		return out, nil
	// A campaign sent while tracking was off is not compared, as it is not in anyone's group.
	case o.Type != "bounces" && (!trackingOn || !t.Tracked || t.TrackingOff):
		out.State = models.StatsFlowUntracked
		return out, nil
	case o.Type != "bounces" && t.Sent < models.StatsFlowMinSent:
		out.State = models.StatsFlowSmall
		return out, nil
	}

	if daily {
		days := []models.StatsFlowDay{}
		if err := c.q.AxmStatsFlowDaily.Select(&days, id, o.Type, from, to); err != nil {
			return fail(err)
		}
		out.Daily = days
		return out, nil
	}

	group := o.Group && o.Type != "bounces"
	key := fmt.Sprintf("f|%d|%s|%t|%g|%d|%t|%t", id, o.Type, o.SameTeam, o.Ratio, o.Months, o.Followups, group)
	d, err := statsCached(key, func() (any, error) {
		var row models.StatsFlowRow
		if err := c.q.AxmStatsFlow.Get(&row, id, o.Type, o.SameTeam, o.Ratio, o.Months, o.Followups,
			models.TeamTagPrefix, models.StatsFlowMinSent, models.StatsFlowSettleDays, models.StatsFlowHours, models.StatsFlowListMax, group); err != nil {
			return nil, err
		}
		res := models.StatsFlow{GroupN: row.GroupN, GroupSent: row.GroupSent, GroupMin: row.GroupMin, GroupMax: row.GroupMax,
			Group: []models.StatsFlowCampaign{}, Points: []models.StatsFlowPoint{}}
		if err := json.Unmarshal(row.Campaigns, &res.Group); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.Points, &res.Points); err != nil {
			return nil, err
		}
		return res, nil
	})
	if err != nil {
		return fail(err)
	}
	r := d.data.(models.StatsFlow)
	r.State, r.Sent, r.Team = out.State, out.Sent, out.Team
	return r, nil
}
