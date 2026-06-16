// Package sources loads and validates sources.toml: the community-editable
// table of per-scheduler, per-platform facts lapsed relies on (where jobs live,
// how a "last exit" is read, which schedule grammars apply).
//
// Like the rest of lapsed, every row must cite a source and a verification
// date. A behavior nobody can verify is how this tool would ship a false
// positive, so validation is strict on purpose. Adding a row is the easiest way
// to contribute — see CONTRIBUTING.md.
package sources

import (
	"fmt"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Quirk is one row in sources.toml.
type Quirk struct {
	Scheduler    string `toml:"scheduler"`     // cron | launchd | systemd
	Platform     string `toml:"platform"`      // darwin | linux | all
	Topic        string `toml:"topic"`         // short slug, e.g. "agent-search-paths"
	Detail       string `toml:"detail"`        // one or two sentences
	Source       string `toml:"source"`        // link to docs/man-page/commit proving it
	LastVerified string `toml:"last_verified"` // YYYY-MM-DD
}

// DB is the parsed sources.toml.
type DB struct {
	SchemaVersion int     `toml:"schema_version"`
	Quirks        []Quirk `toml:"quirk"`
}

// Load parses and validates a sources.toml document.
func Load(data []byte) (*DB, error) {
	var db DB
	if err := toml.Unmarshal(data, &db); err != nil {
		return nil, fmt.Errorf("parse sources: %w", err)
	}
	if err := db.validate(); err != nil {
		return nil, err
	}
	return &db, nil
}

var validScheduler = map[string]bool{"cron": true, "launchd": true, "systemd": true}

func (db *DB) validate() error {
	if db.SchemaVersion != 1 {
		return fmt.Errorf("unsupported schema_version %d (this build understands 1)", db.SchemaVersion)
	}
	for i := range db.Quirks {
		q := &db.Quirks[i]
		where := q.Topic
		if where == "" {
			where = fmt.Sprintf("quirk[%d]", i)
		}
		if !validScheduler[q.Scheduler] {
			return fmt.Errorf("%s: scheduler must be cron|launchd|systemd, got %q", where, q.Scheduler)
		}
		if q.Topic == "" {
			return fmt.Errorf("%s: missing topic", where)
		}
		if strings.TrimSpace(q.Detail) == "" {
			return fmt.Errorf("%s: missing detail", where)
		}
		// Provenance is mandatory. An unsourced behavior is a false positive
		// waiting to happen, and a false positive is what kills trust in an
		// X-ray tool.
		if strings.TrimSpace(q.Source) == "" {
			return fmt.Errorf("%s: missing source (cite the man-page/doc/commit that proves this)", where)
		}
		if _, err := time.Parse("2006-01-02", q.LastVerified); err != nil {
			return fmt.Errorf("%s: last_verified must be YYYY-MM-DD, got %q", where, q.LastVerified)
		}
	}
	return nil
}
