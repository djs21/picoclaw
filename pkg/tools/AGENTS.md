# Project Instructions

## Purpose
Builtin tool packages (`cron`, `fs`, `integration`, `shell`, `spawn`, `subagent`,
`search`, `load_tool`, `normalization`, `validate`, `toolloop`, `shared`, ...)
and the tool registry.

## Ownership
Parent: `pkg/AGENTS.md`.

## Local Contracts
- Tool set must match `pkg/agent/agent_init.go` registration and the dashboard
  catalog in `web/backend/api/tools.go`.
- Removing a tool is cross-cutting: tool package, registration, config fields
  and defaults, `config/config.example.json`, dashboard catalog and its tests,
  `workspace/skills/` docs, `docs/`, and any i18n reason codes.
- `message` distinguishes confirmed text delivery from queue acceptance and
  reports partial delivery as an error without advising a full resend.
- Media type decisions must mirror `inferMediaType` in
  `pkg/agent/agent_utils.go`: SVG (`image/svg*` or `.svg`) is sent as `file`,
  never `image`, because raster-only endpoints such as Telegram `SendPhoto`
  reject vectors. `normalizeMessageMediaType` in
  `pkg/tools/integration/message.go` re-implements this rule and must not
  drift; an explicit `media[].type` hint overrides detection. Delegation from
  `pkg/tools` to `pkg/agent` is impossible (import cycle) — move shared helpers
  down instead.
- Enabled is not visible. With `tools.lazy_loading.enabled`, non-core tools are
  registered through `RegisterHidden` and their schemas are dropped from the
  provider payload while the names stay callable. `tool_describe`
  (`pkg/tools/tool_describe.go`) is registered alongside `load_tool` and
  `tool_search_tool_regex` to reload parameter schemas for up to 8 exact
  deferred tool names after compaction or argument-validation errors. A schema
  that is additionally gated by config (e.g. `message.file_path` exists only when
  `tools.message.media_enabled` is true) leaves the model unable to call the
  tool correctly, so document every such gate in `docs/`.
- Tools that need per-turn runtime state must read it from `context.Context`
  (`tools.ToolSessionKey` / `tools.WithToolSessionContext`), never from a
  session ID captured at construction or registration time.
- Tools that read session storage must use `memory.SessionFileBase` /
  `memory.SessionJSONLPath` so session filename rules have a single owner.
- `vcc_recall` is registered conditionally in `pkg/agent/instance.go` when
  `context_manager` is `vcc` or `notebook`, so it is excluded from the dashboard catalog in
  `web/backend/api/tools.go` and `IsToolEnabled`. Its `id` parameter validates a 12-lowercase-hex
  observation id and resolves it only in the current session's notebook sidecar, returning the
  observation plus exact `#N` source entries (missing/unparsable sources reported unavailable);
  existing transcript modes and the 50 KB output cap remain unchanged.
- `memory` (`pkg/tools/memory.go`) is registered per instance in
  `pkg/agent/instance.go` only when `tools.memory.enabled` and is catalog-listed
  (`web/backend/api/tools.go`, config key `memory`). While enabled, `edit_file`
  receives `WithProtectedPaths` for `<workspace>/memory/MEMORY.md` and
  `<workspace>/USER.md` and refuses every write mode on them; reads stay
  allowed and `exec` remains the documented escape hatch.
- Inline tool output budgeting (`pkg/tools/result_budget.go`) scales dynamically from
  `ToolContextWindow(ctx)` (~15% per result clamped 4–64 KiB; ~30% per turn clamped
  16–128 KiB), honors `tools.exec.max_output_chars` and `tools.read_file.max_lines`,
  spills oversized outputs to `<workspace>/.artifacts/` (`0700`/`0600`), and returns
  UTF-8-safe head+tail previews.
- Foreground `exec` UX (`pkg/tools/shell_env.go`, `pkg/tools/shell.go`) strips ANSI
  CSI/OSC escapes, appends non-error `exitNote` hints for `grep`/`rg`/`diff`/`test`/`[`
  exit code `1`, sanitizes child env via an allowlist omitting secret-named vars,
  persists per-session `cwd` on Unix via a stripped `pwd -P` marker (workspace-checked),
  and appends a conditional dedicated-file-tools hint (`read_file`, `edit_file`,
  `grep_search`) to `ExecTool.Description()` when enabled.
- Foreground `exec` starts its per-call `timeout` after approval and preserves
  earlier caller deadlines. Positive whole seconds are bounded by
  `tools.exec.max_timeout_seconds`; omission keeps the configured default.
  Explicit background runs must omit `timeout`.
- Shell AST risk classifier & approval (`pkg/tools/shell_ast.go`, `pkg/tools/shell_heredoc.go`,
  `pkg/tools/exec_approval.go`):
  uses pure-Go `mvdan.cc/sh/v3 v3.15.0` to classify commands (`RiskSafe`/`RiskUnknown`/
  `RiskHighRisk`/`RiskBlocked`), treat inline eval (`python`/`python3` `-c`/combined flags/
  heredoc, `node` `-e`/`--eval`/`-p`/`--print`/combined flags/heredoc; stopping at positional
  args, python `-m`, or node `-r`) as `RiskUnknown`, and normalize ANSI-C quotes, backslash
  escapes, and `$IFS`.
  `guardCommand` parses once (re-parsing only when masking alters text), runs
  `hardlineDenyPatterns` (including `rm -rf /*`, `rm -r -f /`, `rm --recursive --force /`)
  + `selfProtectionHardlinePatterns` (including `${HOME}/.picoclaw`) unconditionally, runs
  `customDenyPatterns` on raw text, masks quoted heredocs conservatively
  (`maskSafeQuotedHeredocsAST`: pure data consumers with safe pipe filters only, evaluating
  entire pipelines as a unit, never masking inside `CmdSubst`, and rejecting relative binaries
  plus unsafe `sort --compress-program`, `rg --pre`, and `sed -f`/`e`/`w` flags/commands)
  before `defaultDenyPatterns` (which keeps `| sh`, `| bash`, `curl|bash`, `wget|bash`),
  enforces AST `eval`/shell-sink checks on Unix when `denyPatterns` are enabled, runs
  `opaqueFallbackPatterns` (including `\beval\b` and `$(...)`) only when AST parsing fails
  or on Windows, expands `~`/PowerShell/CMD env vars into `maskedCmd` on Windows
  (`expandWindowsPaths`), and validates workspace path containment on Unix via AST
  `extractASTPathCandidatesFromAST` (`CallExpr.Args`/`Assigns`, `WordIter`, `TestClause`,
  redirects, `file://`/`file://localhost/`, unmasked heredoc bodies, recursive shell `-c`, and
  embedded path scans inside code-interpreter args without breaking `jq` filter literals),
  falling back to regex when parsing fails or on Windows.
  `tools.exec.unknown_command_policy` defaults to `"block"`; AST risk checks run in both
  `"ask"` and `"block"` modes (`allNonSafeCallsMatchCustomAllow` evaluates wrappers such as
  `cd X &&` / `timeout N` without bypassing `RiskBlocked` or mixed risky calls). `"ask"`
  requests interactive approval via `ApprovalRequester` with sender verification and
  `[10, 300]`s timeout, failing closed when no interactive channel is available; `Always`
  TTL grants target `ASTClassification.Executable` (offending executable, `RiskUnknown` only).
- `exec` isolation & workspace hygiene (`pkg/tools/bwrap_sandbox.go`,
  `pkg/tools/shared/secret_guard.go`, `pkg/tools/secret_guard.go`, `pkg/tools/workspace_cleanup.go`):
  `tools.exec.sandbox` defaults to `"none"` and supports opt-in `"bwrap"` Linux
  bubblewrap confinement using a minimal read-only system allowlist (no `--ro-bind / /`),
  canonical symlink-resolved `--bind <workspace> <workspace>` / `--chdir` and
  `--setenv HOME <workspace>`, optional `tools.exec.sandbox_ro_binds` / `sandbox_rw_binds`
  (`resolveExtraBindsWithPatterns`, expanding `~/` and symlinks, synced to `guardCommand`
  while still blocking `IsSecretPath`), a fail-closed startup canary probe
  (`ProbeBwrapSandbox`), and `background=true` parity in `executeRun`/`runBackground`
  (non-PTY wrapped in `bwrap` with `sanitizedExecEnv`; `pty=true` rejected under `bwrap`);
  `IsSecretPath` blocks known host secret paths (`.picoclaw/config.json`,
  `config.json.bak*`, `.picoclaw/.security.yml`, `.ssh`, `.gnupg`, `.aws`) across `exec`,
  `bwrap`, `read_file`, `list_dir`, `edit_file`, `load_image`, `grep_search`, and `message`
  media (including symlink targets and unrestricted/allowlisted paths);
  `isNonLocalPathLiteralAST` skips nonexistent printf URL templates
  (`%s`/`%d`/`%v`/`%q`), regex character classes (`[`/`]`), and non-redirect single-segment
  root literals (e.g. `/evaluate`) while keeping existing host paths, redirects, and
  `IsSecretPath` strictly blocked; `PruneWorkspaceScratch` prunes `tmp/` (7d) and
  `.artifacts/` (24h) at agent startup (`pkg/agent/instance.go`).
- `grep_search` (`pkg/tools/fs/grep_search.go`) is a pure-Go regex file search
  tool registered alongside `list_dir` in `pkg/agent/instance.go` (shares
  `readRestrict` and `allowReadPaths`). Missing explicit paths, broken/escaping
  symlinks, and cancellation are errors; explicit allowed symlinks are resolved safely;
  unreadable or oversized inputs report incomplete results; long matches truncate on a
  UTF-8 rune boundary.
- `ReadFileLinesTool` (`pkg/tools/fs/filesystem.go`) trims mid-line byte truncation on a
  UTF-8 rune boundary (`trimIncompleteUTF8Tail`).
- `DuckDuckGoSearchProvider` (`pkg/tools/integration/web.go`) returns non-200 HTTP
  statuses as provider errors (with bounded response reads) and decodes `uddg` redirect
  URLs cleanly; `WebFetchTool` truncates previews on a UTF-8 rune boundary.
- `encodeKeyToken` (`pkg/tools/shell.go`) validates modifier token length (`c-`/`ctrl-`)
  before indexing characters.
- `tools.cron.allow_command` defaults to `false` in `pkg/config/defaults.go`.
- `CronTool.ExecuteJob` (`pkg/tools/cron.go`) returns `CronJobOutcome` separating
  `ExecutionErr` (including redacted failed-command details) from `NotificationStatus`
  (`"queued"`, `"skipped"`, `"error"`) and `NotificationErr` (via `msgBus.PublishOutbound`
  or `ResponseOutcomePublisher`), and `action: "run"` enforces `canAccessJob` and reports
  execution and notification status without treating queued outbound messages as confirmed
  channel delivery.

## Work Guidance

## Verification
`go test -tags stdjson ./pkg/tools/...`

## Child DOX Index
(none — `pkg/tools/fs`, `pkg/tools/integration`, `pkg/tools/shared` are owned
directly by this doc)
