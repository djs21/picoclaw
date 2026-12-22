## 0. Tracker and workflow mapping

Every group below maps 1:1 to one `sbeads` task under epic `picoclaw-eoj` and equals one atomic commit (per root `AGENTS.md`). Do not renumber.

Epic: `picoclaw-eoj` — Lean context budget, exec UX, Telegram pre-filter, and usage ledger (openspec `lean-context-exec-usage`).

| Group | Bead | Scope | Depends on |
|---|---|---|---|
| 1 | `picoclaw-eoj.1` | Tool-result budget, `.artifacts/` spill, head+tail truncation | — |
| 2 | `picoclaw-eoj.2` | Exec UX bundle (ANSI strip, `exitNote`, sanitized env, persistent `cwd`) | `picoclaw-eoj.1` |
| 3 | `picoclaw-eoj.3` | Telegram group trigger pre-filter before attachment download | — |
| 4 | `picoclaw-eoj.4` | Append-only token usage ledger (`pkg/usage`) and turn recording | — |
| 5 | `picoclaw-eoj.5` | Chat `/usage` (`/cost`) command and `picoclaw usage` CLI | `picoclaw-eoj.4` |
| 6 | `picoclaw-eoj.6` | Docs, DOX update, config example, and verification | `picoclaw-eoj.2`, `picoclaw-eoj.3`, `picoclaw-eoj.5` |

Claim each bead with `sbeads claim <id> --agent <name>` before editing and close with `sbeads close <id>` after its tests pass.

Reference specs:
- `openspec/changes/lean-context-exec-usage/specs/tool-result-budget/spec.md`
- `openspec/changes/lean-context-exec-usage/specs/exec-ux/spec.md`
- `openspec/changes/lean-context-exec-usage/specs/telegram-group-prefilter/spec.md`
- `openspec/changes/lean-context-exec-usage/specs/usage-ledger/spec.md`

Design decisions: `openspec/changes/lean-context-exec-usage/design.md` (D1..D8).

## 1. Tool-result budget, `.artifacts/` spill, and head+tail truncation (`picoclaw-eoj.1`)

- [ ] 1.1 Read `pkg/tools/AGENTS.md`, `pkg/tools/shell.go` (`runSync`), `pkg/tools/fs/filesystem.go` (`read_file`), and `pkg/config/config.go` (`ToolsConfig`).
- [ ] 1.2 Add `tools.exec.max_output_chars` and `tools.read_file.max_lines` config fields with zero-value defaults preserving dynamic behavior.
- [ ] 1.3 Create `pkg/tools/result_budget.go`: model context-window context helper, `ComputeResultBudget` (~15% per result clamped 4–64 KiB; ~30% per turn clamped 16–128 KiB), UTF-8-safe head+tail truncation, and `<workspace>/.artifacts/` spill writer (`0700`/`0600`) with graceful degradation on write failure.
- [ ] 1.4 Wire result budget + spill into foreground `exec` (`pkg/tools/shell.go`) and default line cap into `read_file` (`pkg/tools/fs/filesystem.go`).
- [ ] 1.5 Attach active model context window into tool execution context from `pkg/agent`.
- [ ] 1.6 Add unit tests covering dynamic clamps, fallback budget, explicit config overrides, artifact creation/permissions, head+tail preservation, and read-only spill fallback.
- [ ] 1.7 Verify: `go test -tags stdjson ./pkg/tools/... ./pkg/config/... ./pkg/agent/...`.
- Suggested commit: `feat(tools): add model-aware result budget and artifact spill`

## 2. Exec UX bundle (`picoclaw-eoj.2`)

- [ ] 2.1 Create `pkg/tools/shell_env.go`: compiled ANSI escape stripper (CSI/OSC, preserving `\n`/`\t`), `exitNote` classifier for exit code `1` (`grep`, `rg`, `diff`, `test`, `[`), and allowlisted `sanitizedExecEnv` builder omitting secret-named vars.
- [ ] 2.2 Wire ANSI stripping, `exitNote` annotation, and `cmd.Env = sanitizedExecEnv(...)` into `ExecTool.runSync` in `pkg/tools/shell.go`.
- [ ] 2.3 Add per-session persistent `cwd` tracking for foreground Unix `exec` calls via `pwd -P` marker (strip marker line, preserve exit status, re-validate against `restrictToWorkspace` and `allowedPathPatterns`).
- [ ] 2.4 Add unit tests covering ANSI stripping, `exitNote` messages, secret env exclusion, allowlisted env retention, persistent `cwd` across turns, marker stripping, and workspace-escape rejection.
- [ ] 2.5 Verify: `go test -tags stdjson ./pkg/tools/...`.
- Suggested commit: `feat(exec): strip ANSI, add exitNote, sanitize env, and persist cwd`

## 3. Telegram group trigger pre-filter (`picoclaw-eoj.3`)

- [ ] 3.1 Read `pkg/channels/AGENTS.md` and `pkg/channels/telegram/telegram.go` (`handleMessages`, `collectTelegramMessageParts`, `quotedTelegramMediaRefs`).
- [ ] 3.2 Extract lightweight text/caption preview from incoming Telegram messages without triggering downloads, and run `isBotMentioned` + `ShouldRespondInGroup` before calling `collectTelegramMessageParts` or `quotedTelegramMediaRefs` in non-private chats.
- [ ] 3.3 Handle media-only group messages consistently (`[media only]` / mention metadata) so un-triggered group media is never downloaded while private chats remain unchanged.
- [ ] 3.4 Add unit tests verifying ignored group media messages perform zero downloads, triggered group messages still download media, and private chats bypass the group filter.
- [ ] 3.5 Verify: `go test -tags stdjson ./pkg/channels/telegram/...`.
- Suggested commit: `feat(telegram): filter group triggers before downloading attachments`

## 4. Append-only token usage ledger (`picoclaw-eoj.4`)

- [ ] 4.1 Read `pkg/agent/token_budget.go` and provider usage structs under `pkg/providers/`.
- [ ] 4.2 Create pure-Go `pkg/usage` package: `Record` struct, mutex-serialized `Append` (`O_CREATE|O_APPEND|O_WRONLY`, `0600`), resilient reader skipping malformed lines, `SummarizeSession`, `SummarizeWindow`, and small built-in model cost table (reasoning tokens counted as output).
- [ ] 4.3 Wire `pkg/usage` recording into `pkg/agent` after provider calls (alongside `TokenBudgetTracker`, leaving daily budget checks unchanged).
- [ ] 4.4 Add unit tests for append/load, malformed line skipping, reasoning-as-output totals, cache breakdown, unknown-model zero cost, and missing-ledger handling.
- [ ] 4.5 Verify: `go test -tags stdjson ./pkg/usage/... ./pkg/agent/...`.
- Suggested commit: `feat(usage): add append-only token usage ledger and turn recording`

## 5. Chat `/usage` command and `picoclaw usage` CLI (`picoclaw-eoj.5`)

- [ ] 5.1 Read `pkg/commands/builtin.go`, `pkg/commands/cmd_context.go`, `pkg/commands/runtime.go`, and `cmd/picoclaw/main.go`.
- [ ] 5.2 Add `pkg/commands/cmd_usage.go` implementing `/usage` (alias `/cost`) using `pkg/usage.SummarizeSession` and register it in `BuiltinDefinitions()`.
- [ ] 5.3 Add `cmd/picoclaw/internal/usage/` implementing `picoclaw usage --days N [--json]` using `pkg/usage.SummarizeWindow` and register it in `cmd/picoclaw/main.go`.
- [ ] 5.4 Add unit tests for `/usage` and `/cost` (with data and empty ledger) and `picoclaw usage` CLI formatting and `--json` output.
- [ ] 5.5 Verify: `go test -tags stdjson ./pkg/commands/... ./cmd/picoclaw/...`.
- Suggested commit: `feat(usage): add /usage command and picoclaw usage CLI`

## 6. Docs, DOX update, config example, and verification (`picoclaw-eoj.6`)

- [ ] 6.1 Update `config/config.example.json` with `tools.exec.max_output_chars` and `tools.read_file.max_lines`.
- [ ] 6.2 Update `docs/guides/configuration.md` and `docs/reference/tools_configuration.md` documenting tool-result budgets, `.artifacts/` spill, `exec` UX changes (including sanitized env), Telegram group pre-filter, `/usage` (`/cost`), and `picoclaw usage --days`.
- [ ] 6.3 Update owning `AGENTS.md` files (`pkg/AGENTS.md`, `pkg/tools/AGENTS.md`, `pkg/channels/AGENTS.md`, `pkg/agent/AGENTS.md`, `cmd/picoclaw/internal/AGENTS.md`).
- [ ] 6.4 Run full verification: `go build -tags stdjson ./...`, core tests, web tests, and `openspec validate lean-context-exec-usage`.
- Suggested commit: `docs: document result budget, exec UX, telegram pre-filter, and usage ledger`
