package main

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
)

// dashboardPerms are the permissions that let a user see the company-wide dashboard counts
// (LST-73): the counts of lists, subscribers, campaigns and messages. A role that reads or
// manages everything in one of those areas, or the analytics, may see the sum; a role limited
// to its own lists (list:get, list:manage) may not read what the others hold. The frontend
// keeps the same list in frontend/src/views/Dashboard.vue (DASHBOARD_PERMS).
var dashboardPerms = []string{
	auth.PermListGetAll,
	auth.PermListManageAll,
	auth.PermSubscribersGetAll,
	auth.PermCampaignsGetAll,
	auth.PermCampaignsManageAll,
	auth.PermCampaignsGetAnalytics,
}

// dashboardChartPerms: the charts are the daily views and clicks of every campaign, which is
// analytics, so they ask for what the analytics routes ask for.
var dashboardChartPerms = []string{auth.PermCampaignsGetAnalytics}

// dashboardRoutes registers the dashboard routes behind the permission check pm.
func (a *App) dashboardRoutes(g *echo.Group, pm func(echo.HandlerFunc, ...string) echo.HandlerFunc) {
	g.GET("/api/dashboard/charts", pm(a.GetDashboardCharts, dashboardChartPerms...))
	g.GET("/api/dashboard/counts", pm(a.GetDashboardCounts, dashboardPerms...))

	// Subscribers per country (LST-99). No permission middleware: a member of a team who may read
	// only some lists is allowed too, so the handlers check the scope themselves.
	g.GET("/api/dashboard/countries/lists", a.GetDashboardCountryLists)
	g.GET("/api/dashboard/countries", a.GetDashboardCountries)
}

// isSuperAdmin is the same test as the permission middleware and the frontend's $can: the role of
// the user, not UserRoleID (a real user has the role moved to UserRole, so HasPerm and the list
// helpers of auth.User do not see a super admin with no permissions listed).
func isSuperAdmin(u auth.User) bool { return u.UserRole.ID == auth.SuperAdminRoleID }

// countryScope tells what a user may count on the dashboard: all subscribers (the company-wide
// dashboard permissions) and the lists (all of them, or the ones the user may read).
func countryScope(u auth.User) (overall, allLists bool, listIDs []int) {
	if isSuperAdmin(u) {
		return true, true, nil
	}
	for _, p := range dashboardPerms {
		if _, ok := u.PermissionsMap[p]; ok {
			overall = true
			break
		}
	}
	allLists, listIDs = u.GetPermittedLists(auth.PermTypeGet)
	return overall, allLists, listIDs
}

// GetDashboardCountryLists returns what the scope selector of the country card offers: whether
// "all subscribers" is allowed and the lists (archived ones too) the user may count.
func (a *App) GetDashboardCountryLists(c echo.Context) error {
	overall, all, ids := countryScope(auth.GetUser(c))
	if !overall && !all && len(ids) == 0 {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.Ts("globals.messages.permissionDenied", "name", "dashboard"))
	}
	lists := []models.CountryList{}
	if all || len(ids) > 0 {
		var err error
		if lists, err = a.core.CountryListChoices(all, ids); err != nil {
			return err
		}
	}
	return c.JSON(http.StatusOK, okResp{struct {
		Overall bool                 `json:"overall"`
		Lists   []models.CountryList `json:"lists"`
	}{overall, lists}})
}

// GetDashboardCountries returns the subscribers per country: of all subscribers, or of the list
// ?list_id=. Everything is shown as it is counted.
func (a *App) GetDashboardCountries(c echo.Context) error {
	overall, all, ids := countryScope(auth.GetUser(c))

	listID := 0
	if raw := c.QueryParam("list_id"); raw != "" {
		// An id outside the range of the database column is bad input, not a missing list.
		n64, err := strconv.ParseInt(raw, 10, 32)
		n := int(n64)
		if err != nil || n < 0 {
			return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "list_id"))
		}
		listID = n
	}
	denied := echo.NewHTTPError(http.StatusForbidden, a.i18n.Ts("globals.messages.permissionDenied", "name", "dashboard"))

	var head models.CountryList
	if listID == 0 {
		if !overall {
			return denied
		}
	} else {
		if !all && !slices.Contains(ids, listID) {
			return denied
		}
		// Every request looks the list up: a deleted list is a 404, whatever the cache holds,
		// and the name shown is the current one.
		var err error
		if head, err = a.core.CountryListHead(listID); err != nil {
			if errors.Is(err, core.ErrNotFound) {
				a.core.ForgetCountryCounts(listID)
				return echo.NewHTTPError(http.StatusNotFound, a.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.list}"))
			}
			return err
		}
	}

	out, err := a.core.CountryCounts(c.Request().Context(), listID, head.Dynamic)
	if err != nil {
		if errors.Is(err, core.ErrCountriesBusy) {
			return echo.NewHTTPError(http.StatusServiceUnavailable, a.i18n.T("stats.countries.fail.busy"))
		}
		if cerr := c.Request().Context().Err(); cerr != nil {
			return cerr // the client left
		}
		a.log.Printf("error counting subscribers by country: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("stats.errorReading"))
	}
	// The answer is shared by everybody who asks: the list's name and status are this request's.
	out.ListID, out.ListName, out.ListStatus, out.Dynamic = head.ID, head.Name, head.Status, head.Dynamic
	return c.JSON(http.StatusOK, okResp{out})
}
