# security-hardening Specification

## Purpose

Close command-guard bypasses, centralize secret redaction, add opt-in abuse/spend quotas, and allow deferred tool schema recovery.

## Requirements

### Requirement: Cron command gate enforcement
`tools.cron.allow_command` SHALL be enforced for both scheduling and execution without allowing `command_confirm=true` to bypass it.

#### Scenario: Disabled cron command execution
- **WHEN** `tools.cron.allow_command` is `false`
- **THEN** scheduling a command job with `command_confirm=true` and `ExecuteJob` both refuse command execution

### Requirement: Interactive exec session input is guarded
`exec` `write` and `send-keys` actions SHALL pass input through `guardCommand`.

#### Scenario: Blocked pattern sent to interactive session
- **WHEN** an agent sends a denied command via `exec` `write` or `send-keys`
- **THEN** the tool refuses the input with a safety-guard error

### Requirement: Centralized secret redaction
`pkg/redact` SHALL mask registered exact credentials (including JSON-escaped forms) and heuristic token/header/URL/assignment patterns with `[FILTERED]`.

#### Scenario: Logger delegates secret masking
- **WHEN** `config.LoadConfig` runs
- **THEN** `RegisterRedactedSecrets()` updates `pkg/redact` and `pkg/logger` masks logs through `redact.Text`

### Requirement: Opt-in inbound rate limits and daily token budgets
Channels SHALL support opt-in `inbound_rate_limit`, and `TokenBudgetTracker` SHALL persist daily per-session and per-sender token usage in `state/token_budget.json`.

#### Scenario: Daily token budget exceeded
- **WHEN** a session or sender reaches its configured daily token budget
- **THEN** `TokenBudgetTracker.Check` returns a user-facing notice until local midnight

### Requirement: Deferred tool schema discovery
`tool_describe` SHALL be registered alongside `load_tool` and `tool_search_tool_regex` to reload parameter schemas for up to 8 exact deferred tool names.

#### Scenario: Recovering tool schema after compaction
- **WHEN** the model calls `tool_describe` with exact deferred tool names
- **THEN** the tool returns their parameter schemas without exceeding the 8-tool cap
