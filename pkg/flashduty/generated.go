package flashduty

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/flashcatcloud/go-flashduty/openapi"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/flashcatcloud/flashduty-mcp-server/internal/timeutil"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
)

// datasourceToolsInvoke is the operation whose query results the tool
// returns as a digest (see datasourceDigest) unless raw is set.
const (
	datasourceToolsInvoke = "monit_datasource-tools-invoke"
	rawDescription        = "Return the complete JSON result (cut at 100KB) instead of the default plain-text digest of a query tool's result " +
		"(per-series min/max/avg and shape, sorted samples, table rows, constant and varying log fields, about 8KB). Diagnostic tools always return JSON."
)

// defaultWindow is the lookback of a generated tool's query window when the
// caller omits since.
const defaultWindow = 24 * time.Hour

// addGeneratedToolsets adds one tool per Open API operation, in one toolset
// per operation tag ("On-call/Incidents" → oncall-incidents), plus one alias
// per product (the tag's prefix: oncall, monitors, rum, ai-sre, platform).
// Operations whose request or response is not JSON are left out; see
// toolCarriesJSON.
func addGeneratedToolsets(group *toolsets.ToolsetGroup, getClient GetFlashdutyClientFn) error {
	ops, err := openapi.Operations()
	if err != nil {
		return err
	}
	products := map[string]*toolsets.Alias{}
	for i := range ops {
		op := &ops[i]
		if !toolCarriesJSON(op) {
			continue
		}
		st, err := generatedTool(op, getClient)
		if err != nil {
			return fmt.Errorf("tool %s: %w", op.Name, err)
		}
		product, _, _ := strings.Cut(op.Tag, "/")
		name := tagToolset(op.Tag)
		ts := group.Toolsets[name]
		if ts == nil {
			ts = toolsets.NewToolset(name, op.Tag+" Open API operations")
			group.AddToolset(ts)
			p := products[product]
			if p == nil {
				p = &toolsets.Alias{Name: slug(product), Description: "Every " + product + " Open API operation (the " + slug(product) + "-* toolsets)"}
				products[product] = p
				group.AddAlias(p)
			}
			p.Toolsets = append(p.Toolsets, name)
		}
		if op.Access == openapi.Read {
			ts.AddReadTools(st)
		} else {
			ts.AddWriteTools(st)
		}
	}
	return nil
}

// toolCarriesJSON reports whether a tool can carry the operation: it sends a
// JSON body (or none) and receives JSON. File uploads and downloads (multipart,
// CSV, NDJSON, archives) cannot travel as tool arguments and results.
func toolCarriesJSON(op *openapi.Operation) bool {
	return (len(op.RequestTypes) == 0 || slices.Contains(op.RequestTypes, "application/json")) &&
		slices.Contains(op.ResponseTypes, "application/json")
}

// tagToolset is the toolset name of an operation tag: its product and domain
// as slugs joined by "-" ("On-call/Incidents" → oncall-incidents,
// "Platform/Roles & permissions" → platform-roles-permissions).
func tagToolset(tag string) string {
	product, domain, _ := strings.Cut(tag, "/")
	return slug(product) + "-" + slug(domain)
}

// slug lowercases s, drops hyphens inside words ("On-call" → oncall) and joins
// the remaining words with "-".
func slug(s string) string {
	words := strings.FieldsFunc(strings.ReplaceAll(s, "-", ""), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return strings.ToLower(strings.Join(words, "-"))
}

func generatedTool(op *openapi.Operation, getClient GetFlashdutyClientFn) (toolsets.ServerTool, error) {
	var input map[string]any
	if err := json.Unmarshal(op.Input, &input); err != nil {
		return toolsets.ServerTool{}, err
	}
	// windowRequired: the operation requires both ends of its time window.
	windowRequired := false
	if op.TimeRange != nil {
		windowRequired = replaceTimeRange(input, op.TimeRange)
	}
	digest := op.Name == datasourceToolsInvoke
	if digest {
		props, _ := input["properties"].(map[string]any)
		props["raw"] = map[string]any{"type": "boolean", "description": rawDescription}
	}
	schema, err := json.Marshal(input)
	if err != nil {
		return toolsets.ServerTool{}, err
	}
	tool := &mcp.Tool{
		Name:        op.Name,
		Description: toolDescription(op, windowRequired),
		Annotations: &mcp.ToolAnnotations{
			Title:        op.Summary,
			ReadOnlyHint: op.Access == openapi.Read,
		},
		InputSchema: json.RawMessage(schema),
	}
	shape := newResultShape(op, input)
	return toolsets.ServerTool{Tool: tool, Handler: func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := decodeArguments(req.Params.Arguments)
		if err != nil {
			return ToolError(err.Error()), nil
		}
		raw := false
		if digest {
			raw, _ = args["raw"].(bool)
			delete(args, "raw")
		}
		var w *window
		if op.TimeRange != nil {
			if w, err = applyWindow(args, op.TimeRange, windowRequired, time.Now()); err != nil {
				return ToolError(err.Error()), nil
			}
		}
		path, body, err := op.Request(args)
		if err != nil {
			return ToolError(err.Error()), nil
		}
		ctx, clients, err := getClient(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
		}
		data, resp, err := clients.New.Call(ctx, op.Method, path, body)
		if err != nil {
			return ToolError(fmt.Sprintf("%s failed: %v", op.Name, err)), nil
		}
		if resp.Raw != nil {
			return ToolError(fmt.Sprintf("%s answered with a %d-byte non-JSON body, which this tool cannot return", op.Name, len(resp.Raw))), nil
		}
		if digest && !raw {
			if text, ok := datasourceDigest(args, data); ok {
				return textResult([]byte(text)), nil
			}
		}
		return shape.result(args, data, resp.RequestID, w), nil
	}}, nil
}

// toolDescription joins the operation's summary, description, usage notes and
// permissions, and explains since/until for an operation with a time window.
func toolDescription(op *openapi.Operation, windowRequired bool) string {
	var b strings.Builder
	if op.Deprecated {
		b.WriteString("DEPRECATED. ")
	}
	b.WriteString(strings.TrimSuffix(op.Summary, "."))
	b.WriteString(".")
	if op.Description != "" {
		b.WriteString(" " + op.Description)
	}
	if tr := op.TimeRange; tr != nil {
		unit := "seconds"
		if tr.Millis {
			unit = "milliseconds"
		}
		fields := "`" + tr.Start + "`/`" + tr.End + "`"
		if tr.Container != "" {
			fields = "`" + tr.Container + "." + tr.Start + "`/`" + tr.Container + "." + tr.End + "`"
		}
		fmt.Fprintf(&b, "\n\nTime window: pass `since`/`until`, which fill %s (Unix %s). ", fields, unit)
		if windowRequired {
			b.WriteString("`until` defaults to now and `since` to 24h before `until`.")
		} else {
			b.WriteString("Both are optional: omit them for the operation's own default; `until` defaults to now when only `since` is given.")
		}
		b.WriteString(" The result's `window` field states the range sent.")
	}
	if op.Usage != "" {
		b.WriteString("\n\nUsage:\n" + op.Usage)
	}
	if op.Permissions != "" {
		b.WriteString("\n\nPermissions: " + op.Permissions)
	}
	return b.String()
}

// replaceTimeRange swaps the start/end properties of an input schema for
// since/until strings at the top level, and reports whether the schema
// required both. A container left without properties is removed.
func replaceTimeRange(input map[string]any, tr *openapi.TimeRange) (required bool) {
	props, _ := input["properties"].(map[string]any)
	holder := input
	if tr.Container != "" {
		holder, _ = props[tr.Container].(map[string]any)
	}
	req, _ := holder["required"].([]any)
	required = slices.Contains(req, any(tr.Start)) && slices.Contains(req, any(tr.End))
	inner, _ := holder["properties"].(map[string]any)
	delete(inner, tr.Start)
	delete(inner, tr.End)
	removeRequired(holder, tr.Start, tr.End)
	if tr.Container != "" && len(inner) == 0 {
		delete(props, tr.Container)
		removeRequired(input, tr.Container)
	}
	props["since"] = map[string]any{"type": "string", "description": windowSinceDescription}
	props["until"] = map[string]any{"type": "string", "description": windowUntilDescription}
	return required
}

func removeRequired(schema map[string]any, names ...string) {
	req, _ := schema["required"].([]any)
	kept := slices.DeleteFunc(req, func(v any) bool {
		s, _ := v.(string)
		return slices.Contains(names, s)
	})
	if len(kept) == 0 {
		delete(schema, "required")
		return
	}
	schema["required"] = kept
}

// decodeArguments decodes tool arguments keeping numbers as json.Number, so
// 64-bit IDs reach the API with every digit. Absent or null arguments are an
// empty object.
func decodeArguments(raw json.RawMessage) (map[string]any, error) {
	args := map[string]any{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return args, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&args); err != nil {
		return nil, fmt.Errorf("arguments must be a JSON object: %w", err)
	}
	if args == nil {
		args = map[string]any{}
	}
	return args, nil
}

// window is the time range a generated tool sent; a side the caller left to
// the operation's default is empty.
type window struct {
	Since string `json:"since,omitempty"`
	Until string `json:"until,omitempty"`
}

// applyWindow replaces the since/until arguments with the operation's
// start/end fields, in Unix seconds or milliseconds and inside the container
// object when the pair is nested. When the operation requires the window,
// until defaults to now and since to defaultWindow before until. Otherwise
// only the sides given are sent, plus until=now when only since is: an
// operation may treat a missing start differently (a Prometheus instant
// query rejects one). It returns nil when nothing was sent.
func applyWindow(args map[string]any, tr *openapi.TimeRange, required bool, now time.Time) (*window, error) {
	holder := args
	if tr.Container != "" {
		switch c := args[tr.Container].(type) {
		case map[string]any:
			holder = c
		case nil:
			holder = map[string]any{}
		default:
			return nil, fmt.Errorf("%s must be an object", tr.Container)
		}
	}
	for _, name := range []string{tr.Start, tr.End} {
		if _, ok := holder[name]; ok {
			return nil, fmt.Errorf("pass the time window as since/until, not %s", name)
		}
	}
	sinceGiven, untilGiven := argProvided(args["since"]), argProvided(args["until"])
	until := now.Unix()
	if untilGiven {
		v, err := timeutil.ParseAny(args["until"])
		if err != nil {
			return nil, fmt.Errorf("until: %w", err)
		}
		until = v
	}
	since := until - int64(defaultWindow/time.Second)
	if sinceGiven {
		v, err := timeutil.ParseAny(args["since"])
		if err != nil {
			return nil, fmt.Errorf("since: %w", err)
		}
		since = v
	}
	delete(args, "since")
	delete(args, "until")
	sendSince, sendUntil := required || sinceGiven, required || sinceGiven || untilGiven
	if !sendUntil {
		return nil, nil
	}
	if sendSince && since >= until {
		return nil, fmt.Errorf("since (%s) must be earlier than until (%s)", time.Unix(since, 0).Format(time.RFC3339), time.Unix(until, 0).Format(time.RFC3339))
	}
	scale := int64(1)
	if tr.Millis {
		scale = 1000
	}
	w := &window{Until: time.Unix(until, 0).Format(time.RFC3339)}
	holder[tr.End] = until * scale
	if sendSince {
		holder[tr.Start] = since * scale
		w.Since = time.Unix(since, 0).Format(time.RFC3339)
	}
	if tr.Container != "" {
		args[tr.Container] = holder
	}
	return w, nil
}
