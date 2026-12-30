## 0. Tracker and workflow mapping

Every group maps 1:1 to one `sbeads` task under epic `picoclaw-ox5` and equals one atomic commit.

| Group | Bead | Scope |
|---|---|---|
| 1 | `picoclaw-ox5.2` | Secret-file deny list (`pkg/tools/secret_guard.go`) |
| 2 | `picoclaw-ox5.1` | Optional `bwrap` OS sandbox (`tools.exec.sandbox: "bwrap"`) |
| 3 | `picoclaw-ox5.4` | Workspace TTL cleanup (`tmp/` 7d, `.artifacts/` 24h) |
| 4 | `picoclaw-ox5.9` | Native pure-Go `grep_search` builtin tool |
| 5 | `picoclaw-ox5.5` | Parallel execution helper for read-only tool calls |

## 1. Secret-file deny list (`picoclaw-ox5.2`)

- [x] 1.1 Write failing unit tests in `pkg/tools/secret_guard_test.go`.
- [x] 1.2 Create `pkg/tools/secret_guard.go` and enforce in `ExecTool.guardCommand`.
- [x] 1.3 Verify: `go test -tags stdjson ./pkg/tools -run TestIsSecretPath`.

## 2. Optional `bwrap` OS sandbox (`picoclaw-ox5.1`)

- [x] 2.1 Add `Sandbox string` (`"none"`/`"bwrap"`) and `EffectiveSandbox()` to `config.ExecConfig`.
- [x] 2.2 Write failing unit tests in `pkg/tools/bwrap_sandbox_test.go`.
- [x] 2.3 Create `pkg/tools/bwrap_sandbox.go` and wire into `ExecTool.runSync` (fail closed if `bwrap` missing).
- [x] 2.4 Verify: `go test -tags stdjson ./pkg/tools -run TestBuildBwrapArgs`.

## 3. Workspace TTL cleanup (`picoclaw-ox5.4`)

- [x] 3.1 Write failing unit tests in `pkg/tools/workspace_cleanup_test.go`.
- [x] 3.2 Create `pkg/tools/workspace_cleanup.go` (`PruneDirByAge`, `DefaultTmpMaxAge = 7d`, `DefaultArtifactsMaxAge = 24h`).
- [x] 3.3 Verify: `go test -tags stdjson ./pkg/tools -run TestPruneDirByAge`.

## 4. Native pure-Go `grep_search` tool (`picoclaw-ox5.9`)

- [x] 4.1 Write failing unit tests in `pkg/tools/fs/grep_search_test.go`.
- [x] 4.2 Create `pkg/tools/fs/grep_search.go`, facade `pkg/tools/grep_search_facade.go`, register in `pkg/agent/instance.go`, and list in `web/backend/api/tools.go`.
- [x] 4.3 Verify: `go test -tags stdjson ./pkg/tools/fs -run TestGrepSearch`.

## 5. Parallel read-only tool execution (`picoclaw-ox5.5`)

- [x] 5.1 Write failing unit tests in `pkg/agent/parallel_tools_test.go`.
- [x] 5.2 Create `pkg/agent/parallel_tools.go` (`isReadOnlyTool`, `runReadOnlyBatch` using `errgroup`).
- [x] 5.3 Verify: `go test -tags stdjson ./pkg/agent -run TestRunReadOnlyBatch`.
