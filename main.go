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
	"strconv"
	"strings"
	"time"

	"github.com/phrypy/lapsed/internal/analyze"
	"github.com/phrypy/lapsed/internal/collect"
	"github.com/phrypy/lapsed/internal/install"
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
	// Subcommands (no leading dash). Bare scan mode takes no positional args, so
	// any plain word must be a command.
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "install":
			return cmdInstall(args[1:])
		case "uninstall":
			return cmdUninstall(args[1:])
		case "digest":
			return cmdDigest()
		default:
			fmt.Fprintf(os.Stderr, "error: unknown command %q (try: install, uninstall, digest, or no command to scan)\n", args[0])
			return exitUsage
		}
	}

	fs := flag.NewFlagSet("lapsed", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var (
		jsonOut     = fs.Bool("json", false, "emit JSON (schemaVersion-tagged)")
		ciMode      = fs.Bool("ci", false, "exit 1 if any job has lapsed")
		only        = fs.String("only", "", "limit to one scheduler: cron | launchd")
		crontabPath = fs.String("crontab", "", "lint a crontab FILE instead of the live crontab (great for CI)")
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
		if *crontabPath != "" {
			cronJobs, err := collect.CronFrom(*crontabPath)
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return exitUsage
			}
			jobs = append(jobs, cronJobs...)
		} else {
			jobs = append(jobs, collect.Cron()...)
		}
	}
	if *only != "cron" && *crontabPath == "" {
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

func cmdInstall(args []string) int {
	fs := flag.NewFlagSet("lapsed install", flag.ContinueOnError)
	at := fs.String("at", "09:00", "time of day for the daily digest (HH:MM)")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	hour, minute, err := parseHHMM(*at)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return exitUsage
	}
	p, err := install.Resolve()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return exitUsage
	}
	if err := install.Install(os.Stdout, p, hour, minute); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return exitUsage
	}
	return exitOK
}

func cmdUninstall(_ []string) int {
	p, err := install.Resolve()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return exitUsage
	}
	if err := install.Uninstall(os.Stdout, p); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return exitUsage
	}
	return exitOK
}

// cmdDigest is what the scheduled job runs: it scans, writes the cached report
// and the login alert, and prints a one-line status.
func cmdDigest() int {
	p, err := install.Resolve()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return exitUsage
	}
	n, err := install.WriteDigest(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return exitUsage
	}
	if n > 0 {
		fmt.Printf("lapsed: %d job(s) have lapsed\n", n)
		return exitLapsed
	}
	fmt.Println("lapsed: all clear")
	return exitOK
}

func parseHHMM(s string) (hour, minute int, err error) {
	parts := strings.SplitN(strings.TrimSpace(s), ":", 2)
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("--at must be HH:MM, got %q", s)
	}
	if hour, err = strconv.Atoi(parts[0]); err != nil || hour < 0 || hour > 23 {
		return 0, 0, fmt.Errorf("--at hour must be 0-23, got %q", parts[0])
	}
	if minute, err = strconv.Atoi(parts[1]); err != nil || minute < 0 || minute > 59 {
		return 0, 0, fmt.Errorf("--at minute must be 0-59, got %q", parts[1])
	}
	return hour, minute, nil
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
  lapsed <command>

  Reads the current user's cron and launchd jobs and reports which have lapsed:
  never-fires, malformed, orphaned (missing program), or last-run-failed. Jobs
  it cannot fully read are reported "unverified", never "dead".

COMMANDS:
  install [--at HH:MM]   opt in to a daily digest + a one-line login alert
  uninstall              remove the digest job and login alert
  digest                 run a scan and refresh the cached digest (used by the job)

EXAMPLES:
  lapsed                     check this user's cron + launchd jobs
  lapsed --ci                exit 1 if anything has lapsed (use in CI / a digest)
  lapsed --only launchd      only launchd agents
  lapsed --json              machine-readable (schemaVersion-tagged)
  lapsed --list-quirks       show the sourced facts lapsed relies on
  lapsed install             get a heads-up at login when a job lapses

FLAGS:
`)
	fs.PrintDefaults()
}
