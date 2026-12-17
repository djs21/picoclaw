## Context

PicoClaw's context layers after `curated-agent-memory`:

- `ContextManager` is a single mutually exclusive strategy per `AgentLoop`
  (`pkg/agent/context_manager.go`), selected by `agents.defaults.context_manager`
  (`legacy`, `vcc`, `seahorse`) through `RegisterContextManager`/`resolveContextManager`
  (`pkg/agent/turn_coord.go:342-363`). Its methods are `Assemble`, `Compact`, `Ingest`,
  `Clear`; `CompactRequest` carries `SessionKey`, `Reason`
  (`summarize`/`proactive_budget`/`llm_retry`) and `Budget` (agent context window tokens).
- `vccContextManager` (`pkg/agent/context_vcc.go`) compiles dropped history deterministically
  with `pkg/vcc` (`compileVCC`, `fitSummaryToBudget`, `buildSourceIndices(offset, count)`),
  persists the summary through `SessionStore`, truncates with `TruncateHistory(0)`, and
  emits `KindAgentContextCompress` / `KindAgentSessionSummarize` events. `pkg/vcc` provides
  `LoadEntries(path)` returning 0-based JSONL line indices (`#N`) and
  `EstimateTokensFromChars`.
- Session storage (`pkg/memory/jsonl.go`) is append-only JSONL with a `meta.skip` offset.
  Raw lines are never deleted, so the `#N` index space stays stable after compaction.
- `vcc_recall` (`pkg/tools/vcc_recall.go`, `pkg/vcc/recall*.go`) resolves `#N` refs against
  the current session's JSONL file; it is registered in `pkg/agent/instance.go` only when
  `context_manager == "vcc"`.
- Workspace memory (`pkg/agentmemory`) owns bounded curated facts and exports (to be
  exposed) the shared prompt-injection/invisible-rune screening denylist. It must stay
  separate from session history.
- Existing specs: `openspec/specs/vcc-context-manager/spec.md` and
  `openspec/specs/vcc-recall/spec.md`. The latter currently requires `vcc_recall` to be
  absent for managers other than `"vcc"` and lists transcript-only retrieval modes.
- OM reference (`~/.pig/agent/extensions/observational-memory`): the 80% subset is the
  observer stage + append-only observations ledger + deterministic budgeted renderer
  combined with VCC via `\n\n---\n\n` + memory-id recall. Reflector, LLM dropper, background
  triggers, per-role models, and `/om:*` commands are deliberately excluded.

Constraints:

- Pure Go, no new dependencies, `-tags goolm,stdjson`.
- `pkg/sessionnotes` must not import `pkg/agent` or `pkg/tools`; tool registration and
  provider calls stay in `pkg/agent` / `pkg/tools`.
- Tool guidance/behavior that names a tool must match registration
  (`pkg/tools/AGENTS.md`); docs/DOX updates are part of the change.
- No changes to existing session JSONL/meta formats, workspace memory files, or channel
  protocols.

## Goals / Non-Goals

**Goals:**

- Give long, repeatedly compacted sessions a durable, provenance-linked record of what was
  dropped, without changing `legacy`/`vcc`/`seahorse` behavior.
- Keep all notebook prompt output deterministic and bounded; only the observer is an LLM
  call, it runs synchronously inside compaction, and its failure never blocks compaction.
- Make every recorded observation traceable back to exact source `#N` transcript entries
  through `vcc_recall({id})`, and make schema/ledger formats simple enough to inspect by
  hand.

**Non-Goals:**

- 1:1 parity with pi-observational-memory v3.1.4 (no reflector, LLM dropper/folding,
  background/idle triggers, per-role `workerModels`, thinking levels, fallback chains,
  passive mode, debug dumps, `/om:view`, `/om:status`, branch/scope features).
- Tail retention (`TruncateHistory(keepLast)`) or preserving extra active messages.
- Cross-process locking, multi-writer coordination, or semantic search over observations.
- Changing the `vcc` manager's own output or `vcc_recall`'s existing transcript modes.
- Merging workspace memory and session notebook concepts.

## Decisions

**D1 — New pure-Go package `pkg/sessionnotes`.**
Owns settings parsing, observer pass records, deterministic ids, ledger loading and
projection, chunk serialization, observer prompt/response validation, token estimation,
deterministic renderer, summary split/join helpers, and observation-id recall lookup/render.
It may import `pkg/vcc` (for `LoadEntries`/`EstimateTokensFromChars`), `pkg/memory`,
`pkg/agentmemory` (screening), and `pkg/providers` only if needed for types; it must not
import `pkg/agent` or `pkg/tools`. *Alternative rejected:* placing the logic in `pkg/agent`
(untestable without agent loop and unusable by `pkg/tools` recall) or `pkg/vcc` (that package
is the transcript compiler with its own contract).

**D2 — Append-only sidecar ledger with one record per observer pass.**
`pkg/memory` gains a helper returning
`filepath.Join(dir, SessionFileBase(key)+".notebook.jsonl")`, keeping session filename rules
in one owner. Each line is:

```json
{"type":"observer_pass","covered_through":17,"created_at":"...","observations":[{"id":"a1b2c3d4e5f6","content":"one-line text","source_indices":[12,15]}]}
```

One line per pass makes a pass all-or-nothing (a crash cannot persist observations without
coverage or vice versa), and loading skips malformed/unknown lines. Projection dedupes ids
keeping the first occurrence; coverage is the maximum valid `covered_through`. There are no
update/fold/tombstone records in this subset. *Alternative rejected:* custom entry types in
the main session JSONL (would require changing `pkg/memory` message format and every reader)
and SQLite (new dependency/state layer for a file that should be inspectable).

**D3 — Deterministic observation ids.**
`id = lower(hex(sha256(sessionKey + "\x00" + content + "\x00" + sortedSourceIndices))[:12])`.
Content is trimmed before hashing; source indices are sorted unique ints. Re-running the same
pass produces the same ids, which matches the "re-run/retry does not duplicate" expectation
and avoids randomness in tests. *Alternative rejected:* random ids (non-deterministic tests
and duplicate content on retries).

**D4 — Observer runs synchronously inside `Compact` on the prefix being cut, with catch-up.**
The notebook manager registers as context manager name `"notebook"` and mirrors VCC's
threshold/proactive/retry rules. After computing `offset` and `history`, the cut end in the
session `#N` space is `offset + len(history) - 1`. The manager loads raw entries with
`vcc.LoadEntries(sessionJSONLPath)` and selects entries with indices in
`(coverageFrontier, cutEnd]`; this includes entries already truncated from active history
that were missed by a previous failed observer, so failures do not lose the chance to note
them. Selected entries are serialized as `[#N] role: text` lines, truncating long entry text,
stopping when estimated tokens reach `observerChunkMaxTokens`; allowed indices are exactly
the included entries. The observer runs before summary compilation and truncation, using the
session agent's configured provider and model (`agent.Provider`, `agent.Model`), no tools,
temperature 0.2, and `context.WithTimeout(ctx, observerTimeoutSeconds)`. One valid response
is appended as a single pass record; a valid `{"observations":[]}` advances coverage to the
last included index. Timeout, provider error, malformed JSON, or any invalid observation
(empty/multi-line/>400 runes, screening rejection, missing/out-of-range source refs) logs a
warning, writes nothing, and leaves coverage unchanged; compaction still succeeds. No
background trigger or idle scheduling is added. *Alternative rejected:* running observation
asynchronously (race with cut/ledger, complicated cancellation) and observing only the
active-history slice (cannot catch up after a failed pass).

**D5 — Observer response contract and shared screening.**
Response must be exactly one JSON object `{"observations":[{"content":"...","source_indices":[12,15]}]}`
(no markdown fences). Content must be trimmed, single-line, non-empty, ≤400 runes; source
indices must be non-empty, sorted, unique, and a subset of the chunk's allowed indices.
`pkg/agentmemory` exposes its content-screening function (current unexported `screenEntry`
in `validate.go`) as an exported helper reused by `sessionnotes`, so observations injected
into the prompt cannot bypass the same invisible-rune/instruction-override guardrail as
workspace memory. As with workspace memory this is a guardrail, not a security boundary. The
observer prompt includes the source-addressed chunk and strict instructions to keep only
durable session observations (goals, decisions, constraints, files changed, errors,
outcomes, outstanding work = dynamic user state), cite at least one source `#N` per
observation, and return an empty observations list when nothing noteworthy exists. *Alternative
rejected:* accepting free-form observations without source refs (breaks traceability) and
dropping only invalid observations from a batch (partial bookkeeping is harder to audit).

**D6 — Composite summary: notebook section + existing VCC summary.**
Inside `Compact`, compile the VCC summary on the cut prefix through existing `compileVCC`
(`SourceIndices = offset+i`, `RecallNote = vcc.RECALL_NOTE` when `vcc_recall` is registered,
else `TRANSCRIPT_NOTE`). Because the stored summary from a previous notebook compaction
contains the notebook section, split it at `\n\n---\n\n` and pass only the VCC half as
`PreviousSummary`; if no separator exists pass it unchanged. With total budget
`min(settings.SummaryMaxTokens, req.Budget if >0)` and `vccBudget = int(total * VccBudgetRatio)`,
fit the VCC summary to `vccBudget` using the existing `fitSummaryToBudget` loop; memory budget
is `total - actualVccTokens - separatorReserveTokens(20)`. If memory budget ≥32 tokens, render
the notebook section and combine as `memoryText + "\n\n---\n\n" + vccSummary`; otherwise store
`vccSummary` alone. Then `SetSummary`, `TruncateHistory(0)`, `Save`, and emit the same
compress/summarize events as `vccContextManager`. If both parts are empty, return without
truncating (matches VCC). *Alternative rejected:* replacing VCC (loses deterministic file/
commit/preference sections) or writing a second summary field (requires session schema and
prompt changes).

**D7 — Deterministic renderer, no LLM.**
Notebook section format:

```text
## Session Notebook

These are condensed memories from earlier in this session. Observation lines include ids
in brackets and source #N references. Treat them as past records; when entries conflict, the
most recent observation reflects the latest known state. Work that prior observations
describe as completed should not be redone unless the user explicitly asks. When exact
source context is needed, call vcc_recall with the observation id; do not use it as broad
search.

[a1b2c3d4e5f6] #12,#15 <content>
...
(N older observations omitted to fit the summary budget; they remain in the session notebook.)
```

Line token cost is `ceil(runes/4)+1`; selection scans newest→oldest accepting lines that fit
the remaining budget, then renders accepted lines chronologically. Omitted count is shown
only when >0. Output is a pure function of ledger projection + budget. *Alternative rejected:*
relevance-weighted selection or LLM ranking (non-deterministic, requires extra fields not in
the minimal schema).

**D8 — Observation-id recall extends `vcc_recall` with an `id` argument.**
`vcc_recall` parameters gain `id` (string, 12 lowercase hex). When `id` is non-empty it takes
precedence over transcript selectors: validate format (`^[0-9a-f]{12}$`), resolve the current
session's sidecar from `tools.ToolSessionKey(ctx)`, find the observation in the projection,
then load source entries from the same session's JSONL through `vcc.LoadEntries` and render
the observation line plus exact `[#N]` source lines (role/content/tool summary) in index
order, reporting missing/unparsable indices as unavailable. Unknown ids return a plain
"no observation with id ..." message; invalid format returns `ErrorResult`; output respects
the existing 50 KB result cap. `instance.go` registers `vcc_recall` when
`context_manager` is `"vcc"` or `"notebook"`. *Alternative rejected:* a second recall tool
(duplicate schema/registration, splits the mental model) and accepting a session key/path
argument (violates session isolation in `vcc-recall` REQ-5).

**D9 — Settings live in `context_manager_config` with camelCase keys.**
`sessionnotes.ParseSettings(raw json.RawMessage)` mirrors `vcc.ParseSettings`:

| Key | Default | Rule |
|---|---|---|
| `summaryMaxTokens` | 1600 | ≤0 falls back to default |
| `vccBudgetRatio` | 0.4 | non-positive or >1 falls back to default |
| `observerTimeoutSeconds` | 30 | ≤0 falls back to default |
| `observerChunkMaxTokens` | 1500 | ≤0 falls back to default |

Malformed JSON returns an error, which makes the factory fail and
`resolveContextManager` fall back to `legacy` with a warning, matching VCC. No top-level
config fields are added; opt-in is selecting `context_manager: "notebook"`. *Alternative
rejected:* new top-level `session_notebook` block (duplicates the existing context-manager
config surface) and required settings (bad first-run experience).

**D10 — Per-session in-process serialization and Clear.**
Both the manager's `Compact` and the ledger append are protected by a per-session mutex
(sharded map) so two concurrent compactions for the same session cannot interleave
observation writes with `TruncateHistory`/`Save`. Cross-process locking is out of scope (one
gateway process owns a workspace, matching existing session-store assumptions). `Clear`
reuses VCC's reset (`SetHistory(empty)`, `SetSummary("")`, `Save`) and removes the session's
notebook sidecar; old sidecars are simply ignored when the manager is not `"notebook"`.
*Alternative rejected:* global lock (unnecessary contention) and file locks (new platform
complexity).

**D11 — File decomposition and registration points.**
New `pkg/sessionnotes` files kept under ~400 LOC each: `settings.go`, `ledger.go`
(records/store/project/ids), `chunk.go` (entry selection/serialization), `observe.go`
(prompt/parse/validate), `render.go` (tokens/budget/render/combine/split), `recall.go`
(lookup/render sources); new `pkg/agent/context_notebook.go` (manager) and
`pkg/agent/notebook_observer.go` (provider runner); small edits to `pkg/memory` (path helper),
`pkg/agentmemory/validate.go` (export screening), `pkg/agent/instance.go` (`vcc_recall`
registration condition), `pkg/tools/vcc_recall.go` (`id` argument). Tests live beside each
file; end-to-end scenario lives in `pkg/agent/context_notebook_e2e_test.go`.

## Risks / Trade-offs

- **Observer cost/latency at compaction** → bounded chunk (`observerChunkMaxTokens`), bounded
  timeout (30s default), session model only, opt-in manager; failure skips the observer.
- **Wrong or trivial observations persist and are injected into summaries** → strict JSON +
  source-ref requirement + shared screening + id recall for verification; renderer bounds
  what reaches the prompt. No reflector/dropper in this subset, so observation quality
  depends on the session model; documented as guardrail, not correctness guarantee.
- **Ledger grows without bound and old observations are never deleted** → it is a sidecar
  JSONL, only newest fitting observations render; future change can add reflector/dropper.
- **Duplicates across passes with different source refs** → identical content+refs dedupe by
  deterministic id; prompt instructs avoiding repeats; renderer newest-first hides stale
  duplicates. Folding is out of scope.
- **Repeated observer attempts after failures** → each compaction retries with one timeout;
  no backoff in this subset. Acceptable because failures are rare and compaction is not
  per-turn; noted for future tuning.
- **Combined summary merge bugs** → split/join helpers are unit-tested; fallback to
  VCC-only summary when memory budget is too small; switching from `vcc` to `notebook` has
  no separator so the old summary is passed through unchanged.
- **`vcc_recall` name serves two managers** → documented in tool description and docs;
  `id` lookup works only when the notebook sidecar exists, otherwise returns not-found text.
- **Evidence tampering via screen bypass** → documented as guardrail; `read_file`/`exec`
  and raw session JSONL remain unscreened inputs, consistent with workspace memory.
- **In-process mutex only** → one gateway process per workspace is already assumed; adding
  file locks would complicate Windows/SD behavior for no current use case.

## Migration Plan

1. Land `pkg/sessionnotes` and unit tests (no behavior change).
2. Land the observer runner, composite manager, recall extension, docs/DOX, and acceptance
   tests behind opt-in selection.
3. Enable by setting `agents.defaults.context_manager: "notebook"` (optionally with
   `context_manager_config`). Existing sessions need no migration; the first compaction
   creates the sidecar and observes uncovered `#N` entries from the transcript.
4. Rollback: set `context_manager` back to `"vcc"` or `"legacy"` (or remove it). Sidecar
   files are ignored and safe to delete; session history and summaries remain readable.

## Open Questions

- Default `summaryMaxTokens` (1600) and `vccBudgetRatio` (0.4) values need tuning on real
  long sessions; a before/after comparison should be recorded during verification.
- Should a later change add observer-empty backoff or a cheaper observer model setting?
- Should a future change rename/unify `vcc_recall` once both transcript and observation
  recall are established, or add reflector/dropper stages to fold old observations?
- Observation length cap (400 runes, fixed) may need tuning after real-session trials.
