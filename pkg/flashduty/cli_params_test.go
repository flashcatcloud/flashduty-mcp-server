package flashduty

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	flashduty "github.com/flashcatcloud/go-flashduty"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

// TestToolParamsMatchCLIFlags checks that each tool parameter named after its
// Flashduty CLI flag is advertised under that name, not the old one, and
// reaches the API request.
func TestToolParamsMatchCLIFlags(t *testing.T) {
	t.Parallel()

	type toolFn func(GetFlashdutyClientFn, translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc)
	cases := []struct {
		name     string
		tool     toolFn
		param    string
		old      string
		args     map[string]any
		path     string
		response string
		check    func(t *testing.T, body map[string]any)
	}{
		{
			name:  "create_incident channel",
			tool:  CreateIncident,
			param: "channel", old: "channel_id",
			args:     map[string]any{"title": "Checkout errors", "severity": "Critical", "channel": float64(1001)},
			path:     "/incident/create",
			response: `{"data":{"incident_id":"i1"}}`,
			check: func(t *testing.T, body map[string]any) {
				require.InDelta(t, 1001, body["channel_id"], 0)
			},
		},
		{
			name:  "create_incident assign",
			tool:  CreateIncident,
			param: "assign", old: "assigned_to",
			args:     map[string]any{"title": "Checkout errors", "severity": "Critical", "assign": "101,102"},
			path:     "/incident/create",
			response: `{"data":{"incident_id":"i1"}}`,
			check: func(t *testing.T, body map[string]any) {
				assigned, ok := body["assigned_to"].(map[string]any)
				require.True(t, ok, "assigned_to = %#v", body["assigned_to"])
				require.Equal(t, []any{float64(101), float64(102)}, assigned["person_ids"])
			},
		},
		{
			name:  "create_status_incident description",
			tool:  CreateStatusIncident,
			param: "description", old: "message",
			args:     map[string]any{"page_id": float64(1), "title": "Checkout errors", "description": "Payments fail"},
			path:     "/status-page/change/create",
			response: `{"data":{"change_id":1,"change_name":"t"}}`,
			check: func(t *testing.T, body map[string]any) {
				require.Equal(t, "Payments fail", body["description"])
				updates, ok := body["updates"].([]any)
				require.True(t, ok && len(updates) == 1, "updates = %#v", body["updates"])
				require.Equal(t, "Payments fail", updates[0].(map[string]any)["description"])
			},
		},
		{
			name:  "create_change_timeline description",
			tool:  CreateChangeTimeline,
			param: "description", old: "message",
			args:     map[string]any{"page_id": float64(1), "change_id": float64(2), "description": "Fix deployed"},
			path:     "/status-page/change/timeline/create",
			response: `{"data":{"update_id":"u1"}}`,
			check: func(t *testing.T, body map[string]any) {
				require.Equal(t, "Fix deployed", body["description"])
			},
		},
		{
			name:  "create_change_timeline at_seconds",
			tool:  CreateChangeTimeline,
			param: "at_seconds", old: "at",
			args:     map[string]any{"page_id": float64(1), "change_id": float64(2), "description": "Fix deployed", "at_seconds": "1712000000"},
			path:     "/status-page/change/timeline/create",
			response: `{"data":{"update_id":"u1"}}`,
			check: func(t *testing.T, body map[string]any) {
				require.InDelta(t, 1712000000, body["at_seconds"], 0)
			},
		},
		{
			name:  "validate_template incident",
			tool:  ValidateTemplate,
			param: "incident", old: "incident_id",
			args:     map[string]any{"channel": "email", "template_code": "{{.Title}}", "incident": "6b11e2f0a1b2c3d4e5f60718"},
			path:     "/template/preview",
			response: `{"data":{"success":true,"content":"t"}}`,
			check: func(t *testing.T, body map[string]any) {
				require.Equal(t, "6b11e2f0a1b2c3d4e5f60718", body["incident_id"])
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var body map[string]any
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, tc.path, r.URL.Path)
				require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.response))
			}))
			defer ts.Close()
			client, err := flashduty.NewClient("test-key", flashduty.WithBaseURL(ts.URL))
			require.NoError(t, err)

			tool, handler := tc.tool(func(ctx context.Context) (context.Context, *Clients, error) {
				return ctx, &Clients{New: client}, nil
			}, translations.NullTranslationHelper)
			props := tool.InputSchema.(*jsonschema.Schema).Properties
			require.Contains(t, props, tc.param)
			require.NotContains(t, props, tc.old)

			result, err := handler(context.Background(), tc.args)
			require.NoError(t, err)
			require.False(t, result.IsError, "%v", result.Content)
			tc.check(t, body)
		})
	}
}

// TestQueryFieldsNameMatchesExactly checks that query_fields' name, like the
// CLI's `field list --name`, keeps only the field with exactly that name.
func TestQueryFieldsNameMatchesExactly(t *testing.T) {
	t.Parallel()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/field/list", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"items":[` +
			`{"field_id":"f1","field_name":"service","display_name":"Service","field_type":"text","value_type":"string"},` +
			`{"field_id":"f2","field_name":"service_tier","display_name":"Service tier","field_type":"text","value_type":"string"}]}}`))
	}))
	defer ts.Close()
	client, err := flashduty.NewClient("test-key", flashduty.WithBaseURL(ts.URL))
	require.NoError(t, err)

	tool, handler := QueryFields(func(ctx context.Context) (context.Context, *Clients, error) {
		return ctx, &Clients{New: client}, nil
	}, translations.NullTranslationHelper)
	props := tool.InputSchema.(*jsonschema.Schema).Properties
	require.Contains(t, props, "name")
	require.NotContains(t, props, "field_name")

	result, err := handler(context.Background(), map[string]any{"name": "service"})
	require.NoError(t, err)
	require.False(t, result.IsError, "%v", result.Content)
	var out struct {
		Fields []flashduty.FieldItem `json:"fields"`
		Total  int                   `json:"total"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &out))
	require.Equal(t, 1, out.Total)
	require.Equal(t, "f1", out.Fields[0].FieldID)
}

// TestIDListParamsSayOneString checks that every curated parameter taking
// several comma-separated IDs says it is one string, not a JSON array.
func TestIDListParamsSayOneString(t *testing.T) {
	t.Parallel()

	g := newFakeAPI(t, `{}`).group(t)
	idLists := map[string]bool{"nums": true, "assign": true, "affected_components": true}
	n := 0
	for _, name := range curatedToolsets {
		for _, st := range g.Toolsets[name].Tools() {
			for param, s := range st.Tool.InputSchema.(*jsonschema.Schema).Properties {
				if !idLists[param] && !strings.HasSuffix(param, "_ids") {
					continue
				}
				n++
				require.Contains(t, s.Description, "ONE string of comma-separated values, not a JSON array", "%s.%s", st.Tool.Name, param)
			}
		}
	}
	require.Equal(t, 16, n, "curated ID-list parameters")
}
