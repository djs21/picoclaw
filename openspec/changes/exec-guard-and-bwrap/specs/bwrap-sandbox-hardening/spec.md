## ADDED Requirements

### Requirement: Minimal read-only system allowlist in bwrap
`BuildBwrapArgsWithBinds` SHALL NOT mount `--ro-bind / /`. It SHALL mount only existing entries from `minimalBwrapSystemROPaths`, canonicalize symlinks for `workspace` and `cwd`, bind `workspace` read-write, and set `HOME` to the canonical `workspace`.

#### Scenario: Host root is not bound read-only
- **WHEN** `BuildBwrapArgs(ws, ws, home, "echo hello")` is called
- **THEN** the arguments do not contain `--ro-bind / /` and do contain `--setenv HOME <canonical ws>`

### Requirement: Extra bind mounts synced to guardCommand
`ExecConfig` SHALL support `sandbox_ro_binds` and `sandbox_rw_binds`, which `resolveExtraBindsWithPatterns` validates (expanding `~/`, resolving symlinks, and filtering out `IsSecretPath`), `BuildBwrapArgsWithBinds` binds into the sandbox, and `NewExecToolWithConfig` syncs into `guardCommand` allowed path patterns when `sandbox == "bwrap"`.

#### Scenario: Bound directory allowed while secret path stays blocked
- **WHEN** `sandbox == "bwrap"` and `sandbox_ro_binds` includes a host directory
- **THEN** `guardCommand` allows reading that directory while still blocking `~/.ssh/id_rsa`

### Requirement: Fail-closed startup canary probe and background parity
When `sandbox == "bwrap"`, `NewExecToolWithConfig` SHALL run `ProbeBwrapSandbox` at startup and `ExecTool.Execute` SHALL fail closed with a canary probe error for both foreground and `background=true` execution if the probe failed. Non-PTY `background=true` commands SHALL be wrapped in `bwrap` with `sanitizedExecEnv`, and `background=true` with `pty=true` SHALL fail closed under `bwrap`.

#### Scenario: Failed canary probe blocks foreground and background execution
- **WHEN** `sandbox == "bwrap"` and `bwrap` is absent or `sandboxProbeErr` is non-nil
- **THEN** `ExecTool.Execute` returns an error result mentioning the canary probe failure for both `background=false` and `background=true`
