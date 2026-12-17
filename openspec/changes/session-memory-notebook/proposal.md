## Why

Compaction currently trades the dropped transcript for a single flat summary. Even with the
deterministic VCC summary manager, everything that is cut from active context survives only
as free-form prose; recovering a specific detail requires the model to think of calling
`vcc_recall` and to guess what to search for. Workspace memory (`curated-agent-memory`) is
bounded and curated for durable facts, so it must not absorb every session-specific detail.

Observational memory (OM) showed that most of its benefit comes from a much smaller subset:
an append-only per-session notebook of short, id-tagged observations recorded at compaction
time, rendered deterministically into the summary under a token budget, and traceable back
to the exact source `#N` entries. PicoClaw already has the other half (the deterministic VCC
compiler, the stable `#N` append-only transcript index, `vcc_recall`, and the
`ContextManager` seam), so this change adds the notebook as an opt-in concern on top instead
of porting OM's full pipeline.

## What Changes

- New opt-in context manager `"notebook"` (`agents.defaults.context_manager: "notebook"`)
  that composes a session notebook section with the existing deterministic VCC transcript
  summary, joined by `\n\n---\n\n`. `legacy`, `vcc` and `seahorse` behavior is unchanged.
- New append-only sidecar ledger `<session base>.notebook.jsonl` next to the session JSONL,
  storing one record per observer pass (`covered_through` source index plus validated
  observations with deterministic 12-hex ids and source `#N` references). Existing session
  JSONL and metadata are never rewritten; Clear removes the sidecar.
- Synchronous observer inside `Compact`, run on the prefix being cut before truncation:
  bounded chunk, session model, no tools, timeout, JSON response validation, and reuse of
  the workspace-memory content screening. On timeout/error/malformed output the observer is
  skipped with a warning; compaction still produces the VCC summary and the unchanged
  coverage frontier lets the next compaction catch up from the append-only transcript.
- Deterministic, LLM-free budgeted renderer: VCC summary is fitted to its share of the
  summary budget, the notebook selects the newest observations that fit the remaining
  budget (rendered chronologically, with an omitted-count note), and the combined summary is
  stored/truncated/evented like the VCC manager.
- `vcc_recall` gains an `id` selector that resolves an observation id from the current
  session's notebook and returns the observation plus its exact source `#N` entries;
  `vcc_recall` is registered for both `"vcc"` and `"notebook"` context managers.
- Settings live in `agents.defaults.context_manager_config` (camelCase, like VCC):
  `summaryMaxTokens` (default 1600), `vccBudgetRatio` (default 0.4),
  `observerTimeoutSeconds` (default 30), `observerChunkMaxTokens` (default 1500).

No breaking change: the default context manager remains `legacy`, and the feature is
selected explicitly. Out of scope for this change: reflector, LLM dropper/folding,
background or idle triggers, per-role models/thinking/fallback, `/om:*` commands, passive
mode/debug dumps, branches/scope, tail retention, embeddings/session search, and external
memory providers.

## Capabilities

### New Capabilities

- `session-notebook`: per-session append-only observation notebook for the composite
  `"notebook"` context manager — ledger format and deterministic ids, observer prompt and
  validation contract, synchronous compaction-time observation with graceful failure and
  coverage catch-up, deterministic budgeted rendering with the VCC summary, settings, and
  Clear lifecycle.

### Modified Capabilities

- `vcc-recall`: registration is widened from `"vcc"` only to `"vcc"` and `"notebook"`, and a
  new observation-id retrieval requirement resolves notebook ids to their exact source
  `#N` entries.

## Impact

- **Code**: new pure-Go package `pkg/sessionnotes` (ledger, projection, validation, prompt
  builder, renderer, recall lookup, settings); new sidecar path helper in `pkg/memory`;
  exported screening helper in `pkg/agentmemory`; new
  `pkg/agent/context_notebook.go` and observer runner; `pkg/agent/instance.go` registers
  `vcc_recall` for `"vcc"` and `"notebook"`; `pkg/tools/vcc_recall.go` gains the `id`
  selector. Reuses `pkg/vcc` compilation, token estimation and JSONL entry loading.
- **Storage**: one new append-only sidecar per session,
  `<sessionsDir>/<session base>.notebook.jsonl`; no changes to session JSONL, `meta.json`,
  workspace memory files, or channel protocols.
- **Docs/DOX**: `docs/guides/configuration.md`, `docs/reference/tools_configuration.md`,
  `pkg/AGENTS.md`, `pkg/agent/AGENTS.md`, `pkg/tools/AGENTS.md`, and new
  `pkg/sessionnotes/AGENTS.md`.
- **Build**: pure Go, no new dependencies, `-tags goolm,stdjson` compatible.
- **Out of scope**: OM's reflector/dropper stages, background scheduling, per-role model
  overrides, UI commands, multi-branch sessions, and changes to the `"vcc"` manager's own
  output.
