package flashduty

import (
	"context"
	"fmt"

	flashduty "github.com/flashcatcloud/go-flashduty"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

const queryAlertEventsDescription = `Query raw events for a single alert. Returns the upstream event stream that produced the alert (e.g. each individual Prometheus firing).`

// QueryAlertEvents creates a tool to query raw events of a single alert.
func QueryAlertEvents(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "query_alert_events",
			Description: t("TOOL_QUERY_ALERT_EVENTS_DESCRIPTION", queryAlertEventsDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_QUERY_ALERT_EVENTS_USER_TITLE", "Query alert events"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"alert_id": {Type: "string", Description: "Alert ID whose raw events should be returned."},
				},
				Required: []string{"alert_id"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			alertID, err := RequiredParam[string](args, "alert_id")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			out, _, err := client.New.Alerts.ReadEventList(ctx, &flashduty.AlertEventListRequest{AlertID: alertID})
			if err != nil {
				return ToolError(fmt.Sprintf("Unable to retrieve alert events: %v", err)), nil
			}

			return MarshalResult(map[string]any{
				"alert_events": out.Items,
			}), nil
		}
}
