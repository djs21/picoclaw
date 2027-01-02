# Project Instructions

## Purpose
Go library packages — the shared runtime and tooling used by `cmd/` and `web/`.
Includes agent core, builtin tools, chat channels, LLM providers, and utility
packages.

## Ownership
All `pkg/*` packages. Root owns `go.mod`, build tags, and the cross-cutting
tool-removal procedure (reference commit `d3ba5737`, i2c/spi/serial prune).

## Local Contracts
- Builtin tool set defined in `pkg/agent/agent_init.go` (`registerSharedTools`)
  and per-tool packages under `pkg/tools/`. The dashboard catalog in
  `web/backend/api/tools.go` must list the same tools.
- Workspace memory is bounded in `pkg/agentmemory`: `memory/MEMORY.md` and
  `USER.md` are `§`-delimited entry lists (defaults 2200 / 1375 runes) written
  only through the `memory` tool (`pkg/tools/memory.go`); legacy free-form files
  load as one entry without rewrite; each committed write backs up to
  `memory/.backups/` and appends `memory/memory_audit.jsonl`; screening and the
  `edit_file` path guard are guardrails, not security boundaries (`exec` is a
  documented escape hatch).
- Session notebook context (`pkg/sessionnotes`): opt-in `context_manager: "notebook"`
  stores append-only per-session observations in `<session base>.notebook.jsonl` (deterministic
  12-hex ids, source `#N` refs, shared screening, coverage frontier); `pkg/agent` renders them
  together with the deterministic VCC summary, and `vcc_recall` resolves observation ids to
  exact source entries. Existing `legacy`/`vcc` behavior stays unchanged.
- `pkg/redact` centralizes secret masking (exact registered credentials via
  `SetSecrets`, including JSON-escaped forms, plus heuristic token/header/URL/assignment
  patterns replaced with `[FILTERED]`). `config.LoadConfig` refreshes registered
  credentials via `RegisterRedactedSecrets()`, and `pkg/logger` (`logger.go`
  structured logs/fields and `logger_3rd_party.go` `maskSecrets`) redacts via `redact.Text`.
- `pkg/usage` provides an append-only JSONL token/cost ledger (`<stateDir>/usage.jsonl`,
  mode `0600`) with reasoning tokens counted as output, resilient malformed-line skipping,
  per-session (`SummarizeSession`) and window (`SummarizeWindow`) aggregation.
- `pkg/cron` (`service.go`) separates job execution outcomes (`lastStatus`, redacted `lastError`)
  from outbound notification outcomes via additive optional `CronJobState` fields
  (`lastNotificationStatus`: `"queued"` / `"skipped"` / `"error"`, redacted `lastNotificationError`),
  exposes `SetOnJobOutcome` alongside `SetOnJob`, and preserves existing schedules on both
  due-time runs and manual `RunJobNow` / `RunJobNowOutcome` runs without retrying failed notifications.
- Single Go module (`go.mod` at repo root). Plain `go build ./...` fails without
  `-tags stdjson`.
- Removing a tool is cross-cutting: tool package, registration, config fields
  and defaults, `config/config.example.json`, dashboard catalog and its tests,
  `workspace/skills/` docs, `docs/`, and any i18n reason codes.

## Work Guidance

## Verification
`go build -tags stdjson ./...`
`go test -tags stdjson $(go list ./... | grep -v "github.com/sipeed/picoclaw/web/")`
`go test -tags stdjson $(go list ./... | grep "picoclaw/web/")`

## Child DOX Index
- `pkg/agent/AGENTS.md` — agent core (lifecycle, pipelines, context, hooks, steering).
- `pkg/tools/AGENTS.md` — builtin tool packages and tool registry.
- `pkg/channels/AGENTS.md` — chat channel implementations.
- `pkg/providers/AGENTS.md` — LLM provider implementations.
- `pkg/agentmemory/AGENTS.md` — bounded workspace memory stores, validation, backup, audit.
- `pkg/sessionnotes/AGENTS.md` — session notebook ledger, validation, renderer, observation-id recall.
