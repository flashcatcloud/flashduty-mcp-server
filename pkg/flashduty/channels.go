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

const queryChannelsDescription = `Query channels by IDs or name. Returns channel info with team details.`

// QueryChannels creates a tool to query channels
func QueryChannels(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "query_channels",
			Description: t("TOOL_QUERY_CHANNELS_DESCRIPTION", queryChannelsDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_QUERY_CHANNELS_USER_TITLE", "Query channels"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"channel_ids": {Type: "string", Description: "Channel IDs for direct lookup, at most 1000." + idListFormat(`"1001,1002"`)},
					"name":        {Type: "string", Description: "Search by channel name (case-insensitive substring match)."},
					"limit":       limitSchema(LimitDescription),
					"page":        pageSchema(PageDescription),
				},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			channelIdsStr, _ := OptionalParam[string](args, "channel_ids")
			name, _ := OptionalParam[string](args, "name")
			limit, page := optionalPaging(args, defaultQueryLimit)

			// Map name to the free-text Query (substring match against
			// name/description) rather than ChannelName, which is exact-match.
			// channel_ids is a filter on the same paginated /channel/list
			// endpoint (not a dedicated by-ID lookup), so limit/page apply to it
			// too — a >limit channel_ids lookup pages like any other listing.
			req := &flashduty.ListChannelsRequest{
				Query: name,
			}
			req.Limit = limit
			if page > 1 {
				req.Page = page
			}

			// Parse channel IDs if provided
			if channelIdsStr != "" {
				channelIDs := parseCommaSeparatedInts(channelIdsStr)
				if len(channelIDs) == 0 {
					return ToolError("channel_ids must contain at least one valid ID when specified"), nil
				}

				int64IDs := make([]int64, len(channelIDs))
				for i, id := range channelIDs {
					int64IDs[i] = int64(id)
				}
				req.ChannelIDs = int64IDs
			}

			out, _, err := client.New.Channels.ChannelList(ctx, req)
			if err != nil {
				return ToolError(fmt.Sprintf("Unable to retrieve channels: %v", err)), nil
			}

			total := int(out.Total)
			return MarshalResult(addPageHint(map[string]any{
				"channels": out.Items,
				"total":    total,
			}, len(out.Items), total, page, limit)), nil
		}
}

const queryEscalationRulesDescription = `Query escalation rules for a channel. Returns complete rules with notification layers, targets (persons/teams/schedules), webhooks, time filters and alert filters.`

// QueryEscalationRules creates a tool to query escalation rules
func QueryEscalationRules(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "query_escalation_rules",
			Description: t("TOOL_QUERY_ESCALATION_RULES_DESCRIPTION", queryEscalationRulesDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_QUERY_ESCALATION_RULES_USER_TITLE", "Query escalation rules"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"channel_id": {Type: "number", Description: "Channel ID to query escalation rules for."},
				},
				Required: []string{"channel_id"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			channelID, err := RequiredInt(args, "channel_id")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			out, _, err := client.New.Channels.ChannelEscalateRuleList(ctx, &flashduty.ChannelScopedListRequest{
				ChannelID: int64(channelID),
			})
			if err != nil {
				return ToolError(fmt.Sprintf("Unable to query escalation rules: %v", err)), nil
			}

			// go-flashduty returns the full rule set without a separate total.
			total := len(out.Items)
			return MarshalResult(addTruncationHint(map[string]any{
				"rules": out.Items,
				"total": total,
			}, total, total)), nil
		}
}
