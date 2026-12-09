# Flashduty MCP Server

[English](README.md) | 中文

Flashduty MCP Server 是一个基于 [Model Context Protocol (MCP)](https://modelcontextprotocol.io/introduction) 的服务，提供与 Flashduty API 的无缝对接，帮助开发者和工具实现智能化的故障管理与自动化运维。

> [!NOTE]
> **Agent 能执行 shell 命令时，优先用 [Flashduty CLI](https://github.com/flashcatcloud/flashduty-cli)。**它以命令覆盖全部 Flashduty 开放 API，自带 `flashduty` Agent skill，且不往模型上下文里放工具定义。Agent 没有 shell（如 claude.ai、ChatGPT、Claude Desktop），或宿主只支持 MCP 时，再用本 MCP 服务。
>
> **默认精简，按需完整。**默认只提供 `core` 工具集：一小组面向任务的工具，占用的模型上下文少。每个 Flashduty 开放 API 接口也都有对应的工具，可按领域（`oncall-incidents`）、按产品（`oncall`）或用 `full` 选择全部工具，见[工具集](#工具集)。

### 应用场景

- 自动化 Flashduty 工作流程
- 从 Flashduty 抽取和分析数据
- 构建与 Flashduty 交互的 AI 工具和应用

### 支持的传输协议

| 协议 | 是否支持 | 说明 |
|---|---|---|
| **stdio** | ✅ | `flashduty-mcp-server stdio`，适用于本地 MCP 客户端（Cursor、Claude Desktop 等）。 |
| **Streamable HTTP** | ✅ | `flashduty-mcp-server http`，对外路径：`/mcp`（推荐）与 `/flashduty`（兼容别名）。公共实例：`https://mcp.flashcat.cloud/mcp`。 |
| **Standalone SSE（HTTP/SSE）** | ❌ | 旧版独立的 SSE 传输（独立的 `GET /sse` 端点）**不支持**。服务对 `GET` 请求返回 `405 Method Not Allowed`。请改用 Streamable HTTP——它已按 MCP 规范在 `POST` 响应中通过流式方式返回数据。 |

> 如果你的 MCP 客户端只支持旧版 SSE 传输，请升级客户端或在本地改用 stdio。

---

## 远程服务

[![在 Cursor 中安装](https://img.shields.io/badge/Cursor-安装服务-24bfa5?style=flat-square&logo=visualstudiocode&logoColor=white)](#remote-cursor)

远程服务是接入 Flashduty 最便捷的方式。如果你的 MCP 客户端不支持远程服务，可以使用[本地服务](#本地服务)。

### 前置条件

1. 支持 MCP 协议的客户端，如 [Cursor](https://www.cursor.com/)
2. Flashduty 账户。支持 MCP OAuth 的客户端在浏览器中登录授权；其他客户端需要 APP Key

### 配置示例

#### OAuth 方式（claude.ai、Claude Desktop、ChatGPT 连接器）

添加自定义连接器，URL 填 `https://mcp.flashcat.cloud/mcp`，不填凭据。客户端会自动发现 Flashduty 授权服务器，在浏览器中打开 Flashduty 授权页；授权后以你的身份调用 Flashduty Open API，权限与 APP Key 相同。

#### APP Key 方式

<span id="remote-cursor"></span>

以 Cursor 为例：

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

> **提示：** 具体配置位置请参考你所使用的 MCP 客户端文档。未携带 OAuth Token 或 APP Key 的请求会收到 `401`，`WWW-Authenticate` 头指向 `/.well-known/oauth-protected-resource/mcp`。

---

## 本地服务

[![在 Cursor 中安装](https://img.shields.io/badge/Cursor-安装服务-24bfa5?style=flat-square&logo=visualstudiocode&logoColor=white)](#local-cursor)

### 前置条件

1. 如需容器化运行，请先安装并启动 [Docker](https://www.docker.com/)
2. Flashduty 账户的 APP Key

### 配置示例

<span id="local-cursor"></span>

以 Cursor 为例：

#### Docker 方式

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

#### 二进制方式

你可以从 [GitHub Releases](https://github.com/flashcatcloud/flashduty-mcp-server/releases) 下载预编译的二进制文件，也可以通过 `go build` 在 `cmd/flashduty-mcp-server` 目录下自行构建。

**环境变量方式：**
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

**命令行参数方式：**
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

## 配置选项

Flashduty MCP Server 支持以下配置：

- **工具集 (Toolsets)**：按功能分组启用/禁用工具，减少上下文大小，帮助 LLM 更精准地选择工具
- **只读模式 (Read-Only)**：禁止写操作，适用于安全要求较高的场景
- **输出格式 (Output Format)**：支持 JSON 和 TOON 格式，TOON 格式可减少 30-50% 的 token 消耗
- **国际化 (i18n)**：支持自定义工具描述

### 远程服务配置

通过 URL 参数动态配置：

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

- `headers.Authorization`：用于认证的 Flashduty APP Key，需添加 `Bearer ` 前缀；使用 OAuth 登录时省略
- `toolsets=...`：启用指定的工具集，多个用逗号分隔（如 `core,oncall-schedules` 或 `oncall`）；不传时为 `core`
- `read_only=true`：启用只读模式

### 本地服务配置

#### 1. 环境变量

| 变量 | 说明 | 必填 | 默认值 |
|---|---|---|---|
| `FLASHDUTY_APP_KEY` | Flashduty APP Key | ✅ | - |
| `FLASHDUTY_TOOLSETS` | 启用的工具集（逗号分隔）；HTTP 模式下是连接可通过 `?toolsets=` 选择的范围 | ❌ | stdio 为 `core`；HTTP 为全部 |
| `FLASHDUTY_READ_ONLY` | 只读模式（`1` 或 `true`） | ❌ | `false` |
| `FLASHDUTY_OUTPUT_FORMAT` | 输出格式（`json` 或 `toon`） | ❌ | `json` |
| `FLASHDUTY_BASE_URL` | API 地址 | ❌ | `https://api.flashcat.cloud` |
| `FLASHDUTY_LOG_FILE` | 日志文件路径 | ❌ | stderr |
| `FLASHDUTY_ENABLE_COMMAND_LOGGING` | 仅 stdio，调试用：记录原始 JSON-RPC 收发内容，包括工具参数、结果及其中的密钥等敏感信息。不要在共享或生产部署中开启 | ❌ | `false` |
| `TZ` | 日志时间戳时区（如 `Asia/Shanghai`、`America/New_York`） | ❌ | 系统默认（无时区数据的容器中回退到 `Asia/Shanghai`） |

**Docker 示例：**

```bash
docker run -i --rm \
  -e FLASHDUTY_APP_KEY=<your-app-key> \
  -e FLASHDUTY_TOOLSETS="incidents,users,channels" \
  -e FLASHDUTY_READ_ONLY=1 \
  -e TZ=Asia/Shanghai \
  registry.flashcat.cloud/public/flashduty-mcp-server
```

> **提示：** `TZ` 环境变量用于控制日志时间戳的时区。如果未设置，服务将使用系统默认时区，或在没有时区数据的容器（如 distroless 镜像）中回退到 `Asia/Shanghai`。常用时区值包括 `Asia/Shanghai`、`America/New_York`、`Europe/London`、`UTC` 等。

#### 2. 命令行参数

```bash
./flashduty-mcp-server stdio \
  --app-key your_app_key_here \
  --toolsets incidents,users,channels \
  --read-only
```

支持的参数：
- `--app-key`：Flashduty APP Key
- `--toolsets`：启用的工具集
- `--read-only`：只读模式
- `--output-format`：输出格式（`json` 或 `toon`）
- `--base-url`：API 地址
- `--log-file`：日志文件路径
- `--enable-command-logging`：仅 stdio，调试用：记录原始 JSON-RPC 收发内容，包括工具参数、结果及其中的密钥等敏感信息。不要在共享或生产部署中开启
- `--export-translations`：导出翻译配置

> **注意：** 命令行参数优先级高于环境变量。

#### 3. TOON 输出格式

服务支持 [TOON (Token-Oriented Object Notation)](https://github.com/toon-format/toon) 格式，可显著降低 token 消耗（约 30-50%），特别适合 LLM 场景。

**JSON 格式（默认）：**
```json
{"members":[{"person_id":1,"person_name":"Alice"},{"person_id":2,"person_name":"Bob"}],"total":2}
```

**TOON 格式（紧凑）：**
```
members[2]{person_id,person_name}:
  1,Alice
  2,Bob
total: 2
```

启用方式：

```bash
# 环境变量
export FLASHDUTY_OUTPUT_FORMAT=toon

# 命令行参数
./flashduty-mcp-server stdio --output-format toon
```

> **提示：** TOON 格式对统一结构的对象数组（如成员列表、故障列表）效果最佳，主流 LLM 均可正确解析。

#### 4. 国际化 / 自定义描述（仅本地）

可通过配置文件或环境变量覆盖工具描述：

**配置文件方式：**

在二进制文件同目录下创建 `flashduty-mcp-server-config.json`：
```json
{
  "TOOL_CREATE_INCIDENT_DESCRIPTION": "自定义描述",
  "TOOL_LIST_TEAMS_DESCRIPTION": "列出账户中的所有团队"
}
```

**环境变量方式：**

```sh
export FLASHDUTY_MCP_TOOL_CREATE_INCIDENT_DESCRIPTION="自定义描述"
```

#### 5. 日志与安全

服务内置了结构化日志和增强的安全特性：

- **数据脱敏**：日志会自动对敏感信息（如 `APP_KEY` 和 `Authorization` 请求头）进行掩码处理，防止密钥泄露。
- **日志截断**：对于过大的请求/响应体，日志会自动进行截断（默认 2KB），确保服务性能。
- **链路追踪**：支持 W3C Trace Context 标准。日志中会自动关联 `trace_id`，方便跨服务追踪请求全链路趋势。

---

## 工具集

连接通过 `?toolsets=`（HTTP）或 `--toolsets`（stdio）选择工具集，默认 `core`。除单个工具集外，以下名字一次选择多个工具集：`core`；`all`，与 `core` 相同（精选工具集曾是全部工具集，`all` 继续选择它们）；`full`，全部工具（450 个，tools/list 约 1.5MB，超过部分客户端 128 个工具的上限）；以及每个产品名。

- `core` 是手写的精选工具：面向任务，参数简单（逗号分隔的 ID、相对时间窗口）。
- 其余工具集按领域收录生成的工具，每个开放 API 接口一个，名字取自接口路径（`/incident/list` → `incident_list`）。入参就是接口的请求体；时间窗口用 `since`/`until` 传（`24h`、`7d`、RFC3339、日期、Unix 秒或毫秒）；接口必填的时间窗口默认过去 24 小时，结果中的 `window` 说明实际发送的区间。列表结果带 `completeness`：返回条数、总数、下一页怎么取。单次结果上限 100KB。上传或下载文件的接口（multipart、CSV、NDJSON、压缩包）没有对应工具。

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

按工具集列出的全部工具：[docs/tools.md](docs/tools.md)。

---

## Skills

`skills/flashduty-mcp/` 是一个 agent skill，名为 `flashduty-mcp`，用于通过本服务的工具操作 Flashduty。其中 `SKILL.md` 是路由：如何开启工具集、结果如何说明是否完整和大小上限、时间窗口怎么写、哪些工具调用前要确认，以及把每类任务指向一张参考卡片的索引。

| 卡片 | 用途 |
| ---- | ---- |
| `reference/incident.md` | 定位故障，查看时间线、告警、之前的变更和相似历史故障 |
| `reference/schedule.md` | 谁在值班、故障会通知谁：分派策略和排班 |
| `reference/noise.md` | 协作空间的告警与故障量、最吵的检查项和资源、已有的静默/抑制规则 |
| `reference/status-page.md` | 在状态页发布和更新事件 |
| `reference/postmortem.md` | 收集故障复盘所需的数据 |
| `reference/toolsets.md`、`reference/toolsets/<toolset>.md` | 所有工具集及其中的工具（由 `go generate ./skills` 生成） |

skill 取名 `flashduty-mcp`，可与 Flashduty CLI 的 `flashduty` skill 同时安装。两种获取方式：

- **通过 MCP**：服务端实现了 MCP Skills 扩展（`io.modelcontextprotocol/skills`），支持该扩展的客户端通过 `skills/list` 自动发现，无需额外配置。远程和本地服务都提供，与开启的工具集无关。
- **作为文件**：运行 `npx skills add flashcatcloud/flashduty-mcp-server`，或把 `skills/flashduty-mcp` 目录复制到 `.claude/skills/`（Claude Code）或 `.agents/skills/`（Cursor、Codex、Gemini CLI、Copilot）。skill 调用的是本服务的工具，仍需配置 MCP 服务。

---

## 作为库使用

本项目导出的 Go API 目前处于不稳定状态，可能会有 breaking changes。如有稳定 API 需求，欢迎提 Issue。

## 开源协议

本项目基于 MIT 协议开源，详见 [LICENSE](LICENSE) 文件。
