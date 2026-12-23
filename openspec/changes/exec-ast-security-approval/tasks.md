## 0. Tracker and workflow mapping

Every group below maps 1:1 to one `sbeads` task under epic `picoclaw-4fp` and equals one atomic commit (per root `AGENTS.md`). Do not renumber.

Epic: `picoclaw-4fp` — AST exec security classifier, interactive approval, and sliding-window denial detector (openspec `exec-ast-security-approval`).

| Group | Bead | Scope | Depends on |
|---|---|---|---|
| 1 | `picoclaw-4fp.1` | Shell AST risk classifier and normalizer (`mvdan.cc/sh/v3`) | — |
| 2 | `picoclaw-4fp.2` | Config `unknown_command_policy` and approval coordinator | `picoclaw-4fp.1` |
| 3 | `picoclaw-4fp.3` | Telegram inline Approve/Deny buttons and callback handler | `picoclaw-4fp.2` |
| 4 | `picoclaw-4fp.4` | Sliding-window loop detector with denial tracking | — |
| 5 | `picoclaw-4fp.5` | Config example, docs, DOX update, and verification | `picoclaw-4fp.3`, `picoclaw-4fp.4` |

Claim each bead with `sbeads claim <id> --agent <name>` before editing and close with `sbeads close <id>` after tests pass.

Reference specs:
- `openspec/changes/exec-ast-security-approval/specs/exec-ast-classifier/spec.md`
- `openspec/changes/exec-ast-security-approval/specs/exec-approval-flow/spec.md`
- `openspec/changes/exec-ast-security-approval/specs/sliding-window-loop-detection/spec.md`

Design decisions: `openspec/changes/exec-ast-security-approval/design.md` (D1..D5).

## 1. Shell AST risk classifier and normalizer (`picoclaw-4fp.1`)

- [ ] 1.1 Add `mvdan.cc/sh/v3 v3.15.0` to `go.mod` (`go get mvdan.cc/sh/v3@v3.15.0`).
- [ ] 1.2 Write failing unit tests in `pkg/tools/shell_ast_test.go` covering `RiskSafe`, `RiskUnknown`, `RiskHighRisk`, `RiskBlocked`, unparsable syntax, ANSI-C quoting, escaped path separators (`\/etc\/passwd`), and `$IFS` splitting.
- [ ] 1.3 Create `pkg/tools/shell_ast.go` implementing single-parse AST walker, normalizer, and risk tier classifier integrated cleanly with `workspaceRoot` and `allowedPathPatterns`.
- [ ] 1.4 Verify: `go test -tags stdjson ./pkg/tools/...`.
- Suggested commit: `feat(exec): add mvdan.cc/sh AST risk classifier and normalizer`

## 2. Config `unknown_command_policy` and approval coordinator (`picoclaw-4fp.2`)

- [ ] 2.1 Add `UnknownCommandPolicy` (`"block"`/`"ask"`/`"allow"`, default `"block"`) and `ApprovalTimeoutSeconds` (default `60`, clamped `[10, 300]`) to `config.ExecConfig`.
- [ ] 2.2 Write failing tests in `pkg/tools/exec_approval_test.go` covering opaque ID generation, sender mismatch rejection, timeout, context cancellation, and concurrent parallel-turn isolation.
- [ ] 2.3 Create `pkg/tools/exec_approval.go` implementing the thread-safe pending approval coordinator and integrate risk-policy resolution into `ExecTool.executeRun` / `guardCommand` (non-interactive/cron fail closed).
- [ ] 2.4 Verify: `go test -tags stdjson ./pkg/tools/... ./pkg/config/...`.
- Suggested commit: `feat(exec): add unknown_command_policy and approval coordinator`

## 3. Telegram inline Approve/Deny buttons (`picoclaw-4fp.3`)

- [ ] 3.1 Add optional `ApprovalCapable` interface in `pkg/channels/interfaces.go`.
- [ ] 3.2 Write failing tests in `pkg/channels/telegram/approval_test.go` verifying redacted command preview, `Approve`/`Deny` callback routing, sender verification, and message edit on resolution.
- [ ] 3.3 Implement `pkg/channels/telegram/approval.go` handling `RequestExecApproval` and `CallbackQuery` (`exec_ok:<id>` / `exec_no:<id>`) and wire `ApprovalCapable` into `pkg/agent/pipeline_execute.go`.
- [ ] 3.4 Verify: `go test -tags stdjson ./pkg/channels/telegram/... ./pkg/agent/...`.
- Suggested commit: `feat(telegram): add inline Approve/Deny exec approval callbacks`

## 4. Sliding-window loop detector with denial tracking (`picoclaw-4fp.4`)

- [ ] 4.1 Write failing tests in `pkg/agent/tool_loop_test.go` covering interleaved non-consecutive repeats inside a 16-call window, 4 consecutive denials, and 6 total denials in the window.
- [ ] 4.2 Update `pkg/agent/tool_loop.go` to use a bounded 16-call sliding window and count safety/policy/approval denials.
- [ ] 4.3 Verify: `go test -tags stdjson ./pkg/agent/...`.
- Suggested commit: `feat(agent): upgrade tool loop detector to sliding window with denial tracking`

## 5. Config example, docs, DOX update, and verification (`picoclaw-4fp.5`)

- [ ] 5.1 Update `config/config.example.json` with `tools.exec.unknown_command_policy` and `tools.exec.approval_timeout_seconds`.
- [ ] 5.2 Update `docs/reference/tools_configuration.md` and owning `AGENTS.md` files (`pkg/tools/AGENTS.md`, `pkg/channels/AGENTS.md`, `pkg/agent/AGENTS.md`).
- [ ] 5.3 Run full verification: `go build -tags stdjson ./...`, core tests, web tests, and `openspec validate exec-ast-security-approval`.
- Suggested commit: `docs: document AST exec classifier, approval flow, and sliding-window loop detector`
