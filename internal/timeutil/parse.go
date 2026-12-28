package timeutil

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Parse converts a time string to a unix timestamp (seconds).
// Supported formats:
//   - Go duration (relative to now): "5m", "1h", "24h", "168h"
//     Interpreted as "now minus duration"
//   - Future duration with "+" prefix: "+24h", "+7d"
//     Interpreted as "now plus duration"
//   - Optional UTC alignment suffix "/h" (hour) or "/d" (day): "now/h", "24h/h", "7d/d"
//   - Day shorthand: "7d", "30d" — converted to hours automatically
//   - Date: "2026-04-01" (parsed as local midnight)
//   - Datetime: "2026-04-01 10:00:00" or "2026-04-01T10:00:00" (parsed as local time)
//   - RFC3339 with timezone: "2026-04-01T10:00:00+08:00" / "...Z" (the format the SDK emits)
//   - Unix timestamp: "1712000000" (passed through), or Unix milliseconds
//     "1712000000000" (13 or more digits, converted to seconds)
func Parse(s string) (int64, error) {
	s = strings.TrimSpace(s)
	var truncateUnit time.Duration
	switch {
	case strings.HasSuffix(s, "/h"):
		truncateUnit = time.Hour
		s = strings.TrimSuffix(s, "/h")
	case strings.HasSuffix(s, "/d"):
		truncateUnit = 24 * time.Hour
		s = strings.TrimSuffix(s, "/d")
	}
	align := func(sec int64) int64 {
		if truncateUnit == 0 {
			return sec
		}
		return time.Unix(sec, 0).UTC().Truncate(truncateUnit).Unix()
	}

	if s == "" || s == "now" {
		return align(time.Now().Unix()), nil
	}

	future := false
	raw := s
	if strings.HasPrefix(s, "+") {
		future = true
		raw = s[1:]
	}

	durStr := expandDays(raw)
	if d, err := time.ParseDuration(durStr); err == nil {
		if d < 0 {
			return 0, fmt.Errorf("negative duration %q is not supported", s)
		}
		if future {
			return align(time.Now().Add(d).Unix()), nil
		}
		return align(time.Now().Add(-d).Unix()), nil
	}

	// Try RFC3339 / ISO8601 with an explicit timezone first. This is the
	// format the flashduty SDK renders timestamps in (e.g.
	// "2026-05-29T00:00:00+08:00"), so the agent naturally round-trips those
	// values straight back as since/until. time.Parse honors the embedded
	// offset ("Z" or "+08:00").
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return align(t.Unix()), nil
		}
	}

	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return align(t.Unix()), nil
	}

	// Datetime without timezone, space- or "T"-separated → local time.
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return align(t.Unix()), nil
		}
	}

	if ts, err := strconv.ParseInt(s, 10, 64); err == nil && ts > 1000000000 {
		if ts >= minUnixMillis {
			return align(ts / 1000), nil
		}
		return align(ts), nil
	}

	return 0, fmt.Errorf("unable to parse time %q: expected duration (24h, 24h/h), RFC3339 (2006-01-02T15:04:05Z07:00), date (2006-01-02), datetime (2006-01-02 15:04:05), or unix timestamp (seconds or milliseconds)", s)
}

// minUnixMillis is the smallest 13-digit number. A Unix timestamp that long is
// in milliseconds: in seconds it would lie after the year 33000.
const minUnixMillis = 1_000_000_000_000

// ParseAny accepts the same string formats as Parse, plus a number (float64,
// int, int64 or json.Number), which is parsed as its decimal digits: Unix
// seconds, or Unix milliseconds when 13 or more digits long, exactly as the
// same digits in a string. Empty string and nil return 0 with no error so
// callers can distinguish "not provided" from a parse failure.
//
// This exists because MCP arguments arrive as map[string]any: LLM-friendly
// callers pass strings ("24h"), while others pass a JSON number, which
// json.Unmarshal decodes to float64. Both paths must work without forcing
// every call site to branch on type.
func ParseAny(v any) (int64, error) {
	switch x := v.(type) {
	case nil:
		return 0, nil
	case string:
		if x == "" {
			return 0, nil
		}
		return Parse(x)
	case json.Number:
		return Parse(x.String())
	case float64:
		return Parse(strconv.FormatFloat(x, 'f', -1, 64))
	case int:
		return Parse(strconv.Itoa(x))
	case int64:
		return Parse(strconv.FormatInt(x, 10))
	default:
		return 0, fmt.Errorf("unsupported time value type %T", v)
	}
}

// expandDays converts day shorthand (e.g. "7d", "30d") to hours for time.ParseDuration.
// time.ParseDuration does not natively support "d" because day length is calendar-dependent.
func expandDays(s string) string {
	if !strings.HasSuffix(s, "d") {
		return s
	}
	numPart := s[:len(s)-1]
	if days, err := strconv.Atoi(numPart); err == nil {
		return fmt.Sprintf("%dh", days*24)
	}
	return s
}
