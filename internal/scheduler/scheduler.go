// Package scheduler holds the types lapsed uses to describe scheduled jobs and
// the verdicts it reaches about them, normalized across cron and launchd.
//
// The cardinal rule lives here, in the Status type: lapsed only asserts a
// negative verdict (NeverFires, Failed, Orphaned, Malformed) when that verdict
// is PROVABLE — from the job's own configuration, or from a signal the OS
// itself recorded. When it cannot prove a job is dead, the status is
// Unverified. A false "your job is dead" is the one bug that would make an
// X-ray tool worthless, so the type system is built to make silence the
// default, not a guess.
package scheduler

import "time"

// Kind identifies which scheduler a job came from.
type Kind string

const (
	Cron    Kind = "cron"
	Launchd Kind = "launchd"
	Systemd Kind = "systemd" // reserved for the hardened v1.1; not parsed in v1.
)

// Status is lapsed's verdict for a single job.
type Status string

const (
	// Healthy: scheduled, will fire again, and no recorded failure.
	Healthy Status = "healthy"
	// NeverFires: the schedule parses but can never match a real instant
	// (e.g. Feb 30). Provable from config alone.
	NeverFires Status = "never-fires"
	// Malformed: the schedule expression cannot be parsed.
	Malformed Status = "malformed"
	// Disabled: present but explicitly switched off.
	Disabled Status = "disabled"
	// Orphaned: the program the job runs is an absolute path that does not
	// exist. Provable from the filesystem.
	Orphaned Status = "orphaned"
	// Failed: the OS recorded a non-zero last exit for this job.
	Failed Status = "last-run-failed"
	// EventOnly: runs on an event (launchd RunAtLoad/WatchPaths, cron @reboot),
	// not on a time schedule — so "lapsed" doesn't apply to it.
	EventOnly Status = "event-only"
	// Unverified: lapsed could not prove anything. This is not a claim that the
	// job is fine; it is an admission that we don't know. Never an alarm.
	Unverified Status = "unverified"
)

// Lapsed reports whether s is a verdict worth alarming on (a real finding),
// which is what --ci gates on.
func (s Status) Lapsed() bool {
	switch s {
	case NeverFires, Malformed, Orphaned, Failed:
		return true
	default:
		return false
	}
}

// Job is one scheduled job, normalized across schedulers. Exactly one of
// CronExpr / EveryN / Event describes how it is triggered; analyze reads those
// to compute a verdict, so adding a new scheduler means populating these
// fields, not touching the verdict engine.
type Job struct {
	Kind     Kind
	ID       string // launchd Label, or a short cron label
	Source   string // file (or "crontab") the job came from
	Command  string // raw command; ALWAYS redacted before display
	Disabled bool

	CronExpr string        // a 5-field cron expression, if time-scheduled this way
	EveryN   time.Duration // a fixed interval (launchd StartInterval), if >0
	Event    bool          // event-driven (RunAtLoad/WatchPaths/@reboot)
}

// Verdict is a Job plus the analyzed Status and the proof behind it.
type Verdict struct {
	Job      Job
	Status   Status
	NextFire *time.Time // nil if unknown, never-fires, or event-only
	LastExit *int       // nil if the OS recorded nothing we can read
	Reason   string     // one line: the proof, or why it's unverified
}
