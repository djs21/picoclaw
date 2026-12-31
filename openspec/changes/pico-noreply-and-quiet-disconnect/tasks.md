## 0. Tracker and workflow mapping

Every group below maps 1:1 to one `sbeads` task under epic `picoclaw-x73` and equals one atomic commit.

Epic: `picoclaw-x73` — Pico `no_reply` mode and quiet disconnected-session logging (`openspec pico-noreply-and-quiet-disconnect`).

| Group | Bead | Scope | Depends on |
|---|---|---|---|
| 1 | `picoclaw-x73.1` | `ErrNoActiveConnections` sentinel + quiet/throttled disconnect logging | — |
| 2 | `picoclaw-x73.2` | Pico `no_reply` payload flag + inbound/turn suppression in `BaseChannel` & `AgentLoop` | — |
| 3 | `picoclaw-x73.3` | Docs, DOX update, and full verification | `picoclaw-x73.1`, `picoclaw-x73.2` |

## 1. Quiet disconnected-session logging (`picoclaw-x73.1`)

- [x] 1.1 Write failing unit tests in `pkg/channels/errors_test.go`, `pkg/channels/pico/pico_test.go`, and `pkg/channels/manager_test.go` verifying `errors.Is(err, channels.ErrNoActiveConnections)` alongside `channels.ErrSendFailed`, throttled warning / debug-level logging on repeated `ErrNoActiveConnections`, and `SeverityDebug` on `publishOutboundFailed`.
- [x] 1.2 Add `ErrNoActiveConnections` in `pkg/channels/errors.go` and wrap both `ErrNoActiveConnections` and `ErrSendFailed` in `PicoChannel.broadcastToSession` (`pkg/channels/pico/pico.go`).
- [x] 1.3 Update `Manager.sendWithRetry`, `Manager.sendMediaWithRetry` (`pkg/channels/manager.go`), and `Manager.publishOutboundFailed` (`pkg/channels/events.go`) to skip retries and emit at most one throttled warning per `channel:chat_id` cooldown window with debug-level per-frame logs.
- [x] 1.4 Verify: `go test -tags stdjson ./pkg/channels/...`.
- Suggested commit: `fix(channels): quiet and throttle logging for disconnected pico sessions`

## 2. Pico `no_reply` fire-and-forget mode (`picoclaw-x73.2`)

- [x] 2.1 Write failing unit tests in `pkg/channels/pico/pico_test.go`, `pkg/channels/base_test.go` (or `manager_test.go`), and `pkg/agent/agent_test.go` verifying `payload.no_reply: true` propagates `InboundContext.Raw["no_reply"] == "true"`, skips inbound typing/placeholder/reaction, suppresses origin `thought`/`tool_calls`/streaming/final/error replies, and still delivers external `message` tool calls.
- [x] 2.2 Add `PayloadKeyNoReply = "no_reply"` in `pkg/channels/pico/protocol.go`, parse it in `PicoChannel.handleMessageSend` (`pkg/channels/pico/pico.go`), and skip typing/reaction/placeholder in `BaseChannel.HandleMessageWithContext` (`pkg/channels/base.go`) when `no_reply` is `"true"`.
- [x] 2.3 Add `NoReply` handling in `pkg/agent/agent.go`, `pkg/agent/agent_message.go`, `pkg/agent/pipeline_llm.go`, `pkg/agent/agent_outbound.go`, `pkg/agent/agent_steering.go`, and `pkg/agent/agent_stop.go` to disable `AllowInterimPicoPublish`, `SuppressToolFeedback`, streaming, and origin replies/errors while logging turn errors locally.
- [x] 2.4 Verify: `go test -tags stdjson ./pkg/channels/pico/... ./pkg/agent/...`.
- Suggested commit: `feat(pico): add no_reply fire-and-forget mode for message.send`

## 3. Docs, DOX update, and full verification (`picoclaw-x73.3`)

- [x] 3.1 Document `no_reply` in `docs/operations/debug.md` (or Pico protocol docs) and document `<chatID>/<threadID>` `message` tool targeting in `workspace/skills/picoclaw-agent/DOC.md` (English-only, generic).
- [x] 3.2 Update DOX contracts in `pkg/channels/AGENTS.md` and `pkg/agent/AGENTS.md` (plus root `AGENTS.md` if fork surface summary changes).
- [x] 3.3 Run `go build -tags stdjson ./...`, `go test -tags stdjson $(go list ./... | grep -v "github.com/sipeed/picoclaw/web/")`, `go test -tags stdjson $(go list ./... | grep "picoclaw/web/")`, and `openspec validate pico-noreply-and-quiet-disconnect`.
- [ ] 3.4 External follow-up notes (outside this repo, not part of `picoclaw` commit): update `caltree` (`internal/poke/poke.go`), `picoclaw-poke` (`--no-wait`), and clean up the inaccurate `0 byte` note in live `~/.picoclaw/workspace/skills/picoclaw-agent/DOC.md`.
- Suggested commit: `docs: document pico no_reply mode and update channel/agent DOX contracts`
