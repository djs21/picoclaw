# lean-cliui-subagent-model Specification

## Purpose

Avoid heavy terminal styling dependencies in the CLI and allow routing subagent turns to a dedicated auxiliary model.

## Requirements

### Requirement: Dependency-free CLI UI styling
`cmd/picoclaw/internal/cliui` SHALL render boxed/colored CLI output using plain text and standard ANSI 16-color escapes without `lipgloss` or `termenv`.

#### Scenario: Color disabled
- **WHEN** `--no-color`, `NO_COLOR`, or `TERM=dumb` is set
- **THEN** CLI UI emits plain text without ANSI escape sequences

### Requirement: Auxiliary subagent model override
When `agents.defaults.auxiliary.subagent` is configured, subagent turns SHALL use that model instead of the main agent default.

#### Scenario: Subagent override unset
- **WHEN** `agents.defaults.auxiliary.subagent` is empty
- **THEN** subagent turns inherit the primary agent model
