package main

import (
	"testing"
	"time"

	"github.com/knadh/listmonk/models"
	null "gopkg.in/volatiletech/null.v6"
)

// LST-97: how the last import went, from the audit rows alone (no database).

func importAuditRow(id int64, action string, at time.Time, count int, detail string) models.AuditEntry {
	e := models.AuditEntry{ID: id, CreatedAt: at, Action: action, Username: "kim", Detail: []byte(detail)}
	if count >= 0 {
		e.Count = null.IntFrom(count)
	}
	return e
}

func TestImportOutcome(t *testing.T) {
	boot := time.Date(2026, 12, 5, 5, 30, 0, 0, time.UTC)
	before, after := boot.Add(-time.Hour), boot.Add(time.Minute)
	finish := func(status string) *importStatusFinish { return &importStatusFinish{Status: status} }
	for _, c := range []struct {
		name       string
		started    time.Time
		finish     *importStatusFinish
		running    bool
		wantOut    string
		wantBefore bool
	}{
		{"finished", before, finish("finished"), false, "finished", true},
		{"stopped", after, finish("stopped"), false, "stopped", false},
		{"failed", after, finish("failed"), false, "failed", false},
		{"interrupted", before, finish("interrupted"), false, "interrupted", true},
		{"an end row wins over a running import", after, finish("finished"), true, "finished", false},
		{"no end row, started by this process, running", after, nil, true, "running", false},
		{"no end row, started before this process, nothing running", before, nil, false, "no_end_row", true},
		{"no end row, started before this process, a newer import runs", before, nil, true, "no_end_row", true},
		{"no end row, started by this process, nothing running", after, nil, false, "no_end_row", false},
		{"an end row with no status says nothing", after, finish(""), false, "no_end_row", false},
	} {
		start := &models.AuditEntry{CreatedAt: c.started}
		out, was := importOutcome(start, c.finish, c.running, boot)
		if out != c.wantOut || was != c.wantBefore {
			t.Errorf("%s: got %s/%v, want %s/%v", c.name, out, was, c.wantOut, c.wantBefore)
		}
	}
}

func TestLastImportFromAudit(t *testing.T) {
	boot := time.Date(2026, 12, 5, 5, 30, 0, 0, time.UTC)
	t0 := boot.Add(-3 * time.Hour)
	startDetail := `{"mode":"subscribe","lists":[{"id":1,"name":"Secret list"},{"id":2,"name":"Other"}],"overwrite_userinfo":true,"overwrite_subscription_status":false}`

	// No import at all, or only the end of one whose start is gone: nothing to say.
	if got := lastImportFromAudit(nil, false, boot); got != nil {
		t.Fatalf("no rows: %+v", got)
	}
	if got := lastImportFromAudit([]models.AuditEntry{importAuditRow(9, auditImportFinish, t0, 5, `{"status":"finished"}`)}, false, boot); got != nil {
		t.Fatalf("an end row without its start: %+v", got)
	}

	// Newest first: finish, stop, start of the last import; the older import is not mixed in.
	rows := []models.AuditEntry{
		importAuditRow(14, auditImportFinish, t0.Add(3*time.Minute), 300, `{"status":"stopped","total":5000}`),
		importAuditRow(13, auditImportStop, t0.Add(2*time.Minute), -1, `{"imported":120,"total":5000}`),
		importAuditRow(12, auditImportStart, t0, -1, startDetail),
		importAuditRow(11, auditImportFinish, t0.Add(-time.Hour), 7, `{"status":"finished","total":7}`),
		importAuditRow(10, auditImportStart, t0.Add(-2*time.Hour), -1, `{"mode":"blocklist","lists":[]}`),
	}
	got := lastImportFromAudit(rows, false, boot)
	if got == nil || got.Outcome != "stopped" || got.Start.AuditID != 12 || got.Start.Lists != 2 || !got.Start.OverwriteUserinfo ||
		got.Start.OverwriteSubscriptionStatus || got.Start.Mode != "subscribe" ||
		got.Stop == nil || got.Stop.AuditID != 13 || got.Stop.Imported != 120 ||
		got.Finish == nil || got.Finish.AuditID != 14 || got.Finish.Imported != 300 || got.Finish.Total != 5000 || !got.StartedBeforeBoot {
		t.Fatalf("last import: %+v", got)
	}

	// A start with no later row: no end row, from before this process.
	got = lastImportFromAudit(rows[2:], false, boot)
	if got == nil || got.Outcome != "no_end_row" || !got.StartedBeforeBoot || got.Stop != nil || got.Finish != nil || got.Start.AuditID != 12 {
		t.Fatalf("a start with no end: %+v", got)
	}
}
