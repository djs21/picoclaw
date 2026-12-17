## Context

Workspace memory is injected into every system prompt by `ContextBuilder`:

- `MemoryStore.GetMemoryContext` (`pkg/agent/memory.go:132-160`) renders the entire
  `memory/MEMORY.md` plus `GetRecentDailyNotes(3)` under the `context.memory` prompt part
  (`pkg/agent/context.go:328-341`).
- `USER.md` is loaded separately by `LoadBootstrapFiles` (`pkg/agent/context.go:765-792`,
  `pkg/agent/definition.go:56-58,120-140`) and printed under the workspace part.
- The only steering is the identity line "**Memory** - ... update `<workspace>/memory/MEMORY.md`"
  (`pkg/agent/context.go:187`) and the path listing (`context.go:203-204`); the model writes
  the file with the generic `edit_file` tool registered in `pkg/agent/instance.go:152-155`.
- The prompt cache invalidates on mtime changes of `MEMORY.md` (`context.go:556-562,649`)
  and the other tracked bootstrap files (`definition.go:120-140`).
- Daily notes (`AppendToday`, `ReadToday`) are unused by production code; the model writes
  files directly when it chooses to.
- Config and tool surfaces: `ToolsConfig` (`pkg/config/config.go:1022-1049`), defaults in
  `pkg/config/defaults.go:380-440`, `IsToolEnabled` switch (`config.go:1768-1802`),
  example JSON (`config/config.example.json:318+`), dashboard catalog
  (`web/backend/api/tools.go:71-135`), lazy-loading registration (`instance.go:116-127`).

Constraints:

- `pkg/tools` cannot import `pkg/agent` (import cycle), so the store/render/validation code
  must live in a package both can import.
- `pkg/memory` owns session JSONL storage; reusing it for workspace files would mix two
  unrelated layouts.
- Prompt guidance that names a tool must be gated on that tool being enabled: lazy loading
  hides schemas, and config-disabled tools must not be advertised
  (`pkg/tools/AGENTS.md`).
- Tool cross-cutting procedure: registration (`instance.go`), config fields and defaults,
  `config/config.example.json`, dashboard catalog and tests, docs, DOX updates.
- Node assembly stays pure Go, no new dependencies, `-tags goolm,stdjson` compatible.

## Goals / Non-Goals

**Goals:**

- Hard-bounded long-term memory for `memory/MEMORY.md` and `USER.md`, with one controlled
  write door (`memory` tool) that enforces duplicates, budgets, and content screening.
- Prompt shows capacity and curation rules; over-budget legacy content is clipped with an
  explanation, never silently dropped.
- Previous-version backup and restore, plus an append-only audit log.
- Stop injecting daily notes wholesale when the feature is enabled.
- Feature-off path is byte-for-byte today's behavior.

**Non-Goals:**

- Conversation memory / compaction-time notes or background learning passes.
- Semantic search, embeddings, or session search.
- External memory providers.
- Freezing the prompt snapshot mid-session.
- Cross-process locking or multi-writer coordination for one workspace.
- Changing `USER.md`'s identity/bootstrap semantics beyond bounding and routing writes.

## Decisions

**D1 — New shared package `pkg/agentmemory`.**
Owns the entry model, delimiter parsing/serialization, usage counting, budgets, screening,
prompt rendering, backup and audit. Imported by `pkg/agent` (prompt and `MemoryStore` wiring)
and `pkg/tools` (the `memory` tool and the edit guard). Rationale: both sides need the same
rules, and neither may import the other. *Alternative rejected:* putting the store in
`pkg/agent` (cycle) or `pkg/memory` (that package is session JSONL storage with a different
file-layout contract). *Alternative rejected:* duplicating parse/serialize in both packages.

**D2 — Canonical entry format: entries separated by a line containing only `§`.**
Canonical serialization joins trimmed entries with `\n§\n`. Loading splits on lines equal to
`§`, trims, and drops empty entries; a file with no `§` line is one legacy entry. Loading
never writes; the first successful `memory` write canonicalizes. Usage is the rune count of
the serialized entries including separators (header text excluded), so the number the model
sees is the number the budget check uses. *Alternative rejected:* markdown bullet parsing
(ambiguous with prose, loses multi-line entries) and JSON/YAML storage (not human editable,
changes what users already edit by hand). The seed `workspace/memory/MEMORY.md` keeps
human-readable markdown; its headings simply live inside entries until curated.

**D3 — Two config surfaces: caps under `memory`, tool toggle under `tools.memory`.**
`MemoryConfig{MaxChars, UserMaxChars}` (`json:"memory,omitempty"`, defaults 2200 / 1375)
controls prompt bounds and write budgets regardless of write path.
`ToolsConfig.Memory ToolConfig` (`json:"memory"`) with default `Enabled: true` controls the
tool, the prompt guidance, and the edit-file guard, so setting it false restores exactly the
legacy behavior. `IsToolEnabled` gains an explicit `"memory"` case.
*Alternative rejected:* one combined `tools.memory` block (prompt bounds would disappear
when the tool is disabled, reintroducing unbounded prompts) and env-only settings
(undiscoverable; every other tool has config fields and a dashboard catalog entry).

**D4 — Single write door with batch operations and whole-batch validation.**
`memory` tool schema: `target` (`memory` | `user`) plus one or more operations:
`add{content}`, `patch{old_text, content}`, `remove{old_text}`, `restore{}`. `patch` and
`remove` use unique substring matching (zero or multiple matches → error with the current
entries). All operations in a batch are applied to an in-memory copy and validated as final
state (duplicates, screening, budget); only then is the file committed atomically. An
over-budget result returns used/max, the exact number of characters to free, and the
current entries, so the model can consolidate and retry in the same turn. `restore` is a
single-operation batch. *Alternative rejected:* per-operation limit checks (a batch that
removes and adds could be wrongly rejected), free-form overwrite action (bypasses
duplicates/budget/screening discipline), and separate tools per store (schema and guidance
duplication).

**D5 — Screening in the store layer, documented as a guardrail not a boundary.**
Reject entries containing invisible/control runes (zero-width, bidi controls, non-printable
control runes) or patterns from a small documented denylist (instruction overrides,
credential-exfiltration phrasing). Rejections name the reason and write nothing.
*Alternative rejected:* no screening (memory is injected into the system prompt; the
project's own docs treat prompt-injected memory as sensitive) and borrowing the evolution
draft scanner (different ruleset; it screens skill drafts, not prompt memory). Document
that this is heuristic, that `read_file`/`exec` are not screened, and that user edits from
disk are trusted.

**D6 — `USER.md` moves behind the same bounded store.**
With the feature enabled, `ContextBuilder` no longer includes `USER.md` in
`LoadBootstrapFiles`; the user store is rendered in the `context.memory` part with its own
usage header and 1375-character budget. With the feature disabled, `USER.md` stays in the
bootstrap part exactly as today. *Alternative rejected:* leave `USER.md` unbounded (the
second growth vector stays, and the two memory files would follow different rules).

**D7 — Prompt integration and guidance gating in `ContextBuilder`.**
`ContextBuilder` gains a memory-options setter (`WithMemoryConfig(enabled, limits)`) called
from `instance.go`, mirroring `WithSplitOnMarker`. When enabled:
- `context.memory` renders each store's header (name, usage percent, used/max chars) and
  entries, then curation guidance (what to save, what to skip, consolidate at ≥80%).
- Guidance names the `memory` tool only when the tool is enabled; a guard test mirrors
  `pkg/agent/vcc_note_guard_test.go`.
- An over-budget legacy store renders at most the budgeted runes plus an overflow note
  (remaining character count, "consolidate with `memory`", full file via `read_file`).
- Daily notes are excluded from `GetMemoryContext`; their paths remain listed as readable
  workspace files.
When disabled: `GetMemoryContext` and `LoadBootstrapFiles` produce exactly today's output.
*Alternative rejected:* always keeping the old one-line "update MEMORY.md" instruction
(conflicts with the write guard) and rendering guidance unconditionally (names a tool that
may not exist).

**D8 — Keep live prompt freshness; no frozen snapshot.**
PicoClaw already rebuilds the cached prompt when tracked file mtimes change, so a write is
visible on the next turn. Rationale: avoids the "saved but not visible in this session"
confusion documented by Hermes and needs no extra state. Trade-off: each memory write
invalidates the cached prompt and rebuilds it once (rare; bounded by budget). *Alternative
rejected:* Hermes-style frozen snapshot captured at session start (would need a new
per-session cache and a second visibility rule to document).

**D9 — Guard inside `edit_file`, configured per agent instance.**
`EditFileTool` accepts protected paths (absolute, workspace-owned) and refuses any
create/overwrite/append/patch touching them with a message directing to `memory`. Paths are
supplied in `instance.go` only when the memory tool is enabled: `MEMORY.md` under the
workspace memory dir and `USER.md` at the workspace root. Reads are untouched; `exec` is an
explicit, documented escape hatch. *Alternative rejected:* guarding inside the memory tool
only (bundled file tools still bypass the contract) and blocking files by name globally
(conflicts with... no user files should be named that way, but per-instance wiring keeps the
disabled path clean).

**D10 — Backup and audit layout.**
`memory/.backups/MEMORY.md` and `memory/.backups/USER.md` hold the previous content of each
target; `memory/memory_audit.jsonl` gets one append-only record per committed write:
`timestamp`, `target`, operation counts, `chars_before`, `chars_after`, and backup path.
`restore` is itself a recorded write (so it can be undone). Rejected batches touch neither.
Backup files are not tracked by prompt source paths and are never rendered. Single backup
per target; the audit log is the history. *Alternative rejected:* one backup per revision
(unbounded file count on constrained hardware) and audit inside the markdown file (would be
injected into the prompt).

**D11 — Registration, catalog, and lazy loading.**
`memory` is registered in `pkg/agent/instance.go` beside `edit_file` via the existing
`registerTool` closure, so lazy loading hides its schema and lists it in the deferred
manifest. Config: `ToolsConfig.Memory`, default `Enabled: true`, `config/config.example.json`
entry, explicit `IsToolEnabled("memory")` case, dashboard catalog entry in
`web/backend/api/tools.go` with its test, and docs in `docs/reference/tools_configuration.md`
and `docs/guides/configuration.md`. *Alternative rejected:* registering in
`registerSharedTools` (it lacks the per-agent workspace and would share one store across
agents; each agent has its own workspace memory).

**D12 — File decomposition (<400 LOC each).**

| File | Role | Est. LOC |
|---|---|---|
| `pkg/agentmemory/store.go` | targets, load/save, parse/serialize, usage, atomic commit | ~200 |
| `pkg/agentmemory/ops.go` | add/patch/remove/restore batch application and matching | ~160 |
| `pkg/agentmemory/validate.go` | duplicates, budget, screening denylist + invisible runes | ~140 |
| `pkg/agentmemory/render.go` | prompt headers, entries, guidance, clipping | ~130 |
| `pkg/agentmemory/backup.go` | previous-version backup + audit log | ~110 |
| `pkg/tools/memory.go` | `Tool` impl, JSON arg parsing, error rendering | ~200 |
| `pkg/tools/fs/edit.go` (edit) | protected path set + refusal | +40 |
| `pkg/agent/memory.go` (edit) | bounded accessors, legacy passthrough | +60 |
| `pkg/agent/context.go` (edit) | memory part, USER.md routing, options | +50 |
| `pkg/agent/instance.go` (edit) | store wiring, tool registration, guard paths | +25 |
| `pkg/config` (edit) | `MemoryConfig`, `ToolsConfig.Memory`, defaults, switch | +40 |
| `web/backend/api/tools.go` (edit) | catalog entry | +8 |

## Risks / Trade-offs

- **Weak models skip the tool or claim a save they never made** → tool errors are explicit
  and actionable; docs tell users to verify the file; tests cover error messages; the old
  "update MEMORY.md" line is removed only when the tool is registered.
- **Screening false positives or negatives** → denylist is small and documented; errors name
  the matched reason so the model can rephrase; `read_file` remains available; treated as a
  guardrail, not a security boundary.
- **Existing users have over-budget free-form MEMORY.md** → prompt clips with an overflow
  note and points to `read_file`; the first write only succeeds after consolidation; no file
  is rewritten at upgrade time.
- **Daily notes no longer auto-injected** → documented behavior change with opt-out
  (`tools.memory.enabled=false`); files stay readable; tests pin both paths.
- **Prompt ordering changes** (`USER.md` moves from bootstrap to memory part) → only while
  enabled; disabled-path tests assert byte-identical output.
- **Cache invalidation on each write** → writes are rare and bounded; rebuild cost is the
  same as the current flow when a model edits MEMORY.md today.
- **`exec` bypasses the write guard** → documented escape hatch; store always reads from
  disk so manual edits remain valid.
- **Concurrent writers** → in-process per-store mutex plus atomic rename; one agent per
  workspace assumed (documented); cross-process locking out of scope.
- **Budget counted in runes, not tokens** → deterministic and cheap; prompt footprint stays
  bounded (~2.2k + ~1.4k runes, well under typical token estimates).

## Migration Plan

- Deploy: no data migration runs. On first load, existing `MEMORY.md`/`USER.md` are parsed
  as a single legacy entry; the file stays untouched until the first successful `memory`
  write. Existing configs gain defaults from `DefaultConfig` (`tools.memory.enabled=true`,
  `memory.max_chars=2200`, `memory.user_max_chars=1375`).
- Rollback: set `tools.memory.enabled=false` (restores legacy prompt rendering, daily-note
  injection, and unguarded writes). If a canonicalized file needs the previous version,
  `memory/.backups/<target>` or the audit log record holds it; users may edit the markdown
  files directly at any time.

## Open Questions

- Exact default caps (2200 / 1375 runes) are copied from Hermes' public defaults; revisit
  after dogfooding on typical PicoClaw sessions.
- Initial screening denylist wording may need tuning to avoid false positives in normal
  notes; keep the list in one table with tests per pattern.
- Whether `USER.md` curation guidance should be tailored separately from `MEMORY.md`
  guidance (start with one shared block mentioning both targets).
