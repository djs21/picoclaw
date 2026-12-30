## Context

`picoclaw v0.8.3` runs on Linux `6.18.64-1-lts` with `/usr/bin/bwrap` verified working (`unprivileged_userns_clone: 1`, `max_user_namespaces: 30820`). All builds use `-tags stdjson` with zero CGO.

## Goals / Non-Goals

**Goals:**
- Enforce OS-level mount isolation via `bwrap` when `tools.exec.sandbox: "bwrap"` is set (keeping network online and workspace read-write so semi-autonomous workflows run smoothly).
- Hard-block known secret files (`config.json`, `.security.yml`, `~/.ssh`, `~/.gnupg`, `~/.aws`) across `read_file`, `grep_search`, and `exec`.
- Automatically prune stale scratch files in `<workspace>/tmp/` (7d) and `<workspace>/.artifacts/` (24h).
- Add a lean pure-Go `grep_search` tool to cut `exec grep`/`rg` calls.
- Provide a concurrency-safe helper for running independent read-only tool calls in parallel.

**Non-Goals:**
- No Landlock syscall dependency in this change (`bwrap` is strictly stronger for hiding secrets and isolating `/tmp`).
- No offline `--unshare-net` by default (online network preserved for `go get`/`curl`/APIs).
- No `pi-the-hashline` `#HASH:` edit protocol.

## Decisions

### D1: `bwrap` command wrapper (`pkg/tools/bwrap_sandbox.go`)
- Config field: `tools.exec.sandbox` (`"none"` default | `"bwrap"`).
- When `"bwrap"` is enabled:
  - Resolve `bwrap` via `exec.LookPath("bwrap")`; if missing, fail closed with a clear error message instead of silently running unsandboxed.
  - Build args:
    - `--die-with-parent`, `--new-session`, `--unshare-pid`
    - `--ro-bind / /`
    - `--dev /dev`, `--proc /proc`
    - `--tmpfs /tmp` (isolated ephemeral `/tmp`)
    - `--bind <workspace> <workspace>` (read-write workspace)
    - For each existing secret file (`~/.picoclaw/config.json`, `~/.picoclaw/.security.yml`): `--ro-bind /dev/null <path>`
    - For each existing secret dir (`~/.ssh`, `~/.gnupg`, `~/.aws`): `--tmpfs <path>`
    - `--chdir <cwd>`, `--`, `sh`, `-c`, `<command>`
  - Keep network shared (online) so builds/fetches keep working.

### D2: Tool-level secret deny list (`pkg/tools/secret_guard.go`)
- `IsSecretPath(candidate string) bool` checks normalized absolute path against:
  - `*/.picoclaw/config.json` (and `.bak*` variants), `*/.picoclaw/.security.yml`
  - `*/.ssh` or anything inside `*/.ssh/`
  - `*/.gnupg` or anything inside `*/.gnupg/`
  - `*/.aws` or anything inside `*/.aws/`
- Enforced in `read_file`, `grep_search` (silently skipped during walk), and `exec` `guardCommand` (returning explicit secret-protection error).

### D3: Workspace TTL cleanup (`pkg/tools/workspace_cleanup.go`)
- `PruneDirByAge(dir string, maxAge time.Duration) (removed int, err error)`:
  - Walks `dir` recursively, removes regular files older than `maxAge` (skips symlinks), and removes empty subdirectories created underneath `dir` (never removes `dir` itself).
  - Default ages: `tmp/` → `7 * 24 * time.Hour`, `.artifacts/` → `24 * time.Hour`.
- Never fails startup when directories do not exist yet.

### D4: Pure-Go `grep_search` (`pkg/tools/fs/grep_search.go`)
- Parameters: `pattern` (required regex), `path` (optional relative/allowed path, default workspace root), `max_results` (optional int, default `50`, max `200`), `case_insensitive` (optional bool).
- Skips `.git`, `node_modules`, `.cache`, binary files (NUL byte in first 512 bytes), and secret paths.
- Output format: compact `rel/path:LINE: trimmed line` (truncated per line at 240 chars).
- Registered in `pkg/agent/instance.go` and catalog-listed in `web/backend/api/tools.go`.

### D5: Parallel read-only tool execution (`pkg/agent/parallel_tools.go`)
- `isReadOnlyTool(name string) bool` returns `true` for `read_file`, `list_dir`, `grep_search`, `web_search`.
- `runReadOnlyBatch(ctx, calls, fn)` runs 2+ read-only calls concurrently with `errgroup` and preserves original result order.

## Risks / Trade-offs

- **Risk: `bwrap` missing on another host where user sets `sandbox: "bwrap"`.**
  - Mitigation: fail closed with explicit error naming `bwrap` not found in `PATH`.
- **Risk: Secret-file guard accidentally blocks legitimate workspace files.**
  - Mitigation: match exact known credential paths/dirs (`/.picoclaw/config.json`, `/.picoclaw/.security.yml`, `/.ssh/`, `/.gnupg/`, `/.aws/`).

## Migration Plan

1. Default `tools.exec.sandbox` is `"none"` until opted into `"bwrap"`.
2. Users can enable `"sandbox": "bwrap"` in `~/.picoclaw/config.json` immediately on this host.
3. Rollback is a single revert per atomic bead commit.
