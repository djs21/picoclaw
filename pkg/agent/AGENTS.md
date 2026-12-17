# Project Instructions

## Purpose
Agent core: lifecycle, pipelines, context, hooks, steering, events, instance,
turn coordination, and the shared tool registration (`registerSharedTools`).

## Ownership
Parent: `pkg/AGENTS.md`.

## Local Contracts
- `pkg/agent/agent_init.go` (`registerSharedTools`) registers builtin tools; keep
  in sync with `pkg/tools/` and `web/backend/api/tools.go`.
- `pkg/tools/` subdirs (`fs`, `integration`, `shared`) are owned directly by
  `pkg/tools/AGENTS.md`.
- Bounded workspace memory prompt contract: when `tools.memory.enabled` is
  true, `ContextBuilder.WithMemoryConfig` renders both bounded stores through
  `pkg/agentmemory` (guidance names the `memory` tool only while
  `MemoryPromptConfig.ToolEnabled` is true), excludes `USER.md` from
  `LoadBootstrapFiles`, removes the legacy `memory/MEMORY.md` write rule, clips
  over-budget legacy files with an overflow note, and stops injecting recent
  daily notes. With the feature disabled, `GetMemoryContext` and
  `LoadBootstrapFiles` must keep legacy output byte-identical.
- `ContextManager` compaction contract: `Compact` must preserve the raw
  transcript (`TruncateHistory`, not an empty `SetHistory`), must be
  reason-aware, and must pass `SourceIndices` so `(#N)` refs remain
  resolvable.

## Work Guidance

## Verification
`go test -tags goolm,stdjson ./pkg/agent/...`

## Child DOX Index
(none)
