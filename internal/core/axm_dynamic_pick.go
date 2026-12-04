package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/jmoiron/sqlx/types"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

// DynamicPickMax is the most people a dynamic list may be limited to.
const DynamicPickMax = 1000000

// dynamicPickSaveTimeout bounds the transaction that draws and stores a pick.
const dynamicPickSaveTimeout = 120 * time.Second

// DynamicPick is the size limit of a dynamic list (LST-101). The client sends only N. The
// server writes the rest when it draws: the seed of the draw, when, how many people the rule
// matched and how many were picked. The picked people are in axm_dynamic_picks.
type DynamicPick struct {
	N       int    `json:"n"`
	Seed    int64  `json:"seed,omitempty"`
	At      string `json:"at,omitempty"`
	Matched int    `json:"matched,omitempty"`
	Picked  int    `json:"picked,omitempty"`
}

// DynamicPickState is what a saved pick is now: Picked people were drawn, Current of them
// still pass the rule (nobody is drawn in place of those who do not).
type DynamicPickState struct {
	N       int    `json:"n"`
	At      string `json:"at"`
	Matched int    `json:"matched"`
	Picked  int    `json:"picked"`
	Current int    `json:"current"`
	// Blocklisted counts the picked people who are blocklisted now, the usual reason to be out.
	Blocklisted int `json:"blocklisted"`
}

// PickPreviewOptions are the parts of a preview request that concern the pick.
type PickPreviewOptions struct {
	// Seed repeats a draw. Zero draws a new one.
	Seed int64
	// Redraw asks for a new draw even when the saved pick matches the rule.
	Redraw bool
}

// ruleKey is the rule without its size limit, the part whose change makes a new draw.
func (f DynamicFilter) ruleKey() string {
	f.Pick = nil
	raw, _ := json.Marshal(f)
	return string(raw)
}

type dynamicSampleRow struct {
	ID      int            `db:"id"`
	Email   string         `db:"email"`
	Name    string         `db:"name"`
	Attribs types.JSONText `db:"attribs"`
}

// shapeDynamicSample keeps from each member only the attributes the conditions use.
func shapeDynamicSample(rows []dynamicSampleRow, f DynamicFilter) []DynamicSample {
	out := make([]DynamicSample, 0, len(rows))
	for _, r := range rows {
		all := map[string]json.RawMessage{}
		// Attributes that are not a JSON object simply have no values to show.
		_ = json.Unmarshal(r.Attribs, &all)
		shown := map[string]json.RawMessage{}
		for _, cond := range f.Conditions {
			if v, ok := all[cond.Key]; ok {
				shown[cond.Key] = v
			}
		}
		out = append(out, DynamicSample{ID: r.ID, Email: r.Email, Name: r.Name, Attribs: shown})
	}
	return out
}

// newPickSeed makes the seed of a draw: 1 to 2^31-1, from the system's random source.
func newPickSeed() (int64, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	return int64(binary.BigEndian.Uint64(b[:])%2147483646) + 1, nil
}

// pickFingerprint names a draw: its seed, N, how many people matched and the picked people.
// The preview returns it and the save compares it with the pick it draws itself.
func pickFingerprint(seed int64, n, matched int, ids []int64) string {
	sorted := append([]int64(nil), ids...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	h := sha256.New()
	fmt.Fprintf(h, "v1|%d|%d|%d|", seed, n, matched)
	buf := make([]byte, 0, 24)
	for _, id := range sorted {
		buf = strconv.AppendInt(buf[:0], id, 10)
		buf = append(buf, ',')
		h.Write(buf)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// pickDraw is the result of one draw: how many people the rule matches and the picked IDs,
// ascending.
type pickDraw struct {
	Matched int
	IDs     []int64
}

// drawPick draws the pick of a rule: the first N matching people in an order fixed by the seed
// and the person, so the same seed over the same people gives the same pick.
func (c *Core) drawPick(ctx context.Context, stmt *sqlx.Stmt, rawFilter string, listID any, n int, seed int64) (pickDraw, error) {
	var row struct {
		Matched int           `db:"matched"`
		IDs     pq.Int64Array `db:"ids"`
	}
	if err := stmt.GetContext(ctx, &row, rawFilter, listID, n, seed); err != nil {
		return pickDraw{}, err
	}
	ids := []int64(row.IDs)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return pickDraw{Matched: row.Matched, IDs: ids}, nil
}

// previewPick is the preview job of a pick: it draws, and lists the first of the picked
// people. It runs no transaction, so a slow draw holds no connection longer than its query.
func (c *Core) previewPick(ctx context.Context, use func(*sqlx.Stmt) *sqlx.Stmt, f DynamicFilter,
	rawFilter string, listID any, seed int64, sampleSize int, out *DynamicPreview) error {
	d, err := c.drawPick(ctx, use(c.q.AxmPickDynamic), rawFilter, listID, f.Pick.N, seed)
	if err != nil {
		return err
	}
	out.Count = len(d.IDs)
	out.Matched = d.Matched
	out.Picked = len(d.IDs)
	out.Seed = seed
	out.Fingerprint = pickFingerprint(seed, f.Pick.N, d.Matched, d.IDs)
	if sampleSize > 0 {
		first := d.IDs
		if len(first) > sampleSize {
			first = first[:sampleSize]
		}
		var rows []dynamicSampleRow
		if err := use(c.q.AxmPickSample).SelectContext(ctx, &rows, pq.Int64Array(first), sampleSize); err != nil {
			return err
		}
		out.Sample = shapeDynamicSample(rows, f)
	}
	return nil
}

// PreviewDynamicPick previews a rule with a size limit. For a saved list whose rule and N
// are those of its saved pick, it shows the saved pick as it stands now (the people still
// passing the rule) and draws nothing, unless opt.Redraw. Otherwise it draws a pick, with a
// seed of its own or opt.Seed, and returns the fingerprint to send back with the save.
func (c *Core) PreviewDynamicPick(f DynamicFilter, listID, sampleSize int, opt PickPreviewOptions) (DynamicPreview, error) {
	if f.Pick == nil {
		return DynamicPreview{}, errors.New("no pick")
	}
	if listID > 0 && !opt.Redraw {
		old, err := c.savedDynamicFilter(listID)
		if err != nil {
			return DynamicPreview{}, &DynamicPreviewError{Reason: classifyPreviewError(err), Err: err}
		}
		if old != nil && old.Pick != nil && old.Pick.N == f.Pick.N && old.ruleKey() == f.ruleKey() {
			return c.savedPickPreview(f, *old.Pick, listID, sampleSize)
		}
	}
	seed := opt.Seed
	if seed <= 0 {
		var err error
		if seed, err = newPickSeed(); err != nil {
			return DynamicPreview{}, err
		}
	}
	return c.previewDynamic(f, listID, sampleSize, seed)
}

// savedDynamicFilter reads the rule a list has now, nil for a static list.
func (c *Core) savedDynamicFilter(listID int) (*DynamicFilter, error) {
	var raw sql.NullString
	ctx, cancel := context.WithTimeout(context.Background(), dynamicPreviewTimeout)
	defer cancel()
	if err := c.q.AxmPickOldFilter.GetContext(ctx, &raw, listID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if !raw.Valid {
		return nil, nil
	}
	f, err := ValidateDynamicFilter([]byte(raw.String))
	if err != nil {
		return nil, nil
	}
	return &f, nil
}

func (c *Core) savedPickPreview(f DynamicFilter, p DynamicPick, listID, sampleSize int) (DynamicPreview, error) {
	out := DynamicPreview{}
	var state struct {
		Stored      int `db:"stored"`
		Current     int `db:"current"`
		Blocklisted int `db:"blocklisted"`
	}
	jobs := []func(ctx context.Context, use func(*sqlx.Stmt) *sqlx.Stmt) error{
		func(ctx context.Context, use func(*sqlx.Stmt) *sqlx.Stmt) error {
			return use(c.q.AxmPickState).GetContext(ctx, &state, listID)
		},
	}
	if sampleSize > 0 {
		jobs = append(jobs, func(ctx context.Context, use func(*sqlx.Stmt) *sqlx.Stmt) error {
			var rows []dynamicSampleRow
			if err := use(c.q.AxmPickCurrentSample).SelectContext(ctx, &rows, listID, sampleSize); err != nil {
				return err
			}
			out.Sample = shapeDynamicSample(rows, f)
			return nil
		})
	}
	errs := make(chan error, len(jobs))
	for _, job := range jobs {
		go func() { errs <- c.runPreviewJob(job) }()
	}
	var err error
	for range jobs {
		if e := <-errs; e != nil && err == nil {
			err = e
		}
	}
	if err != nil {
		return out, &DynamicPreviewError{Reason: classifyPreviewError(err), Err: err}
	}
	out.Count = state.Current
	out.Matched = p.Matched
	out.Picked = p.Picked
	out.PickState = &DynamicPickState{N: p.N, At: p.At, Matched: p.Matched, Picked: p.Picked, Current: state.Current, Blocklisted: state.Blocklisted}
	return out, nil
}

// errPickChanged is the refusal of a save whose draw is not the one that was previewed:
// the people matching the rule changed in between (or the request did not come from a preview).
func (c *Core) errPickChanged() error {
	return echo.NewHTTPError(http.StatusConflict, c.i18n.T("lists.dynamic.pick.changed"))
}

func (c *Core) pickSaveErr(what string, err error) error {
	c.log.Printf("error %s: %v", what, err)
	var pe *pq.Error
	if errors.As(err, &pe) {
		switch string(pe.Code) {
		// serialization_failure, deadlock_detected, foreign_key_violation: a picked person was
		// deleted, or the list changed under the save.
		case "40001", "40P01", "23503":
			return c.errPickChanged()
		}
	}
	if classifyPreviewError(err) == PreviewReasonTimeout {
		return echo.NewHTTPError(http.StatusGatewayTimeout, c.i18n.T("lists.dynamic.previewTimeout"))
	}
	return echo.NewHTTPError(http.StatusInternalServerError,
		c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.list}", "error", pqErrMsg(err)))
}

// pickRequestOK says whether a save carries what a draw needs: the seed and fingerprint of
// a preview.
func (c *Core) pickRequestOK(l models.List) error {
	if l.PickSeed <= 0 || l.PickSeed > 2147483647 || l.PickFingerprint == "" {
		return echo.NewHTTPError(http.StatusBadRequest, c.i18n.T("lists.dynamic.pick.needPreview"))
	}
	return nil
}

// drawForSave draws the pick of f inside the save's transaction and compares it with the
// fingerprint of the preview. A different pick refuses the save with nothing changed.
func (c *Core) drawForSave(ctx context.Context, tx *sqlx.Tx, f DynamicFilter, listID any, l models.List) (pickDraw, error) {
	raw, err := json.Marshal(f)
	if err != nil {
		return pickDraw{}, err
	}
	d, err := c.drawPick(ctx, tx.Stmtx(c.q.AxmPickDynamic), string(raw), listID, f.Pick.N, l.PickSeed)
	if err != nil {
		return pickDraw{}, c.pickSaveErr("drawing the pick of a list", err)
	}
	if pickFingerprint(l.PickSeed, f.Pick.N, d.Matched, d.IDs) != l.PickFingerprint {
		return pickDraw{}, c.errPickChanged()
	}
	return d, nil
}

// withDrawn writes the draw into the rule that is stored with the list.
func (f DynamicFilter) withDrawn(seed int64, d pickDraw) DynamicFilter {
	f.Pick = &DynamicPick{N: f.Pick.N, Seed: seed, At: time.Now().UTC().Format(time.RFC3339Nano),
		Matched: d.Matched, Picked: len(d.IDs)}
	return f
}

func (c *Core) storePicks(ctx context.Context, tx *sqlx.Tx, listID int, ids []int64) error {
	if len(ids) == 0 {
		if _, err := tx.Stmtx(c.q.AxmPickClear).ExecContext(ctx, listID); err != nil {
			return c.pickSaveErr("clearing the pick of a list", err)
		}
		return nil
	}
	if _, err := tx.Stmtx(c.q.AxmPickPrune).ExecContext(ctx, listID, pq.Int64Array(ids)); err != nil {
		return c.pickSaveErr("clearing the pick of a list", err)
	}
	if _, err := tx.Stmtx(c.q.AxmPickInsert).ExecContext(ctx, listID, pq.Int64Array(ids)); err != nil {
		return c.pickSaveErr("storing the pick of a list", err)
	}
	return nil
}

// createListPick creates a dynamic list with a size limit. The pick is drawn in the same
// transaction as the list row and must equal the one the preview showed.
func (c *Core) createListPick(l models.List, f DynamicFilter) (models.List, error) {
	if err := c.pickRequestOK(l); err != nil {
		return models.List{}, err
	}
	f.Pick = &DynamicPick{N: f.Pick.N}
	ctx, cancel := context.WithTimeout(context.Background(), dynamicPickSaveTimeout)
	defer cancel()
	tx, err := c.db.BeginTxx(ctx, nil)
	if err != nil {
		return models.List{}, c.pickSaveErr("starting a list create", err)
	}
	defer tx.Rollback()

	d, err := c.drawForSave(ctx, tx, f, nil, l)
	if err != nil {
		return models.List{}, err
	}
	f = f.withDrawn(l.PickSeed, d)
	raw, _ := json.Marshal(f)
	j := types.JSONText(raw)
	l.AxmFilter = &j

	var newID int
	if err := tx.Stmtx(c.q.CreateList).GetContext(ctx, &newID, l.UUID, l.Name, l.Type, l.Optin, l.Status,
		pq.StringArray(normalizeTags(l.Tags)), l.Description, l.AxmFilter, l.AxmPreset); err != nil {
		c.log.Printf("error creating list: %v", err)
		return models.List{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorCreating", "name", "{globals.terms.list}", "error", pqErrMsg(err)))
	}
	if err := c.storePicks(ctx, tx, newID, d.IDs); err != nil {
		return models.List{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.List{}, c.pickSaveErr("committing a list create", err)
	}
	// Everyone just picked matches the rule: the count is known without counting again.
	picked := len(d.IDs)
	return c.getList(newID, "", &picked)
}

// updateListPick saves a dynamic list that has, or had, a size limit. The list row is locked
// and its rule read again inside the transaction, so the decision below is made on what the
// list is at that moment:
//   - the limit was removed: the picks are deleted with the save;
//   - rule and N are as saved, and the request carries no draw (no new draw asked, no seed or
//     fingerprint of a check): the saved pick stays as it is (name, description, tags, preset and
//     archive saves end here);
//   - otherwise a new pick is drawn from the live members and must equal the preview's. A request
//     that carries a check is one made against what its editor saw: when another editor saved the
//     same rule and N meanwhile, this save is still the people its own check showed.
func (c *Core) updateListPick(id int, l models.List, f DynamicFilter) (models.List, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dynamicPickSaveTimeout)
	defer cancel()
	tx, err := c.db.BeginTxx(ctx, nil)
	if err != nil {
		return models.List{}, c.pickSaveErr("starting a list update", err)
	}
	defer tx.Rollback()

	var locked sql.NullString
	if err := tx.Stmtx(c.q.AxmPickLockList).GetContext(ctx, &locked, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.List{}, echo.NewHTTPError(http.StatusBadRequest,
				c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.list}"))
		}
		return models.List{}, c.pickSaveErr("locking a list", err)
	}
	if !locked.Valid {
		return models.List{}, echo.NewHTTPError(http.StatusBadRequest, "List composition cannot be changed")
	}
	cur, err := ValidateDynamicFilter([]byte(locked.String))
	if err != nil {
		return models.List{}, echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	var ids []int64
	store := false
	switch {
	case f.Pick == nil:
		// The limit is off: the list reads its rule again, and the picks are not kept.
		if _, err := tx.Stmtx(c.q.AxmPickClear).ExecContext(ctx, id); err != nil {
			return models.List{}, c.pickSaveErr("clearing the pick of a list", err)
		}
	case cur.Pick != nil && cur.Pick.N == f.Pick.N && cur.ruleKey() == f.ruleKey() && !l.PickRedraw &&
		l.PickSeed == 0 && l.PickFingerprint == "":
		kept := *cur.Pick
		f.Pick = &kept
	default:
		if err := c.pickRequestOK(l); err != nil {
			return models.List{}, err
		}
		f.Pick = &DynamicPick{N: f.Pick.N}
		d, err := c.drawForSave(ctx, tx, f, id, l)
		if err != nil {
			return models.List{}, err
		}
		f = f.withDrawn(l.PickSeed, d)
		ids, store = d.IDs, true
	}

	raw, _ := json.Marshal(f)
	j := types.JSONText(raw)
	l.AxmFilter = &j
	res, err := tx.Stmtx(c.q.UpdateList).ExecContext(ctx, id, l.Name, l.Type, l.Optin, l.Status,
		pq.StringArray(normalizeTags(l.Tags)), l.Description, l.AxmFilter, l.AxmPreset)
	if err != nil {
		return models.List{}, c.pickSaveErr("updating a list", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.List{}, echo.NewHTTPError(http.StatusBadRequest,
			c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.list}"))
	}
	if store {
		if err := c.storePicks(ctx, tx, id, ids); err != nil {
			return models.List{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return models.List{}, c.pickSaveErr("committing a list update", err)
	}
	if store {
		picked := len(ids)
		return c.getList(id, "", &picked)
	}
	return c.GetList(id, "")
}

// isPickFilter reports whether a list's stored rule carries a size limit.
func isPickFilter(raw *types.JSONText) bool {
	if raw == nil {
		return false
	}
	f, err := ValidateDynamicFilter(*raw)
	return err == nil && f.Pick != nil
}
