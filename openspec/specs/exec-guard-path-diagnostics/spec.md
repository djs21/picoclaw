# exec-guard-path-diagnostics Specification

## Purpose

Eliminate false-positive workspace rejections and give actionable offending-path diagnostics in `guardCommand`.

## Requirements

### Requirement: Symlink-safe `cwdPath` and offending-path diagnostics
`guardCommand` SHALL resolve `cwdPath` through `filepath.EvalSymlinks` and include the offending path and working-directory hint when blocking a command.

#### Scenario: Symlinked workspace directory
- **WHEN** `cwdPath` is a symlink pointing inside the allowed workspace
- **THEN** `guardCommand` validates against the resolved real path instead of falsely rejecting

### Requirement: Trailing shell punctuation trim
`guardCommand` SHALL trim trailing shell punctuation (`;,)]}|&<>`) from path tokens before checking `safePaths` and workspace containment.

#### Scenario: `/dev/null;` in shell command
- **WHEN** a command contains `/dev/null;`
- **THEN** it matches `/dev/null` in `safePaths` and is not falsely blocked as escaping the workspace
