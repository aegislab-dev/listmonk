package core

import (
	"sort"
	"testing"
)

// LST-105: the expression a user writes for an advanced search is one condition among others
// (list, subscription status, search text, the export cursor). An expression with an OR in it
// must not let its right side get out of the others. Each test below is the smallest case
// where a query statement gave a different answer before the expression was put in parentheses.

// scopeEnv is the bulk environment with two more people who live in Busan:
//
//	seoul     list A, confirmed, Seoul        busanB     list B, confirmed, Busan
//	busan     list A, unconfirmed, Busan      busanLoose no list, Busan
//	other     list B, confirmed, Seoul        loose      no list, Seoul
type scopeEnv struct {
	*bulkEnv
	busanB, busanLoose int
}

func newScopeEnv(t *testing.T) *scopeEnv {
	e := &scopeEnv{bulkEnv: newBulkEnv(t)}
	e.busanB = e.subs(e.listB, 1, "confirmed", `{"city":"Busan"}`)[0]
	e.busanLoose = testSub(e.db, `{"city":"Busan"}`, "enabled")
	return e
}

// seoulOrBusan has an OR at the top: its right side alone says nothing about any list.
const seoulOrBusan = `subscribers.attribs->>'city' = 'Seoul' OR subscribers.attribs->>'city' = 'Busan'`

func sorted(ids []int) []int {
	out := append([]int{}, ids...)
	sort.Ints(out)
	return out
}

// query-subscribers and its count (one list), axm-query-subscribers-multi and its count (more).
func TestSQLExpScopeSearch(t *testing.T) {
	e := newScopeEnv(t)

	for _, tc := range []struct {
		name   string
		lists  []int
		status string
		exp    string
		want   []int
	}{
		// Before: seoul, busan, and every Busan person on any list or none.
		{"one list", []int{e.listA}, "", seoulOrBusan, []int{e.seoul, e.busan}},
		// Before: also busanLoose, who is on no list at all.
		{"two lists", []int{e.listA, e.listB}, "", seoulOrBusan, []int{e.seoul, e.busan, e.other, e.busanB}},
		// Before: busan (unconfirmed) and the Busan people elsewhere came back too.
		{"subscription status", []int{e.listA}, "confirmed", seoulOrBusan, []int{e.seoul}},
	} {
		got, total, err := e.c.QuerySubscribers("", tc.exp, tc.lists, tc.status, "", "", 0, 0)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		ids := []int{}
		for _, s := range got {
			ids = append(ids, s.ID)
		}
		want := sorted(tc.want)
		if g := sorted(ids); !equalInts(g, want) {
			t.Errorf("%s: rows %v, want %v", tc.name, g, want)
		}
		if total != len(want) {
			t.Errorf("%s: total %d, want %d", tc.name, total, len(want))
		}
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// query-subscribers-for-export. The cursor (id > last ID) is one of the conditions an OR used to
// get out of, so the export gave the same rows again and never came to an end.
func TestSQLExpScopeExportEnds(t *testing.T) {
	e := newScopeEnv(t)
	next, err := e.c.ExportSubscribers("", seoulOrBusan, nil, []int{e.listA}, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	got := []int{}
	for i := 0; ; i++ {
		if i > 5 {
			t.Fatalf("the export did not end, rows so far %v", got)
		}
		rows, err := next()
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			got = append(got, r.ID)
		}
	}
	if want := sorted([]int{e.seoul, e.busan}); !equalInts(sorted(got), want) {
		t.Fatalf("export rows %v, want %v", sorted(got), want)
	}
}

// query-subscribers-template: the people a bulk action reaches.
func TestSQLExpScopeBulkTargets(t *testing.T) {
	t.Run("blocklist", func(t *testing.T) {
		e := newScopeEnv(t)
		if err := e.c.BlocklistSubscribersByQuery("", seoulOrBusan, []int{e.listA}, ""); err != nil {
			t.Fatal(err)
		}
		// Before: every Busan person was blocklisted too.
		wantIDs(t, e.blocked(), sorted([]int{e.seoul, e.busan}))
	})
	t.Run("add to a list", func(t *testing.T) {
		e := newScopeEnv(t)
		if err := e.c.AddSubscriptionsByQuery("", seoulOrBusan, []int{e.listA}, []int{e.target}, "confirmed", ""); err != nil {
			t.Fatal(err)
		}
		wantIDs(t, e.on(e.target, ""), sorted([]int{e.seoul, e.busan}))
	})
	t.Run("delete with a status", func(t *testing.T) {
		e := newScopeEnv(t)
		if err := e.c.DeleteSubscribersByQuery("", seoulOrBusan, []int{e.listA}, "unconfirmed"); err != nil {
			t.Fatal(err)
		}
		// Only busan is unconfirmed on list A. Before: the other Busan people went too.
		wantIDs(t, e.allSubs(), sorted([]int{e.seoul, e.other, e.loose, e.busanB, e.busanLoose}))
	})
}

// A condition with a -- note on a line of its own keeps working. The statement texts are one
// line each (goyesql joins the lines of a statement with a space), so a note at the very end of
// the expression has always swallowed the rest of the statement and failed; that is not tested.
// This passes before the change too.
func TestSQLExpScopeNoteInsideExpression(t *testing.T) {
	e := newScopeEnv(t)
	const noted = "subscribers.attribs->>'city' = 'Seoul' -- a note\n AND TRUE"
	for _, tc := range []struct {
		lists []int
		want  []int
	}{
		{[]int{e.listA}, []int{e.seoul}},
		{[]int{e.listA, e.listB}, []int{e.seoul, e.other}},
	} {
		got, total, err := e.c.QuerySubscribers("", noted, tc.lists, "", "", "", 0, 0)
		if err != nil {
			t.Fatalf("%v: %v", tc.lists, err)
		}
		ids := []int{}
		for _, s := range got {
			ids = append(ids, s.ID)
		}
		if !equalInts(sorted(ids), sorted(tc.want)) || total != len(tc.want) {
			t.Errorf("%v: rows %v, total %d, want %v", tc.lists, sorted(ids), total, tc.want)
		}
	}
	if err := e.c.BlocklistSubscribersByQuery("", noted, []int{e.listA}, ""); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, e.blocked(), []int{e.seoul})
}

// An expression joined to a dynamic list's own condition was in parentheses already.
func TestSQLExpScopeDynamicList(t *testing.T) {
	e := newScopeEnv(t)
	dynamic := testList(e.db, bulkCityFilter(e.listA, "Seoul"), "single")
	if err := e.c.BlocklistSubscribersByQuery("", seoulOrBusan, []int{dynamic}, ""); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, e.blocked(), []int{e.seoul})
}
