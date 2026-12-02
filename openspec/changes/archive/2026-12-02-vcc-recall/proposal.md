## Why

Every VCC summary ends with `Use vcc_recall to search for prior work ...` (`pkg/vcc/merge.go:10`), but no tool named `vcc_recall` has ever been registered: the recall tool was declared a non-goal when the `"vcc"` context manager landed (`openspec/changes/archive/2026-11-14-vcc-context-manager/design.md:27`) while its trailing note was ported verbatim from pi-vcc (`src/core/format.ts:68`). Agents that receive a compacted summary therefore spend turns hunting a capability that does not exist, then fall back to `MEMORY.md` and manual pane reads.

The capability is also currently *impossible* to satisfy, not just missing: `vccContextManager.Compact` clears history with `SetHistory(key, {}` (`pkg/agent/context_vcc.go:103`), and the JSONL backend implements that with `rewriteJSONL` (`pkg/memory/jsonl.go:749,837`), physically deleting earlier turns. All 61 compacted sessions on the reference install hold zero transcript lines, so there is nothing left to recall. This contradicts the archived spec, whose REQ-4 already requires `TruncateHistory` (`openspec/specs/vcc-context-manager/spec.md`, REQ-4).

## What Changes

- Add the `vcc_recall` tool: BM25/keyword (optionally regex) search over the **raw** session JSONL, plus `range`, `expand`, `mode:"touched"`, and `page` retrieval modes. No LLM calls, no new dependencies.
- Add a single, stable `#N` index space (0-based persisted-line index in the session JSONL) consumed by both the brief transcript refs and the recall tool, and populate `CompileInput.SourceIndices` so summaries actually emit `(#N)`.
- Fix `vccContextManager.Compact` to preserve the raw transcript: use `TruncateHistory` (append-only `skip` offset) instead of `SetHistory`, matching the archived REQ-4 text.
- Make `vccContextManager.Compact` reason-aware: post-turn `summarize` compacts only past the same thresholds the legacy manager uses, so a session is no longer rewritten on every turn.
- Register `vcc_recall` through the existing lazy-loading registry (`registerTool`): deferred (`RegisterHidden`) when `tools.lazy_loading.enabled` is true, core otherwise, and only when `agents.defaults.context_manager == "vcc"`.
- Keep `RECALL_NOTE` but make it truthful and self-checking: add a guard test that every tool name referenced by a summary template exists in the tool registry.
- **No breaking changes**: no new config fields, no dashboard catalog entries, no changes to the Pico channel protocol or to `legacy`/`seahorse` context managers.

## Capabilities

### New Capabilities
- `vcc-recall`: deterministic retrieval of compacted-away session content through the `vcc_recall` tool, a stable `#N` index space shared with VCC summary refs, and lazy-loading registration semantics.

### Modified Capabilities
- `vcc-context-manager`: REQ-4 Compact now preserves the raw transcript (append-only truncation) and is reason-aware; REQ-8 RECALL_NOTE now names only tools that the runtime registers.

## Impact

- **Code**: `pkg/vcc/` (new `recall.go` + tests), `pkg/tools/vcc_recall.go` + tests, `pkg/agent/context_vcc.go`, `pkg/agent/instance.go`, `pkg/memory/jsonl.go` (exported path/offset helpers), `pkg/session/jsonl_backend.go` (offset passthrough).
- **Storage**: sessions keep compacted lines on disk (grows instead of shrinking); `JSONLStore.Compact` remains the explicit reclaim path and must not be called on sessions whose summary advertises recall.
- **Docs**: `docs/guides/configuration.md:155` (currently claims the note is emitted, without the tool), `docs/reference/tools_configuration.md` (`## Lazy Tool Loading`), `docs/guides/session-guide.md` (summaries vs raw transcript).
- **DOX**: `pkg/tools/AGENTS.md` (runtime-path + index-space rules), `pkg/agent/AGENTS.md` (Compact contract).
- **Build**: pure Go, works under `-tags goolm,stdjson`; no C/SQLite dependency, no platform gate.
- **Out of scope**: semantic/local-model rerank (pi-vcc `phase 2`), branch lineage and `scope` (picoclaw history is linear), `#N:path` drill-down, shared/global recall across sessions.
