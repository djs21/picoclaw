## MODIFIED Requirements

### Requirement: Opt-in `bwrap` command wrapping
When `tools.exec.sandbox` is `"bwrap"`, `exec` SHALL wrap foreground and non-PTY background commands with `bwrap` using a minimal read-only system allowlist (`minimalBwrapSystemROPaths`, no `--ro-bind / /`), canonical symlink-resolved read-write workspace (`--setenv HOME <workspace>`), isolated `/tmp`, optional `sandbox_ro_binds`/`sandbox_rw_binds` (expanding `~/` and symlinks while filtering out `IsSecretPath`), and masked secret paths. `background=true` with `pty=true` SHALL fail closed under `bwrap`.

#### Scenario: Secret paths masked in bwrap args
- **WHEN** `BuildBwrapArgs` constructs arguments for a workspace and home directory containing `.picoclaw/config.json`, `.picoclaw/.security.yml`, and `.ssh`
- **THEN** host root is NOT mounted read-only (`--ro-bind / /` absent), existing `minimalBwrapSystemROPaths` entries are mounted read-only, workspace is mounted read-write (`--bind`) with `HOME` set to workspace, `/tmp` uses `--tmpfs`, config/security files are bound to `/dev/null`, and `.ssh` uses `--tmpfs`

#### Scenario: Missing `bwrap` or failed canary probe fails closed
- **WHEN** `tools.exec.sandbox` is `"bwrap"` and `bwrap` cannot be found in `PATH` or `ProbeBwrapSandbox` fails
- **THEN** foreground and background execution both fail closed with a canary probe error rather than running unsandboxed
