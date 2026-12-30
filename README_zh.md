# Flashduty MCP Server

[English](README.md) | 中文

Flashduty MCP Server 是 Flashduty 开放 API 的 [Model Context Protocol (MCP)](https://modelcontextprotocol.io/introduction) 服务。AI 客户端连上后，可以以登录成员的身份查询和操作故障、告警、值班、状态页等 Flashduty 数据。完整文档见 [docs.flashduty.com](https://docs.flashduty.com/zh/developer/mcp-server)。

> [!NOTE]
> **Agent 能执行 shell 命令时，优先用 [Flashduty CLI](https://github.com/flashcatcloud/flashduty-cli)。**它以命令覆盖全部 Flashduty 开放 API，自带 `flashduty` Agent skill，且不往模型上下文里放工具定义。Agent 没有 shell（如 claude.ai、ChatGPT、Claude Desktop），或宿主只支持 MCP 时，再用本 MCP 服务。
>
> **默认精简，按需完整。**默认只提供 `core` 工具集：一小组面向任务的工具，占用的模型上下文少。每个 Flashduty 开放 API 接口也都有对应的工具，可按领域（`oncall-incidents`）、按产品（`oncall`）或用 `full` 选择全部工具，见[工具集](#工具集)。

## 接入

| 项目 | 说明 |
|---|---|
| 地址 | `https://mcp.flashcat.cloud/mcp` |
| 传输协议 | 只支持 Streamable HTTP。不支持旧版 SSE 传输（`GET /sse`），`GET` 请求返回 `405 Method Not Allowed`。只支持 SSE 的客户端需要升级，或改用本地 `stdio` 服务。 |
| 认证 | OAuth：客户端只填地址、不填凭据，在浏览器中登录 Flashduty。APP Key：请求头 `Authorization: Bearer <APP Key>`；客户端无法设置请求头时用 `?app_key=<APP Key>`。两者都没有的请求返回 `401`，`WWW-Authenticate` 头指向 `/.well-known/oauth-protected-resource/mcp`。两种方式都以你的身份调用，权限相同。 |
| 工具集 | 默认 `core`。在地址后加 `?toolsets=core,oncall-schedules` 启用更多，见[工具集](#工具集)。 |
| 只读 | `?read_only=true` 隐藏所有写操作工具。 |
| 自托管 | 本地客户端用 `flashduty-mcp-server stdio`；或 `flashduty-mcp-server http`（端口 `11310`，路径 `/mcp`）。见[自托管](#自托管)。 |
| 私有化部署 | 运行自托管服务，用 `--base-url` 或 `FLASHDUTY_BASE_URL` 指向你的 API 地址（默认 `https://api.flashcat.cloud`）。上面的地址始终调用 Flashduty SaaS，忽略 `?base_url=`。 |

### 在客户端中接入

- **有连接器界面的客户端**（claude.ai、ChatGPT、Claude Desktop）：添加自定义连接器，填上面的地址、不填凭据，在打开的浏览器页面中登录 Flashduty。
- **用配置文件的客户端**（Cursor、Claude Code 以及其他使用 `mcpServers` 配置的客户端）：加入下面这段配置，重新加载 MCP 服务，在客户端打开的浏览器页面中登录。Claude Code 还需要在这段配置里加 `"type": "http"`。不支持 MCP OAuth 的客户端改用 APP Key：加上 `"headers": {"Authorization": "Bearer <your_flashduty_app_key>"}`。

  ```json
  {
    "mcpServers": {
      "flashduty": {
        "url": "https://mcp.flashcat.cloud/mcp"
      }
    }
  }
  ```

  客户端不支持 MCP Skills 扩展时，以文件形式安装 `flashduty-mcp` skill（需要 Node.js）：`npx skills add flashcatcloud/flashduty-mcp-server -y -g`。见 [Skills](#skills)。

### 让 Agent 代为接入

把下面这段话发给能修改宿主 MCP 配置的 Agent：

```text
帮我在当前宿主中接入 Flashduty MCP Server。
1. 在宿主的 MCP 配置中添加名为 "flashduty" 的 MCP 服务：地址 https://mcp.flashcat.cloud/mcp，传输协议 Streamable HTTP，不填请求头和凭据（我会用 OAuth 登录）。默认提供 "core" 工具集；需要更多工具集时，在地址后追加 ?toolsets=core,<工具集>（名称见 https://github.com/flashcatcloud/flashduty-mcp-server/blob/main/README_zh.md#工具集）。
2. 宿主不支持 MCP Skills 扩展时，安装 skill：npx skills add flashcatcloud/flashduty-mcp-server -y -g
3. 告诉我如何在这个宿主里重新加载 MCP 服务，我会在浏览器中完成 Flashduty 登录。
不要在对话里向我索要 APP Key。宿主无法用 OAuth 登录时，告诉我在哪个文件、哪个字段填写 "Authorization: Bearer <APP Key>" 请求头，由我自己填入 Key。
```

---

## 自托管

适用于私有化部署、不支持远程 MCP 的客户端，或需要固定版本的场景。`stdio` 服务需要 APP Key（`FLASHDUTY_APP_KEY` 或 `--app-key`），在 Flashduty 控制台 **个人中心 → APP Key** 创建。`http` 服务和上面的地址一样，从每个请求读取凭据；`/flashduty` 是 `/mcp` 的旧路径别名。

**Docker：**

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

**二进制：**从 [GitHub Releases](https://github.com/flashcatcloud/flashduty-mcp-server/releases) 下载，或用 `go build ./cmd/flashduty-mcp-server` 构建，然后在客户端中指向它：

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

### 配置

每个选项都有环境变量和命令行参数两种写法，同时设置时以命令行参数为准。

| 环境变量 | 命令行参数 | 默认值 | 说明 |
|---|---|---|---|
| `FLASHDUTY_APP_KEY` | `--app-key` | - | APP Key。`stdio` 必填；`http` 从每个请求读取凭据 |
| `FLASHDUTY_TOOLSETS` | `--toolsets` | `core`（stdio）；全部工具集（http） | 逗号分隔的工具集。`http` 模式下是连接可用 `?toolsets=` 选择的范围 |
| `FLASHDUTY_READ_ONLY` | `--read-only` | `false` | 只读模式（`1` 或 `true`）。`http` 模式下客户端的 `?read_only=false` 无法关闭它 |
| `FLASHDUTY_OUTPUT_FORMAT` | `--output-format` | `json` | 工具结果格式：`json` 或 `toon` |
| `FLASHDUTY_BASE_URL` | `--base-url` | `https://api.flashcat.cloud` | Flashduty API 地址 |
| `FLASHDUTY_LOG_FILE` | `--log-file` | stderr | 日志文件路径 |
| `FLASHDUTY_ENABLE_COMMAND_LOGGING` | `--enable-command-logging` | `false` | 仅 stdio，用于调试：记录原始 JSON-RPC 流量，包括工具参数和结果及其中的密钥。不要在共享或生产环境开启 |
| - | `--port` | `11310` | 仅 `http`：监听端口 |
| `FLASHDUTY_TRUST_PROXY` | `--trust-proxy` | `false` | 仅 `http`：构造 OAuth 元数据 URL 时信任反向代理传入的 `X-Forwarded-Host` 和 `X-Forwarded-Proto`（仅在代理会剥离或覆盖客户端请求头时开启） |
| `FLASHDUTY_BASE_URL_BY_HOST` | `--base-url-by-host` | - | 仅 `http`：逗号分隔的 `host=url` 映射（如 `mcp.example.com=https://api.example.com`），多域名共用同一实例时将对应域名的 OAuth 元数据与 API 请求路由到配套 API 地址 |
| - | `--export-translations` | `false` | 把工具描述写入 `flashduty-mcp-server-config.json`（见下文国际化） |
| `TZ` | - | 系统默认 | 日志时间戳的时区，如 `Asia/Shanghai`。没有时区数据的容器回退到 `Asia/Shanghai` |

```bash
docker run -i --rm \
  -e FLASHDUTY_APP_KEY=<your-app-key> \
  -e FLASHDUTY_TOOLSETS="incidents,users,channels" \
  -e FLASHDUTY_READ_ONLY=1 \
  -e TZ=Asia/Shanghai \
  registry.flashduty.com/public/flashduty-mcp-server
```

**TOON 输出。**`toon`（[Token-Oriented Object Notation](https://github.com/toon-format/toon)）把字段统一的对象数组写成一行表头加若干行数据，成员、故障这类列表比 JSON 少用 30-50% 的 token：

```
members[2]{person_id,person_name}:
  1,Alice
  2,Bob
total: 2
```

**国际化：自定义工具描述。**在服务的工作目录下放一个 `flashduty-mcp-server-config.json`。`--export-translations` 会把当前描述写入该文件，可在此基础上修改。

```json
{
  "TOOL_CREATE_INCIDENT_DESCRIPTION": "自定义描述",
  "TOOL_LIST_TEAMS_DESCRIPTION": "列出 Flashduty 账户中的所有团队"
}
```

**日志与安全。**

- 日志中的 `APP_KEY` 和 `Authorization` 请求头会被掩码。
- 每次工具调用记录工具名、`access=read|write`、耗时、`is_error` 和 `result_bytes`。读工具记录参数（截断到 2KB）；写工具只记录参数名（`arg_keys`），因为参数值可能含凭据。结果内容和上游请求/响应体从不记录；读工具调用失败时记录错误文本，截断到 512 字节。
- 支持 W3C Trace Context（`traceparent`），日志中带 trace ID。

---

## 工具集

连接通过 `?toolsets=`（HTTP）或 `--toolsets`（stdio）选择工具集，默认 `core`。除单个工具集外，以下名字一次选择多个工具集：`core`；`all`，与 `core` 相同（精选工具集曾是全部工具集，`all` 继续选择它们）；`full`，全部工具（450 个，tools/list 约 1.5MB，超过部分客户端 128 个工具的上限）；以及每个产品名。

- `core` 是手写的精选工具：面向任务，参数简单（逗号分隔的 ID、相对时间窗口）。
- 其余工具集按领域收录生成的工具，每个开放 API 接口一个，名字取自接口路径（`/incident/list` → `incident_list`）。入参就是接口的请求体；时间窗口用 `since`/`until` 传（`24h`、`7d`、RFC3339、日期、Unix 秒或毫秒）；接口必填的时间窗口默认过去 24 小时，结果中的 `window` 说明实际发送的区间。列表结果带 `completeness`：返回条数、总数、下一页怎么取。单次结果上限 100KB。上传或下载文件的接口（multipart、CSV、NDJSON、压缩包）没有对应工具。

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

skill 取名 `flashduty-mcp`，可与 Flashduty CLI 的 `flashduty` skill 同时安装。支持 MCP Skills 扩展（`io.modelcontextprotocol/skills`）的客户端通过 `skills/list` 自动发现它，无需配置，与开启的工具集无关。其他客户端按[在客户端中接入](#在客户端中接入)以文件形式安装；也可以把 `skills/flashduty-mcp` 目录复制到 `.claude/skills/`（Claude Code）或 `.agents/skills/`（Cursor、Codex、Gemini CLI、Copilot）。skill 调用的是本服务的工具，仍需连接 MCP 服务。

---

## 作为库使用

本项目导出的 Go API 目前处于不稳定状态，可能会有 breaking changes。如有稳定 API 需求，欢迎提 Issue。

## 开源协议

本项目基于 MIT 协议开源，详见 [LICENSE](LICENSE) 文件。
