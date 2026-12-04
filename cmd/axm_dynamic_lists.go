package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jmoiron/sqlx/types"
	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
)

func (a *App) validateDynamicList(c echo.Context, l *models.List) error {
	if l.AxmFilter == nil {
		return nil
	}
	f, err := core.ValidateDynamicFilter(*l.AxmFilter)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("lists.dynamic.invalidFilter", "error", err.Error()))
	}
	if err := a.checkDynamicBasePerm(c, f); err != nil {
		return err
	}
	return a.core.ValidateDynamicBase(f)
}

func (a *App) checkDynamicBasePerm(c echo.Context, f core.DynamicFilter) error {
	user := auth.GetUser(c)
	if f.Base.Type == "all" {
		if !user.HasPerm(auth.PermListGetAll) {
			return auth.ErrPermDenied
		}
	} else if err := user.HasListPerm(auth.PermTypeGet, f.Base.Lists...); err != nil {
		return err
	}
	// The exclude lists need the same read access as the base lists.
	if exclude := f.ExcludeLists(); len(exclude) > 0 {
		return user.HasListPerm(auth.PermTypeGet, exclude...)
	}
	return nil
}

// dynamicSampleSize is how many members a preview lists.
const dynamicSampleSize = 10

// canSampleDynamic applies the subscriber read rule of GET /api/subscribers to a preview:
// subscribers:get_all reads anyone, and subscribers:get reads the subscribers of lists the
// user may get. checkDynamicBasePerm has already required get access to every base list.
func canSampleDynamic(user auth.User, f core.DynamicFilter) bool {
	return user.HasPerm(auth.PermSubscribersGetAll) ||
		(f.Base.Type == "lists" && user.HasPerm(auth.PermSubscribersGet))
}

// PreviewDynamicList requires manage access to its destination. It returns counts, and a
// sample of members only to users who may read those subscribers.
func (a *App) PreviewDynamicList(c echo.Context) error {
	var req struct {
		Filter json.RawMessage `json:"filter"`
		ListID int             `json:"list_id"`
		// Seed repeats the draw of a pick (a size limit); zero draws a new one. Redraw asks for
		// a new draw of a saved list whose pick is unchanged.
		Seed   int64 `json:"seed"`
		Redraw bool  `json:"redraw"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}
	user := auth.GetUser(c)
	if req.ListID < 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid list ID")
	}
	if req.ListID > 0 {
		if err := user.HasListPerm(auth.PermTypeManage, req.ListID); err != nil {
			return err
		}
		// Whether the list is dynamic is asked without reading the list: GetList counts a dynamic
		// list's members, which takes seconds for a list of 400,000 and is no part of a preview.
		dynamic, err := a.core.DynamicListIDs([]int{req.ListID})
		if err != nil {
			return err
		}
		if len(dynamic) == 0 {
			// Not dynamic, or not there: the list read gives the usual answer for either.
			l, err := a.core.GetList(req.ListID, "")
			if err != nil {
				return err
			}
			if l.AxmFilter == nil {
				return echo.NewHTTPError(http.StatusBadRequest, "List is not dynamic")
			}
		}
	} else if !a.canMakeLists(user) {
		return auth.ErrPermDenied
	}
	f, err := core.ValidateDynamicFilter(req.Filter)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("lists.dynamic.invalidFilter", "error", err.Error()))
	}
	if err := a.checkDynamicBasePerm(c, f); err != nil {
		return err
	}
	if err := a.core.ValidateDynamicBase(f); err != nil {
		return err
	}
	sampleSize := 0
	if canSampleDynamic(user, f) {
		sampleSize = dynamicSampleSize
	}
	if req.Seed < 0 || req.Seed > 2147483647 {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid seed")
	}
	var out core.DynamicPreview
	if f.Pick != nil {
		// No transaction is held while the draw runs; the save draws again inside its own.
		out, err = a.core.PreviewDynamicPick(f, req.ListID, sampleSize, core.PickPreviewOptions{Seed: req.Seed, Redraw: req.Redraw})
	} else {
		out, err = a.core.PreviewDynamicFilter(f, req.ListID, sampleSize)
	}
	if err != nil {
		a.log.Printf("dynamic list preview: %v", err)
		status, key := dynamicPreviewFailure(err)
		return echo.NewHTTPError(status, a.i18n.T(key))
	}
	return c.JSON(http.StatusOK, okResp{out})
}

// dynamicPreviewFailure turns a failed count check into the status and the message the screen
// shows, so a time-out, a full server resource and a bad number are told apart.
func dynamicPreviewFailure(err error) (int, string) {
	var pe *core.DynamicPreviewError
	if errors.As(err, &pe) {
		switch pe.Reason {
		case core.PreviewReasonTimeout:
			return http.StatusGatewayTimeout, "lists.dynamic.previewTimeout"
		case core.PreviewReasonResource:
			return http.StatusServiceUnavailable, "lists.dynamic.previewResource"
		case core.PreviewReasonNumber:
			return http.StatusInternalServerError, "lists.dynamic.previewNumber"
		}
	}
	return http.StatusInternalServerError, "lists.dynamic.previewError"
}

func (a *App) rejectDynamicTargets(ids []int) error {
	dynamicIDs, err := a.core.DynamicListIDs(ids)
	if err != nil {
		return err
	}
	if len(dynamicIDs) > 0 {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("lists.dynamic.invalidTarget"))
	}
	return nil
}

// pickOf reads the size limit out of a stored rule, nil without one.
func pickOf(raw *types.JSONText) *core.DynamicPick {
	if raw == nil {
		return nil
	}
	f, err := core.ValidateDynamicFilter(*raw)
	if err != nil {
		return nil
	}
	return f.Pick
}

// pickAuditChange describes what a save did to a list's size limit for the audit log: the
// limit, whether it drew again and how many people matched and were picked. It never holds
// the IDs of the picked people. nil when the limit is the same as before.
func pickAuditChange(old, now *types.JSONText) map[string]any {
	o, n := pickOf(old), pickOf(now)
	switch {
	case o == nil && n == nil:
		return nil
	case n == nil:
		return map[string]any{"removed": true}
	case o != nil && o.N == n.N && o.At == n.At:
		return nil
	}
	return map[string]any{"n": n.N, "redraw": o == nil || o.At != n.At, "matched": n.Matched, "picked": n.Picked}
}
