## MODIFIED Requirements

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

## ADDED Requirements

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
