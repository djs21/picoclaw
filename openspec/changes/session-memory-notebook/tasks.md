## 0. Tracker and workflow mapping

Every group below is one sbeads bead and one atomic commit (root AGENTS.md workflow
convention). Bead ids are the contract between this file, `.orcflow/policy.yaml`, and the
workflow; do not renumber.

Epic: `picoclaw-2m4` — session memory notebook (OM minimal subset, openspec
`session-memory-notebook`).

| Group | Bead | Phase | Depends on |
|---|---|---|---|
| 1 | `picoclaw-2m4.1` | store | — |
| 2 | `picoclaw-2m4.2` | observer | `picoclaw-2m4.1` |
| 3 | `picoclaw-2m4.3` | manager | `picoclaw-2m4.2` |
| 4 | `picoclaw-2m4.4` | recall | `picoclaw-2m4.3` |
| 5 | `picoclaw-2m4.5` | docs | `picoclaw-2m4.4` |
| 6 | `picoclaw-2m4.6` | verify | `picoclaw-2m4.5` |

Claim with `sbeads claim <id> --agent <name>` before editing and read the DOX chain for every
file you expect to touch (`AGENTS.md`, `pkg/AGENTS.md`, then `pkg/agent/AGENTS.md` /
`pkg/tools/AGENTS.md` / `pkg/sessionnotes/AGENTS.md` / `docs/AGENTS.md` as applicable).
Authority (`.orcflow/policy.yaml`): `vcs.commit_by: orc`, `vcs.push_by: orc`,
`authority.close: orcflow`; workers implement, verify, and report a diff plus a suggested
commit subject and never commit, close, or push.

Reference specs: `openspec/changes/session-memory-notebook/specs/session-notebook/spec.md`
(REQ-1..REQ-7) and `specs/vcc-recall/spec.md` (REQ-1 modified, REQ-8 added). Design
decisions are in `design.md` D1..D11.

## 1. Notebook ledger, validation, renderer, settings (`picoclaw-2m4.1`)

- [x] 1.1 Read `pkg/AGENTS.md`, `pkg/agent/AGENTS.md`, `pkg/tools/AGENTS.md`, `pkg/memory/jsonl.go`, `pkg/vcc/recall.go` (`LoadEntries`), `pkg/vcc/token_estimate.go`, `pkg/agentmemory/validate.go`, and `pkg/vcc/compile.go`.
- [x] 1.2 Add a session notebook sidecar path helper to `pkg/memory` (e.g. `SessionNotebookPath(dir, key)`) returning `<base>.notebook.jsonl` from `SessionFileBase`, plus tests next to `jsonl` path helpers.
- [x] 1.3 Export the workspace-memory content screening helper from `pkg/agentmemory` (wrap/rename `screenEntry` as `ScreenEntry`) without changing its denylist or invisible-rune behavior; keep existing tests green and add a direct test for the exported function.
- [x] 1.4 Create `pkg/sessionnotes/settings.go`: `Settings{SummaryMaxTokens, VCCBudgetRatio, ObserverTimeoutSeconds, ObserverChunkMaxTokens}`, defaults `1600`, `0.4`, `30`, `1500`, and `ParseSettings(raw json.RawMessage)` using camelCase keys with the D9 fallback rules (malformed JSON returns error).
- [x] 1.5 Create `pkg/sessionnotes/ledger.go`: observation and `observer_pass` records (`type`, `covered_through`, `created_at`, `observations[{id, content, source_indices}]`), deterministic 12-hex id `sha256(sessionKey + "\x00" + content + "\x00" + sortedIndices)`, store path + in-process per-session lock, append-one-line, load skipping malformed/unknown lines, projection (dedupe ids keeping first, coverage = max `covered_through`), and lookup by id.
- [x] 1.6 Create `pkg/sessionnotes/chunk.go`: select uncovered source entries from `vcc.LoadEntries` in `(coverage, cutEnd]`, serialize `[#N] role: text` lines with long-text truncation and token cap `ObserverChunkMaxTokens`, returning the chunk text and allowed source index list.
- [x] 1.7 Create `pkg/sessionnotes/observe.go`: observer system/user prompt builder (durable session observations only, cite at least one `#N`, JSON-only contract), response parser/validator per D5 (single object, observations array, trimmed single-line content ≤400 runes, `agentmemory.ScreenEntry` rejection, sorted unique non-empty source indices subset of allowed indices; empty array allowed).
- [x] 1.8 Create `pkg/sessionnotes/render.go`: token helpers (`ceil(runes/4)+1` line cost and `vcc.EstimateTokensFromChars` for combined strings), notebook section preamble + `[id] #12,#15 content` lines, newest-first budget selection rendered chronologically with omitted-count note, separator/join/split helpers (`\n\n---\n\n`, reserve 20, min memory budget 32).
- [x] 1.9 Tests (`pkg/sessionnotes/*_test.go`): settings defaults/overrides/invalid JSON; path helper; deterministic id stability and input sensitivity; append/load/projection/dedupe/coverage/malformed lines; chunk cap and allowed indices; validation rejects multi-line, overlong, screened, duplicate/out-of-range refs and accepts valid empty list; renderer budget determinism, chronological ordering, omitted note, tiny-budget skip; split/join previous-summary helpers.
- [x] 1.10 Verify: `go test -tags goolm,stdjson ./pkg/sessionnotes/... ./pkg/memory/... ./pkg/agentmemory/...`; report the command and output.
- Suggested commit: `feat(sessionnotes): add notebook ledger, validation and renderer`

## 2. Observer worker runner (`picoclaw-2m4.2`)

- [x] 2.1 Read `pkg/agent/AGENTS.md`, `pkg/agent/context_vcc.go`, `pkg/agent/instance.go` (`AgentInstance.Provider`, `Model`, workspace/sessions dir), and `pkg/evolution/llm_draft_generator.go` for the provider-call pattern.
- [x] 2.2 Create `pkg/agent/notebook_observer.go`: resolve the session agent through `al.agentForSession(key)`, build the observer prompt from `pkg/sessionnotes`, call `agent.Provider.Chat(ctx, []providers.Message{system,user}, nil, agent.Model, map[string]any{"temperature": 0.2})`, wrapped in `context.WithTimeout(ctx, time.Duration(settings.ObserverTimeoutSeconds)*time.Second)`; no tools, no retries.
- [x] 2.3 Handle every failure path per D4/D5: timeout, nil agent/provider/model, provider error, empty content, malformed JSON, validation/screening rejection → log `logger.WarnCF` with session key and reason, return no observations and no ledger write; valid empty observations list returns a valid pass that advances coverage.
- [x] 2.4 Append the validated pass through `sessionnotes.Store` (one `observer_pass` line with `covered_through` = last included source index) only after validation succeeds; use the per-session lock so concurrent compactions cannot interleave ledger writes.
- [x] 2.5 Tests (`pkg/agent/notebook_observer_test.go`): fake provider success records observations with deterministic ids and source refs; provider timeout via slow fake provider respects the setting; provider error, malformed JSON, screened content, and out-of-range source refs write nothing; empty-list response writes a pass with zero observations; model name passed to provider is the session agent model.
- [x] 2.6 Verify: `go test -tags goolm,stdjson ./pkg/agent/...`; report the command and output.
- Suggested commit: `feat(agent): add notebook observer runner`

## 3. Composite notebook ContextManager (`picoclaw-2m4.3`)

- [x] 3.1 Read `pkg/agent/context_vcc.go`, `pkg/agent/context_manager.go`, `pkg/agent/turn_coord.go:342-363`, `pkg/agent/pipeline_finalize.go`, `pkg/agent/pipeline_setup.go`, `pkg/agent/pipeline_llm.go`, and `pkg/agent/context_vcc_test.go` for the factory/registry/test patterns.
- [x] 3.2 Create `pkg/agent/context_notebook.go`: factory `newNotebookContextManager(cfg json.RawMessage, al *AgentLoop)` parsing `sessionnotes.ParseSettings` (invalid JSON → error → legacy fallback), `RegisterContextManager("notebook", ...)`, fields for AgentLoop/settings/per-session mutexes; implement `Assemble` pass-through, `Ingest` no-op, `Clear` (reset history+summary, Save, remove session notebook sidecar), and helper to resolve the session agent/sessions dir/JSONL path from `req.SessionKey`.
- [x] 3.3 Implement `Compact`: mirror VCC's summarize threshold skip and proactive/retry handling; resolve `offset` via `historyOffsetProvider`; compute `cutEnd = offset + len(history) - 1`; load uncovered raw entries via `sessionnotes`/`vcc.LoadEntries` from `(coverage, cutEnd]` and run the observer synchronously before the cut only when uncovered entries exist; on observer failure continue; record the returned pass.
- [x] 3.4 Implement summary composition (D6): split the stored previous summary at `\n\n---\n\n` and pass only the VCC half as `PreviousSummary`; compute total budget `min(settings.SummaryMaxTokens, req.Budget if >0)`; compile VCC with existing `compileVCC`/`buildSourceIndices` and fit to `vccBudget` via `fitSummaryToBudget`; render notebook section with the remaining budget (reserve 20, skip below 32); combine `memoryText + "\n\n---\n\n" + vccSummary` or VCC-only; return nil without truncating when both parts are empty; persist with `SetSummary`, `TruncateHistory(0)`, `Save`; emit `KindAgentContextCompress` and `KindAgentSessionSummarize` events like VCC.
- [x] 3.5 Serialize per-session `Compact` calls with the manager's in-process per-session mutex; keep raw JSONL untouched and do not modify the `vcc` manager.
- [x] 3.6 Tests (`pkg/agent/context_notebook_test.go`): registration and resolution of `"notebook"`; invalid settings fall back to legacy; Assemble/Ingest/Clear behavior including sidecar removal; summarize threshold skip makes no observer/VCC calls; combined summary contains notebook + separator + VCC with correct `#N` refs and history truncated to 0; previous combined summary is split so only the VCC half merges; coverage prevents re-observing unchanged transcript; catch-up after a failed observer observes earlier uncovered `#N` entries from raw JSONL; observer failure/timeout still compacts with VCC-only summary; retry budget caps total summary and tiny memory budget yields VCC-only; events emitted; concurrent compaction serialization.
- [x] 3.7 Verify: `go test -tags goolm,stdjson ./pkg/agent/...`; report the command and output.
- Suggested commit: `feat(agent): add composite notebook context manager`

## 4. Observation-id recall (`picoclaw-2m4.4`)

- [x] 4.1 Read `pkg/tools/vcc_recall.go`, `pkg/tools/AGENTS.md`, `pkg/vcc/recall.go`/`recall_render.go`, `pkg/agent/instance.go` registration block, and `pkg/tools/vcc_recall_test.go`.
- [x] 4.2 Create `pkg/sessionnotes/recall.go`: validate 12 lowercase hex ids, resolve the observation from the session sidecar projection, load exact source entries from the session JSONL through `vcc.LoadEntries`, and render the observation line plus `[#N]` source lines in order, reporting missing/unparsable source indices as unavailable; return explicit messages for invalid format vs unknown id.
- [x] 4.3 Extend `pkg/tools/vcc_recall.go`: add the `id` string parameter to `Parameters()`/`Description()`; when `id` is non-empty, run observation-id recall against the current `tools.ToolSessionKey(ctx)` session (ignoring transcript selectors), return `ErrorResult` for invalid format, plain text for unknown id, and apply the existing 50 KB output cap; keep all existing transcript modes unchanged.
- [x] 4.4 Update `pkg/agent/instance.go` so `vcc_recall` registers when `cfg.Agents.Defaults.ContextManager` is `"vcc"` or `"notebook"` (still honouring the `registerTool` lazy-loading closure).
- [x] 4.5 Tests: `pkg/sessionnotes/recall_test.go` for lookup/render/missing source; `pkg/tools/vcc_recall_test.go` for valid id resolving exact `#N` sources, invalid format error, unknown id text, missing transcript/sidecar behavior, no cross-session selection, and output cap; `pkg/agent` test that `"notebook"` registers `vcc_recall` (core and lazy-hidden variants) while `"legacy"`/`"seahorse"` do not.
- [x] 4.6 Verify: `go test -tags goolm,stdjson ./pkg/sessionnotes/... ./pkg/tools/... ./pkg/agent/...`; report the command and output.
- Suggested commit: `feat(recall): resolve notebook observation ids to source entries`

## 5. Docs and DOX (`picoclaw-2m4.5`)

- [x] 5.1 Update `docs/guides/configuration.md`: context manager table/example for `"notebook"` and `context_manager_config` settings (`summaryMaxTokens`, `vccBudgetRatio`, `observerTimeoutSeconds`, `observerChunkMaxTokens` with defaults), sidecar path `<session base>.notebook.jsonl`, combined summary separator and budget split, synchronous observer with timeout/graceful fallback/strict source refs, coverage catch-up, Clear removing the sidecar, opt-in/rollback (`"vcc"`/`"legacy"`).
- [x] 5.2 Update `docs/reference/tools_configuration.md`: `vcc_recall` registration under `"vcc"` and `"notebook"`, lazy-loading behavior, new `id` parameter with 12-hex format, observation + exact `#N` source output, invalid/unknown/missing-source behavior, and note that transcript modes are unchanged.
- [x] 5.3 Add `pkg/sessionnotes/AGENTS.md` (purpose, ownership, ledger/validation/renderer/recall contracts, verification) and update `pkg/AGENTS.md` (new package bullet + Child DOX Index entry), `pkg/agent/AGENTS.md` (notebook manager/observer contract), and `pkg/tools/AGENTS.md` (`vcc_recall` registered for `vcc` and `notebook`, observation-id lookup).
- [x] 5.4 Verify: `bash scripts/lint-docs.sh`; grep that `"notebook"`, the four setting names, `.notebook.jsonl`, and the `id`/12-hex recall contract appear consistently in docs, design, and source references.
- [x] 5.5 Report the commands and output.
- Suggested commit: `docs(notebook): document session notebook manager and observation recall`

## 6. Verification and acceptance (`picoclaw-2m4.6`)

- [x] 6.1 Build: `go build -tags goolm,stdjson ./...`.
- [x] 6.2 Core suite: `go test -tags goolm,stdjson $(go list ./... | grep -v "github.com/sipeed/picoclaw/web/")`.
- [x] 6.3 Web suite: `go test -tags goolm,stdjson $(go list ./... | grep "github.com/sipeed/picoclaw/web/")`.
- [x] 6.4 End-to-end scenario test (`pkg/agent/context_notebook_e2e_test.go`): long session with fake provider → `Compact` records validated observations with deterministic 12-hex ids and source `#N` refs → stored summary has notebook section + `\n\n---\n\n` + VCC summary → raw JSONL lines intact and `#N` refs resolvable → `vcc_recall({id})` returns exact source entries → second compaction reuses coverage and makes no observer call when nothing new → observer timeout/error compacts VCC-only and next compaction catches up uncovered entries → `Clear` removes sidecar → setting `context_manager` back to `"vcc"`/`"legacy"` leaves behavior unchanged.
- [x] 6.5 Run `openspec validate session-memory-notebook --json` (valid, 0 issues) and `openspec status --change session-memory-notebook` (4/4 artifacts complete); record all commands and results in a `## Verification log` section at the bottom of this file.
- [x] 6.6 Report any open findings (budget defaults, observer latencies, ledger sizes) for the follow-up decision point.
- Suggested commit: verification only (no code change unless a failure requires a fix).


## Verification log

- `go build -tags goolm,stdjson ./...` → BUILD_OK.
- `go test -tags goolm,stdjson ./pkg/sessionnotes/... ./pkg/memory/... ./pkg/agentmemory/...` → passed (pkg/sessionnotes 0.011s, pkg/memory 0.216s, pkg/agentmemory 0.035s; group 1).
- `go test -tags goolm,stdjson ./pkg/sessionnotes/... ./pkg/tools/... ./pkg/agent/...` → passed (pkg/sessionnotes 0.011s, pkg/tools 13.171s, pkg/tools/fs 0.025s, pkg/tools/integration 0.235s, pkg/tools/shared 0.004s, pkg/agent 68.656s; group 4; package agent 68.806s earlier for group 3).
- `go test -tags goolm,stdjson ./pkg/agent/ -run 'TestNotebookEndToEnd' -v` → PASS (TestNotebookEndToEndScenario, TestNotebookEndToEndTimeoutAndCatchUp, TestNotebookEndToEndOtherManagersUnchanged).
- Core suite `go test -tags goolm,stdjson $(go list ./... | grep -v "github.com/sipeed/picoclaw/web/")` → core_exit=0, 85 ok, 0 FAIL.
- Web suite `go test -tags goolm,stdjson $(go list ./... | grep "github.com/sipeed/picoclaw/web/")` → web_exit=0 (backend, backend/api, launcherconfig, middleware, utils ok).
- `openspec validate session-memory-notebook --json` → valid true, 0 issues.
- `openspec status --change session-memory-notebook` → Progress 4/4 artifacts complete.
- `bash scripts/lint-docs.sh` → docs lint: OK.
- `sbeads doctor` → jsonl export synced with `--fix`; no failures after fix.

Open findings for follow-up tuning: default `summaryMaxTokens` 1600 / `vccBudgetRatio` 0.4 / observer chunk 1500 should be tuned on real long sessions; the synchronous observer adds up to its configured timeout to compaction latency when the provider hangs; the ledger is append-only and grows without a reflector/dropper in this subset; duplicate observations across passes with different source refs are not semantically folded (deterministic ids dedupe identical content+refs only); `vcc_recall` now serves both `vcc` and `notebook` managers by design.
