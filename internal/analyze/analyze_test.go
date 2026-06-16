package analyze

import (
	"testing"
	"time"

	"github.com/phrypy/lapsed/internal/scheduler"
)

var now = time.Date(2026, 6, 17, 14, 23, 0, 0, time.UTC)

func analyzeOne(j scheduler.Job, lastExit map[string]int) scheduler.Verdict {
	return Jobs([]scheduler.Job{j}, now, lastExit)[0]
}

func TestStatuses(t *testing.T) {
	tests := []struct {
		name     string
		job      scheduler.Job
		lastExit map[string]int
		want     scheduler.Status
	}{
		{
			name: "healthy cron",
			job:  scheduler.Job{Kind: scheduler.Cron, ID: "a", Command: "/bin/sh -c backup", CronExpr: "0 3 * * *"},
			want: scheduler.Healthy,
		},
		{
			name: "never fires",
			job:  scheduler.Job{Kind: scheduler.Cron, ID: "b", Command: "echo hi", CronExpr: "0 0 30 2 *"},
			want: scheduler.NeverFires,
		},
		{
			name: "malformed",
			job:  scheduler.Job{Kind: scheduler.Cron, ID: "c", Command: "echo hi", CronExpr: "0 0 * *"},
			want: scheduler.Malformed,
		},
		{
			name: "disabled",
			job:  scheduler.Job{Kind: scheduler.Launchd, ID: "d", Disabled: true, CronExpr: "0 3 * * *"},
			want: scheduler.Disabled,
		},
		{
			name: "event only",
			job:  scheduler.Job{Kind: scheduler.Launchd, ID: "e", Event: true},
			want: scheduler.EventOnly,
		},
		{
			name: "reboot is event only",
			job:  scheduler.Job{Kind: scheduler.Cron, ID: "f", CronExpr: "@reboot"},
			want: scheduler.EventOnly,
		},
		{
			name: "orphaned program",
			job:  scheduler.Job{Kind: scheduler.Cron, ID: "g", Command: "/no/such/binary --run", CronExpr: "0 3 * * *"},
			want: scheduler.Orphaned,
		},
		{
			name:     "last run failed",
			job:      scheduler.Job{Kind: scheduler.Launchd, ID: "h", Command: "/bin/sh -c x", CronExpr: "0 3 * * *"},
			lastExit: map[string]int{"h": 1},
			want:     scheduler.Failed,
		},
		{
			name:     "last run ok stays healthy",
			job:      scheduler.Job{Kind: scheduler.Launchd, ID: "i", Command: "/bin/sh -c x", CronExpr: "0 3 * * *"},
			lastExit: map[string]int{"i": 0},
			want:     scheduler.Healthy,
		},
		{
			name: "no schedule is unverified not dead",
			job:  scheduler.Job{Kind: scheduler.Launchd, ID: "j", Command: "/bin/true"},
			want: scheduler.Unverified,
		},
		{
			name: "interval job healthy",
			job:  scheduler.Job{Kind: scheduler.Launchd, ID: "k", Command: "/bin/sh -c poll", EveryN: time.Hour},
			want: scheduler.Healthy,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := analyzeOne(tt.job, tt.lastExit)
			if got.Status != tt.want {
				t.Fatalf("Status = %q, want %q (reason: %s)", got.Status, tt.want, got.Reason)
			}
		})
	}
}

// TestAmbiguousProgramNotOrphaned is the anti-false-positive guard: a bare
// PATH-resolved command must never be called orphaned just because it isn't an
// absolute path on disk.
func TestAmbiguousProgramNotOrphaned(t *testing.T) {
	j := scheduler.Job{Kind: scheduler.Cron, ID: "x", Command: "definitely-not-a-real-cmd --go", CronExpr: "0 3 * * *"}
	if got := analyzeOne(j, nil); got.Status == scheduler.Orphaned {
		t.Fatalf("ambiguous PATH command wrongly flagged Orphaned")
	}
}
