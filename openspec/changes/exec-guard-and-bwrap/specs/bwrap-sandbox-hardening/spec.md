## ADDED Requirements

### Requirement: Minimal read-only system allowlist in bwrap
`BuildBwrapArgsWithBinds` SHALL NOT mount `--ro-bind / /`. It SHALL mount only existing entries from `minimalBwrapSystemROPaths`, bind `workspace` read-write, and set `HOME` to `workspace`.

#### Scenario: Host root is not bound read-only
- **WHEN** `BuildBwrapArgs(ws, ws, home, "echo hello")` is called
- **THEN** the arguments do not contain `--ro-bind / /` and do contain `--setenv HOME <ws>`

### Requirement: Extra bind mounts synced to guardCommand
`ExecConfig` SHALL support `sandbox_ro_binds` and `sandbox_rw_binds`, which `BuildBwrapArgsWithBinds` binds into the sandbox (filtering out `IsSecretPath`) and `NewExecToolWithConfig` syncs into `guardCommand` allowed path patterns when `sandbox == "bwrap"`.

#### Scenario: Bound directory allowed while secret path stays blocked
- **WHEN** `sandbox == "bwrap"` and `sandbox_ro_binds` includes a host directory
- **THEN** `guardCommand` allows reading that directory while still blocking `~/.ssh/id_rsa`

### Requirement: Fail-closed startup canary probe
When `sandbox == "bwrap"`, `NewExecToolWithConfig` SHALL run `ProbeBwrapSandbox` at startup and `ExecTool.Execute` SHALL fail closed with a canary probe error if the probe failed.

#### Scenario: Failed canary probe blocks exec execution
- **WHEN** `sandbox == "bwrap"` and `sandboxProbeErr` is non-nil
- **THEN** `ExecTool.Execute` returns an error result mentioning the canary probe failure
