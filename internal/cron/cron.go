// Package cron parses standard 5-field cron expressions and computes the next
// time one will fire. It is deterministic and dependency-free: every verdict
// lapsed reaches about a cron job is provable by re-running this math.
//
// Scope is deliberately narrow and honest:
//   - 5 numeric fields (minute hour day-of-month month day-of-week) plus the
//     common @macros.
//   - "*", lists (a,b), ranges (a-b), and steps (*/n, a-b/n).
//   - The classic Vixie rule: when BOTH day-of-month and day-of-week are
//     restricted, the job runs when EITHER matches.
//
// Named months/weekdays (JAN, MON) are not yet supported and parse as an error
// (reported as Malformed, never as a false "never fires"). Next-fire is found
// by walking minute-by-minute to a 5-year horizon; beyond it we report "never",
// which catches impossible dates like Feb 30 exactly.
package cron

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrReboot is returned by Parse for "@reboot": that job is event-driven (it
// fires at boot), not time-scheduled, so "lapsed" does not apply to it.
var ErrReboot = errors.New("cron: @reboot is event-driven, not time-scheduled")

// horizon bounds the next-fire search. A schedule with no match inside five
// years is treated as one that never fires (e.g. "0 0 30 2 *").
const horizon = 5 * 366 * 24 * time.Hour

// Schedule is a parsed cron expression.
type Schedule struct {
	minute uint64 // bit v set => minute v allowed (0..59)
	hour   uint64 // 0..23
	dom    uint64 // 1..31
	month  uint64 // 1..12
	dow    uint64 // 0..6, Sunday=0

	domStar bool // day-of-month was "*"
	dowStar bool // day-of-week was "*"
}

// Parse parses a cron expression or a supported @macro.
func Parse(expr string) (*Schedule, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, errors.New("cron: empty expression")
	}
	if strings.HasPrefix(expr, "@") {
		switch expr {
		case "@yearly", "@annually":
			expr = "0 0 1 1 *"
		case "@monthly":
			expr = "0 0 1 * *"
		case "@weekly":
			expr = "0 0 * * 0"
		case "@daily", "@midnight":
			expr = "0 0 * * *"
		case "@hourly":
			expr = "0 * * * *"
		case "@reboot":
			return nil, ErrReboot
		default:
			return nil, fmt.Errorf("cron: unknown macro %q", expr)
		}
	}

	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron: expected 5 fields, got %d", len(fields))
	}

	var s Schedule
	var err error
	if s.minute, _, err = parseField(fields[0], 0, 59); err != nil {
		return nil, fmt.Errorf("cron: minute: %w", err)
	}
	if s.hour, _, err = parseField(fields[1], 0, 23); err != nil {
		return nil, fmt.Errorf("cron: hour: %w", err)
	}
	if s.dom, s.domStar, err = parseField(fields[2], 1, 31); err != nil {
		return nil, fmt.Errorf("cron: day-of-month: %w", err)
	}
	if s.month, _, err = parseField(fields[3], 1, 12); err != nil {
		return nil, fmt.Errorf("cron: month: %w", err)
	}
	if s.dow, s.dowStar, err = parseField(fields[4], 0, 7); err != nil {
		return nil, fmt.Errorf("cron: day-of-week: %w", err)
	}
	// Cron allows 7 to mean Sunday; fold it onto 0 so matching is uniform.
	if s.dow&(1<<7) != 0 {
		s.dow = (s.dow &^ (1 << 7)) | (1 << 0)
	}
	return &s, nil
}

// Next returns the first firing time strictly after `after`, and true. If the
// schedule cannot fire within the horizon, it returns the zero time and false —
// that, and only that, is what lapsed reports as "never fires".
func (s *Schedule) Next(after time.Time) (time.Time, bool) {
	t := after.Truncate(time.Minute).Add(time.Minute)
	end := after.Add(horizon)
	for t.Before(end) {
		if s.matches(t) {
			return t, true
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}, false
}

func (s *Schedule) matches(t time.Time) bool {
	if s.month&(1<<uint(t.Month())) == 0 {
		return false
	}
	if !s.matchDay(t) {
		return false
	}
	if s.hour&(1<<uint(t.Hour())) == 0 {
		return false
	}
	return s.minute&(1<<uint(t.Minute())) != 0
}

// matchDay implements the Vixie day-of-month / day-of-week rule.
func (s *Schedule) matchDay(t time.Time) bool {
	domMatch := s.dom&(1<<uint(t.Day())) != 0
	dowMatch := s.dow&(1<<uint(t.Weekday())) != 0
	switch {
	case s.domStar && s.dowStar:
		return true
	case s.domStar:
		return dowMatch
	case s.dowStar:
		return domMatch
	default:
		return domMatch || dowMatch
	}
}

// parseField parses one comma-separated cron field into a bitmask. star reports
// whether the field was exactly "*" (which the Vixie day rule depends on).
func parseField(spec string, min, max int) (mask uint64, star bool, err error) {
	if spec == "*" {
		return fullMask(min, max), true, nil
	}
	for _, part := range strings.Split(spec, ",") {
		step := 1
		rng := part
		if i := strings.IndexByte(part, '/'); i >= 0 {
			rng = part[:i]
			step, err = strconv.Atoi(part[i+1:])
			if err != nil || step < 1 {
				return 0, false, fmt.Errorf("invalid step in %q", part)
			}
		}
		lo, hi := min, max
		if rng != "*" {
			if j := strings.IndexByte(rng, '-'); j >= 0 {
				if lo, err = strconv.Atoi(rng[:j]); err != nil {
					return 0, false, fmt.Errorf("invalid range in %q", part)
				}
				if hi, err = strconv.Atoi(rng[j+1:]); err != nil {
					return 0, false, fmt.Errorf("invalid range in %q", part)
				}
			} else {
				if lo, err = strconv.Atoi(rng); err != nil {
					return 0, false, fmt.Errorf("invalid value %q", part)
				}
				hi = lo
			}
		}
		if lo < min || hi > max || lo > hi {
			return 0, false, fmt.Errorf("value %q out of range %d-%d", part, min, max)
		}
		for v := lo; v <= hi; v += step {
			mask |= 1 << uint(v)
		}
	}
	return mask, false, nil
}

func fullMask(min, max int) uint64 {
	var m uint64
	for v := min; v <= max; v++ {
		m |= 1 << uint(v)
	}
	return m
}
