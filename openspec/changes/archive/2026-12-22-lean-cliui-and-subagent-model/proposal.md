## Why

Two lean ports from `afjcjsbx/picoclaw` lowered binary footprint further (`24.4 MB -> 23.8 MB`) and allowed running subagents on a cheaper/faster dedicated model. Shipped in `v0.6.4` (`7cb72af5`).

## What Changes

- Replaced `lipgloss` and `termenv` in `cmd/picoclaw/internal/cliui/` with plain output and ANSI 16-color escapes (`546a74c3`).
- Added `agents.defaults.auxiliary.subagent` model override in `pkg/config/config.go` and `pkg/agent/subturn.go` (`2b2b3683`).

## Capabilities

### New Capabilities

- `lean-cliui-subagent-model`: dependency-free `cliui` styling with `--no-color`/`NO_COLOR` support and opt-in auxiliary model override for subagents.

## Impact

- **Code**: `cmd/picoclaw/internal/cliui/`, `pkg/config/config.go`, `pkg/agent/subturn.go`, `config/config.example.json`.
- **Release**: shipped as `v0.6.4` (`7cb72af5`, epic `picoclaw-hv1`).
