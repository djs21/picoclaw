# Tools Configuration

PicoClaw's tools configuration is located in the `tools` field of `config.json`.

## Directory Structure

```json
{
  "tools": {
    "web": {
      ...
    },
    "mcp": {
      ...
    },
    "exec": {
      ...
    },
    "cron": {
      ...
    },
    "message": {
      ...
    },
    "skills": {
      ...
    }
  }
}
```

## Sensitive Data Filtering

Before tool results are sent to the LLM, PicoClaw can filter sensitive values (API keys, tokens, secrets) from the output. This prevents the LLM from seeing its own credentials.

See [Sensitive Data Filtering](../security/sensitive_data_filtering.md) for full documentation.

| Config | Type | Default | Description |
|--------|------|---------|-------------|
| `filter_sensitive_data` | bool | `true` | Enable/disable filtering |
| `filter_min_length` | int | `8` | Minimum content length to trigger filtering |

## Web Tools

Web tools are used for web search and fetching.

### Web Fetcher
General settings for fetching and processing webpage content. The `maxChars`
preview argument limits text by bytes before the truncation notice; the preview
ends at a complete UTF-8 character.

| Config              | Type   | Default       | Description                                                                                   |
|---------------------|--------|---------------|-----------------------------------------------------------------------------------------------|
| `enabled`           | bool   | true          | Enable the webpage fetching capability.                                                       |
| `fetch_limit_bytes` | int    | 10485760      | Maximum size of the webpage payload to fetch, in bytes (default is 10MB).                     |
| `format`            | string | "plaintext"   | Output format of the fetched content. Options: `plaintext` or `markdown` (recommended).       |

### Brave

| Config        | Type     | Default | Description                                    |
|---------------|----------|---------|------------------------------------------------|
| `enabled`     | bool     | false   | Enable Brave search                            |
| `api_key`     | string   | -       | Brave Search API key                           |
| `api_keys`    | string[] | -       | Multiple API keys for rotation (takes priority over `api_key`) |
| `max_results` | int      | 5       | Maximum number of results                      |

### DuckDuckGo

Non-success HTTP responses are reported as provider errors, not as empty search results.

| Config        | Type | Default | Description               |
|---------------|------|---------|---------------------------|
| `enabled`     | bool | true    | Enable DuckDuckGo search  |
| `max_results` | int  | 5       | Maximum number of results |





### Tavily

| Config        | Type   | Default | Description               |
|---------------|--------|---------|---------------------------|
| `enabled`     | bool   | false   | Enable Tavily search      |
| `api_key`     | string | -       | Tavily API key            |
| `base_url`    | string | -       | Custom Tavily API base URL |
| `max_results` | int    | 5       | Maximum number of results |

### SearXNG

| Config        | Type   | Default                 | Description               |
|---------------|--------|-------------------------|---------------------------|
| `enabled`     | bool   | false                   | Enable SearXNG search     |
| `base_url`    | string | `http://localhost:8888` | SearXNG instance URL      |
| `max_results` | int    | 5                       | Maximum number of results |


### Additional Web Settings

| Config                   | Type     | Default | Description                                                    |
|--------------------------|----------|---------|----------------------------------------------------------------|
| `prefer_native`          | bool     | true    | Prefer provider's native search over configured search engines |
| `private_host_whitelist` | string[] | `[]`    | Private/internal hosts allowed for web fetching                |

### `web_search` Tool Parameters

At runtime, the `web_search` tool accepts the following parameters:

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `query` | string | yes | Search query string |
| `count` | integer | no | Number of results to return. Default: `10`, max: `10` |
| `range` | string | no | Optional time filter: `d` (day), `w` (week), `m` (month), `y` (year) |

If `range` is omitted, PicoClaw performs an unrestricted search.
For Kagi, `d`, `w`, and `m` map to Kagi lens `time_relative`; `y` maps to a lens `time_after` date one year before the current day.

### Example `web_search` Call

```json
{
  "query": "ai agent news",
  "count": 10,
  "range": "w"
}
```

## Exec Tool

The exec tool is used to execute shell commands.

| Config                 | Type  | Default | Description                                |
|------------------------|-------|---------|--------------------------------------------|
| `enabled`              | bool  | true    | Enable the exec tool                                                              |
| `enable_deny_patterns` | bool  | true    | Enable default and custom dangerous command blocking (hardline rules stay active) |
| `custom_deny_patterns` | array | []      | Custom deny patterns (regular expressions, always run on raw command text)        |
| `sandbox`              | string | `"none"` | Optional OS sandbox backend (`"none"` or `"bwrap"` on Linux)                      |
| `sandbox_ro_binds`     | array | []      | Extra read-only host bind paths when `sandbox` is `"bwrap"`                       |
| `sandbox_rw_binds`     | array | []      | Extra read-write host bind paths when `sandbox` is `"bwrap"`                      |

### Disabling the Exec Tool

To completely disable the `exec` tool, set `enabled` to `false`:

**Via config file:**
```json
{
  "tools": {
    "exec": {
      "enabled": false
    }
  }
}
```

**Via environment variable:**
```bash
PICOCLAW_TOOLS_EXEC_ENABLED=false
```

> **Note:** When disabled, the agent will not be able to execute shell commands. This also affects the Cron tool's ability to run scheduled shell commands.

### Functionality

- **`enable_deny_patterns`**: Set to `false` to disable `defaultDenyPatterns`, `opaqueFallbackPatterns`, and `custom_deny_patterns` (unconditional `hardlineDenyPatterns` and `selfProtectionHardlinePatterns` remain enforced even when `false` or when `custom_allow_patterns` is permissive)
- **`custom_deny_patterns`**: Add custom deny regex patterns; when `enable_deny_patterns` is `true`, these always run on the raw command string so quoted heredoc masking cannot bypass them
- **Quoted heredoc masking & AST-first checks**: On Unix, when Bash AST parsing succeeds (`mvdan.cc/sh/v3`), quoted heredoc bodies (`<<'EOF'`, `<<"EOF"`, `<<\EOF`) are masked before `defaultDenyPatterns` only for pure data consumers (`cat`, `tee`, `grep`, `rg`, `head`, `tail`, `wc`, `jq`, `sed`, `tr`, `cut`, `sort`, `uniq`) whose entire pipeline consists of safe data filters (excluding relative binaries, command substitutions, `sort --compress-program`, `rg --pre`, and `sed` `-f`/`e`/`w` flags/commands). `eval` invocations and shell pipe sinks (`| sh`, `| bash`, etc.) are enforced structurally on parsed Unix commands so prose such as `echo "eval is fine"` stays allowed.

### Default Blocked Command Patterns

- **Hardline & self-protection rules (always active)**:
  - Disk operations: `format`, `mkfs`, `diskpart`, `dd if=`, writing to `/dev/sd*` (and other block devices)
  - System operations: `shutdown`, `reboot`, `poweroff`, fork bombs (`:(){ :|:& };:`), `kill -9 1`, `kill -1`
  - Root deletion & PicoClaw protection: `rm -rf /`, `rm -rf /*`, `rm -r -f /`, `rm --recursive --force /`, `.picoclaw-trash`, destructive operations targeting `~/.picoclaw` / `${HOME}/.picoclaw` / `/root/.picoclaw`, `pkill`/`killall picoclaw`, `systemctl stop/disable/mask picoclaw`
- **Default deny patterns (when `enable_deny_patterns` is `true`)**:
  - Delete commands: `rm -rf`, `del /f/q`, `rmdir /s`
  - Pipe to shell: `| sh`, `| bash`, `curl | sh/bash`, `wget | sh/bash`
  - Privilege escalation & process control: `sudo`, `chmod`, `chown`, `pkill`, `killall`, `kill`
  - Remote operations: `ssh` with `@`
  - Package management: `apt`, `yum`, `dnf`, `npm install -g`, `pip install --user`
  - Containers & Git: `docker run`, `docker exec`, `git push`, `git force`
  - Other: `source *.sh`, plus AST-detected `eval` invocations and shell pipe sinks on Unix
- **Opaque fallback patterns (only when AST parsing fails or on Windows, with `enable_deny_patterns: true`)**:
  - Command substitution (`$()`, `${}`, backticks), unparsed `<<EOF`, and raw `\beval\b`

### Known Architectural Limitation

The exec guard only validates the top-level command sent to PicoClaw. It does **not** recursively inspect child
processes spawned by build tools or scripts after that command starts running.

Examples of workflows that can bypass the direct command guard once the initial command is allowed:

- `make run`
- `go run ./cmd/...`
- `cargo run`
- `npm run build`

This means the guard is useful for blocking obviously dangerous direct commands, but it is **not** a full sandbox for
unreviewed build pipelines. If your threat model includes untrusted code in the workspace, use stronger isolation such
as containers, VMs, or an approval flow around build-and-run commands.

### Configuration Example

```json
{
  "tools": {
    "exec": {
      "enable_deny_patterns": true,
      "custom_deny_patterns": [
        "\\brm\\s+-r\\b",
        "\\bkillall\\s+python"
      ]
    }
  }
}
```

## Message Tool

`message` sends text, media, and files to the current chat channel. It is the only outbound file-delivery path; the former `send_file` tool was consolidated into it through the `file_path` parameter.

A synchronous text send reports channel failures. If earlier chunks succeeded, the tool reports partial delivery and stops sending; do not resend the whole message. When only the outbound bus is available, an accepted text message is reported as queued, not delivered. Confirmed, queued, and partial sends suppress a duplicate final turn reply to the same target, whereas a total failure does not; media delivery behavior is unchanged.

| Config | Type | Default | Description |
|--------|------|---------|-------------|
| `enabled` | bool | `true` | Registers the `message` tool |
| `media_enabled` | bool | `true` | Adds the `file_path` and `media` parameters so the tool can send local files |

`media_enabled` defaults to `true`. When it is `false`, the schema only accepts text: `file_path` and `media` are absent, the tool description degrades to text-only, and argument validation rejects those keys with `unexpected property "file_path"`. Models then report that no file-sending tool exists. To opt out:

```json
{
  "tools": {
    "message": {
      "enabled": true,
      "media_enabled": false
    }
  }
}
```

Enabling this by default means any file the agent can read is a file it can send to a connected channel; keep `agents.defaults.restrict_to_workspace` on and review `tools.allow_read_paths` before widening read access.

Paths are resolved from the agent workspace and must satisfy `tools.allow_read_paths` when `agents.defaults.restrict_to_workspace` is enabled. Files larger than `agents.defaults.max_media_size` (default 20 MB) are rejected. Vector SVG is sent as a document unless an explicit `media[].type` overrides it, because photo endpoints reject it. There is no environment variable for `media_enabled`; edit `config.json` directly.

## Memory Tool

The `memory` tool is the single controlled write door for bounded workspace memory. It is registered per agent instance only when `tools.memory.enabled` is `true` (default `true`); with `tools.lazy_loading.enabled`, it is registered as a deferred (hidden) tool unless it is listed in `tools.lazy_loading.core_tools`, and then appears in the system-prompt manifest and can be promoted with `load_tool`, `tool_search_tool_regex`, or `AutoPromote`.

| Config | Type | Default | Description |
|--------|------|---------|-------------|
| `tools.memory.enabled` | bool | `true` | Registers the `memory` tool, renders bounded memory in the prompt, and guards `edit_file` on managed memory paths |
| `memory.max_chars` | int | `2200` | Character budget (runes) for `memory/MEMORY.md` |
| `memory.user_max_chars` | int | `1375` | Character budget (runes) for `USER.md` |

The prompt guidance names the `memory` tool only while it is enabled; with `tools.memory.enabled: false` the legacy free-form memory rendering is used and no `memory`-tool guidance is rendered.

### Parameters

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `target` | string | yes | `memory` (`memory/MEMORY.md`, budget `memory.max_chars`) or `user` (`USER.md`, budget `memory.user_max_chars`) |
| `operations` | array | yes | Ordered batch of operations validated on the final state |

Operation objects:

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `action` | string | yes | `add`, `patch`, `remove`, or `restore` |
| `content` | string | for `add`; optional for `patch` | Entry text to add, or replacement text for the matched span in `patch` |
| `old_text` | string | for `patch` and `remove` | Substring identifying an entry/span; `patch` and `remove` require exactly one match |

`restore` must be the only operation in its batch. It swaps the target with its previous-version backup, so a second `restore` undoes the first.

### Error contract

Errors set `IsError` and return an actionable message to the model:

- validation errors name the offending argument, operation index, or action;
- `duplicate` rejects an `add` whose trimmed content already exists;
- `over_budget` reports used/max characters, the exact characters to free, and the current entries, so the model can consolidate and retry in one batch;
- `screened` rejects invisible/control runes and content matching the instruction-override or credential-exfiltration denylist, naming the matched reason;
- `restore_missing` reports that no backup exists for the target;
- matching failures list the current entries or matching candidates.

A failed or rejected batch writes no file and touches neither the backups under `memory/.backups/` nor the audit log `memory/memory_audit.jsonl`. Successful batches back up the previous target content before writing and append one audit record. On success the tool returns a short usage summary with the updated entries.

## Lazy Tool Loading

Lazy loading keeps the LLM context small when many tools are registered. Only **core tools** are exposed up front. Every other tool is registered as hidden (deferred) and must be discovered on demand.

This is separate from MCP `discovery` below, which only affects MCP server tools. `tools.lazy_loading` affects the built-in agent tools (`read_file`, `edit_file`, `exec`, `web_search`, `web_fetch`, `message`, `reaction`, `list_dir`, `load_image`, `spawn`, `cron`, etc.).

| Config | Type | Default | Description |
|--------|------|---------|-------------|
| `enabled` | bool | `false` | Enable lazy loading for built-in tools |
| `mode` | string | `"hybrid"` | Loading mode |
| `default_ttl` | int | `3` | Number of turns a promoted deferred tool stays visible |
| `auto_intercept` | bool | `true` | If the model calls a hidden tool directly, auto-promote it with `default_ttl` |
| `max_search_results` | int | `5` | Max results returned by `tool_search_tool_regex` |
| `core_tools` | string[] | `["read_file", "edit_file", "exec"]` | Tools always exposed. Empty falls back to this default |

### Always-active tools

When `lazy_loading.enabled=true`, these tools are always active (core) regardless of `core_tools`:

- `load_tool` — promote deferred tools by name with a TTL
- `tool_search_tool_regex` — search deferred tools by regex pattern

They are wired in `pkg/agent/instance.go` via `tools.NewLoadTool` and `tools.NewRegexSearchTool`, and `LazyLoadingConfig.IsCoreTool` in `pkg/config/config.go` treats them as core so `RegisterTool` / `agent_init.go` never hide them.

Per-agent allowlists (`SetAllowlist`) still apply to hidden tools, but discovery tools bypass the allowlist in `ToolRegistry.toolAllowedLocked` so deferred tools can always be unlocked.

Include `message` in `core_tools` when agents must send files or media. A hidden `message` tool still appears in the manifest, but without its parameters, so the model cannot discover `file_path` and usually reports that file sending is unsupported.

### How it works

1. Core tools go through `ToolRegistry.Register` (`IsCore=true`, no TTL).
2. Non-core tools go through `RegisterHidden` (`IsCore=false`, `TTL=0`, not callable, not in `GetDefinitions`).
3. A compact manifest of deferred tools is injected into the system prompt (`ContextBuilder` with `SnapshotManifest`).
4. The model calls `tool_search_tool_regex` or `load_tool` to promote tools. `PromoteTools` sets their TTL.
5. Each turn `TickTTL` decrements non-core TTLs. Expired tools disappear from definitions until re-promoted.
6. If `auto_intercept=true`, a direct call to a hidden tool auto-promotes it (`AutoPromote`).

```json
{
  "tools": {
    "lazy_loading": {
      "enabled": true,
      "mode": "hybrid",
      "default_ttl": 3,
      "auto_intercept": true,
      "max_search_results": 5,
      "core_tools": ["read_file", "edit_file", "exec"]
    }
  }
}
```

### `vcc_recall`

`vcc_recall` is registered when `agents.defaults.context_manager` is `"vcc"` or `"notebook"`. When `tools.lazy_loading.enabled` is `true` (and `"vcc_recall"` is not in `core_tools`), it is registered as deferred: its full parameter schema is hidden from initial tool definitions, a compact entry appears in the system-prompt manifest, and it is promoted via `load_tool`, `tool_search_tool_regex`, or `AutoPromote` on a direct call when `auto_intercept` is `true`.

- **Selectors** (one per call):
  1. `query`: keyword/BM25 search (regex also accepted), `PAGE_SIZE=5` per page.
  2. `range`: `[from, to]` 0-based JSONL line slice, `RANGE_PAGE_SIZE=20` entries per page.
  3. `expand`: `[N, ...]` full text of those entries.
  4. `mode="touched"`: files worked on, aggregated by path with their `#N`.
  5. no selector: the last `RECENT_COUNT=25` entries.
  6. `id`: a Session Notebook observation id (12 lowercase hex, for the current session only) returns that observation with its exact `#N` source entries in source order; it takes precedence over transcript selectors. Invalid formats return an error naming the required 12-hex format; unknown ids return a plain "no observation with id" message; missing/unparsable source entries are reported as unavailable while the observation and other sources are returned. Transcript modes are unchanged.
- **`page`** is 1-based and applies to `query`, `range`, and `mode="touched"`; an argument the selected mode cannot use is named in the output instead of being dropped silently.
- **`#N` references**: 0-based JSONL line indices in the current session transcript.
- **Output cap**: responses are capped at 50 KB (`50 * 1024` bytes).
- **`auto_intercept=false`**: when `auto_intercept` is disabled, a direct call to `vcc_recall` while hidden will not auto-promote it; the model must promote it first with `tool_search_tool_regex` or `load_tool`, or add `"vcc_recall"` to `core_tools`.

## Cron Tool

The cron tool is used for scheduling periodic tasks.

| Config                    | Type     | Default | Description                                                    |
|---------------------------|----------|---------|----------------------------------------------------------------|
| `enabled`                 | bool     | true    | Register the agent-facing cron tool                            |
| `allow_command`           | bool     | false   | Allow scheduled shell commands when `tools.exec.enabled` is true |
| `command_allowed_remotes` | string[] | []      | Remote channels or `channel:chat_id` values allowed for command jobs; `*` allows every channel and is dangerous unless all remote channels are trusted |
| `exec_timeout_minutes`    | int      | 5       | Execution timeout in minutes, 0 means no limit                 |

For schedule types, execution modes (`deliver`, agent turn, and command jobs), execution/notification status fields, persistence, and the current command-security gates, see [Scheduled Tasks and Cron Jobs](cron.md).

## MCP Tool

The MCP tool enables integration with external Model Context Protocol servers.

If you prefer not to edit JSON manually, PicoClaw also provides an MCP configuration manager CLI:

- `picoclaw mcp add` — add or update a server (supports `--deferred` / `--no-deferred`)
- `picoclaw mcp list` — list all configured servers with status and deferred state
- `picoclaw mcp show <name>` — show full details and the tool list for one server
- `picoclaw mcp test <name>` — connectivity check for one server
- `picoclaw mcp remove <name>` — remove a server entry
- `picoclaw mcp edit` — open `config.json` in `$EDITOR` for advanced edits

These commands manage the same `tools.mcp.servers` section documented below. See [MCP Server CLI](mcp-cli.md) for command syntax, examples, and behavior details.

### Tool Discovery (Lazy Loading)

When connecting to multiple MCP servers, exposing hundreds of tools simultaneously can exhaust the LLM's context window
and increase API costs. The **Discovery** feature solves this by keeping MCP tools *hidden* by default.

Instead of loading all tools, the LLM is provided with a lightweight search tool (using BM25 keyword matching or Regex).
When the LLM needs a specific capability, it searches the hidden library. Matching tools are then temporarily "unlocked"
and injected into the context for a configured number of turns (`ttl`).

### Global Config

| Config      | Type   | Default | Description                                  |
|-------------|--------|---------|----------------------------------------------|
| `enabled`   | bool   | false   | Enable MCP integration globally              |
| `discovery` | object | `{}`    | Configuration for Tool Discovery (see below) |
| `servers`   | object | `{}`    | Map of server name to server config          |

### Discovery Config (`discovery`)

| Config               | Type | Default | Description                                                                                                                       |
|----------------------|------|---------|-----------------------------------------------------------------------------------------------------------------------------------|
| `enabled`            | bool | false   | Global default: if `true`, all MCP tools are hidden and loaded on-demand via search; if `false`, all tools are loaded into context. Individual servers can override this with the per-server `deferred` field. |
| `ttl`                | int  | 5       | Number of conversational turns a discovered tool remains unlocked                                                                 |
| `max_search_results` | int  | 5       | Maximum number of tools returned per search query                                                                                 |
| `use_bm25`           | bool | true    | Enable the natural language/keyword search tool (`tool_search_tool_bm25`). **Warning**: consumes more resources than regex search |
| `use_regex`          | bool | false   | Enable the regex pattern search tool (`tool_search_tool_regex`)                                                                   |

> **Note:** If `discovery.enabled` is `true`, you MUST enable at least one search engine (`use_bm25` or `use_regex`),
> otherwise the application will fail to start.

### Per-Server Config

| Config     | Type    | Required | Description                                                                                                                                                     |
|------------|---------|----------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `enabled`  | bool    | yes      | Enable this MCP server                                                                                                                                          |
| `deferred` | bool    | no       | Override deferred mode for this server only. `true` = tools are hidden and discoverable via search; `false` = tools are always visible in context. When omitted, the global `discovery.enabled` value applies. |
| `type`     | string  | no       | Transport type: `stdio`, `sse`, `http`                                                                                                                          |
| `command`  | string  | stdio    | Executable command for stdio transport                                                                                                                          |
| `args`     | array   | no       | Command arguments for stdio transport                                                                                                                           |
| `env`      | object  | no       | Environment variables for stdio process                                                                                                                         |
| `env_file` | string  | no       | Path to environment file for stdio process                                                                                                                      |
| `url`      | string  | sse/http | Endpoint URL for `sse`/`http` transport                                                                                                                         |
| `headers`  | object  | no       | HTTP headers for `sse`/`http` transport                                                                                                                         |

### Transport Behavior

- If `type` is omitted, transport is auto-detected:
    - `url` is set → `sse`
    - `command` is set → `stdio`
- `http` and `sse` both use `url` + optional `headers`.
- `env` and `env_file` are only applied to `stdio` servers.

### Configuration Examples

#### 1) Stdio MCP server

```json
{
  "tools": {
    "mcp": {
      "enabled": true,
      "servers": {
        "filesystem": {
          "enabled": true,
          "command": "npx",
          "args": [
            "-y",
            "@modelcontextprotocol/server-filesystem",
            "/tmp"
          ]
        }
      }
    }
  }
}
```

#### 2) Remote SSE/HTTP MCP server

```json
{
  "tools": {
    "mcp": {
      "enabled": true,
      "servers": {
        "remote-mcp": {
          "enabled": true,
          "type": "sse",
          "url": "https://example.com/mcp",
          "headers": {
            "Authorization": "Bearer YOUR_TOKEN"
          }
        }
      }
    }
  }
}
```

#### 3) Massive MCP setup with Tool Discovery enabled

*In this example, the LLM will only see the `tool_search_tool_bm25`. It will search and unlock Github or Postgres tools
dynamically only when requested by the user.*

```json
{
  "tools": {
    "mcp": {
      "enabled": true,
      "discovery": {
        "enabled": true,
        "ttl": 5,
        "max_search_results": 5,
        "use_bm25": true,
        "use_regex": false
      },
      "servers": {
        "github": {
          "enabled": true,
          "command": "npx",
          "args": [
            "-y",
            "@modelcontextprotocol/server-github"
          ],
          "env": {
            "GITHUB_PERSONAL_ACCESS_TOKEN": "YOUR_GITHUB_TOKEN"
          }
        },
        "postgres": {
          "enabled": true,
          "command": "npx",
          "args": [
            "-y",
            "@modelcontextprotocol/server-postgres",
            "postgresql://user:password@localhost/dbname"
          ]
        },
        "slack": {
          "enabled": true,
          "type": "slack",
          "command": "npx",
          "args": [
            "-y",
            "@modelcontextprotocol/server-slack"
          ],
          "env": {
            "SLACK_BOT_TOKEN": "YOUR_SLACK_BOT_TOKEN",
            "SLACK_TEAM_ID": "YOUR_SLACK_TEAM_ID"
          }
        }
      }
    }
  }
}
```

#### 4) Mixed setup: per-server deferred override

*Discovery is enabled globally, but `filesystem` is pinned as always-visible while `context7` follows the global
default (deferred). `aws` explicitly opts in to deferred mode even though it is the same as the global default.*

```json
{
  "tools": {
    "mcp": {
      "enabled": true,
      "discovery": {
        "enabled": true,
        "ttl": 5,
        "max_search_results": 5,
        "use_bm25": true
      },
      "servers": {
        "filesystem": {
          "enabled": true,
          "command": "npx",
          "args": ["-y", "@modelcontextprotocol/server-filesystem", "/workspace"],
          "deferred": false
        },
        "context7": {
          "enabled": true,
          "command": "npx",
          "args": ["-y", "@upstash/context7-mcp"]
        },
        "aws": {
          "enabled": true,
          "command": "npx",
          "args": ["-y", "aws-mcp-server"],
          "deferred": true
        }
      }
    }
  }
}
```

> **Tip:** `deferred` on a per-server basis is independent of `discovery.enabled`. You can keep
> `discovery.enabled: false` globally (all tools visible by default) and still mark individual
> high-volume servers as `"deferred": true` to avoid polluting the context with their tools.

## Skills Tool

The skills tool configures skill discovery and installation via registries like ClawHub and GitHub.

### Registries

| Config                             | Type   | Default              | Description                                  |
|------------------------------------|--------|----------------------|----------------------------------------------|
| `registries.clawhub.enabled`       | bool   | true                 | Enable ClawHub registry                      |
| `registries.clawhub.base_url`      | string | `https://clawhub.ai` | ClawHub base URL                             |
| `registries.clawhub.auth_token`    | string | `""`                 | Optional Bearer token for higher rate limits |
| `registries.clawhub.search_path`   | string | `""`                 | Search API path                              |
| `registries.clawhub.skills_path`   | string | `""`                 | Skills API path                              |
| `registries.clawhub.download_path` | string | `""`                 | Download API path                            |
| `registries.clawhub.timeout`       | int    | 0                    | Request timeout in seconds (0 = default)     |
| `registries.clawhub.max_zip_size`  | int    | 0                    | Max skill zip size in bytes (0 = default)    |
| `registries.clawhub.max_response_size` | int | 0                   | Max API response size in bytes (0 = default) |
| `registries.github.enabled`        | bool   | true                 | Enable GitHub installs via registry config    |
| `registries.github.base_url`       | string | `https://github.com` | GitHub or GitHub Enterprise base URL          |
| `registries.github.auth_token`     | string | `""`                | GitHub personal access token                  |
| `registries.github.proxy`          | string | `""`                | HTTP proxy for GitHub API requests            |

### Legacy GitHub Config

`github.*` is deprecated. Use `registries.github.*` instead. The legacy fields are still supported for compatibility and will be removed later.

| Config             | Type   | Default              | Description                    |
|--------------------|--------|----------------------|--------------------------------|
| `github.base_url`  | string | `https://github.com` | Deprecated GitHub base URL     |
| `github.proxy`     | string | `""`                | Deprecated GitHub proxy        |
| `github.token`     | string | `""`                | Deprecated GitHub token        |

### Search Settings

| Config                    | Type | Default | Description                                |
|---------------------------|------|---------|--------------------------------------------|
| `max_concurrent_searches` | int  | 2       | Max concurrent skill search requests       |
| `search_cache.max_size`   | int  | 50      | Max cached search results                  |
| `search_cache.ttl_seconds`| int  | 300     | Cache TTL in seconds                       |

### Configuration Example

```json
{
  "tools": {
    "skills": {
      "registries": {
        "clawhub": {
          "enabled": true,
          "base_url": "https://clawhub.ai",
          "auth_token": "",
	          "search_path": "",
	          "skills_path": "",
	          "download_path": "",
	          "timeout": 0,
	          "max_zip_size": 0,
	          "max_response_size": 0
        },
        "github": {
          "enabled": true,
          "base_url": "https://github.com",
	          "auth_token": "",
	          "proxy": ""
        }
      },
      "github": {
	        "base_url": "https://github.com",
        "proxy": "",
        "token": ""
      },
      "max_concurrent_searches": 2,
      "search_cache": {
        "max_size": 50,
        "ttl_seconds": 300
      }
    }
  }
}
```

## Environment Variables

All configuration options can be overridden via environment variables with the format `PICOCLAW_TOOLS_<SECTION>_<KEY>`:

For example:

- `PICOCLAW_TOOLS_WEB_BRAVE_ENABLED=true`
- `PICOCLAW_TOOLS_EXEC_ENABLED=false`
- `PICOCLAW_TOOLS_EXEC_ENABLE_DENY_PATTERNS=false`
- `PICOCLAW_TOOLS_CRON_EXEC_TIMEOUT_MINUTES=10`
- `PICOCLAW_TOOLS_MCP_ENABLED=true`
- `PICOCLAW_TOOLS_MCP_MAX_INLINE_TEXT_CHARS=16384`

Note: Nested map-style config (for example `tools.mcp.servers.<name>.*`) is configured in `config.json` rather than
environment variables.

For MCP tools, `tools.mcp.max_inline_text_chars` controls how much text result is kept inline in model context. The threshold is counted in Unicode characters (Go runes), not bytes. For example, `16384` means up to 16,384 characters inline, which may occupy more than 16 KB for multibyte text such as CJK. Above this threshold, PicoClaw saves the MCP text result as a local artifact in the agent workspace and gives the model a short note plus a structured `[file:...]` artifact path instead of injecting the full payload into context.

## Foreground Exec Timeout

`exec` with `action: "run"` uses `tools.exec.timeout_seconds` (60 seconds by
default) unless the call supplies `timeout` in positive whole seconds. The
 execution timer starts after approval and respects any earlier caller deadline.
 Approval has its own timeout.

Set `tools.exec.max_timeout_seconds` (environment variable
`PICOCLAW_TOOLS_EXEC_MAX_TIMEOUT_SECONDS`) to allow a different upper limit for
explicit overrides without changing the default. When omitted or set to `0`,
the ceiling inherits a positive, representable `timeout_seconds`; otherwise
explicit overrides are unavailable. For example, this permits `timeout: 300`
while keeping the default at 60 seconds:

```json
{
  "tools": {
    "exec": {
      "timeout_seconds": 60,
      "max_timeout_seconds": 300
    }
  }
}
```

Invalid or over-limit requests are rejected, not clamped. For a longer job,
choose `background: true` and omit `timeout`; `exec` does not switch modes
automatically.

## Result Budgets, Exec UX, and Usage Ledger

- **Tool-result budget & artifact spill**: Foreground `exec` output is bounded dynamically from the active model's context window (~15% per result clamped to `4–64 KiB`, ~30% per turn target clamped to `16–128 KiB`). Oversized outputs are saved to `<workspace>/.artifacts/` (`0700`/`0600`) and replaced inline with a UTF-8-safe head+tail preview referencing the relative artifact path. Override with `tools.exec.max_output_chars` (`0` = dynamic) or `tools.read_file.max_lines` (`0` = unlimited default in line mode).
- **Foreground `exec` UX**: Strips ANSI CSI/OSC escape sequences, appends non-error `exitNote` hints for `grep`/`rg`/`diff`/`test`/`[` exit code `1`, passes an allowlisted child environment (secret-named variables omitted), and persists per-session `cwd` on Unix via a stripped `pwd -P` marker (validated against workspace restrictions).
- **Telegram group pre-filter**: Group trigger rules (`isBotMentioned` / `ShouldRespondInGroup`) are evaluated before downloading message or quoted-reply attachments in non-private chats.
- **Usage ledger**: Provider turns append to `<stateDir>/usage.jsonl` (mode `0600`, reasoning tokens counted as output). Query session totals in chat with `/usage` (alias `/cost`) or multi-day totals from the terminal with `picoclaw usage --days 7 [--json]`.
- **AST exec risk classifier & interactive approval**: `pkg/tools/shell_ast.go` and `pkg/tools/shell_heredoc.go` parse commands with pure-Go `mvdan.cc/sh/v3` (Bash variant), normalize ANSI-C quotes / backslash escapes / flag `$IFS` expansion, mask quoted heredocs conservatively only for safe pure-data pipelines, and classify into `RiskSafe`, `RiskUnknown` (including inline eval such as `python`/`python3 -c` / combined flags / heredoc and `node -e` / `--eval=` / `-p` / `--print=` / combined flags / heredoc), `RiskHighRisk` (including `rm` non-`-rf`, `rmdir`, `unlink`, `shred`), or `RiskBlocked` (`rm -rf`, `mkfs`, `dd if=`, etc.). Configure `tools.exec.unknown_command_policy` (`"block"` default, `"ask"`, or `"allow"`), `tools.exec.approval_timeout_seconds` (`60`, clamped `[10, 300]`), `tools.exec.approval_always_scope` (`"command"` default or `"session"`), `tools.exec.approval_always_ttl_minutes` (`60`, clamped `[1, 1440]`), `tools.exec.sandbox` (`"none"` default or `"bwrap"` Linux bubblewrap isolation using a minimal read-only system allowlist with no `--ro-bind / /`, canonical symlink-resolved read-write workspace with `HOME=<workspace>`, isolated `/tmp`, online network, masked `.picoclaw/config.json`, `.security.yml`, `~/.ssh`, `~/.gnupg`, `~/.aws`, fail-closed startup canary probe `ProbeBwrapSandbox`, and `background=true` parity rejecting `pty=true`), plus optional `tools.exec.sandbox_ro_binds` and `tools.exec.sandbox_rw_binds` (expanding `~/` and symlinks, synced to `guardCommand` while keeping `IsSecretPath` blocked). In `"ask"` mode, Telegram renders an HTML monospace approval card (command redacted via `pkg/redact.Text`, workspace prefix shortened to `./`) with **Approve / Deny** buttons plus an **Allow (TTL)** button strictly for `RiskUnknown` only (never `RiskHighRisk` or `RiskBlocked`). Cron and non-interactive channels fail closed.
- **`grep_search` outcomes**: Missing explicit paths, broken symlinks, escaping symlinks, and cancellation return errors. Explicit allowed symlinks are resolved safely, unreadable entries or files above 2 MiB yield an incomplete-search notice (even when no matches were found), and long matching lines truncate on a UTF-8 boundary.
- **Native `grep_search`, secret-file guard, and scratch cleanup**: `grep_search` (`pkg/tools/fs/grep_search.go`) provides pure-Go regex search (`path:LINE: content`, skipping `.git`, `node_modules`, `.cache`, binary files, and secret paths). `IsSecretPath` (`pkg/tools/shared/secret_guard.go`, re-exported by `pkg/tools/secret_guard.go`) hard-blocks known credential paths across `exec`, `bwrap`, `read_file`, `list_dir`, `edit_file`, `load_image`, `grep_search`, and `message` media, and `PruneWorkspaceScratch` (`pkg/tools/workspace_cleanup.go`) prunes `<workspace>/tmp/` (`7d`) and `<workspace>/.artifacts/` (`24h`).
