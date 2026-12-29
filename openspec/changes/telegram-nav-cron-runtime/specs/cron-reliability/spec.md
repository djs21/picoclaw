# cron-reliability Specification

## Purpose

Allow immediate manual cron execution (`run`), safely reload externally modified `cron/jobs.json`, and prevent overlapping self-concurrent runs of the same job.

## ADDED Requirements

### Requirement: Immediate `run` action
`CronService` and `CronTool` SHALL support running an existing job immediately via `action: "run"` without modifying its configured schedule.

#### Scenario: Running a job preserves its schedule
- **WHEN** `RunJobNow(id)` executes an existing scheduled job
- **THEN** the job runs immediately and its `Schedule` remains unchanged

### Requirement: Anti-overlap self-concurrent run guard
`CronService` SHALL track active job IDs and refuse to start a second concurrent execution of a job that is already running.

#### Scenario: Overlapping trigger skipped cleanly
- **WHEN** `RunJobNow(id)` or a scheduled tick fires while `id` is already executing
- **THEN** the second execution is rejected/skipped without starting a duplicate run

### Requirement: Safe hot-reload of `cron/jobs.json`
`CronService` SHALL detect modification-time changes on `cron/jobs.json`, reload valid JSON atomically under lock, and preserve the previous schedule on malformed files.

#### Scenario: Malformed jobs.json keeps existing schedule
- **WHEN** `cron/jobs.json` is overwritten with invalid JSON
- **THEN** reload logs a warning and retains the previously loaded jobs
