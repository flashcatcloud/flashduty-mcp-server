package flashduty

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/flashcatcloud/go-flashduty/openapi"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	toon "github.com/toon-format/toon-go"
)

const (
	// maxResultBytes caps one generated tool result.
	maxResultBytes = 100 * 1024
	// totalCap is where the list operations that cap their total stop
	// counting, so a total equal to it means at least that many.
	totalCap = 1000
)

// resultShape holds what a generated tool needs to describe its result: how
// the operation pages and which arguments shrink its result.
type resultShape struct {
	pageArg   string // "p" or "page" when the operation pages by number
	pageSize  int64  // default of the limit argument; 0 when none is declared
	offsetArg bool   // the operation pages by an offset argument
	cursorArg bool   // the operation accepts search_after_ctx
	narrow    string // advice naming the arguments that shrink the result
}

func newResultShape(op *openapi.Operation, input map[string]any) *resultShape {
	props, _ := input["properties"].(map[string]any)
	isInteger := func(name string) bool {
		p, _ := props[name].(map[string]any)
		return p != nil && p["type"] == "integer"
	}
	s := &resultShape{offsetArg: isInteger("offset")}
	for _, name := range []string{"p", "page"} {
		if isInteger(name) {
			s.pageArg = name
			break
		}
	}
	if limit, ok := props["limit"].(map[string]any); ok {
		if d, ok := limit["default"].(float64); ok {
			s.pageSize = int64(d)
		}
	}
	_, s.cursorArg = props["search_after_ctx"]

	var advice []string
	if props["limit"] != nil {
		advice = append(advice, "lower `limit`")
	}
	if op.TimeRange != nil {
		advice = append(advice, "shorten `since`/`until`")
	}
	var filters []string
	for name := range props {
		if name == "query" || strings.HasSuffix(name, "_ids") {
			filters = append(filters, "`"+name+"`")
		}
	}
	sort.Strings(filters)
	if len(filters) > 5 {
		filters = filters[:5]
	}
	if len(filters) > 0 {
		advice = append(advice, "filter with "+strings.Join(filters, ", "))
	}
	if len(advice) == 0 {
		advice = append(advice, "request fewer items")
	}
	s.narrow = strings.Join(advice, ", or ")
	return s
}

// result renders an operation's data as the tool result. A list adds a
// `completeness` statement, a windowed query its `window`, and a result over
// maxResultBytes keeps as many leading items as fit (a list) or its first
// maxResultBytes (anything else). Empty data reports the request ID.
func (s *resultShape) result(args map[string]any, data json.RawMessage, requestID string, w *window) *mcp.CallToolResult {
	var v any = map[string]any{"request_id": requestID}
	if trimmed := bytes.TrimSpace(data); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.UseNumber()
		if err := dec.Decode(&v); err != nil {
			return ToolError(fmt.Sprintf("failed to decode result: %v", err))
		}
	}
	obj, isObj := v.(map[string]any)
	key, isList := "", false
	if isObj {
		key, isList = listKey(obj)
	}
	if w != nil {
		if !isObj {
			obj = map[string]any{"data": v}
			v = obj
		}
		obj["window"] = w
	}
	var items []any
	if isList {
		items, _ = obj[key].([]any)
		obj["completeness"] = s.completeness(args, obj, len(items), len(items))
	}
	out, err := encodeResult(v)
	if err != nil {
		return ToolError(fmt.Sprintf("failed to marshal result: %v", err))
	}
	if len(out) <= maxResultBytes {
		return textResult(out)
	}
	if isList {
		fits := func(k int) ([]byte, bool) {
			obj[key] = items[:k]
			obj["completeness"] = s.completeness(args, obj, len(items), k)
			b, err := encodeResult(v)
			return b, err == nil && len(b) <= maxResultBytes
		}
		// The largest k whose result fits; the full list does not.
		k := sort.Search(len(items), func(k int) bool { _, ok := fits(k + 1); return !ok })
		if b, ok := fits(k); ok {
			return textResult(b)
		}
	}
	note := func(cut int) string {
		return fmt.Sprintf("\n\n[Result cut at %d of %d bytes to stay under 100KB; the text above is incomplete. For a smaller result, %s.]", cut, len(out), s.narrow)
	}
	cut := out[:maxResultBytes-len(note(maxResultBytes))]
	for !utf8.Valid(cut) {
		cut = cut[:len(cut)-1]
	}
	return textResult(append(cut, note(len(cut))...))
}

// listKey returns the row array of a list result: the one array field beside
// only scalar fields, named items, docs or list (null when empty), or named
// for its rows (sessions, skills) beside a paging field such as total.
func listKey(obj map[string]any) (string, bool) {
	key, paged := "", false
	for name, field := range obj {
		switch field.(type) {
		case []any:
			if key != "" {
				return "", false
			}
			key = name
		case nil:
			if name == "items" || name == "docs" || name == "list" {
				if key != "" {
					return "", false
				}
				key = name
			}
		case map[string]any:
			return "", false
		}
		switch name {
		case "total", "has_next_page", "search_after_ctx":
			paged = true
		}
	}
	named := key == "items" || key == "docs" || key == "list"
	if key == "" || (!paged && !named) {
		return "", false
	}
	return key, true
}

// completeness states whether a list page holds every result and how to fetch
// the next page; kept < returned when the size cap cut items, and the advice
// is then to shrink the page, since the next page would skip the cut items.
// A list is called complete only when no page follows, no item was cut, and
// the total is not the capped count (which only bounds the total from below).
func (s *resultShape) completeness(args, obj map[string]any, returned, kept int) string {
	total, hasTotal := intValue(obj["total"])
	page, ok := intValue(args[s.pageArg])
	if !ok || page < 1 {
		page = 1
	}
	size, ok := intValue(args["limit"])
	if !ok || size < 1 {
		size = s.pageSize
	}
	offset, _ := intValue(args["offset"])
	// seen counts the results up to the end of this page.
	seen := int64(returned)
	switch {
	case s.pageArg != "":
		seen += (page - 1) * size
	case s.offsetArg:
		seen += offset
	}
	// Without a page size, a later page's total says nothing about the rest.
	sizeKnown := s.pageArg == "" || page == 1 || size > 0
	more, known := false, hasTotal && sizeKnown
	if hasNext, ok := obj["has_next_page"].(bool); ok {
		more, known = hasNext, true
	} else if known {
		more = total > seen
	}
	cursor, _ := obj["search_after_ctx"].(string)
	capped := hasTotal && total == totalCap

	var b strings.Builder
	switch {
	case more:
		fmt.Fprintf(&b, "Incomplete: more results exist. This page has %d items", returned)
		if hasTotal {
			if total == totalCap {
				fmt.Fprintf(&b, " of at least %d (totals stop counting at %d)", total, totalCap)
			} else {
				fmt.Fprintf(&b, " of %d", total)
			}
		}
		switch {
		case kept < returned:
			b.WriteString(".")
		case cursor != "" && s.cursorArg:
			fmt.Fprintf(&b, ". Next page: call again with the same arguments and search_after_ctx=%q.", cursor)
		case s.pageArg != "":
			fmt.Fprintf(&b, ". Next page: call again with the same arguments and %s=%d.", s.pageArg, page+1)
		case s.offsetArg:
			fmt.Fprintf(&b, ". Next page: call again with the same arguments and offset=%d.", seen)
		default:
			fmt.Fprintf(&b, ". This operation does not page; to see the rest, %s.", s.narrow)
		}
	case capped:
		fmt.Fprintf(&b, "Possibly incomplete: this page has %d items and ends at result %d, but the total of %d is where counting stops, so more results may exist. To see them, %s.", returned, seen, totalCap, s.narrow)
	case known && kept < returned:
		fmt.Fprintf(&b, "Incomplete: no further page follows, but this page is cut")
		if hasTotal {
			fmt.Fprintf(&b, " (%d in total)", total)
		}
		b.WriteString(".")
	case known:
		fmt.Fprintf(&b, "Complete: this page has %d items and no further page follows", returned)
		if hasTotal {
			fmt.Fprintf(&b, " (%d in total)", total)
		}
		b.WriteString(".")
	case hasTotal:
		fmt.Fprintf(&b, "This page has %d items of %d in total; pass `limit` to learn whether more pages follow.", returned, total)
	default:
		fmt.Fprintf(&b, "%d items; the response does not report a total or a next page.", returned)
	}
	if kept < returned {
		fmt.Fprintf(&b, " Only the first %d of the %d items on this page are included: %d were cut to keep the result under 100KB. To see them, %s.", kept, returned, returned-kept, s.narrow)
	}
	return b.String()
}

func intValue(v any) (int64, bool) {
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case string:
		i, err := strconv.ParseInt(n, 10, 64)
		return i, err == nil
	}
	return 0, false
}

// encodeResult renders v in the configured output format, keeping every digit
// of the numbers received.
func encodeResult(v any) ([]byte, error) {
	if outputFormat == OutputFormatTOON {
		return toon.Marshal(toonNumbers(v))
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// toonNumbers returns v with each integral json.Number as an int64: TOON
// renders a json.Number through float64, which rounds integers above 2^53,
// while it renders such an int64 exactly (as a quoted string).
func toonNumbers(v any) any {
	switch t := v.(type) {
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = toonNumbers(e)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = toonNumbers(e)
		}
		return out
	}
	return v
}

func textResult(b []byte) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}
}
