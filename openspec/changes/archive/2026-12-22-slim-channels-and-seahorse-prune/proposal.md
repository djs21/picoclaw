## Why

This fork focuses on a lightweight, context-window-optimized runtime rather than shipping every upstream channel and unused context manager. Removing unused channels and `pkg/seahorse` eliminated `goolm`, `mautrix`, `whatsmeow`, `libsignal`, and core SQLite from the `picoclaw` binary, cutting binary size significantly (`35.7 MB -> 24.4 MB`). Shipped in `v0.6.3` (`0fbf4c03`).

## What Changes

- Removed `pkg/seahorse` context manager and aligned `cmd/membench` to `legacy` (`f5cc3453`).
- Removed China/regional channels (`feishu`, `dingtalk`, `wecom`, `weixin`, `qq`, `onebot`, `vk`) (`ef00b432`).
- Removed unused global/IoT/heavy channels (`matrix`, `whatsapp_native`, `mqtt`, `maixcam`, `line`, `slack`, `slack_webhook`, `irc`, `deltachat`, `teams_webhook`), retaining only `telegram`, `discord`, `whatsapp` (bridge), and `pico` (`44653fca`).
- Tidied `go.mod` and removed obsolete `goolm` build tag from `Makefile`, `web/Makefile`, and `.github/workflows/pr.yml` (`06c0ddf0`).
- Updated `README.md`, `config/config.example.json`, and 12 DOX `AGENTS.md` files to `-tags stdjson` (`99b34003`).

## Capabilities

### New Capabilities

- `lean-channel-footprint`: four active channels (`telegram`, `discord`, `whatsapp` bridge, `pico`), `-tags stdjson` build contract without `goolm`, and removal of `pkg/seahorse`.

## Impact

- **Binary**: `-tags stdjson` only; `modernc.org/sqlite` removed from `cmd/picoclaw`.
- **Release**: shipped as `v0.6.3` (`0fbf4c03`, epic `picoclaw-ydm`).
