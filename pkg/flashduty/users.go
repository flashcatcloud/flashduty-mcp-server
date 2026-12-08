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

const queryMembersDescription = `Query members (users) by IDs, name, or email. Returns member info with team memberships.`

// QueryMembers creates a tool to query members
func QueryMembers(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "query_members",
			Description: t("TOOL_QUERY_MEMBERS_DESCRIPTION", queryMembersDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_QUERY_MEMBERS_USER_TITLE", "Query members"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"person_ids": {Type: "string", Description: "Person IDs for direct lookup." + idListFormat(`"101,102"`)},
					"name":       {Type: "string", Description: "Search by member name (fuzzy match)."},
					"email":      {Type: "string", Description: "Search by email address."},
					"limit":      limitSchema(LimitDescription),
					"page":       pageSchema(PageDescription),
				},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			personIdsStr, _ := OptionalParam[string](args, "person_ids")
			name, _ := OptionalParam[string](args, "name")
			email, _ := OptionalParam[string](args, "email")
			limit, page := optionalPaging(args, defaultQueryLimit)

			// Direct ID lookup uses /member/infos (PersonInfos), which returns
			// profiles without a separate total.
			if personIdsStr != "" {
				ids := parseCommaSeparatedInts(personIdsStr)
				personIDs := make([]uint64, 0, len(ids))
				for _, id := range ids {
					if id < 0 {
						continue
					}
					personIDs = append(personIDs, uint64(id))
				}
				if len(personIDs) == 0 {
					return ToolError("person_ids must contain at least one valid ID when specified"), nil
				}
				out, _, err := client.New.Members.PersonInfos(ctx, &flashduty.PersonInfosRequest{PersonIDs: personIDs})
				if err != nil {
					return ToolError(fmt.Sprintf("Unable to retrieve members: %v", err)), nil
				}
				count := len(out.Items)
				return MarshalResult(addTruncationHint(map[string]any{
					"members": out.Items,
					"total":   count,
				}, count, count)), nil
			}

			// Name/email search uses /member/list. go-flashduty exposes a single
			// free-text Query (no dedicated email field), so fold name/email into
			// it, preferring name when both are supplied.
			query := name
			if query == "" {
				query = email
			}
			memberReq := &flashduty.MemberListRequest{Query: query}
			memberReq.Limit = limit
			if page > 1 {
				memberReq.Page = page
			}
			out, _, err := client.New.Members.MemberList(ctx, memberReq)
			if err != nil {
				return ToolError(fmt.Sprintf("Unable to retrieve members: %v", err)), nil
			}

			total := int(out.Total)
			return MarshalResult(addPageHint(map[string]any{
				"members": out.Items,
				"total":   total,
			}, len(out.Items), total, page, limit)), nil
		}
}

const queryTeamsDescription = `Query teams by IDs or name. Returns team info with member details.`

// QueryTeams creates a tool to query teams
func QueryTeams(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "query_teams",
			Description: t("TOOL_QUERY_TEAMS_DESCRIPTION", queryTeamsDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_QUERY_TEAMS_USER_TITLE", "Query teams"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"team_ids": {Type: "string", Description: "Team IDs for direct lookup." + idListFormat(`"1001,1002"`)},
					"name":     {Type: "string", Description: "Search by team name."},
					"limit":    limitSchema(LimitDescription),
					"page":     pageSchema(PageDescription),
				},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			teamIdsStr, _ := OptionalParam[string](args, "team_ids")
			name, _ := OptionalParam[string](args, "name")
			limit, page := optionalPaging(args, defaultQueryLimit)

			// Direct ID lookup uses /team/infos (ReadInfos) and preserves the
			// historical `items`-only response shape.
			if teamIdsStr != "" {
				ids := parseCommaSeparatedInts(teamIdsStr)
				teamIDs := make([]uint64, 0, len(ids))
				for _, id := range ids {
					if id < 0 {
						continue
					}
					teamIDs = append(teamIDs, uint64(id))
				}
				if len(teamIDs) == 0 {
					return ToolError("team_ids must contain at least one valid ID when specified"), nil
				}
				out, _, err := client.New.Teams.ReadInfos(ctx, &flashduty.TeamInfosRequest{TeamIDs: teamIDs})
				if err != nil {
					return ToolError(fmt.Sprintf("Unable to retrieve teams: %v", err)), nil
				}
				return MarshalResult(map[string]any{
					"items": out.Items,
				}), nil
			}

			teamReq := &flashduty.TeamListRequest{Query: name}
			teamReq.Limit = limit
			if page > 1 {
				teamReq.Page = page
			}
			out, _, err := client.New.Teams.ReadList(ctx, teamReq)
			if err != nil {
				return ToolError(fmt.Sprintf("Unable to retrieve teams: %v", err)), nil
			}

			total := int(out.Total)
			return MarshalResult(addPageHint(map[string]any{
				"teams": out.Items,
				"total": total,
			}, len(out.Items), total, page, limit)), nil
		}
}
