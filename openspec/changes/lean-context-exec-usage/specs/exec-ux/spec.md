# exec-ux Specification

## Purpose

Improve foreground `exec` ergonomics, token efficiency, and subprocess hygiene through ANSI stripping, non-error exit annotations, persistent per-session `cwd`, and a sanitized child environment.

## ADDED Requirements

### Requirement: ANSI escape stripping
Foreground `exec` output SHALL have ANSI escape sequences removed before truncation, artifact spilling, or delivery to the LLM.

#### Scenario: Colored command output
- **WHEN** a foreground command emits CSI or OSC ANSI color codes
- **THEN** the returned output contains readable plain text without escape sequences while preserving newlines and tabs

### Requirement: Non-error exitNote annotations
Foreground `exec` SHALL append a concise clarifying note when well-known Unix commands exit with code `1` for normal non-error outcomes.

#### Scenario: `grep` or `rg` finds no matches
- **WHEN** `grep` or `rg` exits with code `1`
- **THEN** the output includes a note clarifying that exit code `1` means no matches were found

#### Scenario: `diff` finds differences
- **WHEN** `diff` exits with code `1`
- **THEN** the output includes a note clarifying that exit code `1` means files differ

#### Scenario: `test` or `[` evaluates false
- **WHEN** `test` or `[` exits with code `1`
- **THEN** the output includes a note clarifying that exit code `1` means the condition evaluated to false

### Requirement: Persistent working directory across foreground exec calls (Unix)
On Unix systems, foreground `exec` calls within the same session SHALL preserve the working directory across turns when the caller does not pass an explicit `cwd` argument.

#### Scenario: `cd` persists to next command
- **WHEN** a foreground command executes `cd subdir` in a session and the next foreground command omits `cwd`
- **THEN** the next command runs with `subdir` as its working directory
- **AND** the internal `pwd -P` marker line is stripped from the returned output

#### Scenario: Workspace restriction enforced
- **WHEN** `restrictToWorkspace` is enabled and a command changes directory outside the workspace and allowed path patterns
- **THEN** the session working directory is NOT updated to the escaped path

### Requirement: Sanitized child environment
Foreground `exec` subprocesses SHALL inherit only an allowlisted set of non-secret runtime environment variables.

#### Scenario: Secret env vars are not leaked
- **WHEN** the parent process environment contains variables matching secret patterns (e.g. `API_KEY`, `BOT_TOKEN`, `SECRET`, `PASSWORD`)
- **THEN** those variables are omitted from the `exec` subprocess environment while essential runtime variables (`PATH`, `HOME`, `LANG`, `TERM`, `TMPDIR`) remain available
