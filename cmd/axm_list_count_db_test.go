package main

import (
	"encoding/json"
	"testing"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/i18n"
)

// listCountBig is how many people the big list of TestListSubscriberCountBigList holds
// ("tens of thousands" in the LST-98 report: list 100 had 495,251). Several statuses are
// mixed so that a status-by-status sum counted again on top of the total shows up.
const listCountBig = 300000

// LST-98: GET /api/lists/:id returned twice the real count for an ordinary list, because
// GetList added the per-status counts on top of the SQL total, which already is their sum.
// The count must be the number of rows of subscriber_lists, in the core and in the JSON.
func TestListSubscriberCountBigList(t *testing.T) {
	e := newSendsEnv(t, 3)
	big := e.pfList("single", "")
	other := e.pfList("single", "")

	// 1/2 confirmed, 1/3 unconfirmed, the rest unsubscribed; one subscriber per membership.
	e.db.MustExec(`INSERT INTO subscribers (uuid, email, name, status)
		SELECT gen_random_uuid(), 'big'||g||'@example.invalid', 'Big', 'enabled' FROM generate_series(1, $1) g`, listCountBig)
	e.db.MustExec(`INSERT INTO subscriber_lists (subscriber_id, list_id, status)
		SELECT id, $1, (CASE WHEN row_number() OVER (ORDER BY id) % 6 IN (0,1,2) THEN 'confirmed'
			WHEN row_number() OVER (ORDER BY id) % 6 IN (3,4) THEN 'unconfirmed' ELSE 'unsubscribed' END)::subscription_status
		FROM subscribers WHERE email LIKE 'big%@example.invalid'`, big)
	// A few on another list, some of them also on the big one: lists must not mix.
	e.db.MustExec(`INSERT INTO subscriber_lists (subscriber_id, list_id, status)
		SELECT id, $1, 'confirmed' FROM subscribers WHERE email LIKE 'big%@example.invalid' ORDER BY id LIMIT 7`, other)
	e.db.MustExec(`REFRESH MATERIALIZED VIEW mat_list_subscriber_stats`)

	want := e.count(`SELECT COUNT(*) FROM subscriber_lists WHERE list_id = $1`, big)
	if want != listCountBig {
		t.Fatalf("setup: %d rows, want %d", want, listCountBig)
	}

	list, err := e.core.GetList(big, "")
	if err != nil {
		t.Fatal(err)
	}
	if list.SubscriberCount != want {
		t.Fatalf("GetList subscriber_count = %d, want %d", list.SubscriberCount, want)
	}
	sum := 0
	for _, n := range list.SubscriberCounts {
		sum += n
	}
	if sum != want || len(list.SubscriberCounts) != 3 {
		t.Fatalf("subscriber_statuses %v sum to %d, want %d over 3 statuses", list.SubscriberCounts, sum, want)
	}

	// The list screen reads the same value.
	rows, _, err := e.core.QueryLists("", "", "", "", nil, "", "", true, nil, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]int{}
	for _, l := range rows {
		seen[l.ID] = l.SubscriberCount
	}
	if seen[big] != want || seen[other] != 7 {
		t.Fatalf("QueryLists counts %v, want %d for list %d and 7 for list %d", seen, want, big, other)
	}

	// And so does the HTTP answer, as JSON (what the API consumers read).
	a := &App{core: e.core, i18n: &i18n.I18n{}}
	admin := auth.User{UserRoleID: auth.SuperAdminRoleID}
	code, data := drawCall(t, a.GetList, "GET", "/api/lists/"+itoa(big), itoa(big), "", admin)
	if code != 200 {
		t.Fatalf("GET /api/lists/%d: %d", big, code)
	}
	var got int
	if err := json.Unmarshal(data["subscriber_count"], &got); err != nil || got != want {
		t.Fatalf("API subscriber_count = %s (%v), want %d", data["subscriber_count"], err, want)
	}
	statuses := map[string]int{}
	if err := json.Unmarshal(data["subscriber_statuses"], &statuses); err != nil {
		t.Fatal(err)
	}
	sum = 0
	for _, n := range statuses {
		sum += n
	}
	if sum != want {
		t.Fatalf("API subscriber_statuses %v sum to %d, want %d", statuses, sum, want)
	}
}

// Small lists: none, one, and one with a mix of statuses.
func TestListSubscriberCountSmallLists(t *testing.T) {
	e := newSendsEnv(t, 3) // e.listID: 3 confirmable + one blocklisted + one unsubscribed = 5 memberships
	empty := e.pfList("single", "")
	one := e.pfList("single", "")
	e.pfSub("enabled", "x", map[int]string{one: "confirmed"})
	e.db.MustExec(`REFRESH MATERIALIZED VIEW mat_list_subscriber_stats`)

	for _, c := range []struct{ id, want int }{{empty, 0}, {one, 1}, {e.listID, 5}} {
		l, err := e.core.GetList(c.id, "")
		if err != nil {
			t.Fatal(err)
		}
		if l.SubscriberCount != c.want {
			t.Fatalf("list %d: subscriber_count = %d, want %d", c.id, l.SubscriberCount, c.want)
		}
	}
}
