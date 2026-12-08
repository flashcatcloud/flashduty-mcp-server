package flashduty

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	flashduty "github.com/flashcatcloud/go-flashduty"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/flashcatcloud/flashduty-mcp-server/internal/timeutil"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

const defaultQueryLimit = 20

// listByIDsBatch is the per-call cap of /incident/list-by-ids.
const listByIDsBatch = 100

// listIncidentsByIDs looks up any number of incident IDs in batches of
// listByIDsBatch and returns them newest first, the order one call returns.
// IDs are deduplicated first so a repeated ID is returned once, as in a
// single call.
func listIncidentsByIDs(ctx context.Context, client *flashduty.Client, ids []string) ([]flashduty.IncidentInfo, error) {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	items := make([]flashduty.IncidentInfo, 0, len(ids))
	for batch := range slices.Chunk(ids, listByIDsBatch) {
		out, _, err := client.Incidents.ListByIDs(ctx, &flashduty.ListIncidentsByIDsRequest{IncidentIDs: batch})
		if err != nil {
			return nil, err
		}
		items = append(items, out.Items...)
	}
	slices.SortStableFunc(items, func(a, b flashduty.IncidentInfo) int { return cmp.Compare(b.StartTime, a.StartTime) })
	return items, nil
}

const queryIncidentsDescription = `Query incidents by IDs, short ids (nums), time range, status, severity, channel, or free-text query. Returns the incident list with alert_cnt (alerts in the incident) and active_alert_cnt (alerts still firing) per incident; for the actual alert objects of one or more incidents, call query_incident_alerts(incident_ids=...).`

// incidentSinceDescription extends the shared SinceDescription with
// query_incidents' optional-window behavior: omit BOTH bounds to query
// "current" / open incidents and the tool defaults to the last 30 days.
// (query_changes keeps the shared wording, where the window is mandatory.)
// Composed from the shared constant so the date-format guidance can't drift.
const incidentSinceDescription = SinceDescription +
	" You may omit BOTH since and until to query current/open incidents; the tool then defaults to the last 30 days."

// QueryIncidents creates a tool to query incidents with enriched data
func QueryIncidents(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "query_incidents",
			Description: t("TOOL_QUERY_INCIDENTS_DESCRIPTION", queryIncidentsDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_QUERY_INCIDENTS_USER_TITLE", "Query incidents"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"incident_ids": {Type: "string", Description: "Incident IDs for direct lookup." + idListFormat(`"6b11e2f0a1b2c3d4e5f60718,6b10e2f0a1b2c3d4e5f60719"`) + " If provided, other filters are ignored."},
					"progress":     {Type: "string", Description: "Filter by status. Valid values: Triggered, Processing, Closed. Comma-separated for multiple.", Enum: []any{"Triggered", "Processing", "Closed", "Triggered,Processing", "Processing,Closed", "Triggered,Closed", "Triggered,Processing,Closed"}},
					"severity":     {Type: "string", Description: "Filter by severity level. Valid values: Info, Warning, Critical.", Enum: []any{"Info", "Warning", "Critical"}},
					"channel_ids":  {Type: "string", Description: "Collaboration space IDs to filter by." + idListFormat(`"1001,1002"`)},
					"since":        {Types: timeArgTypes, Description: incidentSinceDescription},
					"until":        {Types: timeArgTypes, Description: UntilDescription},
					"query":        {Type: "string", Description: "Free-text search across title, labels, and content (Doris full-text). A 24-char hex string is resolved as an incident ID; a 6-char string is resolved as an incident num. Prefer this over picking exact filter values when the user gives a fuzzy keyword.", MaxLength: jsonschema.Ptr(200)},
					"nums":         {Type: "string", Description: "Short incident ids (num — the 6-char id shown in the UI)." + idListFormat(`"311510,311511"`) + " Matched within the since/until window; the backend caps the list span at ~30 days, so incidents older than that must be looked up by their full incident_id."},
					"limit":        limitSchema(LimitDescription),
					"page":         pageSchema(PageDescription),
				},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			incidentIdsStr, _ := OptionalParam[string](args, "incident_ids")
			progress, _ := OptionalParam[string](args, "progress")
			severity, _ := OptionalParam[string](args, "severity")
			channelIdsStr, _ := OptionalParam[string](args, "channel_ids")
			query, _ := OptionalParam[string](args, "query")
			nums, _ := OptionalParam[string](args, "nums")
			limit, page := optionalPaging(args, defaultQueryLimit)

			startTime, err := timeutil.ParseAny(args["since"])
			if err != nil {
				return ToolError(fmt.Sprintf("invalid since: %v", err)), nil
			}
			endTime, err := parseUntilArg(args["until"])
			if err != nil {
				return ToolError(fmt.Sprintf("invalid until: %v", err)), nil
			}

			// "current open incidents" with no window is the common ask, so when
			// BOTH bounds are omitted default to the last 30 days (under the
			// 31-day backend cap) instead of rejecting the call. A bare `until`
			// is fine (it documents a "now" default, already applied by
			// parseUntilArg); a bare `since` is still a real mistake worth an
			// error. parseUntilArg has collapsed a missing `until` into "now", so
			// detect omission from the raw args, not the parsed values.
			sinceProvided := argProvided(args["since"])
			untilProvided := argProvided(args["until"])
			if !sinceProvided {
				if untilProvided {
					return ToolError("`since` is required when `until` is set; omit both to default to the last 30 days, or pass a relative duration like \"30d\""), nil
				}
				endTime = time.Now().Unix()
				startTime = endTime - int64(DefaultIncidentWindow/time.Second)
			}

			// Direct ID lookup uses /incident/list-by-ids (ListByIDs), which does
			// not require a time window. Per the tool contract, when incident_ids
			// is provided every other filter is ignored.
			if incidentIdsStr != "" {
				incidentIDs := parseCommaSeparatedStrings(incidentIdsStr)
				if len(incidentIDs) == 0 {
					return ToolError("incident_ids must contain at least one valid ID when specified"), nil
				}
				items, err := listIncidentsByIDs(ctx, client.New, incidentIDs)
				if err != nil {
					return ToolError(fmt.Sprintf("Unable to retrieve incidents: %v", err)), nil
				}
				return MarshalResult(map[string]any{
					"incidents": items,
					"total":     len(items),
				}), nil
			}

			// IncludeAlerts is intentionally not exposed: per-incident alert
			// payloads multiply across rows and routinely dominate the context
			// window. Callers that want alert details for specific incidents
			// should call query_incident_alerts(incident_ids=...) instead, which
			// accepts a comma-separated list and keeps the two concerns cleanly
			// separated. The alert_cnt count on each incident is enough to gauge
			// volume from this tool.
			req := &flashduty.ListIncidentsRequest{
				Progress:         progress,
				IncidentSeverity: severity,
				StartTime:        startTime,
				EndTime:          endTime,
				Query:            query,
			}
			req.Limit = limit
			// page 1 is the default; only send `p` when advancing so the
			// wire payload stays unchanged for callers that don't paginate.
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

			if nums != "" {
				req.Nums = parseCommaSeparatedStrings(nums)
			}

			if err := validateTimeWindow(startTime, endTime); err != nil {
				return ToolError(err.Error()), nil
			}

			out, _, err := client.New.Incidents.List(ctx, req)
			if err != nil {
				return ToolError(fmt.Sprintf("Unable to retrieve incidents: %v", err)), nil
			}

			total := int(out.Total)
			return MarshalResult(addPageHint(map[string]any{
				"incidents": out.Items,
				"total":     total,
			}, len(out.Items), total, page, limit)), nil
		}
}

const queryIncidentTimelineDescription = `Query timeline events for incidents. Returns events like created, assigned, acknowledged, resolved, notifications. Each event includes created_at (RFC3339) and creator_id (the actor's numeric ID, 0 = system); resolve creator_id to a display name with query_members when you need the actor's name.`

// QueryIncidentTimeline creates a tool to query incident timeline
func QueryIncidentTimeline(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "query_incident_timeline",
			Description: t("TOOL_QUERY_INCIDENT_TIMELINE_DESCRIPTION", queryIncidentTimelineDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_QUERY_INCIDENT_TIMELINE_USER_TITLE", "Query incident timeline"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"incident_ids": {Type: "string", Description: "Incident IDs to query timeline for." + idListFormat(`"6b11e2f0a1b2c3d4e5f60718,6b10e2f0a1b2c3d4e5f60719"`) + " Event types: i_new (created), i_assign (assigned), i_ack (acknowledged), i_rslv (resolved), i_notify (notification), i_comm (comment), i_r_* (field updates)."},
				},
				Required: []string{"incident_ids"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			incidentIdsStr, err := RequiredParam[string](args, "incident_ids")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			incidentIDs := parseCommaSeparatedStrings(incidentIdsStr)
			if len(incidentIDs) == 0 {
				return ToolError("incident_ids must contain at least one valid ID"), nil
			}

			// go-flashduty's Incidents.Feed returns one incident's timeline per
			// call, so fan out across the requested IDs. Match the legacy
			// asc/limit defaults the old SDK used for timeline fetches.
			response := make([]map[string]any, 0, len(incidentIDs))
			for _, id := range incidentIDs {
				feedReq := &flashduty.ListIncidentFeedRequest{IncidentID: id, Asc: true}
				feedReq.Limit = 100
				out, _, err := client.New.Incidents.Feed(ctx, feedReq)
				if err != nil {
					return ToolError(fmt.Sprintf("Unable to retrieve timeline for %s: %v", id, err)), nil
				}
				response = append(response, map[string]any{
					"incident_id": id,
					"timeline":    out.Items,
					"total":       len(out.Items),
				})
			}

			return MarshalResult(map[string]any{
				"results": response,
			}), nil
		}
}

const queryIncidentAlertsDescription = `Query alerts for incidents. Returns alerts with title, severity, status, and labels.`

// QueryIncidentAlerts creates a tool to query incident alerts
func QueryIncidentAlerts(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "query_incident_alerts",
			Description: t("TOOL_QUERY_INCIDENT_ALERTS_DESCRIPTION", queryIncidentAlertsDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_QUERY_INCIDENT_ALERTS_USER_TITLE", "Query incident alerts"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"incident_ids": {Type: "string", Description: "Incident IDs to query alerts for." + idListFormat(`"6b11e2f0a1b2c3d4e5f60718,6b10e2f0a1b2c3d4e5f60719"`)},
					"limit":        limitSchema("Maximum alerts per incident per page. Default 20, max 100. When an incident has more alerts than returned, its entry carries `truncated:true` and a `hint`."),
					"page":         pageSchema("1-based page number, applied to every requested incident. Default 1. When an incident's entry is `truncated`, request `page:2` (then 3, …) to fetch its remaining alerts."),
				},
				Required: []string{"incident_ids"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			incidentIdsStr, err := RequiredParam[string](args, "incident_ids")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			incidentIDs := parseCommaSeparatedStrings(incidentIdsStr)
			if len(incidentIDs) == 0 {
				return ToolError("incident_ids must contain at least one valid ID"), nil
			}

			limit, page := optionalPaging(args, defaultQueryLimit)

			// go-flashduty's Incidents.AlertList returns one incident's alerts
			// per call, so fan out across the requested IDs. The page applies
			// uniformly to each incident's alert list.
			response := make([]map[string]any, 0, len(incidentIDs))
			for _, id := range incidentIDs {
				alertReq := &flashduty.ListIncidentAlertsRequest{IncidentID: id}
				alertReq.Limit = limit
				if page > 1 {
					alertReq.Page = page
				}
				out, _, err := client.New.Incidents.AlertList(ctx, alertReq)
				if err != nil {
					return ToolError(fmt.Sprintf("Unable to retrieve alerts for %s: %v", id, err)), nil
				}
				total := int(out.Total)
				response = append(response, addPageHint(map[string]any{
					"incident_id": id,
					"alerts":      out.Items,
					"total":       total,
				}, len(out.Items), total, page, limit))
			}

			return MarshalResult(map[string]any{
				"results": response,
			}), nil
		}
}

const createIncidentDescription = `Create a new incident with title and severity. Optionally assign to channel or responders.`

// CreateIncident creates a tool to create a new incident
func CreateIncident(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "create_incident",
			Description: t("TOOL_CREATE_INCIDENT_DESCRIPTION", createIncidentDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_CREATE_INCIDENT_USER_TITLE", "Create incident"),
				ReadOnlyHint: false,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"title":       {Type: "string", Description: "Incident title. Length: 3-200 characters.", MinLength: jsonschema.Ptr(3), MaxLength: jsonschema.Ptr(200)},
					"severity":    {Type: "string", Description: "Incident severity level.", Enum: []any{"Info", "Warning", "Critical"}},
					"channel":     {Type: "number", Description: "Collaboration space (channel) ID to associate the incident with."},
					"description": {Type: "string", Description: "Incident description. Max 6144 characters.", MaxLength: jsonschema.Ptr(6144)},
					"assign":      {Type: "string", Description: "Person IDs to assign as responders." + idListFormat(`"101,102"`) + " Use query_members to find IDs."},
				},
				Required: []string{"title", "severity"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			title, err := RequiredParam[string](args, "title")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			severity, err := RequiredParam[string](args, "severity")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			channelID, _ := OptionalInt(args, "channel")
			description, _ := OptionalParam[string](args, "description")
			assign, _ := OptionalParam[string](args, "assign")

			req := &flashduty.CreateIncidentRequest{
				Title:            title,
				IncidentSeverity: severity,
				ChannelID:        int64(channelID),
				Description:      description,
			}

			if assign != "" {
				personIDs := parseCommaSeparatedInts(assign)
				req.AssignedTo.PersonIDs = make([]int64, len(personIDs))
				for i, id := range personIDs {
					req.AssignedTo.PersonIDs[i] = int64(id)
				}
			}

			out, _, err := client.New.Incidents.Create(ctx, req)
			if err != nil {
				return ToolError(fmt.Sprintf("Unable to create incident: %v", err)), nil
			}

			return MarshalResult(out), nil
		}
}

const updateIncidentDescription = `Update incident built-in fields (title, description, severity, impact, root_cause, resolution) and/or custom fields. Only provided fields are updated. Built-in fields are sent in a single round-trip.`

// UpdateIncident creates a tool to update an incident
func UpdateIncident(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "update_incident",
			Description: t("TOOL_UPDATE_INCIDENT_DESCRIPTION", updateIncidentDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_UPDATE_INCIDENT_USER_TITLE", "Update incident"),
				ReadOnlyHint: false,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"incident_id":   {Type: "string", Description: "The incident ID to update."},
					"title":         {Type: "string", Description: "New incident title. Length: 3-200 characters.", MinLength: jsonschema.Ptr(3), MaxLength: jsonschema.Ptr(200)},
					"description":   {Type: "string", Description: "New incident description. Length: 3-6144 characters.", MinLength: jsonschema.Ptr(3), MaxLength: jsonschema.Ptr(6144)},
					"severity":      {Type: "string", Description: "New severity level.", Enum: []any{"Info", "Warning", "Critical"}},
					"impact":        {Type: "string", Description: "Business/user impact statement. Length: 3-6144 characters.", MinLength: jsonschema.Ptr(3), MaxLength: jsonschema.Ptr(6144)},
					"root_cause":    {Type: "string", Description: "Root cause of the incident. Length: 3-6144 characters.", MinLength: jsonschema.Ptr(3), MaxLength: jsonschema.Ptr(6144)},
					"resolution":    {Type: "string", Description: "How the incident was resolved. Length: 3-6144 characters.", MinLength: jsonschema.Ptr(3), MaxLength: jsonschema.Ptr(6144)},
					"custom_fields": {Type: "string", Description: "JSON object of custom field updates. Format: {\"field_name\": \"value\"}. Field names must match ^[a-z][a-z0-9_]*$. Use query_fields to discover available fields."},
				},
				Required: []string{"incident_id"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			incidentID, err := RequiredParam[string](args, "incident_id")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			title, _ := OptionalParam[string](args, "title")
			description, _ := OptionalParam[string](args, "description")
			severity, _ := OptionalParam[string](args, "severity")
			impact, _ := OptionalParam[string](args, "impact")
			rootCause, _ := OptionalParam[string](args, "root_cause")
			resolution, _ := OptionalParam[string](args, "resolution")
			customFieldsStr, _ := OptionalParam[string](args, "custom_fields")

			// Parse custom fields JSON up front so a bad payload fails before any
			// write hits the backend.
			var customFields map[string]any
			if customFieldsStr != "" {
				customFieldsStr = strings.TrimSpace(customFieldsStr)
				if customFieldsStr == "" {
					return ToolError("custom_fields must be a valid JSON object, not empty"), nil
				}
				if err := json.Unmarshal([]byte(customFieldsStr), &customFields); err != nil {
					return ToolError(fmt.Sprintf("custom_fields must be a valid JSON object: %v", err)), nil
				}
				if len(customFields) == 0 {
					return ToolError("custom_fields must contain at least one field"), nil
				}
				// Validate field names locally so users get fast, clear errors before round-tripping to the API.
				for fieldName := range customFields {
					if fieldName == "" {
						return ToolError("custom_fields contains an empty field name"), nil
					}
					for _, c := range fieldName {
						isValid := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
						if !isValid {
							return ToolError(fmt.Sprintf("custom field name '%s' contains invalid characters (only alphanumeric and underscore allowed)", fieldName)), nil
						}
					}
				}
			}

			updatedFields := make([]string, 0)

			// Built-in fields go through one /incident/reset call. The backend
			// ignores empty strings, so only set the fields the caller provided
			// and record their canonical names for the response.
			resetReq := &flashduty.UpdateIncidentFieldsRequest{IncidentID: incidentID}
			if title != "" {
				resetReq.Title = title
				updatedFields = append(updatedFields, "title")
			}
			if description != "" {
				resetReq.Description = description
				updatedFields = append(updatedFields, "description")
			}
			if severity != "" {
				resetReq.IncidentSeverity = severity
				updatedFields = append(updatedFields, "severity")
			}
			if impact != "" {
				resetReq.Impact = impact
				updatedFields = append(updatedFields, "impact")
			}
			if rootCause != "" {
				resetReq.RootCause = rootCause
				updatedFields = append(updatedFields, "root_cause")
			}
			if resolution != "" {
				resetReq.Resolution = resolution
				updatedFields = append(updatedFields, "resolution")
			}

			if len(updatedFields) > 0 {
				if _, err := client.New.Incidents.Reset(ctx, resetReq); err != nil {
					return ToolError(fmt.Sprintf("Unable to update incident: %v", err)), nil
				}
			}

			// Custom fields are one /incident/field/reset call each. The backend
			// accepts an arbitrary JSON value for field_value, sent as the raw
			// value the API expects.
			for name, value := range customFields {
				if _, err := client.New.Incidents.FieldReset(ctx, &flashduty.ResetIncidentFieldRequest{
					IncidentID: incidentID,
					FieldName:  name,
					FieldValue: value,
				}); err != nil {
					return ToolError(fmt.Sprintf("Unable to update custom fields: %v", err)), nil
				}
				updatedFields = append(updatedFields, name)
			}

			if len(updatedFields) == 0 {
				return ToolError("no fields specified to update"), nil
			}

			return MarshalResult(map[string]any{
				"status":         "success",
				"message":        "Incident updated successfully",
				"updated_fields": updatedFields,
			}), nil
		}
}

const ackIncidentDescription = `Acknowledge incidents. Moves status from Triggered to Processing.`

// AckIncident creates a tool to acknowledge incidents
func AckIncident(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "ack_incident",
			Description: t("TOOL_ACK_INCIDENT_DESCRIPTION", ackIncidentDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_ACK_INCIDENT_USER_TITLE", "Acknowledge incident"),
				ReadOnlyHint: false,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"incident_ids": {Type: "string", Description: "Incident IDs to acknowledge." + idListFormat(`"6b11e2f0a1b2c3d4e5f60718,6b10e2f0a1b2c3d4e5f60719"`) + " Records acknowledging user in timeline."},
				},
				Required: []string{"incident_ids"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			incidentIdsStr, err := RequiredParam[string](args, "incident_ids")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			incidentIDs := parseCommaSeparatedStrings(incidentIdsStr)
			if len(incidentIDs) == 0 {
				return ToolError("incident_ids must contain at least one valid ID"), nil
			}

			if _, err := client.New.Incidents.Ack(ctx, &flashduty.AckIncidentRequest{IncidentIDs: incidentIDs}); err != nil {
				return ToolError(fmt.Sprintf("Unable to acknowledge incidents: %v", err)), nil
			}

			return MarshalResult(map[string]string{
				"status":  "success",
				"message": fmt.Sprintf("%d incident(s) acknowledged", len(incidentIDs)),
			}), nil
		}
}

const closeIncidentDescription = `Close (resolve) incidents. Moves status to Closed.`

// CloseIncident creates a tool to close incidents
func CloseIncident(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "close_incident",
			Description: t("TOOL_CLOSE_INCIDENT_DESCRIPTION", closeIncidentDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_CLOSE_INCIDENT_USER_TITLE", "Close incident"),
				ReadOnlyHint: false,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"incident_ids": {Type: "string", Description: "Incident IDs to close/resolve." + idListFormat(`"6b11e2f0a1b2c3d4e5f60718,6b10e2f0a1b2c3d4e5f60719"`) + " Records closing user in timeline."},
				},
				Required: []string{"incident_ids"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			incidentIdsStr, err := RequiredParam[string](args, "incident_ids")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			incidentIDs := parseCommaSeparatedStrings(incidentIdsStr)
			if len(incidentIDs) == 0 {
				return ToolError("incident_ids must contain at least one valid ID"), nil
			}

			if _, err := client.New.Incidents.Resolve(ctx, &flashduty.ResolveIncidentRequest{IncidentIDs: incidentIDs}); err != nil {
				return ToolError(fmt.Sprintf("Unable to close incidents: %v", err)), nil
			}

			return MarshalResult(map[string]string{
				"status":  "success",
				"message": fmt.Sprintf("%d incident(s) closed", len(incidentIDs)),
			}), nil
		}
}

const listSimilarIncidentsDescription = `Find similar historical incidents. Useful for reviewing past resolutions and identifying recurring issues.`

// ListSimilarIncidents creates a tool to find similar incidents
func ListSimilarIncidents(getClient GetFlashdutyClientFn, t translations.TranslationHelperFunc) (*mcp.Tool, toolsets.HandlerFunc) {
	return &mcp.Tool{
			Name:        "list_similar_incidents",
			Description: t("TOOL_LIST_SIMILAR_INCIDENTS_DESCRIPTION", listSimilarIncidentsDescription),
			Annotations: &mcp.ToolAnnotations{
				Title:        t("TOOL_LIST_SIMILAR_INCIDENTS_USER_TITLE", "List similar incidents"),
				ReadOnlyHint: true,
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"incident_id": {Type: "string", Description: "Reference incident ID to find similar historical incidents for."},
					"limit":       limitSchema("Maximum number of similar incidents to return."),
				},
				Required: []string{"incident_id"},
			},
		}, func(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
			ctx, client, err := getClient(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get Flashduty client: %w", err)
			}

			incidentID, err := RequiredParam[string](args, "incident_id")
			if err != nil {
				return ToolError(err.Error()), nil
			}

			limit, _ := OptionalInt(args, "limit")
			if limit <= 0 {
				limit = defaultQueryLimit
			}

			out, _, err := client.New.Incidents.PastList(ctx, &flashduty.ListPastIncidentsRequest{
				IncidentID: incidentID,
				Limit:      flashduty.Int64(int64(limit)),
			})
			if err != nil {
				return ToolError(fmt.Sprintf("Unable to find similar incidents: %v", err)), nil
			}

			// PastList returns the full similar set without a separate total, so
			// the count is the slice length.
			total := len(out.Items)
			return MarshalResult(addTruncationHint(map[string]any{
				"incidents": out.Items,
				"total":     total,
			}, total, total)), nil
		}
}
