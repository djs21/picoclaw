## Why

Live Telegram sessions on `v0.9.4` surfaced three interlocking failures around `exec` safety and turn termination:

1. **Silent turn termination (`picoclaw-h67`)**: When `toolLoopDetector` triggers `loopActionStop`, `pipeline_execute.go` sets `exec.finalContent = loopMsg` and returns `ToolControlBreak`, but `turn_coord.go` ignores `exec.finalContent` (leaving `finalContent` empty). Users receive no explanation and the session records an empty assistant message.
2. **Regex-first false positives & path-guard gaps (`picoclaw-dc0`)**: `defaultDenyPatterns` ran over raw strings (tripping on quoted heredocs like `cat <<'EOF'`, prose containing `eval`, and `$(...)`), `python3 -c` / `node -e` bypassed `unknown_command_policy` as `RiskSafe`, and raw-regex path checking missed quote-spliced obfuscation (`/e""tc/pa\sswd`).
3. **`bwrap` read-leak & startup blind spot (`picoclaw-f28`)**: `bwrap_sandbox.go` mounted `--ro-bind / /`, leaving non-secret host files outside the workspace readable inside the sandbox, had no `sandbox_ro_binds` / `sandbox_rw_binds` config, and did not probe `bwrap` availability/userns at startup.

## What Changes

- **Turn loop-stop propagation & denial UX (`picoclaw-h67`)**: Propagate `exec.finalContent` on `ToolControlBreak` in `pkg/agent/turn_coord.go` (falling back to `DefaultResponse`), reset `allResponsesHandled = false` and emit skipped `tool_call_id` placeholders for remaining calls in `pkg/agent/pipeline_execute.go`, and format `deniedToolStopMessage` with last denial reason and concrete unblock hints in `pkg/agent/tool_loop.go`.
- **AST-first `exec` guard (`picoclaw-dc0`)**: Add conservative quoted heredoc masking (`pkg/tools/shell_heredoc.go`), elevate `python`/`python3 -c` and `node -e`/`--eval`/`-p` to `RiskUnknown` in `pkg/tools/shell_ast.go`, migrate `guardCommand` path validation to AST `NormalizedWords` + redirects on Unix, introduce unconditional `hardlineDenyPatterns` and `selfProtectionHardlinePatterns`, move regex fallback patterns to `opaqueFallbackPatterns` (AST parse failure / Windows only), preserve `customDenyPatterns` on raw text, and append a conditional dedicated-file-tools hint (`read_file`, `edit_file`, `grep_search`) to `ExecTool.Description()`.
- **`bwrap` sandbox hardening (`picoclaw-f28`)**: Replace `--ro-bind / /` with a minimal system read-only allowlist + `--bind <workspace> <workspace>` + `--setenv HOME <workspace>` in `pkg/tools/bwrap_sandbox.go`, add `sandbox_ro_binds` / `sandbox_rw_binds` to `ExecConfig` (`pkg/config/config.go`) synced to `guardCommand` (still blocking `IsSecretPath`), and run a fail-closed startup canary probe (`ProbeBwrapSandbox`).

## Capabilities

### New Capabilities

- `turn-loop-stop-reporting`: Non-empty `loopActionStop` explanation propagation, mid-batch `tool_call_id` placeholder pairing, and structured `deniedToolStopMessage` unblock hints.
- `exec-ast-guard`: Unified `mvdan.cc/sh/v3` AST-first `exec` guard with conservative heredoc masking, inline-eval risk elevation, hardline/self-protection rules, and conditional file-tools hint.
- `bwrap-sandbox-hardening`: Minimal root allowlist `bwrap` confinement, `sandbox_ro_binds`/`sandbox_rw_binds` guard synchronization, and fail-closed startup canary probe.

### Modified Capabilities

- `bwrap-exec-sandbox`: Replace `--ro-bind / /` with minimal read-only system allowlist, `HOME=<workspace>`, canonical symlink/`~/` resolution, `sandbox_ro_binds`/`sandbox_rw_binds`, fail-closed `ProbeBwrapSandbox`, and `background=true` parity (rejecting `pty=true`).
- `tool-loop-detection`: Format `deniedToolStopMessage` with typed `denialKind`, UTF-8 rune truncation, last reason, and `"To unblock:"` hints (preserving `restrict_to_workspace`, `allow_read_paths`, `allow_write_paths`, and `deny patterns` for safety-guard stops).

## Impact

- **Code**: `pkg/agent/turn_coord.go`, `pkg/agent/pipeline_execute.go`, `pkg/agent/tool_loop.go`, `pkg/tools/shell.go`, `pkg/tools/shell_ast.go`, `pkg/tools/shell_heredoc.go`, `pkg/tools/bwrap_sandbox.go`, `pkg/config/config.go`.
- **Tests**: `pkg/agent/turn_coord_test.go`, `pkg/agent/tool_loop_test.go`, `pkg/tools/shell_test.go`, `pkg/tools/shell_ast_test.go`, `pkg/tools/bwrap_sandbox_test.go`.
- **Docs/DOX**: `README.md`, `AGENTS.md`, `pkg/agent/AGENTS.md`, `pkg/tools/AGENTS.md`, `docs/reference/tools_configuration.md`, `config/config.example.json`.
- **sbeads**: `picoclaw-h67`, `picoclaw-dc0`, `picoclaw-f28`, `picoclaw-96o`, `picoclaw-vu6`, `picoclaw-vc4`, `picoclaw-d1f`, `picoclaw-497`.
