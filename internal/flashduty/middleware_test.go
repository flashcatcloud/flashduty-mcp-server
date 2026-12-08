package flashduty

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

// connectInMemory serves s to a fresh client over in-memory transports.
func connectInMemory(t *testing.T, s *mcp.Server) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ct, st := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, st, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func addTextTool(s *mcp.Server, name string, h func() string) {
	s.AddTool(&mcp.Tool{Name: name, InputSchema: &jsonschema.Schema{Type: "object"}},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: h()}}}, nil
		})
}

// A panicking handler fails only its own call; without recoverPanics it
// would end the test binary.
func TestRecoverPanics_FailsOnlyThePanickingCall(t *testing.T) {
	t.Parallel()
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	addTextTool(s, "boom", func() string { panic("boom") })
	addTextTool(s, "ok", func() string { return "fine" })
	s.AddReceivingMiddleware(recoverPanics(slog.New(slog.NewTextHandler(io.Discard, nil))))
	cs := connectInMemory(t, s)

	_, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "boom"})
	require.ErrorContains(t, err, "internal error")

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "ok"})
	require.NoError(t, err)
	assert.Equal(t, "fine", res.Content[0].(*mcp.TextContent).Text)
}

func TestLogRequests_ToolCallLineCarriesToolOutcomeAndDuration(t *testing.T) {
	t.Parallel()
	var buf syncBuffer
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	addTextTool(s, "ok", func() string { return "fine" })
	s.AddReceivingMiddleware(logRequests(slog.New(slog.NewTextHandler(&buf, nil)), nil))
	cs := connectInMemory(t, s)

	_, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "ok"})
	require.NoError(t, err)

	var line string
	for _, l := range strings.Split(buf.String(), "\n") {
		if strings.Contains(l, `msg="mcp response"`) && strings.Contains(l, "method=tools/call") {
			line = l
		}
	}
	require.NotEmpty(t, line, "no tools/call response line in:\n%s", buf.String())
	assert.Contains(t, line, "tool=ok")
	assert.Contains(t, line, "is_error=false")
	assert.Contains(t, line, "duration_ms=")
}

func TestLogRequests_ToolsListLineCarriesToolCount(t *testing.T) {
	t.Parallel()
	var buf syncBuffer
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	addTextTool(s, "a", func() string { return "" })
	addTextTool(s, "b", func() string { return "" })
	s.AddReceivingMiddleware(logRequests(slog.New(slog.NewTextHandler(&buf, nil)), nil))
	cs := connectInMemory(t, s)

	_, err := cs.ListTools(context.Background(), nil)
	require.NoError(t, err)

	var line string
	for _, l := range strings.Split(buf.String(), "\n") {
		if strings.Contains(l, `msg="mcp response"`) && strings.Contains(l, "method=tools/list") {
			line = l
		}
	}
	assert.Contains(t, line, "tools=2")
	assert.NotContains(t, line, "result=")
}

// callLoggedTool serves one tool whose handler returns res, registered as
// read-only or not, calls it with args, and returns the log.
func callLoggedTool(t *testing.T, readOnly bool, args map[string]any, res *mcp.CallToolResult) string {
	t.Helper()
	var buf syncBuffer
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "tool", InputSchema: &jsonschema.Schema{Type: "object"}},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) { return res, nil })
	meta := map[string]toolsets.ToolMetadata{"tool": {ReadOnly: readOnly}}
	s.AddReceivingMiddleware(logRequests(slog.New(slog.NewTextHandler(&buf, nil)), meta))
	cs := connectInMemory(t, s)
	_, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "tool", Arguments: args})
	require.NoError(t, err)
	return buf.String()
}

func TestLogRequests_WriteToolCallLogsArgumentKeysNotValues(t *testing.T) {
	t.Parallel()
	args := map[string]any{"name": "x", "password": "hunter2-SECRET", "token": "tok-SECRET-123", "api_key": "AKIA-SECRET"}
	res := &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "password hunter2-SECRET is too weak"}}}
	log := callLoggedTool(t, false, args, res)

	assert.NotContains(t, log, "SECRET")
	assert.Contains(t, log, "access=write")
	assert.Contains(t, log, "arg_keys=api_key,name,password,token")
	assert.Contains(t, log, "is_error=true")
}

func TestLogRequests_ReadToolCallLogsArguments(t *testing.T) {
	t.Parallel()
	log := callLoggedTool(t, true, map[string]any{"since": "2026-12-01T00:00:00Z"}, &mcp.CallToolResult{})

	assert.Contains(t, log, "access=read")
	assert.Contains(t, log, "2026-12-01T00:00:00Z")
	assert.NotContains(t, log, "arg_keys=")
}

func TestLogRequests_ResultContentIsNotLogged(t *testing.T) {
	t.Parallel()
	body := `{"items":[{"title":"db-01 disk full"}]}`
	for _, readOnly := range []bool{true, false} {
		log := callLoggedTool(t, readOnly, nil, &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: body}}})

		assert.NotContains(t, log, "db-01")
		assert.Contains(t, log, "result_bytes=")
	}
}

func TestLogRequests_ReadToolErrorLogsCappedText(t *testing.T) {
	t.Parallel()
	text := "upstream rejected the query: " + strings.Repeat("e", 1000)
	log := callLoggedTool(t, true, nil, &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: text}}})

	assert.Contains(t, log, "upstream rejected the query: ")
	assert.Contains(t, log, strings.Repeat("e", maxToolErrorLogBytes-len("upstream rejected the query: "))+"...(truncated)")
	assert.NotContains(t, log, strings.Repeat("e", maxToolErrorLogBytes))
}

// postMCP sends one JSON-RPC body to the stateless HTTP handler.
func postMCP(t *testing.T, url, accept, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(data)
}

func newTestStatelessServer(t *testing.T) *httptest.Server {
	t.Helper()
	mcpServer, err := NewMCPServer(FlashdutyConfig{
		Version:         "test",
		Translator:      translations.NullTranslationHelper,
		EnabledToolsets: []string{"fields"},
		Logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, err)
	ts := httptest.NewServer(newStreamableHTTPHandler(mcpServer, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(ts.Close)
	return ts
}

// Clients that list only JSON, or send no Accept header, still get JSON.
func TestStreamableHTTPHandler_AcceptsAnyAccept(t *testing.T) {
	t.Parallel()
	ts := newTestStatelessServer(t)
	for _, accept := range []string{"", "application/json", "text/event-stream", "application/json, text/event-stream"} {
		status, body := postMCP(t, ts.URL, accept, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
		assert.Equal(t, http.StatusOK, status, "Accept %q: %s", accept, body)
		assert.Contains(t, body, `"query_fields"`, "Accept %q", accept)
	}
}

// A tools/list that fails (here on a malformed cursor) returns the SDK's
// error; the tool filter must not touch its nil result.
func TestToolPolicy_FailedListIsReturnedAsError(t *testing.T) {
	t.Parallel()
	ts := newTestStatelessServer(t)
	status, body := postMCP(t, ts.URL, "", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":"!!"}}`)
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"code":-32602`)

	status, body = postMCP(t, ts.URL, "", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"query_fields"`)
}

// A client that drops the HTTP request cancels the tool handler's context.
func TestCancelWithRequest_ClientDisconnectCancelsHandler(t *testing.T) {
	t.Parallel()
	cancelled := make(chan struct{})
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "slow", InputSchema: &jsonschema.Schema{Type: "object"}},
		func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			select {
			case <-ctx.Done():
				close(cancelled)
			case <-time.After(5 * time.Second):
			}
			return &mcp.CallToolResult{}, nil
		})
	s.AddReceivingMiddleware(cancelWithRequest)
	ts := httptest.NewServer(newStreamableHTTPHandler(s, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(ts.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"slow"}}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if resp, err := http.DefaultClient.Do(req); err == nil {
		_ = resp.Body.Close()
	}

	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("handler context was not cancelled after the client disconnected")
	}
}

// A loopback connection carrying a public Host (a reverse proxy on the same
// host) is served rather than refused.
func TestStreamableHTTPHandler_ServesProxiedLoopbackHost(t *testing.T) {
	t.Parallel()
	ts := newTestStatelessServer(t)
	req, err := http.NewRequest(http.MethodPost, ts.URL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	require.NoError(t, err)
	req.Host = "mcp.example.com"
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
