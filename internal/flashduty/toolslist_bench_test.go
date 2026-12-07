package flashduty

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

// BenchmarkToolsList measures one stateless tools/list over HTTP for the
// default toolsets and for all of them.
func BenchmarkToolsList(b *testing.B) {
	h, err := newHTTPHandler(HTTPServerConfig{Version: "bench", BaseURL: "http://127.0.0.1:1"}, translations.NullTranslationHelper, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		b.Fatal(err)
	}
	for _, query := range []string{"", "?toolsets=full"} {
		b.Run("toolsets="+strings.TrimPrefix(query, "?toolsets="), func(b *testing.B) {
			b.ReportAllocs()
			var size int
			for b.Loop() {
				req := httptest.NewRequest(http.MethodPost, "/mcp"+query, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
				req.Header.Set("Authorization", "Bearer bench")
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					b.Fatalf("status %d: %s", rec.Code, rec.Body.String())
				}
				size = rec.Body.Len()
			}
			b.ReportMetric(float64(size), "bytes/resp")
		})
	}
}
