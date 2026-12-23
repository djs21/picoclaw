## Why

This fork (`v0.7.0.1`) deliberately stays lean and focused on context-window efficiency with `-tags stdjson` and minimal runtime dependencies. Recent audits of `afjcjsbx/picoclaw` and our own live logs revealed four concrete, high-ROI improvements that still fit this direction without adding heavy dependencies or external services:

1. Oversized tool outputs (`exec`, `read_file`) enter the conversation context verbatim, burning tokens and accelerating compaction.
2. Foreground `exec` calls lose working directory across turns, expose raw ANSI color sequences, inherit an overly broad host environment, and report normal non-zero exit codes (`grep`/`rg`/`diff`/`test` exit `1`) without clarifying they are not execution failures.
3. In Telegram group chats (`pkg/channels/telegram/telegram.go`), `handleMessages` downloads every message attachment via `collectTelegramMessageParts` *before* checking `ShouldRespondInGroup`, wasting bandwidth, temp disk, and RAM on ignored messages.
4. `TokenBudgetTracker` (`pkg/agent/token_budget.go`) only enforces daily session/sender caps; there is no append-only usage ledger, per-session `/usage` chat command, or `picoclaw usage --days` CLI breakdown by model and input cache.

## What Changes

- **Model-aware tool-result budget & artifact spill**:
  - Clamp inline tool outputs dynamically from the active model context window (~15% per result, clamped to 4–64 KiB; ~30% per-turn target, clamped to 16–128 KiB), with explicit overrides via `tools.exec.max_output_chars` and `tools.read_file.max_lines`.
  - Spill oversized outputs to `<workspace>/.artifacts/` and return a head+tail truncated preview referencing the saved artifact path so the model can inspect specific lines via `read_file` or `grep`.
- **Foreground `exec` UX bundle**:
  - Strip ANSI escape sequences from foreground `exec` output before returning it to the LLM.
  - Append a concise non-error `exitNote` when `grep`/`rg` exits `1` (no matches), `diff` exits `1` (files differ), or `test`/`[` exits `1` (false).
  - Track persistent `cwd` across foreground `exec` calls per session using a Unix `pwd -P` marker (validated against `restrictToWorkspace` / `allowedPathPatterns`).
  - Sanitize the child process environment for `exec` subprocesses, dropping sensitive host variables by default while preserving essential runtime variables (`PATH`, `HOME`, `LANG`, `TERM`, `TMPDIR`, etc.).
- **Telegram group trigger pre-filter**:
  - Move group mention/reply and `ShouldRespondInGroup` evaluation *ahead* of `collectTelegramMessageParts` and quoted-media downloads in `pkg/channels/telegram/telegram.go` so ignored group messages perform zero attachment downloads.
- **Append-only token usage ledger & reporting**:
  - Add pure-Go package `pkg/usage` backed by an append-only JSONL ledger under the state directory, recording timestamp, session key, channel, model, prompt tokens, completion tokens, reasoning tokens (counted as output), cached input tokens, and optional estimated cost.
  - Wire recording into `pkg/agent` after provider calls (alongside the existing `TokenBudgetTracker`, without altering daily budget cap behavior).
  - Add built-in `/usage` chat command (alias `/cost`) in `pkg/commands` reporting the current session breakdown by model and input cache.
  - Add `picoclaw usage --days` CLI subcommand under `cmd/picoclaw/internal/usage`.

No breaking changes: existing configs remain valid with safe defaults, no new third-party dependencies are added, and builds remain pure Go with `-tags stdjson`. Out of scope for this change: Web UI Usage dashboard page (`GET /api/usage` histogram), interactive AST exec approval, external memory MCP plugins, background `exec` rolling-window artifact streaming, and `pkg/backup`.

## Capabilities

### New Capabilities

- `tool-result-budget`: model-aware inline byte budgets per tool result and per turn, head+tail truncation, `<workspace>/.artifacts/` spill files, and `tools.exec.max_output_chars` / `tools.read_file.max_lines` overrides.
- `exec-ux`: foreground `exec` ANSI stripping, non-error `exitNote` annotations, persistent per-session `cwd` via Unix `pwd -P` marker, and sanitized child environment.
- `telegram-group-prefilter`: evaluate group mention and trigger filters in Telegram `handleMessages` before downloading message or quoted-reply attachments.
- `usage-ledger`: append-only JSONL token/cost ledger (`pkg/usage`), turn-completion recording in `pkg/agent`, chat `/usage` (`/cost`) command, and `picoclaw usage --days` CLI.

### Modified Capabilities

(none — all four capabilities are additive and leave existing `vcc-context-manager`, `vcc-recall`, `agent-memory`, and `session-notebook` contracts unchanged.)

## Impact

- **Code**: `pkg/tools/result_budget.go`, `pkg/tools/shell.go`, `pkg/tools/shell_env.go`, `pkg/tools/fs/filesystem.go`, `pkg/config/config.go`, `pkg/channels/telegram/telegram.go`, new `pkg/usage/`, `pkg/agent/` (turn recording & per-turn result budget context), `pkg/commands/cmd_usage.go` + `pkg/commands/builtin.go`, new `cmd/picoclaw/internal/usage/` + `cmd/picoclaw/main.go`.
- **Storage**: new `<workspace>/.artifacts/` directory for spilled oversized tool outputs; new append-only usage ledger `<stateDir>/usage.jsonl` alongside `state/token_budget.json`.
- **Docs/DOX**: `config/config.example.json`, `docs/guides/configuration.md`, `docs/reference/tools_configuration.md`, and owning `AGENTS.md` files (`pkg/AGENTS.md`, `pkg/tools/AGENTS.md`, `pkg/channels/AGENTS.md`, `pkg/agent/AGENTS.md`, `cmd/picoclaw/internal/AGENTS.md`).
- **Build**: pure Go, zero new external dependencies, `-tags stdjson`.
