package core

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"testing"
)

// The excluded-count query of the dynamic list preview (LST-101 rewrote it from one question per
// matching subscriber to sets joined once, so a check over 400,000 people takes under two seconds).
// This is the earlier form, kept as the reference: both must give the same four counts on the
// same people, for every shape of rule.
const excludedCountsPerSubscriber = `WITH f AS (
    SELECT $1::JSONB->>'version' = '2' AS v2, $1::JSONB->'conditions' = '[]'::JSONB AS none,
        CASE WHEN $1::JSONB->>'version' = '2' THEN jsonb_set($1::JSONB, '{version}', '1'::JSONB) ELSE $1::JSONB END AS j,
        CASE WHEN $1::JSONB->>'version' = '2' THEN COALESCE($1::JSONB->'exclude'->'lists', '[]'::JSONB) ELSE '[]'::JSONB END AS excl
),
c AS (
    SELECT s.status = 'blocklisted' AS blocked,
        EXISTS (
            SELECT 1 FROM subscriber_lists sl JOIN lists l ON l.id = sl.list_id
            WHERE sl.subscriber_id = s.id AND l.axm_filter IS NULL
                AND ($1::JSONB->'base'->>'type' = 'all' OR
                    ($1::JSONB->'base'->>'type' = 'lists' AND
                        COALESCE($1::JSONB->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
                AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed'
                    ELSE sl.status != 'unsubscribed' END
        ) AS valid,
        $2::INT IS NOT NULL AND EXISTS (
            SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = s.id
                AND ex.list_id = $2::INT AND ex.status = 'unsubscribed'
        ) AS opted_out,
        EXISTS (
            SELECT 1 FROM subscriber_lists xl WHERE xl.subscriber_id = s.id
                AND f.excl @> to_jsonb(xl.list_id)
        ) AS on_exclude
    FROM subscribers s CROSS JOIN f
    WHERE (f.none OR axm_filter_match(s.attribs, f.j))
        AND EXISTS (
            SELECT 1 FROM subscriber_lists sl JOIN lists l ON l.id = sl.list_id
            WHERE sl.subscriber_id = s.id AND l.axm_filter IS NULL
                AND ($1::JSONB->'base'->>'type' = 'all' OR
                    ($1::JSONB->'base'->>'type' = 'lists' AND
                        COALESCE($1::JSONB->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
        )
)
SELECT COUNT(*) FILTER (WHERE blocked) AS blocklisted,
    COUNT(*) FILTER (WHERE NOT blocked AND NOT valid) AS unsubscribed,
    COUNT(*) FILTER (WHERE NOT blocked AND valid AND opted_out) AS opted_out,
    COUNT(*) FILTER (WHERE NOT blocked AND valid AND NOT opted_out AND on_exclude) AS exclude_list
FROM c`

type excludedCounts struct {
	Blocklisted  int `db:"blocklisted"`
	Unsubscribed int `db:"unsubscribed"`
	OptedOut     int `db:"opted_out"`
	ExcludeList  int `db:"exclude_list"`
}

func TestDynamicDBExcludedCountsMatchPerSubscriberForm(t *testing.T) {
	db, q, _ := dynamicTestDB(t)
	single := testList(db, nil, "single")
	double := testList(db, nil, "double")
	other := testList(db, nil, "single")
	exA := testList(db, nil, "single")
	exB := testList(db, nil, "double")
	// A list ID of ten digits is in the range of the ID column and must count as an exclude list.
	exC := testList(db, nil, "single")
	db.MustExec(`UPDATE lists SET id=1000000000 WHERE id=$1`, exC)
	exC = 1000000000
	pro := func() *string { s := "pro"; return &s }()
	base := DynamicFilter{Version: 1, Base: DynamicBase{Type: "lists", Lists: []int{single, double}}, Match: "all",
		Conditions: []DynamicCondition{{Key: "plan", Op: "eq", Value: pro}}}
	raw, _ := json.Marshal(base)
	dynamic := testList(db, string(raw), "single")

	// Many people with every mix of status and subscription, from a fixed seed.
	rng := rand.New(rand.NewSource(101))
	statuses := []string{"enabled", "enabled", "enabled", "blocklisted"}
	subStatuses := []string{"unconfirmed", "confirmed", "unsubscribed"}
	lists := []int{single, double, other, exA, exB, exC, dynamic}
	for i := 0; i < 400; i++ {
		plan := "pro"
		if rng.Intn(4) == 0 {
			plan = "free"
		}
		status := statuses[rng.Intn(len(statuses))]
		id := testSub(db, fmt.Sprintf(`{"plan":%q}`, plan), "enabled")
		for _, l := range lists {
			if rng.Intn(3) != 0 {
				continue
			}
			st := subStatuses[rng.Intn(len(subStatuses))]
			if l == dynamic {
				st = "unsubscribed"
			}
			db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,$3)`, id, l, st)
		}
		// Blocked after its rows are written (a blocklisted person gets no new rows, LST-112).
		if status == "blocklisted" {
			db.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, id)
		}
	}

	v2 := func(f DynamicFilter, exclude ...int) DynamicFilter {
		f.Version = 2
		f.Exclude = &DynamicExclude{Lists: exclude}
		return f
	}
	all := base
	all.Base = DynamicBase{Type: "all"}
	noConditions := v2(base, exA)
	noConditions.Conditions = []DynamicCondition{}
	filters := map[string]DynamicFilter{
		"v1 lists": base,
		"v1 all":   all,
		"v2 one exclude list":  v2(base, exA),
		"v2 two exclude lists": v2(base, exA, exB),
		"v2 ten-digit exclude": v2(base, exC),
		"v2 all, exclude":      v2(all, exB),
		"v2 no conditions":     noConditions,
		"v2 empty exclude":     v2(base),
	}
	for name, f := range filters {
		j, _ := json.Marshal(f)
		for _, listID := range []any{nil, dynamic} {
			var old, now excludedCounts
			if err := db.Get(&old, excludedCountsPerSubscriber, string(j), listID); err != nil {
				t.Fatalf("%s: reference: %v", name, err)
			}
			if err := db.Get(&now, q["axm-preview-dynamic-excluded"], string(j), listID); err != nil {
				t.Fatalf("%s: query: %v", name, err)
			}
			if old != now {
				t.Fatalf("%s (list %v): per-subscriber form %+v, joined sets %+v", name, listID, old, now)
			}
			if old.Blocklisted+old.Unsubscribed == 0 {
				t.Fatalf("%s: the data must exercise the counts: %+v", name, old)
			}
			if name == "v2 ten-digit exclude" && old.ExcludeList == 0 {
				t.Fatalf("%s: the exclude list must take people out: %+v", name, old)
			}
		}
	}
}
