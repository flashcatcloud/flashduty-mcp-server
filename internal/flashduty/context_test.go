package flashduty

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	goflashduty "github.com/flashcatcloud/go-flashduty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// go-flashduty logs each request and response body; the adapter keeps them
// out of the server log.
func TestRedactingFlashdutyLogger_DropsBodies(t *testing.T) {
	t.Parallel()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"request_id":"r1","data":{"title":"db-01 disk full"}}`))
	}))
	t.Cleanup(upstream.Close)
	var buf syncBuffer
	client, err := goflashduty.NewClient("key",
		goflashduty.WithBaseURL(upstream.URL),
		goflashduty.WithLogger(redactingFlashdutyLogger{logger: slog.New(slog.NewTextHandler(&buf, nil))}))
	require.NoError(t, err)

	_, _, err = client.Call(context.Background(), http.MethodPost, "/enrichment/upsert", json.RawMessage(`{"sign_secret":"hunter2-SECRET"}`))
	require.NoError(t, err)

	log := buf.String()
	assert.Contains(t, log, `msg="flashduty request" method=POST url=`)
	assert.Contains(t, log, `msg="flashduty response" status=200`)
	assert.NotContains(t, log, "SECRET")
	assert.NotContains(t, log, "db-01")
}
