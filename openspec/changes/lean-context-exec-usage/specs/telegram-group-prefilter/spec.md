# telegram-group-prefilter Specification

## Purpose

Avoid downloading Telegram media and quoted-reply attachments for group messages that will be dropped by group trigger filtering.

## ADDED Requirements

### Requirement: Group trigger filtering precedes attachment downloads
In non-private Telegram chats, `handleMessages` SHALL evaluate bot mention and `ShouldRespondInGroup` rules before calling attachment download helpers or fetching quoted-reply media.

#### Scenario: Ignored group message with photo or document
- **WHEN** a user sends a photo or document with a caption in a group chat that does not mention or trigger the bot
- **THEN** `handleMessages` returns without invoking `downloadPhoto`, `downloadFile`, or `quotedTelegramMediaRefs`

#### Scenario: Triggered group message downloads media normally
- **WHEN** a user sends a photo or document in a group chat that mentions the bot or satisfies `ShouldRespondInGroup`
- **THEN** attachments and quoted media are downloaded and forwarded to the agent unchanged

#### Scenario: Private chat behavior unchanged
- **WHEN** a user sends a message with attachments in a private chat
- **THEN** group trigger filtering is bypassed and media handling behaves identically to before
