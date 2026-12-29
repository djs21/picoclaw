## Why

Three small, low-blast-radius improvements remain from the `afjcjsbx/picoclaw` audit and fit this fork's lean, `-tags stdjson` direction without adding any new dependencies:

1. **Telegram navigation ergonomics**: `TelegramChannel` already has inline callback routing (`pkg/channels/telegram/approval.go`), yet `/list`, `/use <skill>`, and `/switch model` still require typing exact names manually on mobile.
2. **Cron operational reliability**: `pkg/cron/service.go` and `pkg/tools/cron.go` lack an immediate `run` action (execute a job without altering its schedule), automatic reload when `cron/jobs.json` changes on disk, and protection against a slow job overlapping itself.
3. **Runtime memory tuning**: operators running PicoClaw on small machines have no env-var knobs (`PICOCLAW_MEMORY_LIMIT_MB`, `PICOCLAW_GOGC`) to cap Go heap growth cleanly.

## What Changes

- **Telegram inline navigation keyboards (`pkg/channels/telegram/nav.go`)**:
  - Dedicated `nav:` callback prefix (strictly separate from `exec_ok:` / `exec_no:` / `exec_al:`).
  - Paginated inline keyboards for `/list` (entry menu), `/use` (skills), and `/switch` (models), editing the message in place on page navigation.
  - Validate originating sender when handling `nav:` callbacks in group chats.
- **Cron reliability bundle (`pkg/cron/service.go`, `pkg/tools/cron.go`)**:
  - Add `RunJobNow(id)` and `cron` tool `action: "run"` to trigger an existing job immediately without modifying its schedule.
  - Track `jobs.json` modtime and safely reload under mutex before tick evaluation when externally updated.
  - Track currently running job IDs so a slow job cannot start a second overlapping execution of itself.
- **Opt-in runtime memory tuning (`cmd/picoclaw/main.go`)**:
  - Apply `debug.SetMemoryLimit` when `PICOCLAW_MEMORY_LIMIT_MB > 0` and `debug.SetGCPercent` when `PICOCLAW_GOGC > 0`.

No breaking changes and zero new third-party dependencies.

## Capabilities

### New Capabilities

- `telegram-nav-keyboards`: paginated Telegram inline keyboards for `/list`, `/use`, and `/switch` using isolated `nav:` callback payloads.
- `cron-reliability`: immediate `run` action, safe `jobs.json` reload on disk modification, and per-job anti-overlap execution guard.

### Modified Capabilities

(none — runtime memory env tuning is an additive startup knob covered directly in `tasks.md`.)

## Impact

- **Code**: `pkg/channels/telegram/nav.go` (+ callback routing in `telegram.go`), `pkg/cron/service.go`, `pkg/tools/cron.go`, `cmd/picoclaw/main.go`.
- **Docs/DOX**: `docs/reference/cron.md`, `pkg/channels/AGENTS.md`, `cmd/AGENTS.md`.
- **Build**: pure Go, zero new dependencies, `-tags stdjson`.
