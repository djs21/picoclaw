## Why

The long-term memory that PicoClaw injects into every system prompt is unbounded and
uncurated. `MemoryStore.GetMemoryContext` (`pkg/agent/memory.go:132-160`) renders the whole
`memory/MEMORY.md` plus the last three days of daily notes, the only steering is one line
telling the model to "update `memory/MEMORY.md`" (`pkg/agent/context.go:187`), and writes go
through the generic `edit_file` tool (`pkg/agent/instance.go:152-155`). Nothing limits
growth, merges duplicates, removes stale facts, or signals capacity, so on a long-lived
personal assistant the memory grows every session — and every turn pays for it, while
decisions and preferences drown in accumulated trivia.

Why now: this is a self-contained, deterministic fix (no extra model calls) with a proven
shape, and it is the prerequisite that keeps later conversation-memory work from stacking
another uncurated store on top of this one (issue list in the discussion: overlapping
"memory" concepts).

## What Changes

- Bounded, entry-delimited long-term memory: `memory/MEMORY.md` (agent notes) and
  `USER.md` (user profile) become lists of entries separated by a `§` line, each with a
  hard character budget (`memory.max_chars`, default 2200; `memory.user_max_chars`,
  default 1375). Existing free-form files are read as one legacy entry.
- New `memory` tool as the single controlled write door: batch `add` / `patch` / `remove`
  plus `restore`, target `memory` or `user`. It rejects exact duplicates, rejects an
  over-budget result with the exact number of characters to free and the current entries
  (so the model consolidates and retries in the same turn), and screens entries for
  embedded instructions / invisible characters.
- Prompt rendering shows each store's usage (`67% — 1,474/2,200 chars`) and entries, plus
  curation guidance: what to save, what to skip, and to consolidate above 80%.
- Generic file writes (`edit_file`) refuse to modify managed memory files while the memory
  tool is enabled and point to the `memory` tool; reading stays allowed.
- Every successful write backs up the previous content and appends an audit record;
  `memory` `restore` restores the previous version of a target.
- Daily notes are no longer injected wholesale into the prompt; they stay ordinary
  workspace files that the agent can read or append to when needed.
- **Behavior change (opt-out available):** when `tools.memory.enabled` is true (default)
  memory rendering is bounded, daily notes are not auto-loaded, and `edit_file` is guarded;
  setting `tools.memory.enabled=false` restores today's free-form rendering and writes
  exactly. No API, storage of sessions, or channel protocol changes.

## Capabilities

### New Capabilities

- `agent-memory`: bounded, curated workspace memory — entry store and budgets, the
  `memory` tool write contract, prompt rendering and curation guidance, write-path guard,
  and previous-version restore.

### Modified Capabilities

(none — no existing spec covers workspace memory)

## Impact

- **Code**: new `pkg/agentmemory` (entry store, budgets, rendering, validation, backup);
  `pkg/tools/memory.go`; `pkg/tools/fs/edit.go` (managed-path guard); `pkg/agent/memory.go`
  and `pkg/agent/context.go` (bounded rendering, guidance, daily-notes removal);
  `pkg/agent/instance.go` (registration, per-instance wiring); `pkg/config` (`MemoryConfig`,
  `ToolsConfig.Memory`, `IsToolEnabled`, defaults); `config/config.example.json`.
- **Dashboard**: `web/backend/api/tools.go` catalog entry `memory` plus tests.
- **Docs/DOX**: `docs/guides/configuration.md`, `docs/reference/tools_configuration.md`,
  `workspace/AGENT.md`, `workspace/memory/MEMORY.md`, `pkg/AGENTS.md` / `pkg/tools/AGENTS.md`
  / `pkg/agent/AGENTS.md`.
- **Storage**: `memory/MEMORY.md`, `USER.md` (canonical `§`-delimited entries), a backup
  file per store, and an append-only audit log under `memory/`. Existing files migrate in
  place by parsing; no file is rewritten until the first `memory` tool write.
- **Build**: pure Go, no new dependencies, `-tags goolm,stdjson` compatible.
- **Out of scope**: conversation memory bookkeeping / compaction-time notes (the discussed
  second option), background learning passes, external memory providers, session search,
  and freezing the memory snapshot mid-session (PicoClaw's mtime-invalidated prompt cache
  stays the freshness mechanism).
