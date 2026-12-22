package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/knadh/listmonk/models"
	"gopkg.in/volatiletech/null.v6"
)

// maxSkipReasonsShown is how many reasons the screens show, the most frequent first; the rest of
// each kind are one "other" reason.
const maxSkipReasonsShown = 5

// GetSendSkips is what campaign id (with uuid, now in status) skipped while it was sent (AXM,
// LST-127): the sums of the sender's records. nil when nothing was recorded (or it was purged
// with the audit log).
//
// Minimum is set when a run ended without its last record (the app was killed, its last minutes
// are not counted): any run without one but the run that sends now (skipsMinimum). current is the
// ID of that run when the caller's sender has it ("" when not known).
func (c *Core) GetSendSkips(id int, uuid, status, current string) (*models.SendSkips, error) {
	var row struct {
		Render  int             `db:"render"`
		Send    int             `db:"send"`
		LastAt  null.Time       `db:"last_at"`
		Reasons json.RawMessage `db:"reasons"`
		Runs    json.RawMessage `db:"runs"`
	}
	if err := c.q.AxmSendSkips.Get(&row, id, uuid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if row.Render+row.Send == 0 {
		return nil, nil
	}
	var reasons []models.SendSkipReason
	if err := json.Unmarshal(row.Reasons, &reasons); err != nil {
		return nil, err
	}
	var runs []skipRun
	if err := json.Unmarshal(row.Runs, &runs); err != nil {
		return nil, err
	}
	out := &models.SendSkips{Render: row.Render, Send: row.Send, Total: row.Render + row.Send,
		Reasons: mergeSkipReasons(reasons), LastAt: row.LastAt.Time}
	out.Minimum = skipsMinimum(runs, status, current)
	return out, nil
}

// skipRun is a run of a campaign's send as its records say, the latest first.
type skipRun struct {
	Run    string `json:"run"`
	Closed bool   `json:"closed"`
}

// skipsMinimum says whether a run ended without its last record, so that the sums are a minimum.
// While the campaign is running the run that sends now is left out: current when it is known,
// else the latest run that recorded. Knowing it matters after a kill: until the new run records,
// the latest run is the killed one (LST-127 review 2).
func skipsMinimum(runs []skipRun, status, current string) bool {
	for i, r := range runs {
		if r.Closed {
			continue
		}
		if status == models.CampaignStatusRunning && (r.Run == current || current == "" && i == 0) {
			continue
		}
		return true
	}
	return false
}

// mergeSkipReasons adds up the same reasons of several records, the most frequent first, at most
// maxSkipReasonsShown and an "other" for the rest of each kind.
func mergeSkipReasons(in []models.SendSkipReason) []models.SendSkipReason {
	sum := map[models.SendSkipReason]int{}
	for _, r := range in {
		n := r.N
		r.N = 0
		sum[r] += n
	}
	out := make([]models.SendSkipReason, 0, len(sum))
	other := map[string]int{}
	for r, n := range sum {
		if r.Other {
			other[r.Kind] += n
			continue
		}
		r.N = n
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b models.SendSkipReason) int {
		if a.N != b.N {
			return b.N - a.N
		}
		return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
	})
	if len(out) > maxSkipReasonsShown {
		for _, r := range out[maxSkipReasonsShown:] {
			other[r.Kind] += r.N
		}
		out = out[:maxSkipReasonsShown]
	}
	for _, k := range []string{"render", "send"} {
		if other[k] > 0 {
			out = append(out, models.SendSkipReason{Kind: k, Other: true, N: other[k]})
		}
	}
	return out
}
