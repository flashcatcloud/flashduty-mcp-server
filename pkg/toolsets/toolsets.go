package toolsets

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type ToolsetDoesNotExistError struct {
	Name string
}

func (e *ToolsetDoesNotExistError) Error() string {
	return fmt.Sprintf("toolset %s does not exist", e.Name)
}

func (e *ToolsetDoesNotExistError) Is(target error) bool {
	if target == nil {
		return false
	}
	if _, ok := target.(*ToolsetDoesNotExistError); ok {
		return true
	}
	return false
}

func NewToolsetDoesNotExistError(name string) *ToolsetDoesNotExistError {
	return &ToolsetDoesNotExistError{Name: name}
}

// HandlerFunc handles one tools/call with its decoded arguments.
type HandlerFunc func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error)

// ServerTool pairs a tool definition with its handler.
type ServerTool struct {
	Tool    *mcp.Tool
	Handler mcp.ToolHandler
}

// NewServerTool adapts a HandlerFunc. Arguments that are absent, null, or not
// a JSON object decode to an empty map, so handlers report the missing
// parameters. A declared argument whose JSON type the input schema does not
// allow is rejected before the handler runs, so no handler can read it as its
// zero value and silently drop the filter it carried; an array for a
// comma-separated list parameter is joined first. Undeclared arguments
// are passed through, and a null argument counts as omitted.
func NewServerTool(tool *mcp.Tool, handler HandlerFunc) ServerTool {
	schema, _ := tool.InputSchema.(*jsonschema.Schema)
	return ServerTool{Tool: tool, Handler: func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args map[string]any
		_ = json.Unmarshal(req.Params.Arguments, &args)
		if args == nil {
			args = map[string]any{}
		}
		joinListArgs(schema, args)
		if msg := argTypeError(schema, args); msg != "" {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: msg}}, IsError: true}, nil
		}
		return handler(ctx, args)
	}}
}

// timeArgs are the arguments handlers read with timeutil.ParseAny. They are
// declared as strings, since some function-calling clients reject a type
// array, but ParseAny reads a JSON number as the Unix seconds or milliseconds
// its digits spell, exactly as the same digits in a string, so the type check
// lets a number through as well.
var timeArgs = map[string]bool{"since": true, "until": true, "at_seconds": true}

// joinListArgs rewrites a non-empty JSON array passed for a comma-separated
// list parameter into the comma-separated string the handler parses, so
// ["a","b"] means "a,b". An array is joined only when every element is a
// string or an integer below 2^53, which a float64 holds without rounding.
// Anything else, and an empty array, which a handler would read as no filter
// at all, is left for argTypeError to reject.
func joinListArgs(schema *jsonschema.Schema, args map[string]any) {
	if schema == nil {
		return
	}
outer:
	for name, v := range args {
		list, ok := v.([]any)
		if !ok || len(list) == 0 || !isListParam(schema.Properties[name]) {
			continue
		}
		parts := make([]string, 0, len(list))
		for _, e := range list {
			switch x := e.(type) {
			case string:
				parts = append(parts, x)
			case float64:
				if x != math.Trunc(x) || math.Abs(x) >= 1<<53 {
					continue outer
				}
				parts = append(parts, strconv.FormatFloat(x, 'f', -1, 64))
			default:
				continue outer
			}
		}
		args[name] = strings.Join(parts, ",")
	}
}

// isListParam reports whether prop is a string parameter documented as taking
// comma-separated values.
func isListParam(prop *jsonschema.Schema) bool {
	return prop != nil && prop.Type == "string" && strings.Contains(strings.ToLower(prop.Description), "comma-separated")
}

// argTypeError reports the first declared argument, by name, whose JSON type
// its property schema does not allow, or "" when every argument fits.
func argTypeError(schema *jsonschema.Schema, args map[string]any) string {
	if schema == nil {
		return ""
	}
	for _, name := range slices.Sorted(maps.Keys(args)) {
		prop, ok := schema.Properties[name]
		if !ok || args[name] == nil {
			continue
		}
		got := jsonType(args[name])
		if prop.Type == "" || got == prop.Type || (got == "number" && prop.Type == "string" && timeArgs[name]) {
			continue
		}
		msg := fmt.Sprintf("parameter %s is not of type %s, is %s", name, prop.Type, got)
		if got == "array" && isListParam(prop) {
			msg += ": pass ONE string of comma-separated values, not a JSON array"
		}
		return msg
	}
	return ""
}

// jsonType names the JSON type of a value decoded by encoding/json.
func jsonType(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case []any:
		return "array"
	default:
		return "object"
	}
}

// Toolset represents a collection of MCP functionality that can be enabled or disabled as a group.
type Toolset struct {
	Name        string
	Description string
	Enabled     bool
	readOnly    bool
	writeTools  []ServerTool
	readTools   []ServerTool
}

func (t *Toolset) RegisterTools(s *mcp.Server) {
	if !t.Enabled {
		return
	}
	for _, tool := range t.readTools {
		s.AddTool(tool.Tool, tool.Handler)
	}
	if !t.readOnly {
		for _, tool := range t.writeTools {
			s.AddTool(tool.Tool, tool.Handler)
		}
	}
}

// Tools returns the toolset's read tools, then its write tools.
func (t *Toolset) Tools() []ServerTool {
	return append(slices.Clone(t.readTools), t.writeTools...)
}

func (t *Toolset) SetReadOnly() {
	// Set the toolset to read-only
	t.readOnly = true
}

func (t *Toolset) AddWriteTools(tools ...ServerTool) *Toolset {
	// Silently ignore if the toolset is read-only to avoid any breach of that contract
	for _, tool := range tools {
		if tool.Tool.Annotations.ReadOnlyHint {
			panic(fmt.Sprintf("tool (%s) is incorrectly annotated as read-only", tool.Tool.Name))
		}
	}
	if !t.readOnly {
		t.writeTools = append(t.writeTools, tools...)
	}
	return t
}

func (t *Toolset) AddReadTools(tools ...ServerTool) *Toolset {
	for _, tool := range tools {
		if !tool.Tool.Annotations.ReadOnlyHint {
			panic(fmt.Sprintf("tool (%s) must be annotated as read-only", tool.Tool.Name))
		}
	}
	t.readTools = append(t.readTools, tools...)
	return t
}

type ToolsetGroup struct {
	Toolsets map[string]*Toolset
	// Aliases are names that stand for several toolsets.
	Aliases      map[string]*Alias
	everythingOn bool
	readOnly     bool
}

// Alias is a name that enables several toolsets at once.
type Alias struct {
	Name        string
	Description string
	Toolsets    []string
}

func NewToolsetGroup(readOnly bool) *ToolsetGroup {
	return &ToolsetGroup{
		Toolsets:     make(map[string]*Toolset),
		Aliases:      make(map[string]*Alias),
		everythingOn: false,
		readOnly:     readOnly,
	}
}

// AddAlias adds a name that stands for the given toolsets.
func (tg *ToolsetGroup) AddAlias(a *Alias) {
	tg.Aliases[a.Name] = a
}

// Resolve returns the toolsets that names select: a toolset name selects
// itself, an alias its toolsets, and "full" every toolset. Names that select
// nothing are returned in unknown.
func (tg *ToolsetGroup) Resolve(names []string) (selected map[string]bool, unknown []string) {
	selected = make(map[string]bool)
	for _, rawName := range names {
		name := strings.TrimSpace(rawName)
		switch {
		case name == "full":
			for n := range tg.Toolsets {
				selected[n] = true
			}
		case tg.Toolsets[name] != nil:
			selected[name] = true
		case tg.Aliases[name] != nil:
			for _, n := range tg.Aliases[name].Toolsets {
				selected[n] = true
			}
		default:
			unknown = append(unknown, name)
		}
	}
	return selected, unknown
}

func (tg *ToolsetGroup) AddToolset(ts *Toolset) {
	if tg.readOnly {
		ts.SetReadOnly()
	}
	tg.Toolsets[ts.Name] = ts
}

func NewToolset(name string, description string) *Toolset {
	return &Toolset{
		Name:        name,
		Description: description,
		Enabled:     false,
		readOnly:    false,
	}
}

func (tg *ToolsetGroup) IsEnabled(name string) bool {
	// If everythingOn is true, all features are enabled
	if tg.everythingOn {
		return true
	}

	feature, exists := tg.Toolsets[name]
	if !exists {
		return false
	}
	return feature.Enabled
}

func (tg *ToolsetGroup) EnableToolsets(names []string) error {
	var nonEmpty []string
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			nonEmpty = append(nonEmpty, name)
		}
	}
	selected, unknown := tg.Resolve(nonEmpty)
	if len(unknown) > 0 {
		return NewToolsetDoesNotExistError(unknown[0])
	}
	if slices.Contains(nonEmpty, "full") {
		tg.everythingOn = true
	}
	for name := range selected {
		tg.Toolsets[name].Enabled = true
	}
	return nil
}

func (tg *ToolsetGroup) EnableToolset(name string) error {
	toolset, exists := tg.Toolsets[name]
	if !exists {
		return NewToolsetDoesNotExistError(name)
	}
	toolset.Enabled = true
	tg.Toolsets[name] = toolset
	return nil
}

func (tg *ToolsetGroup) RegisterAll(s *mcp.Server) {
	for _, toolset := range tg.Toolsets {
		toolset.RegisterTools(s)
	}
}

func (tg *ToolsetGroup) GetToolset(name string) (*Toolset, error) {
	toolset, exists := tg.Toolsets[name]
	if !exists {
		return nil, NewToolsetDoesNotExistError(name)
	}
	return toolset, nil
}

// ToolMetadata holds the toolset ownership and read-only classification of a tool.
type ToolMetadata struct {
	Toolset  string
	ReadOnly bool
}

// ToolMetadataMap returns metadata for all tools across all toolsets in the group.
func (tg *ToolsetGroup) ToolMetadataMap() map[string]ToolMetadata {
	meta := make(map[string]ToolMetadata)
	for tsName, ts := range tg.Toolsets {
		for _, tool := range ts.readTools {
			meta[tool.Tool.Name] = ToolMetadata{
				Toolset:  tsName,
				ReadOnly: true,
			}
		}
		for _, tool := range ts.writeTools {
			meta[tool.Tool.Name] = ToolMetadata{
				Toolset:  tsName,
				ReadOnly: false,
			}
		}
	}
	return meta
}

// EnabledToolsetSet returns the set of currently enabled toolset names in the group.
func (tg *ToolsetGroup) EnabledToolsetSet() map[string]bool {
	enabled := make(map[string]bool, len(tg.Toolsets))
	for tsName, ts := range tg.Toolsets {
		if tg.everythingOn || ts.Enabled {
			enabled[tsName] = true
		}
	}
	return enabled
}
