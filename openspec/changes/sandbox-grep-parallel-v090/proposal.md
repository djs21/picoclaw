## Why

Live session logs from `picoclaw v0.8.3` revealed three clear structural improvements that make the fork both **stronger at the OS layer** and **faster/quieter for semi-autonomous workflows**:

1. **OS-level secret & filesystem boundary**: without kernel isolation, helper scripts like `python3 tmp/x.py` or `grep ... ~/.picoclaw/.security.yml` run with full OS user permissions even when AST/regex checks catch direct shell patterns. Linux `bubblewrap` (`bwrap`) is already installed and working on this host (`6.18.64-1-lts`, `unprivileged_userns_clone: 1`).
2. **Scratch clutter**: `workspace/tmp/` and `workspace/.artifacts/` accumulate old files with no automatic TTL pruning (unlike `tools.media_cleanup`).
3. **Excess `exec` calls for searching**: this fork has no native `grep_search` tool, causing **196×** `exec grep`/`rg` calls over 2 days alongside **83×** `sed` calls.

## What Changes

- **Explicit secret-file deny list (`picoclaw-ox5.2`)**: hard-block direct reads/access to `config.json`, `.security.yml`, `~/.ssh`, `~/.gnupg`, and `~/.aws` at the tool level (`read_file`, `grep_search`, and `exec`).
- **Optional `bwrap` OS sandbox (`picoclaw-ox5.1`)**: add `tools.exec.sandbox` (`"none"` default, `"bwrap"` opt-in) wrapping foreground `exec` subprocesses in `bwrap` with read-only root, read-write workspace, isolated `/tmp`, online network, and hidden secret paths (`--ro-bind /dev/null` / `--tmpfs`). Zero new Go dependencies.
- **Workspace TTL auto-cleanup (`picoclaw-ox5.4`)**: add pure-Go TTL pruning for `<workspace>/tmp/` (default `7 days` / `10080 min`) and `<workspace>/.artifacts/` (default `24h` / `1440 min`).
- **Native pure-Go `grep_search` tool (`picoclaw-ox5.9`)**: add `grep_search` under `pkg/tools/fs/` returning compact `path:LINE: content`, skipping `.git`/`node_modules`/binary files, bounded by `result_budget`, honoring `restrict_to_workspace`, `allow_read_paths`, and secret-file deny rules. Register in `pkg/agent/instance.go` and list in `web/backend/api/tools.go`.
- **Parallel read-only tool execution (`picoclaw-ox5.5`)**: helper that identifies pure read-only tools (`read_file`, `list_dir`, `grep_search`, `web_search`) and executes independent read-only batches concurrently via `errgroup`.

No breaking changes (`tools.exec.sandbox` defaults to `"none"` until opted in), zero new third-party dependencies, and `-tags stdjson` pure Go.

## Capabilities

### New Capabilities

- `bwrap-exec-sandbox`: opt-in `bubblewrap` mount-namespace isolation for `exec` subprocesses keeping network online and hiding host secrets.
- `secret-file-isolation`: explicit tool-level deny list blocking reads of `config.json`, `.security.yml`, `~/.ssh`, `~/.gnupg`, and `~/.aws`.
- `workspace-ttl-cleanup`: age-based pruning for `<workspace>/tmp/` (7d) and `<workspace>/.artifacts/` (24h).
- `native-grep-search`: pure-Go `grep_search` builtin tool synced with the dashboard catalog.

### Modified Capabilities

(none — parallel read-only execution helper is an internal runtime optimization covered directly in `tasks.md`.)

## Impact

- **Code**: `pkg/tools/secret_guard.go`, `pkg/tools/bwrap_sandbox.go`, `pkg/tools/workspace_cleanup.go`, `pkg/tools/fs/grep_search.go`, `pkg/tools/shell.go`, `pkg/config/config.go`, `pkg/agent/instance.go`, `pkg/agent/parallel_tools.go`, `web/backend/api/tools.go`.
- **Docs/DOX**: `config/config.example.json`, `docs/reference/tools_configuration.md`, `pkg/tools/AGENTS.md`, `pkg/agent/AGENTS.md`.
- **Build**: pure Go, zero new dependencies, `-tags stdjson`.
