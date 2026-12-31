## ADDED Requirements

### Requirement: Typed error for disconnected Pico sessions
`PicoChannel.broadcastToSession` SHALL return an error wrapping both `channels.ErrNoActiveConnections` and `channels.ErrSendFailed` when no active WebSocket connections exist for the target session.

#### Scenario: Broadcast to a session with zero active WebSocket connections
- **WHEN** `PicoChannel.Send` or `PicoChannel.SendMedia` attempts to broadcast to `pico:<session>` while zero connections are registered for `<session>`
- **THEN** the returned error satisfies both `errors.Is(err, channels.ErrNoActiveConnections)` and `errors.Is(err, channels.ErrSendFailed)`

### Requirement: Quiet and throttled logging in `channels.Manager` for `ErrNoActiveConnections`
`channels.Manager.sendWithRetry`, `sendMediaWithRetry`, and `publishOutboundFailed` SHALL treat `ErrNoActiveConnections` as a non-retryable expected disconnect and SHALL NOT emit repeated `ERROR Send failed` log lines for every dropped outbound message.

#### Scenario: Multi-frame turn after client WebSocket disconnects
- **WHEN** a `pico` client without `no_reply` disconnects mid-turn and `AgentLoop` publishes 10+ outbound frames (thoughts, `tool_calls`, final response) to `pico:<session>`
- **THEN** `channels.Manager` performs zero retries per frame
- **AND** `channels.Manager` emits at most one throttled warning per session cooldown window and logs subsequent dropped frames at debug level (no `ERROR Send failed` flood)
- **AND** `publishOutboundFailed` records the runtime event at `SeverityDebug` rather than `SeverityError`
