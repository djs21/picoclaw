# Project Instructions

## Purpose
Bounded workspace memory stores: `memory/MEMORY.md` (target `memory`, default
2200 runes) and `USER.md` (target `user`, default 1375 runes), plus validation,
screening, backup/restore, audit, and prompt rendering helpers.

## Ownership
Parent: `pkg/AGENTS.md`. Imported by `pkg/agent` (prompt rendering) and
`pkg/tools` (`memory` tool). Must not import `pkg/agent` or `pkg/tools`.

## Local Contracts
- Entries are trimmed non-empty strings separated by a line containing only
  `§`; canonical serialization joins with `\n§\n` plus a trailing newline.
  Usage counts runes over the canonical entries (separators included, heading
  excluded). Files without a `§` line load as one legacy entry and are never
  rewritten on load.
- `Store.Apply` applies one batch in memory and validates the final state:
  unique-substring matching for `patch`/`remove`, duplicate rejection,
  over-budget errors carrying used/max, exact characters to free, and current
  entries, and content screening for invisible/control runes plus the documented
  instruction-override/credential-exfiltration denylist. Screening is a
  guardrail, not a security boundary.
- Committed writes atomically back up the previous target raw content to
  `memory/.backups/<name>`, write the target via `fileutil.WriteFileAtomic`, and
  append one JSON line to `memory/memory_audit.jsonl`. Failed/rejected batches
  touch neither. `restore` is a single-op batch that swaps target and backup
  (undoable), errors `restore_missing` without a backup, and is audited.
- `RenderSection` / `RenderGuidance` parameterize the write-tool name; an empty
  name must not mention the tool, while over-budget notes always point at
  `read_file` for the full file.

## Work Guidance
Keep files under 400 LOC; prompt rendering and tool registration live in
`pkg/agent` / `pkg/tools`, not here.

## Verification
`go test -tags goolm,stdjson ./pkg/agentmemory/...`

## Child DOX Index
(none)
