## Context

`picoclaw` serves the native Pico Protocol WebSocket endpoint at `/pico/ws` via `pkg/channels/pico`. Automated callers such as `caltree` (`internal/poke/poke.go`) and `picoclaw-poke --no-wait` open a short-lived WebSocket connection to `/pico/ws?session_id=<id>`, send `message.send` + `ping`, wait for `pong`, and immediately close the socket. Meanwhile, the agent turn runs asynchronously for seconds or minutes and typically delivers its real output to another channel (for example, `telegram:-1003922397577/133`) via the `message` tool.

Currently:
1. `PicoChannel.handleMessageSend` (`pkg/channels/pico/pico.go`) and `BaseChannel.HandleMessageWithContext` (`pkg/channels/base.go`) unconditionally start typing indicators and send placeholders, and `AgentLoop.processMessage` (`pkg/agent/agent_message.go`) unconditionally sets `AllowInterimPicoPublish: true`.
2. `pipeline_llm.go` publishes `thought` and `tool_calls` interim frames to `pico:<session>` regardless of `AllowInterimPicoPublish`, and `processMessageSync` / `runTurnWithSteering` (`pkg/agent/agent_steering.go`) publish final replies and errors back to `pico:<session>`.
3. Because the caller already closed the WebSocket, `PicoChannel.broadcastToSession` returns `no active connections for session <id>: send failed` (`channels.ErrSendFailed`), and `channels.Manager.sendWithRetry` (`pkg/channels/manager.go`) logs `ERROR Send failed` on every single outbound frame—generating 100+ error lines in `gateway.log` per turn.
4. Even without an explicit `no_reply` flag (legacy clients or closed WebUI browser tabs), absent session WebSocket listeners are treated identically to fatal 4xx delivery failures in `sendWithRetry` and `publishOutboundFailed`.

## Goals / Non-Goals

**Goals:**
- Provide an explicit opt-in `no_reply: true` boolean field on Pico `message.send` and `media.send` payloads that suppresses all origin-session feedback (typing, placeholder, streaming, interim reasoning/tool-calls, and final/error origin replies) without blocking external `message` tool calls.
- Introduce `channels.ErrNoActiveConnections` (paired with `channels.ErrSendFailed`) and downgrade/throttle `Manager` logging when a `pico` session has zero active connections, eliminating log floods even for clients that do not yet send `no_reply`.
- Keep changes backward-compatible, pure Go (`-tags stdjson`), and zero new dependencies.
- Align repo documentation (`docs/` and `workspace/skills/picoclaw-agent/DOC.md`) with the new flag and direct `message` tool thread targeting.

**Non-Goals:**
- Modifying the external `caltree` repository or live `~/.picoclaw/` runtime files inside `picoclaw` commits (those are tracked as external follow-ups).
- Changing `SeverityWarn` on `agent.tool.exec_end` when a tool actually fails—those remain real tool execution diagnostics.
- Buffering or replaying missed `pico` outbound frames for reconnecting clients.

## Decisions

### 1. Propagate `no_reply` via `InboundContext.Raw["no_reply"]` and `processOptions.NoReply`
- **Choice**: Parse `no_reply` (`bool`) from `PicoMessage.Payload` in `PicoChannel.handleMessageSend`, store `"no_reply": "true"` in `InboundContext.Raw`, and map it to `processOptions.NoReply` (`AllowInterimPicoPublish: false`, `SuppressToolFeedback: true`) in `AgentLoop.processMessage`.
- **Rationale**: `InboundContext.Raw` is already propagated across `BaseChannel.HandleMessageWithContext`, `NormalizeInboundMessage`, `cloneInboundContext`, `processMessageSync`, and `runTurnWithSteering` without altering `bus.InboundContext` wire structs or breaking existing channel adapters.
- **Alternative considered**: Adding a dedicated `NoReply bool` field directly to `bus.InboundContext` and `bus.OutboundMessage`. Rejected because it requires wider struct churn across unrelated channel packages while `Raw` already carries Pico-specific metadata (`session_id`, `conn_id`).

### 2. Gate `BaseChannel` inbound side effects and `pipeline_llm.go` interim publishing
- **Choice**:
  - Check `inboundCtx.Raw["no_reply"] == "true"` in `BaseChannel.HandleMessageWithContext` (`pkg/channels/base.go`) before triggering `StartTyping`, `ReactToMessage`, and `SendPlaceholder`.
  - Gate both `shouldPublishPicoToolCallInterim` and the `publishPicoReasoning` / `FinalizeReasoning` branches in `pkg/agent/pipeline_llm.go` on `ts.opts.AllowInterimPicoPublish`.
  - Skip origin-session `PublishResponseIfNeeded` / `maybePublishError` in `processMessageSync`, `runTurnWithSteering`, and `tryHandleStopCommand` when `inboundNoReply` is true, logging turn completion/errors locally at `DebugCF` / `WarnCF`.
- **Rationale**: Suppressing only at `PublishResponseIfNeeded` is insufficient because `BaseChannel` starts typing/placeholders on inbound and `pipeline_llm.go` currently ignores `AllowInterimPicoPublish` for non-tool-call reasoning.
- **Alternative considered**: Dropping `pico` outbound messages inside `PicoChannel.Send` when `msg` carries `no_reply`. Rejected because `AgentLoop` would still waste work formatting/streaming and `BaseChannel` would still invoke typing/placeholder hooks.

### 3. Introduce `channels.ErrNoActiveConnections` wrapping `channels.ErrSendFailed`
- **Choice**: Define `ErrNoActiveConnections = errors.New("no active connections")` in `pkg/channels/errors.go`. In `PicoChannel.broadcastToSession`, return `fmt.Errorf("no active connections for session %s: %w (%w)", sessionID, channels.ErrNoActiveConnections, channels.ErrSendFailed)`.
- **Rationale**: Multi-wrapping preserves `errors.Is(err, channels.ErrSendFailed)` for all existing callers and unit tests (`pkg/channels/pico/pico_test.go`), while letting `channels.Manager.sendWithRetry`, `sendMediaWithRetry`, and `publishOutboundFailed` identify absent WebSocket listeners precisely.
- **Alternative considered**: Replacing `ErrSendFailed` with `ErrNoActiveConnections`. Rejected because existing `pico_test.go` assertions and any external checks for `ErrSendFailed` would break.

### 4. Quiet & throttled logging in `channels.Manager`
- **Choice**: When `errors.Is(lastErr, ErrNoActiveConnections)`, `sendWithRetry` and `sendMediaWithRetry` skip retries (already true via `ErrSendFailed`) and log at `DebugCF` (emitting at most one rate-limited `WarnCF` per `channel:chat_id` cooldown window, e.g., 60s), and `publishOutboundFailed` (`pkg/channels/events.go`) emits `SeverityDebug` instead of `SeverityError`.
- **Rationale**: Disconnected WebSocket tabs or legacy fire-and-forget clients stop flooding `gateway.log` with 100+ `ERROR` entries per turn while retaining visibility on the first occurrence and in debug logs.
- **Alternative considered**: Completely silencing all `ErrNoActiveConnections` logs. Rejected because a single rate-limited `WarnCF` (or `DebugCF` per frame) preserves diagnosability when a user genuinely loses WebSocket connectivity.

## Risks / Trade-offs

- **Risk**: A caller accidentally sets `no_reply: true` and wonders why no reply appeared in Pico WebUI. → **Mitigation**: Default remains `false`; `no_reply` is strictly opt-in in `message.send` / `media.send` payload and documented in Pico Protocol docs.
- **Risk**: If a `no_reply` turn hits an LLM or tool error and never calls the `message` tool, the user sees nothing on Pico. → **Mitigation**: Log turn errors via `logger.WarnCF("agent", ...)` in `processMessageSync` / `runTurnWithSteering` when `no_reply` suppresses origin error replies so failures remain visible in server logs.
- **Risk**: Throttled `WarnCF` state (`sync.Map` of `channel:chat_id` -> last warned timestamp) could grow over many ephemeral sessions. → **Mitigation**: Cap or sweep entries periodically (e.g., alongside `runTTLJanitor`) or keep it bounded.
