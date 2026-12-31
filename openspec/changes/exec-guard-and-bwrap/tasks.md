## 1. Turn Loop-Stop Reporting (`picoclaw-h67`)

- [x] 1.1 Write TDD tests in `pkg/agent/turn_coord_test.go` and `pkg/agent/tool_loop_test.go` for `loopActionStop` propagation, `ResponseHandled=true` repeat-stop, mid-batch `tool_call_id` placeholders, and `deniedToolStopMessage` unblock hints.
- [x] 1.2 Propagate `exec.finalContent` (falling back to `DefaultResponse`) on `ToolControlBreak` in `pkg/agent/turn_coord.go`.
- [x] 1.3 Reset `exec.allResponsesHandled = false` and emit skipped tool messages for remaining calls on `loopActionStop` in `pkg/agent/pipeline_execute.go`.
- [x] 1.4 Format `deniedToolStopMessage` with last denial reason and concrete unblock hints in `pkg/agent/tool_loop.go`.
- [x] 1.5 Update `pkg/agent/AGENTS.md` and verify `go test -tags stdjson ./pkg/agent/...`.

## 2. AST-First `exec` Guard (`picoclaw-dc0`)

- [x] 2.1 Elevate inline eval (`python`/`python3 -c`, `node -e`/`--eval`/`-p`) to `RiskUnknown` in `pkg/tools/shell_ast.go` with TDD tests in `pkg/tools/shell_ast_test.go`.
- [x] 2.2 Implement conservative quoted heredoc masking in `pkg/tools/shell_heredoc.go`.
- [x] 2.3 Split `hardlineDenyPatterns`, `selfProtectionHardlinePatterns`, `opaqueFallbackPatterns`, and `defaultDenyPatterns` in `pkg/tools/shell.go`, keeping `customDenyPatterns` on raw text.
- [x] 2.4 Migrate `guardCommand` workspace path validation on Unix to AST `extractASTPathCandidates` (supporting `file://` URIs and redirects) with regex fallback on parse failure or Windows.
- [x] 2.5 Append conditional dedicated-file-tools hint (`read_file`, `edit_file`, `grep_search`) to `ExecTool.Description()`.
- [x] 2.6 Update `pkg/tools/AGENTS.md` and verify `pkg/tools` tests.

## 3. `bwrap` Sandbox Hardening (`picoclaw-f28`)

- [x] 3.1 Replace `--ro-bind / /` with `minimalBwrapSystemROPaths`, `--setenv HOME <workspace>`, `BuildBwrapArgsWithBinds`, and `ProbeBwrapSandbox` in `pkg/tools/bwrap_sandbox.go`.
- [x] 3.2 Add `sandbox_ro_binds` / `sandbox_rw_binds` to `ExecConfig` (`pkg/config/config.go`), sync them to `guardCommand` when `sandbox == "bwrap"`, and enforce fail-closed canary probe errors in `ExecTool.Execute` (`pkg/tools/shell.go`).
- [x] 3.3 Update `pkg/tools/bwrap_sandbox_test.go` and `pkg/tools/AGENTS.md`, then verify `go build -tags stdjson ./...` and targeted package test suites.
