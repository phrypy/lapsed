// Package launchd reads macOS launchd job definitions (.plist) and normalizes
// them into scheduler.Job values.
//
// It parses XML plists with the standard library only — no third-party plist
// dependency — and converts a StartCalendarInterval into an ordinary cron
// expression so the same deterministic next-fire engine covers both schedulers.
//
// What it deliberately does NOT do: guess. A binary plist, an unconvertible
// calendar interval, or a shape it doesn't recognize yields a job with no
// schedule populated, which analyze reports as Unverified — never as a false
// "dead". Binary-plist support and StartCalendarInterval arrays are left for a
// later version on purpose.
package launchd

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/phrypy/lapsed/internal/scheduler"
)

// ErrBinary is returned for binary (bplist) plists, which v1 does not decode.
var ErrBinary = errors.New("launchd: binary plist not supported in v1")

// Parse turns one launchd plist into a normalized Job.
func Parse(path string, data []byte) (scheduler.Job, error) {
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("bplist")) {
		return scheduler.Job{}, ErrBinary
	}
	root, err := parsePlist(data)
	if err != nil {
		return scheduler.Job{}, err
	}

	job := scheduler.Job{Kind: scheduler.Launchd, Source: path}
	if label, ok := root["Label"].(string); ok && label != "" {
		job.ID = label
	} else {
		job.ID = baseName(path)
	}
	job.Command = commandOf(root)
	if d, ok := root["Disabled"].(bool); ok {
		job.Disabled = d
	}

	switch {
	case hasKey(root, "StartCalendarInterval"):
		// A single calendar dict converts cleanly to cron. Arrays of intervals
		// are left Unverified rather than guessed.
		if expr, ok := calendarToCron(root["StartCalendarInterval"]); ok {
			job.CronExpr = expr
		}
	case true:
		if n, ok := asInt(root["StartInterval"]); ok && n > 0 {
			job.EveryN = time.Duration(n) * time.Second
		} else if truthy(root["RunAtLoad"]) || hasKey(root, "WatchPaths") ||
			hasKey(root, "QueueDirectories") || hasKey(root, "StartOnMount") {
			job.Event = true
		}
	}
	return job, nil
}

// calendarToCron maps a StartCalendarInterval dict to a 5-field cron string.
// launchd uses the same Sunday=0/7 weekday convention as cron, so the mapping
// is direct; a missing key means "every".
func calendarToCron(v any) (string, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return "", false
	}
	field := func(key string) string {
		if n, ok := asInt(m[key]); ok {
			return strconv.Itoa(n)
		}
		return "*"
	}
	return fmt.Sprintf("%s %s %s %s %s",
		field("Minute"), field("Hour"), field("Day"), field("Month"), field("Weekday")), true
}

func commandOf(root map[string]any) string {
	if args, ok := root["ProgramArguments"].([]any); ok {
		parts := make([]string, 0, len(args))
		for _, a := range args {
			if s, ok := a.(string); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " ")
	}
	if p, ok := root["Program"].(string); ok {
		return p
	}
	return ""
}

func baseName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), ".plist")
}

func hasKey(m map[string]any, k string) bool { _, ok := m[k]; return ok }

func truthy(v any) bool { b, ok := v.(bool); return ok && b }

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

// --- minimal XML plist decoder (stdlib only) ---

func parsePlist(data []byte) (map[string]any, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil, errors.New("launchd: no <plist> element")
		}
		if err != nil {
			return nil, err
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "plist" {
			v, err := nextValue(dec)
			if err != nil {
				return nil, err
			}
			m, ok := v.(map[string]any)
			if !ok {
				return nil, errors.New("launchd: plist root is not a dict")
			}
			return m, nil
		}
	}
}

func nextValue(dec *xml.Decoder) (any, error) {
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			return decodeValue(dec, t)
		case xml.EndElement:
			return nil, nil
		}
	}
}

func decodeValue(dec *xml.Decoder, start xml.StartElement) (any, error) {
	switch start.Name.Local {
	case "dict":
		return decodeDict(dec)
	case "array":
		return decodeArray(dec)
	case "true":
		return true, dec.Skip()
	case "false":
		return false, dec.Skip()
	case "integer":
		s, err := decodeText(dec)
		if err != nil {
			return nil, err
		}
		return strconv.Atoi(strings.TrimSpace(s))
	case "real":
		s, err := decodeText(dec)
		if err != nil {
			return nil, err
		}
		return strconv.ParseFloat(strings.TrimSpace(s), 64)
	case "string", "date", "data":
		return decodeText(dec)
	default:
		return nil, dec.Skip()
	}
}

func decodeText(dec *xml.Decoder) (string, error) {
	var sb strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			sb.Write(t)
		case xml.EndElement:
			return sb.String(), nil
		}
	}
}

func decodeDict(dec *xml.Decoder) (map[string]any, error) {
	m := map[string]any{}
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local != "key" {
				return nil, fmt.Errorf("launchd: expected <key>, got <%s>", t.Name.Local)
			}
			key, err := decodeText(dec)
			if err != nil {
				return nil, err
			}
			val, err := nextValue(dec)
			if err != nil {
				return nil, err
			}
			m[key] = val
		case xml.EndElement:
			return m, nil
		}
	}
}

func decodeArray(dec *xml.Decoder) ([]any, error) {
	var arr []any
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			v, err := decodeValue(dec, t)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		case xml.EndElement:
			return arr, nil
		}
	}
}
