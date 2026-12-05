package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/jmoiron/sqlx/types"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

// A dynamic list with a size limit (LST-101): the drawn people are frozen when the list is
// saved, the lists read them through axm_dynamic_list_members like any other dynamic list, and
// the save draws again inside its transaction and refuses a pick that differs from the preview's.
// The pick is a JSON filter plus integer bind parameters: no user SQL expression is involved.

type pickEnv struct {
	t    *testing.T
	db   *sqlx.DB
	c    *Core
	base int
	subs []int
}

// newPickEnv makes a base list with n subscribers (plan = pro), all with a valid subscription.
func newPickEnv(t *testing.T, n int) *pickEnv {
	db, q, _ := dynamicTestDB(t)
	e := &pickEnv{t: t, db: db, c: testCore(t, db, q), base: testList(db, nil, "single")}
	for i := 0; i < n; i++ {
		id := testSub(db, `{"plan":"pro"}`, "enabled")
		db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'confirmed')`, id, e.base)
		e.subs = append(e.subs, id)
	}
	return e
}

func (e *pickEnv) filter(n int, extra ...func(*DynamicFilter)) DynamicFilter {
	f := DynamicFilter{Version: 1, Base: DynamicBase{Type: "lists", Lists: []int{e.base}}, Match: "all",
		Conditions: []DynamicCondition{{Key: "plan", Op: "eq", Value: func() *string { s := "pro"; return &s }()}}}
	if n > 0 {
		f.Pick = &DynamicPick{N: n}
	}
	for _, fn := range extra {
		fn(&f)
	}
	return f
}

func (e *pickEnv) list(f DynamicFilter, seed int64, fp string, redraw bool) models.List {
	raw, _ := json.Marshal(f)
	j := types.JSONText(raw)
	return models.List{Name: "Picked", AxmFilter: &j, PickSeed: seed, PickFingerprint: fp, PickRedraw: redraw}
}

// preview draws with a seed and returns what the screen would send back with the save.
func (e *pickEnv) preview(f DynamicFilter, listID int, seed int64) DynamicPreview {
	e.t.Helper()
	p, err := e.c.PreviewDynamicPick(f, listID, 10, PickPreviewOptions{Seed: seed})
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *pickEnv) create(n int, seed int64) models.List {
	e.t.Helper()
	f := e.filter(n)
	p := e.preview(f, 0, seed)
	l, err := e.c.CreateList(e.list(f, p.Seed, p.Fingerprint, false))
	if err != nil {
		e.t.Fatal(err)
	}
	return l
}

func (e *pickEnv) get(dest any, q string, args ...any) {
	e.t.Helper()
	if err := e.db.Get(dest, q, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *pickEnv) members(id int) []int {
	e.t.Helper()
	return dbIDs(e.t, e.db, `SELECT subscriber_id FROM axm_dynamic_list_members($1) ORDER BY 1`, id)
}

func (e *pickEnv) pins(id int) []int {
	e.t.Helper()
	return dbIDs(e.t, e.db, `SELECT subscriber_id FROM axm_dynamic_picks WHERE list_id=$1 ORDER BY 1`, id)
}

func pickOfList(t *testing.T, l models.List) *DynamicPick {
	t.Helper()
	f, err := ValidateDynamicFilter(*l.AxmFilter)
	if err != nil || f.Pick == nil {
		t.Fatalf("no pick in the saved rule: %v", err)
	}
	return f.Pick
}

func httpStatus(err error) int {
	if he, ok := err.(*echo.HTTPError); ok {
		return he.Code
	}
	return 0
}

// The same seed over the same people gives the same pick, another seed another one; N above
// the matches takes everyone; the count a preview shows is the pick.
func TestDynamicPickDraw(t *testing.T) {
	e := newPickEnv(t, 40)
	f := e.filter(5)
	a, b := e.preview(f, 0, 777), e.preview(f, 0, 777)
	if a.Fingerprint == "" || a.Fingerprint != b.Fingerprint || a.Count != 5 || a.Picked != 5 || a.Matched != 40 || a.Seed != 777 {
		t.Fatalf("same seed: %+v %+v", a, b)
	}
	if c := e.preview(f, 0, 778); c.Fingerprint == a.Fingerprint {
		t.Fatal("another seed must give another pick")
	}
	if len(a.Sample) != 5 {
		t.Fatalf("sample must hold the picked people: %+v", a.Sample)
	}
	// No seed: the server makes one.
	if p := e.preview(f, 0, 0); p.Seed < 1 || p.Seed > 2147483647 || p.Fingerprint == "" {
		t.Fatalf("server seed: %+v", p)
	}
	// Fewer matches than N: everyone, in a preview and in the list.
	all := e.preview(e.filter(100), 0, 5)
	if all.Count != 40 || all.Picked != 40 || all.Matched != 40 {
		t.Fatalf("N above the matches: %+v", all)
	}
	// The sample is the first of the picked people by ID, whatever the draw order is.
	ids := make([]int, 0, len(a.Sample))
	for _, s := range a.Sample {
		ids = append(ids, s.ID)
	}
	if !sort.IntsAreSorted(ids) {
		t.Fatalf("sample must be in ID order: %v", ids)
	}
	// A rule without a limit keeps the previous preview.
	if p, err := e.c.PreviewDynamicFilter(e.filter(0), 0, 10); err != nil || p.Count != 40 || p.Fingerprint != "" || p.PickState != nil {
		t.Fatalf("no limit: %+v %v", p, err)
	}
}

// Saving freezes the people the preview showed. Later changes only take people out.
func TestDynamicPickFreezeAndReads(t *testing.T) {
	e := newPickEnv(t, 30)
	f := e.filter(6)
	p := e.preview(f, 0, 4242)
	l, err := e.c.CreateList(e.list(f, p.Seed, p.Fingerprint, false))
	if err != nil {
		t.Fatal(err)
	}
	pick := pickOfList(t, l)
	if pick.N != 6 || pick.Seed != 4242 || pick.Matched != 30 || pick.Picked != 6 || pick.At == "" {
		t.Fatalf("stored pick: %+v", pick)
	}
	saved := e.pins(l.ID)
	if len(saved) != 6 || l.SubscriberCount != 6 {
		t.Fatalf("saved: pins=%v count=%d", saved, l.SubscriberCount)
	}
	// The saved people are those the preview listed (its sample holds all 6 of them).
	var shown []int
	for _, s := range p.Sample {
		shown = append(shown, s.ID)
	}
	sort.Ints(shown)
	wantIDs(t, saved, shown)
	wantIDs(t, e.members(l.ID), saved)

	// A person who starts to match later does not enter; a picked person who stops matching leaves.
	late := testSub(e.db, `{"plan":"pro"}`, "enabled")
	e.db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'confirmed')`, late, e.base)
	wantIDs(t, e.members(l.ID), saved)

	out := saved[0]
	e.db.MustExec(`UPDATE subscribers SET attribs='{"plan":"free"}' WHERE id=$1`, out)
	blocked := saved[1]
	e.db.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, blocked)
	unsub := saved[2]
	e.db.MustExec(`UPDATE subscriber_lists SET status='unsubscribed' WHERE subscriber_id=$1 AND list_id=$2`, unsub, e.base)
	optedOut := saved[3]
	e.db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'unsubscribed')`, optedOut, l.ID)
	want := saved[4:]
	wantIDs(t, e.members(l.ID), want)
	// Nobody is drawn in place of those who left, and the count follows.
	got, err := e.c.GetList(l.ID, "")
	if err != nil || got.SubscriberCount != 2 {
		t.Fatalf("count after exits: %d %v", got.SubscriberCount, err)
	}
	// An exclude list takes a picked person out, too (version 2 rule).
	ex := testList(e.db, nil, "single")
	e.db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'confirmed')`, saved[5], ex)
	f2 := e.filter(6, func(f *DynamicFilter) { f.Version = 2; f.Exclude = &DynamicExclude{Lists: []int{ex}} })
	raw, _ := json.Marshal(f2)
	e.db.MustExec(`UPDATE lists SET axm_filter=$2::jsonb WHERE id=$1`, l.ID, string(raw))
	wantIDs(t, e.members(l.ID), saved[4:5])

	// The pinned read is the pins that the rule's own read also returns.
	both := dbIDs(t, e.db, `SELECT p.subscriber_id FROM axm_dynamic_picks p
		JOIN axm_filter_members((SELECT axm_filter FROM lists WHERE id=$1), $1) m ON m.subscriber_id = p.subscriber_id
		WHERE p.list_id=$1 ORDER BY 1`, l.ID)
	wantIDs(t, e.members(l.ID), both)
	// Paged reads (the sender's batches) keep order and bounds.
	wantIDs(t, dbIDs(t, e.db, `SELECT subscriber_id FROM axm_dynamic_list_members($1, $2, 2147483647, 1)`, l.ID, saved[4]-1), []int{saved[4]})
	// A deleted subscriber leaves the picks with the row, in one statement for many rows.
	e.db.MustExec(`DELETE FROM subscribers WHERE id=$1`, saved[5])
	if len(e.pins(l.ID)) != 5 {
		t.Fatalf("pins after a subscriber delete: %v", e.pins(l.ID))
	}
	e.db.MustExec(`DELETE FROM subscribers WHERE id = ANY($1)`, pqInts([]int{saved[0], saved[1], saved[2]}))
	if len(e.pins(l.ID)) != 2 {
		t.Fatalf("pins after deleting several subscribers: %v", e.pins(l.ID))
	}
	// A deleted list (and a list purged from the trash) takes its picks along.
	e.db.MustExec(`DELETE FROM lists WHERE id=$1`, l.ID)
	if len(e.pins(l.ID)) != 0 {
		t.Fatalf("pins after a list delete: %v", e.pins(l.ID))
	}
}

// The save draws again; a pick that differs from the preview's refuses with 409 and changes nothing.
func TestDynamicPickSaveRefusesChangedPick(t *testing.T) {
	e := newPickEnv(t, 20)
	f := e.filter(5)
	p := e.preview(f, 0, 99)
	// Someone who was in the draw leaves between the preview and the save.
	picked := e.preview(f, 0, 99).Sample[0].ID
	e.db.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, picked)
	var before int
	e.db.Get(&before, `SELECT COUNT(*) FROM lists`)
	_, err := e.c.CreateList(e.list(f, p.Seed, p.Fingerprint, false))
	if httpStatus(err) != http.StatusConflict {
		t.Fatalf("want 409, got %v", err)
	}
	var after, pins int
	e.db.Get(&after, `SELECT COUNT(*) FROM lists`)
	e.db.Get(&pins, `SELECT COUNT(*) FROM axm_dynamic_picks`)
	if after != before || pins != 0 {
		t.Fatalf("a refused save must change nothing: lists %d -> %d, pins %d", before, after, pins)
	}
	// A new preview shows the new pick, and that save goes through.
	p2 := e.preview(f, 0, 99)
	if _, err := e.c.CreateList(e.list(f, p2.Seed, p2.Fingerprint, false)); err != nil {
		t.Fatal(err)
	}
	// Without a seed and fingerprint nothing is drawn: 400.
	if _, err := e.c.CreateList(e.list(f, 0, "", false)); httpStatus(err) != http.StatusBadRequest {
		t.Fatalf("no preview: %v", err)
	}
	// A made-up fingerprint is refused too.
	if _, err := e.c.CreateList(e.list(f, 99, "00", false)); httpStatus(err) != http.StatusConflict {
		t.Fatalf("bad fingerprint: %v", err)
	}
}

// What a later save keeps and what it draws again.
func TestDynamicPickUpdateRules(t *testing.T) {
	e := newPickEnv(t, 30)
	l := e.create(5, 31)
	saved := e.pins(l.ID)
	pick := pickOfList(t, l)
	save := func(f DynamicFilter, name string, seed int64, fp string, redraw bool) (models.List, error) {
		x := e.list(f, seed, fp, redraw)
		x.Name = name
		return e.c.UpdateList(l.ID, x)
	}

	// Name, description and the like: the same rule and N keep the picks, the seed and the time.
	got, err := save(e.filter(5), "Renamed", 0, "", false)
	if err != nil || got.Name != "Renamed" {
		t.Fatalf("rename: %v", err)
	}
	wantIDs(t, e.pins(l.ID), saved)
	if now := pickOfList(t, got); *now != *pick {
		t.Fatalf("rename changed the pick: %+v -> %+v", pick, now)
	}
	// A client that sends made-up seed, time or counts does not change what is stored.
	forged := e.filter(5, func(f *DynamicFilter) { f.Pick = &DynamicPick{N: 5, Seed: 1, At: "2000-01-01T00:00:00Z", Matched: 999, Picked: 999} })
	got, err = save(forged, "Renamed", 0, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if now := pickOfList(t, got); *now != *pick {
		t.Fatalf("a forged pick was stored: %+v", now)
	}

	// A changed N needs a preview...
	if _, err := save(e.filter(8), "Renamed", 0, "", false); httpStatus(err) != http.StatusBadRequest {
		t.Fatalf("changed N without a preview: %v", err)
	}
	wantIDs(t, e.pins(l.ID), saved)
	// ...and draws again with it.
	f8 := e.filter(8)
	p := e.preview(f8, l.ID, 555)
	if p.PickState != nil {
		t.Fatal("a changed N is a new draw, not the saved state")
	}
	got, err = save(f8, "Renamed", p.Seed, p.Fingerprint, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.pins(l.ID)) != 8 || pickOfList(t, got).Seed != 555 || pickOfList(t, got).N != 8 {
		t.Fatalf("redraw by N: %v %+v", e.pins(l.ID), pickOfList(t, got))
	}
	wantIDs(t, e.members(l.ID), e.pins(l.ID))

	// A changed condition draws again, from the people matching now.
	e.db.MustExec(`UPDATE subscribers SET attribs='{"plan":"free"}' WHERE id = ANY($1)`, pqInts(e.subs[:10]))
	fc := e.filter(8)
	val := "free"
	fc.Conditions[0].Value = &val
	p = e.preview(fc, l.ID, 556)
	got, err = save(fc, "Renamed", p.Seed, p.Fingerprint, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range e.pins(l.ID) {
		if !slices.Contains(e.subs[:10], id) {
			t.Fatalf("redraw after a condition change picked %d, who does not match", id)
		}
	}
	if pickOfList(t, got).Matched != 10 {
		t.Fatalf("matched: %+v", pickOfList(t, got))
	}

	// The same rule and N, drawn again on request ("다시 뽑기").
	before := e.pins(l.ID)
	p = e.preview(fc, l.ID, 9001)
	if p.PickState == nil {
		t.Fatal("unchanged rule: the preview shows the saved state unless a new draw is asked")
	}
	redraw, err := e.c.PreviewDynamicPick(fc, l.ID, 10, PickPreviewOptions{Redraw: true})
	if err != nil || redraw.PickState != nil || redraw.Fingerprint == "" {
		t.Fatalf("redraw preview: %+v %v", redraw, err)
	}
	// Saved with no check and no redraw flag nothing changes...
	if _, err := save(fc, "Renamed", 0, "", false); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, e.pins(l.ID), before)
	// ...a save that carries the check, flagged or not, stores the people that check showed.
	if _, err := save(fc, "Renamed", redraw.Seed, redraw.Fingerprint, true); err != nil {
		t.Fatal(err)
	}
	if pickOfList(t, mustGet(t, e.c, l.ID)).Seed != redraw.Seed {
		t.Fatal("the redraw did not store its seed")
	}

	// Switching to no limit removes the freeze: the list reads its rule again.
	got, err = save(e.filter(0, func(f *DynamicFilter) { f.Conditions[0].Value = &val }), "Renamed", 0, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.pins(l.ID)) != 0 || len(e.members(l.ID)) != 10 {
		t.Fatalf("limit removed: pins=%v members=%v", e.pins(l.ID), e.members(l.ID))
	}
	if f, _ := ValidateDynamicFilter(*got.AxmFilter); f.Pick != nil {
		t.Fatal("the pick must be gone from the rule")
	}
	// A list that never had a limit is not touched by the new path: no pins, the rule's members.
	pl, err := e.c.CreateList(e.list(e.filter(0), 0, "", false))
	if err != nil {
		t.Fatal(err)
	}
	// 20 of the 30 subscribers still have plan = pro here.
	if len(e.pins(pl.ID)) != 0 || len(e.members(pl.ID)) != 20 || pl.SubscriberCount != 20 {
		t.Fatalf("a list without a limit: pins=%v members=%d count=%d", e.pins(pl.ID), len(e.members(pl.ID)), pl.SubscriberCount)
	}
}

func pqInts(ids []int) any {
	out := make([]int64, len(ids))
	for i, id := range ids {
		out[i] = int64(id)
	}
	return pq.Int64Array(out)
}

func mustGet(t *testing.T, c *Core, id int) models.List {
	t.Helper()
	l, err := c.GetList(id, "")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// The preview of a saved list with an unchanged rule is its pick as it stands now.
func TestDynamicPickSavedState(t *testing.T) {
	e := newPickEnv(t, 12)
	l := e.create(4, 8)
	saved := e.pins(l.ID)
	e.db.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, saved[0])
	e.db.MustExec(`UPDATE subscribers SET attribs='{"plan":"free"}' WHERE id=$1`, saved[1])
	p, err := e.c.PreviewDynamicPick(e.filter(4), l.ID, 10, PickPreviewOptions{})
	if err != nil || p.PickState == nil {
		t.Fatalf("state: %+v %v", p, err)
	}
	s := p.PickState
	if s.N != 4 || s.Picked != 4 || s.Current != 2 || s.Blocklisted != 1 || p.Count != 2 || len(p.Sample) != 2 || s.At == "" {
		t.Fatalf("state: %+v count=%d sample=%d", s, p.Count, len(p.Sample))
	}
	if p.Fingerprint != "" || p.Seed != 0 {
		t.Fatal("the state of a saved pick has nothing to confirm")
	}
}

// A deleted list goes to the trash with its picks and comes back with them.
func TestDynamicPickTrashRoundTrip(t *testing.T) {
	e := newPickEnv(t, 15)
	l := e.create(4, 12)
	saved := e.pins(l.ID)
	if _, err := e.c.TrashLists([]int{l.ID}, TrashActor{Username: "tester"}); err != nil {
		t.Fatal(err)
	}
	if len(e.pins(l.ID)) != 0 {
		t.Fatal("the pins go with the list")
	}
	var trashed int
	e.db.Get(&trashed, `SELECT COUNT(*) FROM axm_deleted_list_picks WHERE list_id=$1`, l.ID)
	if trashed != 4 {
		t.Fatalf("trashed picks: %d", trashed)
	}
	if _, err := e.c.RestoreList(l.ID); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, e.pins(l.ID), saved)
	wantIDs(t, e.members(l.ID), saved)
	// A subscriber deleted while the list is in the trash leaves no kept pick behind either.
	if _, err := e.c.TrashLists([]int{l.ID}, TrashActor{Username: "tester"}); err != nil {
		t.Fatal(err)
	}
	e.db.MustExec(`DELETE FROM subscribers WHERE id=$1`, saved[0])
	e.get(&trashed, `SELECT COUNT(*) FROM axm_deleted_list_picks WHERE list_id=$1`, l.ID)
	if trashed != 3 {
		t.Fatalf("kept picks after a subscriber delete in the trash: %d", trashed)
	}
	// Purging the trash leaves no picks behind.
	e.db.MustExec(`DELETE FROM axm_deleted_lists WHERE list_id=$1`, l.ID)
	e.get(&trashed, `SELECT COUNT(*) FROM axm_deleted_list_picks WHERE list_id=$1`, l.ID)
	if trashed != 0 {
		t.Fatalf("picks left after a purge: %d", trashed)
	}
}

// The subscribers screen reads a list with a limit through QuerySubscribers, whose table check
// would refuse a plan that reads the table of picks directly.
func TestDynamicPickSubscribersScreen(t *testing.T) {
	e := newPickEnv(t, 20)
	l := e.create(4, 3)
	out, n, err := e.c.QuerySubscribers("", "", []int{l.ID}, "", "asc", "", 0, 100)
	if err != nil || n != 4 || len(out) != 4 {
		t.Fatalf("subscribers screen: %d %d %v", len(out), n, err)
	}
	got := []int{}
	for _, s := range out {
		got = append(got, s.ID)
	}
	sort.Ints(got)
	wantIDs(t, got, e.pins(l.ID))
	// A user's own expression still may not read the picks.
	if _, _, err := e.c.QuerySubscribers("", "subscribers.id IN (SELECT subscriber_id FROM axm_dynamic_picks)", []int{e.base}, "", "asc", "", 0, 100); err == nil {
		t.Fatal("a user's expression must not read axm_dynamic_picks")
	}
}

// The COUNT of a bulk action reads a list with a limit and one without through the table check
// too (LST-106): both count the people the list reads.
func TestDynamicListCountPassesTheTableCheck(t *testing.T) {
	e := newPickEnv(t, 20)
	l := e.create(4, 3)
	if n, err := e.c.CountSubscribersMatching("", "TRUE", []int{l.ID}, ""); err != nil || n != len(e.pins(l.ID)) || n != 4 {
		t.Fatalf("list with a limit: %d %v, pins %v", n, err, e.pins(l.ID))
	}
	free, err := e.c.CreateList(e.list(e.filter(0), 0, "", false))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := e.c.CountSubscribersMatching("", "TRUE", []int{free.ID}, ""); err != nil || n != len(e.members(free.ID)) || n != 20 {
		t.Fatalf("list without a limit: %d %v, members %d", n, err, len(e.members(free.ID)))
	}
}

// Without the right to read subscribers a preview has counts, a seed and a fingerprint but no
// people: the sample is nil and nothing in the answer is an ID.
func TestDynamicPickPreviewHoldsNoIDsWithoutSample(t *testing.T) {
	e := newPickEnv(t, 12)
	p, err := e.c.PreviewDynamicPick(e.filter(4), 0, 0, PickPreviewOptions{Seed: 5})
	if err != nil || p.Sample != nil || p.Picked != 4 {
		t.Fatalf("%+v %v", p, err)
	}
	raw, _ := json.Marshal(p)
	var out map[string]any
	json.Unmarshal(raw, &out)
	if out["sample"] != nil {
		t.Fatalf("sample: %v", out["sample"])
	}
	for _, k := range []string{"id", "ids", "picked_ids", "subscribers"} {
		if _, ok := out[k]; ok {
			t.Fatalf("the answer holds %q", k)
		}
	}
	// The saved list's rule holds the counts and the seed, never the IDs.
	l := e.create(4, 6)
	if f, _ := ValidateDynamicFilter(*l.AxmFilter); f.Pick == nil {
		t.Fatal("no pick")
	}
	for _, id := range e.pins(l.ID) {
		if strings.Contains(string(*l.AxmFilter), `"`+strconv.Itoa(id)+`"`) {
			t.Fatal("the rule holds an ID")
		}
	}
}

// Two saves that draw at once: the list row is locked, so the second sees the first's result and
// the stored pick, its counts and the picked people always belong to one draw.
func TestDynamicPickConcurrentSaves(t *testing.T) {
	e := newPickEnv(t, 40)
	l := e.create(6, 1)
	f := e.filter(6)
	var wg sync.WaitGroup
	results := make([]error, 6)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p, err := e.c.PreviewDynamicPick(f, l.ID, 10, PickPreviewOptions{Seed: int64(100 + i), Redraw: true})
			if err != nil {
				results[i] = err
				return
			}
			x := e.list(f, p.Seed, p.Fingerprint, true)
			x.Name = "Picked"
			_, results[i] = e.c.UpdateList(l.ID, x)
		}(i)
	}
	wg.Wait()
	for i, err := range results {
		if err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	got := mustGet(t, e.c, l.ID)
	pick := pickOfList(t, got)
	pins := e.pins(l.ID)
	if len(pins) != pick.Picked || pick.Picked != 6 {
		t.Fatalf("pins %v do not belong to the stored pick %+v", pins, pick)
	}
	// The stored seed draws exactly these people again.
	d, err := e.c.PreviewDynamicPick(f, 0, 10, PickPreviewOptions{Seed: pick.Seed})
	if err != nil {
		t.Fatal(err)
	}
	var drawn []int
	for _, s := range d.Sample {
		drawn = append(drawn, s.ID)
	}
	wantIDs(t, pins, drawn)
}

// Two editors opened the same list with N = 3 and both changed it to N = 5, each after a check
// that showed different people. The first save makes N = 5 the saved rule; the second, made
// against the old view, must still save the people its own check showed, not keep the first's.
func TestDynamicPickStaleEditorSavesItsOwnCheck(t *testing.T) {
	e := newPickEnv(t, 12)
	l := e.create(3, 1)
	f5 := e.filter(5)
	pa := e.preview(f5, l.ID, 100)
	pb := e.preview(f5, l.ID, 101)
	var a, b []int
	for _, s := range pa.Sample {
		a = append(a, s.ID)
	}
	for _, s := range pb.Sample {
		b = append(b, s.ID)
	}
	sort.Ints(a)
	sort.Ints(b)
	if fmt.Sprint(a) == fmt.Sprint(b) {
		t.Fatalf("the two checks must show different people: %v", a)
	}
	if _, err := e.c.UpdateList(l.ID, e.list(f5, pa.Seed, pa.Fingerprint, false)); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, e.pins(l.ID), a)
	if _, err := e.c.UpdateList(l.ID, e.list(f5, pb.Seed, pb.Fingerprint, false)); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, e.pins(l.ID), b)
	wantIDs(t, e.members(l.ID), b)
	if got := pickOfList(t, mustGet(t, e.c, l.ID)); got.Seed != pb.Seed {
		t.Fatalf("stored seed %d, want %d", got.Seed, pb.Seed)
	}
	// A save that carries no check keeps the pick (a rename).
	x := e.list(f5, 0, "", false)
	x.Name = "Renamed"
	if _, err := e.c.UpdateList(l.ID, x); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, e.pins(l.ID), b)
	// A check that no longer matches the people is refused whatever the saved rule is.
	e.db.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, b[0])
	if _, err := e.c.UpdateList(l.ID, e.list(f5, pb.Seed, pb.Fingerprint, false)); httpStatus(err) != http.StatusConflict {
		t.Fatalf("a stale check must be refused with 409, got %v", err)
	}
}

// A redraw that shares most people with the saved pick (20 of 30 twice always shares 10) keeps
// the shared rows and swaps the others: afterwards the stored people are exactly the new draw,
// each once, and the list reads them (the save no longer deletes and writes every row).
func TestDynamicPickRedrawKeepsSharedRows(t *testing.T) {
	e := newPickEnv(t, 30)
	l := e.create(20, 61)
	before := e.pins(l.ID)
	f := e.filter(20)
	p, err := e.c.PreviewDynamicPick(f, l.ID, 10, PickPreviewOptions{Seed: 62, Redraw: true})
	if err != nil {
		t.Fatal(err)
	}
	x := e.list(f, p.Seed, p.Fingerprint, true)
	x.Name = "Redrawn"
	got, err := e.c.UpdateList(l.ID, x)
	if err != nil {
		t.Fatal(err)
	}
	after := e.pins(l.ID)
	if pickOfList(t, got).Seed != 62 || len(after) != 20 {
		t.Fatalf("redraw: seed %d, %d rows", pickOfList(t, got).Seed, len(after))
	}
	for i := 1; i < len(after); i++ {
		if after[i] == after[i-1] {
			t.Fatalf("a person is stored twice: %v", after)
		}
	}
	shared, changed := 0, false
	for _, id := range after {
		if slices.Contains(before, id) {
			shared++
		} else {
			changed = true
		}
	}
	if shared < 10 || !changed {
		t.Fatalf("expected a partial overlap, shared %d of 20, changed %v", shared, changed)
	}
	// The draw is the seed's: a fresh preview of the saved list says the same people are stored.
	d, err := e.c.drawPick(context.Background(), e.c.q.AxmPickDynamic, string(*got.AxmFilter), l.ID, 20, 62)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int, 0, len(d.IDs))
	for _, id := range d.IDs {
		ids = append(ids, int(id))
	}
	wantIDs(t, after, ids)
	wantIDs(t, e.members(l.ID), after)
}

// A delete that runs while a save of the same list is under way waits for it (LST-101): the
// trash copy then holds the rule and the picks of that save, and the restored list's limit,
// its stored people and the people it reads agree. Before the delete took the row lock it copied
// the rule from before and the picks from after, and the restored list read six people under a
// limit of two.
func TestDynamicPickDeleteWaitsForSave(t *testing.T) {
	e := newPickEnv(t, 30)
	l := e.create(2, 61)
	f6 := e.filter(6)
	p, err := e.c.PreviewDynamicPick(f6, l.ID, 10, PickPreviewOptions{Seed: 62, Redraw: true})
	if err != nil {
		t.Fatal(err)
	}

	// A save in progress: its transaction holds the list row, and the redraw is written but not
	// committed.
	tx := e.db.MustBegin()
	defer tx.Rollback()
	tx.MustExec(`SELECT id FROM lists WHERE id=$1 FOR UPDATE`, l.ID)

	done := make(chan error, 1)
	go func() {
		_, err := e.c.TrashLists([]int{l.ID}, TrashActor{Username: "tester"})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the delete did not wait for the save: %v", err)
	case <-time.After(700 * time.Millisecond):
	}
	raw, _ := json.Marshal(func() DynamicFilter {
		g := f6
		g.Pick = &DynamicPick{N: 6, Seed: p.Seed, Matched: p.Matched, Picked: p.Picked}
		return g
	}())
	tx.MustExec(`UPDATE lists SET axm_filter=$2 WHERE id=$1`, l.ID, string(raw))
	tx.MustExec(`DELETE FROM axm_dynamic_picks WHERE list_id=$1`, l.ID)
	tx.MustExec(`INSERT INTO axm_dynamic_picks(list_id, subscriber_id) SELECT $1, UNNEST($2::INT[])`, l.ID, pq.Array(e.subs[:6]))
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the delete did not finish after the save committed")
	}

	if _, err := e.c.RestoreList(l.ID); err != nil {
		t.Fatal(err)
	}
	got, err := e.c.GetList(l.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	pick := pickOfList(t, got)
	if pick.N != 6 || pick.Seed != 62 || got.SubscriberCount != 6 {
		t.Fatalf("restored list: limit %d, seed %d, people %d", pick.N, pick.Seed, got.SubscriberCount)
	}
	wantIDs(t, e.pins(l.ID), e.subs[:6])
	wantIDs(t, e.members(l.ID), e.pins(l.ID))
}
