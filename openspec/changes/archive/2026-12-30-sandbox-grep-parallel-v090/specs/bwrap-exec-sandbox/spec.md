# bwrap-exec-sandbox Specification

## Purpose

Provide optional Linux `bubblewrap` (`bwrap`) mount-namespace isolation for `exec` subprocesses, keeping workspace read-write and network online while hiding host secrets.

## ADDED Requirements

### Requirement: Opt-in `bwrap` command wrapping
When `tools.exec.sandbox` is `"bwrap"`, `exec` SHALL wrap commands with `bwrap` using read-only root, read-write workspace, isolated `/tmp`, and masked secret paths.

#### Scenario: Secret paths masked in bwrap args
- **WHEN** `BuildBwrapArgs` constructs arguments for a workspace and home directory containing `.picoclaw/config.json`, `.picoclaw/.security.yml`, and `.ssh`
- **THEN** root is mounted read-only (`--ro-bind / /`), workspace is mounted read-write (`--bind`), `/tmp` uses `--tmpfs`, config/security files are bound to `/dev/null`, and `.ssh` uses `--tmpfs`

#### Scenario: Missing `bwrap` fails closed
- **WHEN** `tools.exec.sandbox` is `"bwrap"` and `bwrap` cannot be found in `PATH`
- **THEN** execution fails closed with an explicit error rather than running unsandboxed
