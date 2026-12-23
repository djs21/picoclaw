## Context

`picoclaw` (`v0.7.0.1`) compiles with `-tags stdjson`, ships four active channels (`telegram`, `discord`, `whatsapp` bridge, `pico`), and already maintains:
- `pkg/tools/shell.go` (`ExecTool.executeRun`, `runSync`, `guardCommand` with symlink-safe `cwd` and trailing shell punctuation trimming),
- `pkg/tools/fs/filesystem.go` (`read_file` with `start_line` and `max_lines`),
- `pkg/channels/telegram/telegram.go` (`handleMessages` calling `collectTelegramMessageParts` before `ShouldRespondInGroup`),
- `pkg/agent/token_budget.go` (`TokenBudgetTracker` persisting daily totals to `state/token_budget.json`),
- `pkg/commands/builtin.go` (stateless built-in slash commands),
- `cmd/picoclaw/main.go` (Cobra subcommands using `cmd/picoclaw/internal/*`).

This change introduces four focused, pure-Go enhancements mapped to `sbeads` epic `picoclaw-eoj`.

## Goals / Non-Goals

**Goals:**
- Prevent oversized tool results from flooding the LLM context while preserving full output in `<workspace>/.artifacts/` for targeted follow-up reads.
- Reduce wasted `exec` iterations caused by ANSI escape codes, lost `cwd`, and ambiguous exit code `1` on `grep`/`rg`/`diff`/`test`.
- Stop leaking sensitive host environment variables into `exec` subprocesses by default.
- Avoid downloading Telegram group media when the message will be dropped by group trigger filtering.
- Provide durable, append-only token and cost observability via `pkg/usage`, `/usage` (`/cost`), and `picoclaw usage --days`.

**Non-Goals:**
- No Web UI dashboard Usage page or new HTTP API endpoints in this change.
- No interactive AST risk classifier or approval prompt for unknown shell commands.
- No tracked background `&` rolling-window artifact streaming (foreground `exec` only).
- No changes to existing `TokenBudgetTracker` daily enforcement semantics, `context_manager` modes (`legacy`, `vcc`, `notebook`), or external dependencies.

## Decisions

### D1: Model-aware tool-result budget (`pkg/tools/result_budget.go`)
- Compute per-result inline byte limit from the active model context window (passed via `context.Context` helper, falling back to a conservative default when unknown):
  - `perResult = clamp(contextWindowBytes * 0.15, 4096, 65536)` (using ~4 bytes/token heuristic when only token window is known).
  - `perTurnTarget = clamp(contextWindowBytes * 0.30, 16384, 131072)`.
- Explicit config overrides:
  - `tools.exec.max_output_chars` (int, default `0` meaning use dynamic budget; when `> 0` caps foreground `exec` inline output chars).
  - `tools.read_file.max_lines` (int, default `0` meaning keep existing behavior/budget; when `> 0` caps default lines returned when caller omits `max_lines`).
- When an output exceeds the budget:
  - Write the complete UTF-8 output to `<workspace>/.artifacts/tool-<timestamp>-<shortid>.txt` (create directory lazily with mode `0700`, file mode `0600`).
  - Format the inline result with head (~60% of budget) + truncation notice containing total bytes, line count, and relative artifact path + tail (~40% of budget), trimmed cleanly on UTF-8 rune and newline boundaries where possible.
  - If writing the artifact fails (e.g. read-only workspace), still return the head+tail truncated text and note the spill failure without failing the tool call.

### D2: ANSI escape stripping (`pkg/tools/shell_env.go`)
- Strip CSI/OSC ANSI escape sequences from foreground `exec` stdout/stderr before budget truncation and artifact spill.
- Keep the regex compiled once at package init and avoid altering binary/control characters outside ANSI sequences (preserve `\n`, `\t`).

### D3: Non-error `exitNote` for foreground `exec`
- When a foreground Unix command exits with code `1`, inspect the leading executable name (after stripping leading env assignments or path prefixes) of a simple non-piped or final command:
  - `grep` / `rg` → `note: exit code 1 means no matches found (not a command error)`
  - `diff` → `note: exit code 1 means files differ (not a command error)`
  - `test` / `[` → `note: exit code 1 means condition evaluated to false (not a command error)`
- Append the note on its own line in the tool result without turning the result into a hard error failure.

### D4: Persistent `cwd` across foreground `exec` calls (Unix)
- Maintain an in-memory map keyed by session key (`tools.ToolSessionKey(ctx)`) storing the last resolved working directory for that session (initialized lazily from `t.workingDir`).
- When executing a foreground Unix command without an explicit `cwd` argument, wrap the invocation to print a unique marker followed by `pwd -P` after the command completes (preserving the command's exit status).
- Parse and strip the marker line before returning output to the LLM.
- If the reported directory differs from the previous session `cwd`, re-validate it against `restrictToWorkspace` and `allowedPathPatterns` before updating the session map; if it escaped the workspace, keep the previous `cwd` and log a warning.
- Windows continues using the explicit/default `cwd` without the Unix `pwd -P` marker.

### D5: Sanitized child environment (`pkg/tools/shell_env.go`)
- Build `cmd.Env` from an explicit allowlist of non-secret runtime variables (`PATH`, `HOME`, `USER`, `LOGNAME`, `SHELL`, `LANG`, `LC_*`, `TERM`, `TMPDIR`, `TMP`, `TEMP`, `TZ`, `XDG_*`, `GOPATH`, `GOMODCACHE`, `GOCACHE`, `CARGO_HOME`, `RUSTUP_HOME`, `NODE_ENV`, `SSL_CERT_FILE`, `SSL_CERT_DIR`, `HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY`, `http_proxy`, `https_proxy`, `no_proxy`).
- Never pass variables whose names contain secret indicators (`KEY`, `TOKEN`, `SECRET`, `PASSWORD`, `PASSWD`, `CREDENTIAL`, `API_KEY`, `AUTH`, `COOKIE`, `DSN`) unless explicitly required (none in the default allowlist).
- Preserve `PWD` matching the resolved `cmd.Dir`.

### D6: Telegram group trigger pre-filter (`pkg/channels/telegram/telegram.go`)
- In `handleMessages`, for non-private chats (`message.Chat.Type != "private"`), extract the lightweight text/caption candidates directly from `messages` *without* calling `downloadPhoto` / `downloadFile` / `storeMedia`.
- Evaluate `c.isBotMentioned(message)` and `c.ShouldRespondInGroup(isMentioned, previewText)` first.
- If `!respond`, return `nil` immediately — zero attachment downloads and zero `quotedTelegramMediaRefs` calls.
- Media-only group messages (no text/caption) still pass through `ShouldRespondInGroup` using `"[media only]"` or mention metadata; if the channel config requires a mention and none is present, they are skipped without downloading the attachment.

### D7: Append-only usage ledger (`pkg/usage`)
- File location: `<stateDir>/usage.jsonl` (adjacent to `token_budget.json`).
- One JSON object per line (`Record`):
  - `ts` (RFC3339 UTC timestamp)
  - `session_key` (string)
  - `channel` (string, optional)
  - `model` (string)
  - `prompt_tokens` (int)
  - `completion_tokens` (int)
  - `reasoning_tokens` (int — always included in output token totals for reporting/cost)
  - `cached_input_tokens` (int, optional)
  - `estimated_cost_usd` (float64, optional, `0` if model pricing is unknown)
- Writes are serialized with a mutex and opened with `O_CREATE|O_APPEND|O_WRONLY` (`0600`).
- Read/aggregation helpers skip malformed lines silently (matching `pkg/sessionnotes` resilience) and support:
  - `SummarizeSession(path, sessionKey)` for `/usage` (`/cost`),
  - `SummarizeWindow(path, since)` for `picoclaw usage --days N`.
- Pricing lookup uses a small built-in table for common model prefixes and returns `0` (not an error) when unknown; callers display tokens cleanly even without cost data.

### D8: `/usage` command and `picoclaw usage` CLI
- `pkg/commands/cmd_usage.go`: register built-in command `usage` with alias `cost`. Reads the current session key from `Runtime`, queries `pkg/usage.SummarizeSession`, and formats prompt / output (including reasoning) / cache hit tokens, per-model breakdown, and estimated cost (when > 0).
- `cmd/picoclaw/internal/usage/`: register Cobra subcommand `picoclaw usage` with `--days` (default `7`) and `--json` flags. Reads `<stateDir>/usage.jsonl` via config path helper and prints a concise table or JSON summary.

## Risks / Trade-offs

- **Risk: Persistent `cwd` marker interfering with shell syntax (`&&`, trailing comments, or `exit`).**
  - Mitigation: wrap the command in a subshell/group with a newline before the marker (`{ <cmd>\n}; __pc_rc=$?; printf '\n<marker>%s\n' "$(pwd -P)"; exit $__pc_rc`), use a non-printable or randomized marker per call, and always strip only the trailing marker line.
- **Risk: `exec` child env allowlist breaks a niche local CLI tool relying on a custom env var.**
  - Mitigation: keep common toolchain vars (`PATH`, `HOME`, `XDG_*`, Go/Rust/Node cache vars, proxy vars, `SSL_CERT_FILE`) in the allowlist and document the behavior in `docs/reference/tools_configuration.md`.
- **Risk: Usage ledger file grows over months of heavy use.**
  - Mitigation: one compact JSONL line per turn (~180 bytes); 10,000 turns is ~1.8 MB. Document simple manual rotation if needed; no background compaction daemon.
- **Risk: `picoclaw-eoj.2` and `picoclaw-eoj.1` both edit `pkg/tools/shell.go`.**
  - Mitigation: enforce `picoclaw-eoj.2 -> picoclaw-eoj.1` dependency in `sbeads` so they land in strict sequence.

## Migration Plan

1. Zero breaking config changes; existing configs continue running unchanged.
2. Users can optionally tune `tools.exec.max_output_chars` and `tools.read_file.max_lines`.
3. Rollback is a simple git revert per atomic bead commit; `.artifacts/` and `usage.jsonl` are purely additive files that older binaries ignore.
