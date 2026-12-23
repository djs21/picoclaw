## Context

This fork runs `picoclaw v0.7.2` (`-tags stdjson`, `max_parallel_turns: 3`, active channels `telegram`, `discord`, `whatsapp` bridge, `pico`). Today `pkg/tools/shell.go` relies on regex `defaultDenyPatterns` plus `workspaceRoot` path checks (fixed in `picoclaw-117`). `pkg/agent/tool_loop.go` already tracks exact consecutive repeats and consecutive `Command blocked by safety guard` errors.

`afjcjsbx/picoclaw` uses `mvdan.cc/sh/v3 v3.15.0` for pure-Go POSIX/Bash AST parsing paired with `unknown_command_policy` (`ask`/`allow`/`block`) and interactive approval.

## Goals / Non-Goals

**Goals:**
- Replace fragile raw-regex guessing for compound/quoted commands with a single-parse `mvdan.cc/sh/v3` AST risk classifier.
- Normalize common shell obfuscation tricks before risk matching.
- Give users interactive **Approve / Deny** control in Telegram for `RiskUnknown` / `RiskHighRisk` commands when `unknown_command_policy` is `"ask"`.
- Fail closed (`"block"`) on cron/non-interactive channels or when approval times out.
- Stop non-consecutive retry loops and repeated policy/approval denials via a sliding-window loop detector.

**Non-Goals:**
- Do not add OS-level sandboxes (`firejail`, `bwrap`, Docker).
- Do not add protected-path locks on `workspace/skills/`.
- Do not build a Web UI approval modal in this change (Telegram inline keyboard first; other channels return a clear fail-closed notice).

## Decisions

### D1: Single-parse AST classifier (`pkg/tools/shell_ast.go`)
- Use `mvdan.cc/sh/v3/syntax` (`syntax.NewParser(syntax.Variant(syntax.LangBash))`) to parse the command once.
- On parse failure: classify as `RiskUnknown` (never silently allow unparsable shell strings).
- Walk AST nodes (`*syntax.CallExpr`, `*syntax.Redirect`, `*syntax.CmdSubst`, `*syntax.ProcSubst`, `*syntax.BinaryCmd`, `*syntax.SglQuoted`, `*syntax.DblQuoted`, `*syntax.DollarSingleQuoted`).
- Normalize each resolved word:
  - Expand ANSI-C escapes (`$'...'`, e.g. `\x2f` -> `/`, `\141` -> `a`).
  - Strip harmless backslash escapes in unquoted literals (`\/etc\/passwd` -> `/etc/passwd`).
  - Flag `$IFS` substitution used to split command names.
- Classification tiers (highest risk across all AST nodes wins):
  - `RiskBlocked`: catastrophic/explicitly forbidden patterns (`rm -rf /`, `mkfs`, `dd if=`, block device writes, fork bomb, `shutdown`/`reboot`/`poweroff`, explicit `custom_deny_patterns`).
  - `RiskSafe`: known read-only/workspace inspection & standard dev tooling (`ls`, `cat`, `head`, `tail`, `grep`, `rg`, `find`, `wc`, `stat`, `pwd`, `echo`, `printf`, `date`, `uname`, `diff`, `sort`, `uniq`, `go build/test/vet`, `git status/diff/log/show`, `python3`, `jq`, `curl` GET without pipe-to-shell) when all paths stay inside `workspaceRoot` or `allowedPathPatterns`.
  - `RiskUnknown`: commands not in the safe set (or unparsable syntax, dynamic command names, benign heredocs/substitutions like `$(...)` outside `RiskBlocked`).
  - `RiskHighRisk`: network-to-shell pipelines (`curl|sh`, `wget|bash`), privilege escalation (`sudo`), destructive package/git/process actions (`apt remove`, `git push`, `kill`, `chmod`, `chown`, `ssh`).

### D2: Config & policy (`tools.exec.unknown_command_policy`)
- Add to `config.ExecConfig`:
  - `UnknownCommandPolicy string` (`json:"unknown_command_policy"`, values: `"block"` | `"ask"` | `"allow"`, default `"block"` for backward safety).
  - `ApprovalTimeoutSeconds int` (`json:"approval_timeout_seconds"`, default `60`, clamped to `[10, 300]`).
- Resolution matrix:
  - `RiskBlocked` → always denied immediately (no approval prompt).
  - `RiskSafe` → allowed immediately (subject to `workspaceRoot` / `allowedPathPatterns`).
  - `RiskUnknown` / `RiskHighRisk`:
    - If `custom_allow_patterns` matches and not `RiskBlocked` → allowed.
    - Else if policy is `"allow"` → allowed.
    - Else if policy is `"ask"` and active channel implements `ApprovalCapable` and caller is interactive (not cron) → request user approval.
    - Else → denied with actionable error message naming the command and risk reason.

### D3: Approval coordinator (`pkg/tools/exec_approval.go`)
- Maintain an in-memory map `pending map[string]*pendingApproval` guarded by `sync.Mutex`.
- Generate opaque 8-hex-char request IDs via `crypto/rand` (fits cleanly inside Telegram's 64-byte `callback_data` limit).
- Bind each approval to `{RequestID, SessionKey, SenderID, ChatID, Command, Reason, ExpiresAt}`.
- `Resolve(id, senderID, approved)` rejects expired IDs and mismatches where `senderID != pending.SenderID` (preventing unauthorized group members from approving another user's shell command).
- Context cancellation (e.g. turn aborted or `/stop`) immediately unregisters and cancels the pending approval.

### D4: Telegram inline keyboard (`pkg/channels/telegram/approval.go`)
- Add optional interface `ApprovalCapable` in `pkg/channels/interfaces.go`:
  - `RequestExecApproval(ctx context.Context, req ExecApprovalRequest) (bool, error)`
- In `TelegramChannel`:
  - Send message showing truncated command preview (redacted via `pkg/redact.Text`), risk tier, and two inline buttons: `Approve` (`exec_ok:<id>`) and `Deny` (`exec_no:<id>`).
  - In bot update handler, route `CallbackQuery` with prefix `exec_ok:` / `exec_no:` to the coordinator resolver, answer callback query with confirmation toast, and edit the prompt message to remove buttons and display the final decision (`Approved` / `Denied` / `Expired`).
  - Enforce that only the originating `SenderID` can resolve the button click.

### D5: Sliding-window loop detector (`pkg/agent/tool_loop.go`)
- Replace unbounded `repeatCounts` map with a bounded ring/slice window of the last `16` tool calls per turn.
- Count identical canonical `(toolName, args)` signatures anywhere inside the window (warn at `3`, stop at `5`).
- Count all policy/safety/approval denials (`"Command blocked by safety guard"`, `"exec approval denied"`, `"exec approval timed out"`, `"requires approval"`) toward a per-turn denial streak (stop at `4` consecutive denials or `6` total denials in the window).

## Risks / Trade-offs

- **Risk: `ask` mode stalls autonomous cron jobs or unattended chats.**
  - Mitigation: cron and non-`ApprovalCapable` channels always fail closed (`block`), and approval timeout defaults to `60s`.
- **Risk: Group chat member clicks someone else's `Approve` button.**
  - Mitigation: `Resolve` strictly checks `clickingUserID == pending.SenderID`.
- **Risk: Large command text leaks secrets into Telegram approval message.**
  - Mitigation: pass command preview through `pkg/redact.Text` and truncate to 500 chars before sending.

## Migration Plan

1. Default `unknown_command_policy` is `"block"`, preserving safe behavior on upgrade.
2. Users opt into `"ask"` in `~/.picoclaw/config.json` to enable Telegram **Approve / Deny** buttons.
3. Rollback is a single git revert per atomic bead commit.
