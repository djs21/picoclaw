# telegram-processing-reaction Specification

## Purpose

Provide immediate processing feedback on Telegram using a message reaction while preserving push notifications for the final reply message.

## Requirements

### Requirement: Telegram `ReactionCapable` implementation
`TelegramChannel` SHALL implement `channels.ReactionCapable` with default processing reaction `👀`.

#### Scenario: Reaction requested on uninitialized bot
- **WHEN** `ReactToMessage` is called before the Telegram bot client is initialized
- **THEN** it returns an error cleanly without panicking
