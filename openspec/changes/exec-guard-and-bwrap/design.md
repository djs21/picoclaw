## Context

All three changes share a single boundary: `AgentLoop` turn coordination (`pkg/agent/`) and `ExecTool` shell/sandbox enforcement (`pkg/tools/`, `pkg/config/`). Keeping `mvdan.cc/sh/v3/syntax` as the single shell parser avoids drift between risk classification, quoted-heredoc masking, and workspace path containment.

## Decisions

1. **Mid-batch `tool_call_id` pairing on `loopActionStop`**: Emit `"Skipped due to tool loop stop."` tool messages for `normalizedToolCalls[i+1:]` and reset `exec.allResponsesHandled = false` so downstream LLM APIs never see orphaned `tool_calls` and `turn_coord.go` delivers `exec.finalContent`.
2. **Conservative quoted heredoc masking (Hermes `#127698` model)**: Only mask `<<'EOF'` / `<<"EOF"` / `<<\EOF` bodies when the statement consumer is a pure data tool (`cat`, `tee`, `grep`, `rg`, `head`, `tail`, `wc`, `jq`, `sed`, `tr`, `cut`, `sort`, `uniq`) without unsafe flags (`sort --compress-program`, `rg --pre`, relative `./grep`) and all downstream pipes are also safe data filters. Code consumers (`python`, `bash`, `osascript`, `node`) remain unmasked.
3. **Inline eval risk elevation**: `python`/`python3 -c` and `node -e`/`--eval`/`-p`/`--print` return `RiskUnknown` so they honor `unknown_command_policy`, while script-file invocations (`python3 script.py`, `node app.js`) stay `RiskSafe`.
4. **Hardline & raw custom deny separation**: `hardlineDenyPatterns` and `selfProtectionHardlinePatterns` (destructive `.picoclaw` ops, `pkill`/`killall picoclaw`, `systemctl stop/disable/mask picoclaw`) always run regardless of `enable_deny_patterns` or `custom_allow_patterns`, while `customDenyPatterns` run on the raw string so rules like `jq` `$ENV` checks cannot be bypassed by heredoc masking.
5. **Minimal `bwrap` root allowlist & fail-closed probe**: Replace `--ro-bind / /` with `minimalBwrapSystemROPaths`, bind `workspace` RW, set `HOME` to `workspace`, sync `sandbox_ro_binds`/`sandbox_rw_binds` into `allowedPathPatterns` (checked after `IsSecretPath`), and fail closed in `Execute` if `ProbeBwrapSandbox` fails at startup.
