package install

import (
	"strings"
	"testing"

	"github.com/phrypy/lapsed/internal/launchd"
)

func TestBlockRoundTrip(t *testing.T) {
	block := ShellBlock("/home/x/.cache/lapsed/motd")
	rc := "export PATH=/usr/bin\nalias ll='ls -l'\n"

	got := InsertBlock(rc, block)
	if !strings.Contains(got, blockStart) || !strings.Contains(got, blockEnd) {
		t.Fatal("block not inserted")
	}
	if !strings.Contains(got, "export PATH=/usr/bin") {
		t.Fatal("existing rc content lost")
	}

	// Idempotent: inserting again must not duplicate the block.
	twice := InsertBlock(got, block)
	if strings.Count(twice, blockStart) != 1 {
		t.Fatalf("block duplicated: %d copies", strings.Count(twice, blockStart))
	}

	// Removal must restore the original (no markers, original content intact).
	back := RemoveBlock(twice)
	if strings.Contains(back, blockStart) || strings.Contains(back, blockEnd) {
		t.Fatal("markers survived removal")
	}
	if !strings.Contains(back, "alias ll='ls -l'") {
		t.Fatal("removal damaged surrounding content")
	}
}

func TestRemoveBlockNoop(t *testing.T) {
	rc := "plain file\nno markers\n"
	if RemoveBlock(rc) != rc {
		t.Fatal("RemoveBlock altered a file with no block")
	}
}

// TestDigestPlistParses guards the generated agent: it must parse back through
// lapsed's own launchd reader to the expected schedule, so the digest job is
// itself a valid, lapsed-visible job.
func TestDigestPlistParses(t *testing.T) {
	data := DigestPlist("/usr/local/bin/lapsed", Label, 9, 0)
	job, err := launchd.Parse("digest.plist", data)
	if err != nil {
		t.Fatal(err)
	}
	if job.ID != Label {
		t.Errorf("Label = %q", job.ID)
	}
	if job.CronExpr != "0 9 * * *" {
		t.Errorf("CronExpr = %q, want %q", job.CronExpr, "0 9 * * *")
	}
}

func TestRemoveCronLine(t *testing.T) {
	in := "0 3 * * * /usr/bin/backup\n30 9 * * * /bin/lapsed digest # lapsed-digest\n@reboot /bin/x\n"
	out := removeCronLine(in)
	if strings.Contains(out, cronMarker) {
		t.Fatal("lapsed cron line not removed")
	}
	if !strings.Contains(out, "/usr/bin/backup") || !strings.Contains(out, "@reboot /bin/x") {
		t.Fatal("removeCronLine dropped unrelated lines")
	}
}
