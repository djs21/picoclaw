## Context

This fork runs `picoclaw v0.8.1` (`-tags stdjson`). `TelegramChannel` already routes inline button callbacks in `pkg/channels/telegram/telegram.go` for exec approvals (`exec_ok:`, `exec_no:`, `exec_al:`). `pkg/cron/service.go` persists jobs to `cron/jobs.json` and runs scheduled jobs through `pkg/tools/cron.go`.

## Goals / Non-Goals

**Goals:**
- Keep Telegram navigation callbacks completely isolated from exec approval callbacks.
- Make cron jobs triggerable on demand (`run`), reloadable when `jobs.json` changes, and immune to self-overlapping runs.
- Expose opt-in `PICOCLAW_MEMORY_LIMIT_MB` and `PICOCLAW_GOGC` env knobs without changing default Go runtime behavior when unset.

**Non-Goals:**
- No changes to existing `exec_ok:` / `exec_no:` / `exec_al:` approval callbacks or `ApprovalCoordinator`.
- No Web UI redesign or new config file schema fields.
- No new third-party dependencies.

## Decisions

### D1: Isolated `nav:` callback protocol (`pkg/channels/telegram/nav.go`)
- Callback prefixes (all well under Telegram's 64-byte `callback_data` limit):
  - `nav:menu` — show `/list` action buttons (`Skills`, `Models`)
  - `nav:skills:<page>` — paginated skills list (page size `8`, `Prev`/`Next` buttons)
  - `nav:models:<page>` — paginated models list (page size `8`, `Prev`/`Next` buttons)
- Keep `nav:` handler separate from `handleApprovalCallback` (each ignores callbacks without its own prefix).
- For non-private chats, ignore or warn when a callback user does not match the command issuer.

### D2: Cron `RunJobNow`, reload on mtime, and anti-overlap (`pkg/cron/service.go`)
- Maintain `runningJobs map[string]struct{}` protected by the service mutex.
- Before executing a job (scheduled or manual `RunJobNow`), check `runningJobs[job.ID]`: if already running, skip/return an explicit `"job is already running"` notice instead of starting a concurrent duplicate.
- Always remove `job.ID` from `runningJobs` in `defer`.
- Record `jobsFileModTime time.Time` after loading/saving `jobs.json`. Before tick evaluation, `stat` `jobs.json`; if modtime changed and file parses cleanly, replace in-memory jobs atomically under mutex. If parse fails, log warning and keep previous valid jobs.
- Add `case "run":` to `CronTool.Execute` calling `RunJobNow(id)` without changing `Schedule` or `NextRunAtMS`.

### D3: Runtime memory tuning (`cmd/picoclaw/main.go`)
- Read `PICOCLAW_MEMORY_LIMIT_MB` and `PICOCLAW_GOGC` in a small helper `applyRuntimeMemoryTuning()`.
- Only call `debug.SetMemoryLimit(int64(mb) * 1024 * 1024)` / `debug.SetGCPercent(pct)` when the env var parses as a positive integer; ignore invalid/empty values cleanly.

## Risks / Trade-offs

- **Risk: Callback collision between navigation and exec approval buttons.**
  - Mitigation: strict disjoint prefixes (`nav:` vs `exec_ok:` / `exec_no:` / `exec_al:`) verified by unit tests.
- **Risk: External write leaves `jobs.json` temporarily invalid during reload.**
  - Mitigation: parse into a fresh struct first; keep previous in-memory schedule on any error.
- **Risk: Job panic leaves ID stuck in `runningJobs`.**
  - Mitigation: `defer` cleanup removes `job.ID` unconditionally.

## Migration Plan

1. Zero breaking config changes.
2. `PICOCLAW_MEMORY_LIMIT_MB` and `PICOCLAW_GOGC` are opt-in and inactive when unset.
3. Rollback is a clean revert per atomic bead commit.
