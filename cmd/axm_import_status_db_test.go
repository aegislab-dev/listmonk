package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/subimporter"
	"github.com/labstack/echo/v4"
)

// LST-97: the import status API, the permission that only reads it, and the end rows of the
// audit log it reads.

func newImportStatusEnv(t *testing.T) *boundaryEnv {
	t.Helper()
	e := newRulesEnv(t)
	e.a.importer = subimporter.New(subimporter.Options{
		UpsertStmt:         e.q.UpsertSubscriber.Stmt,
		BlocklistStmt:      e.q.UpsertBlocklistSubscriber.Stmt,
		UpdateListDateStmt: e.q.UpdateListsDate.Stmt,
		// What the app does when an import ends (see initImporter).
		PostCB: func(_ string, data any) error { e.a.auditImportFinish(data); return nil },
	}, e.db.DB, e.a.i18n)
	e.a.bootedAt = time.Now().UTC().Add(-time.Hour)
	return e
}

// userWith adds a user whose role has exactly these permissions.
func (e *teamsEnv) userWith(name string, perms ...string) auth.User {
	e.t.Helper()
	role := e.userRole("role-"+name, perms...)
	var id int
	e.get(&id, `INSERT INTO users(username,email,name,user_role_id,status,type) VALUES($1,$1||'@example.invalid.example.net',$1,$2,'enabled','user') RETURNING id`, name, role)
	return e.as(id)
}

// upload posts a file to the import handler as the user and returns the HTTP status.
func (e *boundaryEnv) upload(u auth.User, filename, content string) int {
	e.t.Helper()
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)
	w.WriteField("params", `{"mode":"subscribe","subscription_status":"confirmed","delim":",","lists":[`+itoa(e.aList)+`]}`)
	f, _ := w.CreateFormFile("file", filename)
	f.Write([]byte(content))
	w.Close()
	req := httptest.NewRequest("POST", "/api/import/subscribers", body)
	req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set(auth.UserHTTPCtxKey, u)
	if err := e.a.ImportSubscribers(c); err != nil {
		if he, ok := err.(*echo.HTTPError); ok {
			return he.Code
		}
		e.t.Fatal(err)
	}
	return rec.Code
}

// importStatus calls the status handler as the user.
func (e *boundaryEnv) importStatus(u auth.User) (importStatusResp, string) {
	e.t.Helper()
	code, data := e.call(e.a.GetImportStatus, u, "GET", "/api/import/subscribers/status", "", "")
	if code != 200 {
		e.t.Fatalf("status: %d", code)
	}
	var out importStatusResp
	if err := json.Unmarshal(data, &out); err != nil {
		e.t.Fatal(err)
	}
	return out, string(data)
}

func (e *boundaryEnv) finishRows() []auditRow {
	return e.audits("action = $1", auditImportFinish)
}

func (e *boundaryEnv) waitEnded(n int) {
	e.t.Helper()
	waitFor(e.t, "the end row of the import", func() bool { return len(e.finishRows()) >= n })
}

// blockGate holds every import at its address check until release is called, and says when the
// first batch is there.
func (e *boundaryEnv) blockGate() (started <-chan struct{}, release func()) {
	s, p := make(chan struct{}), make(chan struct{})
	begin, rel := sync.OnceFunc(func() { close(s) }), sync.OnceFunc(func() { close(p) })
	e.a.importer.SetAxmVerify(func(emails []string) []subimporter.AxmVerdict {
		begin()
		<-p
		return make([]subimporter.AxmVerdict, len(emails))
	})
	e.t.Cleanup(rel)
	return s, rel
}

func bigCSV(prefix string) string {
	var b strings.Builder
	b.WriteString("email,name\n")
	for i := range 600 {
		b.WriteString(prefix + "-" + itoa(i) + "@example.org,Person\n")
	}
	return b.String()
}

func (e *boundaryEnv) waitGate(started <-chan struct{}) {
	e.t.Helper()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		e.t.Fatal("the first batch never reached the address check")
	}
}

// The permission that reads the status reads nothing else of the import; the routes that start,
// stop, clear and read the import stay with "subscribers:import". The routes are read from the
// route table itself.
func TestImportStatusPermission(t *testing.T) {
	e := newImportStatusEnv(t)
	src, err := os.ReadFile("handlers.go")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`g\.(GET|POST|DELETE)\("(/api/import/subscribers[^"]*|/api/subscribers/address-check)",\s*pm\(a\.\w+,\s*([^)]*)\)\)`)
	routes := re.FindAllStringSubmatch(string(src), -1)
	if len(routes) != 7 {
		t.Fatalf("found %d import routes in the route table, want 7: %q", len(routes), routes)
	}

	readOnly := e.userWith("viewer", "subscribers:import_status")
	importer := e.userWith("importer", "subscribers:import")
	nobody := e.userWith("nobody", "subscribers:get")
	super := e.as(e.superAdmin)
	if _, ok := readOnly.PermissionsMap[auth.PermSubscribersImportStatus]; !ok || len(readOnly.PermissionsMap) != 1 {
		t.Fatalf("the read-only user's permissions: %v", readOnly.PermissionsMap)
	}

	reached := func(u auth.User, perms []string) bool {
		h := e.a.auth.Perm(func(c echo.Context) error { return nil }, perms...)
		c := echo.New().NewContext(httptest.NewRequest("GET", "/", nil), httptest.NewRecorder())
		c.Set(auth.UserHTTPCtxKey, u)
		err := h(c)
		if he, ok := err.(*echo.HTTPError); ok && he.Code == http.StatusForbidden {
			return false
		}
		if err != nil {
			t.Fatal(err)
		}
		return true
	}
	perm := regexp.MustCompile(`"([^"]+)"`)
	for _, r := range routes {
		var perms []string
		for _, m := range perm.FindAllStringSubmatch(r[3], -1) {
			perms = append(perms, m[1])
		}
		isStatus := r[1] == "GET" && r[2] == "/api/import/subscribers/status"
		for who, c := range map[string]struct {
			u    auth.User
			want bool
		}{
			"read-only": {readOnly, isStatus}, "importer": {importer, true}, "nobody": {nobody, false}, "super admin": {super, true},
		} {
			if got := reached(c.u, perms); got != c.want {
				t.Errorf("%s %s as %s: allowed %v, want %v (permissions %v)", r[1], r[2], who, got, c.want, perms)
			}
		}
	}
	// A role cannot be saved with the new permission unless the permission list knows it.
	pj, err := os.ReadFile("../permissions.json")
	if err != nil || !strings.Contains(string(pj), `"subscribers:import_status"`) {
		t.Fatalf("permissions.json does not list subscribers:import_status (%v)", err)
	}
}

// One import from its start to its end: the status reads it back from the audit log.
func TestImportStatusAfterAnImport(t *testing.T) {
	e := newImportStatusEnv(t)
	viewer := e.userWith("viewer", "subscribers:import_status")

	st, _ := e.importStatus(viewer)
	if st.Current.Status != "none" || st.Current.Running || st.Current.StartedAt != nil || st.Last != nil || st.AuditError != "" || st.App.BootedAt.IsZero() {
		t.Fatalf("before any import: %+v", st)
	}

	if code := e.upload(e.as(e.superAdmin), "people-secret.csv", "email,name\nstatus-a@example.org,A\nstatus-b@example.org,B\nstatus-c@example.org,C\n"); code != 200 {
		t.Fatalf("import: %d", code)
	}
	e.waitEnded(1)
	st, body := e.importStatus(viewer)
	last := st.Last
	if last == nil || last.Outcome != "finished" || last.StartedBeforeBoot || last.Stop != nil ||
		last.Finish == nil || last.Finish.Status != "finished" || last.Finish.Imported != 3 || last.Finish.Total != 3 ||
		last.Start.AuditID >= last.Finish.AuditID || last.Start.Username != "sa" || last.Start.Mode != "subscribe" || last.Start.Lists != 1 {
		t.Fatalf("last import: %+v", last)
	}
	if st.Current.Status != "finished" || st.Current.Running || st.Current.StartedAt == nil || st.Current.FinishedAt == nil ||
		st.Current.FinishedAt.Before(*st.Current.StartedAt) || st.Current.Imported != 3 || st.Current.ImportID == 0 {
		t.Fatalf("current import: %+v", st.Current)
	}
	// No file name, no list name, no address.
	for _, s := range []string{"people-secret", "A1", "@", "example.org", "csv"} {
		if strings.Contains(body, s) {
			t.Fatalf("the answer has %q: %s", s, body)
		}
	}
}

// LST-103: the end row of an import counts the two new reasons, and holds no address.
func TestImportFinishAuditHasNewReasons(t *testing.T) {
	e := newImportStatusEnv(t)
	e.a.addrGate = "nodns"
	e.a.importer.SetAxmVerify(e.a.importVerify)
	if code := e.upload(e.as(e.superAdmin), "people.csv", "email,name\n-@a6.nyc,A\nkim@brunaa.secrett,B\nkim@ok.test.example.net,C\n"); code != 200 {
		t.Fatalf("import: %d", code)
	}
	e.waitEnded(1)
	rows := e.finishRows()
	if len(rows) != 1 {
		t.Fatalf("%d end rows", len(rows))
	}
	var detail struct {
		Rejected map[string]int `json:"rejected"`
	}
	if err := json.Unmarshal(rows[0].Detail, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Rejected["local"] != 1 || detail.Rejected["tld"] != 1 {
		t.Fatalf("rejected in the end row: %s", rows[0].Detail)
	}
	for _, s := range []string{"a6.nyc", "brunaa", "@"} {
		if strings.Contains(string(rows[0].Detail), s) {
			t.Fatalf("the end row has %q: %s", s, rows[0].Detail)
		}
	}
}

// A running import, its stop request and its stop.
func TestImportStatusRunningAndStopped(t *testing.T) {
	e := newImportStatusEnv(t)
	viewer := e.userWith("viewer", "subscribers:import_status")
	started, release := e.blockGate()
	if code := e.upload(e.as(e.superAdmin), "people.csv", bigCSV("run")); code != 200 {
		t.Fatalf("import: %d", code)
	}
	e.waitGate(started)

	st, _ := e.importStatus(viewer)
	if !st.Current.Running || st.Current.Status != "importing" || st.Current.StartedAt == nil || st.Current.FinishedAt != nil ||
		st.Last == nil || st.Last.Outcome != "running" || st.Last.StartedBeforeBoot || st.Last.Finish != nil {
		t.Fatalf("a running import: %+v / %+v", st.Current, st.Last)
	}

	id := e.a.importer.GetStats().AxmImportID
	if code, _ := e.call(e.a.StopImportSubscribers, e.as(e.superAdmin), "DELETE", "/api/import/subscribers?axm_import_id="+itoa(id), "", ""); code != 200 {
		t.Fatalf("stop: %d", code)
	}
	st, _ = e.importStatus(viewer)
	if !st.Current.Running || st.Current.Status != "stopping" || st.Last.Stop == nil || st.Last.Outcome != "running" {
		t.Fatalf("a stop request: %+v / %+v", st.Current, st.Last)
	}

	release()
	e.waitEnded(1)
	st, _ = e.importStatus(viewer)
	if st.Current.Running || st.Current.Status != "stopped" || st.Current.FinishedAt == nil ||
		st.Last.Outcome != "stopped" || st.Last.Stop == nil || st.Last.Finish == nil || st.Last.Finish.Status != "stopped" ||
		st.Last.Start.AuditID >= st.Last.Stop.AuditID || st.Last.Stop.AuditID >= st.Last.Finish.AuditID {
		t.Fatalf("a stopped import: %+v / %+v", st.Current, st.Last)
	}
}

// An import that fails before the importer reports its end still gets exactly one end row.
func TestImportStatusFailedImportsHaveAnEndRow(t *testing.T) {
	e := newImportStatusEnv(t)
	viewer := e.userWith("viewer", "subscribers:import_status")
	admin := e.as(e.superAdmin)

	// A ZIP that is not a ZIP.
	if code := e.upload(admin, "broken-secret.zip", "this is not a zip file"); code != http.StatusInternalServerError {
		t.Fatalf("broken zip: %d", code)
	}
	e.waitEnded(1)
	time.Sleep(100 * time.Millisecond)
	rows := e.finishRows()
	if len(rows) != 1 || !strings.Contains(string(rows[0].Detail), `"failed"`) || !strings.Contains(string(rows[0].Detail), `"extract"`) ||
		strings.Contains(string(rows[0].Detail), "broken-secret") || rows[0].Username != "sa" {
		t.Fatalf("end rows of a broken ZIP: %+v", rows)
	}
	st, _ := e.importStatus(viewer)
	if st.Last == nil || st.Last.Outcome != "failed" || st.Last.Finish.Reason != "extract" || st.Current.Status != "failed" || st.Current.FinishedAt == nil {
		t.Fatalf("status after a broken ZIP: %+v / %+v", st.Current, st.Last)
	}
	e.a.importer.Stop() // clear it, as the screen does

	// A CSV with no email column.
	if code := e.upload(admin, "no-email-secret.csv", "name\nx\ny\n"); code != 200 {
		t.Fatalf("csv without email: %d", code)
	}
	e.waitEnded(2)
	time.Sleep(100 * time.Millisecond)
	rows = e.finishRows()
	if len(rows) != 2 || !strings.Contains(string(rows[1].Detail), `"load"`) || strings.Contains(string(rows[1].Detail), "secret") {
		t.Fatalf("end rows of a CSV that cannot be read: %+v", rows)
	}
	// The same end again (a late callback) adds nothing.
	id := e.a.importer.GetStats().AxmImportID
	e.a.auditImportFailed(id, subimporter.Status{}, "load")
	if n := len(e.finishRows()); n != 2 {
		t.Fatalf("a second end row for one import: %d rows", n)
	}
	st, _ = e.importStatus(viewer)
	if st.Last.Outcome != "failed" || st.Last.Finish.Reason != "load" || st.Last.Start.AuditID != rows[1].ID-1 {
		t.Fatalf("status after an unreadable CSV: %+v", st.Last)
	}
}

// An import that is running when the app shuts down gets an end row, once, and the importer's
// own end that comes later does not add a second.
func TestImportStatusInterruptedAtShutdown(t *testing.T) {
	e := newImportStatusEnv(t)
	viewer := e.userWith("viewer", "subscribers:import_status")

	// Nothing runs: nothing is written.
	e.a.auditImportInterrupted()
	if n := len(e.finishRows()); n != 0 {
		t.Fatalf("an end row with no import: %d", n)
	}

	started, release := e.blockGate()
	if code := e.upload(e.as(e.superAdmin), "people.csv", bigCSV("shut")); code != 200 {
		t.Fatalf("import: %d", code)
	}
	e.waitGate(started)
	e.a.auditImportInterrupted()
	e.a.auditImportInterruptedWithin(2 * time.Second)
	rows := e.finishRows()
	if len(rows) != 1 || !strings.Contains(string(rows[0].Detail), `"interrupted"`) || !strings.Contains(string(rows[0].Detail), `"shutdown"`) || rows[0].Username != "sa" {
		t.Fatalf("end rows at shutdown: %+v", rows)
	}
	st, _ := e.importStatus(viewer)
	if st.Last.Outcome != "interrupted" || st.Last.Finish.Reason != "shutdown" {
		t.Fatalf("status: %+v", st.Last)
	}

	// The import goes on to its end (here: it is stopped); that end is not written again.
	release()
	e.call(e.a.StopImportSubscribers, e.as(e.superAdmin), "DELETE", "/api/import/subscribers", "", "")
	waitFor(t, "the import to end", func() bool {
		s := e.a.importer.GetStats().Status
		return s != subimporter.StatusImporting && s != subimporter.StatusStopping
	})
	time.Sleep(200 * time.Millisecond)
	if n := len(e.finishRows()); n != 1 {
		t.Fatalf("end rows after the importer ended: %d", n)
	}
}

// An import that began before this process started and has no end row: the restart may have
// cut it off. The audit log can also be unreadable without the call failing.
func TestImportStatusNoEndRowAndAuditError(t *testing.T) {
	e := newImportStatusEnv(t)
	viewer := e.userWith("viewer", "subscribers:import_status")
	e.a.auditAs(nil, auditImportStart, auditTarget{Type: auditTargetImport}, auditNoCount, map[string]any{"mode": "subscribe", "lists": []int{1, 2}})
	e.db.MustExec(`UPDATE axm_audit_log SET created_at = now() - interval '30 minutes' WHERE action = 'import.start'`)

	e.a.bootedAt = time.Now().UTC().Add(-time.Minute)
	st, _ := e.importStatus(viewer)
	if st.Last == nil || st.Last.Outcome != "no_end_row" || !st.Last.StartedBeforeBoot || st.Current.Status != "none" || st.Current.Running {
		t.Fatalf("started before this process: %+v / %+v", st.Current, st.Last)
	}

	// The same row, but this process was already up: the importer has nothing, so it is odd.
	e.a.bootedAt = time.Now().UTC().Add(-time.Hour)
	st, _ = e.importStatus(viewer)
	if st.Last.Outcome != "no_end_row" || st.Last.StartedBeforeBoot {
		t.Fatalf("started by this process, nothing running: %+v", st.Last)
	}

	e.db.MustExec(`ALTER TABLE axm_audit_log RENAME TO axm_audit_log_gone`)
	st, _ = e.importStatus(viewer)
	if st.Last != nil || st.AuditError == "" || st.Current.Status != "none" {
		t.Fatalf("an unreadable audit log: %+v", st)
	}
}

// The end row of an import is written late (here: held back by the callback) while the next
// import has started. The status of the next import is not taken from it, in memory or after a
// restart, and the late row carries its own import number.
func TestImportStatusLateEndRowBelongsToItsImport(t *testing.T) {
	e := newImportStatusEnv(t)
	viewer := e.userWith("viewer", "subscribers:import_status")
	hold, held := make(chan struct{}), make(chan struct{})
	var once sync.Once
	e.a.importer = subimporter.New(subimporter.Options{
		UpsertStmt:         e.q.UpsertSubscriber.Stmt,
		BlocklistStmt:      e.q.UpsertBlocklistSubscriber.Stmt,
		UpdateListDateStmt: e.q.UpdateListsDate.Stmt,
		PostCB: func(_ string, data any) error {
			once.Do(func() { close(held); <-hold }) // the first import's end waits
			e.a.auditImportFinish(data)
			return nil
		},
	}, e.db.DB, e.a.i18n)
	t.Cleanup(func() {
		select {
		case <-hold:
		default:
			close(hold)
		}
	})

	admin := e.as(e.superAdmin)
	if code := e.upload(admin, "a.csv", "email,name\nlate-a@example.org,A\n"); code != 200 {
		t.Fatalf("first import: %d", code)
	}
	idA := e.a.importer.GetStats().AxmImportID
	<-held
	waitFor(t, "the first import to end in memory", func() bool { return e.a.importer.GetStats().Status == subimporter.StatusFinished })

	// Memory says finished and there is no end row yet: the odd-looking state is brief.
	st, _ := e.importStatus(viewer)
	if st.Current.Status != "finished" || st.Last == nil || st.Last.Outcome != "no_end_row" || st.Last.Finish != nil {
		t.Fatalf("an end that is not written yet: %+v / %+v", st.Current, st.Last)
	}

	// The second import starts before the first one's end row is written.
	started, release := e.blockGate()
	if code := e.upload(admin, "b.csv", bigCSV("late")); code != 200 {
		t.Fatalf("second import: %d", code)
	}
	e.waitGate(started)
	close(hold)
	e.waitEnded(1)
	time.Sleep(100 * time.Millisecond)
	if rows := e.finishRows(); len(rows) != 1 || !strings.Contains(string(rows[0].Detail), `"import_id": `+itoa(idA)) {
		t.Fatalf("the late end row: %+v", rows)
	}
	st, _ = e.importStatus(viewer)
	if !st.Current.Running || st.Last == nil || st.Last.Outcome != "running" || st.Last.Finish != nil {
		t.Fatalf("the second import took the end of the first: %+v / %+v", st.Current, st.Last)
	}

	// After a restart (a new process that boots after the start): no end row, started before boot.
	e.a.importer = subimporter.New(subimporter.Options{}, e.db.DB, e.a.i18n)
	e.a.bootedAt = time.Now().UTC().Add(time.Minute)
	st, _ = e.importStatus(viewer)
	if st.Last.Outcome != "no_end_row" || !st.Last.StartedBeforeBoot || st.Last.Finish != nil {
		t.Fatalf("after a restart: %+v", st.Last)
	}
	release()
}
