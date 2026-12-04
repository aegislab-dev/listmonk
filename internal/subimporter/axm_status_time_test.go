package subimporter

import (
	"testing"
	"time"
)

// LST-97: the status says when the import began and when it ended.
func TestStatusHasStartAndEndTimes(t *testing.T) {
	im := New(Options{PostCB: func(string, any) error { return nil }}, nil, nil)
	if st := im.GetStats(); st.StartedAt != nil || st.FinishedAt != nil {
		t.Fatalf("idle: %+v", st)
	}

	before := time.Now().UTC().Add(-time.Second)
	s, err := im.NewSession(SessionOpt{Filename: "x.csv"})
	if err != nil {
		t.Fatal(err)
	}
	st := im.GetStats()
	if st.StartedAt == nil || st.StartedAt.Before(before) || st.FinishedAt != nil {
		t.Fatalf("running: %+v", st)
	}
	started := *st.StartedAt

	// A snapshot is not changed by what happens to the import later.
	s.finish(StatusFailed)
	end := im.GetStats()
	if end.Status != StatusFailed || end.FinishedAt == nil || end.FinishedAt.Before(started) || *end.StartedAt != started {
		t.Fatalf("ended: %+v", end)
	}
	if st.FinishedAt != nil {
		t.Fatal("an earlier snapshot changed")
	}

	// The end time is set once.
	first := *end.FinishedAt
	time.Sleep(2 * time.Millisecond)
	im.setStatus(StatusFailed)
	if got := im.GetStats(); *got.FinishedAt != first {
		t.Fatalf("the end time moved: %v -> %v", first, got.FinishedAt)
	}

	// Clearing the import clears both times; a new import has its own.
	im.StopImport(0)
	if got := im.GetStats(); got.Status != StatusNone || got.StartedAt != nil || got.FinishedAt != nil {
		t.Fatalf("cleared: %+v", got)
	}
	if _, err := im.NewSession(SessionOpt{Filename: "y.csv"}); err != nil {
		t.Fatal(err)
	}
	if got := im.GetStats(); got.StartedAt == nil || got.FinishedAt != nil {
		t.Fatalf("second import: %+v", got)
	}

	// Failing before the importer reports the end (ExtractZIP, LoadCSV) also stamps the end.
	im.setStatus(StatusFailed)
	if got := im.GetStats(); got.FinishedAt == nil {
		t.Fatal("setStatus(failed) left no end time")
	}
}
