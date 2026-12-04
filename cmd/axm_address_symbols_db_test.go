package main

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/knadh/listmonk/internal/addrcheck"
	"github.com/knadh/listmonk/internal/auth"
	"github.com/labstack/echo/v4"
)

// LST-103: a mailbox name with no letter or digit or with a symbol at either end, and a domain
// that does not end in an IANA top-level domain, are refused in every way a subscriber comes in,
// at every strength of the gate, and the addresses that look alike but are real are not.

// symbolRefusals are the addresses the production review found, with the code each is refused for.
var symbolRefusals = []struct{ email, rule string }{
	{"-@a6.nyc", "local"},
	{"++@brunaa.secrett", "local"}, // both faults: the first reason is the name
	{"-abc@icloud.com", "local"},
	{"kim@brunaa.secrett", "tld"},
	{"・abc@ok.test.example.net", "local"},
	{"abc・@ok.test.example.net", "local"},
	{"kim_@ok.test.example.net", "local"},
	{"a@x.test", "tld"}, // a reserved name is no top-level domain either, and there is no setting for it
	{"kim@localhost", "tld"},
}

func TestGateSymbolsSingleAdd(t *testing.T) {
	e := newGateEnv(t)
	for _, c := range symbolRefusals {
		r := e.add(c.email)
		if r.code != http.StatusBadRequest || r.rule != c.rule {
			t.Errorf("%s: %+v, want 400 %s", c.email, r, c.rule)
		}
		if c.rule == "local" && !strings.Contains(r.msg, "start with a letter or digit") ||
			c.rule == "tld" && !strings.Contains(r.msg, "top-level domain") {
			t.Errorf("%s: message %q", c.email, r.msg)
		}
		if e.count(strings.ToLower(c.email)) != 0 {
			t.Errorf("%s was stored", c.email)
		}
		// An address added as blocklisted is held to the same two rules and to nothing else.
		if r := e.add(c.email, "blocklisted"); r.code != http.StatusBadRequest || r.rule != c.rule {
			t.Errorf("%s as blocklisted: %+v, want 400 %s", c.email, r, c.rule)
		}
	}
	// A misspelled domain with a bad name is reported for the name: the suggestion would still be refused.
	if r := e.add("-abc@gmail.con"); r.rule != "local" {
		t.Errorf("-abc@gmail.con: %+v", r)
	}
	// Real addresses that look alike go in.
	for _, email := range []string{"kim+news@ok.test.example.net", "john_smith@ok.test.example.net", "o'brien@ok.test.example.net",
		"a@ok.test.example.net", "홍길동@ok.test.example.net", "नमस्ते@ok.test.example.net", "kim@realtld.co.kr"} {
		if r := e.add(email); r.code != http.StatusOK {
			t.Errorf("%s: %+v", email, r)
		}
	}
}

// A subscriber that has such an address already can still be edited; a new such address is refused.
func TestGateSymbolsEdit(t *testing.T) {
	e := newGateEnv(t)
	var id int
	e.get(&id, `INSERT INTO subscribers (uuid, email, name, status) VALUES (gen_random_uuid(), '-old@brunaa.secrett', 'Old', 'enabled') RETURNING id`)
	e.db.MustExec(`INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES ($1, $2, 'confirmed')`, id, e.aList)
	body := func(email, name, status string) string {
		return `{"email":"` + email + `","name":"` + name + `","status":"` + status + `","lists":[` + itoa(e.aList) + `]}`
	}
	if r := e.do(e.a.UpdateSubscriber, "PUT", id, body("-old@brunaa.secrett", "Renamed", "enabled")); r.code != 200 {
		t.Fatalf("PUT with the same address: %+v", r)
	}
	if r := e.do(e.a.PatchSubscriber, "PATCH", id, `{"name":"Again"}`); r.code != 200 {
		t.Fatalf("PATCH of the name: %+v", r)
	}
	for _, c := range symbolRefusals {
		if r := e.do(e.a.UpdateSubscriber, "PUT", id, body(c.email, "Renamed", "enabled")); r.code != 400 || r.rule != c.rule {
			t.Errorf("PUT to %s: %+v, want 400 %s", c.email, r, c.rule)
		}
		if r := e.do(e.a.PatchSubscriber, "PATCH", id, `{"email":"`+c.email+`"}`); r.code != 400 || r.rule != c.rule {
			t.Errorf("PATCH to %s: %+v, want 400 %s", c.email, r, c.rule)
		}
		if r := e.do(e.a.UpdateSubscriber, "PUT", id, body(c.email, "Renamed", "blocklisted")); r.code != 400 || r.rule != c.rule {
			t.Errorf("PUT as blocklisted to %s: %+v, want 400 %s", c.email, r, c.rule)
		}
	}
	if e.count("-old@brunaa.secrett") != 1 {
		t.Fatal("the subscriber's address changed")
	}
	if r := e.do(e.a.UpdateSubscriber, "PUT", id, body("+new@ok.test.example.net", "Renamed", "enabled")); r.code != 400 || r.rule != "local" {
		t.Fatalf("PUT to +new@: %+v", r)
	}
	if r := e.do(e.a.UpdateSubscriber, "PUT", id, body("new+tag@ok.test.example.net", "Renamed", "enabled")); r.code != 200 {
		t.Fatalf("PUT to a good address with a tag: %+v", r)
	}
}

func TestGateSymbolsStrength(t *testing.T) {
	e := newGateEnv(t)
	for _, strength := range []string{"full", "nodns", "basic"} {
		e.a.addrGate = strength
		lookups := e.dns.calls
		for _, c := range symbolRefusals {
			if r := e.add(c.email); r.code != http.StatusBadRequest || r.rule != c.rule {
				t.Errorf("%s, %s: %+v, want 400 %s", strength, c.email, r, c.rule)
			}
		}
		if r := e.add("kim+" + strength + "@ok.test.example.net"); r.code != http.StatusOK {
			t.Errorf("%s: a good address with a tag: %+v", strength, r)
		}
		// DNS is not what refuses them (brunaa.secrett has a mail server in the fake resolver),
		// and the gate that does not look domains up still does not.
		if strength != "full" && e.dns.calls != lookups {
			t.Errorf("%s: %d DNS lookups", strength, e.dns.calls-lookups)
		}
	}
}

// publicForm posts the public subscription form as a visitor.
func (e *gateEnv) publicForm(email, listUUID string) (int, string, string) {
	e.t.Helper()
	form := url.Values{"email": {email}, "l": {listUUID}}
	req := httptest.NewRequest("POST", "/subscription/form", strings.NewReader(form.Encode()))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	_, err := e.a.processSubForm(c)
	if err != nil {
		he, ok := err.(*echo.HTTPError)
		if !ok {
			e.t.Fatal(err)
		}
		msg, _ := he.Message.(string)
		return he.Code, msg, rec.Header().Get("X-Axm-Address-Rule")
	}
	return http.StatusOK, "", rec.Header().Get("X-Axm-Address-Rule")
}

func (e *gateEnv) publicList() string {
	var uuid string
	e.get(&uuid, `INSERT INTO lists (uuid, name, type, optin) VALUES (gen_random_uuid(), 'Public', 'public', 'single') RETURNING uuid`)
	return uuid
}

func TestGateSymbolsPublicForm(t *testing.T) {
	e := newGateEnv(t)
	list := e.publicList()
	for _, c := range symbolRefusals {
		if code, msg, rule := e.publicForm(c.email, list); code != http.StatusBadRequest || rule != c.rule || msg == "" {
			t.Errorf("%s: %d %q rule %q, want 400 %s", c.email, code, msg, rule, c.rule)
		}
		if e.count(strings.ToLower(c.email)) != 0 {
			t.Errorf("%s was stored", c.email)
		}
	}
	if code, msg, _ := e.publicForm("kim+news@ok.test.example.net", list); code != http.StatusOK {
		t.Errorf("a good address with a tag: %d %q", code, msg)
	}
}

// The invisible characters are taken out of an address the same way in every way in, so that one way
// in never reaches a subscriber that the others would not (LST-103): the plain address and the one
// with a zero-width space are the same address for the file import, adding one subscriber, editing
// and the public form.
func TestGateInvisibleCharactersAreTakenOutEverywhere(t *testing.T) {
	e := newGateEnv(t)
	list := e.publicList()
	if r := e.add("same@ok.test.example.net"); r.code != http.StatusOK {
		t.Fatal(r)
	}
	var other int
	e.get(&other, `INSERT INTO subscribers (uuid, email, name, status) VALUES (gen_random_uuid(), 'other@ok.test.example.net', 'Other', 'enabled') RETURNING id`)
	e.db.MustExec(`INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES ($1, $2, 'confirmed')`, other, e.aList)

	plain := e.add("same@ok.test.example.net")
	hidden := e.add("same\u200b@ok.test.example.net")
	if plain.code != hidden.code || plain.code == http.StatusOK {
		t.Errorf("adding the same address again: plain %+v, with a hidden character %+v", plain, hidden)
	}
	for _, in := range []string{"\ufeffsame@ok.test.example.net", "sa\u2060me@ok.test.example.net", "same@ok.test.example.net\u200d"} {
		if r := e.add(in); r.code != plain.code {
			t.Errorf("%q: %+v, want what the plain address gets: %+v", in, r, plain)
		}
	}
	// A hidden character at the end of a new address is taken out: it is no "symbol at the end".
	if r := e.add("fresh\u200b@ok.test.example.net"); r.code != http.StatusOK || e.count("fresh@ok.test.example.net") != 1 {
		t.Errorf("a new address with a hidden character: %+v", r)
	}
	// Editing another subscriber to it meets the same subscriber as the plain address does.
	body := func(email string) string {
		return `{"email":"` + email + `","name":"Other","status":"enabled","lists":[` + itoa(e.aList) + `]}`
	}
	pu := e.do(e.a.UpdateSubscriber, "PUT", other, body("same@ok.test.example.net"))
	hu := e.do(e.a.UpdateSubscriber, "PUT", other, body("same\u200b@ok.test.example.net"))
	if pu.code != hu.code || pu.code == http.StatusOK {
		t.Errorf("PUT: plain %+v, hidden %+v", pu, hu)
	}
	pp := e.do(e.a.PatchSubscriber, "PATCH", other, `{"email":"same@ok.test.example.net"}`)
	hp := e.do(e.a.PatchSubscriber, "PATCH", other, `{"email":"same\u200b@ok.test.example.net"}`)
	if pp.code != hp.code || pp.code == http.StatusOK {
		t.Errorf("PATCH: plain %+v, hidden %+v", pp, hp)
	}
	// The public form finds the same subscriber and adds the list to it, as for the plain address.
	if code, msg, _ := e.publicForm("same\u200b@ok.test.example.net", list); code != http.StatusOK {
		t.Errorf("public form: %d %q", code, msg)
	}
	var onList int
	e.get(&onList, `SELECT COUNT(*) FROM subscriber_lists sl JOIN subscribers s ON s.id = sl.subscriber_id WHERE s.email = 'same@ok.test.example.net' AND sl.list_id IN (SELECT id FROM lists WHERE uuid = $1)`, list)
	if onList != 1 {
		t.Errorf("the public form did not reach the subscriber %d", onList)
	}
	// The file import finds it too.
	params := `{"mode":"subscribe","subscription_status":"confirmed","delim":",","overwrite":true,"lists":[` + itoa(e.aList) + `]}`
	if code := e.importAs(e.as(e.superAdmin), params, "email,name\nsame\u200b@ok.test.example.net,Imported\n\u2060lead@ok.test.example.net,Lead\n"); code != 200 {
		t.Fatal(code)
	}
	if st := e.lastImport; st.Imported != 2 || st.AxmRejectedTotal != 0 {
		t.Fatalf("import %+v", st)
	}
	if e.count("lead@ok.test.example.net") != 1 {
		t.Error("the address with a hidden character was not stored without it")
	}
	var hiddenStored int
	e.get(&hiddenStored, `SELECT COUNT(*) FROM subscribers WHERE email ~ '[\u200b-\u200d\u2060\ufeff]'`)
	if hiddenStored != 0 {
		t.Errorf("%d addresses with a hidden character were stored", hiddenStored)
	}
	var same int
	e.get(&same, `SELECT COUNT(*) FROM subscribers WHERE email = 'same@ok.test.example.net'`)
	if same != 1 {
		t.Errorf("%d subscribers for one address", same)
	}
}

func (e *gateEnv) rejectedCSV(id int) map[string][]string {
	e.t.Helper()
	req := httptest.NewRequest("GET", "/api/import/subscribers/rejected?id="+itoa(id), nil)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set(auth.UserHTTPCtxKey, e.as(e.superAdmin))
	if err := e.a.GetImportRejected(c); err != nil {
		e.t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(rec.Body.String(), "\xEF\xBB\xBF"))).ReadAll()
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string][]string{}
	for _, r := range rows[1:] {
		out[r[0]] = r
	}
	return out
}

// The import, in both modes: each refused row is counted under its reason, a repeated address
// once for each row, the reasons are in the box and the CSV, and the real addresses come in.
func TestGateSymbolsImport(t *testing.T) {
	e := newGateEnv(t)
	csvIn := "email,name\n" + // row 1
		"-@a6.nyc,Dash\n" + // 2 local
		"++@brunaa.secrett,Plus\n" + // 3 local (and tld)
		"-abc@icloud.com,Bullet\n" + // 4 local
		"kim@brunaa.secrett,Fake\n" + // 5 tld
		"-@a6.nyc,Dash again\n" + // 6 local: the same wrong address again is another row
		"-@a6.nyc,Dash once more\n" + // 7 local
		"kim@brunaa.secrett,Fake again\n" + // 8 tld
		"kim+news@ok.test.example.net,Tag\n" + // 9 in
		"john_smith@ok.test.example.net,Underscore\n" + // 10 in
		"kim+news@realtld.co.kr,Korean domain\n" + // 11 in
		"홍길동@ok.test.example.net,Hangul\n" + // 12 in
		"kim\u200b@ok.test.example.net,Hidden\n" // 13 in, as kim@
	params := `{"mode":"subscribe","subscription_status":"confirmed","delim":",","lists":[` + itoa(e.aList) + `]}`
	if code := e.importAs(e.as(e.superAdmin), params, csvIn); code != 200 {
		t.Fatal(code)
	}
	st := e.lastImport
	if st.Imported != 5 || st.AxmRejectedTotal != 7 || st.AxmRejected["local"] != 5 || st.AxmRejected["tld"] != 2 {
		t.Fatalf("stats %+v", st)
	}
	for _, in := range []string{"kim+news@ok.test.example.net", "john_smith@ok.test.example.net", "kim+news@realtld.co.kr", "홍길동@ok.test.example.net", "kim@ok.test.example.net"} {
		if e.count(in) != 1 {
			t.Errorf("%s was not imported", in)
		}
	}
	for _, out := range []string{"-@a6.nyc", "++@brunaa.secrett", "-abc@icloud.com", "kim@brunaa.secrett"} {
		if e.count(out) != 0 {
			t.Errorf("%s was imported", out)
		}
	}
	got := e.rejectedCSV(st.AxmImportID)
	for row, reason := range map[string]string{"2": "Name starts or ends with a symbol", "3": "Name starts or ends with a symbol",
		"4": "Name starts or ends with a symbol", "5": "Top-level domain does not exist", "6": "Name starts or ends with a symbol",
		"7": "Name starts or ends with a symbol", "8": "Top-level domain does not exist"} {
		if len(got[row]) < 3 || got[row][2] != reason {
			t.Errorf("row %s: %v, want %q", row, got[row], reason)
		}
	}
	if len(got) != 7 {
		t.Errorf("%d rows in the rejected CSV, want 7: %v", len(got), got)
	}
	if log := string(e.a.importer.GetLogs()); strings.Contains(log, "brunaa") || strings.Contains(log, "icloud") {
		t.Errorf("the import log names an address:\n%s", log)
	}

	// Blocklisting: the same two rules, and a row of the file that is a good address goes in.
	blk := `{"mode":"blocklist","delim":",","lists":[]}`
	if code := e.importAs(e.as(e.superAdmin), blk, "email,name\n-abc@icloud.com,A\nkim@brunaa.secrett,B\nkim@brunaa.secrett,B again\nabc@gmail.com,C\ndead@nowhere.test.example.net,D\n"); code != 200 {
		t.Fatal(code)
	}
	st = e.lastImport
	if st.Imported != 2 || st.AxmRejectedTotal != 3 || st.AxmRejected["local"] != 1 || st.AxmRejected["tld"] != 2 {
		t.Fatalf("blocklist import %+v", st)
	}
	got = e.rejectedCSV(st.AxmImportID)
	if len(got) != 3 || got["2"][2] != "Name starts or ends with a symbol" || got["3"][2] != "Top-level domain does not exist" || got["4"][2] != "Top-level domain does not exist" {
		t.Errorf("rejected CSV of the blocklist import: %v", got)
	}
}

// The panels of a campaign and a list count what they counted before: the two new rules are for
// the places a subscriber is added, and the review of a file before an import shows them.
func TestAddressCheckPanelsKeepTheirNumbers(t *testing.T) {
	e := newAddrEnv(t)
	e.sub("-abc@ok.test.example.net", "enabled", e.aList, "confirmed")
	e.sub("kim@brunaa.secrett", "enabled", e.aList, "confirmed")
	e.sub("fine@ok.test.example.net", "enabled", e.aList, "confirmed")
	got, raw := e.check(e.as(e.ua), e.aList)
	counts := addrCounts(got.Summary)
	if got.Total != 3 || got.Confirmed != 0 || got.Risky != 0 || len(counts) != 0 {
		t.Fatalf("the list panel changed: %s", raw)
	}
	h := e.a.auth.Perm(e.a.CheckImportAddresses, auth.PermSubscribersImport)
	code, data := e.call(h, e.as(e.superAdmin), "POST", "/api/subscribers/address-check", "", `{"emails":["-abc@ok.test.example.net","kim@brunaa.secrett","fine@ok.test.example.net"]}`)
	var rev struct {
		addrcheck.Summary
		Issues map[int][]string `json:"issues"`
	}
	if err := json.Unmarshal(data, &rev); err != nil || code != http.StatusOK {
		t.Fatalf("import review HTTP %d %s: %v", code, data, err)
	}
	if !reflect.DeepEqual(rev.Issues, map[int][]string{0: {"local"}, 1: {"tld"}}) || rev.Confirmed != 2 {
		t.Fatalf("the review of a file: %s", data)
	}
}

// A subscriber stored with a hidden character keeps it when only the name is edited: the screen
// sends the address back as stored (PUT) or the PATCH carries the name alone, and neither is a
// new address. A different address is still cleaned (LST-103, review).
func TestGateNameOnlyEditKeepsTheStoredAddress(t *testing.T) {
	e := newGateEnv(t)
	var id int
	e.get(&id, `INSERT INTO subscribers (uuid, email, name, status) VALUES (gen_random_uuid(), 'zw' || chr(8203) || '@ok.test.example.net', 'Zero', 'enabled') RETURNING id`)
	e.db.MustExec(`INSERT INTO subscriber_lists (subscriber_id, list_id, status) VALUES ($1, $2, 'confirmed')`, id, e.aList)
	stored := func() string {
		var s string
		e.get(&s, `SELECT email FROM subscribers WHERE id = $1`, id)
		return s
	}
	want := "zw​@ok.test.example.net"
	if stored() != want {
		t.Fatalf("setup %q", stored())
	}
	put := e.do(e.a.UpdateSubscriber, "PUT", id, `{"email":"zw​@ok.test.example.net","name":"Renamed","status":"enabled","lists":[`+itoa(e.aList)+`]}`)
	if put.code != http.StatusOK || stored() != want {
		t.Errorf("PUT of the stored address: %+v, stored %q", put, stored())
	}
	patch := e.do(e.a.PatchSubscriber, "PATCH", id, `{"name":"Renamed again"}`)
	if patch.code != http.StatusOK || stored() != want {
		t.Errorf("PATCH of the name: %+v, stored %q", patch, stored())
	}
	// An address that differs from the stored one is cleaned as before.
	put = e.do(e.a.UpdateSubscriber, "PUT", id, `{"email":"changed​@ok.test.example.net","name":"Renamed","status":"enabled","lists":[`+itoa(e.aList)+`]}`)
	if put.code != http.StatusOK || stored() != "changed@ok.test.example.net" {
		t.Errorf("PUT of a new address: %+v, stored %q", put, stored())
	}
}

// A blocklist import is held to the mailbox and top-level domain rules whatever the labels of
// the domain look like, and a repeat of a refused address that the column mapping took out is
// refused with it (axm_repeats): the counts and the CSV are those of a raw upload.
func TestGateBlocklistImportSyntaxAndRepeats(t *testing.T) {
	e := newGateEnv(t)
	csvIn := "email,name\n" + // row 1
		"-abc@-mx.secrett,A\n" + // 2 local
		"kim@-host.secrett,B\n" + // 3 tld
		"kim@foo_bar.secrett,C\n" + // 4 tld
		"normal@brunaa.secrett,D\n" + // 5 tld
		"abc-́@ok.test.example.net,E\n" + // 6 local: a mark on a symbol
		"kim+news@ok.test.example.net,F\n" // 7 in
	params := `{"mode":"blocklist","delim":","}`
	if code := e.importAs(e.as(e.superAdmin), params, csvIn); code != 200 {
		t.Fatal(code)
	}
	st := e.lastImport
	if st.Imported != 1 || st.AxmRejectedTotal != 5 || st.AxmRejected["local"] != 2 || st.AxmRejected["tld"] != 3 {
		t.Fatalf("stats %+v", st)
	}
	for _, out := range []string{"-abc@-mx.secrett", "kim@-host.secrett", "kim@foo_bar.secrett", "normal@brunaa.secrett", "abc-́@ok.test.example.net"} {
		if e.count(out) != 0 {
			t.Errorf("%s was stored", out)
		}
	}

	// The column mapping uploads each address once and names the rows it took out: rows 4, 5 and 6
	// repeat the address of row 2 or 3, row 7 repeats a good address (not refused), row 9 has no
	// first row in the upload.
	mapped := "email,name\n-abc@-mx.secrett,A\nkim@-host.secrett,B\nkim+news@ok.test.example.net,F\n"
	params = `{"mode":"blocklist","delim":",","axm_source_rows":[2,3,8],"axm_file_rows":9,"axm_repeats":[` +
		`{"row":4,"email":"-abc@-mx.secrett","of":2},{"row":5,"email":"kim@-host.secrett","of":3},` +
		`{"row":6,"email":"kim@-host.secrett","of":3},{"row":7,"email":"kim+news@ok.test.example.net","of":8},` +
		`{"row":9,"email":"nobody","of":99}]}`
	if code := e.importAs(e.as(e.superAdmin), params, mapped); code != 200 {
		t.Fatal(code)
	}
	st = e.lastImport
	if st.AxmRejectedTotal != 5 || st.AxmRejected["local"] != 2 || st.AxmRejected["tld"] != 3 || st.AxmExcluded != 3 {
		t.Fatalf("mapped stats %+v", st)
	}
	got := e.rejectedCSV(st.AxmImportID)
	for row, reason := range map[string]string{"2": "Name starts or ends with a symbol", "3": "Top-level domain does not exist",
		"4": "Name starts or ends with a symbol", "5": "Top-level domain does not exist", "6": "Top-level domain does not exist"} {
		if len(got[row]) < 3 || got[row][2] != reason {
			t.Errorf("row %s: %v, want %q", row, got[row], reason)
		}
	}
	if len(got) != 5 {
		t.Errorf("rejected rows %v", got)
	}
}
