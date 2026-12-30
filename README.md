# Flashduty MCP Server

English | [中文](README_zh.md)

The Flashduty MCP Server is a [Model Context Protocol (MCP)](https://modelcontextprotocol.io/introduction) server for the Flashduty Open API. An AI client connected to it can query and change incidents, alerts, on-call schedules, status pages, and the rest of Flashduty, acting as the member who signed in. Full documentation: [docs.flashduty.com](https://docs.flashduty.com/en/developer/mcp-server).

> [!NOTE]
> **Agent with a shell? Use the [Flashduty CLI](https://github.com/flashcatcloud/flashduty-cli).** It covers every Flashduty Open API operation as a command, ships its own `flashduty` agent skill, and puts no tool definitions in the model context. Use this MCP server when the agent has no shell, such as claude.ai, ChatGPT or Claude Desktop, or when your host only speaks MCP.
>
> **Curated by default, complete on request.** Out of the box the server exposes the `core` toolset: a small set of task-oriented tools, which keeps model context small. Every Flashduty Open API operation is also available as a tool; select the ones you need by domain (`oncall-incidents`), by product (`oncall`), or `full` for every tool — see [Available Toolsets](#available-toolsets).

## Setup

| Item | Value |
|---|---|
| URL | `https://mcp.flashcat.cloud/mcp` |
| Transport | Streamable HTTP only. The legacy SSE transport (`GET /sse`) is not supported: `GET` returns `405 Method Not Allowed`. A host that only speaks SSE needs an upgrade or the local `stdio` server. |
| Auth | OAuth: give the host the URL with no credentials and sign in to Flashduty in the browser. APP key: header `Authorization: Bearer <APP key>`, or `?app_key=<APP key>` when the host can't set headers. A request with neither gets `401` with a `WWW-Authenticate` header pointing to `/.well-known/oauth-protected-resource/mcp`. Both act as you, with the same access. |
| Toolsets | `core` by default. Add more with `?toolsets=core,oncall-schedules` on the URL; see [Available Toolsets](#available-toolsets). |
| Read-only | `?read_only=true` hides every write tool. |
| Self-hosted | `flashduty-mcp-server stdio` for a local host, or `flashduty-mcp-server http` (port `11310`, endpoint `/mcp`). See [Self-hosted server](#self-hosted-server). |
| Private deployment | Run the self-hosted server with `--base-url` or `FLASHDUTY_BASE_URL` set to your API address (default `https://api.flashcat.cloud`). The URL above always calls Flashduty SaaS and ignores `?base_url=`. |

### Connect your client

- **Hosts with a connector UI** (claude.ai, ChatGPT, Claude Desktop): add a custom connector with the URL above and no credentials, then sign in to Flashduty in the browser page it opens.
- **Hosts configured by a file** (Cursor, Claude Code, and other hosts with an `mcpServers` config): add the entry below, reload the MCP servers, and sign in when the host opens the browser. Claude Code also needs `"type": "http"` in the entry. A host without MCP OAuth sends an APP key instead: add `"headers": {"Authorization": "Bearer <your_flashduty_app_key>"}`.

  ```json
  {
    "mcpServers": {
      "flashduty": {
        "url": "https://mcp.flashcat.cloud/mcp"
      }
    }
  }
  ```

  If the host doesn't support the MCP Skills extension, install the `flashduty-mcp` skill as files (needs Node.js): `npx skills add flashcatcloud/flashduty-mcp-server -y -g`. See [Skills](#skills).

### Ask your agent to set it up

Paste this into an agent that can edit its host's MCP config:

```text
Set up the Flashduty MCP server for this host.
1. Add an MCP server named "flashduty" to this host's MCP config: URL https://mcp.flashcat.cloud/mcp, transport Streamable HTTP, no headers or credentials (I will sign in with OAuth). It serves the "core" toolset; to add toolsets, append ?toolsets=core,<toolset> to the URL (names: https://github.com/flashcatcloud/flashduty-mcp-server#available-toolsets).
2. Unless this host supports the MCP Skills extension, install the skill: npx skills add flashcatcloud/flashduty-mcp-server -y -g
3. Tell me how to reload MCP servers in this host. I will finish the Flashduty sign-in in my browser.
Do not ask me for an APP key in this chat. If this host can't sign in with OAuth, tell me which file and field take the "Authorization: Bearer <APP key>" header, and I will add the key myself.
```

---

## Self-hosted server

Use it for a private deployment, for a host without remote MCP support, or to pin a version. The `stdio` server needs an APP key (`FLASHDUTY_APP_KEY` or `--app-key`); create one in the Flashduty console under **My → APP Key**. The `http` server reads the credential from each request, like the URL above; `/flashduty` is a legacy alias of `/mcp`.

**Docker:**

```json
{
  "mcpServers": {
    "flashduty": {
      "command": "docker",
      "args": ["run", "-i", "--rm", "-e", "FLASHDUTY_APP_KEY", "registry.flashduty.com/public/flashduty-mcp-server"],
      "env": {
        "FLASHDUTY_APP_KEY": "your_flashduty_app_key"
      }
    }
  }
}
```

**Binary:** download one from [GitHub Releases](https://github.com/flashcatcloud/flashduty-mcp-server/releases), or build it with `go build ./cmd/flashduty-mcp-server`, and point the host at it:

```json
{
  "mcpServers": {
    "flashduty": {
      "command": "/path/to/flashduty-mcp-server",
      "args": ["stdio"],
      "env": {
        "FLASHDUTY_APP_KEY": "your_flashduty_app_key"
      }
    }
  }
}
```

### Configuration

Every option is an environment variable and a flag; the flag wins when both are set.

| Variable | Flag | Default | Description |
|---|---|---|---|
| `FLASHDUTY_APP_KEY` | `--app-key` | - | APP key. Required for `stdio`; `http` reads the credential from each request |
| `FLASHDUTY_TOOLSETS` | `--toolsets` | `core` (stdio); every toolset (http) | Comma-separated toolsets. In `http` mode, the toolsets a connection may select with `?toolsets=` |
| `FLASHDUTY_READ_ONLY` | `--read-only` | `false` | Read-only mode (`1` or `true`). In `http` mode a client's `?read_only=false` can't turn it off |
| `FLASHDUTY_OUTPUT_FORMAT` | `--output-format` | `json` | Tool result format: `json` or `toon` |
| `FLASHDUTY_BASE_URL` | `--base-url` | `https://api.flashcat.cloud` | Flashduty API address |
| `FLASHDUTY_LOG_FILE` | `--log-file` | stderr | Log file path |
| `FLASHDUTY_ENABLE_COMMAND_LOGGING` | `--enable-command-logging` | `false` | stdio only, debugging: log the raw JSON-RPC traffic, including tool arguments and results with any secrets in them. Do not enable it in shared or production deployments |
| - | `--port` | `11310` | `http` only: listen port |
| `FLASHDUTY_TRUST_PROXY` | `--trust-proxy` | `false` | `http` only: trust `X-Forwarded-Host` and `X-Forwarded-Proto` from a reverse proxy when building OAuth metadata URLs (enable only when the proxy strips or overwrites client-supplied forwarded headers) |
| `FLASHDUTY_BASE_URL_BY_HOST` | `--base-url-by-host` | - | `http` only: comma-separated `host=url` mappings (e.g. `mcp.example.com=https://api.example.com`) so multiple MCP domains route OAuth metadata and API calls to their paired API origin |
| - | `--export-translations` | `false` | Write the tool descriptions to `flashduty-mcp-server-config.json` (see i18n below) |
| `TZ` | - | system default | Timezone of log timestamps, such as `Asia/Shanghai`. Containers without timezone data fall back to `Asia/Shanghai` |

```bash
docker run -i --rm \
  -e FLASHDUTY_APP_KEY=<your-app-key> \
  -e FLASHDUTY_TOOLSETS="incidents,users,channels" \
  -e FLASHDUTY_READ_ONLY=1 \
  -e TZ=Asia/Shanghai \
  registry.flashduty.com/public/flashduty-mcp-server
```

**TOON output.** `toon` ([Token-Oriented Object Notation](https://github.com/toon-format/toon)) writes an array of uniform objects as one header plus rows, which takes 30-50% fewer tokens than JSON for lists such as members or incidents:

```
members[2]{person_id,person_name}:
  1,Alice
  2,Bob
total: 2
```

**i18n: overriding tool descriptions.** Put a `flashduty-mcp-server-config.json` in the server's working directory. `--export-translations` writes the current descriptions to that file as a starting point.

```json
{
  "TOOL_CREATE_INCIDENT_DESCRIPTION": "an alternative description",
  "TOOL_LIST_TEAMS_DESCRIPTION": "List all teams in Flashduty account"
}
```

**Logging and security.**

- `APP_KEY` values and `Authorization` headers are masked in logs.
- Each tool call is logged with its tool name, `access=read|write`, duration, `is_error` and `result_bytes`. Arguments of read tools are logged (truncated at 2KB); write tools log only their argument names (`arg_keys`), because their values can carry credentials. Result content and upstream request/response bodies are never logged; a failed read tool call logs its error text, truncated at 512 bytes.
- W3C Trace Context (`traceparent`) is supported, and trace IDs appear in the logs.

---

## Available Toolsets

A connection selects toolsets with `?toolsets=` (HTTP) or `--toolsets` (stdio); the default is `core`. Besides single toolsets, these names select several at once: `core`; `all`, the same tools as `core` (it named every toolset when the curated ones were the only toolsets, and keeps selecting them); `full`, every tool (450 tools, a 1.5MB tools/list, over the 128-tool limit some clients enforce); and one name per product.

- `core` holds the curated tools: task-oriented, with simple arguments (comma-separated IDs, relative time windows).
- Every other toolset holds one generated tool per Flashduty Open API operation in a domain, named after the operation's path (`/incident/list` → `incident_list`). Its input schema is the operation's request body; a time window is given as `since`/`until` (`24h`, `7d`, RFC3339, a date, or Unix seconds/milliseconds); a window the operation requires defaults to the past 24h, and the result reports the `window` sent. A list result carries `completeness`: how many items came back, the total, and how to fetch the next page. Results are capped at 100KB. Operations that upload or download files (multipart, CSV, NDJSON, archives) have no tool.

<!-- BEGIN GENERATED TOOLSETS (go test ./pkg/flashduty -run TestToolDocs -update) -->
| Name | Tools | Contents |
|---|---|---|
| `full` | 657 (367 read, 290 write) | Every toolset |
| `core` | 23 (17 read, 6 write) | The curated tools, the default (the toolsets incidents, alerts, changes, status_page, users, channels, fields, templates) |
| `all` | 23 (17 read, 6 write) | Same as core |
| `ai-sre` | 59 (26 read, 33 write) | Every AI SRE Open API operation (the ai-sre-* toolsets) |
| `monitors` | 46 (28 read, 18 write) | Every Monitors Open API operation (the monitors-* toolsets) |
| `observability` | 192 (141 read, 51 write) | Every Observability Open API operation (the observability-* toolsets) |
| `oncall` | 225 (92 read, 133 write) | Every On-call Open API operation (the oncall-* toolsets) |
| `platform` | 28 (13 read, 15 write) | Every Platform Open API operation (the platform-* toolsets) |
| `rum` | 84 (50 read, 34 write) | Every RUM Open API operation (the rum-* toolsets) |
| `incidents` | 8 (4 read, 4 write) | Incident lifecycle management tools |
| `alerts` | 1 (1 read, 0 write) | Alert query tools |
| `changes` | 1 (1 read, 0 write) | Change record query tools |
| `status_page` | 4 (2 read, 2 write) | Status page management tools |
| `users` | 2 (2 read, 0 write) | Member and team query tools |
| `channels` | 2 (2 read, 0 write) | Channel and escalation rule tools |
| `fields` | 1 (1 read, 0 write) | Custom field definition query tools |
| `templates` | 4 (4 read, 0 write) | Notification template management and validation tools |
| `ai-sre-a2a-agents` | 7 (2 read, 5 write) | AI SRE/A2A agents Open API operations |
| `ai-sre-artifacts` | 11 (4 read, 7 write) | AI SRE/Artifacts Open API operations |
| `ai-sre-automations` | 13 (8 read, 5 write) | AI SRE/Automations Open API operations |
| `ai-sre-knowledge` | 9 (4 read, 5 write) | AI SRE/Knowledge Open API operations |
| `ai-sre-mcp-servers` | 7 (2 read, 5 write) | AI SRE/MCP servers Open API operations |
| `ai-sre-runners` | 1 (1 read, 0 write) | AI SRE/Runners Open API operations |
| `ai-sre-sessions` | 5 (3 read, 2 write) | AI SRE/Sessions Open API operations |
| `ai-sre-skills` | 6 (2 read, 4 write) | AI SRE/Skills Open API operations |
| `monitors-alert-rules` | 12 (6 read, 6 write) | Monitors/Alert rules Open API operations |
| `monitors-dashboards` | 17 (12 read, 5 write) | Monitors/Dashboards Open API operations |
| `monitors-data-sources` | 9 (6 read, 3 write) | Monitors/Data sources Open API operations |
| `monitors-diagnostics` | 2 (2 read, 0 write) | Monitors/Diagnostics Open API operations |
| `monitors-rule-folders` | 6 (2 read, 4 write) | Monitors/Rule folders Open API operations |
| `observability-alerts` | 34 (20 read, 14 write) | Observability/Alerts Open API operations |
| `observability-dashboards` | 16 (7 read, 9 write) | Observability/Dashboards Open API operations |
| `observability-folders` | 9 (3 read, 6 write) | Observability/Folders Open API operations |
| `observability-infrastructure` | 16 (16 read, 0 write) | Observability/Infrastructure Open API operations |
| `observability-ingestion` | 16 (13 read, 3 write) | Observability/Ingestion Open API operations |
| `observability-integrations` | 9 (6 read, 3 write) | Observability/Integrations Open API operations |
| `observability-logs` | 19 (16 read, 3 write) | Observability/Logs Open API operations |
| `observability-metrics` | 16 (14 read, 2 write) | Observability/Metrics Open API operations |
| `observability-pipelines` | 20 (17 read, 3 write) | Observability/Pipelines Open API operations |
| `observability-services` | 6 (5 read, 1 write) | Observability/Services Open API operations |
| `observability-slos` | 6 (3 read, 3 write) | Observability/SLOs Open API operations |
| `observability-sql` | 9 (5 read, 4 write) | Observability/SQL Open API operations |
| `observability-traces` | 16 (16 read, 0 write) | Observability/Traces Open API operations |
| `oncall-alert-enrichment` | 24 (11 read, 13 write) | On-call/Alert enrichment Open API operations |
| `oncall-alerts` | 11 (9 read, 2 write) | On-call/Alerts Open API operations |
| `oncall-analytics` | 7 (7 read, 0 write) | On-call/Analytics Open API operations |
| `oncall-calendars` | 8 (3 read, 5 write) | On-call/Calendars Open API operations |
| `oncall-changes` | 4 (2 read, 2 write) | On-call/Changes Open API operations |
| `oncall-channels` | 38 (11 read, 27 write) | On-call/Channels Open API operations |
| `oncall-dedicated-integrations` | 8 (2 read, 6 write) | On-call/Dedicated integrations Open API operations |
| `oncall-im-integrations` | 2 (2 read, 0 write) | On-call/IM integrations Open API operations |
| `oncall-incidents` | 56 (17 read, 39 write) | On-call/Incidents Open API operations |
| `oncall-integrations` | 13 (6 read, 7 write) | On-call/Integrations Open API operations |
| `oncall-licenses` | 2 (2 read, 0 write) | On-call/Licenses Open API operations |
| `oncall-maintenance-windows` | 8 (2 read, 6 write) | On-call/Maintenance windows Open API operations |
| `oncall-notification-templates` | 6 (3 read, 3 write) | On-call/Notification templates Open API operations |
| `oncall-schedules` | 9 (6 read, 3 write) | On-call/Schedules Open API operations |
| `oncall-status-pages` | 29 (9 read, 20 write) | On-call/Status pages Open API operations |
| `platform-account` | 1 (1 read, 0 write) | Platform/Account Open API operations |
| `platform-audit-logs` | 2 (2 read, 0 write) | Platform/Audit logs Open API operations |
| `platform-members` | 10 (3 read, 7 write) | Platform/Members Open API operations |
| `platform-roles-permissions` | 10 (4 read, 6 write) | Platform/Roles & permissions Open API operations |
| `platform-teams` | 5 (3 read, 2 write) | Platform/Teams Open API operations |
| `rum-applications` | 12 (6 read, 6 write) | RUM/Applications Open API operations |
| `rum-behavior-events` | 10 (5 read, 5 write) | RUM/Behavior events Open API operations |
| `rum-dashboards` | 9 (5 read, 4 write) | RUM/Dashboards Open API operations |
| `rum-data-query` | 1 (1 read, 0 write) | RUM/Data query Open API operations |
| `rum-error-ingestion-rules` | 8 (2 read, 6 write) | RUM/Error ingestion rules Open API operations |
| `rum-facets` | 2 (2 read, 0 write) | RUM/Facets Open API operations |
| `rum-funnels` | 12 (9 read, 3 write) | RUM/Funnels Open API operations |
| `rum-heatmaps` | 5 (5 read, 0 write) | RUM/Heatmaps Open API operations |
| `rum-issue-preset-severity-rules` | 9 (2 read, 7 write) | RUM/Issue preset severity rules Open API operations |
| `rum-issues` | 6 (3 read, 3 write) | RUM/Issues Open API operations |
| `rum-resources` | 1 (1 read, 0 write) | RUM/Resources Open API operations |
| `rum-session-replay` | 2 (2 read, 0 write) | RUM/Session replay Open API operations |
| `rum-sourcemaps` | 2 (2 read, 0 write) | RUM/Sourcemaps Open API operations |
| `rum-user-lookup` | 5 (5 read, 0 write) | RUM/User lookup Open API operations |
<!-- END GENERATED TOOLSETS -->

Every tool, by toolset: [docs/tools.md](docs/tools.md).

---

## Skills

`skills/flashduty-mcp/` is one agent skill, `flashduty-mcp`, for working with Flashduty through this server's tools. Its `SKILL.md` is a router: how to enable toolsets, how results report completeness and size, how time windows work, which tools need confirmation, and an index that sends each task to one reference card.

| Card | For |
| ---- | --- |
| `reference/incident.md` | Find an incident and read its timeline, alerts, preceding changes and similar past incidents |
| `reference/schedule.md` | Who is on call and who an incident pages: escalation rules and schedule shifts |
| `reference/noise.md` | Alert and incident volume of a channel, top noisy checks and resources, existing suppression |
| `reference/status-page.md` | Post and update a status page incident |
| `reference/postmortem.md` | Collect the facts for a post-mortem |
| `reference/toolsets.md`, `reference/toolsets/<toolset>.md` | Every toolset and its tools (generated by `go generate ./skills`) |

The skill is named `flashduty-mcp` so it can be installed next to the Flashduty CLI's `flashduty` skill. Hosts that support the MCP Skills extension (`io.modelcontextprotocol/skills`) find it through `skills/list` with no setup, whatever toolsets are enabled. Other hosts install it as files, as described in [Connect your client](#connect-your-client); copying `skills/flashduty-mcp` into `.claude/skills/` (Claude Code) or `.agents/skills/` (Cursor, Codex, Gemini CLI, Copilot) works too. The skill calls this server's tools, so the server must still be connected.

---

## Library Usage

The exported Go API of this module should currently be considered unstable, and subject to breaking changes. In the future, we may offer stability; please file an issue if there is a use case where this would be valuable.

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.