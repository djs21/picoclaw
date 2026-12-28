# exec-approval-flow Specification

## Purpose
TBD - created by archiving change exec-ast-security-approval. Update Purpose after archive.
## Requirements
### Requirement: Configurable unknown command policy
`tools.exec` SHALL support `unknown_command_policy` (`"block"`, `"ask"`, `"allow"`; default `"block"`) and `approval_timeout_seconds` (default `60`, clamped `[10, 300]`).

#### Scenario: Policy `block` rejects unknown or high-risk commands
- **WHEN** `unknown_command_policy` is `"block"` and the classifier returns `RiskUnknown` or `RiskHighRisk`
- **THEN** `exec` denies the command immediately with the risk reason

#### Scenario: Non-interactive context fails closed
- **WHEN** `unknown_command_policy` is `"ask"` but the call originates from cron or a channel that does not implement `ApprovalCapable`
- **THEN** `exec` denies the command immediately without blocking

### Requirement: Thread-safe pending approval coordinator
Pending approvals SHALL use opaque random IDs, support concurrent turns (`max_parallel_turns`), time out cleanly, and verify the approving user matches the originating sender.

#### Scenario: Different user attempts approval in group chat
- **WHEN** a Telegram user whose ID differs from the originating `SenderID` clicks `Approve`
- **THEN** the coordinator rejects the resolution and keeps the request pending

#### Scenario: Approval timeout denies execution
- **WHEN** no valid approval arrives before `approval_timeout_seconds`
- **THEN** `exec` returns a denial error noting approval timed out

### Requirement: Telegram inline keyboard approval prompt
When `TelegramChannel` handles `RequestExecApproval`, it SHALL redact the command preview via `pkg/redact.Text`, shorten the active workspace prefix to `./`, render an HTML monospace card with risk badge, present **Approve** and **Deny** inline buttons (plus an in-memory TTL **Allow** button for `RiskUnknown` only, governed by `tools.exec.approval_always_scope` `"command"`/`"session"` and `tools.exec.approval_always_ttl_minutes`), and update the message with the final decision.

#### Scenario: Originating sender approves command
- **WHEN** the originating sender clicks `Approve` before timeout
- **THEN** the pending request resolves as approved, the Telegram message removes buttons and shows the outcome, and `exec` proceeds

