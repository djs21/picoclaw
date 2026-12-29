## 0. Tracker and workflow mapping

Every group below maps 1:1 to one `sbeads` task under epic `picoclaw-6ny` and equals one atomic commit.

Epic: `picoclaw-6ny` — Telegram inline nav keyboards, cron run/reload/anti-overlap, and runtime memory tuning (openspec `telegram-nav-cron-runtime`).

| Group | Bead | Scope | Depends on |
|---|---|---|---|
| 1 | `picoclaw-6ny.1` | Telegram inline nav keyboards (`nav:` prefix) | — |
| 2 | `picoclaw-6ny.2` | Cron `run` action, hot-reload `jobs.json`, anti-overlap | — |
| 3 | `picoclaw-6ny.3` | Opt-in `PICOCLAW_MEMORY_LIMIT_MB` & `PICOCLAW_GOGC` | — |
| 4 | `picoclaw-6ny.4` | Docs, DOX update, and full verification | `picoclaw-6ny.1`, `picoclaw-6ny.2`, `picoclaw-6ny.3` |

## 1. Telegram inline nav keyboards (`picoclaw-6ny.1`)

- [x] 1.1 Write failing unit tests in `pkg/channels/telegram/nav_test.go` for `nav:` callback parsing, non-collision with `exec_ok:`/`exec_no:`/`exec_al:`, and pagination (`Prev`/`Next`, page size 8).
- [x] 1.2 Create `pkg/channels/telegram/nav.go` and register `nav:` callback handling cleanly in `pkg/channels/telegram/telegram.go`.
- [x] 1.3 Verify: `go test -tags stdjson ./pkg/channels/telegram/...`.
- Suggested commit: `feat(telegram): add paginated inline nav keyboards for skills and models`

## 2. Cron reliability bundle (`picoclaw-6ny.2`)

- [x] 2.1 Write failing unit tests in `pkg/cron/service_test.go` covering `RunJobNow` preserving schedule, anti-overlap rejection, and hot-reload of valid vs malformed `jobs.json`.
- [x] 2.2 Implement `runningJobs` guard, modtime-based reload, and `RunJobNow` in `pkg/cron/service.go`, and wire `case "run":` in `pkg/tools/cron.go`.
- [x] 2.3 Verify: `go test -tags stdjson ./pkg/cron/... ./pkg/tools -run Cron`.
- Suggested commit: `feat(cron): add run action, jobs.json hot-reload, and anti-overlap guard`

## 3. Runtime memory tuning (`picoclaw-6ny.3`)

- [x] 3.1 Add `applyRuntimeMemoryTuning()` in `cmd/picoclaw/main.go` honoring positive `PICOCLAW_MEMORY_LIMIT_MB` and `PICOCLAW_GOGC` plus unit test.
- [x] 3.2 Verify: `go test -tags stdjson ./cmd/picoclaw/...`.
- Suggested commit: `feat(runtime): support PICOCLAW_MEMORY_LIMIT_MB and PICOCLAW_GOGC env knobs`

## 4. Docs, DOX update, and verification (`picoclaw-6ny.4`)

- [x] 4.1 Update `docs/reference/cron.md`, `pkg/channels/AGENTS.md`, and `cmd/AGENTS.md`.
- [x] 4.2 Run `go build -tags stdjson ./...`, affected package tests, and `openspec validate telegram-nav-cron-runtime`.
- Suggested commit: `docs: document telegram nav keyboards, cron reliability, and memory env knobs`
