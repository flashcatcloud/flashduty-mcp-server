package timeutil

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	type testCase struct {
		name        string
		input       string
		wantExact   int64
		wantApprox  int64
		exactMatch  bool
		approxMatch bool
		wantErr     bool
		tolerance   int64
	}

	now := time.Now().Unix()

	tests := []testCase{
		{name: "relative 5m", input: "5m", wantApprox: now - int64(5*time.Minute/time.Second), approxMatch: true, tolerance: 2},
		{name: "relative 24h", input: "24h", wantApprox: now - int64(24*time.Hour/time.Second), approxMatch: true, tolerance: 2},
		{name: "relative 168h", input: "168h", wantApprox: now - int64(168*time.Hour/time.Second), approxMatch: true, tolerance: 2},
		{name: "relative 30s", input: "30s", wantApprox: now - 30, approxMatch: true, tolerance: 2},
		{name: "absolute date", input: "2026-04-01", wantExact: time.Date(2026, 4, 1, 0, 0, 0, 0, time.Local).Unix(), exactMatch: true},
		{name: "absolute datetime", input: "2026-04-01 10:00:00", wantExact: time.Date(2026, 4, 1, 10, 0, 0, 0, time.Local).Unix(), exactMatch: true},
		{name: "unix timestamp", input: "1712000000", wantExact: 1712000000, exactMatch: true},
		{name: "now keyword", input: "now", wantApprox: now, approxMatch: true, tolerance: 2},
		{name: "empty string", input: "", wantApprox: now, approxMatch: true, tolerance: 2},
		{name: "garbage", input: "garbage", wantErr: true},
		{name: "abc123", input: "abc123", wantErr: true},
		{name: "small number", input: "999", wantErr: true},
		{name: "whitespace 24h", input: "  24h  ", wantApprox: now - int64(24*time.Hour/time.Second), approxMatch: true, tolerance: 2},
		{name: "negative duration", input: "-5m", wantErr: true},
		{name: "boundary 1000000000 rejected", input: "1000000000", wantErr: true},
		{name: "boundary 1000000001 accepted", input: "1000000001", wantExact: 1000000001, exactMatch: true},
		{name: "unix milliseconds", input: "1712000000123", wantExact: 1712000000, exactMatch: true},
		{name: "future +24h", input: "+24h", wantApprox: now + int64(24*time.Hour/time.Second), approxMatch: true, tolerance: 2},
		{name: "future +7d", input: "+7d", wantApprox: now + int64(7*24*time.Hour/time.Second), approxMatch: true, tolerance: 2},
		{name: "past 7d", input: "7d", wantApprox: now - int64(7*24*time.Hour/time.Second), approxMatch: true, tolerance: 2},
		{name: "future garbage", input: "+garbage", wantErr: true},
		// RFC3339 round-trip — the format the SDK emits and the agent feeds
		// straight back as since/until (the bug this fixes).
		{name: "rfc3339 offset", input: "2026-05-29T00:00:00+08:00", wantExact: time.Date(2026, 5, 29, 0, 0, 0, 0, time.FixedZone("", 8*3600)).Unix(), exactMatch: true},
		{name: "rfc3339 utc Z", input: "2026-05-29T00:00:00Z", wantExact: time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC).Unix(), exactMatch: true},
		{name: "rfc3339nano fractional", input: "2026-05-29T00:00:00.5+08:00", wantExact: time.Date(2026, 5, 29, 0, 0, 0, 0, time.FixedZone("", 8*3600)).Unix(), exactMatch: true},
		{name: "datetime T no tz local", input: "2026-05-29T14:00:00", wantExact: time.Date(2026, 5, 29, 14, 0, 0, 0, time.Local).Unix(), exactMatch: true},
		// UTC alignment suffixes "/h" and "/d" for bucket-aligned endpoints (e.g. usage lists).
		{name: "now aligned hour", input: "now/h", wantExact: time.Unix(now, 0).UTC().Truncate(time.Hour).Unix(), exactMatch: true},
		{name: "24h aligned hour", input: "24h/h", wantExact: time.Unix(now-86400, 0).UTC().Truncate(time.Hour).Unix(), exactMatch: true},
		{name: "7d aligned day", input: "7d/d", wantExact: time.Unix(now-7*86400, 0).UTC().Truncate(24 * time.Hour).Unix(), exactMatch: true},
		{name: "rfc3339 aligned hour", input: "2026-05-29T14:37:12Z/h", wantExact: time.Date(2026, 5, 29, 14, 0, 0, 0, time.UTC).Unix(), exactMatch: true},
		{name: "rfc3339 aligned day", input: "2026-05-29T14:37:12Z/d", wantExact: time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC).Unix(), exactMatch: true},
		{name: "unix aligned hour", input: "1712001234/h", wantExact: time.Unix(1712001234, 0).UTC().Truncate(time.Hour).Unix(), exactMatch: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Parse(%q) expected error, got %d", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q) unexpected error: %v", tc.input, err)
			}
			if tc.exactMatch && got != tc.wantExact {
				t.Errorf("Parse(%q) = %d, want exactly %d", tc.input, got, tc.wantExact)
			}
			if tc.approxMatch {
				diff := int64(math.Abs(float64(got - tc.wantApprox)))
				if diff > tc.tolerance {
					t.Errorf("Parse(%q) = %d, want approximately %d (tolerance %ds, actual diff %ds)",
						tc.input, got, tc.wantApprox, tc.tolerance, diff)
				}
			}
		})
	}
}

func TestParseAnyJSONNumber(t *testing.T) {
	for in, want := range map[json.Number]int64{"1712000000": 1712000000, "1712000000123": 1712000000} {
		got, err := ParseAny(in)
		if err != nil || got != want {
			t.Errorf("ParseAny(json.Number(%q)) = %d, %v; want %d", in, got, err, want)
		}
	}
}

// TestParseAnyNumber checks that a number is read like the same digits in a
// string: a JSON number in milliseconds, which json.Unmarshal decodes to
// float64, must not be taken as seconds.
func TestParseAnyNumber(t *testing.T) {
	for _, in := range []any{float64(1712000000123), int64(1712000000123), int(1712000000123), float64(1712000000)} {
		got, err := ParseAny(in)
		if err != nil || got != 1712000000 {
			t.Errorf("ParseAny(%T(%v)) = %d, %v; want 1712000000", in, in, got, err)
		}
	}
	if got, err := ParseAny(float64(999)); err == nil {
		t.Errorf("ParseAny(float64(999)) = %d, want an error like Parse(\"999\")", got)
	}
}
