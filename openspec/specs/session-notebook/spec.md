# session-notebook Specification

## Purpose
TBD - created by syncing change session-memory-notebook. Update Purpose after syncing.
## Requirements
### Requirement: REQ-1 Context manager selection and lifecycle
**REQ-1 SHALL** register a `ContextManager` named `"notebook"` so setting
`agents.defaults.context_manager` to `"notebook"` selects the composite notebook manager,
with `Assemble` returning the persistent session history and summary as-is, `Ingest` as a
no-op, and `Clear` resetting the session history and summary and removing the session's
notebook sidecar. `legacy`, `vcc` and `seahorse` managers and unknown-name fallback MUST
keep their existing behavior.

#### Scenario: Notebook manager is selected
- **WHEN** `agents.defaults.context_manager` is `"notebook"` and an `AgentLoop` resolves its context manager
- **THEN** the active manager is the notebook manager registered through `RegisterContextManager`

#### Scenario: Assemble and Ingest pass through
- **WHEN** `Assemble` is called for a session and `Ingest` is called for a persisted message
- **THEN** `Assemble` returns the session store's current history and summary unchanged and `Ingest` performs no ledger write

#### Scenario: Clear resets session and notebook
- **WHEN** `Clear` is called for a session key
- **THEN** history is set empty, summary is set empty, the session is saved, and the session's notebook sidecar file is removed

#### Scenario: Other managers are unaffected
- **WHEN** `context_manager` is `"legacy"`, `"vcc"` or `"seahorse"`
- **THEN** no notebook ledger is read or written and their existing compaction behavior is unchanged

### Requirement: REQ-2 Append-only notebook ledger and deterministic ids
**REQ-2 SHALL** store notebook records in an append-only JSONL sidecar at
`<sessionsDir>/<SessionFileBase(sessionKey)>.notebook.jsonl`, where each line is one
completed observer pass containing `type: "observer_pass"`, a `covered_through` source
index, a `created_at` timestamp, and a list of observations `{id, content, source_indices}`.
Observation ids MUST be 12 lowercase hex characters derived deterministically from the
session key, normalized content, and sorted source indices. Loading MUST ignore malformed or
unknown lines, projection MUST dedupe ids keeping the first occurrence, and the coverage
frontier MUST be the maximum `covered_through` of valid passes.

#### Scenario: Sidecar path follows session file naming
- **WHEN** a notebook record is written for session key `"telegram:123"`
- **THEN** the file is `<sessionsDir>/telegram_123.notebook.jsonl`, derived through the shared `pkg/memory` naming helper

#### Scenario: Deterministic observation id
- **WHEN** the same session key, observation content, and source indices are hashed twice
- **THEN** the derived 12-hex id is identical; changing any of the three inputs changes the id

#### Scenario: Append-only pass records
- **WHEN** an observer pass records two observations up to source index 17
- **THEN** exactly one JSON line with `covered_through: 17` and those two observations is appended, and earlier lines are untouched

#### Scenario: Corrupt ledger lines do not break loading
- **WHEN** the sidecar contains an invalid JSON line or an unknown record type
- **THEN** loading skips it and remaining valid passes still project observations and coverage

#### Scenario: Failed pass writes nothing
- **WHEN** an observer call fails validation, errors, or times out
- **THEN** no ledger line is appended and the coverage frontier is unchanged

### Requirement: REQ-3 Observer input, response contract and validation
**REQ-3 SHALL** build the observer input from uncovered source entries in the session's
`#N` index space, starting after the ledger's coverage frontier and ending at the current
compaction cut point, capped by `observerChunkMaxTokens` with each included entry carrying
its `#N` label and the allowed index list. The observer MUST be called with the session
agent's configured `LLMProvider` and model, no tools, and a timeout of
`observerTimeoutSeconds`. Its response MUST be exactly one JSON object of the form
`{"observations":[{"content":"...","source_indices":[12,15]}]}`.

#### Scenario: First observation pass
- **WHEN** a session has no notebook entries and its transcript has source entries `#0..#5`
- **THEN** the observer prompt contains entries `#0..#5` with their indices and the allowed list is `[0,1,2,3,4,5]`

#### Scenario: Chunk cap limits the pass
- **WHEN** uncovered entries exceed `observerChunkMaxTokens`
- **THEN** the chunk contains a prefix of the uncovered entries within the token cap and `covered_through` advances only to the last included source index

#### Scenario: Valid observations are accepted
- **WHEN** the observer returns one-line non-empty content for a source index inside the allowed list
- **THEN** the observation is recorded with the deterministic id and sorted unique source indices

#### Scenario: Invalid observation rejects the whole pass
- **WHEN** any returned observation has empty or multi-line content, exceeds 400 runes, fails the shared prompt-injection/invisible-rune screening, or cites an index outside the allowed list
- **THEN** the pass is rejected, a warning is logged, no ledger line is written, and compaction continues

#### Scenario: Valid empty observation list advances coverage
- **WHEN** the observer returns valid JSON with `"observations": []`
- **THEN** one pass line is appended with the chunk's `covered_through` and zero observations

### Requirement: REQ-4 Synchronous compaction and composite summary
**REQ-4 SHALL** run the observer synchronously inside `Compact` on the prefix about to be
cut (respecting the same threshold skip and proactive/retry behavior as the VCC manager),
compile the VCC summary for that prefix with the existing `SourceIndices` mapping, pass
only the VCC portion of the stored previous summary when it contains the
`\n\n---\n\n` separator, and persist a combined summary as
`<notebookSection>\n\n---\n\n<vccSummary>` (or the VCC summary alone when the notebook
section is empty). `Compact` MUST finish with `SetSummary`, `TruncateHistory(0)`, `Save`,
and the compress/summarize runtime events, leaving raw JSONL lines intact.

#### Scenario: Combined summary written and history truncated
- **WHEN** compaction proceeds with recorded observations and a non-empty VCC summary
- **THEN** the stored summary contains the notebook section, the separator, and the VCC summary, history is truncated with `TruncateHistory(0)`, the session is saved, and compress and summarize events are emitted

#### Scenario: VCC merge uses only the previous VCC half
- **WHEN** the stored previous summary contains `<oldNotebook>\n\n---\n\n<oldVCC>`
- **THEN** `Compile` receives only `<oldVCC>` as `PreviousSummary`, while the new notebook section is rebuilt from the ledger

#### Scenario: Summarize threshold skip performs no observer call
- **WHEN** `Compact` is called with reason `summarize` and the history is at or below the summarize thresholds
- **THEN** neither the observer nor VCC compilation runs and no ledger or summary change is made

#### Scenario: Raw transcript remains addressable
- **WHEN** compaction truncates active history
- **THEN** the session JSONL still contains every original line so observation source `#N` references remain resolvable

### Requirement: REQ-5 Deterministic budgeted rendering
**REQ-5 SHALL** render the notebook section without any LLM call. The summary budget
defaults to `summaryMaxTokens` (1600 tokens) and is capped by `req.Budget` when positive;
the VCC summary is fitted to `vccBudgetRatio` (default 0.4) of that total; the notebook
budget is the remainder after the actual VCC tokens and a 20-token separator reserve, and
the notebook section is omitted when that remainder is below 32 tokens. Within the notebook
budget, observations are selected newest-first using line cost `ceil(runes/4)+1` and
rendered in chronological order as `[<id>] #12,#15 <content>` under a short instructions
preamble that explains conflict precedence and `vcc_recall` id lookup. When observations
are omitted for budget, an explicit omitted-count note is appended.

#### Scenario: Newest observations fit the budget
- **WHEN** the ledger has more observations than fit in the notebook budget
- **THEN** the newest observations that fit are rendered in chronological order and the section ends with a note stating how many older observations were omitted

#### Scenario: Deterministic output
- **WHEN** the same ledger and budget are rendered twice
- **THEN** the notebook section bytes are identical and no provider or network call is made

#### Scenario: Tiny notebook budget omits the notebook section
- **WHEN** the remaining budget after VCC tokens and the 20-token reserve is below 32 tokens
- **THEN** the stored summary is the VCC summary alone with no separator or notebook section

### Requirement: REQ-6 Graceful failure and coverage catch-up
**REQ-6 SHALL** treat observer failures (timeout, provider error, malformed response, or
validation rejection) as non-fatal: log a warning, write no ledger line, keep coverage
unchanged, and still complete compaction using the VCC summary. On the next compaction the
observer input MUST include uncovered source entries from the append-only JSONL transcript
even when those entries were already dropped from active history, bounded by the chunk cap,
so a transient observer failure does not lose the chance to note those turns.

#### Scenario: Observer timeout still compacts
- **WHEN** the observer provider call exceeds `observerTimeoutSeconds`
- **THEN** compaction succeeds with the VCC summary, a warning is logged, and the notebook sidecar is unchanged

#### Scenario: Catch-up after a failed observer
- **WHEN** the previous compaction failed the observer and the next compaction runs with a working observer
- **THEN** the observer prompt includes the earlier uncovered `#N` entries followed by new uncovered entries, and a successful pass advances coverage to the end of the observed chunk

#### Scenario: Previously covered entries are not re-observed
- **WHEN** a successful pass has `covered_through: N` and no new transcript entries exist
- **THEN** `Compact` skips the observer provider call

### Requirement: REQ-7 Settings and opt-in configuration
**REQ-7 SHALL** parse notebook settings from `agents.defaults.context_manager_config`
using camelCase keys `summaryMaxTokens`, `vccBudgetRatio`, `observerTimeoutSeconds`, and
`observerChunkMaxTokens`, with defaults `1600`, `0.4`, `30`, and `1500`. Invalid JSON MUST
cause factory construction to fail so `resolveContextManager` falls back to `legacy` like
VCC. The feature MUST remain opt-in through `context_manager: "notebook"` with no new
top-level config fields and no schema migration.

#### Scenario: Defaults apply with empty settings
- **WHEN** `context_manager_config` is empty or `{}`
- **THEN** the notebook manager uses summary budget 1600, VCC ratio 0.4, observer timeout 30 seconds, and observer chunk cap 1500 tokens

#### Scenario: Explicit settings override defaults
- **WHEN** `context_manager_config` sets `{"summaryMaxTokens":800,"vccBudgetRatio":0.5,"observerTimeoutSeconds":10,"observerChunkMaxTokens":600}`
- **THEN** the parsed settings carry those values and invalid or non-positive values are rejected or clamped to defaults as documented

#### Scenario: Invalid config JSON falls back to legacy
- **WHEN** `context_manager` is `"notebook"` and `context_manager_config` is malformed JSON
- **THEN** context manager resolution logs a warning and falls back to the legacy manager
