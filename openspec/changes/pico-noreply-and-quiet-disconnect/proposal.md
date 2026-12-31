## Why

Live inspection of `gateway.log` in `picoclaw v0.9.3` with fire-and-forget Pico WebSocket clients (`caltree` proactive reminders/digests and `picoclaw-poke --no-wait`) surfaced 109 `ERROR Send failed` lines (`no active connections for session caltree: send failed`) during a single 5-minute agent turn. Once the caller receives its `ping`/`pong` acknowledgement and closes the WebSocket, `PicoChannel` and `AgentLoop` still emit typing/placeholder frames, interim reasoning (`thought`), `tool_calls` summaries, streaming updates, and final/error replies back to `pico:<session>`, causing `channels.Manager.sendWithRetry` to log an error for every single outbound frame.

Additionally, disconnected `pico` sessions without an opt-in `no_reply` flag (e.g. closed WebUI tabs or older clients) produce repeated `ERROR Send failed` log spam across an entire multi-step turn, and stale agent instructions in workspace docs can trigger repeated `exec` safety-guard / `Tool execution failed` loops instead of direct `message` tool delivery.

## What Changes

- **Pico Protocol `no_reply` (fire-and-forget) mode**: Add an optional boolean `no_reply` field on inbound `message.send` and `media.send` payloads in `pkg/channels/pico/`. When `no_reply` is `true`, suppress inbound typing/placeholder indicators and propagate a turn-level `NoReply` flag through `InboundContext.Raw` and `processOptions` so `AgentLoop` suppresses all outbound traffic to the origin `pico:<session>` (interim reasoning, `tool_calls`, streaming, final response, and error replies) while preserving outbound `message` tool deliveries to other targets (such as Telegram topics).
- **Quiet disconnected-session handling (`ErrNoActiveConnections`)**: Introduce `channels.ErrNoActiveConnections` (paired with `channels.ErrSendFailed` so existing callers checking `errors.Is(err, channels.ErrSendFailed)` remain compatible) for `PicoChannel.broadcastToSession` when zero WebSocket connections exist for a session. Update `channels.Manager.sendWithRetry` and `sendMediaWithRetry` to downgrade `ErrNoActiveConnections` from repeated `ERROR Send failed` logs to debug-level / throttled logging without retries.
- **Docs & workspace guidance alignment**: Document the `no_reply` Pico Protocol payload option and `<chatID>/<threadID>` `message` tool target usage in `docs/` and `workspace/skills/picoclaw-agent/DOC.md` (keeping repo docs generic and English-only, with out-of-repo follow-up notes for `caltree`, `picoclaw-poke`, and live `~/.picoclaw/workspace/skills/picoclaw-agent/DOC.md`).

## Capabilities

### New Capabilities

- `pico-noreply-mode`: Opt-in `no_reply` flag on Pico WebSocket `message.send`/`media.send` that suppresses origin typing, placeholder, streaming, interim reasoning/tool-call frames, and final/error replies while keeping external `message` tool calls active.
- `pico-disconnected-session-logging`: Typed `ErrNoActiveConnections` classification for absent Pico session WebSocket listeners and quiet, non-spammy handling in `channels.Manager`.

### Modified Capabilities

(none)

## Impact

- **Code**: `pkg/channels/errors.go`, `pkg/channels/base.go`, `pkg/channels/manager.go`, `pkg/channels/pico/protocol.go`, `pkg/channels/pico/pico.go`, `pkg/agent/agent.go`, `pkg/agent/agent_message.go`, `pkg/agent/agent_outbound.go`, `pkg/agent/agent_steering.go`, `pkg/agent/agent_stop.go`, `pkg/agent/pipeline_llm.go`, `pkg/agent/pipeline_finalize.go`.
- **Docs/DOX**: `docs/operations/debug.md` (or Pico channel docs), `workspace/skills/picoclaw-agent/DOC.md`, `pkg/channels/AGENTS.md`, `pkg/agent/AGENTS.md`.
- **Verification**: `go build -tags stdjson ./...`, `go test -tags stdjson ./pkg/channels/... ./pkg/agent/...`.
- **External follow-ups (out-of-repo)**: Updating `caltree` (`internal/poke/poke.go`), `picoclaw-poke` (`--no-wait`), and the live `~/.picoclaw/workspace/skills/picoclaw-agent/DOC.md` note are tracked as external follow-ups rather than `picoclaw` repo commits.
