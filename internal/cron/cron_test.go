package cron

import (
	"errors"
	"testing"
	"time"
)

// ref is a fixed reference instant so next-fire math is deterministic.
// 2026-06-17 14:23:30 UTC is a Wednesday.
var ref = time.Date(2026, 6, 17, 14, 23, 30, 0, time.UTC)

func TestNext(t *testing.T) {
	tests := []struct {
		name string
		expr string
		want string // RFC3339, or "" meaning never fires
	}{
		{"daily 3am", "0 3 * * *", "2026-06-18T03:00:00Z"},
		{"top of next hour", "0 * * * *", "2026-06-17T15:00:00Z"},
		{"every 15 min", "*/15 * * * *", "2026-06-17T14:30:00Z"},
		{"macro daily", "@daily", "2026-06-18T00:00:00Z"},
		{"macro hourly", "@hourly", "2026-06-17T15:00:00Z"},
		{"next monday 9am", "0 9 * * 1", "2026-06-22T09:00:00Z"},
		{"sunday via 7", "0 0 * * 7", "2026-06-21T00:00:00Z"},
		{"feb 30 never fires", "0 0 30 2 *", ""},
		{"april 31 never fires", "0 0 31 4 *", ""},
		{"dom-or-dow union", "0 0 13 * 5", "2026-06-19T00:00:00Z"}, // Fri the 19th comes before the 13th
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Parse(tt.expr)
			if err != nil {
				t.Fatalf("Parse(%q) error: %v", tt.expr, err)
			}
			got, ok := s.Next(ref)
			if tt.want == "" {
				if ok {
					t.Fatalf("expected never-fires, got %s", got.Format(time.RFC3339))
				}
				return
			}
			if !ok {
				t.Fatalf("expected %s, got never-fires", tt.want)
			}
			if got.Format(time.RFC3339) != tt.want {
				t.Fatalf("Next = %s, want %s", got.Format(time.RFC3339), tt.want)
			}
		})
	}
}

func TestReboot(t *testing.T) {
	_, err := Parse("@reboot")
	if !errors.Is(err, ErrReboot) {
		t.Fatalf("@reboot: want ErrReboot, got %v", err)
	}
}

func TestMalformed(t *testing.T) {
	bad := []string{
		"",
		"0 3 * *",     // 4 fields
		"0 3 * * * *", // 6 fields
		"60 * * * *",  // minute out of range
		"* 24 * * *",  // hour out of range
		"0 0 0 * *",   // day-of-month 0
		"0 0 * 13 *",  // month 13
		"0 0 * * mon", // names unsupported in v1
		"*/0 * * * *", // zero step
		"@bogus",      // unknown macro
		"0 0 5-2 * *", // inverted range
	}
	for _, expr := range bad {
		if _, err := Parse(expr); err == nil {
			t.Errorf("Parse(%q): expected error, got nil", expr)
		}
	}
}
