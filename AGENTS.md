# Project Instructions

## Task Tracking with sbeads

This repository uses sbeads for lightweight, dependency-aware local issue tracking and multi-agent coordination.

- **Check ready tasks**: Run `sbeads ready` to view unblocked tasks.
- **Claim a task**: Run `sbeads claim <id> --agent <name>` before working.
- **Release a claim**: Run `sbeads unclaim <id>` if aborted or blocked.
- **Inspect details**: Run `sbeads show <id>` to view computed status and dependency edges.
- **Close completed work**: Run `sbeads close <id>` after tests pass.
- **Mutations & safety**: Use `sbeads update`, `sbeads reopen`, `sbeads delete`, and `sbeads dep add/rm`. Never modify database SQLite files directly.

## Build and Test

- **Never force the toolchain.** `go.mod` pins the language version, and the Go
  command resolves the matching toolchain itself (distro Go 1.24 + `go.mod` 1.25
  means Go downloads the newer toolchain). Do not reintroduce
  `GOTOOLCHAIN=local` in the Makefile or scripts; that only produces
  `go.mod requires go >= ...` failures on distro Go packages.
- **Build tags matter.** `make` targets pass `-tags stdjson`. Use the Makefile,
  or pass `-tags stdjson` explicitly when running `go` commands.
- **Core suite** (mirrors `make test`, web packages excluded on purpose):

  ```bash
  go build -tags stdjson ./...
  go test -tags stdjson $(go list ./... | grep -v "github.com/sipeed/picoclaw/web/")
  go test -tags stdjson $(go list ./... | grep "picoclaw/web/")
  ```

- **Frontend** lives in `web/frontend` and needs `pnpm install` before
  `pnpm lint`. Locale files under `web/frontend/src/i18n/locales/` must stay
  valid JSON; they are checked by parsing, not by ESLint.
- **Binary install**: `make install` writes to `$INSTALL_PREFIX/bin/picoclaw`
  (default `~/.local/bin`). Skills embedded from `workspace/` are only copied
  into `~/.picoclaw/workspace/` at onboarding, so removing a builtin skill also
  requires deleting the stale copy in the live workspace (`make install` does
  not prune it).

## Tool and Workspace Sources of Truth

- `workspace/` at the repository root is embedded into the binary
  (`onboard_workspace_embed.go`) and is the only tracked source of builtin
  skills, prompts, and workspace templates. There is no second copy under
  `cmd/` to update.
- The builtin tool set is defined in code: `pkg/agent/agent_init.go`
  (`registerSharedTools`) and the per-tool packages under `pkg/tools/`. The
  dashboard catalog in `web/backend/api/tools.go` must list the same tools.
- Removing a tool is a cross-cutting change: tool package, registration, config
  fields and defaults, `config/config.example.json`, dashboard catalog and its
  tests, `workspace/skills/` docs, `docs/`, and any i18n reason codes. Follow
  commit `d3ba5737` (i2c/spi/serial prune) as the reference shape.

## Fork-Specific Surface

This repository is a downstream fork of Sipeed PicoClaw with its own release
versioning and fork-specific features that upstream documentation does not
describe.

- **Versioning**: the binary version comes from `git describe --tags --always --dirty`
  via Makefile ldflags (`pkg/config.Version`); never hardcode a version in Go.
  Cut a release with an annotated tag `vX.Y.Z` (`git tag -a vX.Y.Z -m "Release vX.Y.Z"`)
  on the target commit before `make build`/`make install`. Published tags are immutable;
  cut a new tag for follow-up releases.
- **Fork features** that must stay documented in `README.md`, `docs/`, and the
  owning package AGENTS files:
  - curated bounded workspace memory: `pkg/agentmemory`, `pkg/tools/memory.go`,
    `memory.max_chars` / `memory.user_max_chars`, `tools.memory.enabled`, and the
    `edit_file` managed-path guard;
  - opt-in `"notebook"` context manager: `pkg/sessionnotes`,
    `pkg/agent/context_notebook.go`, `pkg/agent/notebook_observer.go`, sidecar
    `<session base>.notebook.jsonl`, and `vcc_recall` observation-id lookup;
  - lean context & `exec` UX: `pkg/tools/result_budget.go` (`<workspace>/.artifacts/`
    spill, `tools.exec.max_output_chars`, `tools.read_file.max_lines`),
    `pkg/tools/shell_env.go` (ANSI strip, `exitNote`, sanitized env, persistent
    Unix `cwd`), and Telegram group trigger pre-filter before attachment download;
  - append-only usage ledger: `pkg/usage` (`state/usage.jsonl`), OpenAI-compat
    `cached_tokens` / `reasoning_tokens` parsing (`protocoltypes.UsageInfo`,
    `usageRecordFromInfo` without reasoning double-counting), chat `/usage`
    (`/cost`), and `picoclaw usage --days` CLI;
  - AST `exec` security & approval: `pkg/tools/shell_ast.go` (`mvdan.cc/sh/v3 v3.15.0`,
    `rm`/`rmdir`/`unlink`/`shred` as `RiskHighRisk`, `allNonSafeCallsMatchCustomAllow`,
    `ASTClassification.Executable` targeting for `Always` TTL grants),
    `pkg/tools/exec_approval.go` (`tools.exec.unknown_command_policy` with AST checks
    enforced in both `"ask"` and `"block"` modes, `approval_timeout_seconds`,
    `approval_always_scope`, `approval_always_ttl_minutes`), Telegram HTML
    inline approval card (`pkg/channels/telegram/approval.go`), and 16-call
    sliding-window denial detector (`pkg/agent/tool_loop.go`);
  - `v0.9.0` hardening & search: opt-in `bwrap` `exec` sandbox (`pkg/tools/bwrap_sandbox.go`,
    `tools.exec.sandbox`: `"none"` default / `"bwrap"`), secret-file isolation
    (`pkg/tools/secret_guard.go`, `IsSecretPath`), pure-Go `grep_search`
    (`pkg/tools/fs/grep_search.go`), workspace TTL cleanup
    (`pkg/tools/workspace_cleanup.go`, `PruneWorkspaceScratch` run at agent startup in
    `pkg/agent/instance.go`), parallel read-only tool batch execution
    (`pkg/agent/parallel_tools.go`, wired into `pkg/agent/pipeline_execute.go`),
    non-local URL-template/regex/root-literal false-positive filter in `guardCommand`
    (`pkg/tools/shell.go`, `isNonLocalPathLiteralAST`), and default
    `tools.cron.allow_command = false` (`pkg/config/defaults.go`);
  - `v0.9.3` structured logger redaction: `pkg/logger/logger.go` (`logMessage` and
    `appendFields`) redacts message strings, `error` values, and string fields via
    `pkg/redact.Text` alongside `pkg/logger/logger_3rd_party.go`.
  - `v0.9.4` Pico `no_reply` & quiet disconnect handling: `payload.no_reply` on `/pico/ws`
    (`pkg/channels/pico`, `pkg/channels/base.go`, `pkg/agent/`) suppresses origin
    indicators, streaming, interim frames, and origin replies/errors while preserving
    external `message` tool calls; `channels.ErrNoActiveConnections` (`pkg/channels/errors.go`,
    `pkg/channels/manager.go`, `pkg/channels/events.go`) downgrades disconnected Pico
    session drops to 60s-throttled warnings + debug logs/events.
  - `v0.9.5` AST-first `exec` guard, `bwrap` hardening & loop-stop reporting (`exec-guard-and-bwrap`):
    conservative quoted heredoc masking (`pkg/tools/shell_heredoc.go`, full pipeline
    evaluation, no `CmdSubst` masking, unsafe `sed`/`sort`/`rg` rejection), inline-eval
    `RiskUnknown` detection (`python`/`python3 -c`/combined flags/heredoc,
    `node -e`/`--eval`/`-p`/`--print`/combined flags/heredoc), unconditional
    `hardlineDenyPatterns` and `selfProtectionHardlinePatterns`, AST-first single-parse
    workspace path guard (`CallExpr.Args`/`Assigns`, `WordIter`, `TestClause`, redirects,
    unmasked heredocs, interpreter scripts, Windows `maskedCmd` expansion), pipe-to-shell
    + AST `eval`/shell-sink enforcement in `guardCommand`, conditional file-tools hint in
    `ExecTool.Description()`, minimal `bwrap` read-only system allowlist (no
    `--ro-bind / /`) with canonical symlink/`~/` resolution, `tools.exec.sandbox_ro_binds`
    / `sandbox_rw_binds` synced to `guardCommand`, fail-closed `ProbeBwrapSandbox`,
    `background=true` `bwrap`/probe parity (non-PTY; `pty=true` rejected under `bwrap`),
    and `loopActionStop` `finalContent` propagation with mid-batch `tool_call_id`
    placeholders, typed `denialKind`, and UTF-8-safe `deniedToolStopMessage`.
- Upstream website and docs links are upstream references only; local `docs/` and
  package AGENTS files are authoritative for fork behavior.

## Workflow Conventions

- One sbeads task equals one atomic commit. Claim before editing, close after
  the suite passes, and keep history and docs in the same commit as the change
  they describe.
- Prefer test-first: write the failing test, make it pass, then refactor.
- Verify with real commands before claiming done. Report the command and its
  result rather than assumptions; a grep that finds nothing is evidence, an
  unrun grep is not.
- Keep replies in Indonesian for this repository's own sessions. Documentation is
  English-only: one canonical file per document, no localized variants.

---

# DOX framework

- DOX is highly performant AGENTS.md hierarchy installed here
- Agent must follow DOX instructions across any edits

## Core Contract

- AGENTS.md files are binding work contracts for their subtrees
- Work products, source materials, instructions, records, assets, and durable docs must stay understandable from the nearest applicable AGENTS.md plus every parent AGENTS.md above it

## Read Before Editing

1. Read the root AGENTS.md
2. Identify every file or folder you expect to touch
3. Walk from the repository root to each target path
4. Read every AGENTS.md found along each route
5. If a parent AGENTS.md lists a child AGENTS.md whose scope contains the path, read that child and continue from there
6. Use the nearest AGENTS.md as the local contract and parent docs for repo-wide rules
7. If docs conflict, the closer doc controls local work details, but no child doc may weaken DOX

Do not rely on memory. Re-read the applicable DOX chain in the current session before editing.

## Update After Editing

Every meaningful change requires a DOX pass before the task is done.

Update the closest owning AGENTS.md when a change affects:

- purpose, scope, ownership, or responsibilities
- durable structure, contracts, workflows, or operating rules
- required inputs, outputs, permissions, constraints, side effects, or artifacts
- user preferences about behavior, communication, process, organization, or quality
- AGENTS.md creation, deletion, move, rename, or index contents

Update parent docs when parent-level structure, ownership, workflow, or child index changes. Update child docs when parent changes alter local rules. Remove stale or contradictory text immediately. Small edits that do not change behavior or contracts may leave docs unchanged, but the DOX pass still must happen.

## Hierarchy

- Root AGENTS.md is the DOX rail: project-wide instructions, global preferences, durable workflow rules, and the top-level Child DOX Index
- Child AGENTS.md files own domain-specific instructions and their own Child DOX Index
- Each parent explains what its direct children cover and what stays owned by the parent
- The closer a doc is to the work, the more specific and practical it must be

## Child Doc Shape

- Create a child AGENTS.md when a folder becomes a durable boundary with its own purpose, rules, responsibilities, workflow, materials, or quality standards
- Work Guidance must reflect the current standards of the project or user instructions; if there are no specific standards or instructions yet, leave it empty
- Verification must reflect an existing check; if no verification framework exists yet, leave it empty and update it when one exists

Default section order:
- Purpose
- Ownership
- Local Contracts
- Work Guidance
- Verification
- Child DOX Index

## Style

- Keep docs concise, current, and operational
- Document stable contracts, not diary entries
- Put broad rules in parent docs and concrete details in child docs
- Prefer direct bullets with explicit names
- Do not duplicate rules across many files unless each scope needs a local version
- Delete stale notes instead of explaining history
- Trim obvious statements, repeated rules, misplaced detail, and warnings for risks that no longer exist

## Closeout

1. Re-check changed paths against the DOX chain
2. Update nearest owning docs and any affected parents or children
3. Refresh every affected Child DOX Index
4. Remove stale or contradictory text
5. Run existing verification when relevant
6. Report any docs intentionally left unchanged and why

## User Preferences

When the user requests a durable behavior change, record it here or in the relevant child AGENTS.md

- Prefer dedicated tools over shell: use the file read/write/edit tools for
  files and reserve `bash` for commands (build, tests, `git`, `sbeads`,
  `openspec`, `orcflow`).
- Approval/permission dialogs in orc-spawned worker panes are answered by the
  orc/orchestrator (narrowest grant), not by the human. See
  `workflow/AGENTS.md` for the scope of that delegation.

## Child DOX Index

Direct child AGENTS.md files:
- `cmd/AGENTS.md` — Go entry points: `picoclaw` binary and `membench` benchmark.
- `pkg/AGENTS.md` — Go library packages under `pkg/`.
- `web/AGENTS.md` — Dashboard backend (`web/backend`) and frontend (`web/frontend`).
- `docs/AGENTS.md` — Project documentation (English-only).
- `workspace/AGENTS.md` — Embedded builtin skills, prompts, and workspace templates.
- `scripts/AGENTS.md` — Repo tooling scripts (build, lint, integration tests).
- `workflow/AGENTS.md` — orcflow policy, workflow phases, and order templates.

Owned by root (not delegated to a child):
- sbeads task tracking; build/test toolchain rules (Go toolchain, `-tags stdjson`);
  top-level repo files (`go.mod`, `Makefile`, `README.md`, `ROADMAP.md`,
  `CONTRIBUTING.md`); `config/`, `docker/`, `assets/`, `examples/`,
  `integration/`, `.github/`, `.sbeads/`.

<!-- orcflow:begin scope=picoclaw version=1 hash=sha256:ecfcb51cf43f159f -->
## Orc contract (generated — do not hand-edit inside this block)

1. Bootstrap: `orcflow doctor && orcmail doctor`. Selain `SIAP`: berhenti dan lapor, jangan lanjut.
2. Tugas berikutnya: `orcflow next` — jangan menebak. Worker: `orcflow next --as worker`.
3. Tool yang wajib dipakai:
   - `orcflow` (wajib): jadwal, verifikasi acceptance, gerbang, status — contoh `orcflow next`
   - `orcmail` (wajib): order, report, ask, deal, inbox — contoh `orcmail report "[bead] hasil" --file laporan.md`
   - `orcinit` (opsional): jadikan pane ini Orc/pekerja dan tulis kontrak AGENTS.md — contoh `orcinit orc pig`
   - `sbeads` (opsional): tracker bead (kalau policy memilih sbeads) — contoh `sbeads ready`
   - `herdr` (opsional): pane, agen, liveness — contoh `herdr agent list`
4. Larangan untuk repo INI:
   - jangan menutup bead sendiri; penutup menurut policy: orcflow (`orcmail ask` bila perlu)
   - commit oleh: orc — jangan commit di luar itu
   - jangan push
   - jangan menyentuh berkas database tracker langsung; semua mutasi lewat CLI-nya
   - jangan menunggu dengan loop `sleep`; akhiri giliran
5. Report: subjek diawali `[<bead>]`, akhiri giliran setelah melapor; dilarang menunggu dengan `sleep`.
   Scope: `picoclaw` — `export ORCMAIL_SCOPE=picoclaw`.
<!-- orcflow:end -->
