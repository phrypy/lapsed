// Package collect discovers the current user's scheduled jobs.
//
// Everything here is best-effort and read-only: a missing crontab, an absent
// LaunchAgents directory, or no `launchctl` is "nothing to report", not an
// error. v1 is scoped to the current user (no root, no other users' crontabs,
// no system-wide agents) — that scope is a deliberate false-positive guard, not
// an oversight: lapsed never claims something is wrong about a job it could not
// fully read.
package collect

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/phrypy/lapsed/internal/launchd"
	"github.com/phrypy/lapsed/internal/scheduler"
)

// Cron returns the current user's cron jobs (via `crontab -l`).
func Cron() []scheduler.Job {
	out, err := exec.Command("crontab", "-l").Output()
	if err != nil {
		return nil // no crontab, or no crontab binary: nothing to report
	}
	return parseCrontab(out, "crontab")
}

// CronFrom reads cron jobs from a crontab file instead of the live crontab.
// Useful for linting a crontab kept in version control (e.g. in CI) before it
// is deployed.
func CronFrom(path string) ([]scheduler.Job, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseCrontab(data, path), nil
}

var envLine = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\s*=`)

func parseCrontab(data []byte, source string) []scheduler.Job {
	var jobs []scheduler.Job
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || envLine.MatchString(line) {
			continue
		}
		var expr, command string
		if strings.HasPrefix(line, "@") {
			parts := strings.Fields(line)
			expr = parts[0]
			command = strings.TrimSpace(line[len(parts[0]):])
		} else {
			fields := strings.Fields(line)
			if len(fields) < 6 {
				continue // not a recognizable job line; skip rather than guess
			}
			expr = strings.Join(fields[:5], " ")
			command = strings.Join(fields[5:], " ")
		}
		jobs = append(jobs, scheduler.Job{
			Kind:     scheduler.Cron,
			ID:       cronLabel(command),
			Source:   source,
			Command:  command,
			CronExpr: expr,
		})
	}
	return jobs
}

func cronLabel(command string) string {
	f := strings.Fields(command)
	if len(f) == 0 {
		return "cron-job"
	}
	return filepath.Base(f[0])
}

// Launchd returns the current user's launchd agents (~/Library/LaunchAgents).
func Launchd() []scheduler.Job {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	dir := filepath.Join(home, "Library", "LaunchAgents")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var jobs []scheduler.Job
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".plist") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		job, err := launchd.Parse(path, data)
		if err != nil {
			// Couldn't parse (binary plist, odd shape): surface as a job with no
			// schedule, which analyze reports Unverified — never dropped silently.
			job = scheduler.Job{
				Kind:   scheduler.Launchd,
				ID:     strings.TrimSuffix(e.Name(), ".plist"),
				Source: path,
			}
		}
		jobs = append(jobs, job)
	}
	return jobs
}

var lastExitRe = regexp.MustCompile(`"LastExitStatus"\s*=\s*(-?\d+)`)

// LastExit reads each launchd job's OS-recorded last exit code via
// `launchctl list <label>`. macOS only; anything it can't read is simply
// absent from the map, which analyze treats as "no failure recorded".
func LastExit(jobs []scheduler.Job) map[string]int {
	if runtime.GOOS != "darwin" {
		return nil
	}
	m := map[string]int{}
	for _, j := range jobs {
		if j.Kind != scheduler.Launchd || j.ID == "" {
			continue
		}
		out, err := exec.Command("launchctl", "list", j.ID).Output()
		if err != nil {
			continue
		}
		match := lastExitRe.FindSubmatch(out)
		if match == nil {
			continue
		}
		raw, err := strconv.Atoi(string(match[1]))
		if err != nil {
			continue
		}
		m[j.ID] = decodeExit(raw)
	}
	return m
}

// decodeExit turns a waitpid status into a human exit code: a normal exit holds
// its code in the high byte; anything else (a signal) is reported as non-zero.
func decodeExit(status int) int {
	if status == 0 {
		return 0
	}
	if status%256 == 0 {
		return status / 256
	}
	return status
}
