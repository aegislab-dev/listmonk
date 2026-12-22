package core

import (
	"testing"

	"github.com/knadh/listmonk/models"
)

// LST-127: which runs make the skipped sums a minimum.
func TestSkipsMinimum(t *testing.T) {
	open := func(id string) skipRun { return skipRun{Run: id} }
	closed := func(id string) skipRun { return skipRun{Run: id, Closed: true} }
	running, finished := models.CampaignStatusRunning, models.CampaignStatusFinished
	for _, tc := range []struct {
		name    string
		runs    []skipRun
		status  string
		current string
		want    bool
	}{
		{"all closed", []skipRun{closed("b"), closed("a")}, finished, "", false},
		{"an open run, finished", []skipRun{closed("b"), open("a")}, finished, "", true},
		{"the latest open run sends now (not known which)", []skipRun{open("b"), closed("a")}, running, "", false},
		{"the latest open run is the one that sends now", []skipRun{open("b"), closed("a")}, running, "b", false},
		{"killed run latest, the new run has not recorded yet", []skipRun{open("a")}, running, "b", true},
		{"killed run under the run that sends now", []skipRun{open("b"), open("a")}, running, "b", true},
		{"killed run under the latest (not known which sends)", []skipRun{open("b"), open("a")}, running, "", true},
	} {
		if got := skipsMinimum(tc.runs, tc.status, tc.current); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
