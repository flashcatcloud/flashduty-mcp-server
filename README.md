# Flashduty MCP Server

English | [中文](README_zh.md)

The Flashduty MCP Server is a [Model Context Protocol (MCP)](https://modelcontextprotocol.io/introduction) server that provides seamless integration with Flashduty APIs, enabling advanced incident management and automation capabilities for developers and tools.

> [!NOTE]
> **Agent with a shell? Use the [Flashduty CLI](https://github.com/flashcatcloud/flashduty-cli).** It covers every Flashduty Open API operation as a command, ships its own `flashduty` agent skill, and puts no tool definitions in the model context. Use this MCP server when the agent has no shell, such as claude.ai, ChatGPT or Claude Desktop, or when your host only speaks MCP.
>
> **Curated by default, complete on request.** Out of the box the server exposes the `core` toolset: a small set of task-oriented tools, which keeps model context small. Every Flashduty Open API operation is also available as a tool; select the ones you need by domain (`oncall-incidents`), by product (`oncall`), or `full` for every tool — see [Available Toolsets](#available-toolsets).

### Use Cases

- Automating Flashduty workflows and processes.
- Extracting and analyzing data from Flashduty.
- Building AI-powered tools and applications that interact with Flashduty.

### Supported Transports

| Transport | Supported | Notes |
|---|---|---|
| **stdio** | ✅ | `flashduty-mcp-server stdio`. Use this for local hosts (Cursor, Claude Desktop, etc.). |
| **Streamable HTTP** | ✅ | `flashduty-mcp-server http`. Endpoints: `/mcp` (canonical) and `/flashduty` (legacy alias). Public instance: `https://mcp.flashcat.cloud/mcp`. |
| **Standalone SSE (HTTP/SSE)** | ❌ | The legacy SSE transport (separate `GET /sse` endpoint) is **not supported**. The server returns `405 Method Not Allowed` for `GET` requests by design. Use Streamable HTTP — it already streams responses over `POST` per the MCP spec. |

> If your MCP host only supports the legacy SSE transport, upgrade the host or use `stdio` locally.

---

## Remote Flashduty MCP Server

[![Install in Cursor](https://img.shields.io/badge/Cursor-Install_Server-24bfa5?style=flat-square&logo=visualstudiocode&logoColor=white)](#remote-cursor)

The remote Flashduty MCP Server provides the easiest method for getting up and running with Flashduty integration. If your MCP host does not support remote MCP servers, you can use the [local version of the Flashduty MCP Server](#local-flashduty-mcp-server) instead.

### Prerequisites

1. An MCP host that supports the latest MCP specification and remote servers, such as [Cursor](https://www.cursor.com/).
2. A Flashduty account. Hosts that support MCP OAuth sign you in through the browser; other hosts need a Flashduty APP key.

### Installation

#### With OAuth (claude.ai, Claude Desktop, ChatGPT connectors)

Add a custom connector with the URL `https://mcp.flashcat.cloud/mcp` and no credentials. The host discovers the Flashduty authorization server, opens a Flashduty consent page in your browser, and acts as you through the Flashduty Open API, the same access an APP key grants.

<span id="remote-cursor"></span>

#### For example, with Cursor:

For Cursors that support Remote MCP, use the following configuration:

```json
{
  "mcpServers": {
    "flashduty": {
      "url": "https://mcp.flashcat.cloud/mcp",
      "headers": {
        "Authorization": "Bearer <your_flashduty_app_key>"
      }
    }
  }
}
```

> **Note:** Refer to your MCP host's documentation for the correct syntax and location for remote MCP server setup. Requests with neither an OAuth token nor an APP key receive `401` with a `WWW-Authenticate` header pointing to `/.well-known/oauth-protected-resource/mcp`.

---

## Local Flashduty MCP Server

[![Install with Docker in Cursor](https://img.shields.io/badge/Cursor-Install_Server-24bfa5?style=flat-square&logo=visualstudiocode&logoColor=white)](#local-cursor)

### Prerequisites

1. To run the server in a container, you will need to have [Docker](https://www.docker.com/) installed and running.
2. You will need a Flashduty APP key from your Flashduty account.

### Installation

<span id="local-cursor"></span>

#### For example, with Cursor:

#### Using Docker

Add the following JSON block to your Cursor MCP configuration.

```json
{
  "mcpServers": {
    "flashduty": {
      "command": "docker",
      "args": [
        "run",
        "-i",
        "--rm",
        "-e",
        "FLASHDUTY_APP_KEY",
        "registry.flashcat.cloud/public/flashduty-mcp-server"
      ],
      "env": {
        "FLASHDUTY_APP_KEY": "your_flashduty_app_key"
      }
    }
  }
}
```

#### Using binary

Besides building from source, you can also download a pre-compiled version for your operating system directly from the project's [GitHub Releases](https://github.com/flashcatcloud/flashduty-mcp-server/releases), which is a faster and more convenient option.

If you prefer to build from source, you can use `go build` to build the binary in the `cmd/flashduty-mcp-server` directory. You can provide the APP key either via environment variable or command-line argument.

You should configure your MCP host to use the built executable as its `command`. For example:

**Via Environment Variable:**
```json
{
  "mcpServers": {
    "flashduty": {
      "command": "/path/to/flashduty-mcp-server",
      "args": ["stdio"],
      "env": {
        "FLASHDUTY_APP_KEY": "your_app_key_here"
      }
    }
  }
}
```

**Via Command-line Argument:**
```json
{
  "mcpServers": {
    "flashduty": {
      "command": "/path/to/flashduty-mcp-server",
      "args": ["stdio", "--app-key", "your_app_key_here"]
    }
  }
}
```

---

## Tool Configuration

The Flashduty MCP Server supports several configuration options for different use cases. The main options include:

- **Toolsets**: Allows you to enable or disable specific groups of functionalities. Enabling only the toolsets you need can help the LLM with tool choice and reduce the context size.
- **Read-Only Mode**: Restricts the server to read-only operations, preventing any modifications and enhancing security.
- **i18n**: Supports customizing tool descriptions to suit different languages or team preferences.

Configuration methods are divided into **Remote Service Configuration** and **Local Service Configuration**.

### Remote Server Configuration

When using the public remote service (`https://mcp.flashcat.cloud/mcp`), you can dynamically configure it by appending query parameters to the URL.

#### Configuration Example

Here is an example of configuring the remote service, specifying toolsets and read-only mode:

```json
{
  "mcpServers": {
    "flashduty": {
      "url": "https://mcp.flashcat.cloud/mcp?toolsets=incidents,users&read_only=true",
      "headers": {
        "Authorization": "Bearer <your_flashduty_app_key>"
      }
    }
  }
}
```

- `headers.Authorization`: Your Flashduty APP key for authentication, prefixed with `Bearer `. Omit it when the host signs in with OAuth.
- `toolsets=...`: Use a comma-separated list to specify the toolsets to enable (e.g., `core,oncall-schedules` or `oncall`). Without it the connection gets `core`.
- `read_only=true`: Enables read-only mode.

### Local Server Configuration

When running the service locally via Docker or from source, you have full configuration control.

#### 1. Via Environment Variables

This is the most common method for local configuration, especially in a Docker environment.

| Variable | Description | Required | Default |
|---|---|---|---|
| `FLASHDUTY_APP_KEY` | Flashduty APP key | ✅ | - |
| `FLASHDUTY_TOOLSETS` | Toolsets to enable (comma-separated). In HTTP mode, the toolsets a connection may select with `?toolsets=` | ❌ | `core` (stdio); every toolset (HTTP) |
| `FLASHDUTY_READ_ONLY` | Restrict to read-only operations (`1` or `true`) | ❌ | `false` |
| `FLASHDUTY_OUTPUT_FORMAT` | Output format for tool results (`json` or `toon`) | ❌ | `json` |
| `FLASHDUTY_BASE_URL` | Flashduty API base URL | ❌ | `https://api.flashcat.cloud` |
| `FLASHDUTY_LOG_FILE` | Log file path | ❌ | stderr |
| `FLASHDUTY_ENABLE_COMMAND_LOGGING` | stdio only, debugging: log the raw JSON-RPC traffic, including tool arguments and results with any secrets in them. Do not enable it in shared or production deployments | ❌ | `false` |
| `TZ` | Timezone for log timestamps (e.g., `Asia/Shanghai`, `America/New_York`) | ❌ | System default (falls back to `Asia/Shanghai` in containers without timezone data) |

**Docker Example:**

```bash
docker run -i --rm \
  -e FLASHDUTY_APP_KEY=<your-app-key> \
  -e FLASHDUTY_TOOLSETS="incidents,users,channels" \
  -e FLASHDUTY_READ_ONLY=1 \
  -e TZ=Asia/Shanghai \
  registry.flashcat.cloud/public/flashduty-mcp-server
```

> **Note:** The `TZ` environment variable controls the timezone used for log timestamps. If not set, the server will use the system default timezone, or fall back to `Asia/Shanghai` in containers without timezone data (e.g., distroless images). Common timezone values include `Asia/Shanghai`, `America/New_York`, `Europe/London`, `UTC`, etc.

#### 2. Via Command-Line Arguments

If you build and run the binary directly from the source, you can use command-line arguments.

```bash
./flashduty-mcp-server stdio \
  --app-key your_app_key_here \
  --toolsets incidents,users,channels \
  --read-only
```

Available command-line arguments:
- `--app-key`: Flashduty APP key (alternative to `FLASHDUTY_APP_KEY` environment variable)
- `--toolsets`: Comma-separated list of toolsets to enable
- `--read-only`: Enable read-only mode
- `--output-format`: Output format for tool results (`json` or `toon`)
- `--base-url`: Flashduty API base URL
- `--log-file`: Path to log file
- `--enable-command-logging`: stdio only, debugging: log the raw JSON-RPC traffic, including tool arguments and results with any secrets in them. Do not enable it in shared or production deployments
- `--export-translations`: Save translations to a JSON file

> Note: Command-line arguments take precedence over environment variables. For toolsets configuration, if both `FLASHDUTY_TOOLSETS` environment variable and `--toolsets` argument are set, the command-line argument takes priority.

#### 3. Output Format (TOON)

The server supports [TOON (Token-Oriented Object Notation)](https://github.com/toon-format/toon) format for tool results, which can significantly reduce token usage (30-50%) when working with LLMs.

**JSON output** (default):
```json
{"members":[{"person_id":1,"person_name":"Alice"},{"person_id":2,"person_name":"Bob"}],"total":2}
```

**TOON output** (compact):
```
members[2]{person_id,person_name}:
  1,Alice
  2,Bob
total: 2
```

To enable TOON format:

**Via Environment Variable:**
```bash
export FLASHDUTY_OUTPUT_FORMAT=toon
```

**Via Command-line:**
```bash
./flashduty-mcp-server stdio --output-format toon
```

> **Note:** TOON format is particularly effective for arrays of objects with uniform fields (e.g., member lists, incident lists). Most modern LLMs can parse TOON format naturally.

#### 4. i18n / Overriding Descriptions (Local-Only)

The feature to override tool descriptions is only available for local deployments. You can achieve this by creating a `flashduty-mcp-server-config.json` file or by setting environment variables.

**Via JSON File:**

Create `flashduty-mcp-server-config.json` in the same directory as the binary:
```json
{
  "TOOL_CREATE_INCIDENT_DESCRIPTION": "an alternative description",
  "TOOL_LIST_TEAMS_DESCRIPTION": "List all teams in Flashduty account"
}
```

**Via Environment Variables:**

```sh
export FLASHDUTY_MCP_TOOL_CREATE_INCIDENT_DESCRIPTION="an alternative description"
```

#### 5. Logging & Security

The server provides structured logging and built-in security features:

- **Data Masking**: Sensitive information such as `APP_KEY` and `Authorization` headers are automatically masked in logs to prevent accidental credential leakage.
- **Tool Call Logging**: Each tool call is logged with its tool name, `access=read|write`, duration, `is_error` and `result_bytes`. Arguments of read tools are logged (truncated at 2KB); write tools log only their argument names (`arg_keys`), because their values can carry credentials. Result content and upstream request/response bodies are never logged; a failed read tool call logs its error text, truncated at 512 bytes.
- **W3C Trace Context**: Supports W3C Trace Context (`traceparent`) for end-to-end observability. Trace IDs are automatically included in logs for easy request tracking.

---

## Available Toolsets

A connection selects toolsets with `?toolsets=` (HTTP) or `--toolsets` (stdio); the default is `core`. Besides single toolsets, these names select several at once: `core`; `all`, the same tools as `core` (it named every toolset when the curated ones were the only toolsets, and keeps selecting them); `full`, every tool (450 tools, a 1.5MB tools/list, over the 128-tool limit some clients enforce); and one name per product.

- `core` holds the curated tools: task-oriented, with simple arguments (comma-separated IDs, relative time windows).
- Every other toolset holds one generated tool per Flashduty Open API operation in a domain, named after the operation's path (`/incident/list` → `incident_list`). Its input schema is the operation's request body; a time window is given as `since`/`until` (`24h`, `7d`, RFC3339, a date, or Unix seconds/milliseconds); a window the operation requires defaults to the past 24h, and the result reports the `window` sent. A list result carries `completeness`: how many items came back, the total, and how to fetch the next page. Results are capped at 100KB. Operations that upload or download files (multipart, CSV, NDJSON, archives) have no tool.

<!-- BEGIN GENERATED TOOLSETS (go test ./pkg/flashduty -run TestToolDocs -update) -->
| Name | Tools | Contents |
|---|---|---|
| `full` | 450 (221 read, 229 write) | Every toolset |
| `core` | 23 (17 read, 6 write) | The curated tools, the default (the toolsets incidents, alerts, changes, status_page, users, channels, fields, templates) |
| `all` | 23 (17 read, 6 write) | Same as core |
| `ai-sre` | 56 (25 read, 31 write) | Every AI SRE Open API operation (the ai-sre-* toolsets) |
| `monitors` | 46 (28 read, 18 write) | Every Monitors Open API operation (the monitors-* toolsets) |
| `oncall` | 216 (89 read, 127 write) | Every On-call Open API operation (the oncall-* toolsets) |
| `platform` | 28 (13 read, 15 write) | Every Platform Open API operation (the platform-* toolsets) |
| `rum` | 81 (49 read, 32 write) | Every RUM Open API operation (the rum-* toolsets) |
| `incidents` | 8 (4 read, 4 write) | Incident lifecycle management tools |
| `alerts` | 1 (1 read, 0 write) | Alert query tools |
| `changes` | 1 (1 read, 0 write) | Change record query tools |
| `status_page` | 4 (2 read, 2 write) | Status page management tools |
| `users` | 2 (2 read, 0 write) | Member and team query tools |
| `channels` | 2 (2 read, 0 write) | Channel and escalation rule tools |
| `fields` | 1 (1 read, 0 write) | Custom field definition query tools |
| `templates` | 4 (4 read, 0 write) | Notification template management and validation tools |
| `ai-sre-a2a-agents` | 7 (2 read, 5 write) | AI SRE/A2A agents Open API operations |
| `ai-sre-artifacts` | 10 (4 read, 6 write) | AI SRE/Artifacts Open API operations |
| `ai-sre-automations` | 13 (8 read, 5 write) | AI SRE/Automations Open API operations |
| `ai-sre-knowledge` | 9 (4 read, 5 write) | AI SRE/Knowledge Open API operations |
| `ai-sre-mcp-servers` | 7 (2 read, 5 write) | AI SRE/MCP servers Open API operations |
| `ai-sre-runners` | 1 (1 read, 0 write) | AI SRE/Runners Open API operations |
| `ai-sre-sessions` | 3 (2 read, 1 write) | AI SRE/Sessions Open API operations |
| `ai-sre-skills` | 6 (2 read, 4 write) | AI SRE/Skills Open API operations |
| `monitors-alert-rules` | 12 (6 read, 6 write) | Monitors/Alert rules Open API operations |
| `monitors-dashboards` | 17 (12 read, 5 write) | Monitors/Dashboards Open API operations |
| `monitors-data-sources` | 9 (6 read, 3 write) | Monitors/Data sources Open API operations |
| `monitors-diagnostics` | 2 (2 read, 0 write) | Monitors/Diagnostics Open API operations |
| `monitors-rule-folders` | 6 (2 read, 4 write) | Monitors/Rule folders Open API operations |
| `oncall-alert-enrichment` | 24 (11 read, 13 write) | On-call/Alert enrichment Open API operations |
| `oncall-alerts` | 11 (9 read, 2 write) | On-call/Alerts Open API operations |
| `oncall-analytics` | 6 (6 read, 0 write) | On-call/Analytics Open API operations |
| `oncall-calendars` | 8 (3 read, 5 write) | On-call/Calendars Open API operations |
| `oncall-changes` | 4 (2 read, 2 write) | On-call/Changes Open API operations |
| `oncall-channels` | 38 (11 read, 27 write) | On-call/Channels Open API operations |
| `oncall-dedicated-integrations` | 8 (2 read, 6 write) | On-call/Dedicated integrations Open API operations |
| `oncall-im-integrations` | 2 (2 read, 0 write) | On-call/IM integrations Open API operations |
| `oncall-incidents` | 56 (17 read, 39 write) | On-call/Incidents Open API operations |
| `oncall-integrations` | 13 (6 read, 7 write) | On-call/Integrations Open API operations |
| `oncall-licenses` | 2 (2 read, 0 write) | On-call/Licenses Open API operations |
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
| `rum-issues` | 3 (2 read, 1 write) | RUM/Issues Open API operations |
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

The skill is named `flashduty-mcp` so it can be installed next to the Flashduty CLI's `flashduty` skill. It reaches an agent in two ways:

- **Over MCP**: the server implements the MCP Skills extension (`io.modelcontextprotocol/skills`). Clients that support it find the skill through `skills/list` with no extra setup. Remote and local servers serve it regardless of the enabled toolsets.
- **As files**: run `npx skills add flashcatcloud/flashduty-mcp-server`, or copy the `skills/flashduty-mcp` directory into `.claude/skills/` (Claude Code) or `.agents/skills/` (Cursor, Codex, Gemini CLI, Copilot). The skill calls this server's tools, so the server must still be configured.

---

## Library Usage

The exported Go API of this module should currently be considered unstable, and subject to breaking changes. In the future, we may offer stability; please file an issue if there is a use case where this would be valuable.

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.