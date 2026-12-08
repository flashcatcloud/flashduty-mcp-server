package flashduty

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	flashduty "github.com/flashcatcloud/go-flashduty"
	"github.com/flashcatcloud/go-flashduty/openapi"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

var update = flag.Bool("update", false, "rewrite golden files and generated docs")

// fakeAPI answers every request with the given data envelope and records the
// last request body.
type fakeAPI struct {
	srv  *httptest.Server
	path string
	body []byte
}

func newFakeAPI(t *testing.T, envelope string) *fakeAPI {
	t.Helper()
	f := &fakeAPI{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.path = r.URL.Path
		f.body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, envelope)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// group builds the toolset group against the fake API.
func (f *fakeAPI) group(t *testing.T) *toolsets.ToolsetGroup {
	t.Helper()
	client, err := flashduty.NewClient("test-key", flashduty.WithBaseURL(f.srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	g, err := DefaultToolsetGroup(func(ctx context.Context) (context.Context, *Clients, error) {
		return ctx, &Clients{New: client}, nil
	}, false, translations.NullTranslationHelper)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// serverTool finds a tool by name in g.
func serverTool(t *testing.T, g *toolsets.ToolsetGroup, name string) toolsets.ServerTool {
	t.Helper()
	for _, st := range allTools(g) {
		if st.Tool.Name == name {
			return st
		}
	}
	t.Fatalf("no tool %s", name)
	return toolsets.ServerTool{}
}

func allTools(g *toolsets.ToolsetGroup) []toolsets.ServerTool {
	var out []toolsets.ServerTool
	for _, ts := range g.Toolsets {
		out = append(out, ts.Tools()...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tool.Name < out[j].Tool.Name })
	return out
}

func callTool(t *testing.T, st toolsets.ServerTool, args string) string {
	t.Helper()
	res, err := st.Handler(context.Background(), &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: st.Tool.Name, Arguments: json.RawMessage(args)}})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError {
		t.Fatalf("%s returned an error: %s", st.Tool.Name, text)
	}
	return text
}

func decodeBody(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("request body %q: %v", b, err)
	}
	return m
}

// TestGeneratedToolsSnapshot pins the generated tool list — name, access,
// toolset and schema size — and the operations left out. Run with -update
// after upgrading go-flashduty and review the diff.
func TestGeneratedToolsSnapshot(t *testing.T) {
	g := newFakeAPI(t, `{}`).group(t)
	meta := g.ToolMetadataMap()
	if n := len(allTools(g)); n != len(meta) {
		t.Fatalf("%d tools share %d names: a generated tool would replace a curated one", n, len(meta))
	}
	var b strings.Builder
	for _, st := range allTools(g) {
		m := meta[st.Tool.Name]
		if slices.Contains(curatedToolsets, m.Toolset) {
			continue
		}
		access := "write"
		if m.ReadOnly {
			access = "read"
		}
		schema, _ := json.Marshal(st.Tool.InputSchema)
		fmt.Fprintf(&b, "%s %s %s %d\n", st.Tool.Name, access, m.Toolset, len(schema))
	}
	b.WriteString("\nskipped:\n")
	ops, err := openapi.Operations()
	if err != nil {
		t.Fatal(err)
	}
	for i := range ops {
		if op := &ops[i]; !toolCarriesJSON(op) {
			fmt.Fprintf(&b, "%s request=%s response=%s\n", op.Name, strings.Join(op.RequestTypes, ","), strings.Join(op.ResponseTypes, ","))
		}
	}
	compareGolden(t, "testdata/generated_tools.golden", b.String())
}

func compareGolden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil { //nolint:gosec // paths are fixed by the tests
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // paths are fixed by the tests
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("%s is stale; run go test ./pkg/flashduty -run %s -update and review the diff", path, t.Name())
	}
}

func TestGeneratedTool_ForwardsInt64Exactly(t *testing.T) {
	api := newFakeAPI(t, `{"data":{"items":[],"total":0}}`)
	callTool(t, serverTool(t, api.group(t), "incident_list"), `{"responder_ids":[9007199254740993],"since":"1h"}`)
	if !strings.Contains(string(api.body), `"responder_ids":[9007199254740993]`) {
		t.Fatalf("request body %s does not carry 9007199254740993 exactly", api.body)
	}
}

func TestGeneratedTool_WindowSchema(t *testing.T) {
	g := newFakeAPI(t, `{}`).group(t)
	for name, gone := range map[string]string{"incident_list": "start_time", "monit_dashboard-panel-run": "time"} {
		var schema struct {
			Properties map[string]any `json:"properties"`
			Required   []string       `json:"required"`
		}
		if err := json.Unmarshal(serverTool(t, g, name).Tool.InputSchema.(json.RawMessage), &schema); err != nil {
			t.Fatal(err)
		}
		if schema.Properties[gone] != nil || slices.Contains(schema.Required, gone) {
			t.Errorf("%s schema still has %s", name, gone)
		}
		if schema.Properties["since"] == nil || schema.Properties["until"] == nil {
			t.Errorf("%s schema lacks since/until", name)
		}
	}
}

func TestGeneratedTool_WindowConversion(t *testing.T) {
	since, until := "2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z"
	const s, u = 1767225600, 1767312000
	for _, tc := range []struct {
		tool, args string
		at         func(body map[string]any) map[string]any
		start, end string
		scale      int64
	}{
		{"incident_list", `{}`, func(b map[string]any) map[string]any { return b }, "start_time", "end_time", 1},
		{"rum_issue-list", `{}`, func(b map[string]any) map[string]any { return b }, "start_time", "end_time", 1000},
		{"monit_dashboard-panel-run", `{"dashboard_id":"d","panel_id":"p"}`, func(b map[string]any) map[string]any { return b["time"].(map[string]any) }, "from_ms", "to_ms", 1000},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			api := newFakeAPI(t, `{"data":{"items":[]}}`)
			args := decodeBody(t, []byte(tc.args))
			args["since"], args["until"] = since, until
			raw, _ := json.Marshal(args)
			out := callTool(t, serverTool(t, api.group(t), tc.tool), string(raw))
			at := tc.at(decodeBody(t, api.body))
			if at[tc.start] != json.Number(fmt.Sprint(s*tc.scale)) || at[tc.end] != json.Number(fmt.Sprint(u*tc.scale)) {
				t.Errorf("sent %s=%v %s=%v, want %d and %d", tc.start, at[tc.start], tc.end, at[tc.end], s*tc.scale, u*tc.scale)
			}
			var res struct{ Window window }
			_ = json.Unmarshal([]byte(out), &res)
			want := window{Since: time.Unix(s, 0).Format(time.RFC3339), Until: time.Unix(u, 0).Format(time.RFC3339)}
			if res.Window != want {
				t.Errorf("window = %+v, want %+v", res.Window, want)
			}
		})
	}
}

func TestGeneratedTool_WindowDefaultsToPast24h(t *testing.T) {
	api := newFakeAPI(t, `{"data":{"items":[]}}`)
	callTool(t, serverTool(t, api.group(t), "incident_list"), `{}`)
	body := decodeBody(t, api.body)
	start, _ := body["start_time"].(json.Number).Int64()
	end, _ := body["end_time"].(json.Number).Int64()
	if end-start != 86400 || time.Since(time.Unix(end, 0)).Abs() > time.Minute {
		t.Fatalf("window %d..%d, want the 24h ending now", start, end)
	}
}

// An optional window sends only the sides given: a Prometheus instant query
// takes an end time alone, and an omitted window leaves the API's default.
func TestGeneratedTool_OptionalWindowSendsOnlyGivenSides(t *testing.T) {
	api := newFakeAPI(t, `{"data":{"items":[]}}`)
	g := api.group(t)
	callTool(t, serverTool(t, g, "monit_query-explore"), `{"datasource_id":1,"expr":"up","args":{},"execution":{"kind":"instant"},"until":"1767312000"}`)
	exec := decodeBody(t, api.body)["execution"].(map[string]any)
	if exec["to_ms"] != json.Number("1767312000000") || exec["from_ms"] != nil || exec["kind"] != "instant" {
		t.Fatalf("execution = %v, want kind and to_ms only", exec)
	}

	out := callTool(t, serverTool(t, g, "schedule_list"), `{}`)
	body := decodeBody(t, api.body)
	if body["start"] != nil || body["end"] != nil || strings.Contains(out, `"window"`) {
		t.Fatalf("sent %v and returned %s; want no window", body, out)
	}

	callTool(t, serverTool(t, g, "schedule_list"), `{"since":"1767225600"}`)
	body = decodeBody(t, api.body)
	end, _ := body["end"].(json.Number).Int64()
	if body["start"] != json.Number("1767225600") || time.Since(time.Unix(end, 0)).Abs() > time.Minute {
		t.Fatalf("sent %v, want start and end=now", body)
	}
}

func TestGeneratedTool_RejectsRawWindowFields(t *testing.T) {
	g := newFakeAPI(t, `{}`).group(t)
	res, err := serverTool(t, g, "incident_list").Handler(context.Background(), &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Arguments: json.RawMessage(`{"start_time":1}`)}})
	if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "since/until") {
		t.Fatalf("got %+v, %v; want an error pointing at since/until", res, err)
	}
}

func TestGeneratedTool_EmptyWriteResultReportsRequestID(t *testing.T) {
	api := newFakeAPI(t, `{"request_id":"req-1","data":null}`)
	out := callTool(t, serverTool(t, api.group(t), "incident_ack"), `{"incident_ids":["a"]}`)
	if out != `{"request_id":"req-1"}` {
		t.Fatalf("result %s, want the request id", out)
	}
	if api.path != "/incident/ack" {
		t.Fatalf("called %s", api.path)
	}
}

func TestCompleteness(t *testing.T) {
	shape := &resultShape{pageArg: "p", cursorArg: true, narrow: "lower `limit`"}
	for _, tc := range []struct {
		name, args, data, want string
	}{
		{"next page by number", `{"p":1,"limit":20}`, `{"items":[1,2],"total":154}`,
			"Incomplete: more results exist. This page has 2 items of 154. Next page: call again with the same arguments and p=2."},
		{"cursor", `{}`, `{"items":[1],"has_next_page":true,"search_after_ctx":"c1"}`,
			`Incomplete: more results exist. This page has 1 items. Next page: call again with the same arguments and search_after_ctx="c1".`},
		{"uncapped total", `{}`, `{"items":[1],"total":1518}`,
			"Incomplete: more results exist. This page has 1 items of 1518. Next page: call again with the same arguments and p=2."},
		{"capped total", `{}`, `{"items":[1],"total":1000,"has_next_page":true}`,
			"Incomplete: more results exist. This page has 1 items of at least 1000 (totals stop counting at 1000). Next page: call again with the same arguments and p=2."},
		{"last page", `{"p":3,"limit":20}`, `{"items":[1,2],"total":42}`,
			"Complete: this page has 2 items and no further page follows (42 in total)."},
		{"no metadata", `{}`, `{"items":null}`,
			"0 items; the response does not report a total or a next page."},
		{"rows named for their kind", `{}`, `{"sessions":[1],"total":3}`,
			"Incomplete: more results exist. This page has 1 items of 3. Next page: call again with the same arguments and p=2."},
		{"later page of unknown size", `{"p":3}`, `{"items":[1,2],"total":45}`,
			"This page has 2 items of 45 in total; pass `limit` to learn whether more pages follow."},
		{"total without paging metadata", `{}`, `{"items":[1,2],"total":2}`,
			"Complete: this page has 2 items and no further page follows (2 in total)."},
		{"capped total passed", `{"p":51,"limit":20}`, `{"items":[1,2],"total":1000}`,
			"Possibly incomplete: this page has 2 items and ends at result 1002, but the total of 1000 is where counting stops, so more results may exist. To see them, lower `limit`."},
		{"capped total reached exactly", `{"p":50,"limit":20}`, `{"items":[` + strings.Repeat("1,", 19) + `1],"total":1000}`,
			"Possibly incomplete: this page has 20 items and ends at result 1000, but the total of 1000 is where counting stops, so more results may exist. To see them, lower `limit`."},
		{"capped total with no next page", `{}`, `{"items":[1],"total":1000,"has_next_page":false}`,
			"Possibly incomplete: this page has 1 items and ends at result 1, but the total of 1000 is where counting stops, so more results may exist. To see them, lower `limit`."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := shape.result(decodeBody(t, []byte(tc.args)), json.RawMessage(tc.data), "", nil)
			var got struct{ Completeness string }
			_ = json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &got)
			if got.Completeness != tc.want {
				t.Errorf("completeness\n got %s\nwant %s", got.Completeness, tc.want)
			}
		})
	}
}

func TestListKey(t *testing.T) {
	for data, want := range map[string]string{
		`{"items":[],"total":0}`:          "items",
		`{"items":null}`:                  "items",
		`{"skills":[],"total":3}`:         "skills",
		`{"tags":["a"],"name":"x"}`:       "",
		`{"items":[],"labels":[]}`:        "",
		`{"items":[],"meta":{"total":1}}`: "",
	} {
		got, _ := listKey(decodeBody(t, []byte(data)))
		if got != want {
			t.Errorf("listKey(%s) = %q, want %q", data, got, want)
		}
	}
}

func TestCompletenessByOffset(t *testing.T) {
	shape := &resultShape{offsetArg: true, narrow: "lower `limit`"}
	res := shape.result(decodeBody(t, []byte(`{"offset":4,"limit":2}`)), json.RawMessage(`{"items":[1,2],"total":12}`), "", nil)
	var got struct{ Completeness string }
	_ = json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &got)
	want := "Incomplete: more results exist. This page has 2 items of 12. Next page: call again with the same arguments and offset=6."
	if got.Completeness != want {
		t.Errorf("completeness\n got %s\nwant %s", got.Completeness, want)
	}
}

// A string `page` argument (a heatmap's page URL) is not a page number.
func TestResultShapeIgnoresNonIntegerPage(t *testing.T) {
	op, ok := openapi.Lookup("rum_heatmap-elements")
	if !ok {
		t.Fatal("no rum_heatmap-elements operation")
	}
	var input map[string]any
	if err := json.Unmarshal(op.Input, &input); err != nil {
		t.Fatal(err)
	}
	if shape := newResultShape(op, input); shape.pageArg != "" {
		t.Fatalf("pageArg = %q, want none", shape.pageArg)
	}
}

func TestResultCappedAt100KB(t *testing.T) {
	shape := &resultShape{pageArg: "p", narrow: "lower `limit`"}
	item := `"` + strings.Repeat("x", 1000) + `"`
	items := strings.TrimSuffix(strings.Repeat(item+",", 300), ",")

	t.Run("list keeps leading items", func(t *testing.T) {
		res := shape.result(map[string]any{}, json.RawMessage(`{"items":[`+items+`],"total":900,"has_next_page":true}`), "", nil)
		text := res.Content[0].(*mcp.TextContent).Text
		var got struct {
			Items        []string
			Completeness string
		}
		if err := json.Unmarshal([]byte(text), &got); err != nil {
			t.Fatalf("truncated list is not JSON: %v", err)
		}
		if len(text) > maxResultBytes || len(got.Items) < 95 || len(got.Items) >= 300 {
			t.Fatalf("%d bytes with %d items", len(text), len(got.Items))
		}
		want := fmt.Sprintf("Incomplete: more results exist. This page has 300 items of 900. Only the first %d of the 300 items on this page are included: %d were cut to keep the result under 100KB. To see them, lower `limit`.", len(got.Items), 300-len(got.Items))
		if got.Completeness != want {
			t.Fatalf("completeness %q lacks %q", got.Completeness, want)
		}
	})

	t.Run("a cut last page is not complete", func(t *testing.T) {
		res := shape.result(map[string]any{}, json.RawMessage(`{"items":[`+items+`],"total":300}`), "", nil)
		var got struct {
			Items        []string
			Completeness string
		}
		if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &got); err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("Incomplete: no further page follows, but this page is cut (300 in total). Only the first %d of the 300 items on this page are included: %d were cut to keep the result under 100KB. To see them, lower `limit`.", len(got.Items), 300-len(got.Items))
		if got.Completeness != want {
			t.Fatalf("completeness\n got %s\nwant %s", got.Completeness, want)
		}
	})

	t.Run("other results are cut with a note", func(t *testing.T) {
		res := shape.result(map[string]any{}, json.RawMessage(`{"rows":[`+items+`]}`), "", nil)
		text := res.Content[0].(*mcp.TextContent).Text
		if len(text) > maxResultBytes || !strings.Contains(text, "bytes to stay under 100KB; the text above is incomplete. For a smaller result, lower `limit`.]") {
			t.Fatalf("%d bytes, tail %q", len(text), text[len(text)-200:])
		}
	})
}

func TestResultTOONKeepsNumbers(t *testing.T) {
	SetOutputFormat(OutputFormatTOON)
	defer SetOutputFormat(OutputFormatJSON)
	res := (&resultShape{}).result(nil, json.RawMessage(`{"id":9007199254740993}`), "", nil)
	if got := res.Content[0].(*mcp.TextContent).Text; got != `id: "9007199254740993"` {
		t.Fatalf("toon output %q", got)
	}
}

func TestTagToolset(t *testing.T) {
	for tag, want := range map[string]string{
		"On-call/Incidents":            "oncall-incidents",
		"AI SRE/A2A agents":            "ai-sre-a2a-agents",
		"Platform/Roles & permissions": "platform-roles-permissions",
	} {
		if got := tagToolset(tag); got != want {
			t.Errorf("tagToolset(%q) = %q, want %q", tag, got, want)
		}
	}
}
