// Package install implements lapsed's opt-in push delivery: a daily digest job
// plus a one-line login alert. This is the retention half of the tool — a
// checker you must remember to run can't catch what you've forgotten — but it
// is strictly opt-in and fully reversible (`lapsed uninstall`).
//
// Design notes:
//   - No daemon. The digest is an ordinary scheduled job (launchd on macOS, a
//     cron line elsewhere), so lapsed watches its OWN digest job on the next
//     scan — eating its own dog food.
//   - The login hook only reads a small file; it never spawns lapsed on every
//     shell. The digest run writes that file, and only when something lapsed.
//   - The rc edit is a single guarded block, inserted idempotently and removed
//     cleanly, so install/uninstall leave no residue.
package install

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/phrypy/lapsed/internal/analyze"
	"github.com/phrypy/lapsed/internal/collect"
	"github.com/phrypy/lapsed/internal/render"
)

// Label is the launchd label / cron marker for the digest job.
const Label = "dev.phrypy.lapsed.digest"

const (
	blockStart = "# >>> lapsed >>>"
	blockEnd   = "# <<< lapsed <<<"
	cronMarker = "# lapsed-digest"
)

// Paths bundles the per-user locations the installer touches.
type Paths struct {
	Bin    string // the lapsed binary
	Cache  string // cache dir
	Digest string // full digest report
	Motd   string // one-line alert, printed at login only when non-empty
	Plist  string // launchd agent path (macOS)
	RC     string // shell rc file
}

// Resolve computes the install paths for the current user.
func Resolve() (Paths, error) {
	bin, err := os.Executable()
	if err != nil {
		return Paths{}, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return Paths{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	cdir := filepath.Join(cache, "lapsed")
	return Paths{
		Bin:    bin,
		Cache:  cdir,
		Digest: filepath.Join(cdir, "digest.txt"),
		Motd:   filepath.Join(cdir, "motd"),
		Plist:  filepath.Join(home, "Library", "LaunchAgents", Label+".plist"),
		RC:     rcFile(home),
	}, nil
}

func rcFile(home string) string {
	switch filepath.Base(os.Getenv("SHELL")) {
	case "zsh":
		return filepath.Join(home, ".zshrc")
	case "bash":
		return filepath.Join(home, ".bashrc")
	default:
		return filepath.Join(home, ".profile")
	}
}

// Install sets up the digest job and the login alert. Idempotent; prints what
// it changed.
func Install(w io.Writer, p Paths, hour, minute int) error {
	if err := os.MkdirAll(p.Cache, 0o755); err != nil {
		return err
	}

	if runtime.GOOS == "darwin" {
		if err := os.MkdirAll(filepath.Dir(p.Plist), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p.Plist, DigestPlist(p.Bin, Label, hour, minute), 0o644); err != nil {
			return err
		}
		_ = exec.Command("launchctl", "unload", p.Plist).Run() // ignore if not loaded
		if out, err := exec.Command("launchctl", "load", "-w", p.Plist).CombinedOutput(); err != nil {
			return fmt.Errorf("launchctl load: %v: %s", err, bytes.TrimSpace(out))
		}
		fmt.Fprintf(w, "installed launchd digest agent  %s  (daily %02d:%02d)\n", p.Plist, hour, minute)
	} else {
		if err := installCron(p.Bin, hour, minute); err != nil {
			return err
		}
		fmt.Fprintf(w, "installed cron digest line  (daily %02d:%02d)\n", hour, minute)
	}

	if err := ensureBlock(p.RC, ShellBlock(p.Motd)); err != nil {
		return err
	}
	fmt.Fprintf(w, "added login alert to            %s\n", p.RC)

	if _, err := WriteDigest(p); err != nil {
		return err // seed the cache so the first login already has data
	}
	fmt.Fprintf(w, "\nDone. lapsed prints a one-line alert at login when a job has lapsed.\nUndo anytime with:  lapsed uninstall\n")
	return nil
}

// Uninstall removes everything Install added. Idempotent.
func Uninstall(w io.Writer, p Paths) error {
	if runtime.GOOS == "darwin" {
		_ = exec.Command("launchctl", "unload", p.Plist).Run()
		if err := os.Remove(p.Plist); err != nil && !os.IsNotExist(err) {
			return err
		}
		fmt.Fprintln(w, "removed launchd digest agent")
	} else {
		if err := uninstallCron(); err != nil {
			return err
		}
		fmt.Fprintln(w, "removed cron digest line")
	}
	if err := removeBlockFromFile(p.RC); err != nil {
		return err
	}
	fmt.Fprintf(w, "removed login alert from  %s\n", p.RC)
	fmt.Fprintf(w, "(left cache dir %s in place)\n", p.Cache)
	return nil
}

// WriteDigest runs a scan and writes the full report plus a one-line alert
// (empty unless something lapsed). Returns the lapsed count.
func WriteDigest(p Paths) (int, error) {
	jobs := collect.Cron()
	jobs = append(jobs, collect.Launchd()...)
	verdicts := analyze.Jobs(jobs, time.Now(), collect.LastExit(jobs))

	var buf bytes.Buffer
	render.Human(&buf, verdicts, false, true)
	if err := os.MkdirAll(p.Cache, 0o755); err != nil {
		return 0, err
	}
	if err := os.WriteFile(p.Digest, buf.Bytes(), 0o644); err != nil {
		return 0, err
	}

	n := 0
	for _, v := range verdicts {
		if v.Status.Lapsed() {
			n++
		}
	}
	motd := ""
	if n > 0 {
		motd = fmt.Sprintf("lapsed: %d scheduled job(s) have lapsed — run `lapsed` to see them.\n", n)
	}
	if err := os.WriteFile(p.Motd, []byte(motd), 0o644); err != nil {
		return 0, err
	}
	return n, nil
}

// DigestPlist builds the launchd agent that runs `lapsed digest` daily.
func DigestPlist(bin, label string, hour, minute int) []byte {
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>digest</string>
	</array>
	<key>StartCalendarInterval</key>
	<dict>
		<key>Hour</key><integer>%d</integer>
		<key>Minute</key><integer>%d</integer>
	</dict>
	<key>RunAtLoad</key><true/>
</dict>
</plist>
`, label, bin, hour, minute))
}

// ShellBlock is the guarded snippet inserted into the rc file. It prints the
// one-line alert at login only when there's something lapsed, and only reads a
// file — it never runs lapsed on every shell.
func ShellBlock(motd string) string {
	return fmt.Sprintf("%s\n[ -s %q ] && cat %q\n%s", blockStart, motd, motd, blockEnd)
}

// InsertBlock returns rc with the lapsed block present exactly once.
func InsertBlock(rc, block string) string {
	rc = RemoveBlock(rc)
	if rc != "" && !strings.HasSuffix(rc, "\n") {
		rc += "\n"
	}
	return rc + block + "\n"
}

// RemoveBlock returns rc with any lapsed block removed.
func RemoveBlock(rc string) string {
	s := strings.Index(rc, blockStart)
	if s < 0 {
		return rc
	}
	e := strings.Index(rc, blockEnd)
	if e < 0 {
		return rc
	}
	e += len(blockEnd)
	if e < len(rc) && rc[e] == '\n' {
		e++
	}
	return rc[:s] + rc[e:]
}

func ensureBlock(rcPath, block string) error {
	cur, err := os.ReadFile(rcPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(rcPath, []byte(InsertBlock(string(cur), block)), 0o644)
}

func removeBlockFromFile(rcPath string) error {
	cur, err := os.ReadFile(rcPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.WriteFile(rcPath, []byte(RemoveBlock(string(cur))), 0o644)
}

func installCron(bin string, hour, minute int) error {
	out, _ := exec.Command("crontab", "-l").Output()
	body := removeCronLine(string(out))
	body += fmt.Sprintf("%d %d * * * %s digest %s\n", minute, hour, bin, cronMarker)
	cmd := exec.Command("crontab", "-")
	cmd.Stdin = strings.NewReader(body)
	return cmd.Run()
}

func uninstallCron() error {
	out, err := exec.Command("crontab", "-l").Output()
	if err != nil {
		return nil // no crontab: nothing to remove
	}
	cmd := exec.Command("crontab", "-")
	cmd.Stdin = strings.NewReader(removeCronLine(string(out)))
	return cmd.Run()
}

// removeCronLine drops any lapsed-managed line from a crontab body.
func removeCronLine(s string) string {
	var keep []string
	for _, ln := range strings.Split(s, "\n") {
		if strings.Contains(ln, cronMarker) {
			continue
		}
		keep = append(keep, ln)
	}
	body := strings.TrimRight(strings.Join(keep, "\n"), "\n")
	if body == "" {
		return ""
	}
	return body + "\n"
}
