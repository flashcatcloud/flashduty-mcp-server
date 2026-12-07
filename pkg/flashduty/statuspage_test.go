package flashduty

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	flashduty "github.com/flashcatcloud/go-flashduty"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/stretchr/testify/require"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

// TestCreateStatusIncident_NotifySubscribersDefaultMatchesSchema checks that
// omitting notify_subscribers sends the value the input schema advertises as
// its default, so a client that fills in schema defaults behaves the same as
// one that leaves the argument out.
func TestCreateStatusIncident_NotifySubscribersDefaultMatchesSchema(t *testing.T) {
	t.Parallel()

	var sent map[string]json.RawMessage
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/status-page/change/create", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"change_id":1,"change_name":"t"}}`))
	}))
	defer ts.Close()
	client, err := flashduty.NewClient("test-key", flashduty.WithBaseURL(ts.URL))
	require.NoError(t, err)

	tool, handler := CreateStatusIncident(func(ctx context.Context) (context.Context, *Clients, error) {
		return ctx, &Clients{New: client}, nil
	}, translations.NullTranslationHelper)
	result, err := handler(context.Background(), map[string]any{"page_id": float64(1), "title": "Checkout errors"})
	require.NoError(t, err)
	require.False(t, result.IsError)

	var schemaDefault bool
	require.NoError(t, json.Unmarshal(tool.InputSchema.(*jsonschema.Schema).Properties["notify_subscribers"].Default, &schemaDefault))
	// The request omits notify_subscribers when false; the API reads that as false.
	handlerDefault := false
	if raw, ok := sent["notify_subscribers"]; ok {
		require.NoError(t, json.Unmarshal(raw, &handlerDefault))
	}
	require.Equal(t, schemaDefault, handlerDefault)
	require.False(t, handlerDefault, "omitting notify_subscribers must not notify subscribers")
}
