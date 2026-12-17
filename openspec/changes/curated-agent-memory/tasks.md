## 0. Tracker and workflow mapping

Every group below is one sbeads bead and one atomic commit (root AGENTS.md workflow
convention). Bead ids are the contract between this file, `.orcflow/policy.yaml`, and the
workflow; do not renumber.

Epic: `picoclaw-y61` — curated bounded workspace memory (openspec `curated-agent-memory`).

| Group | Bead | Phase | Depends on |
|---|---|---|---|
| 1 | `picoclaw-y61.1` | store | — |
| 2 | `picoclaw-y61.2` | store | `picoclaw-y61.1` |
| 3 | `picoclaw-y61.3` | tool | `picoclaw-y61.2` |
| 4 | `picoclaw-y61.4` | prompt | `picoclaw-y61.3` |
| 5 | `picoclaw-y61.5` | wiring | `picoclaw-y61.4` |
| 6 | `picoclaw-y61.6` | guard | `picoclaw-y61.5` |
| 7 | `picoclaw-y61.7` | docs | `picoclaw-y61.6` |
| 8 | `picoclaw-y61.8` | verify | `picoclaw-y61.7` |

Claim with `sbeads claim <id> --agent <name>` before editing and read the DOX chain for every
file you expect to touch (`AGENTS.md`, `pkg/AGENTS.md`, then `pkg/agent/AGENTS.md` /
`pkg/tools/AGENTS.md` / `docs/AGENTS.md` as applicable). Authority
(`.orcflow/policy.yaml`): `vcs.commit_by: orc`, `vcs.push_by: orc`,
`authority.close: orcflow`; workers implement, verify, and report a diff plus a suggested
commit subject and never commit, close, or push.

## 1. Bounded workspace memory store (`picoclaw-y61.1`)

- [x] 1.1 Read `pkg/AGENTS.md`, `pkg/agent/memory.go`, and `pkg/agent/context.go:187,203-204,328-341,556-562,765-792` to confirm the current free-form rendering paths.
- [x] 1.2 Create `pkg/agentmemory/store.go`: targets `memory` (`<workspace>/memory/MEMORY.md`) and `user` (`<workspace>/USER.md`); canonical entries separated by a line containing only `§`; load splits on `§` lines, trims, drops empties; a file without `§` loads as one legacy entry without writing back; save is atomic (temp + rename) under an in-process per-store mutex.
- [x] 1.3 Add rune usage counting over the canonical serialized entries plus separators (header excluded) and budget values 2200 / 1375 (overridable by caller).
- [x] 1.4 Create `pkg/agentmemory/ops.go`: batch application of `add`, `patch`, and `remove` on an in-memory copy; unique-substring matching for `patch` (replace only that span, keep the rest) and `remove`; zero or multiple matches return an error listing the current entries / closest matches; batch operations apply in order.
- [x] 1.5 Create `pkg/agentmemory/render.go`: render header (`name [NN% — used/max chars]`), entries joined for prompt display, and the curation guidance text (save durable preferences, environment facts, conventions, corrections; skip trivia, raw data, ephemeral context; consolidate at ≥80%); keep any tool-name mention parameterized so group 4 can gate it.
- [x] 1.6 Tests (`pkg/agentmemory/*_test.go`): round-trip parse/serialize; legacy file load leaves bytes identical; empty file; usage counts multi-byte runes; atomic write failure leaves prior content; add/patch/remove happy paths; zero-match and multi-match errors; batch order.
- [x] 1.7 Verify: `go test -tags goolm,stdjson ./pkg/agentmemory/...`; report the command and output.
- Suggested commit: `feat(memory): add bounded workspace memory store`

## 2. Validation, screening, backup and restore (`picoclaw-y61.2`)

- [x] 2.1 Create `pkg/agentmemory/validate.go`: reject exact duplicate `add` (trimmed equality); validate the whole batch on its final state (used/max, exact characters to free, current entries in the error payload); follow `openspec/changes/curated-agent-memory/specs/agent-memory/spec.md` REQ-3/REQ-4.
- [x] 2.2 Implement content screening: reject invisible/control runes (zero-width, bidi controls, non-printable control runes) and entries matching the documented injection/exfiltration denylist table; error names the matched reason; nothing is written on rejection.
- [x] 2.3 Create `pkg/agentmemory/backup.go`: before a committed write, save the previous target content to `memory/.backups/<target>`; append one JSON line to `memory/memory_audit.jsonl` with `timestamp`, `target`, operation counts, `chars_before`, `chars_after`, and backup path; failed/rejected batches touch neither.
- [x] 2.4 Add the `restore` operation: replace the target with the backed-up content (atomic write), reject with a clear error when no backup exists, and record the restore itself in the audit log so it can be undone.
- [x] 2.5 Tests: duplicate rejection; over-budget error payload fields; batch that frees then adds succeeds; batch that ends over budget rejects with no partial write; each screened pattern/rare rune rejected; backup created only on commit; audit line fields; restore success/failure; restore recorded.
- [x] 2.6 Verify: `go test -tags goolm,stdjson ./pkg/agentmemory/...`.
- Suggested commit: `feat(memory): validate, screen, back up and restore memory writes`

## 3. `memory` builtin tool (`picoclaw-y61.3`)

- [x] 3.1 Read `pkg/tools/AGENTS.md` and one existing builtin tool (`pkg/tools/vcc_recall.go`) for the `Tool` interface, result shape, and context helpers.
- [x] 3.2 Create `pkg/tools/memory.go`: tool name `memory`, static schema with `target` (`memory` | `user`) and `operations` (`add{content}`, `patch{old_text,content}`, `remove{old_text}`, `restore{}`); resolve the workspace from construction (per-agent instance), never from hidden globals.
- [x] 3.3 Map store errors to actionable tool errors (validation, duplicate, over-budget with chars to free + current entries, screening, restore-without-backup); on success return the updated usage and entries summary.
- [x] 3.4 Tests (`pkg/tools/memory_test.go`): argument validation errors, each operation success path, error payload includes chars to free and entries, failed batch modifies no file, restore path.
- [x] 3.5 Confirm `pkg/tools` does not import `pkg/agent`, files stay under 400 LOC, and no config gating lives inside the tool (registration owns enablement).
- [x] 3.6 Verify: `go test -tags goolm,stdjson ./pkg/tools/...`.
- Suggested commit: `feat(tools): add memory write tool`

## 4. Prompt rendering, guidance, daily-notes exclusion (`picoclaw-y61.4`)

- [x] 4.1 Add `ContextBuilder.WithMemoryConfig(enabled, limits)` (pattern: `WithSplitOnMarker`, `pkg/agent/context.go:105-109`) and have `MemoryStore` expose bounded loading/rendering through `pkg/agentmemory`.
- [x] 4.2 With the feature enabled, render `context.memory` from both bounded stores using headers and entries; render `USER.md` here and stop including it in `LoadBootstrapFiles` (`context.go:765-792`); keep both files tracked for mtime cache invalidation.
- [x] 4.3 Add curation guidance to the memory part naming the `memory` tool only when `cfg.Tools.IsToolEnabled("memory")` is true; remove the legacy one-line "update .../memory/MEMORY.md" instruction when enabled (`context.go:187`); add a guard test mirroring `pkg/agent/vcc_note_guard_test.go` proving a disabled tool is never named.
- [x] 4.4 When a store exceeds its budget (legacy free-form file), clip rendered content to the budgeted runes, state the overflow and remaining character count, direct consolidation to `memory`, and point to `read_file` for the full file.
- [x] 4.5 Stop auto-injecting `GetRecentDailyNotes(3)` into the prompt while enabled (`pkg/agent/memory.go:132-160`); keep daily-note paths listed as readable workspace files.
- [x] 4.6 When disabled, prove byte-identical output to today for `GetMemoryContext` + `LoadBootstrapFiles` (fixtures with legacy `MEMORY.md`, `USER.md`, and daily notes).
- [x] 4.7 Tests: enabled rendering (headers, percentages, entries, guidance), disabled byte-identical output, disabled-tool not named, over-budget clip, daily notes omitted while enabled.
- [x] 4.8 Verify: `go test -tags goolm,stdjson ./pkg/agent/...`.
- Suggested commit: `feat(agent): render bounded curated memory in prompt`

## 5. Config, registration, dashboard catalog (`picoclaw-y61.5`)

- [x] 5.1 Add `MemoryConfig{MaxChars, UserMaxChars}` to `pkg/config/config.go` (`json:"memory,omitempty"`) and `ToolsConfig.Memory ToolConfig` (`json:"memory"`); set defaults in `pkg/config/defaults.go` (`MaxChars: 2200`, `UserMaxChars: 1375`, `Memory.Enabled: true`).
- [x] 5.2 Add explicit `case "memory": return t.Memory.Enabled` in `ToolsConfig.IsToolEnabled` (`pkg/config/config.go:1768-1802`); add the `memory` block and `tools.memory` entry to `config/config.example.json`.
- [x] 5.3 In `pkg/agent/instance.go` register `tools.NewMemoryTool(...)` through the existing `registerTool` closure when enabled (lazy-hidden when `tools.lazy_loading.enabled`), pass `MemoryConfig` limits to the `ContextBuilder`, and keep disabled path unchanged.
- [x] 5.4 Add the `memory` entry to `toolCatalog` in `web/backend/api/tools.go` with description/category/config key, keep catalog in sync with registered tools, and update `web/backend/api/tools_test.go`.
- [x] 5.5 Tests: default config values; `IsToolEnabled("memory")`; example config parses; instance registers the tool only when enabled; lazy-loading registers it hidden and lists it in the deferred manifest; dashboard list/state tests pass.
- [x] 5.6 Verify: `go test -tags goolm,stdjson ./pkg/config/... ./pkg/agent/...` and `go test -tags goolm,stdjson ./web/backend/api/...`.
- Suggested commit: `feat(memory): wire config, tool registration and dashboard catalog`

## 6. Generic file-write guard (`picoclaw-y61.6`)

- [x] 6.1 Read `pkg/tools/fs/edit.go` (`NewEditFileTool`, all modes: create/overwrite/append/patch) and its tests.
- [x] 6.2 Add an optional protected-path set (absolute, workspace-owned) to `EditFileTool`; any write/create/append/patch matching a protected path returns an error directing the model to the `memory` tool and changes no file; reads are unaffected.
- [x] 6.3 Wire protected paths in `pkg/agent/instance.go` only when `tools.memory.enabled` is true: `<workspace>/memory/MEMORY.md` and `<workspace>/USER.md`.
- [x] 6.4 Tests: every edit mode refused on both paths; sibling files under `memory/` still writable; guard lifted when tool disabled; `read_file` on the managed files succeeds.
- [x] 6.5 Verify: `go test -tags goolm,stdjson ./pkg/tools/... ./pkg/agent/...`.
- Suggested commit: `feat(fs): guard edits to managed memory files`

## 7. Docs and DOX (`picoclaw-y61.7`)

- [x] 7.1 Update `docs/guides/configuration.md`: workspace tree, memory section (`max_chars`, `user_max_chars`), `tools.memory.enabled`, format and budgets, backup/audit paths, daily-notes behavior change, opt-out restoring legacy behavior, `exec` guard limitation.
- [x] 7.2 Update `docs/reference/tools_configuration.md`: `memory` tool schema, actions, error contract, lazy-loading behavior, and note that guidance names the tool only when enabled.
- [x] 7.3 Update `workspace/AGENT.md` and `workspace/memory/MEMORY.md`: save/skip guidance, use the `memory` tool, consolidate at ≥80%; keep seed content within budget.
- [x] 7.4 DOX pass: record the new contracts in `pkg/AGENTS.md` (new package), `pkg/tools/AGENTS.md` (memory tool is catalog-listed; managed paths are protected while enabled), and `pkg/agent/AGENTS.md` (bounded memory prompt + disabled-path parity); refresh any Child DOX Index entries.
- [x] 7.5 Verify: `bash scripts/lint-docs.sh`; grep that every new config field/tool name appears consistently in `config/config.example.json`, `web/backend/api/tools.go`, and docs.
- Suggested commit: `docs(memory): document curated workspace memory`

## 8. Verification and acceptance (`picoclaw-y61.8`)

- [x] 8.1 Build: `go build -tags goolm,stdjson ./...`.
- [x] 8.2 Core suite: `go test -tags goolm,stdjson $(go list ./... | grep -v "github.com/sipeed/picoclaw/web/")`.
- [x] 8.3 Web suite: `go test -tags goolm,stdjson $(go list ./... | grep "picoclaw/web/")`.
- [x] 8.4 End-to-end scenario test (new or scripted): over-budget legacy `MEMORY.md` → prompt clipped with overflow note → `memory` add rejected with exact chars to free and current entries → consolidation batch succeeds → `restore` returns previous content → `edit_file` on managed path refused while enabled.
- [x] 8.5 Disabled regression check: with `tools.memory.enabled=false`, prompt memory output and edit behavior match pre-change fixtures exactly.
- [x] 8.6 Record commands and results; open `openspec/changes/curated-agent-memory/` status shows all artifacts complete; report any open findings.
- Suggested commit: verification only (no code change unless a failure requires a fix).

## Verification log

Run in the `feat/curated-agent-memory` worktree with Go 1.27.4 (linux/amd64):

- `go build -tags goolm,stdjson ./...` — success (only cgo sqlite3 compiler warnings).
- `go test -tags goolm,stdjson $(go list ./... | grep -v "github.com/sipeed/picoclaw/web/")` — 84 packages ok, 0 failures.
- `go test -tags goolm,stdjson $(go list ./... | grep "github.com/sipeed/picoclaw/web/")` — all packages ok.
- `go test -tags goolm,stdjson ./pkg/agent/ -run 'TestCuratedMemory'` — end-to-end scenario and disabled legacy fixture pass.
- `openspec validate curated-agent-memory --json` — valid: true, 0 issues; `openspec status` — 4/4 artifacts complete.
- `bash scripts/lint-docs.sh` — `docs lint: OK`.
