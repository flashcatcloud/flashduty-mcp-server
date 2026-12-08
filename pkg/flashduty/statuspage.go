package flashduty

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	flashduty "github.com/flashcatcloud/go-flashduty"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/flashcatcloud/flashduty-mcp-server/internal/timeutil"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

const queryStatusPagesDescription = `Query status pages with components. Lists all pages or filter by IDs.`

// QueryStatusPages creates a tool to query status pages
func QueryStatusPages(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "query_status_pages",
			Description: t("TOOL_QUERY_STATUS_PAGES_DESCRIPTION", queryStatusPagesDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_QUERY_STATUS_PAGES_USER_TITLE", "Query status pages"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"page_ids": {Type: "string", Description: "Status page IDs for direct lookup." + idListFormat(`"1001,1002"`) + " If not provided, returns all pages."},
				},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			pageIdsStr, _ := OptionalParam[string](args, "page_ids")

			wanted := make(map[int64]struct{})
			if pageIdsStr != "" {
				for _, id := range parseCommaSeparatedInts(pageIdsStr) {
					wanted[int64(id)] = struct{}{}
				}
			}

			resp, _, err := client.New.StatusPages.ReadPageList(ctx)
			if err != nil {
				return ToolError(fmt.Sprintf("failed to list status pages: %v", err)), nil
			}

			// ReadPageList returns every page; honor the optional page_ids
			// filter client-side since the endpoint takes no filter param.
			pages := resp.Items
			if len(wanted) > 0 {
				filtered := pages[:0]
				for _, p := range pages {
					if _, ok := wanted[p.PageID]; ok {
						filtered = append(filtered, p)
					}
				}
				pages = filtered
			}

			return MarshalResult(map[string]any{
				"pages": pages,
				"total": len(pages),
			}), nil
		}
}

const listStatusChangesDescription = `List active incidents or maintenances on a status page. Returns non-resolved/non-completed events.`

// ListStatusChanges creates a tool to list status page changes
func ListStatusChanges(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "list_status_changes",
			Description: t("TOOL_LIST_STATUS_CHANGES_DESCRIPTION", listStatusChangesDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_LIST_STATUS_CHANGES_USER_TITLE", "List status changes"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"page_id": {Type: "number", Description: "Status page ID to query changes for."},
					"type":    {Type: "string", Description: "Type of change events to list.", Enum: []any{"incident", "maintenance"}},
				},
				Required: []string{"page_id", "type"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			pageID, err := RequiredInt(args, "page_id")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			changeType, err := RequiredParam[string](args, "type")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			if changeType != "incident" && changeType != "maintenance" {
				return ToolError("type must be 'incident' or 'maintenance'"), nil
			}

			// Lists *active* (in-progress, non-terminal) changes via
			// /status-page/change/active/list. The endpoint returns every active
			// event of the requested type in one shot — no pagination and no
			// list-level total — so the count is simply len(resp.Items).
			resp, _, err := client.New.StatusPages.ChangeActiveList(ctx, &flashduty.StatusPagesChangeActiveListRequest{
				PageID: int64(pageID),
				Type:   changeType,
			})
			if err != nil {
				return ToolError(fmt.Sprintf("failed to list status changes: %v", err)), nil
			}

			total := len(resp.Items)
			return MarshalResult(addTruncationHint(map[string]any{
				"changes": resp.Items,
				"total":   total,
			}, total, total)), nil
		}
}

const createStatusIncidentDescription = `Create an incident on a status page with affected components and status updates.`

// CreateStatusIncident creates a tool to create status page incident
func CreateStatusIncident(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "create_status_incident",
			Description: t("TOOL_CREATE_STATUS_INCIDENT_DESCRIPTION", createStatusIncidentDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_CREATE_STATUS_INCIDENT_USER_TITLE", "Create status incident"),
				ReadOnlyHint: false,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"page_id":             {Type: "number", Description: "Status page ID to create incident on."},
					"title":               {Type: "string", Description: "Incident title. Max 255 characters.", MaxLength: jsonschema.Ptr(255)},
					"description":         {Type: "string", Description: "Incident description (Markdown), also used as the first update's text. Defaults to the title."},
					"status":              {Type: "string", Description: "Initial incident status.", Enum: []any{"investigating", "identified", "monitoring", "resolved"}, Default: json.RawMessage(`"investigating"`)},
					"affected_components": {Type: "string", Description: "Affected components, each as component_id:status." + idListFormat(`"01KC3GAZ6ZJE40H55GM31RPWZE:degraded,01KC3GB1Q8W3T7XN2M4P5R6S7T:partial_outage"`) + " Valid statuses: degraded, partial_outage, full_outage; a bare component_id means partial_outage."},
					"notify_subscribers":  {Type: "boolean", Description: "Whether to notify page subscribers.", Default: json.RawMessage("false")},
				},
				Required: []string{"page_id", "title"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			pageID, err := RequiredInt(args, "page_id")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			title, err := RequiredParam[string](args, "title")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			description, _ := OptionalParam[string](args, "description")
			status, _ := OptionalParam[string](args, "status")
			affectedComponents, _ := OptionalParam[string](args, "affected_components")
			notifySubscribers, _ := OptionalParam[bool](args, "notify_subscribers")

			if status == "" {
				status = "investigating"
			}

			// The initial update mirrors the incident: same status, the
			// description, and the affected components. The event itself falls
			// back to the title when no description is given.
			update := flashduty.CreateStatusPageChangeRequestUpdatesItem{
				AtSeconds: time.Now().Unix(),
				Status:    &status,
			}
			if description != "" {
				update.Description = &description
			} else {
				description = title
			}
			update.ComponentChanges = parseAffectedComponents(affectedComponents)

			out, _, err := client.New.StatusPages.ChangeCreate(ctx, &flashduty.CreateStatusPageChangeRequest{
				PageID:            int64(pageID),
				Title:             title,
				Type:              "incident",
				Status:            status,
				Description:       description,
				Updates:           []flashduty.CreateStatusPageChangeRequestUpdatesItem{update},
				NotifySubscribers: notifySubscribers,
			})
			if err != nil {
				return ToolError(fmt.Sprintf("failed to create status incident: %v", err)), nil
			}

			return MarshalResult(out), nil
		}
}

// parseAffectedComponents parses the "id1:degraded,id2:partial_outage" syntax
// the create_status_incident tool accepts. A bare id (no ":status") defaults to
// partial_outage, matching the legacy behavior.
func parseAffectedComponents(s string) []flashduty.CreateStatusPageChangeRequestUpdatesItemComponentChangesItem {
	if s == "" {
		return nil
	}
	var changes []flashduty.CreateStatusPageChangeRequestUpdatesItemComponentChangesItem
	for _, part := range parseCommaSeparatedStrings(s) {
		kv := strings.SplitN(part, ":", 2)
		switch {
		case len(kv) == 2:
			changes = append(changes, flashduty.CreateStatusPageChangeRequestUpdatesItemComponentChangesItem{
				ComponentID: strings.TrimSpace(kv[0]),
				Status:      strings.TrimSpace(kv[1]),
			})
		case len(kv) == 1 && kv[0] != "":
			changes = append(changes, flashduty.CreateStatusPageChangeRequestUpdatesItemComponentChangesItem{
				ComponentID: strings.TrimSpace(kv[0]),
				Status:      "partial_outage",
			})
		}
	}
	return changes
}

const createChangeTimelineDescription = `Add a timeline update to a status page incident or maintenance. Update status and affected components.`

// CreateChangeTimeline creates a tool to add timeline entry to status change
func CreateChangeTimeline(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "create_change_timeline",
			Description: t("TOOL_CREATE_CHANGE_TIMELINE_DESCRIPTION", createChangeTimelineDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_CREATE_CHANGE_TIMELINE_USER_TITLE", "Create change timeline"),
				ReadOnlyHint: false,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"page_id":           {Type: "number", Description: "Status page ID."},
					"change_id":         {Type: "number", Description: "Change event ID (incident or maintenance) to update."},
					"description":       {Type: "string", Description: "Update description (Markdown)."},
					"at_seconds":        {Type: "string", Description: "Update time. Accepts: relative duration like \"5m\" (interpreted as now minus duration); absolute date \"2026-04-01\"; datetime \"2026-04-01 10:00:00\"; Unix seconds \"1712000000\" or milliseconds as digits; or \"now\". Defaults to current time when omitted."},
					"status":            {Type: "string", Description: "New status. For incidents: investigating, identified, monitoring, resolved. For maintenances: scheduled, ongoing, completed."},
					"component_changes": {Type: "string", Description: "JSON array of component status changes. Format: [{\"component_id\":\"xxx\",\"status\":\"degraded\"}]. Valid statuses: operational, degraded, partial_outage, full_outage."},
				},
				Required: []string{"page_id", "change_id", "description"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			pageID, err := RequiredInt(args, "page_id")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			changeID, err := RequiredInt(args, "change_id")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			description, err := RequiredParam[string](args, "description")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			status, _ := OptionalParam[string](args, "status")
			componentChanges, _ := OptionalParam[string](args, "component_changes")

			atSeconds, err := timeutil.ParseAny(args["at_seconds"])
			if err != nil {
				return ToolError(fmt.Sprintf("invalid at_seconds: %v", err)), nil
			}

			req := &flashduty.CreateStatusPageChangeTimelineRequest{
				PageID:      int64(pageID),
				ChangeID:    int64(changeID),
				Description: description,
				AtSeconds:   atSeconds,
				Status:      status,
			}

			if componentChanges != "" {
				if err := json.Unmarshal([]byte(componentChanges), &req.ComponentChanges); err != nil {
					return ToolError(fmt.Sprintf("component_changes must be a valid JSON array: %v", err)), nil
				}
			}

			if _, _, err := client.New.StatusPages.ChangeTimelineCreate(ctx, req); err != nil {
				return ToolError(fmt.Sprintf("failed to create timeline: %v", err)), nil
			}

			return MarshalResult(map[string]string{
				"status":  "success",
				"message": "Timeline entry created",
			}), nil
		}
}
