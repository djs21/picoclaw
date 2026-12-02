## Context

`pkg/vcc` is a faithful port of pi-vcc's deterministic compiler, including its trailing recall note. The note is the last line of every summary written by `vccContextManager.Compact` (`pkg/vcc/merge.go:10`, `pkg/vcc/compile.go:44`), but the corresponding tool was declared out of scope when the change was planned (`openspec/changes/archive/2026-11-14-vcc-context-manager/design.md:27`). Nothing in the runtime answers to `vcc_recall`.

Two structural facts make the fix larger than "add a tool":

1. **The raw transcript is destroyed on compaction.** `Compact` calls `SetHistory(key, {}` (`pkg/agent/context_vcc.go:103`), and `JSONLStore.SetHistory` rewrites the file (`pkg/memory/jsonl.go:749,837`). Measured on the reference install: all 61 sessions carrying the recall note have zero JSONL lines, while all 49 sessions without it still hold their transcript. The archived spec's REQ-4 already says `TruncateHistory`; the implementation drifted.
2. **No `#N` refs are emitted.** `CompileInput.SourceIndices` exists and `brief_build.go:108-149` renders refs from it, but no production caller populates it, so the refs pi-vcc relies on for drill-down do not exist here.

pi-vcc's recall reads the append-only Pi session file and numbers entries by a single shared counting rule (`src/core/global-indices.ts`). picoclaw's storage is also append-only by design (`meta.skip`), so the same model fits — provided compaction stops rewriting the file.

Constraints:
- `pkg/tools` cannot import `pkg/agent` (import cycle), so any runtime session lookup must go through `tools.ToolSessionKey(ctx)` (`pkg/tools/shared/base.go:79`).
- `pkg/vcc` is deliberately picoclaw-free; it must stay free of `pkg/providers`.
- `pkg/tools/AGENTS.md` requires the tool set to stay in sync with `web/backend/api/tools.go` and with the lazy-loading rules.

## Goals / Non-Goals

**Goals:**
- Make the recall note truthful: `vcc_recall` exists wherever the note is written.
- Keep the compacted transcript on disk so recall has something to read, without changing what the model sees in-context.
- One `#N` index space shared by summary refs and recall results.
- Zero new dependencies, no LLM calls, `-tags goolm,stdjson` compatible.
- Fit the existing lazy-loading lifecycle so the tool costs no context when unused.
- Stop compacting on every turn (post-turn `summarize` respects thresholds).

**Non-Goals:**
- Semantic recall / local-model rerank (pi-vcc "phase 2").
- Branch lineage and `scope: "lineage"|"all"` — picoclaw history is linear, there are no edited/retried branches.
- `#N:path` file drill-down (`src/core/drill-down.ts`, 290 TS LOC) — deferred, not required for the note to be actionable.
- Cross-session or workspace-wide recall. Only the current session is searchable, matching pi-vcc.
- Reclaiming disk space automatically; `JSONLStore.Compact` stays a manual/operator action.
- Changing the summary shape (sections, caps, merge order) or making VCC the default manager.

## Decisions

**D1 — One index-space owner in `pkg/memory`.**
Export `SessionFileBase(key string) string` (the existing `sanitizeKey` rule, `jsonl.go:96-104`) and `HistoryOffset(ctx, key) (int, error)` (reads `meta.Skip`). Rationale: the filename rule already exists there and is duplicated by migration code; recall and the compiler must not re-derive it. *Alternative rejected:* reimplement `sanitizeKey` in `pkg/tools` — two rules that can drift, and the recall tool would silently read the wrong file on keys containing `:` or `/`.

**D2 — Compact becomes append-only.**
`vccContextManager.Compact` calls `TruncateHistory(key, 0)` instead of `SetHistory(key, []providers.Message{})`. Rationale: matches the archived REQ-4 text, needs no new interface method, and leaves `GetHistory` behaviour identical (it already honours `meta.skip`). *Alternative rejected:* keep `SetHistory` and archive transcripts to a sidecar file — doubles write volume, invents a new format, and breaks the `#N` mapping.

**D3 — Reason-aware compaction.**
`Compact` switches on `req.Reason`: `proactive_budget`/`llm_retry` compile immediately; `summarize` compiles only when `len(history) > SummarizeMessageThreshold` or estimated tokens exceed `ContextWindow * SummarizeTokenPercent / 100` (same rule as `legacyContextManager.maybeSummarize`, `context_legacy.go:85-106`). Rationale: today `summarize` fires after every turn (`pipeline_finalize.go:68-77`, `pipeline_execute.go:835-841`), which is what empties the transcript. *Alternative rejected:* leave it and let recall read nothing — the note would stay a lie.

**D4 — Offset plumbing without breaking `SessionStore`.**
Add an optional interface in `pkg/session` (`historyOffsetProvider { HistoryOffset(sessionKey string) int }`) and type-assert it in the VCC adapter, mirroring `metaAwareStore` (`jsonl_backend.go:29-40`). Stores that do not implement it yield offset `0`, so refs stay correct for `ephemeralSessionStore` and `SessionManager`. *Alternative rejected:* add `HistoryOffset` to the `SessionStore` interface — four implementations churn for one caller.

**D5 — Recall core in `pkg/vcc`, tool wrapper in `pkg/tools`.**
`pkg/vcc/recall.go` does scanning, indexing, BM25 ranking, mode dispatch and rendering over parsed JSON lines (`[]map[string]any`, the same shape `CompileInput.Messages` uses). `pkg/tools/vcc_recall.go` implements `Tool`, resolves the file path from `ToolSessionKey(ctx)` + `sessionsDir`, and returns `&ToolResult{ForLLM: text, Silent: true}`. Rationale: keeps `pkg/vcc` dependency-free and testable with plain fixtures; keeps `pkg/tools` free of ranking logic. *Alternative rejected:* put everything in the tool file — violates the 400-LOC ceiling and makes the ranking untestable in isolation.

**D6 — Gate on the context manager, not a new config field.**
Register only when `cfg.Agents.Defaults.ContextManager == "vcc"`. Rationale: `IsToolEnabled` returns `true` for unknown names (`pkg/config/config.go:1800`), so `IsToolEnabled("vcc_recall")` would silently enable it for legacy users and add a schema nobody needs. *Alternative rejected:* add `tools.vcc_recall.enabled` — new config field, defaults, example JSON, dashboard catalog entry and i18n reason code, all for a tool that only makes sense with VCC.

**D7 — Deferred by default, no `core_tools` change.**
The tool flows through `registerTool`, so it is hidden under `tools.lazy_loading.enabled`, listed in the deferred manifest, and promoted by `load_tool`, `tool_search_tool_regex`, or `AutoPromote` when `auto_intercept` is true. Rationale: `docs/reference/tools_configuration.md:262` already warns that a hidden `message` tool without parameters confuses the model; `vcc_recall` avoids that because its description alone is actionable ("recall earlier parts of this session …"). Not adding it to `DefaultLazyCoreTools` keeps the always-on schema budget unchanged. *Alternative rejected:* force it core — defeats lazy loading for the exact tool that is only needed occasionally.

**D8 — Parameter surface: keep five modes, drop `scope`.**
`query`, `range`, `expand`, `mode:"hybrid"|"touched"`, `page`, plus the argument-less recent window. `scope` is meaningless without branch lineage. `#N:path` drill-down is deferred. *Alternative rejected:* port the full pi-vcc surface — 2,100 TS LOC of features whose inputs (lineage entry ids, `apply_patch` diffs) do not exist in picoclaw.

**D9 — Ranking parameters fixed, not configurable.**
BM25 with `k1=1.2`, `b=0.75`, IDF `log((N - df + 0.5)/(df + 0.5) + 1)`, relative floor `0.35` of the top score, hard cap 50 KB, `PAGE_SIZE=5`, `RANGE_PAGE_SIZE=20`, `RECENT_COUNT=25`. Rationale: mirrors `search-entries.ts:239-255`; making these configurable would add config surface with no evidence anyone tunes them. Regex path falls back to keywords when it matches nothing.

**D10 — The note becomes data.**
Add `CompileInput.RecallNote string`; `Compile` appends it only when non-empty. The adapter passes `vcc.RECALL_NOTE` when `agent.Tools.HasRegistered("vcc_recall")`, otherwise `vcc.TRANSCRIPT_NOTE` ("Earlier turns were compacted; the raw transcript remains in this workspace's sessions/ directory."). `stripRecallNote` strips either trailing note. Rationale: `pkg/vcc` stays registry-free while the output stays truthful; a summary can never advertise a tool that the owning agent lacks. *Alternative rejected:* keep the constant unconditional and fix registration only — reproduces the same class of bug the next time a tool is gated (allowlists, turn profiles, `tools.mode: off`).

**D11 — `Silent: true`.**
Recall output goes to the LLM only. Rationale: `ToolResult.ForUser` would push raw transcript fragments into chat channels; recall is an internal investigative tool.

**D12 — File decomposition (<400 LOC each).**

| File | Role | Est. LOC |
|---|---|---|
| `pkg/memory/jsonl.go` (edit) | export `SessionFileBase`, `HistoryOffset`, `SessionJSONLPath(dir,key)` | +25 |
| `pkg/session/jsonl_backend.go` (edit) | `HistoryOffset` passthrough | +20 |
| `pkg/vcc/recall.go` | scan, index, modes dispatch | ~180 |
| `pkg/vcc/recall_rank.go` | BM25, tokenizer, regex fallback, relative floor | ~150 |
| `pkg/vcc/recall_render.go` | entry rendering, `mode:"touched"`, paging hints, 50 KB clip | ~140 |
| `pkg/tools/vcc_recall.go` | `Tool` impl, path resolution, param normalisation | ~150 |
| `pkg/agent/context_vcc.go` (edit) | append-only compact, thresholds, `SourceIndices`, `RecallNote` | +60 |
| `pkg/agent/instance.go` (edit) | conditional `registerTool(tools.NewVCCRecallTool(sessionsDir))` | +5 |

## Risks / Trade-offs

- **Unbounded session growth** → document `JSONLStore.Compact` as the reclaim path and warn that it discards recallable history; keep the `meta.Count`/`skip` invariant tests green.
- **Any future `SetHistory` call re-breaks the index space** → guard test: after a compact cycle plus new appends, pre-compaction `#N` must still resolve to the same content; a rewrite fails it.
- **Deferred tool + `auto_intercept: false`** → the model must `load_tool` first; the manifest text already states that, and the note names the tool, not the loader. Document the combination in `docs/reference/tools_configuration.md`.
- **Index drift between summary and recall** → both sides call the same exported helpers; REQ-2's scenario is asserted by a golden test, not by review.
- **Large tool results into context** → 50 KB cap, 5 results per page, `clip` at render time.
- **Privacy** → recall reads only the current session's own file; no argument can select another session or path (REQ-5), so `restrict_to_workspace=false` cannot widen it.
- **Behaviour change for existing VCC users** → compaction stops happening every turn; token usage per turn rises slightly while the summary stays accurate. Mitigation: threshold config already exists (`summarize_message_threshold`, `summarize_token_percent`).
- **Already-destroyed transcripts are unrecoverable** → migration is forward-only; document it in the change's release note instead of pretending recovery is possible.

## Migration Plan

1. Land D1–D4 (storage + compaction fixes) first; they are individually verifiable and harmless without the tool.
2. Existing sessions keep their summaries and their (empty) transcripts; nothing is rewritten. New turns after the fix append instead of rewrite.
3. Land the tool and registration next; a session only starts emitting refs on its next compaction.
4. Rollback: revert the registration commit to remove the tool; revert D2 to restore rewrite-on-compact. No data migration is required in either direction.
5. Operators who want disk back run `JSONLStore.Compact` (or delete the session) knowingly, accepting loss of recall for that session.

## Open Questions

- Should `vcc_recall` also be offered under `context_manager: "legacy"`, where `forceCompression` still rewrites the JSONL? Current answer: no — legacy compaction destroys the transcript, so the tool would return an empty history and repeat the phantom-capability problem.
- Should `legacyContextManager.forceCompression` switch to `TruncateHistory` for symmetry? Deferred: it is a separate behaviour change with its own risk surface.
- Should `#N:path` drill-down be phase 2? Deferred until filesystem-touching tool calls are the common case again.
