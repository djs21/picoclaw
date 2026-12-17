# agent-memory Specification

## Purpose
TBD - created by syncing change curated-agent-memory. Update Purpose after syncing.
## Requirements
### Requirement: REQ-1 Bounded entry store

**REQ-1 SHALL** store long-term workspace memory in two entry lists — `memory/MEMORY.md`
(target `memory`) and `USER.md` (target `user`) — where entries are separated by a line
containing only `§`, each store has a hard character budget (`memory.max_chars`, default
2200; `memory.user_max_chars`, default 1375), and character usage is the rune count of the
canonical serialized entries plus separators.

#### Scenario: Entries round-trip through the delimiter format
- **WHEN** the store loads a file containing entries separated by `§` lines
- **THEN** splitting, trimming, serializing, and re-reading yields the same entries and the
  same usage count

#### Scenario: Default budgets
- **WHEN** no `memory` config section is present
- **THEN** the effective budgets are 2200 characters for `memory/MEMORY.md` and 1375
  characters for `USER.md`

#### Scenario: Existing free-form files are not rewritten on load
- **WHEN** `memory/MEMORY.md` or `USER.md` exists without any `§` delimiter
- **THEN** the whole trimmed file content is treated as one legacy entry and the file on
  disk is left byte-identical until the first successful `memory` tool write

#### Scenario: Writes are atomic
- **WHEN** a storage write or remove operation runs
- **THEN** the target file is replaced atomically (temp file + rename) and a failed write
  leaves the previous file content intact

### Requirement: REQ-2 Memory tool contract

**REQ-2 SHALL** provide a builtin tool named `memory`, registered per agent instance only
when `tools.memory.enabled` is true (default true), honouring the existing lazy-loading
lifecycle (`RegisterHidden` when `tools.lazy_loading.enabled` is true, otherwise
`Register`), with a static parameter schema.

#### Scenario: Batch operations per target
- **WHEN** `memory` is called with `target` (`memory` or `user`) and `operations`
- **THEN** it applies the batch in order: `add` appends an entry, `patch` replaces a unique
  substring span (`old_text`) with `content` inside exactly one entry, `remove` deletes the
  entry matched by a unique substring, and `restore` restores the previous version; every
  batch runs against one target per call

#### Scenario: Disabled tool
- **WHEN** `tools.memory.enabled` is false
- **THEN** no tool named `memory` is registered, the prompt does not name it, and generic
  file tools are not guarded (legacy behavior)

#### Scenario: Invalid arguments fail without writing
- **WHEN** `target` is missing or unknown, `operations` is empty, an action is unknown, or
  an operation is missing required fields
- **THEN** the tool returns an error naming the problem and no file is modified

### Requirement: REQ-3 Capacity, duplicates, and consolidation

**REQ-3 SHALL** enforce duplicate rejection and the character budget on the final result of
the whole batch, returning actionable errors and never partially applying a rejected batch.

#### Scenario: Exact duplicate is rejected
- **WHEN** `add` content equals an existing entry after trimming
- **THEN** the tool reports the duplicate and does not add a second copy

#### Scenario: Over-budget write returns what to free
- **WHEN** the batch result would exceed the target budget
- **THEN** the tool writes nothing and returns an error stating used/max characters, how
  many characters must be freed, and the current entries so a single follow-up batch can
  remove or shorten entries and add the new entry

#### Scenario: Batch limit is checked on the final state
- **WHEN** a batch removes or shortens enough entries to free space and adds one entry
- **THEN** the batch succeeds if the final serialized result fits the budget, and fails
  otherwise

#### Scenario: Unique substring matching for patch and remove
- **WHEN** `old_text` matches zero entries or matches more than one entry
- **THEN** the operation is rejected with an error listing the closest matching entries
  when relevant, and nothing is written; when it matches exactly one entry, `patch`
  replaces only that span and keeps the rest of the entry

### Requirement: REQ-4 Memory content screening

**REQ-4 SHALL** screen entries before accepting a write, because entries are injected into
the system prompt.

#### Scenario: Instruction and exfiltration patterns are blocked
- **WHEN** an added or patched entry contains a prompt-injection or credential-exfiltration
  pattern from the documented denylist
- **THEN** the tool rejects the batch with a clear error and writes nothing

#### Scenario: Invisible characters are blocked
- **WHEN** an entry contains invisible or control Unicode characters (zero-width characters,
  bidirectional controls, or non-printable control characters)
- **THEN** the tool rejects the batch and writes nothing

### Requirement: REQ-5 Prompt rendering and curation guidance

**REQ-5 SHALL** render both stores into the system prompt with a usage header and entries,
and include curation guidance that names the `memory` tool only when it is enabled.

#### Scenario: Usage header and entries are rendered
- **WHEN** the prompt is built with memory enabled
- **THEN** each non-empty or bounded store renders a header with name, usage percentage,
  and `used/max` characters, followed by its entries, and `USER.md` is rendered from the
  bounded user store instead of the unbounded bootstrap include

#### Scenario: Guidance states what to save, what to skip, and when to consolidate
- **WHEN** the prompt is built with the `memory` tool registered
- **THEN** the memory section instructs the model to save durable preferences, environment
  facts, conventions, and corrections, to skip trivia, raw data, and ephemeral context, and
  to consolidate entries when usage is at or above 80%

#### Scenario: Disabled tool is never named
- **WHEN** `tools.memory.enabled` is false
- **THEN** the rendered memory section preserves the legacy free-form content (including
  recent daily notes) and does not mention the `memory` tool, mirroring the VCC recall note
  guard (`pkg/agent/vcc_note_guard_test.go`)

#### Scenario: Over-budget legacy content stays bounded
- **WHEN** an existing memory file exceeds its budget
- **THEN** the prompt renders at most the budgeted characters, states the overflow and
  remaining character count, tells the model to consolidate with `memory`, and points to
  `read_file` for the full file; the tool still refuses additions until the store is back
  within budget

#### Scenario: Daily notes are not auto-injected
- **WHEN** the prompt is built with memory enabled
- **THEN** `memory/YYYYMM/YYYYMMDD.md` daily notes are not included in the prompt, while
  their paths remain ordinary readable workspace files

### Requirement: REQ-6 Managed-path write guard

**REQ-6 SHALL** prevent generic file-writing tools, while the `memory` tool is enabled,
from modifying `memory/MEMORY.md` or `USER.md` so the budget and screening contracts cannot
be bypassed through them.

#### Scenario: Edit tool refuses managed files
- **WHEN** `edit_file` targets `memory/MEMORY.md` or `USER.md` (any write, append, patch,
  or create mode) while `tools.memory.enabled` is true
- **THEN** it returns an error directing the model to the `memory` tool and changes no file

#### Scenario: Reads still work
- **WHEN** `read_file` or `list_dir` targets the managed files
- **THEN** the read succeeds unchanged

#### Scenario: Guard lifted when feature is off
- **WHEN** `tools.memory.enabled` is false
- **THEN** `edit_file` may write `memory/MEMORY.md` and `USER.md` exactly as today

#### Scenario: Shell remains an explicit escape hatch
- **WHEN** the `exec` tool edits the files directly
- **THEN** the guard does not block it (documented limitation; the store re-reads files
  from disk on every load, so manual user edits are still honored)

### Requirement: REQ-7 Previous-version backup, audit, and restore

**REQ-7 SHALL** preserve the previous content of a target before each successful write,
record the change in an append-only audit log, and expose restore through the memory tool.

#### Scenario: Previous version is backed up
- **WHEN** a `memory` batch successfully changes a target
- **THEN** the prior content is stored as that target's backup before the new content is
  committed, and one audit record with timestamp, target, operation counts, character
  usage before/after, and a backup reference is appended under `memory/`

#### Scenario: Restore returns the previous version
- **WHEN** `memory({target, operations: [{action: "restore"}]})` is called and a backup
  exists
- **THEN** the target content is replaced with the backed-up content (subject to the same
  atomic write) and the restore is recorded in the audit log

#### Scenario: Restore without a backup
- **WHEN** `restore` is called and no backup exists for the target
- **THEN** the tool returns a clear error and changes nothing

#### Scenario: Failed batch leaves backup and audit untouched
- **WHEN** a batch is rejected by validation, duplicate, budget, or screening checks
- **THEN** no backup is overwritten and no audit record is appended
