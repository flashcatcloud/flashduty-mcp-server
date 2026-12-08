package flashduty

import (
	"context"
	"encoding/json"
	"errors"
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
			name: "query_incidents incident_ids array",
			tool: toolsets.NewServerTool(QueryIncidents(noClient, translations.NullTranslationHelper)),
			args: `{"incident_ids":["6b11e2f0a1b2c3d4e5f60718","6b10e2f0a1b2c3d4e5f60719"]}`,
			want: "parameter incident_ids is not of type string, is array: pass ONE string of comma-separated values, not a JSON array",
		},
		{
			name: "query_incidents nums array",
			tool: toolsets.NewServerTool(QueryIncidents(noClient, translations.NullTranslationHelper)),
			args: `{"nums":["311510"],"since":"7d"}`,
			want: "parameter nums is not of type string, is array: pass ONE string of comma-separated values, not a JSON array",
		},
		{
			name: "query_members email array",
			tool: toolsets.NewServerTool(QueryMembers(noClient, translations.NullTranslationHelper)),
			args: `{"email":["a@example.com"]}`,
			want: "parameter email is not of type string, is array",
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
			want: "parameter since is not of type string or number, is boolean",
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

// TestArgTypeCheckPassesValidArgs checks that a number for a time argument,
// a null, and an undeclared argument all reach the handler.
func TestArgTypeCheckPassesValidArgs(t *testing.T) {
	t.Parallel()

	var body map[string]any
	ts, _ := newQueryIncidentsHarness(t, &body)
	defer ts.Close()
	tool := toolsets.NewServerTool(QueryIncidents(newTestClients(t, ts.URL), translations.NullTranslationHelper))

	res, err := tool.Handler(context.Background(), &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{
		Arguments: json.RawMessage(`{"since":1712000000000,"until":1712003600000,"nums":null,"unknown":[1]}`),
	}})
	require.NoError(t, err)
	require.False(t, res.IsError, "%v", res.Content)
	require.Equal(t, int64(1712000000), bodyInt(t, body, "start_time"))
}

// TestCuratedParamsDeclareType checks that every curated tool parameter
// declares its JSON type, which the argument type check relies on.
func TestCuratedParamsDeclareType(t *testing.T) {
	t.Parallel()

	g := newFakeAPI(t, `{}`).group(t)
	for _, name := range curatedToolsets {
		for _, st := range g.Toolsets[name].Tools() {
			for param, s := range st.Tool.InputSchema.(*jsonschema.Schema).Properties {
				require.True(t, s.Type != "" || len(s.Types) > 0, "%s.%s declares no type", st.Tool.Name, param)
			}
		}
	}
}
