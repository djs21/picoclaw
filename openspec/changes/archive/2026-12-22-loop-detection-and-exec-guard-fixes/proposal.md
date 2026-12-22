## Why

Live `gateway.log` diagnostics showed agents hitting `max_tool_iterations` because of silent repeated failing tool calls and false-positive `guardCommand` rejections caused by symlinked `cwdPath` and trailing shell punctuation like `/dev/null;`. Shipped in `v0.7.0` (`a80fcb2f`) and `v0.7.0.1` (`fb849724`).

## What Changes

- Resolved `cwdPath` via `filepath.EvalSymlinks` in `guardCommand` and reported the offending path plus cwd hint on rejection (`5b608837`).
- Added per-turn `toolLoopDetector` (`pkg/agent/tool_loop.go`) warning at 3 exact repeats, stopping at 5 exact repeats, and stopping at 4 consecutive safety-guard blocks (`fdec0749`).
- Trimmed trailing shell punctuation (`;,)]}|&<>`) before `commandPathAbs` / `safePaths` workspace checks to fix `/dev/null;` false positives (`7b784b31`).
- Simplified `.github/workflows/release.yml` to publish `linux_amd64`, `windows_amd64`, and `checksums.txt` (`7015639d`).

## Capabilities

### New Capabilities

- `tool-loop-detection`: per-turn repeated tool-call and consecutive safety-block loop detector preventing runaway iteration loops.
- `exec-guard-path-diagnostics`: symlink-safe `cwdPath`, trailing shell punctuation trimming, and offending-path error messages in `guardCommand`.

## Impact

- **Code**: `pkg/agent/tool_loop.go`, `pkg/tools/shell.go`, `pkg/tools/shell_test.go`, `.github/workflows/release.yml`.
- **Releases**: shipped as `v0.7.0` (`a80fcb2f`, epic `picoclaw-j0p` / `picoclaw-ohr`) and `v0.7.0.1` (`fb849724`).
