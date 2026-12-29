# Project Instructions

## Purpose
Chat channel implementations: base interfaces, manager, registry, and the 4 active
per-channel packages (`telegram`, `discord`, `whatsapp` bridge, `pico`). Removed
channels remain restorable from git history.

## Ownership
Parent: `pkg/AGENTS.md`.

## Local Contracts
- Channel packages implement interfaces in `pkg/channels/interfaces.go` /
  `pkg/channels/base.go`.
- Registered via `pkg/channels/registry.go` and `pkg/channels/manager.go`.
- Channel docs live under `docs/channels/`.
- Telegram `handleMessages` evaluates bot mention and `ShouldRespondInGroup` rules
  before downloading message or quoted-reply attachments in non-private chats.
- Optional `ApprovalCapable` interface (`pkg/channels/interfaces.go`) is implemented on
  `TelegramChannel` (`pkg/channels/telegram/approval.go`) with redacted inline
  **Approve / Deny** callback buttons (`exec_ok:<id>` / `exec_no:<id>`).
- Telegram navigation inline keyboards (`pkg/channels/telegram/nav.go`) use the disjoint
  `nav:` prefix (`nav:menu`, `nav:skills:<page>`, `nav:models:<page>`, page size `8`).

## Work Guidance

## Verification
`go test -tags stdjson ./pkg/channels/...`

## Child DOX Index
(none)
