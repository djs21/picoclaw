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
- Opt-in `notebook` context manager (`context_notebook.go`, `notebook_observer.go`):
  composes `pkg/sessionnotes` observations with the deterministic VCC summary, uses the
  session provider/model in a synchronous timeout-bounded observer with no tools, records
  only validated passes, logs and skips observer failures without blocking compaction,
  catches up uncovered raw `#N` entries via the coverage frontier, splits previous combined
  summaries at the separator only when the notebook preamble identifies them, serializes
  per-session compactions, and emits compress/summarize events. `Clear` removes the sidecar.
  `instance.go` registers `vcc_recall` for `context_manager` `"vcc"` or `"notebook"`.
- Tool execution (`pipeline_execute.go`) attaches the active model context window via
  `tools.WithToolContextWindow`, and LLM completion (`pipeline_llm.go`) appends turn
  token usage to `pkg/usage` (`state/usage.jsonl`) via `usageRecordFromInfo`
  (recording `cached_tokens` and `reasoning_tokens` without double-counting
  reasoning inside `completion_tokens`) alongside `TokenBudgetTracker`.
- Per-turn loop detection (`tool_loop.go`) uses a bounded 16-call sliding window
  (warn at 3, stop at 5 repeats) and tracks policy/safety/approval denials via typed
  `denialKind` (stop at 4 consecutive or 6 total in window, formatting
  `deniedToolStopMessage` with UTF-8 rune-truncated last reason and unblock hints
  including `deny patterns` for safety-guard stops, without misclassifying paths
  containing `"approval"`). On `loopActionStop`, `pipeline_execute.go` emits skipped
  `tool_call_id` placeholders via `skipRemainingToolCalls`, resets
  `allResponsesHandled = false`, and `turn_coord.go` propagates `exec.finalContent`
  via `resolveToolControlBreakFinalContent` (falling back to `DefaultResponse`).
- `instance.go` registers `grep_search` alongside `list_dir` when `list_dir` is
  enabled (sharing `readRestrict` and `allowReadPaths`), and calls
  `tools.PruneWorkspaceScratch(workspace)` at agent startup.
- Final replies do not duplicate `message` output to the same target when it
  was confirmed, queued, or partially sent. A total failure does not suppress
  the final reply.
- `AgentLoop.PublishResponseOutcome` (`agent_outbound.go`) reports whether a final
  outbound reply was `"queued"`, `"skipped"` (empty or confirmed/queued via `message`),
  or `"error"` (bus publish failure or partial `message` delivery recorded in the round)
  when publishing onto `MessageBus`, while `PublishResponseIfNeeded` preserves the void wrapper.
- `parallel_tools.go` (`isReadOnlyTool`, `runReadOnlyBatch`,
  `prefetchLeadingReadOnlyTools`) executes leading contiguous read-only tool
  batches concurrently via `errgroup` in `pipeline_execute.go` (when no hooks
  are registered), preserving deterministic event/history ordering.
- Fire-and-forget `no_reply` turns (`agent.go`, `agent_message.go`,
  `agent_outbound.go`, `agent_steering.go`, `agent_stop.go`, `pipeline_llm.go`):
  when `InboundContext.Raw["no_reply"] == "true"`, `processMessage` sets
  `NoReply: true`, `AllowInterimPicoPublish: false`, and `SuppressToolFeedback: true`,
  and skips deferred audio placeholders. Streaming, interim Pico `thought`/`tool_calls`
  frames, and origin-session final/error/stop replies are suppressed (turn errors are
  logged via `WarnCF` instead) while external `message` tool deliveries continue normally.

## Work Guidance

## Verification
`go test -tags stdjson ./pkg/agent/...`

## Child DOX Index
(none)
