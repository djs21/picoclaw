## Why

Editing a placeholder "thinking" message in Telegram prevented push notifications for the real reply. Adding an emoji processing reaction (`👀`) via `ReactionCapable` provides immediate visual acknowledgment while sending the final answer as a brand-new message that triggers normal push notifications. Shipped in `v0.6.5` (`275f9cf3`).

## What Changes

- Implemented `ReactionCapable` on `TelegramChannel` using default processing reaction `👀` (`477bf0cb`).
- Added unit tests in `pkg/channels/telegram/reaction_test.go`.

## Capabilities

### New Capabilities

- `telegram-processing-reaction`: acknowledge incoming Telegram messages with `👀` reaction via `ReactionCapable` without replacing a placeholder message.

## Impact

- **Code**: `pkg/channels/telegram/telegram.go`, `pkg/channels/telegram/reaction_test.go`.
- **Release**: shipped as `v0.6.5` (`275f9cf3`).
