package redact

import (
	"strings"
	"testing"
)

func TestCommand(t *testing.T) {
	tests := []struct {
		in       string
		leaked   string // a substring that must NOT survive
		keepsAll bool   // true if nothing should be redacted
	}{
		{in: `/usr/bin/backup --out /data`, keepsAll: true},
		{in: `AWS_SECRET_ACCESS_KEY=AKIAabc123 ./run.sh`, leaked: "AKIAabc123"},
		{in: `run --api-token=sk-live-9f8e7d6c`, leaked: "sk-live-9f8e7d6c"},
		{in: `curl -H "Authorization: Bearer eyJhbGciOi" https://x`, leaked: "eyJhbGciOi"},
		{in: `psql postgres://app:hunter2@db:5432/prod`, leaked: "hunter2"},
		{in: `MYAPP_PASSWORD: s3cr3t`, leaked: "s3cr3t"},
	}
	for _, tt := range tests {
		got := Command(tt.in)
		if tt.keepsAll {
			if got != tt.in {
				t.Errorf("Command(%q) = %q, expected unchanged", tt.in, got)
			}
			continue
		}
		if strings.Contains(got, tt.leaked) {
			t.Errorf("Command(%q) = %q, still leaks %q", tt.in, got, tt.leaked)
		}
		if !strings.Contains(got, mask) {
			t.Errorf("Command(%q) = %q, expected a %q marker", tt.in, got, mask)
		}
	}
}
