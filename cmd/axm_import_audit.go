package main

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/subimporter"
	"github.com/labstack/echo/v4"
)

// importActor is who started the import that runs now. Only one import runs at a time, so
// the end of it (the importer's PostCB) is written as an action of that user.
type importActor struct {
	user auth.User
	ok   bool
}

// importStarted writes the import.start row and remembers who started the import.
// The file name is not stored; the list names and the options are.
func (a *App) importStarted(c echo.Context, opt subimporter.SessionOpt, id int) {
	u := auth.GetUser(c)
	a.importMu.Lock()
	a.importBy = importActor{user: u, ok: true}
	a.importMu.Unlock()

	a.audit(c, auditImportStart, auditTarget{Type: auditTargetImport}, auditNoCount, map[string]any{
		// import_id ties the stop and end rows to this import, however late they are written (LST-97).
		"import_id": id,
		"mode":      opt.Mode, "subscription_status": opt.SubStatus,
		"lists":                         a.listRefs(opt.ListIDs),
		"overwrite_userinfo":            opt.Overwrite || opt.OverwriteUserInfo,
		"overwrite_subscription_status": opt.Overwrite || opt.OverwriteSubStatus,
	})
}

// auditImportFinish is called when the importer reports the end of an import (its PostCB).
// data is the importer's status template: Name, Status, Imported and Total.
func (a *App) auditImportFinish(data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	var st struct {
		Status   string
		Imported int
		Total    int
		// AxmRejected: rows the address rules refused, by reason (LST-53).
		AxmRejected map[string]int
		// AxmWarned: rows imported with a warning, by reason (LST-56).
		AxmWarned map[string]int
		// AxmImportID: the number of the import this is the end of (LST-97).
		AxmImportID int
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return
	}
	detail := map[string]any{"status": strings.ToLower(st.Status), "total": st.Total, "import_id": st.AxmImportID}
	if len(st.AxmRejected) > 0 {
		// Counts only: the refused addresses are not written to the audit log.
		detail["rejected"] = st.AxmRejected
	}
	if len(st.AxmWarned) > 0 {
		detail["warned"] = st.AxmWarned
	}
	a.auditImportEnd(st.AxmImportID, st.Imported, detail)
}

// auditImportEnd writes the import.finish row of import id as an action of the user who started
// it, unless that import has its end row already. The importer's callback, a failed upload and
// a shutdown all end an import, and each import gets one end row (LST-97). An id of 0 is an
// end that does not say which import it is: it is written.
func (a *App) auditImportEnd(id, imported int, detail map[string]any) {
	a.importMu.Lock()
	if id > 0 && a.importEndedID == id {
		a.importMu.Unlock()
		return
	}
	if id > 0 {
		a.importEndedID = id
	}
	by := a.importBy
	a.importMu.Unlock()

	var u *auth.User
	if by.ok {
		u = &by.user
	}
	a.auditAs(u, auditImportFinish, auditTarget{Type: auditTargetImport}, imported, detail)
}

// auditImportFailed writes the end of an import that failed before the importer could report
// it (the ZIP could not be opened, the CSV could not be read). reason is a fixed word: no file
// name, path or error text goes into the log.
func (a *App) auditImportFailed(id int, st subimporter.Status, reason string) {
	a.auditImportEnd(id, st.Imported, map[string]any{"status": subimporter.StatusFailed, "total": st.Total, "reason": reason, "import_id": id})
}

// loadImportCSV reads the CSV of an import. When it fails, the importer only marks the import
// as failed and never calls its callback, so the end is written here.
func (a *App) loadImportCSV(sess *subimporter.Session, started subimporter.Status, path string, delim rune) {
	err := sess.LoadCSV(path, delim)
	if err == nil || errors.Is(err, subimporter.ErrIsImporting) {
		return
	}
	st := a.importer.GetStats()
	if st.AxmImportID != started.AxmImportID {
		st = started
	}
	a.auditImportFailed(started.AxmImportID, st, "load")
}

// auditImportInterrupted writes the end of an import that is still running while the app shuts
// down or reloads. The count is what the importer had committed; the batch it had open is not
// in it. If the process is killed before this runs, no row is written: the status API tells
// that case by the time the app started (LST-97).
func (a *App) auditImportInterrupted() {
	st := a.importer.GetStats()
	if st.Status != subimporter.StatusImporting && st.Status != subimporter.StatusStopping {
		return
	}
	a.auditImportEnd(st.AxmImportID, st.Imported, map[string]any{"status": "interrupted", "total": st.Total, "reason": "shutdown", "import_id": st.AxmImportID})
}

// auditImportInterruptedWithin is auditImportInterrupted with a limit: the shutdown has a few
// seconds in all, and a slow DB must not use them.
func (a *App) auditImportInterruptedWithin(limit time.Duration) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.auditImportInterrupted()
	}()
	select {
	case <-done:
	case <-time.After(limit):
		a.log.Println("the audit row for the interrupted import took too long and was left out")
	}
}
