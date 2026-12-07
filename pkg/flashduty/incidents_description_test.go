package flashduty

import (
	"encoding/json"
	"strings"
	"testing"

	flashduty "github.com/flashcatcloud/go-flashduty"
	"github.com/stretchr/testify/require"
)

// TestQueryIncidentsDescriptionNamesReturnedCountFields keeps the count
// fields the query_incidents description promises in step with the fields
// an incident in its result carries.
func TestQueryIncidentsDescriptionNamesReturnedCountFields(t *testing.T) {
	raw, err := json.Marshal(flashduty.IncidentInfo{})
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(raw, &fields))

	mentioned := 0
	for _, word := range strings.FieldsFunc(queryIncidentsDescription, func(r rune) bool {
		return r != '_' && (r < 'a' || r > 'z')
	}) {
		if strings.HasSuffix(word, "_cnt") || strings.HasSuffix(word, "_total") {
			mentioned++
			require.Contains(t, fields, word, "query_incidents description names %q, which an incident does not carry", word)
		}
	}
	require.Positive(t, mentioned)
}
