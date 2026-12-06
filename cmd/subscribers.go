package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/internal/i18n"
	"github.com/knadh/listmonk/internal/notifs"
	"github.com/knadh/listmonk/internal/subimporter"
	"github.com/knadh/listmonk/internal/utils"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

const (
	dummyUUID = "00000000-0000-0000-0000-000000000000"
)

// subQueryReq is a "catch all" struct for reading various
// subscriber related requests.
type subQueryReq struct {
	Search             string `json:"search"`
	Query              string `json:"query"`
	ListIDs            []int  `json:"list_ids"`
	TargetListIDs      []int  `json:"target_list_ids"`
	SubscriberIDs      []int  `json:"ids"`
	Action             string `json:"action"`
	Status             string `json:"status"`
	SubscriptionStatus string `json:"subscription_status"`
	All                bool   `json:"all"`

	// AttribFilter holds the attribute conditions of the subscribers table (a JSON array).
	AttribFilter json.RawMessage `json:"attrib_filter"`
}

// subOptin contains the data that's passed to the double opt-in e-mail template.
type subOptin struct {
	models.Subscriber

	OptinURL string
	UnsubURL string
	Lists    []models.List
}

var (
	dummySubscriber = models.Subscriber{
		Email:   "demo@listmonk.app",
		Name:    "Demo Subscriber",
		UUID:    dummyUUID,
		Attribs: models.JSON{"city": "Bengaluru"},
	}
)

// GetSubscriber handles the retrieval of a single subscriber by ID.
func (a *App) GetSubscriber(c echo.Context) error {
	user := auth.GetUser(c)

	// Check if the user has access to at least one of the lists on the subscriber.
	id := getID(c)
	if err := a.hasSubPerm(user, []int{id}); err != nil {
		return err
	}

	// Fetch the subscriber from the DB.
	out, err := a.core.GetSubscriber(id, "", "")
	if err != nil {
		return err
	}

	maskRestrictedSubLists(user, &out)
	one := []models.Subscriber{out}
	a.attachOtherTeams(user, one)
	a.attachLocked(user, one)
	out = one[0]

	return c.JSON(http.StatusOK, okResp{out})
}

// GetSubscriberActivity handles the retrieval of a subscriber's campaign views and link clicks.
func (a *App) GetSubscriberActivity(c echo.Context) error {
	user := auth.GetUser(c)

	// Check if the user has access to at least one of the lists on the subscriber.
	id := getID(c)
	if err := a.hasSubPerm(user, []int{id}); err != nil {
		return err
	}

	// Fetch the subscriber activity from the DB.
	out, err := a.core.GetSubscriberActivity(id)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// QuerySubscribers handles querying subscribers based on an arbitrary SQL expression.
func (a *App) QuerySubscribers(c echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	// Filter list IDs by permission.
	listIDs, err := a.filterListQueryByPerm("list_id", c.QueryParams(), user)
	if err != nil {
		return err
	}

	// Does the user have the subscribers:sql_query permission?
	query := formatSQLExp(c.FormValue("query"))
	if query != "" {
		if !user.HasPerm(auth.PermSubscribersSqlQuery) {
			return echo.NewHTTPError(http.StatusForbidden,
				a.i18n.Ts("globals.messages.permissionDenied", "name", auth.PermSubscribersSqlQuery))
		}
	}

	// Attribute conditions picked on the subscribers table. They are data, not SQL, so they
	// do not need the sql_query permission. The response keeps reporting the user's own query.
	filtered, err := a.withAttribFilter(query, []byte(c.FormValue("attrib_filter")))
	if err != nil {
		return err
	}

	var (
		searchStr = strings.TrimSpace(c.FormValue("search"))
		subStatus = c.FormValue("subscription_status")
		order     = c.FormValue("order")
		orderBy   = c.FormValue("order_by")
		pg        = a.pg.NewFromURL(c.Request().URL.Query())
	)

	// The condition stays inside its own parentheses (LST-110).
	if err := a.core.CheckSQLExp(core.SQLExpCheck{Kind: core.SQLExpSearch, Exp: query, WithAttrib: filtered != query,
		Search: searchStr, SubStatus: subStatus, ListIDs: listIDs, Offset: pg.Offset, Limit: pg.Limit}); err != nil {
		return err
	}

	// Query subscribers from the DB.
	res, total, err := a.core.QuerySubscribers(searchStr, filtered, listIDs, subStatus, order, orderBy, pg.Offset, pg.Limit)
	if err != nil {
		return err
	}

	for i := range res {
		maskRestrictedSubLists(user, &res[i])
	}
	a.attachOtherTeams(user, res)
	a.attachLocked(user, res)

	out := models.PageResults{
		Query:   query,
		Search:  searchStr,
		Results: res,
		Total:   total,
		Page:    pg.Page,
		PerPage: pg.PerPage,
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// ExportSubscribers handles querying subscribers based on an arbitrary SQL expression.
func (a *App) ExportSubscribers(c echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	// Filter list IDs by permission.
	listIDs, err := a.filterListQueryByPerm("list_id", c.QueryParams(), user)
	if err != nil {
		return err
	}

	// Export only specific subscriber IDs?
	subIDs, err := getQueryInts("id", c.QueryParams())
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("globals.messages.invalidID"))
	}

	// Filter by subscription status
	subStatus := c.QueryParam("subscription_status")

	// Does the user have the subscribers:sql_query permission?
	var (
		searchStr = strings.TrimSpace(c.FormValue("search"))
		query     = formatSQLExp(c.FormValue("query"))
	)
	if query != "" {
		if !user.HasPerm(auth.PermSubscribersSqlQuery) {
			return echo.NewHTTPError(http.StatusForbidden,
				a.i18n.Ts("globals.messages.permissionDenied", "name", auth.PermSubscribersSqlQuery))
		}
	}

	userExp := query
	query, err = a.withAttribFilter(query, []byte(c.FormValue("attrib_filter")))
	if err != nil {
		return err
	}

	// Attribute columns shown on the subscribers table are added as columns of their own
	// after the fixed ones. The "attributes" column keeps the complete JSON.
	header := []string{"uuid", "email", "name", "attributes", "status", "created_at", "updated_at"}
	attribCols, attribHeaders, err := core.ExportAttribColumns(c.QueryParams()["attrib_col"], header)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "attrib_col"))
	}
	header = append(header, attribHeaders...)

	// The condition stays inside its own parentheses. This is the one check of the export: it
	// is made before the first byte of the CSV goes out, and every batch runs the same
	// statement with another cursor (LST-110).
	if err := a.core.CheckSQLExp(core.SQLExpCheck{Kind: core.SQLExpExport, Exp: userExp, WithAttrib: query != userExp,
		Search: searchStr, SubStatus: subStatus, ListIDs: listIDs, SubIDs: subIDs, BatchSize: a.cfg.DBBatchSize}); err != nil {
		return err
	}

	// Get the batched export iterator.
	exp, err := a.core.ExportSubscribers(searchStr, query, subIDs, listIDs, subStatus, a.cfg.DBBatchSize)
	if err != nil {
		return err
	}

	var (
		hdr = c.Response().Header()
		wr  = csv.NewWriter(c.Response())
	)

	hdr.Set(echo.HeaderContentType, echo.MIMEOctetStream)
	hdr.Set("Content-type", "text/csv")
	hdr.Set(echo.HeaderContentDisposition, "attachment; filename="+"subscribers.csv")
	hdr.Set("Content-Transfer-Encoding", "binary")
	hdr.Set("Cache-Control", "no-cache")
	wr.Write(header)

loop:
	// Iterate in batches until there are no more subscribers to export.
	for {
		out, err := exp()
		if err != nil {
			// Part of the CSV is on its way: answering with an error page now would end the
			// stream as if it were complete. Break the connection, so that a cut file is not
			// taken for the whole one (LST-110).
			if c.Response().Committed {
				a.log.Printf("error streaming CSV export, the response is aborted: %v", err)
				panic(http.ErrAbortHandler)
			}
			return err
		}
		if len(out) == 0 {
			break
		}

		for _, r := range out {
			row := []string{r.UUID, r.Email, r.Name, r.Attribs, r.Status,
				r.CreatedAt.Time.String(), r.UpdatedAt.Time.String()}
			if len(attribCols) > 0 {
				// Attributes that are not a JSON object leave the columns empty.
				vals := map[string]json.RawMessage{}
				_ = json.Unmarshal([]byte(r.Attribs), &vals)
				for _, k := range attribCols {
					row = append(row, core.CSVSafeCell(core.AttribText(vals[k])))
				}
			}
			if err = wr.Write(row); err != nil {
				a.log.Printf("error streaming CSV export: %v", err)
				break loop
			}
		}

		// Flush CSV to stream after each batch.
		wr.Flush()
		// Send it on: whoever reads the file sees it as it is made, and a later failure cuts
		// a stream that has begun instead of one that has not (LST-110).
		c.Response().Flush()
	}

	return nil
}

// CreateSubscriber handles the creation of a new subscriber.
func (a *App) CreateSubscriber(c echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	// Get and validate fields.
	var req subimporter.SubReq
	if err := c.Bind(&req); err != nil {
		return err
	}

	// Validate fields.
	req, err := a.importer.ValidateFields(req)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	// An address that cannot receive mail, or that bounced or was blocklisted before, is not
	// added (LST-53, LST-56). An address added as blocklisted may be anything.
	if err := a.addressGateError(c, req.Email, gateOpt{Budget: singleGateBudget, DBFacts: true,
		RulesOnly: req.Status == models.SubscriberStatusBlockListed}); err != nil {
		return err
	}

	// Filter lists against the current user's permitted lists.
	listIDs := user.FilterListsByPerm(auth.PermTypeManage, req.Lists)

	// Not a single permitted list?
	if len(req.Lists) > 0 && len(listIDs) == 0 {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.Ts("globals.messages.permissionDenied", "name", "lists"))
	}

	// Insert the subscriber into the DB.
	sub, _, err := a.core.InsertSubscriber(req.Subscriber, listIDs, nil, req.PreconfirmSubs, false)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{sub})
}

// UpdateSubscriber handles modification of a subscriber.
func (a *App) UpdateSubscriber(c echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	// Get and validate fields.
	req := struct {
		models.Subscriber
		Lists          []int `json:"lists"`
		PreconfirmSubs bool  `json:"preconfirm_subscriptions"`
	}{}
	if err := c.Bind(&req); err != nil {
		return err
	}

	// Sanitize and validate the email field (the same cleaning as every way in: LST-103). The
	// address as it was sent is kept for the check below: a screen that sends back the address
	// of a subscriber as stored must not change it.
	sent, sentErr := a.importer.SanitizeEmail(req.Email)
	if em, err := a.importer.SanitizeEmail(utils.StripInvisible(req.Email)); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	} else {
		req.Email = em
	}

	if req.Name != "" && !strHasLen(req.Name, 1, stdInputMaxLen) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("subscribers.invalidName"))
	}

	// Filter lists against the current user's permitted lists.
	listIDs := user.FilterListsByPerm(auth.PermTypeManage, req.Lists)

	// Not a single permitted list?
	if len(req.Lists) > 0 && len(listIDs) == 0 {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.Ts("globals.messages.permissionDenied", "name", "lists"))
	}

	// Update the subscriber in the DB.
	id := getID(c)

	// Check if the user has access to at least one of the lists on the target subscriber.
	if err := a.hasSubPerm(user, []int{id}); err != nil {
		return err
	}
	// An address that is the stored one (a name-only edit sends it back) is neither cleaned nor
	// held to the address rules; a new address is (LST-53, LST-56, LST-103).
	cur, err := a.core.GetSubscriber(id, "", "")
	if err != nil {
		return err
	}
	if sentErr == nil && strings.EqualFold(strings.TrimSpace(cur.Email), strings.TrimSpace(sent)) {
		req.Email = sent
	}
	if err := a.addressChangeGateError(c, id, req.Email, cur.Email, gateOpt{Budget: singleGateBudget, DBFacts: true,
		RulesOnly: req.Status == models.SubscriberStatusBlockListed}); err != nil {
		return err
	}
	if err := a.checkUnblock(user, id, req.Status); err != nil {
		return err
	}

	wasBlocked := a.isBlocklisted(id, req.Status)
	// The save follows the team boundary: see updateSub.
	out, err := a.updateSub(user, id, req.Subscriber, listIDs, req.PreconfirmSubs, true)
	if err != nil {
		return err
	}
	if req.Status == models.SubscriberStatusBlockListed && !wasBlocked {
		a.auditSubscribersByID(c, auditSubBlocklist, []int{id}, map[string]any{"via": "edit"})
	}

	maskRestrictedSubLists(user, &out)

	return c.JSON(http.StatusOK, okResp{out})
}

// PatchSubscriber handles partially modifying a subscriber.
// Only fields present in the request body are updated.
func (a *App) PatchSubscriber(c echo.Context) error {
	user := auth.GetUser(c)
	id := getID(c)

	// Check if the user has access to at least one of the lists on the target subscriber
	// before fetching it. An empty PATCH body is otherwise a cross-scope PII read primitive.
	if err := a.hasSubPerm(user, []int{id}); err != nil {
		return err
	}

	// Fetch the sub subscriber from the DB.
	sub, err := a.core.GetSubscriber(id, "", "")
	if err != nil {
		return err
	}

	// Prepopulate the incoming request struct with existing values.
	// Rather than tediously and conditionally checking each incoming field, we can simply
	// overwrite everything in the DB with the incoming fields+existing fields.
	req := struct {
		models.Subscriber
		Lists          *[]int `json:"lists"`
		PreconfirmSubs bool   `json:"preconfirm_subscriptions"`
	}{
		Subscriber: sub,
	}

	if err := c.Bind(&req); err != nil {
		return err
	}

	// The stored address, sent back as it is (a name-only PATCH), is left as it is: only an address
	// that differs is cleaned of invisible characters (LST-103).
	if em, err := a.importer.SanitizeEmail(req.Email); err == nil && strings.EqualFold(strings.TrimSpace(sub.Email), strings.TrimSpace(em)) {
		req.Email = em
	} else if em, err := a.importer.SanitizeEmail(utils.StripInvisible(req.Email)); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	} else {
		req.Email = em
	}
	// A new address is held to the address rules; one that was not changed is not (LST-53, LST-56).
	if err := a.addressChangeGateError(c, id, req.Email, sub.Email, gateOpt{Budget: singleGateBudget, DBFacts: true,
		RulesOnly: req.Status == models.SubscriberStatusBlockListed}); err != nil {
		return err
	}
	if err := a.checkUnblock(user, id, req.Status); err != nil {
		return err
	}

	if req.Name != "" && !strHasLen(req.Name, 1, stdInputMaxLen) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("subscribers.invalidName"))
	}

	// If lists were explicitly sent, replace the existing subscriptions.
	overwriteSubs := false
	var listIDs []int
	if req.Lists != nil {
		overwriteSubs = true
		listIDs = user.FilterListsByPerm(auth.PermTypeManage, *req.Lists)
		if len(*req.Lists) > 0 && len(listIDs) == 0 {
			return echo.NewHTTPError(http.StatusForbidden, a.i18n.Ts("globals.messages.permissionDenied", "name", "lists"))
		}
	}

	// The save follows the team boundary: see updateSub.
	out, err := a.updateSub(user, id, req.Subscriber, listIDs, req.PreconfirmSubs, overwriteSubs)
	if err != nil {
		return err
	}
	if req.Status == models.SubscriberStatusBlockListed && sub.Status != models.SubscriberStatusBlockListed {
		a.auditSubscribersByID(c, auditSubBlocklist, []int{id}, map[string]any{"via": "edit"})
	}

	maskRestrictedSubLists(user, &out)

	return c.JSON(http.StatusOK, okResp{out})
}

// SubscriberSendOptin sends an optin confirmation e-mail to a subscriber.
// A user who may not manage all lists sends it for the lists they manage only (LST-111): the
// e-mail's confirm link carries every list it names, so a list of another team must not be in it.
func (a *App) SubscriberSendOptin(c echo.Context) error {
	user := auth.GetUser(c)

	// Fetch the subscriber.
	id := getID(c)
	if err := a.hasSubPerm(user, []int{id}); err != nil {
		return err
	}

	// nil means every list of the subscriber, and only a user who manages all lists may send that.
	// An empty list means the same to the hook, so a user with no list to manage is refused here.
	var listIDs []int
	if all, manage := user.GetPermittedLists(auth.PermTypeManage); !all {
		if len(manage) == 0 {
			return echo.NewHTTPError(http.StatusForbidden, a.i18n.Ts("globals.messages.permissionDenied", "name", fmt.Sprintf("subscriber: %d", id)))
		}
		res, err := a.core.HasSubscriberLists([]int{id}, manage)
		if err != nil {
			return err
		}
		if !res[id] {
			return echo.NewHTTPError(http.StatusForbidden, a.i18n.Ts("globals.messages.permissionDenied", "name", fmt.Sprintf("subscriber: %d", id)))
		}
		listIDs = manage
	}

	out, err := a.core.GetSubscriber(id, "", "")
	if err != nil {
		return err
	}

	// Trigger the opt-in confirmation e-mail hook.
	if _, err := a.fnOptinNotify(out, listIDs); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("subscribers.errorSendingOptin"))
	}

	return c.JSON(http.StatusOK, okResp{true})
}

// BlocklistSubscriber handles the blocklisting of a given subscriber.
func (a *App) BlocklistSubscriber(c echo.Context) error {
	user := auth.GetUser(c)

	// Update the subscribers in the DB.
	id := getID(c)
	if err := a.hasSubPerm(user, []int{id}); err != nil {
		return err
	}

	if err := a.blocklistSubs(user, []int{id}); err != nil {
		return err
	}
	a.auditSubscribersByID(c, auditSubBlocklist, []int{id}, nil)

	return c.JSON(http.StatusOK, okResp{true})
}

// BlocklistSubscribers handles the blocklisting of one or more subscribers.
func (a *App) BlocklistSubscribers(c echo.Context) error {
	user := auth.GetUser(c)

	var req subQueryReq
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
	}
	if len(req.SubscriberIDs) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.Ts("globals.messages.errorInvalidIDs", "error", "ids"))
	}

	if err := a.hasSubPerm(user, req.SubscriberIDs); err != nil {
		return err
	}

	// Update the subscribers in the DB.
	if err := a.blocklistSubs(user, req.SubscriberIDs); err != nil {
		return err
	}
	a.auditSubscribersByID(c, auditSubBlocklist, req.SubscriberIDs, nil)

	return c.JSON(http.StatusOK, okResp{true})
}

// ManageSubscriberLists handles bulk addition or removal of subscribers
// from or to one or more target lists.
// It takes either an ID in the URI, or a list of IDs in the request body.
func (a *App) ManageSubscriberLists(c echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	// Is it an /:id call?
	var (
		pID    = c.Param("id")
		subIDs []int
	)
	if pID != "" {
		id, _ := strconv.Atoi(pID)
		if id < 1 {
			return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("globals.messages.invalidID"))
		}
		subIDs = append(subIDs, id)
	}

	var req subQueryReq
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
	}
	if len(req.SubscriberIDs) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("subscribers.errorNoIDs"))
	}
	if len(subIDs) == 0 {
		subIDs = req.SubscriberIDs
	}
	if len(req.TargetListIDs) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("subscribers.errorNoListsGiven"))
	}

	if err := a.hasSubPerm(user, subIDs); err != nil {
		return err
	}

	// Filter lists against the current user's permitted lists.
	listIDs := user.FilterListsByPerm(auth.PermTypeManage, req.TargetListIDs)

	// User doesn't have the required list permissions.
	if len(listIDs) == 0 {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.Ts("globals.messages.permissionDenied", "name", "lists"))
	}

	// Run the action in the DB.
	var err error
	switch req.Action {
	case "add":
		if err := a.rejectDynamicTargets(listIDs); err != nil {
			return err
		}
		err = a.core.AddSubscriptions(subIDs, listIDs, req.Status)
	case "remove":
		err = a.core.DeleteSubscriptions(subIDs, listIDs)
	case "unsubscribe":
		err = a.core.UnsubscribeLists(subIDs, listIDs, nil)
	default:
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("subscribers.invalidAction"))
	}

	if err != nil {
		return err
	}
	a.auditSubscribersByID(c, subListsAction(req.Action), subIDs, map[string]any{
		"lists": a.listRefs(listIDs), "status": req.Status,
	})

	return c.JSON(http.StatusOK, okResp{true})
}

// subListsAction is the audit action of an "add", "remove" or "unsubscribe" list change.
func subListsAction(action string) string {
	switch action {
	case "add":
		return auditSubListsAdd
	case "remove":
		return auditSubListsRemove
	}
	return auditSubListsUnsubscribe
}

// DeleteSubscriber handles deletion of a single subscriber.
func (a *App) DeleteSubscriber(c echo.Context) error {
	user := auth.GetUser(c)

	// Delete the subscribers from the DB.
	id := getID(c)
	if err := a.hasSubPerm(user, []int{id}); err != nil {
		return err
	}

	if err := a.deleteSubs(user, []int{id}); err != nil {
		return err
	}
	a.auditSubscribersByID(c, auditSubDelete, []int{id}, nil)

	return c.JSON(http.StatusOK, okResp{true})
}

// DeleteSubscribers handles bulk deletion of one or more subscribers.
func (a *App) DeleteSubscribers(c echo.Context) error {
	user := auth.GetUser(c)

	// Multiple IDs.
	ids, err := parseStringIDs(c.Request().URL.Query()["id"])
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
	}
	if len(ids) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.Ts("globals.messages.errorInvalidIDs", "error", "ids"))
	}

	if err := a.hasSubPerm(user, ids); err != nil {
		return err
	}

	// Delete the subscribers from the DB.
	if err := a.deleteSubs(user, ids); err != nil {
		return err
	}
	a.auditSubscribersByID(c, auditSubDelete, ids, nil)

	return c.JSON(http.StatusOK, okResp{true})
}

// DeleteSubscribersByQuery bulk deletes based on an
// arbitrary SQL expression.
func (a *App) DeleteSubscribersByQuery(c echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	var req subQueryReq
	if err := c.Bind(&req); err != nil {
		return err
	}

	req.Search = strings.TrimSpace(req.Search)
	req.Query = formatSQLExp(req.Query)
	if req.All {
		// If the "all" flag is set, ignore any subquery that may be present.
		req.Search = ""
		req.Query = ""
		req.AttribFilter = nil
	}
	attribExp, err := a.attribFilterExp(req.AttribFilter)
	if err != nil {
		return err
	}
	if !req.All && req.Search == "" && req.Query == "" && attribExp == "" {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "query"))
	}

	// Does the user have the subscribers:sql_query permission?
	if req.Query != "" {
		if !user.HasPerm(auth.PermSubscribersSqlQuery) {
			return echo.NewHTTPError(http.StatusForbidden,
				a.i18n.Ts("globals.messages.permissionDenied", "name", auth.PermSubscribersSqlQuery))
		}
	}

	// Filter list IDs against the current user's permitted lists.
	listIDs := user.GetPermittedListIDs(req.ListIDs)
	if err := a.checkBulkSQLExp(user, req, attribExp, listIDs); err != nil {
		return err
	}

	// Count the subscribers the conditions reach before they go (for the audit log). A user
	// who may not manage all lists leaves out the people who are on other lists too.
	cond, bq, err := a.guardBulkQuery(user, req, core.AndSQLExp(req.Query, attribExp), listIDs)
	if err != nil {
		return err
	}

	// Delete the subscribers from the DB.
	if err := a.bulkByQuery(user, false, req, cond, listIDs, &bq); err != nil {
		return err
	}
	a.auditBulkQuery(c, auditSubDelete, bq, nil)

	return c.JSON(http.StatusOK, okResp{bulkByQueryResp(user, bq)})
}

// BlocklistSubscribersByQuery bulk blocklists subscribers
// based on an arbitrary SQL expression.
func (a *App) BlocklistSubscribersByQuery(c echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	var req subQueryReq
	if err := c.Bind(&req); err != nil {
		return err
	}

	req.Search = strings.TrimSpace(req.Search)
	req.Query = formatSQLExp(req.Query)
	if req.All {
		// If the "all" flag is set, ignore any subquery that may be present.
		req.Search = ""
		req.Query = ""
		req.AttribFilter = nil
	}
	attribExp, err := a.attribFilterExp(req.AttribFilter)
	if err != nil {
		return err
	}
	if !req.All && req.Search == "" && req.Query == "" && attribExp == "" {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "query"))
	}
	// Does the user have the subscribers:sql_query permission?
	if req.Query != "" {
		if !user.HasPerm(auth.PermSubscribersSqlQuery) {
			return echo.NewHTTPError(http.StatusForbidden,
				a.i18n.Ts("globals.messages.permissionDenied", "name", auth.PermSubscribersSqlQuery))
		}
	}

	// Filter list IDs against the current user's permitted lists.
	listIDs := user.GetPermittedListIDs(req.ListIDs)
	if err := a.checkBulkSQLExp(user, req, attribExp, listIDs); err != nil {
		return err
	}

	// Count the subscribers the conditions reach before they change (for the audit log). A
	// user who may not manage all lists leaves out the people who are on other lists too.
	cond, bq, err := a.guardBulkQuery(user, req, core.AndSQLExp(req.Query, attribExp), listIDs)
	if err != nil {
		return err
	}

	// Update the subscribers in the DB.
	if err := a.bulkByQuery(user, true, req, cond, listIDs, &bq); err != nil {
		return err
	}
	a.auditBulkQuery(c, auditSubBlocklist, bq, nil)

	return c.JSON(http.StatusOK, okResp{bulkByQueryResp(user, bq)})
}

// ManageSubscriberListsByQuery bulk adds/removes/unsubscribes subscribers
// from one or more lists based on an arbitrary SQL expression.
func (a *App) ManageSubscriberListsByQuery(c echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	var req subQueryReq
	if err := c.Bind(&req); err != nil {
		return err
	}
	if len(req.TargetListIDs) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.T("subscribers.errorNoListsGiven"))
	}

	req.Search = strings.TrimSpace(req.Search)
	req.Query = formatSQLExp(req.Query)

	// Does the user have the subscribers:sql_query permission?
	if req.Query != "" {
		if !user.HasPerm(auth.PermSubscribersSqlQuery) {
			return echo.NewHTTPError(http.StatusForbidden,
				a.i18n.Ts("globals.messages.permissionDenied", "name", auth.PermSubscribersSqlQuery))
		}
	}

	// Filter lists against the current user's permitted lists.
	sourceListIDs := user.GetPermittedListIDs(req.ListIDs)
	targetListIDs := user.FilterListsByPerm(auth.PermTypeManage, req.TargetListIDs)

	query, err := a.withAttribFilter(req.Query, req.AttribFilter)
	if err != nil {
		return err
	}
	if err := a.core.CheckSQLExp(core.SQLExpCheck{Kind: core.SQLExpListChange, Exp: req.Query, WithAttrib: query != req.Query,
		Search: req.Search, SubStatus: req.SubscriptionStatus, ListIDs: sourceListIDs}); err != nil {
		return err
	}

	// Count the subscribers the conditions reach before they change (for the audit log).
	bq, err := a.countBulkQuery(req, query, sourceListIDs)
	if err != nil {
		return err
	}

	// Run the action in the DB.
	switch req.Action {
	case "add":
		if err := a.rejectDynamicTargets(targetListIDs); err != nil {
			return err
		}
		err = a.core.AddSubscriptionsByQuery(req.Search, query, sourceListIDs, targetListIDs, req.Status, req.SubscriptionStatus)
	case "remove":
		err = a.core.DeleteSubscriptionsByQuery(req.Search, query, sourceListIDs, targetListIDs, req.SubscriptionStatus)
	case "unsubscribe":
		err = a.core.UnsubscribeListsByQuery(req.Search, query, sourceListIDs, targetListIDs, req.SubscriptionStatus)
	default:
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("subscribers.invalidAction"))
	}

	if err != nil {
		return err
	}
	a.auditBulkQuery(c, subListsAction(req.Action), bq, map[string]any{
		"target_lists": a.listRefs(targetListIDs), "status": req.Status,
	})

	return c.JSON(http.StatusOK, okResp{true})
}

// DeleteSubscriberBounces deletes all the bounces on a subscriber.
func (a *App) DeleteSubscriberBounces(c echo.Context) error {
	id := getID(c)

	// Check if the user has access to at least one of the lists on the subscriber.
	if err := a.hasSubPerm(auth.GetUser(c), []int{id}); err != nil {
		return err
	}

	// Delete the bounces from the DB. They belong to the subscriber: see deleteSubBounces.
	if err := a.deleteSubBounces(auth.GetUser(c), id); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{true})
}

// ExportSubscriberData pulls the subscriber's profile,
// list subscriptions, campaign views and clicks and produces
// a JSON report. This is a privacy feature and depends on the
// configuration in a.Constants.Privacy.
func (a *App) ExportSubscriberData(c echo.Context) error {
	// Get the subscriber's data. A single query that gets the profile,
	// list subscriptions, campaign views, and link clicks. Names of
	// private lists are replaced with "Private list".
	id := getID(c)

	// Check if the user has access to at least one of the lists on the subscriber.
	if err := a.hasSubPerm(auth.GetUser(c), []int{id}); err != nil {
		return err
	}

	_, b, err := a.exportSubscriberData(id, "", a.cfg.Privacy.Exportable)
	if err != nil {
		a.log.Printf("error exporting subscriber data: %s", err)
		return echo.NewHTTPError(http.StatusInternalServerError,
			a.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.subscribers}", "error", err.Error()))
	}

	// Set headers to force the browser to prompt for download.
	c.Response().Header().Set("Cache-Control", "no-cache")
	c.Response().Header().Set("Content-Disposition", `attachment; filename="data.json"`)
	return c.Blob(http.StatusOK, "application/json", b)
}

// exportSubscriberData collates the data of a subscriber including profile,
// subscriptions, campaign_views, link_clicks (if they're enabled in the config)
// and returns a formatted, indented JSON payload. Either takes a numeric id
// and an empty subUUID or takes 0 and a string subUUID.
func (a *App) exportSubscriberData(id int, subUUID string, exportables map[string]bool) (models.SubscriberExportProfile, []byte, error) {
	data, err := a.core.GetSubscriberProfileForExport(id, subUUID)
	if err != nil {
		return data, nil, err
	}

	// Filter out the non-exportable items.
	if _, ok := exportables["profile"]; !ok {
		data.Profile = nil
	}
	if _, ok := exportables["subscriptions"]; !ok {
		data.Subscriptions = nil
	}
	if _, ok := exportables["campaign_views"]; !ok {
		data.CampaignViews = nil
	}
	if _, ok := exportables["link_clicks"]; !ok {
		data.LinkClicks = nil
	}

	// Marshal the data into an indented payload.
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		a.log.Printf("error marshalling subscriber export data: %v", err)
		return data, nil, err
	}

	return data, b, nil
}

// maskRestrictedSubLists replaces list names with "*Unknown" for lists
// the user doesn't have read access to. This appears on the subscriber
// details UI and prevents users without access to certain lists from seeing their names.
func maskRestrictedSubLists(user auth.User, sub *models.Subscriber) {
	if user.HasPerm(auth.PermListManageAll) || user.HasPerm(auth.PermListGetAll) {
		return
	}

	// Hacky JSON manipulation (for now).
	var lists []map[string]interface{}
	if err := json.Unmarshal(sub.Lists, &lists); err != nil || len(lists) == 0 {
		return
	}

	for i, l := range lists {
		id, _ := l["id"].(float64)
		if user.HasListPerm(auth.PermTypeGet, int(id)) != nil &&
			user.HasListPerm(auth.PermTypeManage, int(id)) != nil {
			lists[i]["name"] = "*Unknown"
			lists[i]["restricted"] = true
			delete(lists[i], "description")
		}
	}

	if b, err := json.Marshal(lists); err == nil {
		sub.Lists = b
	}
}

// hasSubPerm checks whether the current user has permission to access the given list
// of subscriber IDs.
func (a *App) hasSubPerm(u auth.User, subIDs []int) error {
	allPerm, listIDs := u.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)

	// User has blanket get_all|manage_all permission.
	if allPerm {
		return nil
	}

	// Check whether the subscribers have the list IDs permitted to the user.
	res, err := a.core.HasSubscriberLists(subIDs, listIDs)
	if err != nil {
		return err
	}

	for id, has := range res {
		if !has {
			return echo.NewHTTPError(http.StatusForbidden, a.i18n.Ts("globals.messages.permissionDenied", "name", fmt.Sprintf("subscriber: %d", id)))
		}
	}

	return nil
}

// filterListQueryByPerm filters the list IDs in the query params and returns the list IDs to which the user has access.
func (a *App) filterListQueryByPerm(param string, qp url.Values, user auth.User) ([]int, error) {
	var listIDs []int

	// If there are incoming list query params, filter them by permission.
	if qp.Has(param) {
		ids, err := getQueryInts(param, qp)
		if err != nil {
			return nil, echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("globals.messages.invalidID"))
		}

		listIDs = ids
	}

	return user.GetPermittedListIDs(listIDs), nil
}

// attribFilterExp reads the subscribers table's attribute conditions as an SQL expression.
func (a *App) attribFilterExp(raw []byte) (string, error) {
	exp, err := core.AttribFilterExp(raw)
	if err != nil {
		return "", echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.Ts("globals.messages.invalidFields", "name", "attrib_filter: "+err.Error()))
	}
	return exp, nil
}

// withAttribFilter adds the attribute conditions to an optional SQL expression.
func (a *App) withAttribFilter(query string, raw []byte) (string, error) {
	exp, err := a.attribFilterExp(raw)
	if err != nil {
		return "", err
	}
	return core.AndSQLExp(query, exp), nil
}

// formatSQLExp does basic sanitisation on arbitrary
// SQL query expressions coming from the frontend.
func formatSQLExp(q string) string {
	q = strings.TrimSpace(q)
	if len(q) == 0 {
		return ""
	}

	// Remove semicolon suffix.
	if q[len(q)-1] == ';' {
		q = q[:len(q)-1]
	}
	return q
}

// makeOptinNotifyHook returns an enclosed callback that sends optin confirmation e-mails.
// This is plugged into the 'core' package to send optin confirmations when a new subscriber is
// created via `core.CreateSubscriber()`.
func makeOptinNotifyHook(unsubHeader bool, u *UrlConfig, q *models.Queries, i *i18n.I18n) func(sub models.Subscriber, listIDs []int) (int, error) {
	return func(sub models.Subscriber, listIDs []int) (int, error) {
		// Fetch double opt-in lists from the given list IDs.
		// Get the list of subscription lists where the subscriber hasn't confirmed.
		var lists = []models.List{}
		if err := q.GetSubscriberLists.Select(&lists, sub.ID, nil, pq.Array(listIDs), nil, models.SubscriptionStatusUnconfirmed, models.ListOptinDouble); err != nil {
			lo.Printf("error fetching lists for opt-in: %s", err)
			return 0, err
		}

		// None.
		if len(lists) == 0 {
			return 0, nil
		}

		var (
			out      = subOptin{Subscriber: sub, Lists: lists}
			qListIDs = url.Values{}
		)

		// Construct the opt-in URL with list IDs.
		for _, l := range out.Lists {
			qListIDs.Add("l", l.UUID)
		}
		out.OptinURL = fmt.Sprintf(u.OptinURL, sub.UUID, qListIDs.Encode())
		out.UnsubURL = fmt.Sprintf(u.UnsubURL, dummyUUID, sub.UUID)

		// Unsub headers.
		hdr := textproto.MIMEHeader{}
		hdr.Set(models.EmailHeaderSubscriberUUID, sub.UUID)

		// Attach List-Unsubscribe headers?
		if unsubHeader {
			unsubURL := fmt.Sprintf(u.UnsubURL, dummyUUID, sub.UUID)
			hdr.Set("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
			hdr.Set("List-Unsubscribe", `<`+unsubURL+`>`)
		}

		// Send the e-mail.
		if err := notifs.Notify([]string{sub.Email}, i.T("subscribers.optinSubject"), notifs.TplSubscriberOptin, out, hdr); err != nil {
			lo.Printf("error sending opt-in e-mail for subscriber %d (%s): %s", sub.ID, sub.UUID, err)
			return 0, err
		}

		return len(lists), nil
	}
}

// checkUnblock lets only a user who reads all subscribers (subscribers:get_all) take a
// subscriber off the blocklist. A blocklisted address is blocked for every team.
func (a *App) checkUnblock(user auth.User, id int, status string) error {
	if status == "" || status == models.SubscriberStatusBlockListed || user.HasPerm(auth.PermSubscribersGetAll) {
		return nil
	}
	cur, err := a.core.GetSubscriber(id, "", "")
	if err != nil {
		return err
	}
	if cur.Status == models.SubscriberStatusBlockListed {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.T("subscribers.unblockAdminOnly"))
	}
	return nil
}

// isBlocklisted tells whether the subscriber is blocklisted now. It reads the subscriber
// only when the request sets that status.
func (a *App) isBlocklisted(id int, newStatus string) bool {
	if newStatus != models.SubscriberStatusBlockListed {
		return false
	}
	sub, err := a.core.GetSubscriber(id, "", "")
	return err == nil && sub.Status == models.SubscriberStatusBlockListed
}
