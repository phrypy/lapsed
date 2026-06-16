package launchd

import (
	"testing"
	"time"
)

const calendarPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>com.example.backup</string>
	<key>ProgramArguments</key>
	<array>
		<string>/usr/local/bin/backup.sh</string>
		<string>--full</string>
	</array>
	<key>StartCalendarInterval</key>
	<dict>
		<key>Hour</key><integer>3</integer>
		<key>Minute</key><integer>0</integer>
	</dict>
</dict>
</plist>`

const intervalPlist = `<?xml version="1.0"?>
<plist version="1.0">
<dict>
	<key>Label</key><string>com.example.poll</string>
	<key>Program</key><string>/usr/bin/poll</string>
	<key>StartInterval</key><integer>3600</integer>
</dict>
</plist>`

const eventPlist = `<?xml version="1.0"?>
<plist version="1.0">
<dict>
	<key>Label</key><string>com.example.onload</string>
	<key>ProgramArguments</key><array><string>/bin/echo</string><string>hi</string></array>
	<key>RunAtLoad</key><true/>
</dict>
</plist>`

const disabledPlist = `<?xml version="1.0"?>
<plist version="1.0">
<dict>
	<key>Label</key><string>com.example.off</string>
	<key>Program</key><string>/bin/true</string>
	<key>StartInterval</key><integer>60</integer>
	<key>Disabled</key><true/>
</dict>
</plist>`

func TestParseCalendar(t *testing.T) {
	job, err := Parse("backup.plist", []byte(calendarPlist))
	if err != nil {
		t.Fatal(err)
	}
	if job.ID != "com.example.backup" {
		t.Errorf("ID = %q", job.ID)
	}
	if job.CronExpr != "0 3 * * *" {
		t.Errorf("CronExpr = %q, want %q", job.CronExpr, "0 3 * * *")
	}
	if job.Command != "/usr/local/bin/backup.sh --full" {
		t.Errorf("Command = %q", job.Command)
	}
}

func TestParseInterval(t *testing.T) {
	job, err := Parse("poll.plist", []byte(intervalPlist))
	if err != nil {
		t.Fatal(err)
	}
	if job.EveryN != time.Hour {
		t.Errorf("EveryN = %v, want 1h", job.EveryN)
	}
	if job.Event {
		t.Error("interval job should not be Event")
	}
}

func TestParseEvent(t *testing.T) {
	job, err := Parse("onload.plist", []byte(eventPlist))
	if err != nil {
		t.Fatal(err)
	}
	if !job.Event {
		t.Error("RunAtLoad-only job should be Event")
	}
	if job.CronExpr != "" || job.EveryN != 0 {
		t.Error("event job should have no time schedule")
	}
}

func TestParseDisabled(t *testing.T) {
	job, err := Parse("off.plist", []byte(disabledPlist))
	if err != nil {
		t.Fatal(err)
	}
	if !job.Disabled {
		t.Error("expected Disabled")
	}
}

func TestBinaryPlistRejected(t *testing.T) {
	if _, err := Parse("x.plist", []byte("bplist00\x00\x01")); err != ErrBinary {
		t.Errorf("want ErrBinary, got %v", err)
	}
}
