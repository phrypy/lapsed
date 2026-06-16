// Command lapsed finds the scheduled jobs that silently died: cron and launchd
// jobs that will never fire, can't be parsed, point at a missing program, or
// whose last run the OS recorded as failed. It reads what already exists — no
// instrumentation, no agent, no telemetry — and never claims a job is dead
// unless it can prove it.
package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/phrypy/lapsed/internal/analyze"
	"github.com/phrypy/lapsed/internal/collect"
	"github.com/phrypy/lapsed/internal/render"
	"github.com/phrypy/lapsed/internal/scheduler"
	"github.com/phrypy/lapsed/internal/sources"
)

//go:embed sources.toml
var defaultSources []byte

// version is overridden at release time via -ldflags "-X main.version=...".
var version = "dev"

const (
	exitOK     = 0
	exitLapsed = 1
	exitUsage  = 2
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	fs := flag.NewFlagSet("lapsed", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var (
		jsonOut     = fs.Bool("json", false, "emit JSON (schemaVersion-tagged)")
		ciMode      = fs.Bool("ci", false, "exit 1 if any job has lapsed")
		only        = fs.String("only", "", "limit to one scheduler: cron | launchd")
		sourcesPath = fs.String("sources", "", "path to a custom sources.toml")
		listQuirks  = fs.Bool("list-quirks", false, "list the sourced scheduler facts lapsed relies on")
		noRedact    = fs.Bool("no-redact", false, "do NOT redact secrets in shown command-lines")
		showVer     = fs.Bool("version", false, "print version and exit")
		noColor     = fs.Bool("no-color", false, "disable colored output")
	)
	fs.Usage = func() { usage(fs) }

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if *showVer {
		fmt.Println("lapsed", version)
		return exitOK
	}

	db, err := loadSources(*sourcesPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return exitUsage
	}
	if *listQuirks {
		render.ListQuirks(os.Stdout, db)
		return exitOK
	}

	switch *only {
	case "", "cron", "launchd":
	default:
		fmt.Fprintf(os.Stderr, "error: --only must be cron or launchd, got %q\n", *only)
		return exitUsage
	}

	var jobs []scheduler.Job
	if *only != "launchd" {
		jobs = append(jobs, collect.Cron()...)
	}
	if *only != "cron" {
		jobs = append(jobs, collect.Launchd()...)
	}
	if len(jobs) == 0 {
		render.NoJobs(os.Stdout)
		return exitOK
	}

	lastExit := collect.LastExit(jobs)
	verdicts := analyze.Jobs(jobs, time.Now(), lastExit)

	redactOn := !*noRedact
	if *jsonOut {
		if err := render.JSON(os.Stdout, verdicts, redactOn); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return exitUsage
		}
	} else {
		render.Human(os.Stdout, verdicts, colorEnabled(*noColor), redactOn)
	}

	if *ciMode && anyLapsed(verdicts) {
		return exitLapsed
	}
	return exitOK
}

func anyLapsed(verdicts []scheduler.Verdict) bool {
	for _, v := range verdicts {
		if v.Status.Lapsed() {
			return true
		}
	}
	return false
}

func loadSources(path string) (*sources.DB, error) {
	data := defaultSources
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		data = b
	}
	return sources.Load(data)
}

func colorEnabled(noColor bool) bool {
	if noColor || os.Getenv("NO_COLOR") != "" {
		return false
	}
	info, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func usage(fs *flag.FlagSet) {
	fmt.Fprint(os.Stderr, `lapsed - find the scheduled jobs that silently died

USAGE:
  lapsed [flags]

  Reads the current user's cron and launchd jobs and reports which have lapsed:
  never-fires, malformed, orphaned (missing program), or last-run-failed. Jobs
  it cannot fully read are reported "unverified", never "dead".

EXAMPLES:
  lapsed                     check this user's cron + launchd jobs
  lapsed --ci                exit 1 if anything has lapsed (use in CI / a digest)
  lapsed --only launchd      only launchd agents
  lapsed --json              machine-readable (schemaVersion-tagged)
  lapsed --list-quirks       show the sourced facts lapsed relies on

FLAGS:
`)
	fs.PrintDefaults()
}
