## MODIFIED Requirements

### Requirement: REQ-4 Compact (summarize + truncate)
**REQ-4 SHALL** compress conversation history via `Compact`: build a fresh summary via the VCC compiler, merge with any previous summary, persist the summary and truncate the history *append-only* via `session.SessionStore`, so the raw transcript survives on disk for `vcc_recall`.

#### Scenario: Compact writes summary and truncates append-only
- **WHEN** `Compact(ctx, &CompactRequest{SessionKey, Reason, Budget})` runs
- **THEN** calls `SetSummary`, `TruncateHistory(sessionKey, 0)`, and `Save` on the session store (`session_store.go:23,27,29`), and never calls `SetHistory` with an empty slice

#### Scenario: Compacted turns remain on disk
- **WHEN** a session is compacted
- **THEN** `{sanitized_key}.jsonl` keeps every previously persisted line, `GetHistory` returns only the lines after `meta.skip`, and `vcc_recall` can still read the compacted lines

#### Scenario: Compact does not reclaim storage
- **WHEN** a session has been compacted many times
- **THEN** the file grows monotonically and reclamation stays an explicit operator action via `JSONLStore.Compact` (`pkg/memory/jsonl.go:796`), which MUST NOT run automatically on sessions whose summary advertises recall

#### Scenario: Compact emits summarize event
- **WHEN** summarization completes
- **THEN** emits `KindAgentSessionSummarize` with `SessionSummarizePayload` (`pkg/events/kind.go:21`; `pkg/agent/event_payloads.go:109-114`)

#### Scenario: Compact on retry uses aggressive budget
- **WHEN** `Reason == ContextCompressReasonRetry` (`event_payloads.go:96`) and `Budget > 0`
- **THEN** compacts aggressively to fit under budget (mirrors seahorse `CompactUntilUnder` path, `context_seahorse.go:136-138`)

#### Scenario: Nil compact request is a no-op
- **WHEN** `Compact` receives a nil `*CompactRequest`
- **THEN** returns nil (mirrors seahorse `context_seahorse.go:130-132`)

### Requirement: REQ-8 Merge semantics
**REQ-8 SHALL** merge a previous summary with a fresh one: preserve sticky sections, take fresh-only for volatile sections, dedup line-level, and append a trailing recall note once — a note that names only tools the owning agent actually registers.

#### Scenario: Sticky sections merge prev + fresh
- **WHEN** merging Session Goal / Commits / User Preferences / Files And Changes
- **THEN** result = line-level dedup of prev then fresh, capped per section (algo spec `summarize.ts:145`)

#### Scenario: Recall note appended once after merge
- **WHEN** producing the final summary and the owning agent has `vcc_recall` registered
- **THEN** `RECALL_NOTE` is appended once after merge-with-previous, not inside the brief transcript (algo spec `summarize.ts:179-191`), and it names `vcc_recall` because that tool exists

#### Scenario: Prior note stripped before merge
- **WHEN** a previous summary contains a trailing recall note
- **THEN** it is stripped via `stripRecallNote` before merging (algo spec `summarize.ts:207`), for both the tool note and the transcript fallback note

#### Scenario: Truthful fallback when recall is unavailable
- **WHEN** the owning agent does not have `vcc_recall` registered (for example `context_manager: "legacy"`, or the tool was dropped by an allowlist)
- **THEN** the compiler appends the transcript fallback note (`vcc.TRANSCRIPT_NOTE`) instead, or no note at all, and never instructs the agent to call an unregistered tool

#### Scenario: Templates never name unregistered tools
- **WHEN** the guard test scans summary templates for tool names
- **THEN** every backticked or bare tool name it finds is present in the built-in tool registry, so a future phantom instruction fails CI instead of a turn

## ADDED Requirements

### Requirement: REQ-11 Compaction triggers
**REQ-11 SHALL** compact only when the session actually needs it: `proactive`/`retry` compress immediately, while post-turn `summarize` compacts only past the configured thresholds.

#### Scenario: Post-turn summarize respects thresholds
- **WHEN** `Compact` is called with `Reason == ContextCompressReasonSummarize`
- **THEN** it compiles only when `len(GetHistory) > agents.defaults.summarize_message_threshold` or the estimated tokens exceed `ContextWindow * summarize_token_percent / 100`, mirroring `legacyContextManager.maybeSummarize` (`pkg/agent/context_legacy.go:89`)

#### Scenario: Below-threshold summarize leaves history intact
- **WHEN** a short turn finishes with `Reason == ContextCompressReasonSummarize`
- **THEN** no summary is written and `GetHistory` still returns every message, so a session is no longer rewritten on every turn

#### Scenario: Budget compression is immediate
- **WHEN** `Reason` is `proactive_budget` or `llm_retry`
- **THEN** the session is compiled and truncated immediately, regardless of the summarize thresholds
