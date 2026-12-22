# usage-ledger Specification

## Purpose

Record durable per-turn token and estimated cost usage in an append-only JSONL ledger and expose it via `/usage` (`/cost`) in chat and `picoclaw usage --days` on the CLI.

## ADDED Requirements

### Requirement: Append-only JSONL usage ledger
The system SHALL provide a pure-Go `pkg/usage` package that appends one JSON record per completed provider turn to `<stateDir>/usage.jsonl`.

#### Scenario: Turn usage recorded
- **WHEN** a provider call completes with token usage statistics
- **THEN** a JSONL line containing timestamp, session key, channel, model, prompt tokens, completion tokens, reasoning tokens, cached input tokens, and estimated cost is appended with mode `0600`
- **AND** reasoning tokens are included in total output token aggregates

#### Scenario: Malformed lines are skipped on read
- **WHEN** `usage.jsonl` contains a truncated or invalid JSON line
- **THEN** aggregation helpers skip the malformed line and still summarize all valid records

### Requirement: Built-in `/usage` chat command
The system SHALL register a built-in `/usage` command with alias `/cost` reporting token and estimated cost usage for the current session.

#### Scenario: Session usage summary
- **WHEN** a user sends `/usage` or `/cost` in chat
- **THEN** the bot replies with total prompt tokens, output tokens (including reasoning), cached input tokens, per-model breakdown, and estimated cost when pricing is known

### Requirement: `picoclaw usage` CLI subcommand
The system SHALL expose a `picoclaw usage` subcommand supporting `--days` (default `7`) and `--json` output.

#### Scenario: CLI multi-day report
- **WHEN** a user runs `picoclaw usage --days 7`
- **THEN** the command prints aggregated token and cost totals grouped by model for the trailing 7 days from `<stateDir>/usage.jsonl`

#### Scenario: Missing ledger handled cleanly
- **WHEN** `usage.jsonl` does not exist yet
- **THEN** both `/usage` and `picoclaw usage` report zero usage cleanly without returning an error
