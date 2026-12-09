---
name: flashduty-mcp
description: "USE FIRST for Flashduty tasks done through the Flashduty MCP server's tools: triage, investigate or summarize an incident (故障/事件) and why something is paging; who is on call and who an incident pages (值班/分派策略); alert noise, noisy checks and incident or alert statistics of a channel or team (降噪/统计); post or resolve a status page incident or announce maintenance (状态页); draft a post-mortem or RCA with response metrics (复盘); and any other Flashduty On-call, Monitors, RUM, AI SRE or platform operation (schedules, escalation, integrations, enrichment, alert rules, datasource queries, members, roles, audit logs). Read this skill, then the reference card for the task, before calling tools: it names the exact tool, its arguments and the toolset to enable."
---

# Flashduty MCP

The Flashduty MCP server's tools are your interface to Flashduty. This SKILL.md is a **router**: shared model and conventions below, then a workflow index and a domain index. For a real task, **read the one reference card first**: a workflow card in `reference/` carries the tool sequence, arguments and pitfalls for a common task, and a toolset card in `reference/toolsets/` lists every tool of one domain.

## Auth & availability

- **Shell and CLI.** If you can run shell commands and the `flashduty` CLI is installed, it covers every operation here as a command and has its own `flashduty` skill; prefer it over loading many tool schemas. Use these tools when you have no shell or the CLI is not set up.

- **Auth.** The server acts as one Flashduty member, through an APP key or an OAuth sign-in. Remote server `https://mcp.flashcat.cloud/mcp`: hosts with MCP OAuth (claude.ai, Claude Desktop, ChatGPT connectors) sign in through the browser; others send `Authorization: Bearer <app key>`. Local server: `--app-key` or `FLASHDUTY_APP_KEY`. A request with neither gets `401`. Results cover what that member can see.
- **Toolsets.** A connection gets only the tools of its enabled toolsets. Without a setting it gets `core`: the hand-written tools for incidents, alert events, changes, status pages, members and teams, channels and escalation rules, custom fields and notification templates. Every other toolset holds one generated tool per Flashduty Open API operation of one domain (`oncall-schedules`, `monitors-alert-rules`, …).
  - Remote: `?toolsets=core,oncall-schedules` on the server URL. Local: `--toolsets core,oncall-schedules` or `FLASHDUTY_TOOLSETS=core,oncall-schedules`. The client picks the change up when it reconnects.
  - A product name enables all of its toolsets: `oncall`, `monitors`, `rum`, `ai-sre`, `platform`. `full` enables every tool, several hundred, past the 128-tool limit some clients enforce: name the toolsets you need instead. `all` is the same as `core`.
- **Read-only.** `read_only=true` on the URL, `--read-only` or `FLASHDUTY_READ_ONLY=true` locally hides every write tool.
- **A tool a card names is not in your tool list.** Its toolset is not enabled, or it is a write tool and the server is read-only. Tell the user the exact setting to add (the card names the toolset) and stop; do not substitute a different tool. The skill itself is served whatever the toolsets, so it names tools you may not have.

## Data model — 3 layers

`Alert event` (raw signal from an integration) → `Alert` (deduplicated by `alert_key`) → `Incident` (the actionable item responders acknowledge and close; it groups one or more alerts). `Change` records (deployments, config changes) relate to incidents only by time and shared labels; there is no foreign key. Read them with `query_alert_events`, `query_incident_alerts`, `query_incidents` and `query_changes`.

Around them: an incident lands in a **channel** (协作空间); the channel's **escalation rules** pick who is paged, layer by layer, and a layer can target a **schedule** whose current shift is paged. **Status pages** are public and separate from incidents: a status incident is written for customers, not linked to an incident. IDs: `incident_id` is 24 hex chars and `num` the 6-char short number shown in the UI; `channel_id`, `schedule_id`, `person_id` and `page_id` are integers; status page `component_id` is a ULID string.

## Output

Results are JSON, or TOON when the server runs with `FLASHDUTY_OUTPUT_FORMAT=toon` / `--output-format toon` (a server setting, not a tool argument).

**Is the list complete?** Every list result says so; never call a list complete or count its rows without reading it.
- `core` tools return `total` and, when more exist, `truncated: true` with a `hint` naming the next `page`. `limit` defaults to 20, max 100.
- Generated tools add a `completeness` sentence: `Complete: …` (no further page), `Incomplete: more results exist …` with the exact next call (`p`, `offset` or `search_after_ctx`), or `Possibly incomplete: …` when `total` is 1000, where counting stops.
- A `total` of 1000 is a lower bound. Narrow the filters (window, channel, severity) instead of paging through it.

**100KB cap.** A generated tool's result stays under 100KB. A list keeps as many leading items as fit and `completeness` states how many were cut and how to narrow; any other result is cut with a trailing `[Result cut at N of M bytes …]` note, and the text before it is incomplete.

**Datasource queries return a digest.** `monit_datasource-tools-invoke` (toolset `monitors-data-sources`) answers a query tool with a plain-text digest of about 8KB: per-series min/max/avg and shape, sorted samples, table rows, constant and varying log fields. Its footer names where each value sits in the full result; call again with the same arguments and `raw=true` for the complete JSON. That too is capped at 100KB, so first narrow `params.execution` `from_ms`/`to_ms`, or `params.limit` for logs. Diagnostic tools always return JSON.

**Count the cheap way.** Trust a returned `total` instead of paging to count. For volumes, rates and top offenders use the `insight_*` tools (`oncall-analytics`), not incident pages.

**Empty result = not found in that scope.** A filter returning no rows means nothing matches: report it and stop. Do not retry with shifted keywords, widen past a cap, or dump everything to search by hand. Never read an empty list as "feature not enabled", and never fill in data no tool returned.

**A result you did not fetch is unknown, never empty.** Report a result for a window, entity or aspect only if a call covering that exact scope was made this turn. A different window or a sibling entity's result does not transfer; say it was not queried and name the call that would answer it.

## Timestamps

**Input: `since`/`until`.** Relative durations (`"30m"`, `"24h"`, `"7d"`, and `"+7d"` for a future `until`) are anchored to server time: prefer them. Also accepted: RFC3339 with an offset, a date or datetime (read in the server's local time zone), Unix seconds (generated tools also take milliseconds), and `"now"`. Use an absolute date only when the user named one, and check the year.
- `core`: `until` defaults to now. The incident, alert and change queries allow at most 31 days; `query_incidents` with neither bound covers the last 30 days.
- Generated tools marked since/until in their toolset card take the window in place of the operation's start/end fields. A required window defaults to the 24h before `until`, and `until` to now; an optional one sends only the sides given. The result's `window` field states the range sent. The operation's own span limit still applies.

**Output.** `core` tools render timestamps as RFC3339 strings in the server's time zone; `0` means unset (`ack_time: 0` = never acknowledged). Generated tools return the API's values unchanged, usually Unix seconds or milliseconds (13 digits): `incident_feed`'s `created_at` is milliseconds, `schedule_info`'s `start`/`end` are seconds.

**Before quoting a time to the user, convert it to the user's time zone and label it** (e.g. 北京时间). A time you cannot convert keeps its original offset, marked as such.

## Tool names — don't guess, read the reference

- `core` tools are named for the task: `query_incidents`, `ack_incident`, `create_status_incident`.
- A generated tool is named after its Open API path: the first segment, `_`, then the rest joined by `-` (`/incident/list` → `incident_list`, `/schedule/by-person` → `schedule_by-person`, `/status-page/change/create` → `status-page_change-create`). Its arguments are the operation's request body: read the tool's input schema before calling.
- Read the card before the first call: a workflow card for the task, or `reference/toolsets/<toolset>.md`, which lists each tool of the toolset with its access (read or write), whether it takes since/until, and what it does. `reference/toolsets.md` indexes every toolset.
- A `core` tool and a generated tool can call the same operation (`query_incidents` and `incident_list`). The `core` tool takes simpler arguments (comma-separated IDs as one string, relative windows); the generated one takes every field, with arrays as JSON arrays (`channel_ids=[123]`). Use the `core` tool when it covers the need.
- Cards write calls as `tool(arg=value)`: that is the argument set, not code to run.

## Safety — confirm before write tools

Read tools (`query_*`, `list_*`, `*_list`, `*_info`, `*_get`) are free. Write tools change state: recommend the action and get explicit confirmation for each target first. A toolset card marks every tool read or write.
- `create_incident` pages responders. `create_status_incident` and `create_change_timeline` publish to a public page, and with `notify_subscribers=true` notify its subscribers: show the exact text, components and statuses first.
- `*_merge` and `*_delete` cannot be undone: check the IDs, and list before any bulk change to confirm them.
- Before updating or deleting configuration (escalation rules, schedules, integrations, routes, alert rules, templates, status pages), read the current object with the matching `*_info` or `*_get` tool and keep it. Report what changed and how to restore it (write the saved object back, or delete the created IDs).

## Workflows — read the card first

| ask | card | toolsets beyond `core` |
|---|---|---|
| what is going on with an incident, why something is paging, which incidents are open; triage, investigate, summarize | `reference/incident.md` | `oncall-incidents` for comments, assignment, merge |
| who is on call, who an incident pages, someone's next shift, how escalation is set up | `reference/schedule.md` | `oncall-schedules` for shifts |
| why a channel is noisy, which alerts to tune or silence, alert and incident statistics | `reference/noise.md` | `oncall-analytics`, `oncall-channels` |
| tell customers about an outage, post, update or resolve a status page incident, announce maintenance | `reference/status-page.md` | `oncall-status-pages` for templates and history |
| draft a post-mortem, incident review or RCA; response metrics of one or many incidents | `reference/postmortem.md` | `oncall-incidents`, `oncall-analytics` |

## Domain index — read the card for the task

Each toolset's card is `reference/toolsets/<toolset>.md`.

| intent / 意图 | where |
|---|---|
| incident / 故障: list, triage, timeline, comment, assign, merge, war room, custom actions | `reference/incident.md`; `oncall-incidents` |
| post-mortem / 复盘, post-mortem templates, follow-up work items | `reference/postmortem.md`; `oncall-incidents` |
| alert / 告警, raw alert events, alert merge, alert pipeline | `query_alert_events(alert_id="<id>")`; `oncall-alerts` |
| enrichment / 数据加工, label mapping, mapping schema and data | `oncall-alert-enrichment` |
| change / 变更, deployment, release | `query_changes(since="2h")`; `oncall-changes` |
| on-call / 值班 / schedule / shift / escalation rule / 分派策略 | `reference/schedule.md`; `oncall-schedules`, `oncall-channels` |
| calendar / 日历, holiday, calendar event | `oncall-calendars` |
| channel / 协作空间, silence / 静默, inhibit / 抑制, inbound routes | `reference/noise.md`; `oncall-channels` |
| insight / 统计, MTTA, MTTR, top alerts, per-responder notifications | `reference/noise.md`; `oncall-analytics` |
| integration / 集成, alert source, integration key, webhook history | `oncall-integrations`, `oncall-dedicated-integrations` |
| IM / chat: linked people, war-room-enabled IM integrations | `oncall-im-integrations` |
| notification template / 通知模板: preset, validate, variables | `core` template tools; `oncall-notification-templates` |
| status page / 状态页, components, subscribers, maintenance | `reference/status-page.md`; `oncall-status-pages` |
| On-call licenses | `oncall-licenses` |
| monitors alert rule / 告警规则, rule audits and counters | `monitors-alert-rules`, `monitors-rule-folders` |
| datasource / 数据源, metric or log query, PromQL, SLS | `monitors-data-sources` (`monit_datasource-tools-invoke`) |
| monitors dashboard, panel run | `monitors-dashboards`; raw query and explore: `monitors-diagnostics` |
| RUM / 真实用户监控: applications, issues, query, facets, funnels, heatmaps, journeys, session replay, sourcemaps | `rum-applications`, `rum-issues`, `rum-data-query`, `rum-facets`, `rum-funnels`, `rum-heatmaps`, `rum-user-lookup`, `rum-session-replay`, `rum-sourcemaps`, `rum-dashboards`, `rum-behavior-events`, `rum-resources`, `rum-error-ingestion-rules`, `rum-issue-preset-severity-rules` |
| AI SRE: sessions, automations, skills, knowledge, MCP servers, A2A agents, runners, artifacts | `ai-sre-sessions`, `ai-sre-automations`, `ai-sre-skills`, `ai-sre-knowledge`, `ai-sre-mcp-servers`, `ai-sre-a2a-agents`, `ai-sre-runners`, `ai-sre-artifacts` |
| member / 成员, team / 团队 | `query_members(name="<name>")`, `query_teams(name="<name>")`; `platform-members`, `platform-teams` |
| role / 角色, permission / 权限 | `platform-roles-permissions` |
| audit log / 审计日志, who changed what | `platform-audit-logs` |
| account | `platform-account` |
| custom field / 自定义字段 | `query_fields()` |
