// Package render formats verdicts for humans and machines. Command-lines are
// redacted here unless redaction is explicitly turned off, because this is the
// last point before a secret could reach a screen, a scrollback, or a digest.
package render

import (
	"fmt"
	"io"
	"strings"

	"github.com/phrypy/lapsed/internal/redact"
	"github.com/phrypy/lapsed/internal/scheduler"
	"github.com/phrypy/lapsed/internal/sources"
)

type palette struct {
	green, yellow, red, dim, bold, reset string
}

func newPalette(color bool) palette {
	if !color {
		return palette{}
	}
	return palette{
		green:  "\x1b[32m",
		yellow: "\x1b[33m",
		red:    "\x1b[31m",
		dim:    "\x1b[2m",
		bold:   "\x1b[1m",
		reset:  "\x1b[0m",
	}
}

// Human writes the human-readable report.
func Human(w io.Writer, verdicts []scheduler.Verdict, color, redactOn bool) {
	p := newPalette(color)
	healthy, lapsed := 0, 0
	for _, v := range verdicts {
		switch {
		case v.Status.Lapsed():
			lapsed++
		case v.Status == scheduler.Healthy:
			healthy++
		}
	}

	fmt.Fprintf(w, "%slapsed%s · %d job%s · %d healthy · %s%d lapsed%s\n\n",
		p.bold, p.reset, len(verdicts), plural(len(verdicts)), healthy,
		lapsedColor(p, lapsed), lapsed, p.reset)

	for _, v := range verdicts {
		writeVerdict(w, v, p, redactOn)
	}

	if lapsed == 0 {
		fmt.Fprintf(w, "\n%sNothing lapsed. Every scheduled job will fire and none reported a failure.%s\n", p.dim, p.reset)
	}
}

func writeVerdict(w io.Writer, v scheduler.Verdict, p palette, redactOn bool) {
	glyph, col := glyphFor(v.Status, p)
	next := ""
	if v.NextFire != nil {
		next = "  " + p.dim + "next " + v.NextFire.Format("2006-01-02 15:04") + p.reset
	}
	fmt.Fprintf(w, "  %s%s%s %-26s %s%-15s%s %s%s\n",
		col, glyph, p.reset, truncate(v.Job.ID, 26),
		col, v.Status, p.reset, v.Reason, next)

	cmd := v.Job.Command
	if redactOn {
		cmd = redact.Command(cmd)
	}
	fmt.Fprintf(w, "        %s%s · %s%s%s\n",
		p.dim, string(v.Job.Kind), scheduleOf(v.Job), commandSuffix(cmd), p.reset)
}

func scheduleOf(j scheduler.Job) string {
	switch {
	case j.Event:
		return "event"
	case j.EveryN > 0:
		return "every " + j.EveryN.String()
	case j.CronExpr != "":
		return j.CronExpr
	default:
		return "(no schedule read)"
	}
}

func commandSuffix(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return ""
	}
	return " · " + cmd
}

func glyphFor(s scheduler.Status, p palette) (glyph, color string) {
	switch {
	case s == scheduler.Healthy:
		return "✓", p.green
	case s.Lapsed():
		return "✗", p.red
	default:
		return "·", p.dim // disabled / event-only / unverified
	}
}

func lapsedColor(p palette, n int) string {
	if n > 0 {
		return p.red
	}
	return p.green
}

// NoJobs prints the empty state.
func NoJobs(w io.Writer) {
	fmt.Fprintln(w, "No scheduled jobs found for the current user (cron, launchd).")
	fmt.Fprintln(w, "Nothing to inspect.")
}

// ListQuirks prints the sourced scheduler facts lapsed relies on.
func ListQuirks(w io.Writer, db *sources.DB) {
	fmt.Fprintln(w, "Scheduler facts lapsed relies on (from sources.toml):")
	fmt.Fprintln(w)
	for _, q := range db.Quirks {
		fmt.Fprintf(w, "  [%s/%s] %s\n", q.Scheduler, q.Platform, q.Topic)
		fmt.Fprintf(w, "    %s\n", q.Detail)
		fmt.Fprintf(w, "    source: %s (verified %s)\n\n", q.Source, q.LastVerified)
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func truncate(s string, max int) string {
	if len([]rune(s)) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}
