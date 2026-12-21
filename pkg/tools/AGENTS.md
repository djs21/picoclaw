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

## Work Guidance

## Verification
`go test -tags goolm,stdjson ./pkg/tools/...`

## Child DOX Index
(none — `pkg/tools/fs`, `pkg/tools/integration`, `pkg/tools/shared` are owned
directly by this doc)
