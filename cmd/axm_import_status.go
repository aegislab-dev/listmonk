package main

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/knadh/listmonk/internal/subimporter"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
)

// The read-only status of the imports (LST-97). Who may call it: "subscribers:import_status"
// (this and nothing else of the import) and "subscribers:import". It gives no file name, no
// list name, no address and no import log.
//
// The importer keeps its state in memory, so a restart makes it "none" whatever it was before.
// What survives a restart is the audit log: the start of an import, its stop request and its
// end. "last" is read from there; "current" is the memory of this process.

// Outcomes of the last import.
const (
	importOutcomeRunning  = "running"
	importOutcomeNoEndRow = "no_end_row"
)

type importStatusCurrent struct {
	Status     string     `json:"status"`
	Running    bool       `json:"running"`
	ImportID   int        `json:"import_id"`
	Imported   int        `json:"imported"`
	Total      int        `json:"total"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

type importStatusStart struct {
	AuditID                     int64     `json:"audit_id"`
	At                          time.Time `json:"at"`
	Username                    string    `json:"username"`
	Mode                        string    `json:"mode"`
	Lists                       int       `json:"lists"`
	OverwriteUserinfo           bool      `json:"overwrite_userinfo"`
	OverwriteSubscriptionStatus bool      `json:"overwrite_subscription_status"`
}

type importStatusStop struct {
	AuditID  int64     `json:"audit_id"`
	At       time.Time `json:"at"`
	Imported int       `json:"imported"`
	Total    int       `json:"total"`
}

type importStatusFinish struct {
	AuditID  int64     `json:"audit_id"`
	At       time.Time `json:"at"`
	Status   string    `json:"status"`
	Imported int       `json:"imported"`
	Total    int       `json:"total"`
	Reason   string    `json:"reason"`
}

type importStatusLast struct {
	Outcome string `json:"outcome"`
	// StartedBeforeBoot: the import began before this process started. With no end row, that
	// is an import the restart may have cut off.
	StartedBeforeBoot bool                `json:"started_before_boot"`
	Start             importStatusStart   `json:"start"`
	Stop              *importStatusStop   `json:"stop"`
	Finish            *importStatusFinish `json:"finish"`
}

type importStatusResp struct {
	CheckedAt time.Time `json:"checked_at"`
	App       struct {
		Version  string    `json:"version"`
		BootedAt time.Time `json:"booted_at"`
	} `json:"app"`
	Current importStatusCurrent `json:"current"`
	Last    *importStatusLast   `json:"last"`
	// AuditError is set when the audit log could not be read; "current" is still filled.
	AuditError string `json:"audit_error"`
}

// importOutcome says how the last import went, from its audit rows. A row of import.finish
// decides. Without it the import is "running" if this process started it and is running one,
// and "no_end_row" otherwise (startedBeforeBoot tells whether this process had started yet).
func importOutcome(start *models.AuditEntry, finish *importStatusFinish, running bool, bootedAt time.Time) (outcome string, startedBeforeBoot bool) {
	startedBeforeBoot = start.CreatedAt.Before(bootedAt)
	switch {
	case finish != nil && finish.Status != "":
		return finish.Status, startedBeforeBoot
	case running && !startedBeforeBoot:
		return importOutcomeRunning, startedBeforeBoot
	}
	return importOutcomeNoEndRow, startedBeforeBoot
}

// importAuditDetail is the part of an import audit row's detail this API reads.
type importAuditDetail struct {
	Mode                        string            `json:"mode"`
	Lists                       []json.RawMessage `json:"lists"`
	OverwriteUserinfo           bool              `json:"overwrite_userinfo"`
	OverwriteSubscriptionStatus bool              `json:"overwrite_subscription_status"`
	// ImportID is the number of the import the row belongs to (0 on rows written before LST-97).
	ImportID int    `json:"import_id"`
	Status   string `json:"status"`
	Imported int    `json:"imported"`
	Total    int    `json:"total"`
	Reason   string `json:"reason"`
}

// lastImportFromAudit builds "last" from the audit rows of the import actions, newest first:
// the newest import.start and the stop and end rows written after it that carry its import
// number (rows with no number, from before LST-97, are taken as they come).
func lastImportFromAudit(rows []models.AuditEntry, running bool, bootedAt time.Time) *importStatusLast {
	var start *models.AuditEntry
	for i := range rows {
		if rows[i].Action == auditImportStart {
			start = &rows[i]
			break
		}
	}
	if start == nil {
		return nil
	}
	var d importAuditDetail
	json.Unmarshal(start.Detail, &d)
	startID := d.ImportID
	last := &importStatusLast{Start: importStatusStart{
		AuditID: start.ID, At: start.CreatedAt.UTC(), Username: start.Username, Mode: d.Mode, Lists: len(d.Lists),
		OverwriteUserinfo: d.OverwriteUserinfo, OverwriteSubscriptionStatus: d.OverwriteSubscriptionStatus,
	}}
	// The rows are newest first, so the first one of each kind after the start is the newest.
	for i := range rows {
		r := rows[i]
		if r.ID <= start.ID {
			continue
		}
		var rd importAuditDetail
		json.Unmarshal(r.Detail, &rd)
		// A stop or end row is written late when the import before it was slow to end (its
		// views are refreshed first, or the process was cut off): by number, it is still not
		// the end of this import.
		if startID != 0 && rd.ImportID != 0 && rd.ImportID != startID {
			continue
		}
		switch {
		case r.Action == auditImportStop && last.Stop == nil:
			last.Stop = &importStatusStop{AuditID: r.ID, At: r.CreatedAt.UTC(), Imported: rd.Imported, Total: rd.Total}
		case r.Action == auditImportFinish && last.Finish == nil:
			f := &importStatusFinish{AuditID: r.ID, At: r.CreatedAt.UTC(), Status: rd.Status, Total: rd.Total, Reason: rd.Reason}
			if r.Count.Valid {
				f.Imported = r.Count.Int
			}
			last.Finish = f
		}
	}
	last.Outcome, last.StartedBeforeBoot = importOutcome(start, last.Finish, running, bootedAt)
	return last
}

// GetImportStatus returns what the importer is doing now and how the last import went.
func (a *App) GetImportStatus(c echo.Context) error {
	st := a.importer.GetStats()
	running := st.Status == subimporter.StatusImporting || st.Status == subimporter.StatusStopping

	out := importStatusResp{CheckedAt: time.Now().UTC()}
	out.App.Version = versionString
	out.App.BootedAt = a.bootedAt.UTC()
	out.Current = importStatusCurrent{
		Status: st.Status, Running: running, ImportID: st.AxmImportID, Imported: st.Imported, Total: st.Total,
		StartedAt: st.StartedAt, FinishedAt: st.FinishedAt,
	}

	// A failed read of the audit log is not an error of this call: the memory state above is
	// what a check just before a restart needs.
	rows, _, err := a.core.QueryAudit(models.AuditFilter{
		Actions: []string{auditImportStart, auditImportStop, auditImportFinish}, Limit: 50,
	})
	if err != nil {
		a.log.Printf("error reading the audit log for the import status: %v", err)
		out.AuditError = "audit_query_failed"
	} else {
		out.Last = lastImportFromAudit(rows, running, out.App.BootedAt)
	}
	return c.JSON(http.StatusOK, okResp{out})
}
