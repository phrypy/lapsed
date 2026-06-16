// Package analyze turns normalized jobs into verdicts.
//
// Every branch here answers one question: can we PROVE this? A negative verdict
// (NeverFires, Malformed, Orphaned, Failed) is only ever returned when it
// follows from the job's config or an OS-recorded signal. Everything else is
// Healthy (it will fire and nothing says it failed) or Unverified (we don't
// know — and we say so rather than guess). This file is where lapsed earns or
// loses trust, so it is kept deliberately boring.
package analyze

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/phrypy/lapsed/internal/cron"
	"github.com/phrypy/lapsed/internal/scheduler"
)

// Jobs analyzes every job as of `now`. lastExit maps a job ID to the exit code
// the OS recorded for its last run (already decoded); a job with no entry has
// no known last-run, which is treated as "not a failure", never as a failure.
func Jobs(jobs []scheduler.Job, now time.Time, lastExit map[string]int) []scheduler.Verdict {
	out := make([]scheduler.Verdict, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, one(j, now, lastExit))
	}
	return out
}

func one(j scheduler.Job, now time.Time, lastExit map[string]int) scheduler.Verdict {
	v := scheduler.Verdict{Job: j}

	switch {
	case j.Disabled:
		v.Status = scheduler.Disabled
		v.Reason = "explicitly disabled"
		return v

	case j.Event:
		v.Status = scheduler.EventOnly
		v.Reason = "runs on an event (load/boot/watch), not a time schedule"
		return v

	case j.EveryN > 0:
		next := now.Add(j.EveryN)
		v.NextFire = &next
		return withLastRun(v, j, lastExit, fmt.Sprintf("fires every %s", j.EveryN))

	case j.CronExpr != "":
		s, err := cron.Parse(j.CronExpr)
		if err == cron.ErrReboot {
			v.Status = scheduler.EventOnly
			v.Reason = "@reboot: runs at boot, not on a time schedule"
			return v
		}
		if err != nil {
			v.Status = scheduler.Malformed
			v.Reason = err.Error()
			return v
		}
		next, ok := s.Next(now)
		if !ok {
			v.Status = scheduler.NeverFires
			v.Reason = "schedule is valid but matches no real date within 5 years"
			return v
		}
		v.NextFire = &next
		return withLastRun(v, j, lastExit, "next fire "+next.Format("2006-01-02 15:04"))

	default:
		// No schedule we could read (binary plist, calendar array, unknown
		// shape). We do NOT call this dead.
		v.Status = scheduler.Unverified
		v.Reason = "no readable schedule; not enough to judge"
		return v
	}
}

// withLastRun layers the orphaned- and failed-checks on top of a job we already
// know is scheduled to fire. Order matters: a missing program is a stronger,
// config-provable fact than a recorded exit code.
func withLastRun(v scheduler.Verdict, j scheduler.Job, lastExit map[string]int, healthyReason string) scheduler.Verdict {
	if prog, missing := orphanedProgram(j.Command); missing {
		v.Status = scheduler.Orphaned
		v.Reason = "program does not exist: " + prog
		v.NextFire = nil
		return v
	}
	if code, ok := lastExit[j.ID]; ok {
		c := code
		v.LastExit = &c
		if code != 0 {
			v.Status = scheduler.Failed
			v.Reason = fmt.Sprintf("OS recorded last exit %d", code)
			return v
		}
	}
	v.Status = scheduler.Healthy
	v.Reason = healthyReason
	return v
}

// orphanedProgram reports the program path only when we can PROVE it is gone:
// the first token is an absolute path that does not exist. Anything ambiguous
// (a bare command resolved via PATH, a `sh -c` wrapper) returns missing=false,
// because a wrong "orphaned" verdict is exactly the failure we refuse to ship.
func orphanedProgram(command string) (prog string, missing bool) {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return "", false
	}
	first := fields[0]
	if !strings.HasPrefix(first, "/") {
		return "", false
	}
	if _, err := os.Stat(first); err != nil && os.IsNotExist(err) {
		return first, true
	}
	return "", false
}
