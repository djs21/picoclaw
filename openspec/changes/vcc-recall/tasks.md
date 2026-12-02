## 0. Tracker and workflow mapping

Every task below is one sbeads bead and one atomic commit (root AGENTS.md workflow
convention). Bead ids are the contract between this file, `.orcflow/policy.yaml`
and `workflow/picoclaw.yaml`; do not renumber.

| Group | Bead | Phase | Depends on |
|---|---|---|---|
| 1 | `picoclaw-97x` | foundation | — |
| 2 | `picoclaw-91v` | foundation | — |
| 3 | `picoclaw-xbm` | refs | `picoclaw-91v` |
| 4 | `picoclaw-uyr` | refs | `picoclaw-97x` |
| 5 | `picoclaw-zrz` | recall | `picoclaw-uyr` |
| 6 | `picoclaw-mx4` | recall | `picoclaw-zrz` |
| 7 | `picoclaw-gmd` | recall | `picoclaw-mx4` |
| 8 | `picoclaw-crm` | docs | `picoclaw-mx4` |
| 9 | `picoclaw-re8` | docs | `picoclaw-gmd` |
| 10 | `picoclaw-clv` | verify | `picoclaw-crm`, `picoclaw-re8` |

Epic: `picoclaw-tgy`. The pre-existing bug bead `workspace-p20` is blocked by
`picoclaw-gmd`; the orc closes it after group 7 lands, not a worker.

Start each bead with `sbeads claim <id> --agent <name>`; before claiming, read the
DOX chain for every file you expect to touch (`AGENTS.md`, `pkg/AGENTS.md`, then
`pkg/agent/AGENTS.md`, `pkg/tools/AGENTS.md`, `docs/AGENTS.md` as applicable).
Authority (`.orcflow/policy.yaml`): `vcs.commit_by: orc` and
`authority.close: orcflow` with `autonomy: true` — the orc commits and closes;
workers only implement, verify, and report a diff plus a suggested commit subject.
`vcs.push_by: none` for every role.

## 1. Storage foundation: one path rule, one offset rule (`picoclaw-97x`)

- [ ] 1.1 Read `pkg/memory/jsonl.go` (`sanitizeKey`, `metaPath`, `TruncateHistory`, `rewriteJSONL`) and `pkg/session/jsonl_backend.go` (the `metaAwareStore` type-assertion pattern).
- [ ] 1.2 Export `SessionFileBase(key string) string` in `pkg/memory` holding the existing sanitize rule (`:` `/` `\` → `_`), and keep `sanitizeKey` as a thin alias so no call site changes.
- [ ] 1.3 Export `SessionJSONLPath(dir, key string) string` and make `jsonlPath` delegate to it.
- [ ] 1.4 Add `(s *JSONLStore) HistoryOffset(ctx, sessionKey) (int, error)` reading `meta.Skip`, returning `0, nil` when the meta file is absent.
- [ ] 1.5 Add `(b *JSONLBackend) HistoryOffset(sessionKey string) int` that delegates when the wrapped store implements it and returns `0` otherwise.
- [ ] 1.6 Test: sanitize table (`:`, `/`, `\`, empty key); `SessionJSONLPath` equals the file `AddFullMessage` actually writes; `HistoryOffset` is `0` before truncation and equals the first retained line index after `TruncateHistory(key, N)`; `HistoryOffset` is `0` for a store without the method.
- [ ] 1.7 Verify: `go test -tags goolm,stdjson ./pkg/memory/... ./pkg/session/...`; report the command and its output.

## 2. Compaction keeps the transcript (`picoclaw-91v`)

- [ ] 2.1 Reproduce the data loss with a test first: real `memory.NewJSONLStore(t.TempDir())` + `session.NewJSONLBackend`, append messages, `Compact`, then assert the `.jsonl` file still holds every line while `GetHistory` is empty. It must fail on the current code.
- [ ] 2.2 In `pkg/agent/context_vcc.go`, replace `SetHistory(req.SessionKey, []providers.Message{})` with `TruncateHistory(req.SessionKey, 0)`.
- [ ] 2.3 Keep `SetSummary`, `Save`, and both event payloads byte-identical (`DroppedMessages`, `RemainingMessages`, `SummaryLen`).
- [ ] 2.4 Confirm the storage-reclaim path stays explicit: `JSONLStore.Compact` must not be called from `Compact` or any compaction hook.
- [ ] 2.5 Test: a second append after `Compact` appends a line instead of rewriting the file, so line positions stay stable.
- [ ] 2.6 Verify: `go test -tags goolm,stdjson ./pkg/memory/... ./pkg/agent/...`.

## 3. Reason-aware compaction (`picoclaw-xbm`)

- [ ] 3.1 Confirm the current trigger path: `pipeline_finalize.go:68-77` and `pipeline_execute.go:835-841` call `Compact` with `ContextCompressReasonSummarize` for ordinary turns.
- [ ] 3.2 Switch on `req.Reason` in `Compact`: `proactive_budget` and `llm_retry` compile and truncate immediately.
- [ ] 3.3 For `summarize`, compile only when `len(history) > agent.SummarizeMessageThreshold` or `estimateTokens(history) > agent.ContextWindow * agent.SummarizeTokenPercent / 100`, mirroring `legacyContextManager.maybeSummarize`.
- [ ] 3.4 Return `nil` on the below-threshold path with no `SetSummary`, no truncation, no event.
- [ ] 3.5 Tests: below both thresholds → history and summary untouched, no events; above message threshold → compact; above token threshold → compact; `proactive_budget`/`llm_retry` always compact; nil request still returns `nil`.
- [ ] 3.6 Verify: `go test -tags goolm,stdjson ./pkg/agent/...`, including `context_manager_test.go`.

## 4. `(#N)` refs from session-global indices (`picoclaw-uyr`)

- [ ] 4.1 Document the index contract on `CompileInput.SourceIndices` (`pkg/vcc/compile.go`): 0-based persisted-line index in the session JSONL, counting lines hidden by truncation.
- [ ] 4.2 In `pkg/agent/context_vcc.go`, resolve the offset through the optional `historyOffsetProvider` assertion (missing → `0`) and build `SourceIndices[i] = offset + i` for the compiled history.
- [ ] 4.3 Thread the same indices through `fitSummaryToBudget`, recomputing them when the window shifts.
- [ ] 4.4 Test in `pkg/agent`: a summary produced from a history containing a tool call ends with `(#N)` where `N == offset + position`.
- [ ] 4.5 Test in `pkg/vcc`: nil or short `SourceIndices` renders no ref and does not panic; `brief_build.go` rendering is untouched.
- [ ] 4.6 Verify: `go test -tags goolm,stdjson ./pkg/vcc/... ./pkg/agent/...`.

## 5. Recall core (`picoclaw-zrz`)

- [ ] 5.1 Add `Entry{Index, Role, Text, Tools}` and `LoadEntries(path string) ([]Entry, []string)`: stream line by line, skip empty and malformed lines, preserve positions so `#N` stays stable, return the skipped line numbers.
- [ ] 5.2 Add `RecallRequest{Query string; Range, Expand []int; Mode string; Page int}` — no `Scope`.
- [ ] 5.3 Implement `Recall(path string, req RecallRequest) (string, error)` dispatching `query`, `range`, `expand`, `mode:"touched"`, `page`, and the argument-less recent window (`RECENT_COUNT = 25`).
- [ ] 5.4 Implement BM25 in `pkg/vcc/recall_rank.go`: `k1=1.2`, `b=0.75`, `idf=log((N-df+0.5)/(df+0.5)+1)`, relative floor `0.35` of the top score, deterministic tie-break by entry index.
- [ ] 5.5 Implement the regex path with a keyword fallback when the pattern matches nothing, plus a guard for pathological patterns.
- [ ] 5.6 Implement rendering in `pkg/vcc/recall_render.go`: `[#N] role` headers, clipped bodies, `touched` aggregation from tool-call arguments, paging hints (`PAGE_SIZE=5`, `RANGE_PAGE_SIZE=20`), a 50 KB per-call cap whose first line states the clip, and an explicit line naming arguments the chosen mode cannot use.
- [ ] 5.7 Tests with fixtures in `t.TempDir()`: index stability, OR-ranking order, regex fallback, floor pruning, out-of-range page guidance, expand full vs clipped, touched aggregation, 50 KB clip, malformed line skipped, and byte-identical output across two identical calls.
- [ ] 5.8 Verify: `go test -tags goolm,stdjson ./pkg/vcc/...`.

## 6. `vcc_recall` tool and lazy registration (`picoclaw-mx4`)

- [ ] 6.1 Add `pkg/tools/vcc_recall.go`: `VCCRecallTool{sessionsDir string}` implementing `Name`, `Description`, `Parameters`, `Execute`, `PromptMetadata`.
- [ ] 6.2 Parameters: `query`, `range` (exactly 2 items), `expand`, `mode` (`hybrid`|`touched`), `page`. Description states the five modes, the meaning of `#N`, and "use it before saying the context is gone".
- [ ] 6.3 `Execute`: resolve `tools.ToolSessionKey(ctx)`, build the path with `memory.SessionJSONLPath`, call `vcc.Recall`, return `&ToolResult{ForLLM: text, Silent: true}`; a missing file returns a friendly "no session transcript yet" result, not `IsError`.
- [ ] 6.4 Register in `pkg/agent/instance.go` through the existing `registerTool` closure, gated on `cfg.Agents.Defaults.ContextManager == "vcc"`, reusing the computed `sessionsDir`. No new config field, no dashboard catalog entry, no `IsToolEnabled` case.
- [ ] 6.5 Test `pkg/tools`: path resolution from the context session key, missing-file message, `Silent == true`, and no path argument accepted.
- [ ] 6.6 Test `pkg/agent`: hidden registration when `tools.lazy_loading.enabled` is true and the tool is not in `core_tools`; core registration when lazy loading is off; presence in `SnapshotManifest` when hidden; `AutoPromote` on a direct call when `auto_intercept` is true; absent registration under `context_manager: "legacy"`.
- [ ] 6.7 Verify: `go test -tags goolm,stdjson ./pkg/tools/... ./pkg/agent/... ./pkg/vcc/...`.

## 7. Truthful note and drift guard (`picoclaw-gmd`)

- [ ] 7.1 Add `vcc.TRANSCRIPT_NOTE` and `CompileInput.RecallNote`; `Compile` appends a note only when it is non-empty.
- [ ] 7.2 Make `stripRecallNote` strip either the tool note or the transcript note before merging, so notes cannot stack.
- [ ] 7.3 In `pkg/agent/context_vcc.go`, pass `vcc.RECALL_NOTE` when `agent.Tools.HasRegistered("vcc_recall")`, otherwise `vcc.TRANSCRIPT_NOTE`.
- [ ] 7.4 Tests in `pkg/vcc`: no note when `RecallNote` is empty; exactly one note after two compactions; both note kinds stripped before merge.
- [ ] 7.5 Guard test in `pkg/agent`: scan the summary-producing sources for tool names referenced by notes/templates and assert every one exists in the built-in tool registry, so a phantom instruction fails CI.
- [ ] 7.6 Prove the guard: temporarily rename the tool in the note, watch the test fail, then restore.
- [ ] 7.7 Verify: `go test -tags goolm,stdjson ./pkg/vcc/... ./pkg/agent/... ./pkg/tools/...`.
- [ ] 7.8 Report the result so the owner can close `workspace-p20`.

## 8. User documentation (`picoclaw-crm`)

- [ ] 8.1 Rewrite the VCC paragraph in `docs/guides/configuration.md` so it describes real behaviour: summary sections, recall note, `vcc_recall` availability, append-only transcript. Read defaults from `pkg/config/defaults.go`, never from memory.
- [ ] 8.2 Add `### vcc_recall` under Lazy Tool Loading in `docs/reference/tools_configuration.md`: conditional registration on `context_manager: "vcc"`, deferred lifecycle (hidden schema, manifest line, `load_tool`/`tool_search_tool_regex`/`AutoPromote`), five modes, `#N` semantics, 50 KB cap, and the `auto_intercept: false` caveat.
- [ ] 8.3 Add a summaries-vs-raw-transcript subsection to `docs/guides/session-guide.md`: `TruncateHistory` keeps lines, `JSONLStore.Compact` reclaims and destroys recall, `vcc_recall` reads only the current session.
- [ ] 8.4 Check every tool name mentioned is currently registered (`docs/AGENTS.md` Work Guidance).
- [ ] 8.5 Verify: `./scripts/lint-docs.sh`.

## 9. DOX contracts (`picoclaw-re8`)

- [ ] 9.1 `pkg/tools/AGENTS.md`: per-turn runtime state comes from context (`tools.ToolSessionKey`), session storage paths come from `memory.SessionFileBase`/`SessionJSONLPath`, and `vcc_recall` is conditionally registered so it stays out of dashboard catalog tables.
- [ ] 9.2 `pkg/agent/AGENTS.md`: the ContextManager compaction contract — preserve the raw transcript (`TruncateHistory`, never an empty `SetHistory`), stay reason-aware, and pass `SourceIndices` so `(#N)` refs remain resolvable.
- [ ] 9.3 Remove stale or contradictory sentences and refresh any affected Child DOX Index line.
- [ ] 9.4 Verify: `grep -q vcc_recall pkg/tools/AGENTS.md && grep -q TruncateHistory pkg/agent/AGENTS.md`.

## 10. Final verification (`picoclaw-clv`)

- [ ] 10.1 `go build -tags goolm,stdjson ./...`
- [ ] 10.2 `go test -tags goolm,stdjson $(go list ./... | grep -v "github.com/sipeed/picoclaw/web/")`
- [ ] 10.3 `go test -tags goolm,stdjson $(go list ./... | grep "picoclaw/web/")`
- [ ] 10.4 `./scripts/lint-docs.sh`
- [ ] 10.5 `orcflow plan --scope picoclaw` (exit 0) and `orcflow status --audit`
- [ ] 10.6 End-to-end evidence: one compacted session keeps its JSONL lines, its summary carries a `(#N)` ref, and `vcc_recall` returns content older than the truncation point.
- [ ] 10.7 Report all seven commands with their exact output; do not close the bead (the orc closes it after the acceptance record).
