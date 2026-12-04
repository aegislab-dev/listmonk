package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/knadh/listmonk/models"
)

// A dynamic list with a people limit through the real handlers (LST-101): what the preview and
// the save require, who may use them, and what the audit log and the answers hold. The pick is
// a JSON filter and integer bind parameters, so no user SQL expression is in its path (the
// bracket rule for expressions does not apply).

func pickFilter(base, n int) string {
	pick := ""
	if n != 0 {
		pick = `,"pick":{"n":` + itoa(n) + `}`
	}
	return `{"version":1,"base":{"type":"lists","lists":[` + itoa(base) + `]},"match":"all","conditions":[{"key":"city","op":"eq","value":"Seoul"}]` + pick + `}`
}

type pickPreview struct {
	Count       int             `json:"count"`
	Matched     int             `json:"matched"`
	Picked      int             `json:"picked"`
	Seed        int64           `json:"seed"`
	Fingerprint string          `json:"fingerprint"`
	Sample      json.RawMessage `json:"sample"`
	PickState   json.RawMessage `json:"pick_state"`
}

func (e *teamsEnv) preview(user int, listID int, filter, extra string) (int, pickPreview) {
	e.t.Helper()
	body := `{"filter":` + filter + `,"list_id":` + itoa(listID) + extra + `}`
	code, data := e.call(e.guarded(e.a.PreviewDynamicList), e.as(user), "POST", "/api/lists/dynamic/preview", "", body)
	var out pickPreview
	json.Unmarshal(data, &out)
	return code, out
}

func (e *teamsEnv) saveBody(name, filter, extra string) string {
	return `{"name":"` + name + `","type":"private","optin":"single","axm_filter":` + filter + extra + `}`
}

func TestDynamicPickHandlers(t *testing.T) {
	e := newAuditEnv(t)
	// Five people in the team's list A1 live in Seoul (the helper's attributes).
	for _, n := range []string{"p1", "p2", "p3", "p4", "p5"} {
		e.person(n, e.aList, "confirmed")
	}
	filter := pickFilter(e.aList, 3)

	// The same boundary as any dynamic list: the other team and a user who may not make lists are refused
	// before anything is drawn, and no draw happens for a list that is not theirs.
	if code, _ := e.preview(e.ub, 0, filter, ""); code != http.StatusForbidden {
		t.Fatalf("the other team's preview: %d", code)
	}
	if code, _ := e.preview(e.plain, 0, filter, ""); code != http.StatusForbidden {
		t.Fatalf("a user who may not make lists: %d", code)
	}

	// The team member checks the people first.
	code, p := e.preview(e.ua, 0, filter, "")
	if code != http.StatusOK || p.Count != 3 || p.Picked != 3 || p.Matched != 5 || p.Seed == 0 || len(p.Fingerprint) != 64 || len(p.PickState) != 0 {
		t.Fatalf("preview: %d %+v", code, p)
	}
	var sample []map[string]any
	json.Unmarshal(p.Sample, &sample)
	if len(sample) != 3 {
		t.Fatalf("a member who may read the subscribers sees the people to be picked: %s", p.Sample)
	}
	// The same seed gives the same pick back (the screen repeats the check without a new draw).
	_, again := e.preview(e.ua, 0, filter, `,"seed":`+itoa(int(p.Seed)))
	if again.Fingerprint != p.Fingerprint {
		t.Fatal("the same seed must give the same pick")
	}
	// A seed that is not one is refused.
	if code, _ := e.preview(e.ua, 0, filter, `,"seed":-1`); code != http.StatusBadRequest {
		t.Fatalf("negative seed: %d", code)
	}
	for _, n := range []int{-1, 1000001} {
		if code, _ := e.preview(e.ua, 0, pickFilter(e.aList, n), ""); code != http.StatusBadRequest {
			t.Fatalf("N=%d: %d", n, code)
		}
	}
	// N = 0 in the body is no limit at all for the client but a refused one for the server.
	if code, _ := e.preview(e.ua, 0, strings.Replace(filter, `"n":3`, `"n":0`, 1), ""); code != http.StatusBadRequest {
		t.Fatalf("N=0: %d", code)
	}

	// The other team cannot save it, and a save without the check or with a wrong one is refused;
	// nothing is made.
	create := e.guarded(e.a.CreateList)
	good := e.saveBody("Pick", filter, `,"pick_seed":`+itoa(int(p.Seed))+`,"pick_fingerprint":"`+p.Fingerprint+`"`)
	if code, _ := e.call(create, e.as(e.ub), "POST", "/api/lists", "", good); code != http.StatusForbidden {
		t.Fatalf("the other team's save: %d", code)
	}
	if code, _ := e.call(create, e.as(e.ua), "POST", "/api/lists", "", e.saveBody("Pick", filter, "")); code != http.StatusBadRequest {
		t.Fatalf("a save without a check: %d", code)
	}
	bad := e.saveBody("Pick", filter, `,"pick_seed":`+itoa(int(p.Seed))+`,"pick_fingerprint":"`+strings.Repeat("0", 64)+`"`)
	if code, _ := e.call(create, e.as(e.ua), "POST", "/api/lists", "", bad); code != http.StatusConflict {
		t.Fatalf("a save with another pick: %d", code)
	}
	var made int
	e.get(&made, `SELECT COUNT(*) FROM lists WHERE name = 'Pick'`)
	if made != 0 {
		t.Fatalf("refused saves made %d lists", made)
	}

	code, data := e.call(create, e.as(e.ua), "POST", "/api/lists", "", good)
	if code != http.StatusOK {
		t.Fatalf("save: %d", code)
	}
	var l models.List
	json.Unmarshal(data, &l)
	if strings.Contains(string(data), "pick_seed") || strings.Contains(string(data), "pick_fingerprint") {
		t.Fatalf("the answer must not echo the request's check: %s", data)
	}
	if l.SubscriberCount != 3 || !strings.Contains(string(*l.AxmFilter), `"n":3`) {
		t.Fatalf("saved list: count=%d filter=%s", l.SubscriberCount, string(*l.AxmFilter))
	}
	var pins int
	e.get(&pins, `SELECT COUNT(*) FROM axm_dynamic_picks WHERE list_id = $1`, l.ID)
	if pins != 3 {
		t.Fatalf("pins: %d", pins)
	}
	// The audit row holds the limit and the counts, never who was picked.
	row := e.oneAudit("list.create")
	var detail map[string]any
	json.Unmarshal(row.Detail, &detail)
	pick, _ := detail["pick"].(map[string]any)
	if len(pick) != 4 || pick["n"] != float64(3) || pick["redraw"] != true || pick["matched"] != float64(5) || pick["picked"] != float64(3) {
		t.Fatalf("create audit: %s", row.Detail)
	}

	// A save of the name only keeps the picked people and writes no rule change.
	update := e.a.UpdateList
	rename := `{"name":"Pick renamed","type":"private","optin":"single","tags":` + jsonTags(l.Tags) + `,"axm_filter":` + filter + `}`
	before := e.ids(`SELECT subscriber_id FROM axm_dynamic_picks WHERE list_id = $1 ORDER BY 1`, l.ID)
	if code, _ := e.call(update, e.as(e.ua), "PUT", "/x", itoa(l.ID), rename); code != http.StatusOK {
		t.Fatalf("rename: %d", code)
	}
	if got := e.ids(`SELECT subscriber_id FROM axm_dynamic_picks WHERE list_id = $1 ORDER BY 1`, l.ID); len(got) != 3 || got[0] != before[0] || got[1] != before[1] || got[2] != before[2] {
		t.Fatalf("a rename changed the picked people: %v -> %v", before, got)
	}
	var upd map[string]any
	json.Unmarshal(e.audits("action = 'list.update'")[0].Detail, &upd)
	changed, _ := upd["changed"].(map[string]any)
	if _, ok := changed["rule"]; ok || changed["pick"] != nil || changed["name"] == nil {
		t.Fatalf("rename audit: %v", upd)
	}
	// The other team may not change it.
	if code, _ := e.call(update, e.as(e.ub), "PUT", "/x", itoa(l.ID), rename); code != http.StatusForbidden {
		t.Fatalf("the other team's update: %d", code)
	}
	// A new N needs a check; with one it is saved and the audit says it drew again.
	f4 := pickFilter(e.aList, 4)
	body4 := `{"name":"Pick renamed","type":"private","optin":"single","tags":` + jsonTags(l.Tags) + `,"axm_filter":` + f4 + `}`
	if code, _ := e.call(update, e.as(e.ua), "PUT", "/x", itoa(l.ID), body4); code != http.StatusBadRequest {
		t.Fatalf("a changed N without a check: %d", code)
	}
	_, p4 := e.preview(e.ua, l.ID, f4, "")
	if p4.Picked != 4 || len(p4.PickState) != 0 {
		t.Fatalf("a changed N is a new draw: %+v", p4)
	}
	body4 = strings.TrimSuffix(body4, "}") + `,"pick_seed":` + itoa(int(p4.Seed)) + `,"pick_fingerprint":"` + p4.Fingerprint + `"}`
	if code, _ := e.call(update, e.as(e.ua), "PUT", "/x", itoa(l.ID), body4); code != http.StatusOK {
		t.Fatalf("a changed N with a check: %d", code)
	}
	e.get(&pins, `SELECT COUNT(*) FROM axm_dynamic_picks WHERE list_id = $1`, l.ID)
	if pins != 4 {
		t.Fatalf("pins after a new N: %d", pins)
	}
	upd = nil
	rows := e.audits("action = 'list.update'")
	json.Unmarshal(rows[len(rows)-1].Detail, &upd)
	changed, _ = upd["changed"].(map[string]any)
	pk, _ := changed["pick"].(map[string]any)
	if pk["n"] != float64(4) || pk["redraw"] != true || pk["picked"] != float64(4) || changed["rule"] != true {
		t.Fatalf("redraw audit: %v", upd)
	}
	// The saved list is shown as it stands when its rule is unchanged: no draw, no check to confirm.
	_, state := e.preview(e.ua, l.ID, f4, "")
	if len(state.PickState) == 0 || state.Fingerprint != "" || state.Count != 4 {
		t.Fatalf("saved state: %+v", state)
	}
	// Removing the limit frees the people and the audit records it.
	body0 := `{"name":"Pick renamed","type":"private","optin":"single","tags":` + jsonTags(l.Tags) + `,"axm_filter":` + pickFilter(e.aList, 0) + `}`
	if code, _ := e.call(update, e.as(e.ua), "PUT", "/x", itoa(l.ID), body0); code != http.StatusOK {
		t.Fatalf("remove the limit: %d", code)
	}
	e.get(&pins, `SELECT COUNT(*) FROM axm_dynamic_picks WHERE list_id = $1`, l.ID)
	if pins != 0 {
		t.Fatalf("pins after removing the limit: %d", pins)
	}
	rows = e.audits("action = 'list.update'")
	upd = nil
	json.Unmarshal(rows[len(rows)-1].Detail, &upd)
	changed, _ = upd["changed"].(map[string]any)
	if pk, _ := changed["pick"].(map[string]any); pk["removed"] != true {
		t.Fatalf("removal audit: %v", upd)
	}
}

func jsonTags(tags []string) string {
	b, _ := json.Marshal(tags)
	return string(b)
}
