# lean-channel-footprint Specification

## Purpose

Keep the fork binary small and maintainable by shipping only active core channels and building with `-tags stdjson`.

## Requirements

### Requirement: Active channel set
The repository SHALL ship only four active chat channels under `pkg/channels/`: `telegram`, `discord`, `whatsapp` (bridge), and `pico`.

#### Scenario: Core build excludes pruned channels
- **WHEN** `picoclaw` is built with `-tags stdjson`
- **THEN** removed channels and `pkg/seahorse` are absent and the core binary does not depend on `goolm`, `mautrix`, `whatsmeow`, `libsignal`, or SQLite

### Requirement: Single build tag contract
`Makefile`, `web/Makefile`, and CI workflows SHALL build with `-tags stdjson` without requiring `goolm`.

#### Scenario: Building without libolm headers
- **WHEN** running `go build -tags stdjson ./...`
- **THEN** compilation succeeds without `olm/olm.h`
