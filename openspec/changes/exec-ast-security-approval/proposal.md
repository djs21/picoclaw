## Why

Foreground `exec` safety currently relies on flat regexes in `defaultDenyPatterns` (`pkg/tools/shell.go`). Live logs from this fork show two concrete failures of flat regex blacklisting:
1. Benign idiomatic shell constructs (`$(...)`, `${...}`, `<<'EOF'`, URLs, punctuation) are blocked blindly, forcing the model to write throwaway scripts under `workspace/tmp/*.py` via `edit_file` — which both inflates tool iterations and bypasses shell regex inspection.
2. Obfuscated or novel risky commands cannot be classified accurately by string regexes, and when an action is genuinely ambiguous the user has no interactive way to approve or deny it.

Porting the pure-Go AST classifier, `unknown_command_policy` (`ask`/`allow`/`block`), interactive Telegram inline approval buttons, and sliding-window denial loop tracking from `afjcjsbx/picoclaw` replaces fragile regex guesswork with structured, user-in-the-loop safety — while staying pure Go and `-tags stdjson` compatible.

## What Changes

- **Shell AST risk classifier & normalizer (`pkg/tools/shell_ast.go`)**:
  - Add pure-Go `mvdan.cc/sh/v3 v3.15.0` (exact version used by `afjcjsbx/picoclaw`, zero CGO).
  - Single-parse shell commands into a syntax AST, normalize common evasion tricks (`$IFS`, ANSI-C quoting, escaped path separators like `\/etc/passwd`), and classify each command node into `RiskSafe`, `RiskUnknown`, `RiskHighRisk`, or `RiskBlocked`.
  - Keep existing workspace-root containment (`workspaceRoot` from `v0.7.2`) and `allowedPathPatterns` enforced alongside AST classification.
- **Policy & approval coordinator (`pkg/config/config.go`, `pkg/tools/exec_approval.go`)**:
  - Add `tools.exec.unknown_command_policy` (`"ask"`, `"allow"`, or `"block"`) and `tools.exec.approval_timeout_seconds` (default `60`).
  - Default non-interactive contexts (cron jobs, headless CLI, channels without approval UI) to fail-closed `"block"` when policy is `"ask"`.
  - Thread-safe pending-approval coordinator keyed by random opaque request ID, safe under `max_parallel_turns: 3`.
- **Telegram inline approval UX (`pkg/channels/interfaces.go`, `pkg/channels/telegram/`)**:
  - Add optional `ApprovalCapable` channel interface.
  - Render Telegram inline keyboard buttons (**Approve** / **Deny**) with short callback payload (`exec_approve:<id>` / `exec_deny:<id>`).
  - Verify the clicking user matches the originating sender/allowlist before resolving a pending approval, and edit the prompt message with the outcome (`Approved by ...` / `Denied` / `Timed out`).
- **Sliding-window denial-aware loop detector (`pkg/agent/tool_loop.go`)**:
  - Upgrade `toolLoopDetector` to track identical tool calls across a bounded sliding window (not only consecutive repeats).
  - Track policy, safety-guard, and approval denials so repeated rejected attempts terminate cleanly instead of wasting iterations.

No breaking changes: existing `config.json` files remain valid, `exec` builds pure Go with `-tags stdjson`, and cron/background jobs fail closed when interactive approval is unavailable. Out of scope: OS-level kernel sandboxing (`firejail`/Docker), modifying `edit_file` protected paths, or Web UI approval modals.

## Capabilities

### New Capabilities

- `exec-ast-classifier`: single-parse `mvdan.cc/sh/v3` shell AST risk classification and obfuscation normalization integrated with `guardCommand`.
- `exec-approval-flow`: `tools.exec.unknown_command_policy` (`ask`/`allow`/`block`), thread-safe pending approval coordinator with timeout, and Telegram inline keyboard **Approve / Deny** callbacks.

### Modified Capabilities

- `tool-loop-detection`: extend per-turn loop detector from consecutive-only matching to a bounded sliding window that also counts policy/approval/safety denials.

## Impact

- **Dependencies**: add `mvdan.cc/sh/v3 v3.15.0` (pure Go, zero CGO).
- **Code**: `pkg/tools/shell_ast.go`, `pkg/tools/exec_approval.go`, `pkg/tools/shell.go`, `pkg/config/config.go`, `pkg/channels/interfaces.go`, `pkg/channels/telegram/approval.go`, `pkg/agent/tool_loop.go`, `pkg/agent/pipeline_execute.go`.
- **Docs/DOX**: `config/config.example.json`, `docs/reference/tools_configuration.md`, `pkg/tools/AGENTS.md`, `pkg/channels/AGENTS.md`, `pkg/agent/AGENTS.md`.
- **Build**: pure Go, `-tags stdjson`.
