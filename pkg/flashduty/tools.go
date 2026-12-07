package flashduty

import (
	"fmt"
	"strings"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/toolsets"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

// DefaultTools is the toolsets enabled when none are requested: the curated
// tools.
var DefaultTools = []string{"core"}

// curatedToolsets are the toolsets of the hand-written tools, which the core
// alias stands for.
var curatedToolsets = []string{"incidents", "alerts", "changes", "status_page", "users", "channels", "fields", "templates"}

// DefaultToolsetGroup returns the Flashduty toolsets: the curated tools, one
// generated tool per Open API operation, and the aliases core, one per
// product, and all.
func DefaultToolsetGroup(getClient GetFlashdutyClientFn, readOnly bool, t translations.TranslationHelperFunc) (*toolsets.ToolsetGroup, error) {
	group := toolsets.NewToolsetGroup(readOnly)

	// Incidents toolset (8 tools)
	incidents := toolsets.NewToolset("incidents", "Incident lifecycle management tools").
		AddReadTools(
			toolsets.NewServerTool(QueryIncidents(getClient, t)),
			toolsets.NewServerTool(QueryIncidentTimeline(getClient, t)),
			toolsets.NewServerTool(QueryIncidentAlerts(getClient, t)),
			toolsets.NewServerTool(ListSimilarIncidents(getClient, t)),
		).
		AddWriteTools(
			toolsets.NewServerTool(CreateIncident(getClient, t)),
			toolsets.NewServerTool(UpdateIncident(getClient, t)),
			toolsets.NewServerTool(AckIncident(getClient, t)),
			toolsets.NewServerTool(CloseIncident(getClient, t)),
		)
	group.AddToolset(incidents)

	// Alerts toolset (1 tool)
	alerts := toolsets.NewToolset("alerts", "Alert query tools").
		AddReadTools(
			toolsets.NewServerTool(QueryAlertEvents(getClient, t)),
		)
	group.AddToolset(alerts)

	// Changes toolset (1 tool)
	changes := toolsets.NewToolset("changes", "Change record query tools").
		AddReadTools(
			toolsets.NewServerTool(QueryChanges(getClient, t)),
		)
	group.AddToolset(changes)

	// Status Page toolset (4 tools)
	statusPage := toolsets.NewToolset("status_page", "Status page management tools").
		AddReadTools(
			toolsets.NewServerTool(QueryStatusPages(getClient, t)),
			toolsets.NewServerTool(ListStatusChanges(getClient, t)),
		).
		AddWriteTools(
			toolsets.NewServerTool(CreateStatusIncident(getClient, t)),
			toolsets.NewServerTool(CreateChangeTimeline(getClient, t)),
		)
	group.AddToolset(statusPage)

	// Users toolset (2 tools)
	users := toolsets.NewToolset("users", "Member and team query tools").
		AddReadTools(
			toolsets.NewServerTool(QueryMembers(getClient, t)),
			toolsets.NewServerTool(QueryTeams(getClient, t)),
		)
	group.AddToolset(users)

	// Channels toolset (2 tools)
	channelsToolset := toolsets.NewToolset("channels", "Channel and escalation rule tools").
		AddReadTools(
			toolsets.NewServerTool(QueryChannels(getClient, t)),
			toolsets.NewServerTool(QueryEscalationRules(getClient, t)),
		)
	group.AddToolset(channelsToolset)

	// Fields toolset (1 tool)
	fields := toolsets.NewToolset("fields", "Custom field definition query tools").
		AddReadTools(
			toolsets.NewServerTool(QueryFields(getClient, t)),
		)
	group.AddToolset(fields)

	// Templates toolset (4 tools)
	templates := toolsets.NewToolset("templates", "Notification template management and validation tools").
		AddReadTools(
			toolsets.NewServerTool(GetPresetTemplate(getClient, t)),
			toolsets.NewServerTool(ValidateTemplate(getClient, t)),
			toolsets.NewServerTool(ListTemplateVariables(getClient, t)),
			toolsets.NewServerTool(ListTemplateFunctions(getClient, t)),
		)
	group.AddToolset(templates)

	group.AddAlias(&toolsets.Alias{Name: "core", Description: "The curated tools, the default (the toolsets " + strings.Join(curatedToolsets, ", ") + ")", Toolsets: curatedToolsets})
	// "all" selected every toolset when the curated ones were all there were;
	// configurations that set it keep getting exactly those.
	group.AddAlias(&toolsets.Alias{Name: "all", Description: "Same as core", Toolsets: curatedToolsets})
	if err := addGeneratedToolsets(group, getClient); err != nil {
		return nil, fmt.Errorf("generated tools: %w", err)
	}
	return group, nil
}
