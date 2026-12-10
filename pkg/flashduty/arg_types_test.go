package flashduty

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

// TestWrongArgTypeIsToolError checks that a declared argument of the wrong
// JSON type fails the call instead of being read as omitted, which would drop
// its filter and return unfiltered results.
func TestWrongArgTypeIsToolError(t *testing.T) {
	t.Parallel()

	noClient := func(ctx context.Context) (context.Context, *Clients, error) {
		return ctx, nil, errors.New("the handler must not run")
	}
	cases := []struct {
		name string
		tool toolsets.ServerTool
		args string
		want string
	}{
		{
			name: "query_incidents incident_ids nested array",
			tool: toolsets.NewServerTool(QueryIncidents(noClient, translations.NullTranslationHelper)),
			args: `{"incident_ids":[["6b11e2f0a1b2c3d4e5f60718"]]}`,
			want: "parameter incident_ids is not of type string, is array: pass ONE string of comma-separated values, not a JSON array",
		},
		{
			name: "query_incidents nums array of booleans",
			tool: toolsets.NewServerTool(QueryIncidents(noClient, translations.NullTranslationHelper)),
			args: `{"nums":[true],"since":"7d"}`,
			want: "parameter nums is not of type string, is array: pass ONE string of comma-separated values, not a JSON array",
		},
		{
			name: "query_members email array",
			tool: toolsets.NewServerTool(QueryMembers(noClient, translations.NullTranslationHelper)),
			args: `{"email":["a@example.com"]}`,
			want: "parameter email is not of type string, is array",
		},
		{
			name: "query_incidents channel_ids empty array",
			tool: toolsets.NewServerTool(QueryIncidents(noClient, translations.NullTranslationHelper)),
			args: `{"channel_ids":[]}`,
			want: "parameter channel_ids is not of type string, is array: pass ONE string of comma-separated values, not a JSON array",
		},
		{
			name: "query_members person_ids fractional number",
			tool: toolsets.NewServerTool(QueryMembers(noClient, translations.NullTranslationHelper)),
			args: `{"person_ids":[5374042412889.5]}`,
			want: "parameter person_ids is not of type string, is array: pass ONE string of comma-separated values, not a JSON array",
		},
		{
			name: "query_members person_ids number beyond float64 precision",
			tool: toolsets.NewServerTool(QueryMembers(noClient, translations.NullTranslationHelper)),
			args: `{"person_ids":[9007199254740993]}`,
			want: "parameter person_ids is not of type string, is array: pass ONE string of comma-separated values, not a JSON array",
		},
		{
			name: "create_status_incident notify_subscribers string",
			tool: toolsets.NewServerTool(CreateStatusIncident(noClient, translations.NullTranslationHelper)),
			args: `{"page_id":1,"title":"Checkout errors","notify_subscribers":"true"}`,
			want: "parameter notify_subscribers is not of type boolean, is string",
		},
		{
			name: "query_incidents since boolean",
			tool: toolsets.NewServerTool(QueryIncidents(noClient, translations.NullTranslationHelper)),
			args: `{"since":true}`,
			want: "parameter since is not of type string, is boolean",
		},
		{
			name: "query_changes until array",
			tool: toolsets.NewServerTool(QueryChanges(noClient, translations.NullTranslationHelper)),
			args: `{"since":"1d","until":[1796716857]}`,
			want: "parameter until is not of type string, is array",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res, err := tc.tool.Handler(context.Background(), &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Arguments: json.RawMessage(tc.args)}})
			require.NoError(t, err)
			require.True(t, res.IsError)
			require.Equal(t, tc.want, res.Content[0].(*mcp.TextContent).Text)
		})
	}
}

// TestArgTypeCheckPassesValidArgs checks that Unix milliseconds as digit
// strings, a null, and an undeclared argument all reach the handler.
func TestArgTypeCheckPassesValidArgs(t *testing.T) {
	t.Parallel()

	var body map[string]any
	ts, _ := newQueryIncidentsHarness(t, &body)
	defer ts.Close()
	tool := toolsets.NewServerTool(QueryIncidents(newTestClients(t, ts.URL), translations.NullTranslationHelper))

	res, err := tool.Handler(context.Background(), &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{
		Arguments: json.RawMessage(`{"since":"1796716857724","until":"1796720457724","nums":null,"unknown":[1]}`),
	}})
	require.NoError(t, err)
	require.False(t, res.IsError, "%v", res.Content)
	require.Equal(t, int64(1796716857), bodyInt(t, body, "start_time"))
}

// TestCuratedParamsDeclareType checks that every curated tool parameter
// declares one JSON type: the argument type check relies on it, and some
// function-calling clients reject a type array.
func TestCuratedParamsDeclareType(t *testing.T) {
	t.Parallel()

	g := newFakeAPI(t, `{}`).group(t)
	for _, name := range curatedToolsets {
		for _, st := range g.Toolsets[name].Tools() {
			for param, s := range st.Tool.InputSchema.(*jsonschema.Schema).Properties {
				require.NotEmpty(t, s.Type, "%s.%s declares no single type", st.Tool.Name, param)
				require.Empty(t, s.Types, "%s.%s declares a type array", st.Tool.Name, param)
			}
		}
	}
}

// TestTimeArgsAcceptNumbers checks that a time argument passed as a JSON
// number sends the same request as the same digits passed as a string.
func TestTimeArgsAcceptNumbers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool, number, digits, field, want string
	}{
		{"query_incidents", `{"since":1796716857,"until":1796720457}`, `{"since":"1796716857","until":"1796720457"}`, "start_time", "1796716857"},
		{"query_incidents", `{"since":1796716857724,"until":1796720457724}`, `{"since":"1796716857724","until":"1796720457724"}`, "end_time", "1796720457"},
		{"query_changes", `{"since":1796716857,"until":1796720457}`, `{"since":"1796716857","until":"1796720457"}`, "start_time", "1796716857"},
		{"create_change_timeline", `{"page_id":1,"change_id":2,"description":"Fix deployed","at_seconds":1796716857}`, `{"page_id":1,"change_id":2,"description":"Fix deployed","at_seconds":"1796716857"}`, "at_seconds", "1796716857"},
	}
	for _, tc := range cases {
		t.Run(tc.tool+" "+tc.number, func(t *testing.T) {
			t.Parallel()
			sent := func(args string) map[string]any {
				api := newFakeAPI(t, `{"data":{"items":[],"total":0}}`)
				callTool(t, serverTool(t, api.group(t), tc.tool), args)
				return decodeBody(t, api.body)
			}
			fromNumber := sent(tc.number)
			require.Equal(t, sent(tc.digits), fromNumber)
			require.Equal(t, json.Number(tc.want), fromNumber[tc.field])
		})
	}
}

// TestEveryUnixTimeParamAcceptsNumber checks that each curated parameter
// documented as taking Unix seconds passes the argument type check with a
// JSON number, so a new time parameter cannot be left out of the exception.
func TestEveryUnixTimeParamAcceptsNumber(t *testing.T) {
	t.Parallel()

	g := newFakeAPI(t, `{"data":{"items":[],"total":0}}`).group(t)
	checked := 0
	for _, name := range curatedToolsets {
		for _, st := range g.Toolsets[name].Tools() {
			for param, s := range st.Tool.InputSchema.(*jsonschema.Schema).Properties {
				if !strings.Contains(strings.ToLower(s.Description), "unix seconds") {
					continue
				}
				checked++
				res, err := st.Handler(context.Background(), &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{
					Name:      st.Tool.Name,
					Arguments: json.RawMessage(`{"` + param + `":1796716857}`),
				}})
				require.NoError(t, err)
				require.NotContains(t, res.Content[0].(*mcp.TextContent).Text, "is not of type", "%s.%s", st.Tool.Name, param)
			}
		}
	}
	require.Equal(t, 5, checked, "curated time parameters")
}

// TestListArgsAcceptArrays checks that an array passed for a comma-separated
// list parameter sends the same request as the comma-separated string. Time
// windows are absolute so both calls compute the same range.
func TestListArgsAcceptArrays(t *testing.T) {
	t.Parallel()

	cases := []struct{ tool, array, joined string }{
		{"query_incidents", `{"nums":["2E7B2E","311510"],"since":"1796716857","until":"1796720457"}`, `{"nums":"2E7B2E,311510","since":"1796716857","until":"1796720457"}`},
		{"query_incidents", `{"incident_ids":["6b11e2f0a1b2c3d4e5f60718","6b10e2f0a1b2c3d4e5f60719"]}`, `{"incident_ids":"6b11e2f0a1b2c3d4e5f60718,6b10e2f0a1b2c3d4e5f60719"}`},
		{"query_incidents", `{"channel_ids":[5680934374889,3933255501155],"progress":["Triggered","Processing"],"since":"1796716857","until":"1796720457"}`, `{"channel_ids":"5680934374889,3933255501155","progress":"Triggered,Processing","since":"1796716857","until":"1796720457"}`},
		{"query_incident_timeline", `{"incident_ids":["6b1a8ab9f44c3b2fade32e51"]}`, `{"incident_ids":"6b1a8ab9f44c3b2fade32e51"}`},
		{"query_members", `{"person_ids":[8921679968532889,"427867951332889"]}`, `{"person_ids":"8921679968532889,427867951332889"}`},
	}
	for _, tc := range cases {
		t.Run(tc.tool+" "+tc.array, func(t *testing.T) {
			t.Parallel()
			sent := func(args string) []byte {
				api := newFakeAPI(t, `{"data":{"items":[],"total":0}}`)
				callTool(t, serverTool(t, api.group(t), tc.tool), args)
				require.NotEmpty(t, api.body)
				return api.body
			}
			require.JSONEq(t, string(sent(tc.joined)), string(sent(tc.array)))
		})
	}
}

// TestEveryListParamAcceptsArray checks that each curated parameter
// documented as comma-separated passes the argument type check with an array.
func TestEveryListParamAcceptsArray(t *testing.T) {
	t.Parallel()

	g := newFakeAPI(t, `{"data":{"items":[],"total":0}}`).group(t)
	checked := 0
	for _, name := range curatedToolsets {
		for _, st := range g.Toolsets[name].Tools() {
			for param, s := range st.Tool.InputSchema.(*jsonschema.Schema).Properties {
				if !strings.Contains(strings.ToLower(s.Description), "comma-separated") {
					continue
				}
				checked++
				res, err := st.Handler(context.Background(), &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{
					Name:      st.Tool.Name,
					Arguments: json.RawMessage(`{"` + param + `":["1","2"]}`),
				}})
				require.NoError(t, err)
				require.NotContains(t, res.Content[0].(*mcp.TextContent).Text, "is not of type", "%s.%s", st.Tool.Name, param)
			}
		}
	}
	require.Equal(t, 17, checked, "curated comma-separated parameters")
}
