# vcc-recall Specification

## Purpose
TBD - created by archiving change vcc-recall. Update Purpose after archive.
## Requirements
### Requirement: REQ-1 Tool registration and lazy lifecycle
**REQ-1 SHALL** register a tool named `vcc_recall` in every agent instance whose effective `agents.defaults.context_manager` is `"vcc"` or `"notebook"`, honouring the existing lazy-loading lifecycle: core when `tools.lazy_loading.enabled` is false, deferred (`RegisterHidden`) when it is true.

#### Scenario: Registered under vcc and notebook context managers
- **WHEN** an agent instance is built and `agents.defaults.context_manager` is `"vcc"` or `"notebook"`
- **THEN** `registerTool` (`pkg/agent/instance.go:121-128`) is called with `tools.NewVCCRecallTool(sessionsDir)`

#### Scenario: Absent for other context managers
- **WHEN** `agents.defaults.context_manager` is `"legacy"` or `"seahorse"`
- **THEN** no tool named `vcc_recall` is registered, so the deferred-tool manifest (`ToolRegistry.SnapshotManifest`, `pkg/tools/registry.go:250`) never lists it

#### Scenario: Deferred when lazy loading is enabled
- **WHEN** `tools.lazy_loading.enabled` is true and `vcc_recall` is not in `tools.lazy_loading.core_tools`
- **THEN** the tool is registered via `RegisterHidden` (`registry.go:117`), appears in the manifest with its description only, and is promoted by `load_tool`, `tool_search_tool_regex`, or `AutoPromote` (`registry.go:284`) on a direct call when `auto_intercept` is true

#### Scenario: Core when lazy loading is disabled
- **WHEN** `tools.lazy_loading.enabled` is false
- **THEN** the tool is registered via `Register` (`registry.go:70`) and its full schema is part of every provider request

### Requirement: REQ-2 Stable `#N` index space
**REQ-2 SHALL** define one `#N` index space: the 0-based position of a persisted message line inside the session JSONL file (`{sanitized_session_key}.jsonl`), counting every line including lines hidden by truncation.

#### Scenario: Index survives compaction
- **WHEN** a session is compacted with `TruncateHistory` and later appends new messages
- **THEN** the `#N` of an older message is unchanged, because the JSONL file is append-only and truncation only advances `meta.skip` (`pkg/memory/jsonl.go:711-747`)

#### Scenario: Recall and summary refs agree
- **WHEN** a summary contains a `(#N)` ref
- **THEN** `vcc_recall` resolves that exact `#N` to the same message line, because both derive from the same exported helper rather than a local counting loop

#### Scenario: Truncation offset is visible to the compiler
- **WHEN** `Compact` compiles a history that starts after `meta.skip`
- **THEN** the adapter passes `CompileInput.SourceIndices[i] = offset + i`, where `offset` comes from the session store (`HistoryOffset`)

### Requirement: REQ-3 Retrieval modes
**REQ-3 SHALL** support the pi-vcc retrieval modes `query`, `range`, `expand`, `mode:"touched"`, `page`, and the argument-less recent window, with a picoclaw-specific surface that omits `scope`.

#### Scenario: Keyword query
- **WHEN** `vcc_recall({query: "auth token"})` is called
- **THEN** results are returned in BM25 score order, 5 per page, using OR-matched terms with IDF weighting (`SEARCH_PAGE_SIZE = 5`)

#### Scenario: Regex query
- **WHEN** the query is a valid regular expression that matches at least one entry
- **THEN** matches are returned in entry order, and when the pattern matches nothing the tool falls back to keyword matching

#### Scenario: Range
- **WHEN** `vcc_recall({range: [10, 40]})` is called
- **THEN** entries `#10..#40` are returned in order, 20 per page (`RANGE_PAGE_SIZE = 20`)

#### Scenario: Expand
- **WHEN** `vcc_recall({expand: [12]})` is called
- **THEN** the full untruncated content of entry `#12` is returned

#### Scenario: Touched files
- **WHEN** `vcc_recall({mode: "touched"})` is called
- **THEN** files touched by tool calls are aggregated by path with the `#N` indices that touched them

#### Scenario: No arguments returns the recent window
- **WHEN** `vcc_recall({})` is called with no selector
- **THEN** the last 25 entries (`RECENT_COUNT = 25`) are returned in order

### Requirement: REQ-4 Output discipline
**REQ-4 SHALL** report truncation and unused arguments honestly instead of silently dropping them.

#### Scenario: Result cap
- **WHEN** a single call would return more than 50 KB
- **THEN** the result is clipped and the first line states that it was clipped

#### Scenario: Page out of range
- **WHEN** `page` exceeds the available pages
- **THEN** the tool returns guidance naming the valid page range instead of an empty result

#### Scenario: Inapplicable argument
- **WHEN** a caller passes an argument the selected mode cannot use (for example `page` with `expand`)
- **THEN** the tool names that argument in its output

#### Scenario: Missing session file
- **WHEN** the session JSONL for the current session does not exist yet
- **THEN** the tool returns a plain "no session transcript yet" message and does not fail the turn

### Requirement: REQ-5 Session isolation
**REQ-5 SHALL** read only the JSONL file of the session carried in the tool context, and **MUST NOT** accept a path, session key, or session ID from tool arguments.

#### Scenario: Only the current session is searchable
- **WHEN** `vcc_recall` runs with any arguments
- **THEN** the resolved file is `filepath.Join(sessionsDir, memory.SessionFileBase(tools.ToolSessionKey(ctx)))`, independent of `restrict_to_workspace`

#### Scenario: No traversal through arguments
- **WHEN** a caller supplies path-like text in `query` or `expand`
- **THEN** it is treated as search text only and never as a filesystem path

#### Scenario: Corrupt lines are skipped
- **WHEN** the JSONL file contains a line that is not valid JSON
- **THEN** that line is skipped and the remaining entries keep their `#N` positions

### Requirement: REQ-6 Summary refs
**REQ-6 SHALL** emit `(#N)` refs in the brief transcript whenever the compiler is given `SourceIndices`, so that every ref is actionable by `vcc_recall`.

#### Scenario: Tool call lines carry a ref
- **WHEN** `CompileInput.SourceIndices` is non-empty
- **THEN** each rendered tool-call line in the brief transcript ends with `(#N)` (`pkg/vcc/brief_build.go:108-149`)

#### Scenario: Missing indices emit no ref
- **WHEN** `SourceIndices` is nil or shorter than `Messages`
- **THEN** no ref is rendered for the affected messages and the summary remains valid

### Requirement: REQ-7 Determinism and no model calls
**REQ-7 SHALL** implement retrieval without any LLM or network call, producing identical output for identical inputs.

#### Scenario: No provider dependency
- **WHEN** `vcc_recall` executes
- **THEN** no `providers.LLMProvider` is invoked and no network request is made

#### Scenario: Repeatable output
- **WHEN** the same call is executed twice against the same unchanged file
- **THEN** the returned text is byte-identical

### Requirement: REQ-8 Observation-id lookup
**REQ-8 SHALL** accept an `id` string argument on `vcc_recall` that validates a 12-lowercase-hex observation id, resolves it from the current session's notebook sidecar (derived only from the session key in tool context, never from arguments), and returns the matching observation line followed by its source entries rendered from the session JSONL using the stable `#N` index space.

#### Scenario: Observation resolves to source entries
- **WHEN** `vcc_recall({"id":"a1b2c3d4e5f6"})` is called for the current session and that observation cites source indices 12 and 15
- **THEN** the output includes the observation line with its id and content plus the exact transcript entries for `#12` and `#15` in source order

#### Scenario: Invalid id format
- **WHEN** `id` is not 12 lowercase hex characters
- **THEN** the tool returns an error naming the required format and performs no lookup

#### Scenario: Unknown id
- **WHEN** a valid id is not present in the current session's notebook
- **THEN** the tool returns a plain message stating that no observation with that id was found and does not fail the turn

#### Scenario: Missing source line is reported
- **WHEN** the observation cites a source index whose transcript line is missing or unparsable
- **THEN** the output reports that source entry as unavailable while still returning the observation and the available sources

#### Scenario: Only the current session is searched
- **WHEN** `id` is supplied
- **THEN** the notebook sidecar and session JSONL are resolved from `tools.ToolSessionKey(ctx)` and path-like text in other arguments cannot select another session

