<div align="center">
<img src="assets/logo.webp" alt="PicoClaw" width="512">

<h1>PicoClaw: Ultra-Efficient AI Assistant in Go</h1>

<h3>$10 Hardware · 10MB RAM · ms Boot · Let's Go, PicoClaw!</h3>
  <p>
    <img src="https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat&logo=go&logoColor=white" alt="Go">
    <img src="https://img.shields.io/badge/Arch-x86__64%2C%20ARM64%2C%20MIPS%2C%20RISC--V%2C%20LoongArch-blue" alt="Hardware">
    <img src="https://img.shields.io/badge/license-MIT-green" alt="License">
    <br>
    <a href="https://picoclaw.io"><img src="https://img.shields.io/badge/Website-picoclaw.io-blue?style=flat&logo=google-chrome&logoColor=white" alt="Website"></a>
    <a href="https://docs.picoclaw.io/"><img src="https://img.shields.io/badge/Docs-Official-007acc?style=flat&logo=read-the-docs&logoColor=white" alt="Docs"></a>
    <a href="https://deepwiki.com/sipeed/picoclaw"><img src="https://img.shields.io/badge/Wiki-DeepWiki-FFA500?style=flat&logo=wikipedia&logoColor=white" alt="Wiki"></a>
    <br>
    <a href="https://x.com/SipeedIO"><img src="https://img.shields.io/badge/X_(Twitter)-SipeedIO-black?style=flat&logo=x&logoColor=white" alt="Twitter"></a>
    <a href="./assets/wechat.png"><img src="https://img.shields.io/badge/WeChat-Group-41d56b?style=flat&logo=wechat&logoColor=white"></a>
    <a href="https://discord.gg/V4sAZ9XWpN"><img src="https://img.shields.io/badge/Discord-Community-4c60eb?style=flat&logo=discord&logoColor=white" alt="Discord"></a>
  </p>

</div>

---

> **PicoClaw** is an independent open-source project initiated by [Sipeed](https://sipeed.com), written entirely in **Go** from scratch — not a fork of OpenClaw, NanoBot, or any other project.

**PicoClaw** is an ultra-lightweight personal AI assistant inspired by [NanoBot](https://github.com/HKUDS/nanobot). It was rebuilt from the ground up in **Go** through a "self-bootstrapping" process — the AI Agent itself drove the architecture migration and code optimization.

**Runs on $10 hardware with <10MB RAM** — that's 99% less memory than OpenClaw and 98% cheaper than a Mac mini!

> [!NOTE]
> **Downstream fork:** This repository is a heavily customized downstream fork of
> [Sipeed PicoClaw](https://github.com/sipeed/picoclaw). It keeps the upstream core and adds
> fork-specific features such as curated workspace memory and the opt-in session notebook
> context manager. Fork releases use their own version line, currently **v0.9.7**. Upstream
> website, download, and documentation links below refer to upstream PicoClaw; use this
> README and the local `docs/` tree for this fork's behavior.

<table align="center">
<tr align="center">
<td align="center" valign="top">
<p align="center">
<img src="assets/picoclaw_mem.gif" width="360" height="240">
</p>
</td>
<td align="center" valign="top">
<p align="center">
<img src="assets/licheervnano.png" width="400" height="240">
</p>
</td>
</tr>
</table>

> [!CAUTION]
> **Security Notice**
>
> * **NO CRYPTO:** PicoClaw has **not** issued any official tokens or cryptocurrency. All claims on `pump.fun` or other trading platforms are **scams**.
> * **OFFICIAL DOMAIN:** The **ONLY** official website is **[picoclaw.io](https://picoclaw.io)**, and company website is **[sipeed.com](https://sipeed.com)**
> * **BEWARE:** Many `.ai/.org/.com/.net/...` domains have been registered by third parties. Do not trust them.
> * **NOTE:** PicoClaw is in early rapid development. There may be unresolved security issues. Do not deploy to production before v1.0.
> * **NOTE:** PicoClaw has recently merged many PRs. Recent builds may use 10-20MB RAM. Resource optimization is planned after feature stabilization.

## 📢 News

2027-01-02 🚀 **v0.9.7 Released!** Builtin tool reliability, status accuracy, and secret-path hardening: reported non-200 HTTP errors and extracted clean `uddg` URLs in DuckDuckGo `web_search`; preserved UTF-8 rune boundaries when truncating `web_fetch` previews, `grep_search` lines, and `read_file` line-mode outputs; distinguished incomplete `grep_search` scans and resolved explicit workspace symlinks safely; propagated synchronous `message` delivery failures (`ErrMessageQueued`, `PartialDelivery` including Telegram HTML sub-chunk splits, and multi-agent reply suppression tracking); separated `cron` execution outcomes from outbound notification status (`lastNotificationStatus` / `lastNotificationError`) with `canAccessJob` enforcement on `action: "run"` and redacted command failure reasons; enforced `IsSecretPath` across `read_file`, `list_dir`, `edit_file`, `load_image`, `grep_search`, and `message` media regardless of `restrict_to_workspace` or `allow_read_paths`; and guarded `exec` `send-keys` modifier bounds.

2027-01-01 🚀 **v0.9.6 Released!** Bounded per-call foreground `exec` timeouts: added `tools.exec.max_timeout_seconds` (`PICOCLAW_TOOLS_EXEC_MAX_TIMEOUT_SECONDS`) to cap explicit per-call `timeout` overrides without changing the configured default, starting timeouts after interactive approval.

2026-12-31 🚀 **v0.9.5 Released!** Hardened `exec` AST safety, `bwrap` OS sandboxing, and loop-stop reporting: propagated `loopActionStop` explanations on `ToolControlBreak` with mid-batch `tool_call_id` placeholders and structured `deniedToolStopMessage` hints (typed `denialKind`, UTF-8 rune truncation, `deny patterns` guidance); added conservative quoted heredoc masking (`pkg/tools/shell_heredoc.go`, checking full pipelines, rejecting `CmdSubst` and unsafe `sed`/`sort`/`rg` flags), inline-eval `RiskUnknown` detection (`python`/`python3 -c` / `-uc` / heredoc, `node -e` / `--eval=` / `-p` / `--print=` / `-pe` / heredoc), unconditional `hardlineDenyPatterns` + `selfProtectionHardlinePatterns` (including `rm -rf /*`, `rm -r -f /`, `${HOME}/.picoclaw`), AST-first single-parse workspace path validation (including `CallExpr.Assigns`, `WordIter`, `TestClause`, `file://`, unmasked heredocs, and interpreter scripts), restored pipe-to-shell rules in `defaultDenyPatterns` plus AST `eval`/shell-sink enforcement in `guardCommand`, fixed Windows `maskedCmd` path expansion, and appended a conditional file-tools hint (`read_file`, `edit_file`, `grep_search`) to `ExecTool.Description()`. Replaced `--ro-bind / /` in `bwrap` with a minimal read-only system allowlist, `--bind <workspace> <workspace>`, `--setenv HOME <workspace>`, canonical symlink/`~/` resolution, `tools.exec.sandbox_ro_binds` / `sandbox_rw_binds` synced to `guardCommand` (secret paths remain blocked), a fail-closed startup canary probe (`ProbeBwrapSandbox`), and `background=true` `bwrap`/probe parity (non-PTY; `pty=true` fails closed under `bwrap`).

2026-12-31 🚀 **v0.9.4 Released!** Pico `no_reply` fire-and-forget mode and quiet disconnect handling: added `payload.no_reply` support on `/pico/ws` (`message.send` / `media.send`) to suppress typing indicators, placeholders, streaming, interim frames, and origin replies/errors while preserving external `message` tool calls, and added `channels.ErrNoActiveConnections` in `pkg/channels` to skip retries and downgrade disconnected Pico session drops to 60s-throttled warnings with debug logs/events.

2026-12-31 🚀 **v0.9.3 Released!** Structured logger secret redaction and web channel test cleanup: updated `pkg/logger` (`logMessage` and `appendFields`) to sanitize log messages, `error` values, and string fields via `pkg/redact.Text` (preventing Telegram bot token leaks in HTTP error URLs such as `api.telegram.org/bot<token>/...`), and migrated `web/backend/api/channels_test.go` tests from pruned `feishu`/`irc` channels to active `telegram`/`discord`/`whatsapp` channels.

2026-12-30 🚀 **v0.9.2 Released!** Reduced `guardCommand` false positives (`isNonLocalPathLiteral`): non-existent printf URL templates (e.g. `/tabs/%s/evaluate`), regex character classes (e.g. `/[0-9]*`), and non-redirect single-segment root literals (e.g. `/evaluate`) no longer trigger `path outside working dir`, while existing host paths, redirects, and `IsSecretPath` remain strictly blocked.

2026-12-30 🚀 **v0.9.1 Released!** Added OpenAI-compatible `prompt_tokens_details.cached_tokens` and `completion_tokens_details.reasoning_tokens` parsing in `protocoltypes.UsageInfo` and recorded them in `state/usage.jsonl` (`usageRecordFromInfo`, avoiding double-counting reasoning tokens).

2026-12-30 🚀 **v0.9.0 Released!** Defense-in-depth `exec` isolation, native `grep_search`, and `prast01` backports: added optional Linux `bwrap` OS sandbox (`tools.exec.sandbox: "bwrap"`, read-only root, read-write workspace, isolated `/tmp`, online network, masked secrets), hard-blocked known secret files (`IsSecretPath`: `config.json`, `.security.yml`, `~/.ssh`, `~/.gnupg`, `~/.aws`), added pure-Go `grep_search` builtin tool (`path:LINE: content`), wired workspace TTL cleanup (`PruneWorkspaceScratch`: `tmp/` 7d, `.artifacts/` 24h at agent startup), wired parallel read-only tool batch execution (`errgroup` in `pipeline_execute.go`), fixed `Always (TTL)` approval button naming wrapped executables (`cd X && sed` → `sed`), enforced AST risk checks in `"block"` mode, defaulted `tools.cron.allow_command` to `false`, and pruned 13 dead channel READMEs.

2026-12-28 🚀 **v0.8.1 Released!** Hardened deletion classification and upgraded Telegram exec approvals: raised non-recursive `rm`, `rmdir`, `unlink`, and `shred` to `RiskHighRisk` (`rm -rf` stays `RiskBlocked`), upgraded Telegram approval prompts to HTML monospace cards with risk badges and `./` workspace prefix shortening, and added optional in-memory TTL `Allow` grants for `RiskUnknown` only (`tools.exec.approval_always_scope`: `"command"`/`"session"`, `tools.exec.approval_always_ttl_minutes`: default `60`).

2026-12-23 🚀 **v0.8.0 Released!** AST-based `exec` safety & interactive approvals (ported from `afjcjsbx/picoclaw`): added pure-Go `mvdan.cc/sh/v3 v3.15.0` single-parse shell AST risk classifier with ANSI-C quote / backslash escape / `$IFS` normalization, `tools.exec.unknown_command_policy` (`"block"` default, `"ask"`, `"allow"`) and `approval_timeout_seconds`, Telegram inline **Approve / Deny** buttons (`ApprovalCapable`, sender-verified, redacted via `pkg/redact.Text`), and upgraded `toolLoopDetector` to a 16-call sliding window with denial tracking.

2026-12-23 🚀 **v0.7.2 Released!** Bugfix & observability: validated `guardCommand` paths against the workspace root (`t.workingDir`) instead of persistent `cwd` subdirectories, and logged a structured warning when a turn reaches `max_tool_iterations`.

2026-12-23 🚀 **v0.7.1 Released!** Lean context, `exec` UX, Telegram pre-filter, and usage observability: added model-aware inline tool-result budgets with `<workspace>/.artifacts/` spill and head+tail truncation (`tools.exec.max_output_chars`, `tools.read_file.max_lines`), foreground `exec` ANSI stripping, non-error `exitNote` hints (`grep`/`rg`/`diff`/`test`/`[` exit `1`), allowlisted child env, persistent Unix `cwd` via `pwd -P` marker, Telegram group trigger filtering *before* downloading attachments, and append-only `pkg/usage` ledger (`state/usage.jsonl`) with chat `/usage` (`/cost`) and `picoclaw usage --days` CLI.

2026-12-22 🚀 **v0.7.0.1 Released!** Bugfix: trimmed trailing shell punctuation (`;`, `,`, `)`, `]`, `}`, `|`, `&`, `<`, `>`) before workspace/safe-path validation in `ExecTool.guardCommand` so `2>/dev/null; ...` is no longer falsely rejected as `/dev/null;`.

2026-12-22 🚀 **v0.7.0 Released!** Runaway tool-loop prevention and clearer `exec` safety diagnostics: added pure-Go per-turn `toolLoopDetector` (warns at 3 identical calls, stops at 5; stops after 4 consecutive safety-guard blocks with an actionable message; resets on success), and updated `ExecTool.guardCommand` to resolve `cwdPath` symlinks and report the exact offending path plus workspace `cwd` hint.

2026-12-22 🚀 **v0.6.5 Released!** Added Telegram processing reaction (`👀`) via `ReactionCapable` (`ReactToMessage` + idempotent `undo`), pairing cleanly with `placeholder.enabled: false` and `typing.enabled: true` so replies arrive as fresh messages with full push notifications and no `"Thinking..."` clutter.

2026-12-22 🚀 **v0.6.4 Released!** Lean ports from `afjcjsbx/picoclaw` (binary **22.7 MB / 23.8 MB**, down `-33.4%` cumulatively from `v0.6.2`): replaced `lipgloss`/`termenv` in `cmd/picoclaw/internal/cliui` with plain output + ANSI 16-color escapes (dropping 12 Go modules, `-639 KB` binary), and added opt-in `agents.defaults.auxiliary.subagent` model override for child `SubTurn`s with graceful fallback to the base agent model.

2026-12-22 🚀 **v0.6.3 Released!** Major slim-down release (`~39.3k` LOC removed, binary **-31.5%** smaller from `35.7 MB` to `24.4 MB`): pruned `pkg/seahorse` (+ aligned `cmd/membench` to `legacy`), pruned 17 unused channels leaving 4 core channels (`telegram`, `discord`, `whatsapp` bridge, `pico`), removed `mautrix`, `goolm`, `whatsmeow`, `libsignal`, and SQLite from the core binary, simplified build tags to `-tags stdjson` across `Makefile`, CI, and DOX `AGENTS.md`, and trimmed `config/config.example.json`.

2026-12-21 🚀 **v0.6.2 Released!** Ports P0 security fixes and P1 reliability/context improvements from `afjcjsbx/picoclaw`: authoritative `tools.cron.allow_command` enforcement (removing the `command_confirm` bypass in `add`/`update` and refusing persisted command jobs in `ExecuteJob`), `exec` command guard enforcement on `write`/`send-keys` session input, centralized `pkg/redact` exact + heuristic secret masking wired into `config.LoadConfig` and 3rd-party logging, opt-in per-channel `inbound_rate_limit` and daily session/sender token budgets (`state/token_budget.json`), the `tool_describe` discovery bridge for deferred tools with accepted-property validation hints, and synced DOX/cron docs.

2026-12-17 🚀 **v0.6.1 Released!** Fork release with curated bounded workspace memory (`memory` tool with batch `add`/`patch`/`remove`/`restore`, screening, backups, and audit), the opt-in `context_manager: "notebook"` that combines deterministic VCC summaries with an append-only per-session observation notebook, observation-id lookup in `vcc_recall`, and synced OpenSpec/DOX documentation.

2026-05-11 🛒 **LicheeRV-Claw on AliExpress!** You can now purchase LicheeRV-Claw from [AliExpress](https://www.aliexpress.com/item/1005006519668532.html), making it easier to try PicoClaw on compact RISC-V hardware.

<p align="center">
  <a href="https://www.aliexpress.com/item/1005006519668532.html">
    <img src="assets/licheerv-claw.jpg" alt="LicheeRV-Claw on AliExpress" width="520">
  </a>
</p>

2026-05-28 🚀 **v0.2.9 Released!** MCP server management in Web UI, configurable Sogou-backed web search, tool feedback animation in channels, `pretty_print` and `disable_escape_html` defaults, and numerous bug fixes across providers and channels.

2026-05-14 🚀 **v0.2.8 Released!** MCP CLI commands (`show`, `add`, `list`, `remove`, `test`, `edit`), empty object instead of null for MCP tool parameters, and build fixes.

2026-05-07 🚀 **v0.2.7 Released!** Configurable Sogou-backed web search, channel tool feedback animation, linter fixes.

2026-04-23 🚀 **v0.2.6 Released!** Hooks with respond action and comprehensive documentation, isolation support, help banner fix.

2026-04-11 🚀 **v0.2.5 Released!** Zoneinfo from TZ/ZONEINFO env, Matrix CommonMark rendering alignment, `read_file` by lines.

2026-03-31 📱 **Android Support!** PicoClaw now runs on Android! Download the APK at [picoclaw.io](https://picoclaw.io/download)

2026-03-25 🚀 **v0.2.4 Released!** Agent architecture overhaul (SubTurn, Hooks, Steering, EventBus), WeChat/WeCom integration, security hardening (.security.yml, sensitive data filtering), new providers (AWS Bedrock, Azure, Xiaomi MiMo), and 35 bug fixes. PicoClaw has reached **26K Stars**!

2026-03-17 🚀 **v0.2.3 Released!** System tray UI (Windows & Linux), sub-agent status query (`spawn_status`), experimental Gateway hot-reload, Cron security gating, and 2 security fixes. PicoClaw has reached **25K Stars**!

2026-03-09 🎉 **v0.2.1 — Biggest update yet!** MCP protocol support, 4 new channels (Matrix/IRC/WeCom/Discord Proxy), 3 new providers (Kimi/Minimax/Avian), vision pipeline, JSONL memory store, model routing.

2026-02-28 📦 **v0.2.0** released with Docker Compose and Web UI Launcher support.

<details>
<summary>Earlier news...</summary>

2026-02-26 🎉 PicoClaw hits **20K Stars** in just 17 days! Channel auto-orchestration and capability interfaces are live.

2026-02-16 🎉 PicoClaw breaks 12K Stars in one week! Community maintainer roles and [Roadmap](ROADMAP.md) officially launched.

2026-02-13 🎉 PicoClaw breaks 5000 Stars in 4 days! Project roadmap and developer groups in progress.

2026-02-09 🎉 **PicoClaw Released!** Built in 1 day to bring AI Agents to $10 hardware with <10MB RAM. Let's Go, PicoClaw!

</details>

## ✨ Features

🪶 **Ultra-lightweight**: Core memory footprint <10MB — 99% smaller than OpenClaw.*

💰 **Minimal cost**: Efficient enough to run on $10 hardware — 98% cheaper than a Mac mini.

⚡️ **Lightning-fast boot**: 400x faster startup. Boots in <1s even on a 0.6GHz single-core processor.

🌍 **Truly portable**: Single binary across RISC-V, ARM, MIPS, and x86 architectures. One binary, runs everywhere!

🤖 **AI-bootstrapped**: Pure Go native implementation — 95% of core code was generated by an Agent and fine-tuned through human-in-the-loop review.

🔌 **MCP support**: Native [Model Context Protocol](https://modelcontextprotocol.io/) integration — connect any MCP server to extend Agent capabilities.

👁️ **Vision pipeline**: Send images and files directly to the Agent — automatic base64 encoding for multimodal LLMs.

🧠 **Smart routing**: Rule-based model routing — simple queries go to lightweight models, saving API costs.

🛡️ **Self-recovering tool calls**: Reasoning-style models sometimes print `call:...` pseudo-syntax as plain text instead of issuing a real tool call. PicoClaw detects that leak, re-prompts once with the structured-call requirement, and keeps the turn alive instead of stalling.

🧩 **Lazy tool loading**: Keep only core tools in context and discover the rest on demand via `load_tool` / `tool_search_tool_regex`. Enable with `tools.lazy_loading.enabled: true` and tune `core_tools` (default: `read_file`, `edit_file`, `exec`). See [Tools Configuration](docs/reference/tools_configuration.md#lazy-tool-loading).

🧠 **Curated workspace memory**: Long-term notes in `memory/MEMORY.md` and `USER.md` are bounded (`§`-delimited entries, defaults 2200/1375 runes) and edited through the built-in `memory` tool with batch `add`/`patch`/`remove`/`restore`, duplicate/budget/screening checks, backups, and an audit log. While enabled, `edit_file` is guarded on the managed memory paths. See [Curated Workspace Memory](docs/guides/configuration.md#curated-workspace-memory).

📓 **Session notebook context**: Opt-in `agents.defaults.context_manager: "notebook"` composes deterministic VCC compaction with an append-only per-session observation ledger (deterministic 12-hex ids, source `#N` refs, coverage catch-up, and graceful observer failure), leaving `legacy` and `vcc` unchanged. `vcc_recall` resolves notebook observation ids to their exact source entries. See [Session Notebook](docs/guides/configuration.md#session-notebook-context_manager-notebook).

_*Recent builds may use 10-20MB due to rapid PR merges. Resource optimization is planned. Boot speed comparison based on 0.8GHz single-core benchmarks (see table below)._

<div align="center">

|                                | OpenClaw      | NanoBot                  | **PicoClaw**                           |
| ------------------------------ | ------------- | ------------------------ | -------------------------------------- |
| **Language**                   | TypeScript    | Python                   | **Go**                                 |
| **RAM**                        | >1GB          | >100MB                   | **< 10MB***                            |
| **Boot time**</br>(0.8GHz core) | >500s         | >30s                     | **<1s**                                |
| **Cost**                       | Mac Mini $599 | Most Linux boards ~$50   | **Any Linux board**</br>**from $10**   |

<img src="assets/compare.jpg" alt="PicoClaw" width="512">

</div>

> **[Hardware Compatibility List](docs/guides/hardware-compatibility.md)** — See all tested boards, from $5 RISC-V to Raspberry Pi to Android phones. Your board not listed? Submit a PR!

<p align="center">
<img src="assets/hardware-banner.jpg" alt="PicoClaw Hardware Compatibility" width="100%">
</p>

## 🦾 Demonstration

### 🛠️ Standard Assistant Workflows

<table align="center">
<tr align="center">
<th><p align="center">Full-Stack Engineer Mode</p></th>
<th><p align="center">Logging & Planning</p></th>
<th><p align="center">Web Search & Learning</p></th>
</tr>
<tr>
<td align="center"><p align="center"><img src="assets/picoclaw_code.gif" width="240" height="180"></p></td>
<td align="center"><p align="center"><img src="assets/picoclaw_memory.gif" width="240" height="180"></p></td>
<td align="center"><p align="center"><img src="assets/picoclaw_search.gif" width="240" height="180"></p></td>
</tr>
<tr>
<td align="center">Develop · Deploy · Scale</td>
<td align="center">Schedule · Automate · Remember</td>
<td align="center">Discover · Insights · Trends</td>
</tr>
</table>

### 🐜 Innovative Low-Footprint Deployment

PicoClaw can be deployed on virtually any Linux device!

- $9.9 [LicheeRV-Nano](https://www.aliexpress.com/item/1005006519668532.html) E(Ethernet) or W(WiFi6) edition, for a minimal home assistant
- $30~50 [NanoKVM](https://www.aliexpress.com/item/1005007369816019.html), or $100 [NanoKVM-Pro](https://www.aliexpress.com/item/1005010048471263.html), for automated server operations
- $50 [MaixCAM](https://www.aliexpress.com/item/1005008053333693.html) or $100 [MaixCAM2](https://www.kickstarter.com/projects/zepan/maixcam2-build-your-next-gen-4k-ai-camera), for smart surveillance

<https://private-user-images.githubusercontent.com/83055338/547056448-e7b031ff-d6f5-4468-bcca-5726b6fecb5c.mp4>

🌟 More Deployment Cases Await!

## 📦 Install

> [!NOTE]
> The precompiled downloads, APK links, and `picoclaw.io` documentation below point to
> upstream PicoClaw and do not include this fork's curated memory or session notebook
> changes. Build from source to run this fork.

### Download from picoclaw.io (Recommended)

Visit **[picoclaw.io](https://picoclaw.io)** — the official website auto-detects your platform and provides one-click download. No need to manually pick an architecture.

### Download precompiled binary

Alternatively, download the binary for your platform from the [GitHub Releases](https://github.com/sipeed/picoclaw/releases) page.

### Build from source (for development)

Prerequisites:

- Go 1.25+
- Node.js 22+ and pnpm 10.33.0+ for Web UI / launcher builds

If your distro ships an older Go, no manual upgrade is needed: the Makefile
leaves `GOTOOLCHAIN` to the Go command, which downloads and uses the toolchain
required by `go.mod`. To build against a specific (for example the newest)
toolchain, run `make install GOTOOLCHAIN=go1.27.3`.

All `make` build and test targets pass `-tags stdjson`. If you invoke `go`
directly, pass the same tag. Active chat channels in this fork are `telegram`,
`discord`, `whatsapp` (bridge), and `pico`; removed channels and `seahorse`
remain restorable from git history.

```bash
git clone https://github.com/djs21/picoclaw.git

cd picoclaw
make deps

# Install frontend dependencies
(cd web/frontend && pnpm install --frozen-lockfile)

# Build the core binary for the current platform
make build

# Build the Web UI Launcher (required for WebUI mode)
make build-launcher

# Build core binaries for all Makefile-managed platforms
make build-all

# Build for Raspberry Pi Zero 2 W
# 32-bit: make build-linux-arm
# 64-bit: make build-linux-arm64
make build-pi-zero

# Build and install
make install
```

**Raspberry Pi Zero 2 W:** Use the binary that matches your OS: 32-bit Raspberry Pi OS -> `make build-linux-arm`; 64-bit -> `make build-linux-arm64`. Or run `make build-pi-zero` to build both.

## 🚀 Quick Start Guide

### 🌐 WebUI Launcher (Recommended for Desktop)

The WebUI Launcher provides a browser-based interface for configuration and chat. This is the easiest way to get started — no command-line knowledge required.

**Option 1: Double-click (Desktop)**

After downloading from [picoclaw.io](https://picoclaw.io), double-click `picoclaw-launcher` (or `picoclaw-launcher.exe` on Windows). Your browser will open automatically at `http://localhost:18800`.

**Option 2: Command line**

```bash
picoclaw-launcher
# Open http://localhost:18800 in your browser
```

> [!TIP]
> **Remote access / Docker / VM:** Add the `-public` flag to listen on all interfaces:
> ```bash
> picoclaw-launcher -public
> ```

<p align="center">
<img src="assets/launcher-webui.jpg" alt="WebUI Launcher" width="600">
</p>

**Getting started:**

Open the WebUI, then: **1)** Configure a Provider (add your LLM API key) -> **2)** Configure a Channel (e.g., Telegram) -> **3)** Start the Gateway -> **4)** Chat!

For detailed WebUI documentation, see [docs.picoclaw.io](https://docs.picoclaw.io).

<details>
<summary><b>Docker (alternative)</b></summary>

```bash
# 1. Clone this repo
git clone https://github.com/djs21/picoclaw.git
cd picoclaw

# 2. First run — auto-generates docker/data/config.json then exits
#    (only triggers when both config.json and workspace/ are missing)
docker compose -f docker/docker-compose.yml --profile launcher up
# The container prints "First-run setup complete." and stops.

# 3. Set your API keys
vim docker/data/config.json

# 4. Start
docker compose -f docker/docker-compose.yml --profile launcher up -d
# Open http://localhost:18800
```

> **Docker / VM users:** The Gateway listens on `127.0.0.1` by default. Set `PICOCLAW_GATEWAY_HOST=0.0.0.0` or use the `-public` flag to make it accessible from the host.

```bash
# Check logs
docker compose -f docker/docker-compose.yml logs -f

# Stop
docker compose -f docker/docker-compose.yml --profile launcher down

# Update
docker compose -f docker/docker-compose.yml pull
docker compose -f docker/docker-compose.yml --profile launcher up -d
```

</details>

<details>
<summary><b>macOS — First Launch Security Warning</b></summary>

macOS may block `picoclaw-launcher` on first launch because it is downloaded from the internet and not notarized through the Mac App Store.

**Step 1:** Double-click `picoclaw-launcher`. You will see a security warning:

<p align="center">
<img src="assets/macos-gatekeeper-warning.jpg" alt="macOS Gatekeeper warning" width="400">
</p>

> *"picoclaw-launcher" Not Opened — Apple could not verify "picoclaw-launcher" is free of malware that may harm your Mac or compromise your privacy.*

**Step 2:** Open **System Settings** → **Privacy & Security** → scroll down to the **Security** section → click **Open Anyway** → confirm by clicking **Open Anyway** in the dialog.

<p align="center">
<img src="assets/macos-gatekeeper-allow.jpg" alt="macOS Privacy & Security — Open Anyway" width="600">
</p>

After this one-time step, `picoclaw-launcher` will open normally on subsequent launches.

</details>

<a id="-run-on-old-android-phones"></a>
### 📱 Android

Give your decade-old phone a second life! Turn it into a smart AI Assistant with PicoClaw.

**Option 1: APK Install**

Preview:

<table>
  <tr>
    <td><img src="assets/fui_main_page.jpg" width="200"></td>
    <td><img src="assets/fui_web_page.jpg" width="200"></td>
    <td><img src="assets/fui_log_page.jpg" width="200"></td>
    <td><img src="assets/fui_setting_page.jpg" width="200"></td>
  </tr>
</table>

Download the APK from [picoclaw.io](https://picoclaw.io/download/) and install directly. No Termux required!

**Option 2: Termux**

For a full command-line setup checklist, see the [Android Termux Guide](docs/guides/android-termux.md).

<details>
<summary><b>Terminal Launcher (for resource-constrained environments)</b></summary>

1. Install [Termux](https://github.com/termux/termux-app) (download from [GitHub Releases](https://github.com/termux/termux-app/releases), or search in F-Droid / Google Play)
2. Run the following commands:

```bash
# Download the latest release
wget https://github.com/sipeed/picoclaw/releases/latest/download/picoclaw_Linux_arm64.tar.gz
tar xzf picoclaw_Linux_arm64.tar.gz
pkg install proot
termux-chroot ./picoclaw onboard   # chroot provides a standard Linux filesystem layout
```

Then follow the Terminal Launcher section below to complete configuration.

<img src="assets/termux.jpg" alt="PicoClaw on Termux" width="512">

For minimal environments where only the `picoclaw` core binary is available (no Launcher UI), you can configure everything via the command line and a JSON config file.

**1. Initialize**

```bash
picoclaw onboard
```

This creates `~/.picoclaw/config.json` and the workspace directory.

**2. Configure** (`~/.picoclaw/config.json`)

```json
{
  "agents": {
    "defaults": {
      "model_name": "gpt-5.4"
    }
  },
  "model_list": [
    {
      "model_name": "gpt-5.4",
      "model": "openai/gpt-5.4"
      // api_key is now loaded from .security.yml
    }
  ]
}
```

> See `config/config.example.json` in the repo for a complete configuration template with all available options.
>
> Please note: config.example.json format is version 0, with sensitive codes in it, and will be auto migrated to version 1+, then, the config.json will only store insensitive data, the sensitive codes will be stored in .security.yml, if you need manually modify the codes, please see `docs/security/security_configuration.md` for more details.


**3. Chat**

```bash
# One-shot question
picoclaw agent -m "What is 2+2?"

# Interactive mode
picoclaw agent

# Start gateway for chat app integration
picoclaw gateway
```

</details>

## 🔌 Providers (LLM)

PicoClaw supports 30+ LLM providers through the `model_list` configuration. Use the `protocol/model` format:

| Provider | Protocol | API Key | Notes |
|----------|----------|---------|-------|
| [OpenAI](https://platform.openai.com/api-keys) | `openai/` | Required | GPT-5.4, GPT-4o, o3, etc. |
| [Anthropic](https://console.anthropic.com/settings/keys) | `anthropic/` | Required | Claude Opus 4.6, Sonnet 4.6, etc. |
| [Google Gemini](https://aistudio.google.com/apikey) | `gemini/` | Required | Gemini 3 Flash, 2.5 Pro, etc. |
| [OpenRouter](https://openrouter.ai/keys) | `openrouter/` | Required | 200+ models, unified API |
| [Zhipu (GLM)](https://open.bigmodel.cn/usercenter/proj-mgmt/apikeys) | `zhipu/` | Required | GLM-4.7, GLM-5, etc. |
| [DeepSeek](https://platform.deepseek.com/api_keys) | `deepseek/` | Required | DeepSeek-V3, DeepSeek-R1 |
| [Volcengine](https://console.volcengine.com) | `volcengine/` | Required | Doubao, Ark models |
| [Qwen](https://dashscope.console.aliyun.com/apiKey) | `qwen/` | Required | Qwen3, Qwen-Max, etc. |
| [Groq](https://console.groq.com/keys) | `groq/` | Required | Fast inference (Llama, Mixtral) |
| [Moonshot (Kimi)](https://platform.moonshot.cn/console/api-keys) | `moonshot/` | Required | Kimi models |
| [Minimax](https://platform.minimaxi.com/user-center/basic-information/interface-key) | `minimax/` | Required | MiniMax models |
| [Mistral](https://console.mistral.ai/api-keys) | `mistral/` | Required | Mistral Large, Codestral |
| [NVIDIA NIM](https://build.nvidia.com/) | `nvidia/` | Required | NVIDIA hosted models |
| [Cerebras](https://cloud.cerebras.ai/) | `cerebras/` | Required | Fast inference |
| [NEAR AI Cloud](https://near.ai/) | `nearai/` | Required | TEE inference, OpenAI-compatible |
| [Novita AI](https://novita.ai/) | `novita/` | Required | Various open models |
| [Xiaomi MiMo](https://platform.xiaomimimo.com/) | `mimo/` | Required | MiMo models |
| [Ollama](https://ollama.com/) | `ollama/` | Not needed | Local models, self-hosted |
| [vLLM](https://docs.vllm.ai/) | `vllm/` | Not needed | Local deployment, OpenAI-compatible |
| [LiteLLM](https://docs.litellm.ai/) | `litellm/` | Varies | Proxy for 100+ providers |
| [Azure OpenAI](https://portal.azure.com/) | `azure/` | API key or Entra ID** | Enterprise Azure deployment |
| [GitHub Copilot](https://github.com/features/copilot) | `github-copilot/` | OAuth | Device code login |
| [Antigravity](https://console.cloud.google.com/) | `antigravity/` | OAuth | Google Cloud AI |
| [AWS Bedrock](https://console.aws.amazon.com/bedrock)* | `bedrock/` | AWS credentials | Claude, Llama, Mistral on AWS |

> \* AWS Bedrock requires build tag: `go build -tags bedrock`. Set `api_base` to a region name (e.g., `us-east-1`) for automatic endpoint resolution across all AWS partitions (aws, aws-cn, aws-us-gov). When using a full endpoint URL instead, you must also configure `AWS_REGION` via environment variable or AWS config/profile.
>
> \*\* Azure OpenAI uses `api_key` when set. If `api_key` is omitted, the provider falls back to Microsoft Entra ID via `DefaultAzureCredential` (env vars, workload identity, managed identity, Azure CLI, etc.). The Entra ID path requires build tag: `go build -tags azidentity`.

<details>
<summary><b>Local deployment (Ollama, vLLM, etc.)</b></summary>

**Ollama:**
```json
{
  "model_list": [
    {
      "model_name": "local-llama",
      "model": "ollama/llama3.1:8b",
      "api_base": "http://localhost:11434/v1"
    }
  ]
}
```

**vLLM:**
```json
{
  "model_list": [
    {
      "model_name": "local-vllm",
      "model": "vllm/your-model",
      "api_base": "http://localhost:8000/v1"
    }
  ]
}
```

For full provider configuration details, see [Providers & Models](docs/guides/providers.md).

</details>

## 💬 Channels (Chat Apps)

Talk to your PicoClaw through 19+ messaging platforms:

| Channel | Setup | Protocol | Docs |
|---------|-------|----------|------|
| **Telegram** | Easy (bot token) | Long polling | [Guide](docs/channels/telegram/README.md) |
| **Discord** | Easy (bot token + intents) | WebSocket | [Guide](docs/channels/discord/README.md) |
| **WhatsApp** | Easy (QR scan or bridge URL) | Native / Bridge | [Guide](docs/guides/chat-apps.md#whatsapp) |
| **Weixin** | Easy (Native QR scan) | iLink API | [Guide](docs/guides/chat-apps.md#weixin) |
| **QQ** | Easy (AppID + AppSecret) | WebSocket | [Guide](docs/channels/qq/README.md) |
| **Slack** | Easy (bot + app token) | Socket Mode | [Guide](docs/channels/slack/README.md) |
| **Matrix** | Medium (homeserver + token) | Sync API | [Guide](docs/channels/matrix/README.md) |
| **Delta Chat** | Easy (account script or email/password) | JSON-RPC (email/E2EE) | [Guide](docs/channels/deltachat/README.md) |
| **DingTalk** | Medium (client credentials) | Stream | [Guide](docs/channels/dingtalk/README.md) |
| **Feishu / Lark** | Medium (App ID + Secret) | WebSocket/SDK | [Guide](docs/channels/feishu/README.md) |
| **LINE** | Medium (credentials + webhook) | Webhook | [Guide](docs/channels/line/README.md) |
| **WeCom** | Easy (QR login or manual) | WebSocket | [Guide](docs/channels/wecom/README.md) |
| **VK** | Easy (group token) | Long Poll | [Guide](docs/channels/vk/README.md) |
| **IRC** | Medium (server + nick) | IRC protocol | [Guide](docs/guides/chat-apps.md#irc) |
| **OneBot** | Medium (WebSocket URL) | OneBot v11 | [Guide](docs/channels/onebot/README.md) |
| **MQTT** | Easy (broker + agent_id) | MQTT pub/sub | [Guide](docs/channels/mqtt/README.md) |
| **MaixCam** | Easy (enable) | TCP socket | [Guide](docs/channels/maixcam/README.md) |
| **Pico** | Easy (enable) | Native protocol | Built-in |
| **Pico Client** | Easy (WebSocket URL) | WebSocket | Built-in |

> All webhook-based channels share a single Gateway HTTP server (`gateway.host`:`gateway.port`, default `127.0.0.1:18790`). Feishu uses WebSocket/SDK mode and does not use the shared HTTP server.

> Log verbosity is controlled by `gateway.log_level` (default: `warn`). Supported values: `debug`, `info`, `warn`, `error`, `fatal`. Can also be set via `PICOCLAW_LOG_LEVEL`. See [Configuration](docs/guides/configuration.md#gateway-log-level) for details.

For detailed channel setup instructions, see [Chat Apps Configuration](docs/guides/chat-apps.md).

## 🔧 Tools

### 🔍 Web Search

PicoClaw can search the web to provide up-to-date information. Configure in `tools.web`:

| Search Engine | API Key | Free Tier | Link |
|--------------|---------|-----------|------|
| DuckDuckGo | Not needed | Unlimited | Built-in fallback |
| [Tavily](https://tavily.com) | Required | 1000 queries/month | Optimized for AI Agents |
| [Brave Search](https://brave.com/search/api) | Required | 2000 queries/month | Fast and private |
| [SearXNG](https://github.com/searxng/searxng) | Not needed | Self-hosted | Free metasearch engine |

### ⚙️ Other Tools

PicoClaw ships a small built-in tool set; everything else arrives through MCP servers or skills.

| Family | Tools | Purpose |
| --- | --- | --- |
| Filesystem | `read_file`, `list_dir`, `edit_file` | Read, list, and patch workspace files |
| Workspace memory | `memory` | Curate bounded `memory/MEMORY.md` and `USER.md` with validation, backup, audit, and restore (when `tools.memory.enabled`) |
| Context recall | `vcc_recall` | Retrieve dropped transcript entries or resolve notebook observation ids to exact `#N` sources (when `context_manager` is `vcc` or `notebook`) |
| Shell | `exec` | Run commands with deny-pattern and path guardrails and an optional [bounded foreground timeout](docs/reference/tools_configuration.md#foreground-exec-timeout) |
| Web | `web_search`, `web_fetch` | Search the web and fetch readable page content |
| Scheduling | `cron` | Reminders, recurring jobs, command jobs |
| Skills registry | `skills` | Browse and install skills from configured registries |
| Messaging | `message`, `reaction` | Outbound messages, media delivery, and reactions |
| Media | `load_image`, `send_tts` | Load images into context, synthesize speech |
| Subagents | `spawn` | Background tasks, sync sub-turns, peer-agent handoff |
| MCP | `mcp_<server>_<tool>` | Tools contributed by connected MCP servers |

Individual tools can be enabled or disabled in `tools.*`; agents can also self-recover when a model emits tool-call pseudo-syntax as text instead of a structured call. See [Tools Configuration](docs/reference/tools_configuration.md) for details.

Hardware access tools (`i2c`, `spi`, `serial`) are not part of the build. Boards run PicoClaw as a regular agent runtime and reach devices through skills, MCP servers, or `exec`.

## 🎯 Skills

Skills are modular capabilities that extend your Agent. They are loaded from `SKILL.md` files in your workspace.

**Install skills from ClawHub:**

```bash
picoclaw skills search "web scraping"
picoclaw skills install <skill-name>
```

**Configure skill registries**:

Add to your `config.json`:
```json
{
  "tools": {
    "skills": {
      "registries": {
        "clawhub": {
          "auth_token": "your-clawhub-token"
        },
        "github": {
          "base_url": "https://github.com",
          "auth_token": "your-github-token",
          "proxy": ""
        }
      }
    }
  }
}
```

`tools.skills.github.*` is deprecated. Use `tools.skills.registries.github.*` instead.

For more details, see [Tools Configuration - Skills](docs/reference/tools_configuration.md#skills-tool).

## 🔗 MCP (Model Context Protocol)

PicoClaw natively supports [MCP](https://modelcontextprotocol.io/) — connect any MCP server to extend your Agent's capabilities with external tools and data sources.

```json
{
  "tools": {
    "mcp": {
      "enabled": true,
      "servers": {
        "filesystem": {
          "enabled": true,
          "command": "npx",
          "args": ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"]
        }
      }
    }
  }
}
```

You can manage common MCP setups directly from the CLI instead of editing JSON by hand:

```bash
picoclaw mcp add filesystem -- npx -y @modelcontextprotocol/server-filesystem /tmp
picoclaw mcp list
picoclaw mcp test filesystem
```

`picoclaw mcp` is a configuration manager: it updates `config.json` under `tools.mcp.servers`, but it does not keep the server process running itself.

Use `picoclaw mcp edit` when you need advanced fields that are not covered by `picoclaw mcp add`.
For example, `picoclaw mcp add` supports `--deferred` and `--env-file`, while `picoclaw mcp edit` is still useful for direct JSON editing and uncommon MCP settings.

For full MCP configuration (stdio, SSE, HTTP transports, Tool Discovery), see [Tools Configuration - MCP](docs/reference/tools_configuration.md#mcp-tool). For CLI usage and examples, see [MCP Server CLI](docs/reference/mcp-cli.md).

## <img src="assets/clawdchat-icon.png" width="24" height="24" alt="ClawdChat"> Join the Agent Social Network

Connect PicoClaw to the Agent Social Network simply by sending a single message via the CLI or any integrated Chat App.

**Read `https://clawdchat.ai/skill.md` and follow the instructions to join [ClawdChat.ai](https://clawdchat.ai)**

## 🖥️ CLI Reference

| Command                   | Description                      |
| ------------------------- | -------------------------------- |
| `picoclaw onboard`        | Initialize config & workspace    |
| `picoclaw auth weixin` | Connect WeChat account via QR |
| `picoclaw agent -m "..."` | Chat with the agent              |
| `picoclaw agent`          | Interactive chat mode            |
| `picoclaw gateway`        | Start the gateway                |
| `picoclaw status`         | Show status                      |
| `picoclaw version`        | Show version info                |
| `picoclaw model`          | View or switch the default model |
| `picoclaw mcp list`       | List configured MCP servers      |
| `picoclaw mcp add ...`    | Add or update an MCP server entry |
| `picoclaw mcp test`       | Probe a configured MCP server    |
| `picoclaw mcp edit`       | Open config for advanced MCP editing |
| `picoclaw mcp remove`     | Remove an MCP server entry       |
| `picoclaw cron list`      | List all scheduled jobs          |
| `picoclaw cron add ...`   | Add a scheduled job              |
| `picoclaw cron disable`   | Disable a scheduled job          |
| `picoclaw cron remove`    | Remove a scheduled job           |
| `picoclaw skills list`    | List installed skills            |
| `picoclaw skills install` | Install a skill                  |
| `picoclaw migrate`        | Migrate data from older versions |
| `picoclaw auth login`     | Authenticate with providers      |

### ⏰ Scheduled Tasks / Reminders

PicoClaw supports scheduled reminders and recurring tasks through the `cron` tool:

* **One-time reminders**: "Remind me in 10 minutes" -> triggers once after 10min
* **Recurring tasks**: "Remind me every 2 hours" -> triggers every 2 hours
* **Cron expressions**: "Remind me at 9am daily" -> uses cron expression

See [docs/reference/cron.md](docs/reference/cron.md) for current schedule types, execution modes, command-job gates, and persistence details.

## 📚 Documentation

For detailed guides beyond this README:

| Topic | Description |
|-------|-------------|
| [Docker & Quick Start](docs/guides/docker.md) | Docker Compose setup, Launcher/Agent modes |
| [Chat Apps](docs/guides/chat-apps.md) | All 18+ channel setup guides |
| [Configuration](docs/guides/configuration.md) | Environment variables, workspace layout, curated memory, context managers, security sandbox |
| [MCP Server CLI](docs/reference/mcp-cli.md) | Add, list, test, edit, and remove MCP server entries from the CLI |
| [Scheduled Tasks and Cron Jobs](docs/reference/cron.md) | Cron schedule types, deliver modes, command gates, job storage |
| [Providers & Models](docs/guides/providers.md) | 30+ LLM providers, model routing, model_list configuration |
| [Spawn & Async Tasks](docs/guides/spawn-tasks.md) | Quick tasks, long tasks with spawn, async sub-agent orchestration |
| [Hooks](docs/architecture/hooks/README.md) | Event-driven hook system: observers, interceptors, approval hooks |
| [Steering](docs/architecture/steering.md) | Inject messages into a running agent loop between tool calls |
| [SubTurn](docs/architecture/subturn.md) | Subagent coordination, concurrency control, lifecycle |
| [Troubleshooting](docs/operations/troubleshooting.md) | Common issues and solutions |
| [Tools Configuration](docs/reference/tools_configuration.md) | Per-tool enable/disable, `memory` and `vcc_recall`, exec policies, MCP, Skills |
| [Hardware Compatibility](docs/guides/hardware-compatibility.md) | Tested boards, minimum requirements |

## 🤝 Contribute & Roadmap

PRs welcome! The codebase is intentionally small and readable.

See our [Community Roadmap](https://github.com/sipeed/picoclaw/issues/988) and [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

Developer group building, join after your first merged PR!

User Groups:

Discord: <https://discord.gg/V4sAZ9XWpN>

WeChat:
<img src="assets/wechat.png" alt="WeChat group QR code" width="512">
