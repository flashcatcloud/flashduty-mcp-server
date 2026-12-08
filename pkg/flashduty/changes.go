package flashduty

import (
	"context"
	"fmt"
	"time"

	flashduty "github.com/flashcatcloud/go-flashduty"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/flashcatcloud/flashduty-mcp-server/internal/timeutil"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

const queryChangesDescription = `Query change records (deployments, configurations). Useful for correlating changes with incidents.`

// QueryChanges creates a tool to query change records
func QueryChanges(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "query_changes",
			Description: t("TOOL_QUERY_CHANGES_DESCRIPTION", queryChangesDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_QUERY_CHANGES_USER_TITLE", "Query changes"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"change_ids":  {Type: "string", Description: "Change IDs for direct lookup." + idListFormat(`"6b11e2f0a1b2c3d4e5f60718,6b10e2f0a1b2c3d4e5f60719"`)},
					"channel_ids": {Type: "string", Description: "Collaboration space IDs to filter by." + idListFormat(`"1001,1002"`)},
					"since":       {Types: timeArgTypes, Description: SinceDescription},
					"until":       {Types: timeArgTypes, Description: UntilDescription},
					"type":        {Type: "string", Description: "Filter by change type."},
					"limit":       limitSchema(LimitDescription),
					"page":        pageSchema(PageDescription),
				},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			changeIdsStr, _ := OptionalParam[string](args, "change_ids")
			channelIdsStr, _ := OptionalParam[string](args, "channel_ids")
			changeType, _ := OptionalParam[string](args, "type")
			limit, page := optionalPaging(args, defaultQueryLimit)

			startTime, err := timeutil.ParseAny(args["since"])
			if err != nil {
				return ToolError(fmt.Sprintf("invalid since: %v", err)), nil
			}
			endTime, err := timeutil.ParseAny(args["until"])
			if err != nil {
				return ToolError(fmt.Sprintf("invalid until: %v", err)), nil
			}
			// Honor the "defaults to last hour" contract advertised in the old
			// description: backend rejects 0/0, so we have to apply it ourselves.
			if endTime == 0 {
				endTime = time.Now().Unix()
			}
			if startTime == 0 {
				startTime = endTime - 3600
			}
			if err := validateTimeWindow(startTime, endTime); err != nil {
				return ToolError(err.Error()), nil
			}

			req := &flashduty.ListChangeRequest{
				StartTime: startTime,
				EndTime:   endTime,
				Query:     changeType,
			}
			req.Limit = limit
			if page > 1 {
				req.Page = page
			}

			if channelIdsStr != "" {
				channelIDs := parseCommaSeparatedInts(channelIdsStr)
				if len(channelIDs) == 0 {
					return ToolError("channel_ids must contain at least one valid ID when specified"), nil
				}
				req.ChannelIDs = make([]int64, len(channelIDs))
				for i, id := range channelIDs {
					req.ChannelIDs[i] = int64(id)
				}
			}

			resp, _, err := client.New.Changes.List(ctx, req)
			if err != nil {
				return ToolError(fmt.Sprintf("Unable to retrieve changes: %v", err)), nil
			}

			changes := resp.Items
			// /change/list has no server-side change_ids filter; honor the
			// direct-lookup param by filtering the fetched page client-side.
			// This is a best-effort single-page lookup — paging doesn't map onto
			// it, so report the found count as the total and skip the page hint.
			// (Feeding the filtered count with the window's unfiltered total into
			// addPageHint would mislead: "Showing 0 of 5000, request page:2",
			// inviting the agent to page the whole window chasing a few IDs.)
			if changeIdsStr != "" {
				wanted := make(map[string]struct{})
				for _, id := range parseCommaSeparatedStrings(changeIdsStr) {
					wanted[id] = struct{}{}
				}
				filtered := changes[:0]
				for _, ch := range changes {
					if _, ok := wanted[ch.ChangeID]; ok {
						filtered = append(filtered, ch)
					}
				}
				return MarshalResult(map[string]any{
					"changes": filtered,
					"total":   len(filtered),
				}), nil
			}

			return MarshalResult(addPageHint(map[string]any{
				"changes": changes,
				"total":   resp.Total,
			}, len(changes), int(resp.Total), page, limit)), nil
		}
}
