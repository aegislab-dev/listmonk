package core

import (
	"net/http"

	"github.com/gofrs/uuid/v5"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

type listType struct {
	ID   int    `json:"id"`
	UUID string `json:"uuid"`
	Type string `json:"type"`
}

// GetLists gets all lists optionally filtered by type and status.
func (c *Core) GetLists(typ, status string, getAll bool, permittedIDs []int) ([]models.List, error) {
	out := []models.List{}

	if err := c.q.GetLists.Select(&out, typ, status, "id", getAll, pq.Array(permittedIDs)); err != nil {
		c.log.Printf("error fetching lists: %v", err)
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.lists}", "error", pqErrMsg(err)))
	}

	// Replace null tags.
	for i, l := range out {
		if l.Tags == nil {
			out[i].Tags = []string{}
		}
	}

	return out, nil
}

// QueryLists gets multiple lists based on multiple query params. Along with the  paginated and sliced
// results, the total number of lists in the DB is returned.
func (c *Core) QueryLists(searchStr, typ, optin, status string, tags []string, orderBy, order string, getAll bool, permittedIDs []int, offset, limit int) ([]models.List, int, error) {
	_ = c.refreshCache(matListSubStats, false)

	if tags == nil {
		tags = []string{}
	}

	var (
		out            = []models.List{}
		queryStr, stmt = makeSearchQuery(searchStr, orderBy, order, c.q.QueryLists, listQuerySortFields)
	)
	if err := c.db.Select(&out, stmt, 0, "", queryStr, typ, optin, status, pq.StringArray(tags), getAll, pq.Array(permittedIDs), offset, limit); err != nil {
		c.log.Printf("error fetching lists: %v", err)
		return nil, 0, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.lists}", "error", pqErrMsg(err)))
	}

	total := 0
	if len(out) > 0 {
		total = out[0].Total

		// Replace null tags.
		for i, l := range out {
			if l.Tags == nil {
				out[i].Tags = []string{}
			}
		}
	}

	if err := c.dynamicListCounts(out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// GetList gets a list by its ID or UUID.
func (c *Core) GetList(id int, uuid string) (models.List, error) {
	return c.getList(id, uuid, nil)
}

// GetListNoCount reads a list without counting a dynamic list's members (its subscriber_count is
// 0): for a caller that needs the list's settings, not its size. Counting 400,000 picked people
// takes seconds, and a save reads the list twice before it writes.
func (c *Core) GetListNoCount(id int) (models.List, error) {
	none := 0
	return c.getList(id, "", &none)
}

// getList reads a list. A caller that has just written a dynamic list's picks and knows how many
// people it holds passes the count, which skips counting the members again (counting 400,000
// picked people takes seconds, about as long as the check that came before the save).
func (c *Core) getList(id int, uuid string, count *int) (models.List, error) {
	var uu any
	if uuid != "" {
		uu = uuid
	}

	var res []models.List
	queryStr, stmt := makeSearchQuery("", "", "", c.q.QueryLists, nil)
	if err := c.db.Select(&res, stmt, id, uu, queryStr, "", "", "", pq.StringArray{}, true, nil, 0, 1); err != nil {
		c.log.Printf("error fetching lists: %v", err)
		return models.List{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.lists}", "error", pqErrMsg(err)))
	}

	if len(res) == 0 {
		return models.List{}, echo.NewHTTPError(http.StatusBadRequest,
			c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.list}"))
	}

	if count != nil && res[0].AxmFilter != nil {
		res[0].SubscriberCount = *count
	} else if err := c.dynamicListCounts(res); err != nil {
		return models.List{}, err
	}
	// subscriber_count is already the sum of the per-status counts (SUM() in query-lists, or
	// dynamicListCounts for a dynamic list). Adding the statuses again doubled it (LST-98).
	out := res[0]
	if out.Tags == nil {
		out.Tags = []string{}
	}

	return out, nil
}

// GetListsByOptin returns lists by optin type.
func (c *Core) GetListsByOptin(ids []int, optinType string) ([]models.List, error) {
	out := []models.List{}
	if err := c.q.GetListsByOptin.Select(&out, optinType, pq.Array(ids), nil); err != nil {
		c.log.Printf("error fetching lists for opt-in: %s", pqErrMsg(err))
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.list}", "error", pqErrMsg(err)))
	}

	return out, nil
}

// GetListTypes returns lists by their IDs or UUIDs.
// If ids is given, then the map returned has the list IDs as keys,
// otherwise, they have UUIDs as the keys.
// Note: This is a really weird and awkward API. Ideally, Go Generics
// should've somehow supported generic struct methods.
func (c *Core) GetListTypes(ids []int, uuids []string) (map[any]string, error) {
	res := []listType{}

	out := map[any]string{}
	if err := c.q.GetListTypes.Select(&res, pq.Array(ids), pq.StringArray(uuids)); err != nil {
		c.log.Printf("error fetching list types: %v", err)
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.list}", "error", pqErrMsg(err)))
	}

	isIDs := ids != nil
	for _, r := range res {
		if isIDs {
			out[r.ID] = r.Type
		} else {
			out[r.UUID] = r.Type
		}
	}

	return out, nil
}

// CreateList creates a new list.
func (c *Core) CreateList(l models.List) (models.List, error) {
	if err := normalizeDynamicList(&l); err != nil {
		return models.List{}, err
	}
	if l.AxmFilter != nil {
		f, _ := ValidateDynamicFilter(*l.AxmFilter)
		if err := c.ValidateDynamicBase(f); err != nil {
			return models.List{}, err
		}
	}
	uu, err := uuid.NewV4()
	if err != nil {
		c.log.Printf("error generating UUID: %v", err)
		return models.List{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorUUID", "error", err.Error()))
	}

	if l.Type == "" {
		l.Type = models.ListTypePrivate
	}
	if l.Optin == "" {
		l.Optin = models.ListOptinSingle
	}
	if l.Status == "" {
		l.Status = models.ListStatusActive
	}

	if l.AxmPreset, err = c.newListPreset(l); err != nil {
		return models.List{}, err
	}

	// A dynamic list with a size limit draws its people inside the insert (LST-101).
	if l.AxmFilter != nil {
		if f, _ := ValidateDynamicFilter(*l.AxmFilter); f.Pick != nil {
			l.UUID = uu.String()
			return c.createListPick(l, f)
		}
	}

	// Insert and read ID.
	var newID int
	l.UUID = uu.String()
	if err := c.q.CreateList.Get(&newID, l.UUID, l.Name, l.Type, l.Optin, l.Status, pq.StringArray(normalizeTags(l.Tags)), l.Description, l.AxmFilter, l.AxmPreset); err != nil {
		c.log.Printf("error creating list: %v", err)
		return models.List{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorCreating", "name", "{globals.terms.list}", "error", pqErrMsg(err)))
	}

	return c.GetList(newID, "")
}

// UpdateList updates a given list.
func (c *Core) UpdateList(id int, l models.List) (models.List, error) {
	old, err := c.GetListNoCount(id)
	if err != nil {
		return models.List{}, err
	}
	if old.AxmFilter == nil && l.AxmFilter != nil {
		return models.List{}, echo.NewHTTPError(http.StatusBadRequest, "List composition cannot be changed")
	}
	if old.AxmFilter != nil && l.AxmFilter == nil {
		l.AxmFilter = old.AxmFilter
	}
	if err := normalizeDynamicList(&l); err != nil {
		return models.List{}, err
	}
	if l.AxmFilter != nil {
		f, _ := ValidateDynamicFilter(*l.AxmFilter)
		if err := c.ValidateDynamicBase(f); err != nil {
			return models.List{}, err
		}
	}
	// An empty preset keeps the one the list has.
	if l.AxmPreset != "" && !c.ValidColumnPreset(l.AxmPreset) {
		return models.List{}, echo.NewHTTPError(http.StatusBadRequest, c.i18n.T("lists.preset.invalid"))
	}
	// A list that has, or had, a size limit saves in one transaction with its picks (LST-101).
	if old.AxmFilter != nil && l.AxmFilter != nil {
		if f, _ := ValidateDynamicFilter(*l.AxmFilter); f.Pick != nil || isPickFilter(old.AxmFilter) {
			return c.updateListPick(id, l, f)
		}
	}
	res, err := c.q.UpdateList.Exec(id, l.Name, l.Type, l.Optin, l.Status, pq.StringArray(normalizeTags(l.Tags)), l.Description, l.AxmFilter, l.AxmPreset)
	if err != nil {
		c.log.Printf("error updating list: %v", err)
		return models.List{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.list}", "error", pqErrMsg(err)))
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return models.List{}, echo.NewHTTPError(http.StatusBadRequest,
			c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.list}"))
	}

	return c.GetList(id, "")
}

// DeleteList deletes a list.
func (c *Core) DeleteList(id int) error {
	return c.DeleteLists([]int{id}, "", true, nil)
}

// DeleteLists deletes multiple lists.
func (c *Core) DeleteLists(ids []int, query string, getAll bool, permittedIDs []int) error {
	var queryStr string

	if len(ids) > 0 {
		queryStr = ""
	} else {
		queryStr = makeSearchString(query)
	}

	if _, err := c.q.DeleteLists.Exec(pq.Array(ids), queryStr, getAll, pq.Array(permittedIDs)); err != nil {
		// A list that a dynamic list excludes people of cannot go (AXM, migration axm.7).
		if pe, ok := err.(*pq.Error); ok && pe.Code == axmExcludeListInUse {
			return c.excludeInUseErr(pe)
		}
		c.log.Printf("error deleting lists: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorDeleting", "name", "{globals.terms.lists}", "error", pqErrMsg(err)))
	}
	// Answers kept for the dashboard's country card (LST-99) of lists that are gone.
	if len(ids) > 0 {
		for _, id := range ids {
			c.ForgetCountryCounts(id)
		}
	} else {
		c.ResetCountryCounts()
	}
	return nil
}
