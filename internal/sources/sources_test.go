package sources

import (
	"os"
	"testing"
)

func TestLoadValid(t *testing.T) {
	const doc = `
schema_version = 1

[[quirk]]
scheduler = "launchd"
platform = "darwin"
topic = "agent-search-paths"
detail = "Per-user launchd agents live in ~/Library/LaunchAgents."
source = "https://example.com/launchd"
last_verified = "2026-06-17"
`
	db, err := Load([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Quirks) != 1 {
		t.Fatalf("got %d quirks", len(db.Quirks))
	}
}

func TestRejectsUnsourced(t *testing.T) {
	const doc = `
schema_version = 1

[[quirk]]
scheduler = "cron"
platform = "linux"
topic = "user-crontab"
detail = "Read with crontab -l."
last_verified = "2026-06-17"
`
	if _, err := Load([]byte(doc)); err == nil {
		t.Fatal("expected error for missing source")
	}
}

func TestRejectsBadDate(t *testing.T) {
	const doc = `
schema_version = 1

[[quirk]]
scheduler = "cron"
platform = "linux"
topic = "user-crontab"
detail = "Read with crontab -l."
source = "https://example.com"
last_verified = "June 17 2026"
`
	if _, err := Load([]byte(doc)); err == nil {
		t.Fatal("expected error for bad date")
	}
}

// TestSeedFile guards the shipped sources.toml: it must always be valid, so a
// bad contributor row fails CI rather than the binary at runtime.
func TestSeedFile(t *testing.T) {
	data, err := os.ReadFile("../../sources.toml")
	if err != nil {
		t.Skip("no seed sources.toml present")
	}
	if _, err := Load(data); err != nil {
		t.Fatalf("shipped sources.toml is invalid: %v", err)
	}
}
