package flashduty

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpskills "github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/flashduty"
	mcplog "github.com/flashcatcloud/flashduty-mcp-server/pkg/log"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/trace"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
	"github.com/flashcatcloud/flashduty-mcp-server/skills"
)

type FlashdutyConfig struct {
	// Version of the server
	Version string

	// Flashduty API Base URL
	BaseURL string

	// Flashduty APP Key to authenticate with the Flashduty API
	APPKey string

	// AccessToken is an OAuth access token issued by the Flashduty
	// authorization server; when set it is used instead of APPKey.
	AccessToken string

	// EnabledToolsets is a list of toolsets to enable
	EnabledToolsets []string

	// ReadOnly indicates if we should only offer read-only tools
	ReadOnly bool

	// Translator provides translated text for the server tooling
	Translator translations.TranslationHelperFunc

	// Logger is an optional structured logger (defaults to slog.Default() when nil)
	Logger *slog.Logger
}

// serverInstructions is the default text returned to clients in the
// initialize response; see cfg.Translator for how it can be overridden.
const serverInstructions = "This server provides Flashduty tools. By default it exposes a curated, task-oriented set (the core toolset). Every Flashduty Open API operation is also available as a tool named after its path (incident_list, alert-event_list, ...): the connection selects them with ?toolsets=, by domain (oncall-incidents, monitors-alert-rules, ...), by product (oncall, monitors, rum, ai-sre, platform), or full (every tool)."

func NewMCPServer(cfg FlashdutyConfig) (*mcp.Server, error) {
	cleanedToolsets := make([]string, 0, len(cfg.EnabledToolsets))
	for _, ts := range cfg.EnabledToolsets {
		if trimmed := strings.TrimSpace(ts); trimmed != "" {
			cleanedToolsets = append(cleanedToolsets, trimmed)
		}
	}
	if len(cleanedToolsets) == 0 {
		cleanedToolsets = flashduty.DefaultTools
	}
	cfg.EnabledToolsets = cleanedToolsets

	if cfg.Translator == nil {
		cfg.Translator = translations.NullTranslationHelper
	}

	logger := newRedactingLogger(cmp.Or(cfg.Logger, slog.Default()))

	getClientFn := func(ctx context.Context) (context.Context, *flashduty.Clients, error) {
		return getClient(ctx, cfg, cfg.Version)
	}

	// Create default toolsets and enable configured server-level toolsets
	tsg, err := flashduty.DefaultToolsetGroup(getClientFn, cfg.ReadOnly, cfg.Translator)
	if err != nil {
		return nil, err
	}
	if err := tsg.EnableToolsets(cfg.EnabledToolsets); err != nil {
		return nil, fmt.Errorf("failed to enable toolsets: %w", err)
	}

	// Advertise tools, resources and the Skills extension only; the SDK
	// default would also claim logging.
	caps := &mcp.ServerCapabilities{}
	caps.AddExtension(mcpskills.ExtensionID, nil)
	flashdutyServer := mcp.NewServer(&mcp.Implementation{Name: "flashduty-mcp-server", Version: cfg.Version}, &mcp.ServerOptions{
		Instructions: cfg.Translator("SERVER_INSTRUCTIONS", serverInstructions),
		Capabilities: caps,
	})
	tsg.RegisterAll(flashdutyServer)
	// Skills are documentation, served whatever the toolsets and read-only mode.
	if err := skills.Register(flashdutyServer); err != nil {
		return nil, fmt.Errorf("failed to register skills: %w", err)
	}
	flashdutyServer.AddReceivingMiddleware(recoverPanics(logger), logRequests(logger, tsg.ToolMetadataMap()), cancelWithRequest, withClientInfo, toolPolicy(tsg))

	return flashdutyServer, nil
}

// toolPolicy applies a request's ?read_only and ?toolsets to the tools the
// server registered: tools/list leaves out the excluded tools, and tools/call
// answers for them exactly as for a tool that does not exist. A request
// without ?toolsets gets flashduty.DefaultTools.
func toolPolicy(tsg *toolsets.ToolsetGroup) mcp.Middleware {
	meta := tsg.ToolMetadataMap()
	// allowed returns the filter for one request's configuration.
	allowed := func(ctx context.Context) func(name string) bool {
		reqCfg, ok := ConfigFromContext(ctx)
		if !ok {
			return func(string) bool { return true }
		}
		requested := reqCfg.EnabledToolsets
		if len(requested) == 0 {
			requested = flashduty.DefaultTools
		}
		selected, _ := tsg.Resolve(requested)
		return func(name string) bool {
			m, known := meta[name]
			if !known {
				return true
			}
			if reqCfg.ReadOnly && !m.ReadOnly {
				return false
			}
			return selected[m.Toolset]
		}
	}
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			switch r := req.(type) {
			case *mcp.CallToolRequest:
				if r.Params != nil && !allowed(ctx)(r.Params.Name) {
					return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: fmt.Sprintf("unknown tool %q", r.Params.Name)}
				}
			case *mcp.ListToolsRequest:
				res, err := next(ctx, method, req)
				if list, ok := res.(*mcp.ListToolsResult); ok && err == nil {
					visible := allowed(ctx)
					tools := make([]*mcp.Tool, 0, len(list.Tools))
					for _, t := range list.Tools {
						if visible(t.Name) {
							tools = append(tools, t)
						}
					}
					list.Tools = tools
				}
				return res, err
			}
			return next(ctx, method, req)
		}
	}
}

// recoverPanics turns a panic while handling one message into an internal
// error for that message. The SDK runs handlers on its own goroutines, where
// an unrecovered panic would end the process and every client's requests.
func recoverPanics(logger *slog.Logger) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (res mcp.Result, err error) {
			defer func() {
				if v := recover(); v != nil {
					logger.Error("mcp handler panic", "method", method, "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
					res, err = nil, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "internal error"}
				}
			}()
			return next(ctx, method, req)
		}
	}
}

// cancelWithRequest cancels a handler's context when the HTTP request that
// carried the message ends, so a client that disconnects stops the upstream
// calls made for it. The SDK passes the request's values to handlers but not
// its cancellation.
func cancelWithRequest(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if httpCtx, ok := ctx.Value(httpRequestCtxKey).(context.Context); ok {
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			defer cancel()
			stop := context.AfterFunc(httpCtx, cancel)
			defer stop()
		}
		return next(ctx, method, req)
	}
}

// withClientInfo puts the client's initialize-time name and version on the
// context, where the upstream request hook adds them to the User-Agent.
func withClientInfo(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if ss, ok := req.GetSession().(*mcp.ServerSession); ok {
			if p := ss.InitializeParams(); p != nil && p.ClientInfo != nil && p.ClientInfo.Name != "" {
				ctx = contextWithClientInfo(ctx, p.ClientInfo)
			}
		}
		return next(ctx, method, req)
	}
}

// logRequests logs each received message and its outcome. Lines for
// tools/call also carry the tool name, whether it reads or writes, the
// duration, and whether the tool reported an error, so tool usage can be
// aggregated from the logs. meta classifies the tools; a tool it does not
// know is logged as a write.
//
// A read tool's arguments are filters and time windows, logged so traffic can
// be replayed. A write tool's arguments carry credentials (integration, data
// source and webhook bodies), so only their key names are logged, and its
// error text, which can echo them, is left out. No tool's result content is
// logged: it is customer data.
func logRequests(logger *slog.Logger, meta map[string]toolsets.ToolMetadata) mcp.Middleware {
	toJSON := func(v any) string {
		data, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return RedactAppKey(mcplog.TruncateBodyDefault(string(data)))
	}
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			var attrs []any
			if tc := trace.FromContext(ctx); tc != nil {
				attrs = append(attrs, "trace_id", tc.TraceID)
			}
			attrs = append(attrs, "method", method)
			readOnly := false
			var params []any
			if call, ok := req.(*mcp.CallToolRequest); ok && call.Params != nil {
				readOnly = meta[call.Params.Name].ReadOnly
				access := "write"
				if readOnly {
					access = "read"
				}
				attrs = append(attrs, "tool", call.Params.Name, "access", access)
				if !readOnly {
					// Key names only; arguments that are not an object log none.
					var args map[string]json.RawMessage
					_ = json.Unmarshal(call.Params.Arguments, &args)
					params = []any{"arg_keys", strings.Join(slices.Sorted(maps.Keys(args)), ",")}
				}
			}
			if params == nil {
				params = []any{"params", toJSON(req.GetParams())}
			}
			logger.Info("mcp request", slices.Concat(attrs, params)...)

			start := time.Now()
			res, err := next(ctx, method, req)
			attrs = append(attrs, "duration_ms", time.Since(start).Milliseconds())
			if err != nil {
				logger.Error("mcp error", slices.Concat(attrs, []any{"error", RedactAppKey(err.Error())})...)
				return res, err
			}
			switch r := res.(type) {
			case *mcp.CallToolResult:
				size := 0
				if data, err := json.Marshal(r); err == nil {
					size = len(data)
				}
				attrs = append(attrs, "is_error", r.IsError, "result_bytes", size)
				if r.IsError && readOnly && len(r.Content) > 0 {
					if text, ok := r.Content[0].(*mcp.TextContent); ok {
						attrs = append(attrs, "error", RedactAppKey(truncateUTF8(text.Text, maxToolErrorLogBytes)))
					}
				}
				logger.Info("mcp response", attrs...)
			case *mcp.ListToolsResult:
				// The list runs to megabytes with every toolset; its size says
				// more than its first kilobytes would.
				logger.Info("mcp response", slices.Concat(attrs, []any{"tools", len(r.Tools)})...)
			default:
				logger.Info("mcp response", slices.Concat(attrs, []any{"result", toJSON(res)})...)
			}
			return res, nil
		}
	}
}

// maxToolErrorLogBytes caps the error text logged for a failed read tool call.
const maxToolErrorLogBytes = 512

type StdioServerConfig struct {
	// Version of the server
	Version string

	// Flashduty API Base URL
	BaseURL string

	// Flashduty APP Key to authenticate with the Flashduty API
	APPKey string

	// EnabledToolsets is a list of toolsets to enable
	EnabledToolsets []string

	// ReadOnly indicates if we should only register read-only tools
	ReadOnly bool

	// OutputFormat specifies the format for tool results (json or toon)
	OutputFormat string

	// ExportTranslations indicates if we should export translations
	ExportTranslations bool

	// EnableCommandLogging indicates if we should log commands
	EnableCommandLogging bool

	// Path to the log file if not stderr
	LogFilePath string
}

// RunStdioServer is not concurrent safe.
func RunStdioServer(cfg StdioServerConfig) error {
	// Create app context
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Set the global output format
	flashduty.SetOutputFormat(flashduty.ParseOutputFormat(cfg.OutputFormat))

	t, dumpTranslations := translations.TranslationHelper()

	flashdutyServer, err := NewMCPServer(FlashdutyConfig{
		Version:         cfg.Version,
		BaseURL:         cfg.BaseURL,
		APPKey:          cfg.APPKey,
		EnabledToolsets: cfg.EnabledToolsets,
		ReadOnly:        cfg.ReadOnly,
		Translator:      t,
	})
	if err != nil {
		return fmt.Errorf("failed to create MCP server: %w", err)
	}

	if cfg.ExportTranslations {
		dumpTranslations()
		return nil
	}

	// Setup slog logger
	var slogHandler slog.Handler
	if cfg.LogFilePath != "" {
		file, err := os.OpenFile(cfg.LogFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return fmt.Errorf("failed to open log file: %w", err)
		}
		slogHandler = newOrderedTextHandler(file, slog.LevelDebug)
	} else {
		slogHandler = newOrderedTextHandler(os.Stderr, slog.LevelInfo)
	}
	logger := slog.New(slogHandler)

	// Start listening for messages
	errC := make(chan error, 1)
	go func() {
		in, out := io.Reader(os.Stdin), io.Writer(os.Stdout)

		if cfg.EnableCommandLogging {
			loggedIO := mcplog.NewIOLogger(in, out, logger)
			in, out = loggedIO, loggedIO
		}
		errC <- flashdutyServer.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(in), Writer: nopWriteCloser{out}})
	}()

	// Output flashduty-mcp-server string
	_, _ = fmt.Fprintf(os.Stderr, "Flashduty MCP Server running on stdio\n")

	// Wait for shutdown signal
	select {
	case <-ctx.Done():
		logger.Info("shutting down server...")
	case err := <-errC:
		if err != nil {
			return fmt.Errorf("error running server: %w", err)
		}
	}

	return nil
}

type HTTPServerConfig struct {
	// Version of the server
	Version string
	// Commit of the server
	Commit string
	// Date of the server
	Date string

	// Flashduty API Base URL
	BaseURL string

	// BaseURLByHost optionally maps an incoming HTTP request host (lowercase,
	// e.g. "mcp.example.com") to a specific Flashduty API base URL. Matched
	// hosts use the mapped URL for both RFC 9728 authorization_servers metadata
	// and upstream API calls; unmatched hosts fall back to BaseURL.
	BaseURLByHost map[string]string

	// EnabledToolsets restricts which toolsets the HTTP server exposes (defaults to all)
	EnabledToolsets []string

	// ReadOnly restricts the entire HTTP server to read-only operations
	ReadOnly bool

	// Port to listen on
	Port string

	// TrustProxy honors X-Forwarded-Host and X-Forwarded-Proto headers from a
	// reverse proxy when deriving the public origin for OAuth metadata.
	// Disabled by default so untrusted clients cannot spoof forwarded headers
	// when a proxy does not strip or overwrite them.
	TrustProxy bool

	// OutputFormat specifies the format for tool results (json or toon)
	OutputFormat string

	// Path to the log file if not stderr
	LogFilePath string
}

// wellKnownProtectedResourcePath is where RFC 9728 protected resource
// metadata is served.
const wellKnownProtectedResourcePath = "/.well-known/oauth-protected-resource"

// oauthTokenPrefix marks access tokens issued by the Flashduty authorization
// server; any other bearer credential is an APP key.
const oauthTokenPrefix = "oauth:"

// extractCredential extracts the bearer credential from the Authorization
// header, falling back to the app_key query parameter.
func extractCredential(r *http.Request) string {
	if authHeader := strings.TrimSpace(r.Header.Get("Authorization")); authHeader != "" {
		tokenParts := strings.SplitN(authHeader, " ", 2)
		if len(tokenParts) == 2 && strings.EqualFold(tokenParts[0], "bearer") {
			return strings.TrimSpace(tokenParts[1])
		}
	}
	return strings.TrimSpace(r.URL.Query().Get("app_key"))
}

func parseReadOnlyQueryParam(v string) bool {
	trimmed := strings.TrimSpace(v)
	return strings.EqualFold(trimmed, "true") || trimmed == "1"
}

func parseQueryToolsets(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	parsed := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			parsed = append(parsed, trimmed)
		}
	}
	if len(parsed) == 0 {
		// Non-empty query parameter with no valid names (e.g. ",,,") must match nothing, not everything.
		return []string{""}
	}
	return parsed
}

func buildHTTPRequestConfig(r *http.Request, defaultBaseURL string, serverReadOnly bool, logger *slog.Logger) FlashdutyConfig {
	resolvedBaseURL := strings.TrimSpace(defaultBaseURL)
	if resolvedBaseURL == "" {
		resolvedBaseURL = defaultFlashdutyBaseURL
	}

	queryParams := r.URL.Query()
	enabledToolsets := parseQueryToolsets(queryParams.Get("toolsets"))

	// Server-level ReadOnly can never be downgraded by ?read_only=false.
	readOnly := serverReadOnly || parseReadOnlyQueryParam(queryParams.Get("read_only"))

	// Never honor client ?base_url= query overrides to prevent SSRF and credential exfiltration.
	if rawBaseURL := strings.TrimSpace(queryParams.Get("base_url")); rawBaseURL != "" {
		if logger != nil && !strings.EqualFold(strings.TrimRight(rawBaseURL, "/"), strings.TrimRight(resolvedBaseURL, "/")) {
			newRedactingLogger(logger).Warn("ignoring client base_url query parameter in HTTP mode",
				"requested_base_url", sanitizeURLForLog(rawBaseURL),
			)
		}
	}

	cfg := FlashdutyConfig{
		BaseURL:         resolvedBaseURL,
		EnabledToolsets: enabledToolsets,
		ReadOnly:        readOnly,
		Logger:          logger,
	}

	credential := extractCredential(r)
	if strings.HasPrefix(credential, oauthTokenPrefix) {
		cfg.AccessToken = credential
	} else {
		cfg.APPKey = credential
	}

	return cfg
}

// httpContextFunc extracts configuration from the HTTP request and injects it into the context.
func httpContextFunc(ctx context.Context, r *http.Request, defaultBaseURL string) context.Context {
	return ContextWithConfig(ctx, buildHTTPRequestConfig(r, defaultBaseURL, false, slog.Default()))
}

// requestHost returns the validated host the client used to reach this server.
// X-Forwarded-Host is only honored when trustProxy is true.
func requestHost(r *http.Request, trustProxy bool) (string, bool) {
	var host string
	if trustProxy {
		host = forwardedHost(r)
	}
	if host == "" {
		if !isValidHost(r.Host) {
			return "", false
		}
		host = r.Host
	}
	return host, true
}

// requestOrigin returns the validated scheme and host the client used to reach
// this server. Forwarded headers (X-Forwarded-Host, X-Forwarded-Proto) are only
// honored when trustProxy is true; otherwise they are ignored. Returns ("", false)
// when no syntactically valid host is available.
func requestOrigin(r *http.Request, trustProxy bool) (string, bool) {
	host, ok := requestHost(r, trustProxy)
	if !ok {
		return "", false
	}
	return requestScheme(r, host, trustProxy) + "://" + host, true
}

// ParseBaseURLByHost parses a comma-separated list of "host=https://api-origin"
// mappings into a validated, lowercase-keyed map. Empty input returns nil, nil.
func ParseBaseURLByHost(raw string) (map[string]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	entries := make(map[string]string)
	for _, part := range strings.Split(raw, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		host, target, ok := strings.Cut(item, "=")
		if !ok {
			return nil, fmt.Errorf("invalid base-url-by-host entry %q: expected host=url", item)
		}
		host = strings.TrimSpace(host)
		target = strings.TrimSpace(target)
		if host == "" || target == "" {
			return nil, fmt.Errorf("invalid base-url-by-host entry %q: empty host or url", item)
		}
		entries[host] = target
	}
	return normalizeBaseURLByHost(entries)
}

func normalizeBaseURLByHost(in map[string]string) (map[string]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(in))
	for rawHost, rawURL := range in {
		host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(rawHost)), ".")
		if !isValidHost(host) {
			return nil, fmt.Errorf("invalid base-url-by-host key %q", rawHost)
		}
		trimmedURL := strings.TrimRight(strings.TrimSpace(rawURL), "/")
		u, err := url.Parse(trimmedURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("invalid base-url-by-host target %q for host %q", rawURL, rawHost)
		}
		out[host] = trimmedURL
	}
	return out, nil
}

func resolveRequestBaseURL(r *http.Request, defaultBaseURL string, baseURLByHost map[string]string, trustProxy bool) string {
	if len(baseURLByHost) == 0 {
		return defaultBaseURL
	}
	host, ok := requestHost(r, trustProxy)
	if !ok {
		return defaultBaseURL
	}
	key := strings.TrimSuffix(strings.ToLower(host), ".")
	if mapped, exists := baseURLByHost[key]; exists {
		return mapped
	}
	if hostname, _, err := net.SplitHostPort(key); err == nil {
		if mapped, exists := baseURLByHost[strings.TrimSuffix(hostname, ".")]; exists {
			return mapped
		}
	}
	return defaultBaseURL
}

// forwardedHost returns the X-Forwarded-Host value when exactly one header
// entry is present and it passes strict host validation. Multiple header lines,
// comma-separated host lists, and malformed values are rejected so the caller
// falls back to r.Host.
func forwardedHost(r *http.Request) string {
	vals := r.Header.Values("X-Forwarded-Host")
	if len(vals) != 1 {
		return ""
	}
	host := strings.Trim(vals[0], " \t")
	if !isValidHost(host) {
		return ""
	}
	return host
}

// isValidHost reports whether host is a valid RFC 3986 authority host with an
// optional numeric port (DNS hostname, IPv4, or bracketed IPv6). It rejects
// paths, query strings, fragments, userinfo, quotes, whitespace, control
// characters, comma-separated values, and invalid ports.
func isValidHost(host string) bool {
	if host == "" {
		return false
	}
	if strings.HasPrefix(host, "[") {
		closeIdx := strings.IndexByte(host, ']')
		if closeIdx < 0 {
			return false
		}
		ipStr := host[1:closeIdx]
		rest := host[closeIdx+1:]
		if rest != "" {
			if rest[0] != ':' || !isValidPort(rest[1:]) {
				return false
			}
		}
		addr, err := netip.ParseAddr(ipStr)
		return err == nil && addr.Is6() && addr.Zone() == ""
	}

	hostname := host
	if colonIdx := strings.IndexByte(host, ':'); colonIdx >= 0 {
		hostname = host[:colonIdx]
		if !isValidPort(host[colonIdx+1:]) {
			return false
		}
	}
	if hostname == "" {
		return false
	}
	if addr, err := netip.ParseAddr(hostname); err == nil {
		return addr.Is4()
	}
	return isValidDNSName(hostname)
}

func isValidPort(port string) bool {
	if len(port) == 0 || len(port) > 5 || port[0] == '0' {
		return false
	}
	n := 0
	for i := 0; i < len(port); i++ {
		c := port[i]
		if c < '0' || c > '9' {
			return false
		}
		n = n*10 + int(c-'0')
	}
	return n >= 1 && n <= 65535
}

func isValidDNSName(name string) bool {
	name = strings.TrimSuffix(name, ".")
	if len(name) == 0 || len(name) > 253 {
		return false
	}
	labels := strings.Split(name, ".")
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
			if !isAlphaNum && c != '-' {
				return false
			}
			if (i == 0 || i == len(label)-1) && c == '-' {
				return false
			}
		}
	}
	// Valid IPv4 addresses are matched before this check; reject all-numeric
	// final labels (such as out-of-range dotted quads or decimal IP forms).
	last := labels[len(labels)-1]
	for i := 0; i < len(last); i++ {
		if last[i] < '0' || last[i] > '9' {
			return true
		}
	}
	return false
}

// requestScheme derives the public scheme for host. When trustProxy is true,
// X-Forwarded-Proto is honored when it names http or https. Without it (a
// TLS-terminating load balancer that does not set the header, or when
// trustProxy is false), only a loopback host is plain http: MCP clients require
// https for any other authorization target, so the public resource is https.
func requestScheme(r *http.Request, host string, trustProxy bool) string {
	if trustProxy {
		switch proto := strings.ToLower(firstHeaderValue(r, "X-Forwarded-Proto")); proto {
		case "http", "https":
			return proto
		}
	}
	if r.TLS != nil {
		return "https"
	}
	hostname := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		hostname = h
	}
	hostname = strings.Trim(hostname, "[]")
	if strings.EqualFold(strings.TrimSuffix(hostname, "."), "localhost") {
		return "http"
	}
	if addr, err := netip.ParseAddr(hostname); err == nil && addr.Unmap().IsLoopback() {
		return "http"
	}
	return "https"
}

// firstHeaderValue returns the first entry of a possibly comma-separated
// header value, as appended by chained proxies.
func firstHeaderValue(r *http.Request, name string) string {
	v, _, _ := strings.Cut(r.Header.Get(name), ",")
	return strings.Trim(v, " \t")
}

// requireCredential answers requests that carry no credential with 401 and a
// WWW-Authenticate challenge pointing at the protected resource metadata
// (RFC 9728 §5.1), which starts the MCP OAuth authorization flow.
func requireCredential(path string, next http.Handler, trustProxy bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if extractCredential(r) == "" {
			origin, ok := requestOrigin(r, trustProxy)
			if !ok {
				http.Error(w, "invalid Host header", http.StatusBadRequest)
				return
			}
			metadataURL := origin + wellKnownProtectedResourcePath + path
			w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer resource_metadata=%q", metadataURL))
			http.Error(w, "missing credential: authenticate with OAuth or send Authorization: Bearer <app_key>", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// protectedResourceMetadataHandler serves RFC 9728 metadata for the MCP
// endpoint at path. The resource identifier is derived from the request
// origin; the authorization server is the Flashduty API base URL resolved for
// the request host.
func protectedResourceMetadataHandler(path, authorizationServer string, baseURLByHost map[string]string, trustProxy bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin, ok := requestOrigin(r, trustProxy)
		if !ok {
			http.Error(w, "invalid Host header", http.StatusBadRequest)
			return
		}
		authServer := resolveRequestBaseURL(r, authorizationServer, baseURLByHost, trustProxy)
		auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
			Resource:             origin + path,
			AuthorizationServers: []string{authServer},
		}).ServeHTTP(w, r)
	})
}

// newHTTPMux routes the MCP endpoints behind requireCredential and serves
// their protected resource metadata. The root well-known path describes /mcp.
func newHTTPMux(mcpHandler http.Handler, baseURL string, baseURLByHost map[string]string, trustProxy bool) *http.ServeMux {
	mux := http.NewServeMux()
	for _, path := range []string{"/mcp", "/flashduty"} { // /flashduty is kept for backward compatibility
		mux.Handle(path, requireCredential(path, mcpHandler, trustProxy))
		mux.Handle(wellKnownProtectedResourcePath+path, protectedResourceMetadataHandler(path, baseURL, baseURLByHost, trustProxy))
	}
	mux.Handle(wellKnownProtectedResourcePath, protectedResourceMetadataHandler("/mcp", baseURL, baseURLByHost, trustProxy))
	return mux
}

func newHTTPHandler(cfg HTTPServerConfig, translator translations.TranslationHelperFunc, logger *slog.Logger) (*http.ServeMux, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if translator == nil {
		translator = translations.NullTranslationHelper
	}

	defaultBaseURL := strings.TrimSpace(cfg.BaseURL)
	if defaultBaseURL == "" {
		defaultBaseURL = defaultFlashdutyBaseURL
	}
	baseURLByHost, err := normalizeBaseURLByHost(cfg.BaseURLByHost)
	if err != nil {
		return nil, err
	}

	enabledToolsets := cfg.EnabledToolsets
	if len(enabledToolsets) == 0 {
		enabledToolsets = []string{"full"}
	}

	mcpServer, err := NewMCPServer(FlashdutyConfig{
		Version:         cfg.Version,
		BaseURL:         defaultBaseURL,
		EnabledToolsets: enabledToolsets,
		ReadOnly:        cfg.ReadOnly,
		Translator:      translator,
		Logger:          logger,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create MCP server: %w", err)
	}

	mcpHandler := newStreamableHTTPHandler(mcpServer, logger)
	withRequestContext := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		// Extract W3C Trace Context from HTTP headers, or generate a new one
		traceCtx, traceErr := trace.FromHTTPHeadersOrNew(r.Header)
		if traceErr != nil {
			newRedactingLogger(logger).Warn("Failed to generate trace context, continuing without trace", "error", traceErr)
		} else {
			ctx = trace.ContextWithTraceContext(ctx, traceCtx)
		}
		requestBaseURL := resolveRequestBaseURL(r, defaultBaseURL, baseURLByHost, cfg.TrustProxy)
		reqCfg := buildHTTPRequestConfig(r, requestBaseURL, cfg.ReadOnly, logger)
		reqCfg.Version = cfg.Version
		mcpHandler.ServeHTTP(w, r.WithContext(ContextWithConfig(ctx, reqCfg)))
	})

	return newHTTPMux(withRequestContext, defaultBaseURL, baseURLByHost, cfg.TrustProxy), nil
}

func RunHTTPServer(cfg HTTPServerConfig) error {
	// Set the global output format
	flashduty.SetOutputFormat(flashduty.ParseOutputFormat(cfg.OutputFormat))

	// Setup slog logger
	var slogHandler slog.Handler
	if cfg.LogFilePath != "" {
		// #nosec G304
		file, err := os.OpenFile(cfg.LogFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return fmt.Errorf("failed to open log file: %w", err)
		}
		slogHandler = newOrderedTextHandler(file, slog.LevelDebug)
	} else {
		slogHandler = newOrderedTextHandler(os.Stderr, slog.LevelInfo)
	}
	logger := slog.New(slogHandler)
	// Set as default logger for global slog calls
	slog.SetDefault(logger)

	// Create translation helper
	t, _ := translations.TranslationHelper()

	mux, err := newHTTPHandler(cfg, t, logger)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 30 * time.Second,
		ReadTimeout:       0,                // No timeout for streaming
		WriteTimeout:      0,                // No timeout for streaming
		IdleTimeout:       60 * time.Second, // Prevent dangling connections
		MaxHeaderBytes:    128 * 1024,       // 128KB
	}

	errC := make(chan error, 1)
	go func() {
		logger.Info("Server listening",
			"addr", "http://0.0.0.0:"+cfg.Port,
			"version", cfg.Version,
			"commit", cfg.Commit,
			"date", cfg.Date,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errC <- err
		}
	}()

	// Graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Wait for shutdown signal or server error
	select {
	case <-ctx.Done():
		logger.Info("Shutting down server...")
	case err := <-errC:
		return fmt.Errorf("listen failed: %w", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("server shutdown failed: %w", err)
	}

	logger.Info("Server exited properly")
	return nil
}

// nopWriteCloser leaves the underlying writer open on Close, as the stdio
// transport does for os.Stdout.
type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// newStreamableHTTPHandler serves s over stateless streamable HTTP with plain
// JSON responses. Credentials arrive with every request and nothing is sent
// server-initiated, so a session would carry nothing.
func newStreamableHTTPHandler(s *mcp.Server, logger *slog.Logger) http.Handler {
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		// The DNS rebinding check rejects loopback connections whose Host is
		// not loopback, which breaks a reverse proxy on the same host. It
		// guards servers that act on ambient authority; every request here
		// must carry its own credential, which a rebound page cannot supply.
		DisableLocalhostProtection: true,
		Logger:                     newRedactingLogger(logger),
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The spec asks clients to accept both JSON and SSE; responses here are
		// always JSON, so a client that lists only one of them is served too.
		if r.Method == http.MethodPost {
			r.Header.Set("Accept", "application/json, text/event-stream")
		}
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), httpRequestCtxKey, r.Context())))
	})
}
