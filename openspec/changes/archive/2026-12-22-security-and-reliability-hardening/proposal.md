## Why

An audit against `afjcjsbx/picoclaw` surfaced P0 security bypasses and P1 reliability/context gaps in this fork. These fixes were shipped in `v0.6.2` (`d03f7b41`).

## What Changes

- Enforced `tools.cron.allow_command` without allowing `command_confirm=true` to bypass it or `ExecuteJob` to skip the gate (`e7135d3e`).
- Applied `guardCommand` to `exec` `write` and `send-keys` session input (`92fcb1b8`).
- Added centralized exact and heuristic secret masking in `pkg/redact`, wired via `config.RegisterRedactedSecrets()` and `pkg/logger/logger_3rd_party.go` (`89604f70`).
- Added opt-in per-channel `inbound_rate_limit` (`pkg/channels/rate_limit.go`) and daily session/sender token budgets persisted in `state/token_budget.json` (`pkg/agent/token_budget.go`) (`7781010e`).
- Added `tool_describe` (`pkg/tools/tool_describe.go`) to reload parameter schemas for up to 8 exact deferred tool names after compaction or argument-validation errors (`e6aa06cf`).

## Capabilities

### New Capabilities

- `security-hardening`: cron `allow_command` enforcement, `exec` interactive session guards, centralized `pkg/redact` masking, opt-in inbound rate limits and daily token budgets, and `tool_describe` deferred-tool schema discovery.

## Impact

- **Code**: `pkg/tools/cron.go`, `pkg/tools/shell.go`, `pkg/redact/`, `pkg/config/redact.go`, `pkg/logger/logger_3rd_party.go`, `pkg/channels/rate_limit.go`, `pkg/channels/base.go`, `pkg/agent/token_budget.go`, `pkg/agent/agent_message.go`, `pkg/agent/pipeline_llm.go`, `pkg/tools/tool_describe.go`, `pkg/tools/validate.go`, `pkg/agent/instance.go`.
- **Release**: shipped as `v0.6.2` (`d03f7b41`, epic `picoclaw-sii`).
