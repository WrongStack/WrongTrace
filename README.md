# WrongTrace

<div align="center">

**Universal AI Observability, AST Churn Intelligence, and Model Telemetry Hub for Autonomous Coding Agents.**

Watches your code with Tree-sitter, correlates AST-level edits with path-scoped agent tool operations, ingests OpenTelemetry/profiler runtime traces, tracks inter-agent code collisions ("Who Broke Whose Code?"), provides an interactive Code Atlas with full-screen graph visualization, serves an embedded React dashboard, and operates an AI Gateway observer — all from a single, high-performance Go binary.

[![Version](https://img.shields.io/badge/Version-0.3.21-blue.svg?style=flat)](CHANGELOG.md)
[![Go Version](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![License: BUSL-1.1](https://img.shields.io/badge/License-BUSL--1.1-purple.svg)](LICENSE)
[![React](https://img.shields.io/badge/React-19-61DAFB?style=flat&logo=react)](https://react.dev)
[![TypeScript](https://img.shields.io/badge/TypeScript-7.0-3178C6?style=flat&logo=typescript)](https://www.typescriptlang.org)
[![Vite](https://img.shields.io/badge/Vite-8-646CFF?style=flat&logo=vite)](https://vitejs.dev)
[![Tailwind CSS](https://img.shields.io/badge/Tailwind-4-38B2AC?style=flat&logo=tailwind-css)](https://tailwindcss.com)

</div>

---

## 💡 Key Capabilities

1. **🕸️ Inter-Agent Friction & Cross-Thrashing Matrix ("Who Broke Whose Code?")** — Uncovers multi-agent code collisions and friction. Tracks which AI model originally authored an AST node and which subsequent model rewrote or deleted it, complete with time-delta durations ($\Delta T$) and inline syntax-highlighted diffs.
2. **🔍 Live Named Pipe & IPC Inspector (`\\.\pipe\wrongtrace`)** — Real-time telemetry and JSON-RPC wire inspector for WrongStack and local autonomous agents, exposing request payloads, daemon replies, and execution latency.
3. **🗺️ Interactive Next-Gen Code Atlas** — Full-screen interactive architectural map with Orbital Radial, Hierarchical Tree, and Grid layout algorithms. Features intelligent smooth auto-centering (`FlowAutoArranger`), Health Score heatmaps, Churn Velocity modes, multi-tab symbol lineage drawers, and a git-style **File History Timeline** panel that charts a file's entire lifetime of changes as commit-like revisions.
4. **📜 AST Symbol Evolution & Lineage History** — Chronological lifecycle tracking for every function, method, class, and struct. Inspect exact revisions, model attributions, and localized diffs across the entire history of the symbol.
5. **🧠 Model Intelligence & True Token ROI Matrix** — Grades AI models into Quality Tiers (S/A/B/C) based on 14-day code survival rate %, dollar expenditure per surviving node ($/node), context read-to-write ratio, and longevity.
6. **🔍 Semantic AST Churn & Accurate Multi-Line Diffing** — Tracks code transformations via Tree-sitter AST diffing across 11+ languages with exact `+AddedLines / -DeletedLines` granularity, filtering out cosmetic formatting churn.
7. **🤖 Universal Auto-Discovery for 20+ Coding Agents** — Zero-config transcript ingestion for WrongStack, Antigravity, Claude Code, Cursor, Windsurf, Cline/Roo, MiniMax Code, Kimi Code (Moonshot), ZCode, Devin, Trae, Goose, OpenHands, GitHub Copilot, Aider, Continue, and more.
8. **🛡️ Model Context Protocol (MCP) Server** — Native stdio MCP server exposing `check_guardrail`, `get_file_health_score`, `report_telemetry`, `lock_file`, `unlock_file`, `list_locks`, `report_file_read`, `get_file_read_stats`, and `get_file_diff_history`.
9. **🌐 AI Gateway & Wire Telemetry** — Relays and analyzes LLM traffic (OpenAI, Anthropic, Gemini, DeepSeek, Groq, MiniMax, Moonshot), tracking prompt/completion/reasoning tokens, budget quotas, and optional scoped response-cache savings.
10. **⚡ Universal Profiler & Runtime Traces** — Ingests OpenTelemetry (OTLP) traces, pprof profiles, and test execution latencies, correlating runtime hotspots directly with AI code changes.

---

## 📦 Installation

The installers download a release binary, verify its SHA-256 checksum and version, and put `wrongtrace` on your `PATH`. The binary includes the production dashboard and runs from any directory without a source checkout, Go, Node.js, or Vite.

The release workflow builds **Linux x64 and ARM64** (glibc 2.35+), **macOS Apple Silicon and Intel**, and **Windows x64**. Windows on ARM uses the x64 binary under emulation.

**Linux / macOS**

```bash
curl -fsSL https://raw.githubusercontent.com/WrongStack/WrongTrace/master/install.sh | sh
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/WrongStack/WrongTrace/master/install.ps1 | iex
```

Then open a new terminal and check it:

```bash
wrongtrace --version
```

| | Linux / macOS (`install.sh`) | Windows (`install.ps1`) |
|:---|:---|:---|
| Install location | `~/.local/bin/wrongtrace` | `%LOCALAPPDATA%\Programs\WrongTrace\wrongtrace.exe` |
| PATH setup | Updates zsh, Bash, POSIX, or fish startup files when the install directory is missing from `PATH` | Adds the directory to user `Path` and prepends it in the current session |
| Pin a version | `sh -s -- --version v0.3.21` or `WRONGTRACE_VERSION=v0.3.21` | `-Version v0.3.21` or `$env:WRONGTRACE_VERSION='v0.3.21'` |
| Custom directory | `--dir /usr/local/bin` or `WRONGTRACE_INSTALL_DIR=...` | `-InstallDir C:\tools\wrongtrace` or `$env:WRONGTRACE_INSTALL_DIR=...` |
| Skip persistent PATH changes | `--no-modify-path` or `WRONGTRACE_NO_MODIFY_PATH=1` | `-NoModifyPath` or `$env:WRONGTRACE_NO_MODIFY_PATH='1'` |
| Uninstall | `sh -s -- --uninstall` | `-Uninstall` (also removes the PATH entry) |

Flags are passed through the pipe like this:

```bash
curl -fsSL https://raw.githubusercontent.com/WrongStack/WrongTrace/master/install.sh | sh -s -- --version v0.3.21 --dir /usr/local/bin
```

```powershell
# irm | iex cannot take parameters; download the script to pass them:
irm https://raw.githubusercontent.com/WrongStack/WrongTrace/master/install.ps1 -OutFile install.ps1
.\install.ps1 -Version v0.3.21
```

Uninstalling never touches your data in `WRONGTRACE_HOME` (`~/.wrongtrace`); delete it manually if you want a clean slate.

### Updating

```bash
wrongtrace update            # install the latest release in place
wrongtrace update --check    # only report whether a newer release exists
wrongtrace update --version v0.3.21   # install a specific release (allows downgrade)
```

`wrongtrace update` replaces the binary you invoked after checking its checksum and version. Windows keeps a uniquely named backup while the old executable is in use and removes unlocked backups during a later install or update. Re-running the installer also upgrades in place.

Stop and restart any running daemon to load the new version. Run the updater as the account that owns the installation directory, or use the installer for a system-wide installation.

### Building from Source

WrongTrace needs **CGO** (Tree-sitter grammars are C) and Node.js 20.19+/22.12+ for the dashboard:

```bash
git clone https://github.com/WrongStack/WrongTrace.git && cd WrongTrace
CGO_ENABLED=1 make build        # -> bin/wrongtrace
```

Copy `bin/wrongtrace` into any directory on your `PATH`. Source builds report version `dev`, so `wrongtrace update` will replace them with the latest release.

---

## ⚡ Quickstart

### 1. One-Command Setup (`wrongtrace init`)

Run in any workspace to generate agent rules (`AGENTS.md`, `CLAUDE.md`, `.cursorrules`), `.mcp.json`, and Git post-commit telemetry hooks:

```bash
wrongtrace init
```

### 2. Start the Observer Daemon

```bash
# Start daemon on unified port 3444 watching current workspace:
wrongtrace start

# Or with custom port and target directory:
wrongtrace start --watch /path/to/project --port 3444
```

Open **<http://localhost:3444>** in your browser.

If you were running `dev.ps1`, `dev.cmd` or `dev.sh`, stop that session before starting the installed daemon. Both modes use the same data directory and IPC endpoint by default. The dev scripts are for dashboard development with hot reload.

Paths and ports resolve from flags first, then these environment
variables, then platform defaults:

| Variable | Default | Effect |
|:---|:---|:---|
| `WRONGTRACE_HOME` | `~/.wrongtrace` | Root directory for the database, socket, project registry, and gateway routes. |
| `WRONGTRACE_PORT` | `3444` | Port for the dashboard, JSON API, gateway proxy, and OTLP receiver. `PORT` is honoured as a fallback. |
| `WRONGTRACE_SOCKET` | `\\.\pipe\wrongtrace` (Windows), `$WRONGTRACE_HOME/wrongtrace.sock` (Unix) | IPC endpoint agents connect to. Reported back on `GET /api/health` so clients need not guess. |

---
### 3. Diagnostics & Health Check

The main SQLite file is `$WRONGTRACE_HOME/wrongtrace.db`. Per-project databases live in `$WRONGTRACE_HOME/projects/<id>/wrongtrace.db`. The project registry, gateway routes, settings, and daemon log also live under the data directory. Use an absolute `WRONGTRACE_HOME` to keep a custom location consistent across terminals. The `--db` flag overrides the main SQLite file for that invocation.

```bash
wrongtrace doctor
```

`doctor` prints the executable, data directory, database, and IPC path in use. `wrongtrace status` reads a summary from the main SQLite file.

For a local daemon, `GET /api/health` reports the running version. Compare it with `wrongtrace --version` after updating to see whether the daemon loaded the new binary.

---

## 🌟 Flagship Ecosystem Integration: WrongStack

> [!TIP]
> ### 👑 [WrongStack](https://github.com/wrongstack/wrongstack) — The Native Autonomous Multi-Agent Developer Stack
> WrongTrace is natively built as the deep observability engine for **[WrongStack](https://github.com/wrongstack/wrongstack)** — the high-performance autonomous multi-agent developer platform.
> * **Zero-Overhead Native Lineage**: Auto-detects WrongStack workspaces, projects (`~/.wrongstack/projects.json`), and hierarchical multi-agent date/session trees.
> * **Direct IPC & Memory Bus**: High-speed named pipe / domain socket telemetry streams between WrongStack orchestrators and WrongTrace Tree-sitter AST inspectors.
> * **Holistic Fleet Governance**: Monitor multi-agent swarm deployments, subagent delegations, and model efficiency at scale across entire software teams.

---

## 🤖 Supported Coding Agents

WrongTrace automatically detects, monitors, and analyzes telemetry from all major autonomous coding environments:

| Coding Agent | Developer / Provider | Ingestion Source | Key Capabilities |
|:---|:---|:---|:---|
| **⚡ WrongStack** | **[WrongStack](https://github.com/wrongstack/wrongstack)** | `~/.wrongstack/projects/`, `.wrongstack/` | **Native Flagship**: Zero-config discovery, multi-agent session lineage, high-speed IPC bus |
| **Google Antigravity** | Google DeepMind | `~/.gemini/antigravity-cli/brain` | Dynamic model extraction (`gemini-3.7-flash`, `gemini-2.5-pro`), subagent tracking |
| **Claude Code** | Anthropic | `~/.claude/logs`, `.mcp.json` | Tool calls, thinking blocks, prompt cache savings |
| **Cursor** | Anysphere | `~/.cursor`, `AppData/Roaming/Cursor` | File edits, multi-file diffs, agent mode telemetry |
| **Windsurf** | Codeium | `~/.codeium/windsurf/logs` | Cascade flow logs, AST diff correlation |
| **Cline & Roo Code** | Open Source / VS Code | `globalStorage/saoudrizwan.claude-dev/tasks` | Task JSON parsing, tool usage, step-by-step cost |
| **MiniMax Code** | MiniMax / abab | `~/.minimax/sessions`, `~/.minimax/logs` | `minimax-text-01`, `abab6.5s` token pricing & churn |
| **Kimi Code** | Moonshot AI | `~/.kimi/sessions`, `~/.moonshot/logs` | `kimi-k2`, `moonshot-v1-128k` context tracking |
| **Replit Agent** | Replit | `~/.replit/agent`, `.replit` | Autonomous web & backend fullstack agent telemetry |
| **Zed AI** | Zed Industries | `~/.config/zed/conversations`, `.zed` | High-performance assistant & slash command traces |
| **ZCode** | Z.ai / Zhipu AI | `~/.zcode/tasks`, `~/.zcode/logs` | `zcode-1`, `glm-4-plus` task correlation |
| **Devin** | Cognition | `~/.devin/sessions` | Agent run telemetry and AST verification |
| **Trae** | ByteDance | `~/.trae/logs`, `~/.trae/sessions` | Multi-model IDE session tracking |
| **Goose** | Block / Square | `~/.goose/sessions` | Goose autonomous agent telemetry |
| **OpenHands** | All-Hands (OpenDevin) | `~/.openhands/conversations` | Conversation traces and code generation |
| **GitHub Copilot** | GitHub / Microsoft | `~/.copilot/logs`, `~/.config/github-copilot` | Workspace & CLI chat telemetry |
| **Aider** | Aider AI | `.aider.chat.history.md` | Markdown diff & git commit traces |
| **Continue.dev** | Continue | `~/.continue/sessions` | Session history & prompt telemetry |

---

## 🖥️ Dashboard Views

| View | Description |
|:---|:---|
| **📊 Overview** | Churn timeline, Net LOC delta, Spend vs. Waste KPI, Thrashing alerts, Live event stream. |
| **⚔️ Inter-Agent Friction** | Collision Heatmap Grid, "Who Broke Whose Code?" timeline, $\Delta T$ duration, and overwrite diffs. |
| **🧠 Model Intelligence** | S/A/B/C Quality Tiers, 14-day code survival rate %, True Token ROI ($/node), and Context Read matrix. |
| **🗺️ Code Atlas** | Full-screen interactive AST graph with smooth auto-centering, Orbit/Tree/Grid layouts, lineage drawer, and a file lifetime commit-graph timeline (vertical/horizontal, with a whole-history `+/-` sparkline). |
| **🔍 Diffs & Changes** | Full-page rich diff inspector with syntax highlighting and added/deleted line statistics. |
| **📜 Symbol Lineage** | Chronological revision timeline for any AST node with author model attribution and historical diffs. |
| **🤖 Agent Sessions & Catalog** | Multi-agent session monitor, live 2025/2026 model pricing registry, and interactive cost simulator. |
| **⚡ Profiler & Runtime Traces** | OpenTelemetry (OTLP) ingest, P50/P90/P99 latency percentiles, and latency hotspot analysis. |
| **🌐 AI Gateway & Wire Traffic** | Transparent proxy for LLM APIs, token composition analysis, budget quotas, and cache savings breakdown. |
| **⚙️ Settings & Governance** | Multi-project workspace management, SQLite vacuuming, retention pruning, guardrail file locking, and Webhooks. |

---

## 💻 CLI Command Reference

```text
Usage:
  wrongtrace [command]

Available Commands:
  start          Run observer daemon, file watcher, OTLP endpoint, and embedded dashboard
  init           Initialize WrongTrace configs, agent rules (CLAUDE.md, AGENTS.md), and git hooks
  doctor         Run comprehensive diagnostics on SQLite, IPC, agent logs, and Tree-sitter parsers
  mcp            Serve Model Context Protocol (MCP) over stdio for Claude, Cursor, Windsurf, Cline
  trace          Execute any command/test, measure runtime latency, and record profiler telemetry
  hook           Install or remove git hooks for automated telemetry and churn tracking
  export         Export telemetry and code churn records to JSON
  report         Generate an executive Markdown, HTML, or JSON observability report
  status         Print a quick summary of DB path, monitored repo, totals, and active models
  update         Update the wrongtrace binary to the latest GitHub release
```

---

## 🛡️ Model Context Protocol (MCP) Setup

Add WrongTrace to your favorite MCP client (`~/.claude.json`, `.cursor/mcp.json`, `windsurf_mcp.json`, etc.):

```json
{
  "mcpServers": {
    "wrongtrace": {
      "command": "wrongtrace",
      "args": ["mcp"]
    }
  }
}
```

### Available MCP Tools:
- **`check_guardrail`**: Check if a file is safe to modify before performing automated AI refactoring (enforces file locks).
- **`get_file_health_score`**: Get 0-100 health score, fragility status, and recent thrash events.
- **`report_telemetry`**: Record run intent, model name, token usage, and cost.
- **`lock_file`**: Lock fragile files against concurrent AI rewrites.
- **`unlock_file`**: Release locked files upon completion.
- **`list_locks`**: List active, unexpired guardrail locks with TTL and owner metadata.
- **`report_file_read`**: Record file reading activity with line range and token consumption.
- **`get_file_read_stats`**: Query aggregate read counts, unique models, and cost per file.
- **`get_file_diff_history`**: Retrieve recent AST mutation history for a file, or repo-wide when `file_path` is omitted (`limit` capped at 1000).

---

## 🌐 AI Gateway Reverse Proxy

Route any SDK (OpenAI SDK, Anthropic SDK, LangChain, LiteLLM, Ollama) through WrongTrace to automatically capture wire tokens, reasoning tokens (`<think>`), and prompt caching savings without code changes:

```bash
# OpenAI SDK / Compatible
export OPENAI_BASE_URL="http://localhost:3444/proxy/api.openai.com/v1"

# Anthropic SDK
export ANTHROPIC_BASE_URL="http://localhost:3444/proxy/api.anthropic.com"

# Google Gemini
export GEMINI_API_BASE="http://localhost:3444/proxy/generativelanguage.googleapis.com"
```

Response caching is disabled unless a request explicitly sends
`X-WrongTrace-Cache: allow`. Cache keys are isolated by credential, project,
agent, and session scope; authorization material itself is never stored.

OpenAI `/v1/responses` telemetry supports JSON and SSE responses, including
input/output usage, cached input, reasoning tokens, text, and function/custom
tool calls. Completed snapshots provide authoritative usage; cached input is
already part of the input total. Stream deltas and final snapshots are combined
without counting the same tool call or output twice.

Wire analysis, run correlation, traffic persistence, quota accounting, and
response-cache fill all run on a background finalize pipeline **after** the
client has already received its response bytes — a coding agent's next turn
never waits on telemetry. Set `WRONGTRACE_PROXY_LOG=0` to silence `[PROXY]`
console logging (Windows console writes are synchronous and land on the
request path).

The gateway is byte-preserving by default. Secret redaction, quota blocking,
OpenAI usage-option injection, and missing terminal-marker repair are mutating
guardrails and require `X-WrongTrace-Policy: enforce`.

---

## 🔐 Security & Access Control

By default the daemon binds `127.0.0.1` and serves a single-user,
unauthenticated surface — safe as long as the whole machine is trusted.

| Variable | Effect |
|:---|:---|
| `WRONGTRACE_TOKEN` | When set, every data-bearing route (`/api/*` incl. WebSocket, `/proxy/*`, `/v1/traces`) requires authentication via `Authorization: Bearer <token>`, `X-WrongTrace-Token`, or `?token=` (handy for WebSocket clients). `/api/health` and the static dashboard shell stay open; open **`/auth?token=<token>`** once in a browser to mint an HttpOnly session cookie for the dashboard. Binding a non-loopback interface without a token logs a loud warning at startup. |
| `WRONGTRACE_WEBHOOK_SECRET` | When set, generic webhook deliveries carry `X-WrongTrace-Signature: sha256=<hex HMAC-SHA256>` over the exact request body so receivers can verify authenticity. Slack/Discord targets are untouched (their URLs embed credentials). |

Workspace registration (`POST /api/projects`, MCP, IPC) refuses filesystem
volume roots and WrongTrace's own per-project database tree to prevent
accidental full-volume indexing and ingest feedback loops.

## ⚙️ Performance & Resource Tuning

WrongTrace is a background observer and is tuned to stay out of the way: the
daemon caps itself at four OS threads, paces workspace indexing to half of one
core, keeps cached file source compressed under a byte budget, and skips
re-enumerating agent log directories that have been dormant for a day. Defaults
suit an interactive workstation; every knob below is an environment variable
read at startup.

| Variable | Default | Effect |
|:---|:---|:---|
| `WRONGTRACE_MAX_PROCS` | `min(NumCPU, 4)` | `GOMAXPROCS` ceiling. Also bounds the GC's dedicated workers, which are sized from it. |
| `WRONGTRACE_GC_PERCENT` | `50` | `GOGC`. Lower trades a little more GC CPU for a smaller resident heap. |
| `WRONGTRACE_MEMORY_LIMIT_MB` | `512` | Soft heap ceiling the GC paces against. |
| `WRONGTRACE_INDEX_CPU` | `50` | Percent of one core the workspace indexer may use. `100` disables pacing for batch/CI runs. |
| `WRONGTRACE_AST_CACHE_MB` | `48` | Compressed-source budget for the AST snapshot cache. `0` retains no source (node-level diffs only, minimum footprint). |
| `WRONGTRACE_PPROF` | *unset* | Set to `1` to expose loopback pprof endpoints on `127.0.0.1:6060` (override with `WRONGTRACE_PPROF_ADDR`). |
| `WRONGTRACE_MAX_SCAN_DEPTH` | `8` | How many directory levels below each watched root transcript discovery descends (2–16). The default covers WrongStack's nested subagent layout at six levels; lower it to shave the walk on shallow setups. |
| `WRONGTRACE_PROXY_LOG` | `on` | Set to `0`/`false` to silence `[PROXY]` lifecycle console logging. Windows console writes are synchronous and can add milliseconds per line to the proxy request path; telemetry is unaffected. |
| `WRONGTRACE_AST_MAX_SNAPSHOTS` | `8000` | How many parsed file snapshots the AST engine retains. Past the limit the coldest are dropped and re-parsed on next touch, so this bounds footprint on very large workspaces rather than changing results. |
| `WRONGTRACE_LOG_ALL_HTTP` | *unset* | Set to `1` to log every HTTP request instead of only errors and slow requests (`WRONGTRACE_VERBOSE=true` does the same). Noisy; intended for debugging. |

Raise `WRONGTRACE_INDEX_CPU` and `WRONGTRACE_AST_CACHE_MB` on a dedicated
machine to index large monorepos faster; lower `WRONGTRACE_MEMORY_LIMIT_MB` and
set `WRONGTRACE_AST_CACHE_MB=0` for the leanest possible long-running daemon.

> [!NOTE]
> Transcript discovery descends at most eight directories below each watched
> root by default (`WRONGTRACE_MAX_SCAN_DEPTH`). Deeper caches are not
> ingested; dormant-directory tiering keeps the deeper bound near-free unless
> transcripts actually live there.

---

## 📄 License & Commercial Terms

WrongTrace is licensed under the **[Business Source License 1.1 (BUSL-1.1)](LICENSE)**:

* **Free for Everyone**: Free to use for personal projects, internal development, private testing, and internal team observability within your own organization without restrictions.
* **Commercial Hosted Protection**: Offering WrongTrace as a paid managed service, hosted SaaS, or commercial observability product to third parties requires a commercial license from [WrongStack](https://github.com/wrongstack).
* **Automatic Open Source Conversion**: Converts automatically to standard **Apache License, Version 2.0** on `2030-01-01`.

For enterprise licensing and hosted deployment inquiries, visit **[github.com/wrongstack](https://github.com/wrongstack)**.
