# Project Instructions

## Purpose
Session notebook primitives for the opt-in composite `"notebook"` context manager:
settings, append-only observation ledger, deterministic observation ids, observer
prompt/response validation, bounded deterministic renderer, and observation-id recall.

## Ownership
Parent: `pkg/AGENTS.md`. Pure Go package; must not import `pkg/agent` or `pkg/tools`.
Provider calls and manager wiring live in `pkg/agent`; tool wiring lives in `pkg/tools`.

## Local Contracts
- Sidecar path comes from `memory.SessionNotebookPath(dir, key)`:
  `<sanitized session base>.notebook.jsonl`. One JSONL line per observer pass
  (`type: "observer_pass"`, `covered_through`, `created_at`,
  `observations[{id, content, source_indices}]`); malformed/unknown lines are skipped.
  Projections dedupe observation ids keeping the first occurrence; coverage starts at
  `-1` (nothing covered) and is the maximum valid `covered_through`.
- Observation ids are 12 lowercase hex characters derived from sha256 of
  `sessionKey + "\x00" + trimmedContent + "\x00" + sortedUniqueSourceIndices`.
- `ParseObserverResponse` requires exactly one JSON object with an `observations` array.
  Each non-empty entry is single-line, ≤400 runes, passes `agentmemory.ScreenEntry`
  (shared guardrail, not a security boundary), and cites sorted unique `source_indices`
  from the chunk's allowed list. An empty list is valid.
- `SelectChunk` selects uncovered source entries in `(coverage, cutEnd]` from
  `vcc.LoadEntries`, serializes `[#N] role: text` lines, and caps tokens at the configured
  chunk budget (final entry may be truncated). `EstimateTokens` uses `ceil(runes/4)+1`.
- `RenderNotebookSection` is deterministic and LLM-free: preamble, newest observations
  selected to fit the notebook budget, rendered chronologically with an omitted-count note.
  Shared constants: `Separator` (`\n\n---\n\n`), `SeparatorReserveTokens` (20),
  `MinMemoryBudgetTokens` (32). Because VCC summaries contain their own `---` separators,
  `SplitSummary` treats a summary as combined only when it starts with the notebook preamble.
- `RecallObservation` validates a 12-hex id, resolves it from the given sidecar, renders the
  observation line plus exact `#N` source entries (missing/unparsable sources are marked
  unavailable), and caps output at 50 KB.

## Work Guidance

## Verification
`go test -tags goolm,stdjson ./pkg/sessionnotes/...`

## Child DOX Index
(none)
