package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
)

// LST-99: subscribers per country on the dashboard. The numbers are the ones the rest of the
// product shows: the list screen and GET /api/lists/:id for a list (LST-98), the dashboard
// counts for everybody.

// countryBig is the size of the big list; it divides by 20, so every kind of country value below
// has the same number of rows before the ten FI.
const countryBig = 300000

// countryFixture fills a static list with countryBig subscribers whose country is, by the rest of
// g divided by 20: 0-7 "US", 8-11 "KR", 12 " us ", 13 "kr", 14 "", 15 no key, 16 a name, 17 a
// 126-character text, 18 "UK", 19 JSON null. The first ten become "FI". Statuses are mixed.
func countryFixture(e *sendsEnv) (big, other int) {
	big = e.pfList("single", "")
	other = e.pfList("single", "")
	e.db.MustExec(`INSERT INTO subscribers (uuid, email, name, status, attribs)
		SELECT gen_random_uuid(), 'cty'||g||'@country.invalid', 'C',
			(CASE WHEN g % 53 = 0 THEN 'enabled' WHEN g % 31 = 0 THEN 'disabled' ELSE 'enabled' END)::subscriber_status,
			(CASE WHEN g % 20 < 8 THEN '{"country":"US"}'
				WHEN g % 20 < 12 THEN '{"country":"KR"}'
				WHEN g % 20 = 12 THEN '{"country":" us "}'
				WHEN g % 20 = 13 THEN '{"country":"kr"}'
				WHEN g % 20 = 14 THEN '{"country":""}'
				WHEN g % 20 = 15 THEN '{}'
				WHEN g % 20 = 16 THEN '{"country":"Seoul, Korea"}'
				WHEN g % 20 = 17 THEN jsonb_build_object('country', repeat('longvalue', 14))::TEXT
				WHEN g % 20 = 18 THEN '{"country":"UK"}'
				ELSE '{"country":null}' END)::jsonb
		FROM generate_series(1, $1) g`, countryBig)
	e.db.MustExec(`UPDATE subscribers SET attribs = '{"country":"FI"}' WHERE id IN
		(SELECT id FROM subscribers WHERE email LIKE 'cty%@country.invalid' ORDER BY id LIMIT 10)`)
	e.db.MustExec(`INSERT INTO subscriber_lists (subscriber_id, list_id, status)
		SELECT id, $1, (CASE WHEN row_number() OVER (ORDER BY id) % 6 IN (0,1,2) THEN 'confirmed'
			WHEN row_number() OVER (ORDER BY id) % 6 IN (3,4) THEN 'unconfirmed' ELSE 'unsubscribed' END)::subscription_status
		FROM subscribers WHERE email LIKE 'cty%@country.invalid'`, big)
	e.db.MustExec(`INSERT INTO subscriber_lists (subscriber_id, list_id, status)
		SELECT id, $1, 'confirmed' FROM subscribers WHERE email LIKE 'cty%@country.invalid' ORDER BY id LIMIT 7`, other)
	// Every 53rd is blocklisted, after the rows are written (a blocklisted person gets no new rows, LST-112).
	e.db.MustExec(`UPDATE subscribers SET status = 'blocklisted' WHERE email LIKE 'cty%@country.invalid'
		AND (substring(email from 4 for position('@' in email) - 4))::INT % 53 = 0`)
	e.db.MustExec(`REFRESH MATERIALIZED VIEW mat_list_subscriber_stats`)
	return big, other
}

func (e *teamsEnv) countries(user auth.User, query string) (int, models.CountryCounts, string) {
	e.t.Helper()
	code, data := e.call(e.a.GetDashboardCountries, user, "GET", "/api/dashboard/countries"+query, "", "")
	var out models.CountryCounts
	if code == http.StatusOK {
		if err := json.Unmarshal(data, &out); err != nil {
			e.t.Fatalf("%s: %v: %s", query, err, data)
		}
	}
	return code, out, string(data)
}

func countryRow(c models.CountryCounts, key string) (models.CountryRow, bool) {
	for _, r := range c.Rows {
		if r.Key == key {
			return r, true
		}
	}
	return models.CountryRow{}, false
}

func countryKeys(c models.CountryCounts) []string {
	out := []string{}
	for _, r := range c.Rows {
		out = append(out, r.Key)
	}
	return out
}

func countryRowSum(c models.CountryCounts) int {
	n := 0
	for _, r := range c.Rows {
		n += r.Total
	}
	return n
}

// statusCounts reads a status → number map with a query that returns two columns.
func (e *sendsEnv) statusCounts(query string, args ...any) map[string]int {
	e.t.Helper()
	rows, err := e.db.Queryx(query, args...)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			e.t.Fatal(err)
		}
		out[s] = n
	}
	return out
}

// A big ordinary list: the rows add up to what the list screen and GET /api/lists/:id show (not
// double), every kind of value lands where it belongs, and no text of a value leaves the server.
func TestCountriesStaticBigList(t *testing.T) {
	e := newAuditEnv(t)
	big, other := countryFixture(e.sendsEnv)
	admin := e.as(e.admin)

	code, out, raw := e.countries(admin, "?list_id="+itoa(big))
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if out.Basis != models.CountryBasisSubscriptions || out.ListID != big || out.Dynamic || out.ListName == "" || out.ListStatus != "active" || out.ComputedAt.IsZero() {
		t.Fatalf("head: %+v", out)
	}

	want := e.count(`SELECT COUNT(*) FROM subscriber_lists WHERE list_id = $1`, big)
	if want != countryBig {
		t.Fatalf("setup: %d rows", want)
	}
	if out.Total != want || countryRowSum(out) != want {
		t.Fatalf("total %d, rows add up to %d, want %d (the list's subscriptions)", out.Total, countryRowSum(out), want)
	}
	list, err := e.core.GetList(big, "")
	if err != nil || list.SubscriberCount != want {
		t.Fatalf("GetList: %v %d, want %d", err, list.SubscriberCount, want)
	}
	lists, _, err := e.core.QueryLists("", "", "", "", nil, "", "", true, nil, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lists {
		if l.ID == big && l.SubscriberCount != want {
			t.Fatalf("QueryLists %d, want %d", l.SubscriberCount, want)
		}
	}

	// By construction of the fixture (every residue of g % 20 has 15,000 rows; ten became FI).
	for key, n := range map[string]int{"US": 134993, "KR": 74997, "FI": 10, "UK": 15000, models.CountryInvalid: 30000, models.CountryUnspecified: 45000} {
		r, ok := countryRow(out, key)
		if !ok || r.Total != n {
			t.Errorf("row %q = %+v (%v), want %d", key, r, ok, n)
		}
	}
	if got, want := strings.Join(countryKeys(out), ","), "US,KR,UK,FI,"+models.CountryInvalid+","; got != want {
		t.Errorf("rows in the order %s, want %s", got, want)
	}
	for _, text := range []string{"Seoul", "longvalue", "Korea"} {
		if strings.Contains(raw, text) {
			t.Errorf("the answer carries the text of a value (%q)", text)
		}
	}

	// The statuses: every row, and the whole, against the same counts made by the database.
	us, _ := countryRow(out, "US")
	wantUS := e.statusCounts(`SELECT sl.status::TEXT, COUNT(*) FROM subscriber_lists sl JOIN subscribers s ON s.id = sl.subscriber_id
		WHERE sl.list_id = $1 AND UPPER(BTRIM(s.attribs->>'country')) = 'US' GROUP BY 1`, big)
	for _, st := range []string{"confirmed", "unconfirmed", "unsubscribed"} {
		if us.ByStatus[st] != wantUS[st] {
			t.Errorf("US %s = %d, want %d", st, us.ByStatus[st], wantUS[st])
		}
	}
	whole := e.statusCounts(`SELECT status::TEXT, COUNT(*) FROM subscriber_lists WHERE list_id = $1 GROUP BY 1`, big)
	for _, st := range []string{"confirmed", "unconfirmed", "unsubscribed"} {
		if out.ByStatus[st] != whole[st] {
			t.Errorf("all %s = %d, want %d", st, out.ByStatus[st], whole[st])
		}
	}

	// Asked again: the kept answer.
	_, again, _ := e.countries(admin, "?list_id="+itoa(big))
	if !again.ComputedAt.Equal(out.ComputedAt) {
		t.Errorf("a second request counted again (%v, %v)", out.ComputedAt, again.ComputedAt)
	}

	// Another list is its own scope.
	_, small, _ := e.countries(admin, "?list_id="+itoa(other))
	if small.Total != 7 || countryRowSum(small) != 7 {
		t.Errorf("small list: %d", small.Total)
	}
}

// All subscribers: the sum is the subscriber total of the dashboard counts.
func TestCountriesOverall(t *testing.T) {
	e := newAuditEnv(t)
	countryFixture(e.sendsEnv)
	admin := e.as(e.admin)
	code, out, _ := e.countries(admin, "")
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	want := e.count(`SELECT COUNT(*) FROM subscribers`)
	if out.Total != want || countryRowSum(out) != want || out.ListID != 0 || out.ListName != "" || out.Basis != models.CountryBasisSubscribers {
		t.Fatalf("overall %+v, want %d subscribers", out, want)
	}
	raw, err := e.core.GetDashboardCounts()
	if err != nil {
		t.Fatal(err)
	}
	var counts struct {
		Subscribers struct {
			Total       int `json:"total"`
			Blocklisted int `json:"blocklisted"`
		} `json:"subscribers"`
	}
	if err := json.Unmarshal(raw, &counts); err != nil {
		t.Fatal(err)
	}
	if counts.Subscribers.Total != out.Total || counts.Subscribers.Blocklisted != out.ByStatus["blocklisted"] {
		t.Fatalf("dashboard counts %+v, countries %d / blocklisted %d", counts, out.Total, out.ByStatus["blocklisted"])
	}
	whole := e.statusCounts(`SELECT status::TEXT, COUNT(*) FROM subscribers GROUP BY 1`)
	for _, st := range []string{"enabled", "disabled", "blocklisted"} {
		if out.ByStatus[st] != whole[st] {
			t.Errorf("%s = %d, want %d", st, out.ByStatus[st], whole[st])
		}
	}
	// Two characters but not in ISO 3166 (UK) is counted as the code it is.
	if r, ok := countryRow(out, "UK"); !ok || r.Total != 15000 {
		t.Errorf("UK = %+v", r)
	}
}

// An answer is kept until an import ends (the reset); with nobody there it is an empty list, not an error.
func TestCountriesKeptAndEmpty(t *testing.T) {
	e := newAuditEnv(t)
	admin := e.as(e.admin)
	_, first, _ := e.countries(admin, "")
	e.addSub("enabled", "confirmed")
	_, second, _ := e.countries(admin, "")
	if second.Total != first.Total || !second.ComputedAt.Equal(first.ComputedAt) {
		t.Fatalf("a new subscriber showed up before the answer expired: %d then %d", first.Total, second.Total)
	}
	e.core.ResetCountryCounts()
	if _, third, _ := e.countries(admin, ""); third.Total != first.Total+1 {
		t.Fatalf("after the reset %d, want %d", third.Total, first.Total+1)
	}

	e.db.MustExec(`DELETE FROM subscribers`)
	e.core.ResetCountryCounts()
	code, empty, raw := e.countries(admin, "")
	if code != http.StatusOK || empty.Total != 0 || len(empty.Rows) != 0 || empty.ComputedAt.IsZero() || !strings.Contains(raw, `"rows":[]`) {
		t.Fatalf("nobody: %d %s", code, raw)
	}
}

// An archived list can be counted, and is offered by the selector.
func TestCountriesArchivedList(t *testing.T) {
	e := newAuditEnv(t)
	big, _ := countryFixture(e.sendsEnv)
	e.db.MustExec(`UPDATE lists SET status = 'archived' WHERE id = $1`, big)
	admin := e.as(e.admin)
	code, out, _ := e.countries(admin, "?list_id="+itoa(big))
	if code != http.StatusOK || out.ListStatus != "archived" || out.Total != countryBig {
		t.Fatalf("archived list: %d %+v", code, out.Total)
	}
	var choices struct {
		Overall bool                 `json:"overall"`
		Lists   []models.CountryList `json:"lists"`
	}
	code, data := e.call(e.a.GetDashboardCountryLists, admin, "GET", "/api/dashboard/countries/lists", "", "")
	if code != http.StatusOK {
		t.Fatalf("choices: %d", code)
	}
	json.Unmarshal(data, &choices)
	found := false
	for _, l := range choices.Lists {
		found = found || (l.ID == big && l.Status == "archived")
	}
	if !found || !choices.Overall {
		t.Fatalf("the selector lacks the archived list: %+v", choices)
	}
}

// Blanks around a code are ignored whatever they are (space, tab, line break); a value of blanks
// only is no value. A list id the database column cannot hold is bad input, not a server error.
func TestCountriesBlanksAndIds(t *testing.T) {
	e := newAuditEnv(t)
	list := e.pfList("single", "")
	e.db.MustExec(`INSERT INTO subscribers (uuid, email, name, status, attribs)
		SELECT gen_random_uuid(), 'blank'||i||'@country.invalid', 'B', 'enabled', a::jsonb
		FROM (VALUES (1, jsonb_build_object('country', E'\t us\n')::TEXT), (2, jsonb_build_object('country', E'\t\n \r')::TEXT),
			(3, jsonb_build_object('country', E'\f KR \v')::TEXT), (4, '{"country":"U S"}')) v(i, a)`)
	e.db.MustExec(`INSERT INTO subscriber_lists (subscriber_id, list_id, status)
		SELECT id, $1, 'confirmed' FROM subscribers WHERE email LIKE 'blank%@country.invalid'`, list)
	admin := e.as(e.admin)
	code, out, raw := e.countries(admin, "?list_id="+itoa(list))
	got := map[string]int{}
	for _, r := range out.Rows {
		got[r.Key] = r.Total
	}
	if code != http.StatusOK || got["US"] != 1 || got["KR"] != 1 || got[""] != 1 || got["__invalid__"] != 1 || out.Total != 4 {
		t.Fatalf("blanks: %d %v %s", code, got, raw)
	}
	for _, q := range []string{"?list_id=2147483648", "?list_id=99999999999999999999", "?list_id=abc", "?list_id=-1", "?list_id=1.5"} {
		if code, _, _ := e.countries(admin, q); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", q, code)
		}
	}
	if code, _, _ := e.countries(admin, "?list_id=2147483647"); code != http.StatusNotFound {
		t.Errorf("the largest id: %d, want 404", code)
	}
}

// A dynamic list is counted as the list screen counts it: the current members only.
func TestCountriesDynamicList(t *testing.T) {
	e := newAuditEnv(t)
	base := e.pfList("double", "")
	excluded := e.pfList("single", "")
	dyn := e.pfList("single", dynFilter(base))
	add := func(status, country string, m map[int]string) int {
		id := e.pfSub(status, "pro", m)
		if country != "none" {
			e.db.MustExec(`UPDATE subscribers SET attribs = attribs || jsonb_build_object('country', $2::TEXT) WHERE id = $1`, id, country)
		}
		return id
	}
	add("enabled", "US", map[int]string{base: "confirmed"})
	add("enabled", "KR", map[int]string{base: "confirmed"})
	add("enabled", "none", map[int]string{base: "confirmed"})
	add("enabled", "US", map[int]string{base: "unconfirmed"})                    // double opt-in, not confirmed
	add("blocklisted", "US", map[int]string{base: "confirmed"})                  // blocklisted
	add("enabled", "US", map[int]string{base: "confirmed", dyn: "unsubscribed"}) // left this list
	add("enabled", "US", map[int]string{excluded: "confirmed"})                  // not on the base
	e.db.MustExec(`REFRESH MATERIALIZED VIEW mat_list_subscriber_stats`)

	admin := e.as(e.admin)
	code, out, _ := e.countries(admin, "?list_id="+itoa(dyn))
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	list, err := e.core.GetList(dyn, "")
	if err != nil || list.SubscriberCount != 3 {
		t.Fatalf("the list screen counts %d (%v), want 3", list.SubscriberCount, err)
	}
	if out.Total != 3 || countryRowSum(out) != 3 || !out.Dynamic || out.Basis != models.CountryBasisDynamic || len(out.ByStatus) != 0 {
		t.Fatalf("dynamic list: %+v", out)
	}
	for key, n := range map[string]int{"US": 1, "KR": 1, models.CountryUnspecified: 1} {
		if r, ok := countryRow(out, key); !ok || r.Total != n || len(r.ByStatus) != 0 {
			t.Errorf("row %q = %+v", key, r)
		}
	}
}

// A deleted list is a 404 whatever the cache holds, and a restored one counts again.
func TestCountriesTrashedAndRestoredList(t *testing.T) {
	e := newAuditEnv(t)
	l := e.pfList("single", "")
	for i := 0; i < 40; i++ {
		id := e.addSub("enabled", "confirmed")
		e.db.MustExec(`DELETE FROM subscriber_lists WHERE subscriber_id = $1`, id)
		e.db.MustExec(`INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES ($1, $2, 'confirmed')`, id, l)
		e.db.MustExec(`UPDATE subscribers SET attribs = '{"country":"JP"}' WHERE id = $1`, id)
	}
	admin := e.as(e.admin)
	code, before, _ := e.countries(admin, "?list_id="+itoa(l))
	if code != http.StatusOK || before.Total != 40 {
		t.Fatalf("before: %d %d", code, before.Total)
	}
	if _, err := e.core.TrashLists([]int{l}, core.TrashActor{}); err != nil {
		t.Fatal(err)
	}
	code, gone, raw := e.countries(admin, "?list_id="+itoa(l))
	if code != http.StatusNotFound || gone.Total != 0 || raw != "" {
		t.Fatalf("a trashed list: %d %s", code, raw)
	}
	if _, err := e.core.RestoreList(l); err != nil {
		t.Fatal(err)
	}
	code, back, _ := e.countries(admin, "?list_id="+itoa(l))
	if code != http.StatusOK || back.Total != 40 || back.ListName == "" {
		t.Fatalf("restored: %d %+v", code, back)
	}
	if r, ok := countryRow(back, "JP"); !ok || r.Total != 40 {
		t.Fatalf("restored rows: %+v", back.Rows)
	}
	// Deleted for good (not through the trash): also gone, also when the answer is kept.
	if err := e.core.DeleteList(l); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := e.countries(admin, "?list_id="+itoa(l)); code != http.StatusNotFound {
		t.Fatalf("a deleted list: %d", code)
	}
}

// Who may count what: all subscribers for the roles of the company-wide dashboard, and the lists a
// user may read; a user without either gets nothing.
func TestCountriesPermissions(t *testing.T) {
	e := newAuditEnv(t)
	role := func(name string, perms ...string) int {
		var id int
		e.get(&id, `INSERT INTO roles(type,name,permissions) VALUES('user',$1,$2) RETURNING id`, name, pq.StringArray(append([]string{}, perms...)))
		return id
	}
	user := func(name string, roleID int) auth.User {
		var id int
		e.get(&id, `INSERT INTO users(username,email,name,user_role_id,list_role_id,status,type) VALUES($1,$1||'@example.invalid',$1,$2,NULL,'enabled','user') RETURNING id`, name, roleID)
		return e.as(id)
	}
	archived := e.pfList("single", "")
	e.db.MustExec(`UPDATE lists SET status = 'archived' WHERE id = $1`, archived)

	type want struct {
		overall   bool
		lists     []string // names the selector offers (the Synthetic list is left out)
		overallOK bool
		ownList   int // status of list A1
		otherList int // status of list B1
		forbidden bool
	}
	choices := func(u auth.User) (int, bool, []string) {
		code, data := e.call(e.a.GetDashboardCountryLists, u, "GET", "/api/dashboard/countries/lists", "", "")
		var c struct {
			Overall bool                 `json:"overall"`
			Lists   []models.CountryList `json:"lists"`
		}
		json.Unmarshal(data, &c)
		names := []string{}
		for _, l := range c.Lists {
			if l.Name != "Synthetic" && !strings.HasPrefix(l.Name, "L") {
				names = append(names, l.Name)
			}
		}
		return code, c.Overall, names
	}
	status := func(u auth.User, listID int) int {
		q := ""
		if listID > 0 {
			q = "?list_id=" + itoa(listID)
		}
		code, _, _ := e.countries(u, q)
		return code
	}
	has := func(names []string, n string) bool {
		for _, x := range names {
			if x == n {
				return true
			}
		}
		return false
	}

	// Nobody.
	nobody := user("nobody", role("nobody"))
	if code, _, _ := choices(nobody); code != http.StatusForbidden {
		t.Errorf("nobody, selector: %d", code)
	}
	if status(nobody, 0) != http.StatusForbidden || status(nobody, e.aList) != http.StatusForbidden {
		t.Errorf("nobody counted something")
	}

	// A list role with list:get on A1 only.
	plain := e.as(e.plain)
	code, overall, names := choices(plain)
	if code != http.StatusOK || overall || len(names) != 1 || names[0] != "A1" {
		t.Errorf("own-list role: %d overall=%v lists=%v", code, overall, names)
	}
	if status(plain, e.aList) != http.StatusOK || status(plain, e.bList) != http.StatusForbidden || status(plain, 0) != http.StatusForbidden {
		t.Errorf("own-list role: A1 %d, B1 %d, all %d", status(plain, e.aList), status(plain, e.bList), status(plain, 0))
	}

	// A team member sees the lists of the team.
	ua := e.as(e.ua)
	_, overall, names = choices(ua)
	if overall || !has(names, "A1") || has(names, "B1") || has(names, "Plain") {
		t.Errorf("team member: overall=%v lists=%v", overall, names)
	}
	if status(ua, e.aList) != http.StatusOK || status(ua, e.bList) != http.StatusForbidden {
		t.Errorf("team member: A1 %d, B1 %d", status(ua, e.aList), status(ua, e.bList))
	}

	// A role of the company-wide dashboard without list permission counts everybody, no list.
	camps := user("camps", role("camps", "campaigns:get_all"))
	code, overall, names = choices(camps)
	if code != http.StatusOK || !overall || len(names) != 0 {
		t.Errorf("campaigns:get_all: %d overall=%v lists=%v", code, overall, names)
	}
	if status(camps, 0) != http.StatusOK || status(camps, e.aList) != http.StatusForbidden {
		t.Errorf("campaigns:get_all: all %d, A1 %d", status(camps, 0), status(camps, e.aList))
	}
	subs := user("subs", role("subs", "subscribers:get_all"))
	if status(subs, 0) != http.StatusOK || status(subs, e.aList) != http.StatusForbidden {
		t.Errorf("subscribers:get_all: all %d, A1 %d", status(subs, 0), status(subs, e.aList))
	}

	// lists:get_all reads every list (archived too) and says 404 for one that is not there.
	reads := user("reads", role("reads", "lists:get_all"))
	_, overall, names = choices(reads)
	if !overall || !has(names, "A1") || !has(names, "B1") || !has(names, "Plain") {
		t.Errorf("lists:get_all: overall=%v lists=%v", overall, names)
	}
	if status(reads, e.bList) != http.StatusOK || status(reads, archived) != http.StatusOK || status(reads, 987654) != http.StatusNotFound {
		t.Errorf("lists:get_all: B1 %d, archived %d, missing %d", status(reads, e.bList), status(reads, archived), status(reads, 987654))
	}

	// A super admin whose role lists no permission at all (a real user has the role moved aside, so
	// the helpers of auth.User do not know it): everything, archived lists included.
	e.db.MustExec(`UPDATE roles SET permissions = '{}' WHERE id = 1`)
	sa := e.as(e.superAdmin)
	if len(sa.PermissionsMap) != 0 {
		t.Fatalf("setup: the super admin still has permissions %v", sa.PermissionsMap)
	}
	var all struct {
		Overall bool                 `json:"overall"`
		Lists   []models.CountryList `json:"lists"`
	}
	code, data := e.call(e.a.GetDashboardCountryLists, sa, "GET", "/api/dashboard/countries/lists", "", "")
	json.Unmarshal(data, &all)
	gotArchived := false
	for _, l := range all.Lists {
		gotArchived = gotArchived || l.ID == archived
	}
	if code != http.StatusOK || !all.Overall || !gotArchived || len(all.Lists) < 5 {
		t.Errorf("super admin selector: %d overall=%v lists=%d archived=%v", code, all.Overall, len(all.Lists), gotArchived)
	}
	if status(sa, 0) != http.StatusOK || status(sa, e.bList) != http.StatusOK || status(sa, archived) != http.StatusOK {
		t.Errorf("super admin: all %d, B1 %d, archived %d", status(sa, 0), status(sa, e.bList), status(sa, archived))
	}

	// A bad list_id.
	admin := e.as(e.admin)
	for _, q := range []string{"?list_id=abc", "?list_id=-1", "?list_id=1.5"} {
		if code, _, _ := e.countries(admin, q); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", q, code)
		}
	}
	// list_id=0 and no list_id are the same scope.
	if code, out, _ := e.countries(admin, "?list_id=0"); code != http.StatusOK || out.ListID != 0 {
		t.Errorf("list_id=0: %d", code)
	}
}
