package flashduty

import (
	"fmt"
	"time"

	"github.com/flashcatcloud/flashduty-mcp-server/internal/timeutil"
)

// MaxTimeWindow is the backend's hard cap on (until-since) for incident/alert/change
// queries. Exceeding it produces a 400 from the API; we mirror the cap client-side
// so the LLM gets a guided error before the round-trip.
const MaxTimeWindow = 31 * 24 * time.Hour

// DefaultIncidentWindow is the lookback query_incidents applies when the caller
// omits both since and until ("current open incidents" with no explicit range).
// Kept under MaxTimeWindow so the defaulted span never trips the backend cap.
const DefaultIncidentWindow = 30 * 24 * time.Hour

// timeArgGuidance steers LLM callers that otherwise pick absolute dates from
// stale training data and silently query the wrong year — see the three
// failure modes documented at
// https://github.com/flashcatcloud/flashduty-mcp-server/pull/50.
const timeArgGuidance = "PREFER relative durations like \"24h\", \"7d\", \"30m\" — they are anchored " +
	"to server time and immune to your training-data cutoff. " +
	"Use absolute dates (\"2026-04-01\" or \"2026-04-01 10:00:00\") ONLY when " +
	"the user explicitly asked for a specific calendar date; double-check the " +
	"year, since picking the wrong year returns silently incorrect data. "

// timeArgTypes are the JSON types a time argument takes: a string in any
// timeutil.Parse format, or a number of Unix seconds or milliseconds.
var timeArgTypes = []string{"string", "number"}

// SinceDescription / UntilDescription are reused across query_incidents
// and query_changes.
const (
	SinceDescription = "Lower bound of the query window. " + timeArgGuidance +
		"Also accepts Unix seconds (\"1712000000\") or milliseconds and \"now\". " +
		"Max window (until - since): 31 days. Data older than ~90 days may have been purged."

	UntilDescription = "Upper bound of the query window. Same formats as `since`, plus " +
		"future durations like \"+24h\", \"+7d\". Defaults to \"now\" when omitted. " +
		"Must be greater than `since` and within 31 days of it."
)

// windowSinceDescription / windowUntilDescription describe the since/until
// arguments that replace an Open API operation's start/end pair.
const (
	windowSinceDescription = "Lower bound of the query window. " + timeArgGuidance +
		"Also accepts Unix seconds (\"1712000000\") or milliseconds and \"now\"."

	windowUntilDescription = "Upper bound of the query window. Same formats as `since`, plus " +
		"future durations like \"+24h\", \"+7d\". Must be later than `since`."
)

// argProvided reports whether an MCP argument was actually supplied with a
// usable value. It mirrors timeutil.ParseAny's "not provided" semantics: a
// missing key (nil) or an empty string both count as omitted. Callers use this
// to distinguish "the user left this out" from a parsed zero — important for
// since/until, where parseUntilArg collapses a missing `until` into "now" and
// thereby loses the omission signal.
func argProvided(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	default:
		return true
	}
}

// parseUntilArg parses an "until" argument, defaulting to "now" when missing
// or empty. UntilDescription advertises this default, but timeutil.ParseAny
// on nil returns 0 (its sentinel for "not provided"), so callers must resolve
// the default explicitly here — otherwise validateTimeWindow rejects the call
// with "both since and until are required", a common LLM failure mode where
// the model supplies only `since` and assumes the documented default kicks in.
func parseUntilArg(v any) (int64, error) {
	if v == nil {
		return time.Now().Unix(), nil
	}
	if s, ok := v.(string); ok && s == "" {
		return time.Now().Unix(), nil
	}
	return timeutil.ParseAny(v)
}

// validateTimeWindow enforces the same constraints the backend would, but with
// LLM-actionable error messages. since and until are unix seconds; both must be
// non-zero. Returns nil when the window is valid.
func validateTimeWindow(since, until int64) error {
	if since <= 0 || until <= 0 {
		return fmt.Errorf("both since and until are required")
	}
	if since >= until {
		return fmt.Errorf("since (%d) must be earlier than until (%d); did you swap them?", since, until)
	}
	if window := time.Duration(until-since) * time.Second; window > MaxTimeWindow {
		return fmt.Errorf(
			"window of %s exceeds the 31-day max; split into smaller chunks (e.g. 7d at a time) "+
				"or pass *_ids for direct lookup",
			window.Round(time.Hour),
		)
	}
	return nil
}
