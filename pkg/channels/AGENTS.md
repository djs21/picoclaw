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
- Disconnected session logging (`pkg/channels/errors.go`, `pkg/channels/manager.go`,
  `pkg/channels/events.go`, `pkg/channels/pico/pico.go`): `PicoChannel.broadcastToSession`
  wraps both `ErrNoActiveConnections` and `ErrSendFailed` when zero active WebSocket
  connections exist for a session; `Manager.sendWithRetry` and `sendMediaWithRetry` skip
  retries, emit at most one throttled `WarnCF` per `channel:chat_id` cooldown window (`60s`),
  log subsequent dropped frames at `DebugCF`, and publish `KindChannelMessageOutboundFailed`
  at `SeverityDebug` (`retries: 0`).
- Synchronous `Manager.SendMessage` returns the send failure, stops at the first
  failed text chunk, stops retries when a channel reports `PartialDelivery()` (e.g.
  `TelegramChannel.Send` internal sub-chunking after an earlier sub-chunk succeeded),
  and reports partial delivery if earlier chunks succeeded. Background dispatch keeps
  its existing retry and event behavior.
- Pico fire-and-forget `no_reply` (`pkg/channels/pico/protocol.go`,
  `pkg/channels/pico/pico.go`, `pkg/channels/base.go`): optional `payload.no_reply: true`
  on inbound `message.send`/`media.send` propagates `InboundContext.Raw["no_reply"] == "true"`,
  and `BaseChannel.HandleMessageWithContext` skips inbound typing, reaction, and placeholder
  hooks when `isNoReplyInbound` is true.

## Work Guidance

## Verification
`go test -tags stdjson ./pkg/channels/...`

## Child DOX Index
(none)
