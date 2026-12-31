## ADDED Requirements

### Requirement: Opt-in `no_reply` flag on Pico inbound messages
The Pico Protocol channel SHALL accept an optional boolean `no_reply` field on inbound `message.send` and `media.send` payloads and propagate it in `InboundContext.Raw["no_reply"]` as `"true"` when enabled.

#### Scenario: Inbound `message.send` with `no_reply: true`
- **WHEN** a client sends a `message.send` frame with `payload.no_reply: true` to `/pico/ws`
- **THEN** `PicoChannel` publishes an `InboundMessage` with `Context.Raw["no_reply"] == "true"`

#### Scenario: Inbound `message.send` omitting `no_reply`
- **WHEN** a client sends a `message.send` frame without `payload.no_reply` (or with `false`)
- **THEN** `PicoChannel` preserves default interactive reply behavior and does not set `no_reply` to `"true"`

### Requirement: Suppress inbound indicators and origin-session replies in `no_reply` mode
When an inbound message carries `no_reply: true`, the channel layer and `AgentLoop` SHALL suppress typing indicators, placeholders, streaming output, interim reasoning (`thought`) and `tool_calls` frames, and final or error replies to the origin chat, while still executing tools (including outbound `message` tool calls to other channels/chats).

#### Scenario: Fire-and-forget poke sends notification to Telegram without Pico origin traffic
- **WHEN** an agent turn runs for a `pico` inbound message with `no_reply: true` and calls the `message` tool targeting `telegram:-1003922397577/133`
- **THEN** no `typing.start`, placeholder, `thought`, `tool_calls`, streaming update, or final `message.create` frame is sent to `pico:<session>`
- **AND** the `message` tool delivery to `telegram:-1003922397577/133` executes normally

#### Scenario: Fire-and-forget turn fails with an error
- **WHEN** an agent turn with `no_reply: true` terminates with an error
- **THEN** `AgentLoop` logs the error locally and does NOT publish an error reply to the origin `pico:<session>`
