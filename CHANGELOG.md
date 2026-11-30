# Changelog

All notable changes to **WrongTrace** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [Unreleased]

---

## [0.3.21] - 2026-11-30

### Fixed
- The daemon exits with an actionable error if it cannot acquire its instance lock, before opening SQLite or starting listeners.
- Starting with a registered project ID shows the project's display name and uses its existing database.

---

## [0.3.20] - 2026-11-30

### Added
- Linux ARM64 release binaries and a manual GitHub Actions run that builds and smoke-tests release binaries without publishing them.
- The CLI doctor reports the executable, data directory, and SQLite database path.

### Fixed
- Windows installers and self-updates can run repeatedly while an older daemon is still running. Installers and the updater require a valid checksum and the expected version before replacing the executable.
- The POSIX installer handles spaces in shell profile paths. The Windows development launcher stops only the processes it started.
- Release retries compare against the published files and keep an existing release intact when the rebuilt files differ.
- Health diagnostics and settings report the running daemon's build version.

### Changed
- Building from source now requires **Go 1.26** or newer (was 1.25, which is out of upstream support). `golang.org/x/sys` 0.49, `github.com/Microsoft/go-winio` 0.6.4 and `modernc.org/sqlite` 1.61 require it.
- Dependency updates: `modernc.org/sqlite` 1.61.1, `github.com/go-chi/chi/v5` 5.5.0, `github.com/Microsoft/go-winio` 0.6.4, `golang.org/x/sys` 0.49.0; dashboard: React and React DOM 19.3, `@tanstack/react-query` 5.106, `@xyflow/react` 12.12, `lucide-react` 1.70, `@vitejs/plugin-react` 6.2.
- CI and release workflows use `actions/checkout@v7` and `actions/setup-go@v7`.

### Security
- Update `github.com/go-chi/chi/v5` to 5.4.0 for [GHSA-j6qf-3m9c-vwj3](https://github.com/advisories/GHSA-j6qf-3m9c-vwj3) (client IP spoofing in `ClientIPFromXFF`). WrongTrace does not call the affected function, so it was not exploitable here; the update clears the advisory.

---

## [0.3.19] - 2026-11-06

### Fixed
- `wrongtrace start` run from the home directory (the default working directory of a new terminal) no longer walks and parses the whole home tree before the HTTP server starts. The dashboard used to stay unreachable for minutes with no explanation. The home directory is now never scanned; the daemon starts immediately and prints a warning telling you to start it from a project directory or pass `--watch <dir>`. Projects added from the dashboard are still watched.
- Started from the home directory, the daemon now restores the active project from the dashboard and watches it, indexing it in the background. Before, the `--repo` default (the home directory's name, i.e. the user name) matched no project, so the active project was neither restored nor watched.

---

## [0.3.18] - 2026-10-29

### Added
- `install.sh` (Linux/macOS) and `install.ps1` (Windows) one-line installers: download the release binary for the platform, verify its SHA-256 checksum, install it (`~/.local/bin` or `%LOCALAPPDATA%\Programs\WrongTrace`), and add the directory to `PATH`. Support version pinning, a custom directory, `--no-modify-path`, and uninstall.
- `wrongtrace update` replaces the running binary with the latest (or `--version`-pinned) release after checksum verification and a smoke run; `--check` only reports whether an update exists.
- Release workflow publishes `checksums.txt` (SHA-256 of every binary) alongside the assets.

### Security
- Update Vite to 8.3.5 and `source-map-js` to 1.2.2, resolving the dashboard toolchain's reported npm advisories, including [Windows editor command execution](https://github.com/advisories/GHSA-587h-7wmj-h5pm) and [indexed source-map denial of service](https://github.com/advisories/GHSA-68fv-2mgg-jv7q).
- Agent-facing `unlock_file` (MCP and IPC) no longer treats a missing `owner_run_id` as a force unlock: unowned or expired locks still clear, a live credential-protected lock is refused. Force unlock stays on `POST /api/guardrail/unlock`.
- Route matching tries every configured path prefix before any name fallback, so a request is never forwarded (with its Authorization header) to a route that matched only by name.
- Escape Slack control sequences and Discord markdown in alert text, and cap Discord embed descriptions at the API limit.
- On POSIX, a live IPC socket is never reclaimed by a second server, and `Stop` removes only the socket file it created.
- `clear-stale` with an out-of-range `days` deletes nothing instead of every event.
- The gateway no longer forwards WrongTrace's own credentials upstream: a `?token=`, an `Authorization: Bearer <WRONGTRACE_TOKEN>` or the dashboard session cookie that authenticated a `/proxy` or `/v1` request is removed before forwarding (provider keys and other parameters pass unchanged).

### Changed
- Python body hashes follow block structure: moving a statement into or out of a block is a change, re-indenting is not. Decorators are part of the declaration they decorate; CRLF conversions inside strings are not changes.
- Declaration identity: arrow functions are named by their member target, object key or JSX attribute; same-named declarations in one scope get an occurrence suffix (`#2`); TypeScript `abstract class` is a class. History recorded under the old keys of those nodes does not carry over.
- The live event feed matches `?repo=` exactly, like every aggregate shown beside it.
- `hook install`/`uninstall` use the hooks directory git reports (`core.hooksPath`, submodules, worktrees).
- Enforce-mode `stream_options` injection is limited to streaming chat-completions requests.
- JS/TS/Go/Python node hashes take comments and string, template, regex and rune literals from the parse tree instead of re-lexing the text. Function and class expressions with a binding or `export default` (named `default`), Go interfaces, and nested classes (keyed under their owner, e.g. `A.Meta`) are tracked declarations; history under the old keys of nested classes does not carry over. Same-named declarations are matched by body, so inserting one above the others no longer re-keys them as modified.
- `report --format` rejects unknown formats instead of writing Markdown under another name.
- `init` adds the `wrongtrace` server to an existing `.mcp.json`, keeping its other entries; a file it cannot parse is left unchanged and reported.
- Model friction blames the immediately preceding write; an unattributed or low-confidence predecessor is an `unknown` author, never cross-agent friction.
- Per-file answers (symbol history, file health, the guardrail check, read stats/heatmap, model activity) are limited to one project: `project_id`/`repo` when given, otherwise the project containing an absolute path or the active project for a relative one. They used to merge every project's same-named file.
- The Settings thrashing threshold and fragility cutoff take effect (thrashing panel; guardrail over HTTP, IPC and MCP). The guardrail cutoff was a fixed 40; it now follows the setting, whose default is 50.
- Renaming a project relabels its recorded events, so its history stays visible.
- The first project uses the database that is already open instead of a new empty one, and at startup the active project's own database is bound (or, when it is empty while the open store holds the history, the project is pointed at that store).
- JSONL transcripts: each edit reports the session's running usage (runs are stored with replaced totals, so they held only the last edit's usage). Claude Code transcripts (`message.content` tool_use blocks, `message.usage`, counted once per message) are ingested.
- `report` scopes its figures to `--repo` when the flag is given, and otherwise says it covers all repositories.

### Fixed
- Instance lock: a failed PID write keeps the lock, `Release` never deletes a successor's PID file, and a recycled PID no longer blocks a portless start.
- Ingest: a torn offset checkpoint no longer replays transcript history; reads in a rewritten transcript are no longer dropped; symlinked transcripts are not replayed every poll; an unparseable task file is not re-read every poll; parallel reads count their row's usage once; Aider edits use the model announced above them and only real `Applied edit to` lines; Cline/Roo `tasks/<taskId>/ui_messages.json` is discovered and parsed.
- The file watcher waits for in-flight change handlers before returning.
- Proxy: run totals survive idle gaps, session-cap eviction and daemon restarts; failed upstream responses are not billed; Gemini thinking tokens are counted; usage at the stream capture seam is not dropped.
- Explicit zero usage stays zero across Chat Completions, Anthropic, Gemini and Ollama responses. Imported transcripts normalize cached input and thinking tokens, retain session identity on reads, and rebuild older usage checkpoints without replaying events. Read-cost estimates use the provider's cache pricing.
- Refreshing an active run or pending file hint at capacity preserves its existing state and start time. Indexing cannot start after the engine closes.
- Export and report commands reject output paths that refer to the source database, including hard links and symbolic links, before opening it.
- IPC/HTTP-minted read and run IDs are random (they collided on Windows' coarse clock); array `params` get -32602; out-of-range `tokens_used` is rejected.
- MCP: out-of-range TTLs are rejected and large numeric request ids are echoed exactly.
- Core: caches no longer mark pre-write data current; Atlas reports store errors instead of an all-healthy snapshot; single-active-run attribution stays within the edited file's project; removing the active project hands over to a remaining one; a concurrent switch cannot resurrect a removed project.
- Model registry: reseller entries no longer reprice bare model names, mixed-case IDs are normalized, and a lookup racing a catalog update cannot cache the old price. After a models.dev sync a bare name resolves to the model's owner (models.dev files owners and resellers alike under bare keys), a custom reseller override keeps it only until its owner is known, and a gateway listing one model under two upstreams keeps both entries.
- Store: `./`-prefixed read paths and non-ASCII path spellings match their files; symbol history understands `*T.M` and `(*T).M` and never drops its signature filter; node stats merge a file stored under both slash spellings.
- Server: activating a project whose store fails returns 500; empty profiler hotspots return `[]`; a partial project update keeps unmentioned log paths.
- Creating a project through the API accepts an omitted name and derives it from the project path.
- Daemon log lines reach `daemon.log` even when stderr is unwritable.
- `trace` survives Ctrl+C: it waits for the command, records the trace and exits with the command's code; SIGTERM is forwarded.
- Proxy: an interrupted Anthropic stream estimates its output instead of keeping `message_start`'s placeholder of 1 token; Gemini `functionCall` parts are extracted as tool calls (file edits and reads are attributed). Parallel reads in one exchange carry its usage once, and id-less tool calls no longer collide on one read id.
- Profiler: OTLP spans using the current semantic-convention names (`http.response.status_code`, `code.file.path`, `code.function.name`) keep their status, file and function.
- MCP answers `ping`.
- The watcher scopes ignore rules to every watched project root, so a project under a folder named `build`, `out`, `tmp`, ... is watched.
- Dashboard: Self-Thrash shows only same-model overwrites; ROI sorting puts models without data last; a project switch from another tab refreshes every panel; diff context lines are aligned; file history is scoped to the open project; the index card no longer reports 100% for incomplete or unknown status; settings cannot be saved before they load (which cleared webhooks and ignore patterns); proxy filter counts, summary cards and charts follow the project scope; session details show only a listed session; profiler P50/P90/P99 use nearest-rank (P99 of 100 spans was the slowest one); per-file panels send the viewed project.
- Recent dashboard events retain their insertion order when timestamps fall in the same second; unknown ROI longevity remains unavailable and the WrongStack banner keeps its intended hover behavior.

### Testing & Tooling
- Add backend regression tests and 32 portable dashboard guards covering the fixes above.
- Detect a usable C compiler in the Windows development script and enable CGO for the AST parser.

---

## [0.3.17] - 2026-10-05

### Security
- Redact short credential values in retained gateway traffic and withhold lock ownership credentials from IPC lock-conflict replies.
- Propagate file-health storage failures instead of approving guardrail checks with unavailable evidence.
- Bind each queued webhook delivery to the signing secret captured with its destination.

### Fixed
- Correct OpenAI Responses JSON/SSE telemetry: usage, cached input, reasoning, output text and tool calls are collected without duplicating stream deltas and final snapshots. Explicit zero usage and zero-cost response-cache hits remain zero.
- Keep quota reservations tied to their admission day across midnight, preserve Unicode route suffixes, and isolate cached response ownership.
- Preserve transcript model/intent across incremental reads, distinguish sessions by full path, retain exact numeric counters, and keep model variants distinct.
- Recognize qualified/generic Rust and PHP declarations, distinguish nested Python/JavaScript/TypeScript symbols, and preserve Python division operators when hashing source.
- Refresh read-derived metrics after file reads, keep project selection and Atlas ordering deterministic, and return caller-owned project snapshots. Settings and project admission now report storage failures.
- Preserve JSON-RPC request IDs and explicit-null response semantics; report the IPC endpoint actually bound after a socket-path fallback.
- Reject overflowing read-stat totals and non-finite profiler metrics, handle nullable heatmap ranges and OTLP timestamps, and isolate profiler metadata snapshots.
- Make dashboard diff totals and filters agree with measured rows, show unknown ROI as unavailable, share grade thresholds, and distinguish patch headers from source lines.
- Make CLI doctor, init and trace summaries reflect failed checks, incomplete setup and uncaptured traces.

### Testing & Tooling
- Add backend and dashboard regression coverage for the fixes above; discover only actual `*-regression.mjs` guards and initialize portable scratch directories and dependency links on fresh checkouts.
- Include the dependency and per-file path-matching updates committed since 0.3.16. Align the private dashboard package version with the release.

---

## [0.3.16] - 2026-09-21

### Security
- **A credential fragment could survive oversized gateway-record sanitization (AI Gateway proxy)** — sanitizers cut bodies before masking, so a secret spanning a retained head/tail seam could be stored as an unrecognizable fragment. Bodies that may contain credential markers are now masked before truncation; marker-free traffic retains the existing no-copy fast path. Pinned by `TestSanitizeBodyRecordSeamDoesNotLeakCredentialFragments`.
- **A nesting-equivalent lock path could bypass guardrail ownership checks (core)** — `unlock_file` checked the exact key but deleted nesting-matched locks, letting an alias spelling remove another agent's lock. Ownership is now checked for every matched lock before any deletion; force unlock and expired-lock cleanup remain supported. Pinned by `TestUnlockFileForeignOwnerViaAliasSpelling`.

### Fixed
- **Proxy-traffic requests no longer imply unsupported project scoping (dashboard)** — `useProxyTraffic` now uses the server's actual `limit`/`detail` contract and a single `['proxy_traffic']` cache key. `ProxyRoutingView` continues to scope the returned records client-side. Pinned by `proxy-traffic-no-project-param-regression.mjs`.

### Tooling
- Cleared the repository's complete staticcheck finding set (23 findings), including missing package documentation, naming consistency, and redundant dead code, without changing runtime behavior.

---

## [0.3.15] - 2026-09-18

### Security
- **Any agent could release another agent's file lock, and read surfaces handed out the credential to do it (guardrails)** — `unlock_file` over IPC, MCP and HTTP removed a lock without checking who held it, and `owner_run_id` — the value an ownership check would verify — was published by `check_guardrail`, file health (including HTTP `/api/file/health`), `list_locks` and the HTTP/MCP `lock_file` conflict replies. `Engine.UnlockFile(path, ownerRunID) error` now returns `ErrNotLockOwner` when a live lock belongs to another run (IPC maps it to an error, HTTP to `403`; an empty `ownerRunID` keeps the legacy force path), and `owner_run_id` is withheld from every surface that reports on other agents' locks — the success reply of your own `lock_file` still returns it. Holder name, reason and expiry remain for diagnostics. Pinned by `internal/core/unlock_ownership_test.go`, `internal/ipc/unlock_ownership_test.go`, `internal/mcp/server_lockfile_test.go`, `internal/ipc/guardrail_credential_regression_test.go`, `internal/server/guardrail_credential_regression_test.go`, `TestCallTool_LockFileConflict_RedactsOwnerRunID`.

### Fixed & Hardened
- **Non-streaming Ollama and Gemini replies lost their text and token counts (AI Gateway proxy)** — the buffered-response analyzer recognized only OpenAI and Anthropic shapes, so `message.content`/`response`/`prompt_eval_count`/`eval_count` and `candidates[].content.parts`/`usageMetadata` were ignored and cost fell back to estimates. They are now extracted like their streaming twins. Pinned by `TestAnalyzeWirePayloads_OllamaNonStreamChat`, `TestAnalyzeWirePayloads_GeminiNonStreamGenerateContent`.
- **Re-storing a cached key evicted an unrelated live entry (AI Gateway proxy)** — replacing a resident key does not grow the cache, yet room was made anyway; a burst of identical concurrent requests (all miss, all store) shed up to N−1 live responses. Pinned by `internal/proxy/cache_replacement_eviction_test.go`, `internal/proxy/cache_replacement_gateway_test.go`.
- **`/api/health` advertised an IPC endpoint that was never bound (CLI)** — after a failed bind (`ipc: disabled`) the configured socket path was still reported; `socket_path` is now empty unless the daemon actually listens there. Pinned by `TestHealth_SocketPathOnlyWhenConfigured`.

### Performance
Measured on a 510-file workspace with an edit burst, dashboard, gateway (1.3 MB conversations) and transcript load: total daemon CPU −10–15% and final private memory −5 MB versus 0.3.14 plus the fixes above. The retention and storage changes matter most on long-running daemons with large databases, which that run did not model.
- **AST / indexing** — every save computed a whole-file LCS diff (plus a 64 KiB snippet) that nothing read; it is gone. Cached sources are inflated only when an emitted event needs a node body. The generic parser (Rust, Java, C#, C/C++, Kotlin, Dart, PHP, Ruby) stores byte ranges instead of an uncompressed body copy per node, which nested declarations duplicated outside the source budget. Files are hashed once and no longer `stat`-ed twice per indexing pass.
- **Engine** — concurrent dashboard metric fetches share one snapshot build (cache TTL 2s → 30s; invalidation stays generation-based and now includes retention pruning). Code Atlas is built without holding the AST lock, so edits no longer wait on it. A file's diff events are written in one transaction. The 5 Hz webhook-occupancy sampler runs only with `--debug-fs`, its sole reader.
- **Storage** — `GetFileReadStats` makes one scan instead of four full scans; the friction query no longer sorts `diff_snippet` through its window. Two redundant prefix indexes are dropped and two indexes are replaced by covering `(run_id, repo_name)` / `(repo_name, run_id)` indexes (index count unchanged; applied on first start). SQLite planner statistics are refreshed 10 minutes after start and every 6 hours instead of only on shutdown.
- **AI Gateway** — each request is decoded once with a typed decoder instead of two or three `map[string]any` decodes of the whole conversation (~2× faster, ~4× less memory in the benchmark). Stream captures and bodies are no longer copied in full to keep a 64 KiB record, Anthropic replies are decoded once, and the `sk-` secret pre-filter no longer fires on words like `task-`/`disk-`.
- **Ingest** — transcript lines decode only the keys the parser reads (~1.8× faster, half the memory per Claude Code line), `tool_result` lines no longer pass the pre-filter, and JSON session files that never yield events (Continue, Zed) are skipped.

### Changed
- **Retained gateway traffic text is capped** — records kept in memory for `/api/proxy/traffic` now hold at most 16 KiB of `assistant_reply`, `reasoning` and `system_prompt` and 4 KiB per tool-call `arguments` (head and tail kept, the gap marked). Run correlation and file attribution still see the full values. Gateway file-read rows store a 200-character intent instead of the whole reply.

### Testing & Tooling
- Behavior-preserving rewrites are pinned against the previous implementation: `TestSummarizeWireRequestMatchesLegacyWalk`, `TestSanitizeBodyBytesMatchesStringPath`, `TestDecodeJSONLRowMatchesFullDecode`; `FuzzHasOpenAIKeyCandidateIsSound` checks the secret pre-filter never rejects a regex match. New: `TestMetricsCacheCoalescesAndInvalidates`, `TestGetFileReadStats_SinglePassBeyondRecentCap`, `TestModelFrictionMatrix_SnippetJoinedAfterLimit`, `TestMigrateConvergesIndexes`, `TestHandleConn_WriteDeadlineReapsWedgedClient`, and benchmarks `BenchmarkRequestAnalysis`, `BenchmarkJSONLRowDecode`.

---

## [0.3.14] - 2026-09-15

### Security
- **DNS rebinding reached the unauthenticated API and WebSocket (HTTP server)** — the CORS same-origin shortcut and the WebSocket `checkOrigin` accepted any request whose `Origin` host equalled its `Host`, which is exactly what a page on `attacker.test:3444` re-resolved to 127.0.0.1 sends; with no token (the default) it could read telemetry and prompts, delete projects and rewrite settings. A `hostGuard` middleware now rejects (403) requests whose `Host` is not `localhost`, an IP literal, the configured bind host or a `WRONGTRACE_ALLOWED_HOSTS` entry whenever the daemon is loopback-bound or has no token, and both same-origin checks trust only an approved `Host`. Pinned by `internal/server/host_guard_regression_test.go`.
- **IPC and MCP `lock_file` silently stole another owner's lock (guardrails)** — the owner-conflict check lived only in the HTTP handler, so agent B could replace agent A's lock over MCP/IPC and get a success reply. `Engine.TryLockFile` now checks and writes atomically and returns `*LockConflictError`: IPC maps it to `-32602` with the existing lock in `data`, MCP to an `isError` tool result, HTTP keeps its 409 body; same-owner refresh, expired/owner-less takeover and HTTP `force` are preserved. Pinned by `TestCallTool_LockFile_RefusesToStealAnotherOwnersLock`, `TestTryLockFile_ExpiredAndAnonymousLocksAreTakeable`, `TestDispatch_LockFileConflictIsAnError`, `TestLockFileHTTP_ConflictRefreshAndForce`.
- **`/tmp/wrongtrace.sock` could be squatted by another local user (IPC, POSIX)** — the discovery symlink was removed and re-created with both errors ignored. It is now replaced only when it is a symlink owned by our uid, a stale socket owned by another user is refused, failures are logged, and `Stop` removes both the link and the socket actually bound. Pinned by `internal/ipc/discovery_link_unix_regression_test.go`.
- **`/api/health` disclosed diagnostics without authentication (HTTP server)** — `repo`, `socket_path` and `ws_clients` are now returned only to token-authorized callers, or to loopback callers when no token is configured; the liveness fields stay public. Pinned by `TestHealth_DiagnosticsOnlyForTrustedCallers`.

### Fixed & Hardened
- **Response cache served one endpoint's reply for another (AI Gateway proxy)** — the cache key covered provider, model, credential scope and body but not method, path, query or upstream, so Gemini `:countTokens` and `:generateContent` with the same body collided (the model lives in the path), as did `streamGenerateContent` with and without `?alt=sse` and two `X-Target-Upstream` hosts sharing the `CustomUpstream` label. `ComputeRequestKey` now binds the method, escaped forwarded path and real target URL as length-prefixed fields (hashed, never stored). Pinned by `TestCacheKey_BindsMethodPathQueryAndUpstream`, `TestComputeRequestKey_FieldsAreIsolated`.
- **Truncated streams were cached as complete 200s (AI Gateway proxy)** — a stream cut by an upstream reset or a client disconnect was stored for 24h and replayed on every identical request. Only a clean EOF with no client write failure is cached now, and the record carries `truncated: true`. Pinned by `TestStreaming_TruncatedStreamIsNotCached`.
- **Ollama NDJSON and Gemini `streamGenerateContent` were fully buffered (AI Gateway proxy)** — `/api/chat` and `/api/generate` stream by default without a `stream` field, so the client saw nothing until generation finished. NDJSON, Gemini JSON-array streams and Ollama requests with `stream` absent or `true` are relayed incrementally, and the analyzer reads NDJSON lines, Ollama token counts and Gemini candidates. Pinned by `TestStreaming_OllamaNDJSONRelayedIncrementally`, `TestStreaming_GeminiJSONArrayRelayedIncrementally`, `TestAnalyzeWirePayloads_NDJSONAndGeminiArray`.
- **Concurrent requests overshot the daily budget (AI Gateway quota)** — admission used the read-only `CheckSpend` while spend was recorded later in the async finalizer, so N parallel requests all passed. Admission now reserves the estimate atomically and finalize reconciles `actual − estimate`; unreachable upstreams, unreadable responses, cache hits and non-2xx responses refund the reservation (non-2xx responses are no longer charged). Pinned by `TestQuotaGate_ConcurrentRequestsReserveBudget`, `TestQuotaGate_ReservationRefundedOnFailure`.
- **Cache hits replayed masked, comma-joined headers (AI Gateway proxy)** — a hit replayed the record's masked header map, fusing two `Set-Cookie` values into one garbage cookie. A raw header clone (minus hop-by-hop, `Set-Cookie`, `Content-Length`) is stored for replay; the masked copy stays in the record. Pinned by `TestCacheHit_ReplaysRawUpstreamHeaders`.
- **Upstream JSON errors on streaming requests were relabelled `text/event-stream` (AI Gateway proxy)** — SSE headers now apply only to 2xx responses that are not JSON-framed. Pinned by `TestStreamingRequest_UpstreamJSONErrorKeepsContentType`.
- **Send-on-closed-channel panic when a handler outlived shutdown (AI Gateway proxy)** — `Server.Shutdown` calls `Proxy.Close()` even when the HTTP drain times out, and a late stream then panicked in `enqueueFinalize`. A mutex-guarded closed flag drops and counts late jobs, and `Close` is idempotent. Pinned by `TestFinalize_EnqueueAfterCloseDoesNotPanic`.
- **Upstream-error 502 records lost attribution and stored invalid JSON (AI Gateway proxy)** — the record omitted agent/project/task/run/session/stream fields and spliced a quoted Go error into a JSON literal. Attribution now mirrors the success path and the body is built with `json.Marshal`. Pinned by `TestUpstreamError_RecordCarriesAttributionAndValidJSON`; cache-hit payload analysis also moved off the request goroutine (`TestCacheHit_RecordContentsAfterDeferredAnalysis`).
- **Per-file queries merged files that merely share a name suffix (storage)** — the suffix arms were `'%' || path`, so `main.go` also matched `cmd/domain.go` (and a stored `a.go` answered `internal/data.go`) in `RecentEventsFiltered`, `SymbolHistory`, `FileModelActivity`, `GetFileReadStats` and `GetFileReadHeatmap`. Every arm is now anchored on `/` through one shared `pathMatchClause`, with a case-insensitive exact arm. Pinned by `TestAuditRound_PerFileSuffixMatchHasDirectoryBoundary`.
- **Model survival credited deletions to the wrong model (storage)** — `ModelComparison` grouped node lifecycles by `(signature, model)`, so a node ADDED by model-a and DELETED by model-b survived for a and was a phantom for b. The lifecycle is computed over all of a node's events and credited to its creating model. Pinned by `TestAuditRound_ModelComparisonAttributesNodeToCreator`.
- **Node stats merged same-named files and picked arbitrary rows on ties (storage, Code Atlas)** — `AllNodeStats` and the ROI deletion check keyed by signature, which embeds only the file's base name, so every `util.go` shared stats; the `event_time = MAX` re-join picked a random row on same-second ties. Grouping is now by `(file_path, node_signature)` with an `event_id` tiebreak (`NodeStatKey`/`LookupNodeStat`). Pinned by `TestAuditRound_NodeKeysIncludeFilePath`.
- **Friction totals were capped by the row limit (storage)** — `TotalCollisions`, edges, `CrossAgentRatio` and `TopFrictionPair` were counted from the `LIMIT`ed rows, so "Total Overwrites" never exceeded 200. Aggregates now come from an unlimited `GROUP BY`. Pinned by `TestAuditRound_FrictionAggregatesIgnoreLimit`.
- **`SymbolHistory` returned the oldest revisions (storage)** — it sorted ascending before `LIMIT`; the newest N are now selected and returned oldest-first. Pinned by `TestAuditRound_SymbolHistoryLimitKeepsNewest`.
- **One stale edit hid a live thrash burst (storage)** — `Thrashing` required `MAX−MIN ≤ 24h` across the whole lookback; it now scores each node by its densest rolling 24h window with a deterministic order. Pinned by `TestAuditRound_ThrashingUsesRollingWindow`.
- **Read/activity queries swallowed errors and returned partial data as success (storage)** — query, scan and `rows.Err()` failures now propagate from `GetFileReadStats`, `FileModelActivity`, `AllFileModelActivity`, `ModelFrictionMatrix` and `AllFilesHealth`; `FileModelActivity` is also deterministic (`MAX(provider)`, sorted). Pinned by `TestAuditRound_QueryErrorsPropagate`, `TestAuditRound_FileModelActivityIsDeterministic`.
- **Callers mutated the Code Atlas cache (core)** — `Atlas()` returned the cached snapshot with shared `Packages[i].Files` backing arrays, so one `include_symbols=false` request blanked symbols for everyone and raced. Callers get fresh slices. Pinned by `TestAtlas_CallerMutationDoesNotCorruptCache`.
- **Same-named projects resolved at random (core)** — `GetActiveProject`, `NewEngine` and the Atlas filter matched by name while ranging a map; the active project is now tracked by ID with a deterministic fallback. Pinned by `TestGetActiveProject_SameNameResolvesByTrackedID`, `TestResolveProjectRef_Deterministic`.
- **The watch root stayed on the first project after a switch (core)** — relative tool-path attribution and ignore scoping kept pointing at the old root. Pinned by `TestSwitchActiveProject_UpdatesWatchRoot`.
- **First edit of an unindexed file reported every declaration as ADDED (core)** — files over the 1MB indexer limit but under the 4/5MB live limits, non-active projects, post-switch and evicted files diffed against nothing. One shared 1MB parse limit (`maxParseFileBytes`) now applies, an existing file seen for the first time is baselined silently, and ADDED is emitted only for in-session re-creations or files born within the last two minutes. Pinned by `TestHandleFileChange_UnseenPreexistingFileBaselines` and siblings, `TestParseSizeLimitIsShared`.
- **Overlapping change events for one file duplicated Diff events (core)** — the read-snapshot → parse → store sequence is now serialized per path by a bounded keyed mutex, across live handling and indexing. Pinned by `TestHandleFileChange_ConcurrentSamePathEmitsOnce`.
- **A project switch let the old indexing job refill the cleared AST cache (core)** — the job is cancelled before `AST.Reset()`. Pinned by `TestSwitchActiveProject_CancelsPrimeJobBeforeReset`.
- **Cursor/Windsurf/Trae/Cline/Antigravity sessions leaked from sibling checkouts (agent sessions)** — the same base-name substring class fixed below for Claude Code; workspace URIs are now decoded and compared as paths and other logs use a boundary-aware match. Pinned by `TestScanAgentSessions_EditorAgentsMatchByPathBoundary`, `TestContentMentionsRoot_Boundaries`.
- **Goroutine leak and lock contention in the engine (core)** — each `SetWatcher` started a sampler that never exited (now stopped on replace and by the new idempotent `Engine.Close()`), WebSocket broadcasts JSON-encoded under the hub's write lock (now encoded unlocked, sent under the read lock), and `projects.json` was written under the registry lock that every guardrail check reads (now written outside it, latest snapshot wins). Pinned by `TestSetWatcher_SamplerStopsOnReplaceAndClose`, `TestHub_BroadcastMarshalsOutsideLock`, `TestProjectsIndexSave_DoesNotHoldRegistryLock`.
- **Kotlin and typed function declarations were invisible to the generic AST parser (AST engine)** — `parseGenericSource` is the only parse path for `.kt/.kts/.dart/.java/.cs/.c`, and its declaration switch knew nothing for Kotlin's `fun` keyword or the typed `Type name(args) {` shape, so a Kotlin file of top-level funs parsed to zero function nodes and function edits never emitted Diff events. A Kotlin-only `kotlinDecl` scan (modifier-tolerant; skips a balanced type-parameter list so `fun <T> id(` and `fun <T: Comparable<T>>compare(` keep their names; extension receivers kept; `fun interface X` is a class) and a `typedDeclName` shape match restricted to Java/C#/C/C++/Dart now run last. Pinned by `TestParseGenericSource_KotlinFunAndTypedDecls`, `TestParseGenericSource_KotlinGenericFunctions`.
- **Calls inside statement heads must not become declarations (AST engine)** — the typed-declaration match rejects statement keywords and any non-type token before the name, so `for (int i = 0; i < size(); i++) {`, `if (a && isValid(x)) {`, `return new Foo(x) {` and C# `using (var s = Open()) {` no longer overwrite the real `size`/`isValid` nodes. Pinned by `TestTypedDeclName_RejectsStatementHeads`, `TestParseGenericSource_CallInLoopHeadKeepsRealDeclaration`.
- **Rust lifetimes broke declaration body tracking (AST engine)** — the brace scanner treated `'` in `&'static str` as an unterminated char literal, so the body ran to end of file; for Rust `'` now opens a literal only for `'x'`, `'\n'`, `'\u{..}'`. Pinned by `TestParseGenericSource_RustLifetimeDoesNotOpenString`.
- **`.gitignore` negations and path patterns were ignored (watcher)** — `!` lines were read as ordinary patterns, so the whitelist idiom `/*` + `!/src` left nothing below the root watched; globs containing `/` or `**` (`docs/*.md`, `**/gen`) never matched; literals folded case while globs did not. Rules are now ordered last-match-wins with git anchoring and `**`, a directory a negation could re-include is never skipped, and case folding is uniform (insensitive on Windows/macOS). Note: an unanchored literal such as `src/gen` now matches only at the root, as in git. Pinned by `TestPathIgnored_GitignoreWhitelistNegation`, `TestPathIgnored_GitignoreSlashAndDoubleStarPatterns`, `TestPathIgnored_GitignoreCaseFoldingIsConsistent`.
- **Files created together with a new directory never reached the engine (watcher)** — `mkdir -p pkg/sub && write pkg/sub/a.go` (scaffolders, unzip, checkouts) raised events only for the directories. The new-directory walk now feeds existing files back through the normal debounce, and concurrent `HandleFileChange` calls are bounded by a CPU-sized semaphore during event storms. Pinned by `TestRun_FilesInsideNewDirectoryAreDelivered`, `TestRun_HandleFileChangeConcurrencyIsBounded`.
- **Cline/Aider transcripts replayed their whole history on every change (ingest)** — whole-file formats re-emitted every past event stamped `time.Now()`, which could pin unrelated edits to stale runs. The checkpoint now persists an emitted count (backward-compatible), only new events are sent, and Cline events use the message `ts`. Pinned by `TestProcessFile_ClineTaskEmitsOnlyNewMessages`, `TestProcessFile_AiderHistoryEmitsOnlyNewEdits`, `TestProcessFile_WholeFileBaselineAndLegacyCheckpointDoNotReplay`.
- **JSONL follower edge cases (ingest)** — a final record without a trailing newline was re-emitted on every poll (now committed once when it is valid JSON), a transcript replaced by a larger file resumed mid-line (a fingerprint of the bytes before the offset now restarts it at 0), and a UTF-8 BOM dropped the first record. Pinned by `TestParseJSONL_UnterminatedValidTailEmitsOnce`, `TestProcessFile_TranscriptReplacedByLargerRestartsAtZero`, `TestParseJSONL_UTF8BOMKeepsFirstRecord`.
- **IPC protocol and resource limits (IPC, MCP)** — IPC replied to JSON-RPC notifications and blank lines with stray `{"id":null}` frames (notifications are now dispatched without a reply); a >16MB line killed the MCP session and silently closed IPC connections (it is now drained and answered with `-32600`); IPC had no connection cap or idle deadline (now 256 connections and a 10-minute idle timeout reset on every read); MCP tool failures now return `isError: true` results per the MCP spec, with `-32602` for unknown tools. Pinned by `TestHandleConn_NotificationsAndBlankLinesGetNoReply`, `TestServeStdio_OversizedLineDoesNotEndSession`, `TestAcceptLoop_ConnectionCapRejectsExtra`, `TestHandleConn_IdleTimeout`.
- **Daemon shutdown raced resource teardown (CLI)** — supervised goroutines were not awaited before the deferred `store.Close`, SSE/WebSocket handlers never saw cancellation, and a second Ctrl+C was swallowed. Goroutines are now awaited with a 10s bound, requests inherit the daemon context via `Config.BaseContext`, `signal.Stop` restores force-exit, and `engine.Close()` runs before storage closes. Pinned by `TestNewHTTPServer_UsesConfiguredBaseContext`, `TestWaitTimeout_BoundsShutdownWait`.
- **CLI exit codes and output (CLI)** — runtime errors no longer dump the usage text, `trace` exits with the child's exit code and prints its banners to stderr (so `wrongtrace trace -- go test -json ./... | tool` works), and a duplicate `start` exits non-zero. Pinned by `cmd/wrongtrace/cli_exit_regression_test.go`, `TestSingleInstance_PreventDuplicate`.
- **Dashboard correctness and refresh cost (web)** — file history showed the oldest 40 revisions in "Newest first" (now always the newest window; hidden sparkline targets expand the list); the WebSocket coalescing window never widened past 250ms (now chosen from the previous window's rate); pruned or switched-away events lingered in the live feed (the `recent` cache is reset after prune, reconnect and project switch); gateway traffic covered only the server's default 25 rows, searched blanked bodies and exported empty payloads (now `limit=100`, metadata search, full-record export); IPC search now matches the fields summaries carry; and a project switch no longer refetches every query under the old project's keys first. Pinned by `web/scripts/file-history-window-regression.mjs` and `web/scripts/ws-coalesce-window-regression.mjs` (16 guards).

### Known Limitations
- On the generic (non-tree-sitter) parse path a signature is `kind:<file>::name` with no enclosing class, so same-named methods in different classes of one file (and C# overloads) share one node. Qualifying signatures would re-key all stored history, so it is deferred to a minor release.
- **Credential values survived URL-fragment and sibling-parameter sanitization into traffic records (AI Gateway proxy)** — `sanitizeURLForRecord` redacted credential parameters from `u.RawQuery` and re-emitted `u.String()`, but `url.Parse` splits a raw `#` into `u.Fragment` before the query, so the fragment was re-appended verbatim; and a redacted value could be smuggled back outside its own parameter (`?token=v&v` → `v=&token=%5Bredacted%5D`) since value redaction never touches sibling parameter names. A credential value living in either position — the OAuth implicit-flow shape (`#access_token=...`) or an adversarial echo of the redacted query value — therefore reached `ProxyTrafficRecord.TargetURL` intact. The fragment is client-side only (never forwarded upstream) and carries no diagnostic value for the record, so a redacting record now drops it entirely (`Fragment` and `RawFragment` — clearing one lets `String()` re-emit the escaped form), and every remaining verbatim occurrence of a ≥12-character redacted value is scrubbed from the encoded record (the same plausibility floor the fuzz oracle uses, so innocently short names and values are never rewritten). Discovered by `FuzzSanitizeURLForRecord` (corpus `testdata/fuzz/FuzzSanitizeURLForRecord/fe5f6a0c81d2638a` — `?token=...#...` → `?token=%5Bredacted%5D#...` — and `9e31e588a65947eb` — `?token=v&v` → `v=&token=%5Bredacted%5D`; both fail against a pre-fix checkout).
- **Session discovery counted sibling projects' Claude Code transcripts (agent sessions)** — `ScanAgentSessions` matched `~/.claude/projects` directories with `strings.Contains(dir, <base name>)`, but Claude names each directory after the project's FULL cwd (every non-alphanumeric character replaced by `-`, one directory per project cwd — `D:\Codebox\PROJECTS\WrongTrace` → `d--Codebox-PROJECTS-WrongTrace`). Any sibling path that merely contains the base name (`WrongTrace-docs`, `WrongTrace-v2`) satisfied the same substring, and its transcripts inflated this workspace's `discovered_sessions.claude_code`. The scan now matches the full dash-encoded cwd case-insensitively (real-world casing varies). Pinned by `internal/core/scan_agent_sessions_test.go`, which fails against a pre-fix checkout with the sibling's transcript counted (3 vs 2).

### Testing & Tooling
- **IPC `report_file_read` repo_name contract corrected in the changelog (IPC docs)** — the [0.3.12] entry still presented `f64535b`'s removed `-32602`-on-missing-`repo_name` guard as shipped behavior, telling integrators a payload the daemon deliberately accepts (empty `repo_name` forwarded for engine-side project inference) would be rejected; the entry now documents the removal and the current optional-`repo_name` contract. Pinned by `internal/ipc/changelog_repo_name_contract_test.go`, which fails if the falsified claim returns without a removal note — the live behavior half is pinned by `TestDispatchReportFileReadWithoutRepoNameIsAttributed`.
- **Web SSR guard harnesses silenced false React "unique key" warnings**: the guards' jsx-runtime shim delegates to `createElement`, whose legacy child validation flags the static JSX siblings the real jsx-runtime exempts — created elements are now marked pre-validated, dropping ~877 false warnings across 7 guards while all assertions stay green (`npm run regressions` 14/14).
- **CI had been red on every push since v0.3.13 (CI)** — the frontend job invoked `pnpm tsc --noEmit` on a runner that only provisions npm (`pnpm: command not found`); it now runs `npx --no-install tsc --noEmit`. The backend job failed `TestDetectProvider`, whose expectations had been fitted to a developer workstation: `internal/proxy` tests never isolated `WRONGTRACE_HOME`, so `RouteManager` loaded — and every `UpsertRoute` appended to — the real `~/.wrongtrace/proxy_routes.json`, where a previously saved `zai` route decided the match. A package `TestMain` now points `WRONGTRACE_HOME` at a temp directory and the test asserts the route it actually registers.

---

## [0.3.13] - 2026-09-13

### Fixed & Hardened
- **Upstream Query-String Fidelity (AI Gateway proxy)** — a regression introduced by `e5bb43f`:
  - That commit fixed a real bug: a query embedded in the configured upstream base (Gemini-style `?key=`) absorbed the forwarded path, so the provider was asked for `/` instead of `/v1/chat/completions`. But it merged the *caller's* query by splitting `r.URL.RawQuery` on `&`, handing those still wire-encoded components to `url.Values.Set`, and re-emitting with `Encode()`. `url.Values` stores decoded values and `Encode()` escapes them again, so every escape sequence the client had already encoded was encoded a second time: `%2F` reached the provider as `%252F` and `%25` as `%2525`. A `+`, which means a space on the wire, arrived as a literal `%2B`; `Set` rather than `Add` collapsed repeated parameters down to the last one; and `Encode()` sorted keys alphabetically, which invalidates pre-signed upstream URLs. Query-authenticated and filter-bearing requests therefore reached the provider carrying a silently different value than the agent sent, with no error anywhere to show it.
  - `ServeHTTP` and `relayCatalogRequest` now join the **raw** query strings, so the caller's bytes are forwarded verbatim while the base's own credential still lands in the query ahead of the path — keeping the win that commit was written for.
  - Covered by `internal/proxy/query_forwarding_test.go`, which drives the real gateway over HTTP and asserts byte-for-byte equality of the query the upstream receives, on both the inference path and the catalog relay. The percent-escape, `+`-semantics and repeated-parameter cases were each confirmed to fail against an unmodified pre-fix checkout in a throwaway worktree, so they pin the defect rather than merely passing after the fact; the companion case asserting the embedded credential survives and the forwarded path stays non-empty guards the *earlier* fix and is expected to pass on both sides.
- **`sanitizeURLForRecord` is now an explicitly record/log-only surface**: its redaction replaces every distinct credential with the same literal, so two upstreams differing *only* by their key sanitize to one identical string — safe for a traffic record, catastrophic as a cache key (one tenant's response served to another) or as a forwarded URL (the credential is simply gone). When it does redact, it re-emits through `url.Values.Encode()`, which is not byte-faithful: it sorts parameters and silently drops any whose value holds an invalid `%` escape. The contract is stated on the function and pinned by `TestSanitizeURLForRecord_RedactionCollidesDistinctCredentials` and `TestSanitizeURLForRecord_PinsRecordSurfaceSemantics`; the byte-faithful rule for *forwarded* traffic is enforced by the tests above, not by the compiler.
- **OTLP spans with an empty `spanId` are no longer silently dropped**: the per-span row-key scheme only produced a unique key when `spanId` was present, so a multi-span batch whose exporter omitted it collapsed every span of the trace onto the bare `traceId` key — and `InsertTrace`'s `ON CONFLICT(trace_id) DO NOTHING` then kept only the first row while `IngestOTLP` still counted and reported every span as accepted (`HTTP 200`, `count=N`, one row stored; protojson renders an explicitly-empty bytes field and an absent one as the same value, so real senders produce this shape). The trace-only shape now mints the missing per-span half (`traceId + randomID`), mirroring how an identity-less trace gets a minted `traceID`; pinned by `internal/profiler/otlp_empty_spanid_test.go`.
- **Profiler dashboard charts now follow the type filter**: the filter chips scoped the events badge and the traces table, but the latency timeline, the service breakdown and the charts-panel visibility were computed from the unfiltered trace list — clicking `errors` or `otlp` left the charts plotting traces the filter had excluded, including "No matching runtime traces found." rendered in the same panel as a chart of those very traces. Both chart memos and the panel gate now consume the filtered dataset; the KPI row remains the labeled global summary (overview-first), so its cards legitimately ignore the filter. Pinned by `web/scripts/profiler-filter-scope-regression.mjs` — the tenth standalone web guard (runs in CI via `npm run regressions`).
- **Copy buttons no longer crash or lie about success**: all five copy actions (RichDiffViewer, IPCTrafficView, LiveEventFeed, ProxyRoutingView, AgentSessionsView) called `navigator.clipboard.writeText()` unguarded and unawaited, then flashed "Copied" unconditionally — in any non-secure context (`navigator.clipboard` is undefined over plain HTTP on LAN addresses) the handler threw and the button silently died, and wherever the write rejected (Chrome refuses when the document loses focus) the UI reported success for a failed copy, leaving the rejection unhandled. A shared `copyToClipboard()` helper (secure-context guard, awaited write, catch-to-false) now backs all five, and "Copied" appears only on true success. Pinned by `web/scripts/clipboard-copy-failure-regression.mjs` (guard #11 of 14; runs in CI via `npm run regressions`).
- **POSIX-safe replayable cURL commands (AI Gateway)** — the copy-as-cURL action single-quotes the method, URL and every header (embedded quotes doubled) and preserves body escaping verbatim, so the copied command replays in a POSIX shell byte-faithfully instead of collapsing on the first embedded quote. Fix `1fcefff` first shipped in v0.3.11 without a changelog entry; recorded here with the release's guard sweep. Pinned by `web/scripts/curl-replay-quoting-regression.mjs` (guard #12 of 14; runs in CI via `npm run regressions`).
- **Per-session diff scoping (Agent Sessions)** — the WrongStack session view shows only the diffs of its own runs plus unattributed ones; a foreign run's diffs stay inside their own session, and the Claude session shows exactly its own run's set. Fix `e049cb4` first shipped in v0.3.12, whose reconstructed notes mentioned the session scoping only in passing. Pinned by `web/scripts/session-diffs-scope-regression.mjs` (guard #13 of 14; runs in CI via `npm run regressions`).
- **Gateway traffic scoped to the exact project identity** — scope `current` lists id-matched and unattributed traffic only, a sibling route slug sharing a prefix (`api` under project `api-v2`) no longer leaks into the view, and scope `all` still shows everything. Fix `ce0e35a` first shipped in v0.3.11 without a changelog entry. Pinned by `web/scripts/project-scope-sibling-leak-regression.mjs` (guard #14 of 14; runs in CI via `npm run regressions`).
- **The fourteen standalone web regression guards now run in CI**: a new `web/scripts/run-all.mjs` runner (exposed as `npm run regressions`) discovers every `web/scripts/*.mjs` guard, streams each guard's output with a hard 2-minute kill timeout, and fails on any non-zero exit; the frontend job now runs it alongside `npm run build`, so a guard regression can no longer land green behind a successful production build. Previously the guards ran only via a manual PowerShell one-liner.
- **Credential-Bearing Query Parameters Recorded in Plaintext (AI Gateway proxy)** — `isCredentialParam` folds `-` and `_` out of a parameter name and then matched the compound literal `apikey` rather than the bare noun, so any credential that ends in `key` without literally containing `apikey` returned false: `subscription-key`, `private_key` and `access_key` were written whole into `ProxyTrafficRecord.TargetURL`, into the proxy log, and into the `GET /` status echo driven by the client-controllable `X-Target-Upstream`. The function's own comment already advertised `subscriptionkey` as covered, and the sibling body/header predicate `isCredentialKey` already treated `private_key` as a credential — the two lists had drifted, which is precisely the failure a canonicalizing predicate exists to prevent. Matching the noun subsumes every `*key` spelling and cannot go stale when the next vendor variant appears. Blast radius is display-only by design: the predicate has exactly one caller, `sanitizeURLForRecord`, and forwarded requests keep the real URL, so query-authenticated providers are unaffected; the token-count exemption stays ordered before noun matching so `max_tokens` and friends remain readable. Pinned by `internal/proxy/credential_query_key_record_test.go` (`7341add`), which adds a drift guard against `isCredentialKey` and an end-to-end `ServeHTTP` assertion on the persisted record; confirmed to fail against an unmodified pre-fix checkout in a throwaway worktree.
- **Per-File Queries Treated `_` and `%` in Paths as Wildcards (storage)** — every per-file query in `internal/db/queries.go` built its `LIKE` pattern out of caller-supplied path or signature text (`"%"+normPath`, `'%' || ?`) with no metacharacter quoting and no `ESCAPE` clause anywhere in the file. In a `LIKE` pattern `_` matches any single character and `%` any run, so a query for `internal/svc/file_read.go` silently aggregated rows belonging to a sibling named `internal/svc/file-read.go`, and an asset path containing `%` (`assets/100%.png`) matched every `100….png`. Read counts, summed cost, model/provider breakdowns, recent reads, line heatmaps, `FileHealth` thrashing counts, `SymbolHistory` (path *and* signature arms) and `FileModelActivity` were wrong with no error to indicate it — and `_` is ordinary in source filenames, so this fires on everyday data rather than exotic input. `escapeLike` quotes `\`, `%` and `_` in a single non-overlapping pass for the arms where the caller value *is* the pattern, and those clauses now declare an escape character; the arms whose pattern is built from the **stored** column are quoted SQL-side after the existing backslash→slash normalization, so Windows paths still match. Equality arms and subject-position bindings are deliberately left raw — quoting a subject would make it never match — and the intended relative→absolute suffix matching is preserved. All fourteen `LIKE` arms are consistent: none carries an escape clause without a quoted value, which would be worse than the original bug for a path containing a backslash. Pinned by `internal/db/like_metacharacter_regression_test.go` (`626ab14`) through exported API only; fails against a pre-fix `HEAD` worktree with eight bug-shaped assertions including the reverse direction, and passes with a positive control that suffix matching still works.
- **An Entire Drive Collapsed Into One Package (Code Atlas)** — `resolvePackageScope` is written for **project-relative** paths: its `internal/`, `cmd/`, `packages/` and `web/` conventions all assume a repo root. But `Atlas()` falls back to the stored **absolute** path whenever no registered project contains the file, so the leading segment became the package identity — on Windows every directory on a drive merged into a single package keyed `C:/Users` with workspace `C:`, and on POSIX into `/home` with an empty workspace, silently merging distinct packages such as `internal/database`, `web/routes` and `cmd/server` into one node with no error to show it. Reachability is asserted by the repository's own test, which primes an absolute temp directory with no project registered. When the first segment is empty or a bare volume marker the scope is now the two deepest real directories, and the relative-path conventions (monorepo containers, `internal`/`cmd`/`pkg`, the `web` family, the two-level default) are untouched and pinned as unchanged. Pinned by `internal/core/atlas_absolute_scope_regression_test.go` (`98b9528`) at both Atlas level, driven through the exported `PrimeDirectory`/`Atlas` path, and unit level; it fails against a pre-fix `HEAD` worktree with package `/home` and an empty workspace, so the POSIX shape is demonstrated independently of this host's platform.
- **Credential values reached persisted request bodies through an enumerated name list (AI Gateway proxy)** — `isCredentialKey` decides what `maskJSONValue` redacts, and it enumerated vendor spellings instead of matching the credential noun: the exact switch held bare `key` and `private_key` while the fallback tested only a `_token` suffix plus `secret`/`password`/`credential`/`api_key`/`apikey`. So `subscription_key` (Azure's real form), `access_key`, `user_key`, `security_key`, `session_key`, `account_key`, `private-key` and `refresh-token` all returned false and their VALUES were written unredacted into traffic records and body previews. This is the masking path rather than the display-only record surface fixed in `7341add`, so the same class of list drift carried the stronger consequence. The noun is now matched as a whole name SEGMENT (`credentialNameSegments` splits on `-`, `_`, space and camelCase boundaries), ordered strictly after the token-count exemption switch. Segment matching — not a folded-name suffix test and not `Contains` — is deliberate and was reached by discarding both cheaper shapes: a suffix match on the folded name masked `monkey` and `turkey` and still missed `refresh-token`, a substring match would redact ordinary `keys`/`keyboard`, and over-redacting usage metadata was itself a separate shipped regression on this path (E2E caught `prompt_tokens` being masked). Plural counts are safe by construction rather than by a hand-coded singular/plural trick, since `max_tokens` segments to `tokens`, which is not the noun `token`. One asymmetry is pinned on purpose: a separator-less lowercase name such as `subscriptionkey` is a single segment and is therefore NOT masked here, only by `isCredentialParam` on the display surface — the only rule that would catch it here is the substring match that also swallows `keys`. `credQueryParamRe` was left untouched: the claim that it missed `subscription-key` was tested and **disproven**, because its bare `key` alternation carries no left boundary and already redacts that shape. Pinned by `internal/proxy/credential_key_body_masking_test.go` (`5367c33`) — key-family leak table, usage-metadata and look-alike preservation table, a two-directional drift guard against `isCredentialParam`, and a `maskJSONValue` case asserting field names survive while values redact. Copied unchanged into a throwaway pre-fix `HEAD` worktree it fails 14 predicate assertions, 4 drift-guard lines and 3 unmasked-credential lines, and the package passes under `-race`.

---

## [0.3.12] - 2026-09-07

_Tagged at `e5bb43f`; released without a changelog section, so the entries below were reconstructed from the commit record._

### Fixed & Hardened
- **Upstream Base + Path + Query Composition (`e5bb43f`)**: `ServeHTTP` and `relayCatalogRequest` concatenated the configured upstream base onto the forwarded path, so a base carrying its own query string (Gemini-style `?key=`) swallowed the path and the provider was asked for `/` instead of `/v1/chat/completions`. Both call sites now parse the base with `net/url` and write the path into its own component while keeping the embedded query in place. A regression this introduced is fixed in [0.3.13].
- **Gateway Response Cache and Route Matching (`067a612`, `512500d`)**: the response cache is bounded by LRU eviction and isolated by scope, so one caller's entries can neither evict nor stand in for another's; `MatchRoute` gained a path-segment boundary guard for its `/proxy/<slug>` form, provider resolution is pinned as deterministic, and `AllFileModelActivity` honours the row limit.
- **Model Registry Identity and Friction Determinism (`d7fac05`, `cd51960`)**: an empty model identity was treated as a wildcard match, so an unknown model could resolve against an entry that should not apply, and the provider index now stays in sync with catalog updates. `ModelFrictionMatrix` chose its top friction pair by luck when events shared a timestamp — the `LAG` window ordering gained an `event_id` tiebreaker and the edge set is sorted, so repeated runs agree.
- **TypeScript and JavaScript Extension Coverage (`4f60273`, `0404fb3`, `f686d77`, `7af4131`, `69d40bd`)**: `.mts` and `.cts` mapped to no language at all, so `Engine.Parse` returned early and those files were absent from the AST and the Code Atlas entirely; `DetectPrimaryLanguage` counted only `.ts`/`.tsx` and `.js`/`.jsx`, so an ESM/CJS-dominated workspace classified as "Generic" and `AddProject` stamped the wrong language label at registration. The same function's tie-break loop ranged over a map in randomized order, overriding its own precedence winner — now an ordered pass. Generic-language declaration bodies are measured with lexer state carried across lines.
- **OTLP Ingest Fidelity (`74bfd46`, `527bc1a`)**: every span attribute was persisted through `StringValue()`, which is empty for `intValue`, `doubleValue` and `boolValue`, so `http.status_code=404`, `cpu.usage_pct=77.5` and `feature.enabled=true` all landed as `""`. Rows were also keyed by the trace-wide `traceId` against the `runtime_traces.trace_id` primary key with a plain `INSERT`, and the resulting conflict was only logged while the span was still counted — so spans 2..N of any multi-span trace disappeared.
- **Atlas Project Scoping (`6a89daf`)**: the active-path probe and the per-snapshot filter tested containment with a bare `strings.HasPrefix`, so a sibling directory sharing a project's prefix (`<ws>/api-v2` under project root `<ws>/api`) passed both and leaked its files into the wrong project's Atlas with an absolute path.
- **Root-Anchored `.gitignore` Rules (`240973d`)**: `loadGitIgnorePatterns` kept the leading `/` of lines like `/generated/`, while `computePathIgnored` compares patterns against root-relative scoped paths that carry no leading slash — every comparison form required a slash the scoped path never has, so root-anchored rules (the `create-next-app` shape: `/.pnp`, `/out`, `/generated`) matched nothing and churn under those directories reached the engine.
- **Transcript Re-Ingestion After Cursor Restore (`f38b101`)**: a transcript that was truncated while being followed is re-ingested once the stored cursor is restored.
- **IPC Validation and Socket Lifecycle Bounds (`f64535b`, `fe63a06`)**: the `report_file_read` handler validated `file_path` but not `repo_name`. `f64535b` briefly rejected a missing `repo_name` with a clean JSON-RPC `-32602` instead of a raw constraint error, on the assumption that `file_read_events.repo_name` being declared `NOT NULL` made an empty value impossible — but `NOT NULL` rejects only NULL, and the store binds plain Go strings, so `''` stores cleanly. That guard has since been removed: `repo_name` is optional, and an empty value is forwarded so `Engine.RecordReadEvent` resolves the owning project (the active project first, then the project that owns the file path), which attributes more events correctly than rejecting them — the MCP `report_file_read` tool sends the same shape. The current contract is pinned by `TestDispatchReportFileReadWithoutRepoNameIsAttributed` (internal/ipc/socket_test.go). Socket lifecycle paths are now bounded (`fe63a06`).
- **Storage-Layer Robustness (`d00ae35`)**: DSN edge cases, `NULL` columns, unbounded limits and case-divergent guardrail paths are tolerated at the store boundary rather than relying on each caller to pre-sanitize.
- **Settings, Guardrail and MCP Surface Contracts (`69c3cf1`, `410c793`, `c66ad61`)**: `loadSettingsFromDisk` gained its nil guard, `UpdateSettings` persists `DBPath`/`SocketPath`, and `check_guardrail` reports its `lockReason`; guardrail lock TTL handling and the query-limit clamps were corrected; MCP `tools/list` input schemas are pinned and the history limit is clamped.
- **CLI, Report Export and Dashboard Scoping (`cc0d75b`, `79fafff`, `e049cb4`, `8f4c55a`)**: `init` no longer reports success for work that failed, hook installation resolves `gitdir` correctly inside a worktree, and export paths report failure instead of claiming success. Webhook URLs clear through a sentinel and the project index/switch regressions are pinned; agent-session listing is project-scoped, the Atlas symbol sort is stable, and free catalog prices are guarded.

### Documentation
- **`GET /api/health` now has a real specification** (`docs/api.md` §2.9). It
  previously appeared only as a one-line table row, and 0.3.11 added a
  `"service": "wrongtrace"` field that single-instance detection depends on —
  external tooling that probes for a running daemon should match on it rather
  than on a bare `200`, so it needed to be written down.
- **The row-limit ceiling is documented** (`docs/api.md` §2.0). Every `limit`
  query parameter is clamped at 1000 in the storage layer as of 0.3.11, so a
  caller asking for more silently receives less — undocumented, that reads as
  data loss rather than a contract.
- **README: two shipped MCP tools were missing** from both the capability
  summary and the tool list — `list_locks` and `get_file_diff_history`.
- **README: six implemented environment variables were undocumented.**
  `WRONGTRACE_HOME`, `WRONGTRACE_PORT`, and `WRONGTRACE_SOCKET` now have a
  configuration table next to the daemon startup section (flag →
  environment → platform default precedence); `WRONGTRACE_AST_MAX_SNAPSHOTS`
  and `WRONGTRACE_LOG_ALL_HTTP` (with its `WRONGTRACE_VERBOSE` alias) join the
  tuning table.

---

## [0.3.11] - 2026-09-04

### Fixed & Hardened
- **`/debug/fsnotify` Capture Buffer Integrity (`--debug-fs`)**:
  - `Watcher.FSNotifyLog` clamped its read window to the 4096-slot buffer capacity instead of the captured-event count and walked backward from the next-write ring head: before the buffer filled it returned unwritten zero-value entries (`seq=0`, empty path, zero timestamp), and once the buffer wrapped the oldest event was delivered last. The window now starts `n` slots behind the head and is clamped to the fill count, so the SSE drain streams exactly the captured events, oldest first, across the wrap boundary.
  - The SSE handler never seeded its dedup high-water mark from the initial drain, so the first 200 ms poll replayed the entire buffer a client had just received; and because the mark defaulted to 0, a client connecting on an empty buffer never received the first captured event (`seq 0`) at all. The handler now seeds `lastSeq` and a `seenAny` flag from the drain itself, keeping an empty drain from pre-marking `seq 0` as delivered.
  - Both defects are covered by deterministic regression tests: ring-window contract tests inject captured events directly (no kernel delivery), and an httptest-driven SSE test asserts every event is delivered exactly once across drain and poll.
- **IPC Traffic Inspector String Truncation**: oversized strings retained in the IPC traffic inspector (JSON-RPC params, results, and error messages) were truncated by raw byte count, so a cut landing inside a multi-byte UTF-8 rune persisted invalid UTF-8 — rendered as U+FFFD mojibake by `json.Marshal` and the dashboard. Truncation now backs off to the last rune boundary via a shared `truncateUTF8` helper; boundary-clean cuts stay byte-identical. Covered by deterministic regression tests for both the scalar-summary and error-message paths.
- **Git Hook Ownership (`wrongtrace hook` / `wrongtrace init`)**: `hook install` unconditionally overwrote `.git/hooks/post-commit`, silently destroying husky or custom user hooks — and `wrongtrace init` calls it, so onboarding could destroy existing hooks; `hook uninstall` removed whatever hook was present, foreign or not. Install and uninstall now refuse to touch a hook that does not carry the WrongTrace marker and stay idempotent on our own, and `init` surfaces the refusal instead of silently skipping. Covered by regression tests for foreign-hook refusal, idempotent re-install, and remove-ours/preserve-foreign uninstall semantics.
- **MCP `get_file_diff_history` Limit Clamp**: the tool forwarded the client-supplied `limit` to the engine sink unclamped — the HTTP surface bounds the identical input at `maxRecentEventsLimit = 1000` ("an unbounded value would let one request pin megabytes of records in memory") and the store only defaults `limit <= 0` to 50 — so a hallucinated `limit: 999999999` from an MCP agent reached `LIMIT ?` verbatim and materialized the whole `code_node_events` table into one stdio JSON-RPC response. Dispatch now clamps at `maxMCPHistoryLimit = 1000` (package-local constant mirroring the HTTP contract) while legitimate values pass through unchanged. Covered by regression tests for the clamp on both dispatch branches (file-scoped and repo-wide), passthrough of in-cap limits, and the at-cap/default boundaries (`internal/mcp/history_limit_test.go`).
- **Non-Deterministic LLM Gateway Provider Routing**: `DetectProvider`'s CustomUpstreams fallback scanned `for k := range p.providers`, and Go randomizes map iteration order — so a path matching two registered aliases (`openai` is a substring of `openai-compat`) resolved to a *different upstream on every request*: traffic split silently across two vendors, and the recorded provider name flipped between records for identical calls. The `default` sentinel was scanned the same way, letting any URL merely containing the word "default" reach the fallback ahead of a real alias. Resolution now walks a key order computed once at construction — longest alias first (most specific wins), alphabetical within a length so the order is total, `default` excluded because it is the explicit fallback rather than something to match inside a path. The alias label also stops using the deprecated `strings.Title` (which rendered `openrouter` as `Openrouter`). Covered by a regression test that resolves 200 times, since a single pass picks the right upstream by luck often enough to look green.
- **Secret Redaction Produced Invalid JSON**: the generic-secret pattern consumes the delimiters around a value (`\s*[:=]\s*` plus an optional quote on each side) in order to *find* it, but the whole match was replaced — throwing those delimiters away. A secret pasted into a prompt came out as `{"content":"PASSWORD= [REDACTED_SECRET]}`: the JSON string's own closing quote was eaten, and the gateway forwarded that malformed body to the provider, which rejected it. **The protection broke the very request it was protecting.** Only the captured value is rewritten now. Redaction was also not a fixed point — the placeholder is bracketed and the secret character class admits brackets, so the redactor matched its own output and dropped a trailing character on each pass. Found by fuzzing in under ten seconds; the failing input ships as a seed corpus. A companion table test pins that eight real credential shapes (AWS, GitHub, OpenAI, Anthropic, Google, DB URL, generic, private key) do not survive redaction — a regex that silently stopped matching would satisfy every fuzz property while leaking every key an agent pastes.
- **Model Prices Could Refund Quota and Break Every Endpoint**: `POST /api/models` and the models.dev sync fed prices into the registry with no validation. A *negative* rate produces a negative cost, and cost accumulates into the spend totals the budget guardrail checks — so a negative price **refunds quota**, turning the spend cap into something a caller can lift at will by registering one model. A *NaN or infinite* rate propagates into the computed cost, and `encoding/json` refuses to marshal a non-finite float — so one poisoned rate broke the response of every dashboard endpoint carrying a record priced with it, not merely the number it displayed. `Upsert` now normalizes both shapes to unpriced (0), which already falls back to the documented default estimate, and `CalculateCostDetailed` clamps its result so a `ModelInfo` built by any other path still cannot emit an unserializable or budget-refunding value. Both found by fuzzing; legitimate sub-cent per-million rates are pinned as untouched.
- **Row-Limit Ceiling Moved to the Store Boundary**: every limited query enforced only the *lower* bound (`limit <= 0` → a default) and left the upper one to its callers — while a comment in the file already assumed otherwise. That is the wrong place for it, because `RecentEventsFiltered` and `RecentTraces` preallocate their result slice at `cap=limit` **before reading a single row**: a caller that forgets to clamp does not get a slow query, it gets an out-of-memory abort. Callers did forget — `/api/profiler/traces`, `/api/profiler/hotspots`, and `/api/metrics/friction` shipped with no clamp at all. A single `clampLimit` helper now applies at each query so every entry point (HTTP, IPC, MCP, internal callers) inherits the ceiling, collapsing three ad-hoc clamps into one rule. Removing the ceiling makes the new test hang until the binary times out; a second test pins that the clamp does not cut into ordinary page sizes.
- **Spoofable Client IP (`middleware.RealIP`)**: chi's deprecated `RealIP` rewrites `r.RemoteAddr` from client-supplied `X-Forwarded-For` / `X-Real-IP` / `True-Client-IP` headers (GHSA-3fxj-6jh8-hvhx), and nothing terminates in front of this daemon to sanitize them — so any caller could forge the client IP that the request logger recorded and the gateway proxy stamped onto telemetry. Removed. Authentication never depended on `RemoteAddr`, so this was falsified data rather than an access bypass.
- **Single-Instance Probe Misdiagnosed Foreign Processes**: startup treated *any* HTTP 200 on `/api/health` as proof a WrongTrace daemon already held the port — but `{"ok":true,"status":"ok"}` is the most generic health shape there is, and an SPA dev server answers 200 on every path. An unrelated process holding the port therefore aborted startup with "wrongtrace daemon is already running", sending the operator hunting for a daemon that did not exist instead of the port conflict that did. `/api/health` now carries a `"service": "wrongtrace"` marker and the probe requires it. A false negative here is safe: the authoritative gate is the OS lock on `daemon.lock`, which a real second daemon cannot pass regardless of what the probe concludes.
- **Proxy Finalize Worker Could Kill the Daemon**: `finalizeWorker` ran wire analysis over upstream response bytes — arbitrary, untrusted input — with no `recover`, the only long-lived goroutine that did so; every component in `cmd/wrongtrace` is supervised precisely so one crash cannot end the process, and an unrecovered panic here bypassed all of it. `finalizeWG.Done()` was also called rather than deferred, so a panic left the counter stuck and hung `Close()` — and with it daemon shutdown — forever. Both fixed in `runFinalize`. Fuzzing the analyzer for 9.5M executions found no reachable panic, so this is defense in depth rather than a fix for a known crash; the fuzz target is kept so that stays true.
- **Daemon Supervision: Backoff and Cancellable Waits**: the HTTP listener, filesystem watcher, and core engine each ran a copy of the same restart loop with a fixed 1–2s delay — right for a transient fault, wrong for a permanent one: a port held by another process logged an identical "restarting in 2s" line roughly every two seconds, forever, burying every other line an operator needed. The shared supervisor now ramps to 30s and resets after a run that lasted long enough to count as healthy, so a component that worked for hours restarts promptly rather than at the cap. Every wait is context-aware, so shutdown no longer blocks for whatever sleep happened to be in flight — a precondition for adding backoff, not a separate cleanup. Verified by mutation: removing the ramp, restoring blocking sleeps, and making the reset unconditional each fail a specific test.

### Testing & Tooling
- **Fuzz targets across the untrusted-input surface** (~140M executions): the wire analyzer, prompt-token estimator, secret redactor, provider resolution, URL sanitizer, cost arithmetic, and the transcript parsing helpers (`runeSafeTruncate`, model-name normalization, agent detection). Failing inputs ship as seed corpora and run on every `go test`.
- **CI now runs staticcheck.** Neither `go vet` nor the race suite flags deprecated APIs, unreachable code, or dropped assignments — staticcheck is how the spoofable `middleware.RealIP` was found, along with two pieces of dead code and a test that computed an assertion and never checked it. `make lint` and `make test-race` mirror CI locally.

### Changed
- Removed `Watcher.httpMu`, a mutex that was never locked (`httpHandler` is written once in `New`, before the Watcher escapes to any other goroutine, and is read-only afterwards); the invariant is stated in a comment instead.

---

## [0.3.10] - 2026-08-29

### Added
- **File History Timeline panel (Code Atlas)**: git-style commit graph under the Atlas map showing every recorded mutation of a file across its lifetime. Bursts of AST events within 120s collapse into commit-like revisions (ADD/MOD/DEL badges, per-revision `+/-` deltas, model attribution, mutated-symbol counts, LOC-after); a chronological `+/-` sparkline gives the whole lifetime at a glance; nodes expand to per-symbol diffs. Vertical (newest-first, git-log style) and horizontal orientations, with a file picker that auto-follows the file selected on the map. Powered by the existing `GET /api/metrics/recent?file_path=` endpoint (≤1000 events) — no new backend surface.
- **`WRONGTRACE_PROXY_LOG` env knob**: set to `0`/`false` to silence `[PROXY]` lifecycle console logging without touching telemetry. Windows console writes are synchronous and can add milliseconds per line to the proxy request path.

### Performance
- **Proxy finalize pipeline moved off the request path**: wire analysis, run correlation, traffic persistence, quota accounting, and response-cache fill now run on a bounded background worker (queue cap 256, drops counted and logged) after the response bytes have been written and flushed to the client. The request path no longer decodes the full `messages` array (only `model`/`stream` — last-user-message intent is parsed once in the background) and no longer hashes the request body for cache keys unless the response cache is actually opted in. Server shutdown drains the queue so tail telemetry is not lost on restart.

---

## [0.3.9] - 2026-08-26

### Added
- **Deep Subagent Transcript Discovery (`WRONGTRACE_MAX_SCAN_DEPTH`)**:
  - Raised the transcript scan depth bound from five to eight directories below each watched root. WrongStack nests subagent transcripts at `sessions/<date>/<session>/subagents/<date>/<session>/` — six levels — which the old bound silently dropped entirely.
  - New env knob `WRONGTRACE_MAX_SCAN_DEPTH` (2–16) overrides the bound; dormant-directory tiering keeps deeper traversal near-free unless transcripts actually live there.
  - Measured worst case — every level-six directory freshly active, no tiering skip granted: ~18 ms per steady-state poll over a 40-project fixture, against a 25-second tick.
- **Optional Token Authentication (`WRONGTRACE_TOKEN`)**:
  - When set, every data-bearing surface (`/api/*` including WebSocket, `/proxy/*`, `/v1/traces`) requires `Authorization: Bearer <token>`, `X-WrongTrace-Token`, or `?token=`; comparisons are constant-time.
  - `GET /auth?token=<token>` mints an HttpOnly, SameSite=Lax session cookie backed by a per-process random nonce, so the browser dashboard authenticates without headers. `/api/health` and static dashboard files stay open for liveness probes and SPA loading.
  - Binding a non-loopback interface without a token logs a prominent startup warning instead of failing silently open.
- **Webhook HMAC Signatures (`WRONGTRACE_WEBHOOK_SECRET`)**:
  - Generic webhook deliveries now carry `X-WrongTrace-Signature: sha256=<hex HMAC-SHA256>` over the exact request body so receivers can verify authenticity.

### Fixed & Hardened
- **Silent Migration Failures Surfaced**:
  - `SwitchActiveProject` no longer swaps in a store that failed to open or migrate; it logs the failure and keeps serving the previous database rather than a half-applied schema.
  - Per-project registration (`AddProject`) and the offline `trace` command log `db.Open`, `Migrate`, and insert failures that were previously discarded with `_ =`.
- **Workspace Root Validation**:
  - Project registration refuses filesystem volume roots (`C:\`, `/`) and WrongTrace's own per-project database tree, preventing accidental full-volume indexing and ingest feedback loops.

### Changed
- Removed the dead `var _ = time.Second` import guard from the MCP server; deduplicated `.gitignore`.

---

## [0.3.8] - 2026-08-26

### Performance

CPU-bound and memory-bound work in the long-running daemon was profiled rather
than guessed at. Steady-state CPU was dominated by the transcript poll loop
re-enumerating every watched agent directory on every tick; resident memory was
dominated by the AST snapshot cache pinning the full source text of every
indexed file for the lifetime of the process. Both are addressed at the source.

- **Dormant-Directory Tiered Transcript Scanning**:
  - Replaced the `filepath.WalkDir` poll with a purpose-built traversal that reads directories unsorted, classifies entries by name before assembling a path, and takes file size/mtime from the directory entry instead of a separate `stat`.
  - Added per-directory tiering: a directory whose own mtime is unchanged and whose newest transcript has been untouched for 24 hours is skipped after a single `stat` instead of being fully enumerated, with a forced re-read every 20 polls. Creating, renaming, or removing an entry moves its directory's mtime, so discovery of new sessions keeps full cadence — only an in-place append to a day-old transcript is deferred.
  - Measured on a real workstation tree (28,879 files across 9,611 directories): steady-state poll **~260 ms → ~110 ms**, allocations **1.70 MB → 744 KB** per poll. Ingest output is byte-for-byte unchanged (verified over 8 polls: identical tool calls, read events, sessions, files parsed, and bytes parsed).
- **Compressed, Budgeted AST Source Cache**:
  - Cached file source is now DEFLATE-compressed and governed by a byte budget with LRU eviction (`WRONGTRACE_AST_CACHE_MB`, default 48 MiB; `0` disables source retention entirely).
  - Eviction is graceful: a snapshot that loses its source keeps its node map, so signature- and body-hash-level diffing stays exact and only the line-level `diff_snippet` degrades for long-cold files.
  - `ast.Diff` inflates each side at most once per call rather than per node.
  - Measured on this repository: retained source **4.47 MiB → 1.42 MiB**.
- **Paced Workspace Indexing**:
  - `PrimeDirectory` is bounded to a share of one core (`WRONGTRACE_INDEX_CPU`, default 50) by a duty-cycle pacer that actually sleeps. The previous `runtime.Gosched()` only offered the scheduler a switch and left a free core fully saturated during cold start.
  - The parse arena is returned to the OS once indexing completes.
- **Runtime Footprint Controls**:
  - `GOMAXPROCS` is capped at 4, `GOGC` lowered to 50, and the soft memory limit reduced from 1 GiB to 512 MiB. All three are overridable via `WRONGTRACE_MAX_PROCS`, `WRONGTRACE_GC_PERCENT`, and `WRONGTRACE_MEMORY_LIMIT_MB`.
  - Added a low-frequency idle scavenger that returns unused heap spans to the OS after bursts, skipped entirely unless there is a meaningful amount to reclaim.
  - Measured in isolation (same binary, tuning knobs on vs. off): peak RSS **71.2 MB → 57.0 MB**.
- **Memoized Watcher Ignore Decisions**:
  - `watcher.pathIgnored` results are cached in a bounded map. An editor save-burst or a dependency install replays the same paths through the filter thousands of times, and each miss previously cost four string allocations plus a `filepath.Match` against every `.gitignore` line.
  - `core.isIgnoredDir` no longer lowercases the settings pattern list once per directory judged; the lowercased set is built once and revalidated against the live patterns, so direct settings writes cannot serve a stale ignore list.
- **SQLite Pool Right-Sizing**:
  - `cache_size` is per connection, so the pool multiplied it. Reduced from 8 MiB across up to eight connections to 4 MiB across at most four, with `mmap_size` halved to 32 MiB and idle connections capped at two with a 2-minute idle timeout.
- **Adaptive Dashboard Refresh Coalescing**:
  - The WebSocket invalidation window now widens from 250 ms to 1 s under sustained traffic. A busy agent run previously triggered four full refresh storms per second, each re-running roughly eight queries and re-rendering the dashboard.
  - A hidden tab performs no fetches at all and issues a single catch-up refresh when brought forward.

- **Bounded In-Memory Retention Across Long-Lived Caches**:
  - `BumpCacheGen` now drops the Atlas, metrics, and recent-event maps outright instead of leaving multi-megabyte stale payloads resident until each key happens to be requested again.
  - The model alias cache is capped at 2,048 entries. Model IDs arrive from proxy traffic and can be attacker-controlled, so every version-stamped spelling was previously retained for the lifetime of the daemon.
  - The session-scan cache gained an explicit TTL constant and a 128-entry ceiling with eviction.
  - `SyncModelsDev` reads through a 64 MiB bounded reader instead of an unbounded `io.ReadAll`.
- **Bounded Diff Snippets**:
  - Persisted `diff_snippet` payloads are built through a bounded builder capped at 64 KiB with 3 lines of context, so a single large-file rewrite can no longer write an unbounded blob per event.
- **Ring-Buffered SSE Tail Capture**:
  - The streaming tail sample is retained in a fixed ring buffer that overwrites the oldest bytes, replacing a per-chunk re-shift of the entire tail and linearizing once when stream analysis begins.
- **Metadata-Only IPC Traffic Listing**:
  - `GET /api/ipc/traffic?detail=false` returns summary rows; `GET /api/ipc/traffic/{id}` fetches one bounded request/response pair on demand. The dashboard inspector now lists metadata and loads payloads only for the row a user expands.
  - Retained IPC records compact oversized JSON-RPC values into a scalar summary with an explicit byte count instead of pinning up to the protocol's 16 MiB frame limit.
- **Bounded Webhook Delivery Concurrency**:
  - Alert dispatch is capped at 16 concurrent deliveries and drops beyond that. A broken or slow endpoint could previously turn a burst of guardrail checks into an unbounded goroutine and request-body backlog.
- **HTTP Server Limits**:
  - Added an explicit 90-second idle timeout and a 1 MiB header ceiling to the embedded server.

### Added
- `GET /api/ipc/traffic/{id}` returns a single bounded IPC request/response record; `GET /api/ipc/traffic?detail=false` returns metadata-only rows.
- `ast.Engine.CachedSourceBytes` reports the compressed source currently retained across all snapshots.
- Regression tests covering append detection under directory-timestamp pruning, transcript discovery in already-walked directories, source round-trip through compression, LRU eviction order, and budget accounting across repeated rewrites.
- `BenchmarkPollOnce_SteadyState` and `BenchmarkWalkDirBaseline` pin the steady-state poll cost against a bare directory walk over the same tree.

### Known Limitations
- Transcripts nested more than five directories below a watched root are not ingested. On a WrongStack workspace this excludes `sessions/<date>/<session>/subagents/<date>/<session>/*.jsonl`. This bound predates this release and is unchanged by it; raising it increases scan cost proportionally.

---

## [0.3.7] - 2026-08-25

### Added
- **Confidence-Aware AI Code Attribution**:
  - Added path-scoped tool-operation correlation with persisted attribution source and confidence fields.
  - Concurrent agents targeting the same file now remain unattributed instead of assigning authorship to the last observed run.
- **Durable Incremental Transcript Cursors**:
  - Persisted JSONL offsets across daemon restarts, coalesced checkpoint writes, and forced a final checkpoint during graceful shutdown.

### Changed
- **Byte-Preserving Gateway Observation**:
  - Proxy observation is non-mutating by default. Secret redaction, quota blocking, OpenAI usage injection, and terminal-marker repair require `X-WrongTrace-Policy: enforce`.
  - Exact response caching is explicit via `X-WrongTrace-Cache: allow` and isolated by credential, project, agent, session, run, and query-auth scope.
- **Event-Driven Dashboard Refresh**:
  - Replaced high-frequency API polling with targeted WebSocket cache invalidation, retaining only slow safety polls for time-decaying health snapshots.
  - Lazy-loaded inactive Atlas, diff, session, profiler, gateway, and settings views; React Flow no longer participates in initial dashboard preload.
- **Truthful Model Semantics**:
  - Unknown models remain `unknown-model`; low-confidence attribution is excluded from inter-model friction analytics.

### Fixed
- **AST Identity and TypeScript Parsing**:
  - Switched TypeScript/TSX parsing to the native TSX grammar and qualified class methods to prevent same-name symbol collisions.
- **Streaming and Cache Telemetry**:
  - Retained final usage events from long SSE streams with bounded memory, measured full stream duration, preserved unique cache-hit traffic IDs, and stopped marking truncated streams as complete.
  - Bounded non-stream responses and sanitized stored prompt/header telemetry without mutating transparently relayed bytes.
- **Gateway Route Determinism**:
  - Most-specific dynamic routes now win consistently; route and settings files use owner-only permissions where supported.

### Security
- Rejected foreign browser origins before handlers execute, closing browser-driven CSRF/SSRF access to local proxy routes.
- Prevented response-cache reuse across credentials and query-authenticated providers, and masked secrets in stored telemetry and upstream URL headers.

### Performance
- Removed forced 15-minute memory scavenges and enabled the existing retention setting as low-frequency daily maintenance.
- Reduced the initial dashboard application chunk from 311.8 kB to 96.4 kB and removed React Flow from initial preload.
- Verified steady-state transcript polling at approximately 0.97 ms per 25-second interval on the benchmark fixture.

---

## [0.3.6] - 2026-08-25

### Added
- **Opt-in pprof Debug Profiler Listener**:
  - Integrated `server.StartDebugServer` with loopback pprof endpoints triggered via `WRONGTRACE_PPROF=1` (customizable via `WRONGTRACE_PPROF_ADDR`), keeping unauthenticated public API routes strictly free of profiling endpoints.
- **Cursor-Based Incremental Metrics Streaming**:
  - Implemented cursor pagination in React query `useRecentEvents` using `since` timestamps and client-side merge deduplication, reducing background serialization load from 500 rows to delta increments per poll.
  - Added in-memory generation & TTL cached results for `Engine.GetRecentEventsFiltered` (`recentCache`).

### Optimized & Hardened
- **Zero-Allocation String & Datetime Processing**:
  - Handled fixed SQLite datetime (`len=19`) and RFC3339 (`len=20`) layouts via instant zero-allocation integer parsing in `parseDBTime`.
  - Replaced runtime dynamic slice allocations in `resolvePackageScope` and `SessionWatcher` directory parsing with zero-allocation index splitting.
  - Pre-allocated static byte patterns across `internal/proxy/scanner.go` and `internal/ingest/analyzer.go` to eliminate runtime byte slice conversion allocations.
  - Added O(1) hash map `alwaysIgnoredMap` for rapid path ignore checks during recursive project traversals.
- **Gateway Proxy Streaming Assertion**:
  - Verified true incremental SSE stream chunk delivery before upstream completion with dedicated integration testing.
- **Dashboard UI & Shell Integration**:
  - Restored full dark mode application layout and CSS imports in embedded distribution bundle (`web/dist/index.html`).

---

## [0.3.5] - 2026-08-25

### Fixed & Hardened (Ingest Resiliency, Concurrency, Security & High-Performance CPU Optimization)
- **High-Efficiency AST Diffing & No-Op Save Bypass**:
  - Implemented 0ns hash-equality bypass (`prev.Hash == next.Hash`) in `ast.Diff`, eliminating redundant line-diff splits and LCS matrix calculations for unchanged file states.
  - Added fast SHA-256 pre-check in `Engine.HandleFileChange` to skip full Tree-sitter AST parsing and AST diffing completely when files are touched without content modifications.
- **Session Transcript Watcher & Re-Parse Cascade Prevention**:
  - Replaced random eviction in `SessionWatcher.PollOnce` with structured `fileState` tracking (`offset`, `size`, `modTime`), eliminating catastrophic polling cascades where thousands of transcript files were re-read and parsed from offset 0.
- **Zero-Allocation Rune Truncation & String Slicing**:
  - Refactored `runeSafeTruncate` in both `internal/ingest` and `internal/proxy` to use UTF-8 range index counting, eliminating large `[]rune` array heap allocations on prompt and transcript inspection paths.
- **Precomputed Symbol Signatures & Parser Throughput**:
  - Cached lexical symbol signatures inside `FileSnapshot.sortedSigs` during snapshot creation, converting repeated signature sorting into instant O(1) slice access across Code Atlas and AST diffing.
  - Added snapshot hash verification to `PrimeDirectory` to skip Tree-sitter grammar parsing for already-indexed files.
- **Fast-Path SQLite Datetime Parsing**:
  - Optimized `parseDBTime` with length-based branch switching for standard SQLite datetime (`len=19`) and RFC3339 (`len=20`), avoiding layout array scans across high-volume analytical records.
- **Ingest: Read Events Deduplication & Mid-Write Resiliency**:
  - Derived `ReadID` from session directory + line byte offset to eliminate primary key collisions on `file_read_events`.
  - Incremental JSONL parser now only commits offsets through the last newline, preventing event loss on partial mid-write reads.
- **Proxy: Streaming Cache & Body Validation**:
  - Unified cache lookup and store keys on the final forwarded body to ensure cache hits for streaming traffic.
  - Rejected bodies over 32 MiB with `413 Request Entity Too Large` instead of silent truncation.
  - Streamlined SSE stream handling by removing redundant multi-megabyte JSON unmarshaling attempts on raw event-stream buffers.
- **Security & Concurrency Hardening**:
  - Daemon binds `127.0.0.1` by default with loopback CORS and origin-restricted WebSockets to prevent telemetry exfiltration.
  - Enforced single-instance daemon exclusivity via OS-level `LockFileEx` (Windows) / `flock` (POSIX).
  - Snapshot active repo name under `lockMu` to eliminate data races during project switching.
  - Moved filesystem directory scans outside `lockMu` in project operations (`UpdateProject`, `RescanProject`, `RescanAllProjects`) to eliminate latency stalls on synchronous IPC guardrails.
  - Fixed database migration error handling and atomic multi-table deletions in `ClearStale`.
  - Widened profiler trace IDs to 128 bits to eliminate primary key collisions.

### Changed
- `go.mod`: Cleaned and verified direct dependency labels.

---

## [0.3.4] - 2026-08-25

### Fixed & Hardened (Full-Stack Concurrency, Memory & Performance)
- **High-Efficiency AST Diffing & No-Op Save Bypass**:
  - Implemented 0ns hash-equality bypass (`prev.Hash == next.Hash`) in `ast.Diff`, eliminating redundant line-diff splits and LCS matrix calculations for unchanged file states.
  - Added fast SHA-256 pre-check in `Engine.HandleFileChange` to skip full Tree-sitter AST parsing and AST diffing completely when files are touched without content modifications.
- **Session Transcript Watcher & Re-Parse Cascade Prevention**:
  - Replaced random eviction in `SessionWatcher.PollOnce` with structured `fileState` tracking (`offset`, `size`, `modTime`), eliminating catastrophic polling cascades where thousands of transcript files were re-read and parsed from offset 0.
- **Zero-Allocation Rune Truncation & String Slicing**:
  - Refactored `runeSafeTruncate` in both `internal/ingest` and `internal/proxy` to use UTF-8 range index counting, eliminating large `[]rune` array heap allocations on prompt and transcript inspection paths.
- **Precomputed Symbol Signatures & Parser Throughput**:
  - Cached lexical symbol signatures inside `FileSnapshot.sortedSigs` during snapshot creation, converting repeated signature sorting into instant O(1) slice access across Code Atlas and AST diffing.
  - Added snapshot hash verification to `PrimeDirectory` to skip Tree-sitter grammar parsing for already-indexed files.
- **Fast-Path SQLite Datetime Parsing**:
  - Optimized `parseDBTime` with length-based branch switching for standard SQLite datetime (`len=19`) and RFC3339 (`len=20`), avoiding layout array scans across high-volume analytical records.
- **Thread-Safe Store Access & Race Condition Elimination**:
  - Replaced direct `e.cfg.Store` accesses in `ReportRun`, `VacuumDB`, and `ClearStale` with thread-safe `e.Store()` accessor, eliminating data race conditions and nil pointer dereference risks during concurrent project switching (`SwitchActiveProject`).
- **Guardrail Lock Contention & Deadlock Prevention**:
  - Implemented `isFileLockedUnlocked` internal lock evaluation to avoid duplicate lock acquisitions and eliminate lock contention between `CheckGuardrail` and `FileHealth`.
- **Global Quota Limiter Budget Enforcement**:
  - Fixed budget tracking in `QuotaLimiter` (`CheckSpend`, `CheckAndRecordSpend`, and `RecordSpend`) to accurately account for the `"global"` daily spend limit across distinct agents and projects without isolation leaks.
- **AI Gateway Cache Savings Accounting & Streaming Optimization**:
  - Fixed `ResponseCache.Stats()` to accumulate and accurately report `totalSaved` USD upon LRU cache hits.
  - Streamlined SSE stream handling in gateway proxy by removing redundant multi-megabyte JSON unmarshaling attempts on raw event-stream buffers.
- **Dashboard WebSocket Debounce & Memory Leak Fix**:
  - Refactored `useEffect` debounce mechanism in `web/src/pages/Dashboard.tsx` with stable reference map (`refetchMapRef`), eliminating debounce timer leaks, stale closures, and render churn during high-frequency WebSocket event bursts.
- **Comprehensive Test Suite & High Statement Coverage**:
  - Added end-to-end unit and integration tests across CLI commands, JSON-RPC IPC methods, QuotaLimiter, ResponseCache, and Guardrail lifecycles, ensuring reliable stability.

---

## [0.3.3] - 2026-08-24

### Fixed & Hardened (Memory, CPU & System Stability)
- **SQLite Memory Over-Allocation & GC Thrashing Elimination**:
  - Tuned SQLite connection pool pragmas from excessive 64 MiB page cache per connection (`cache_size(-65536)`) and 32 connections (which allocated up to 2 GB RAM, triggering intense Go GC CPU thrashing against the 256MB soft limit) down to a lean 8 MiB per connection (`cache_size(-8192)`), bounded max connection pool (`2..8` connections), and reduced `mmap_size` (64 MiB).
- **Regex Compilation Hoisting & Hot-Path CPU Optimization**:
  - Hoisted all runtime `regexp.MustCompile` calls in hot request/transcript processing paths (`internal/proxy/analyzer.go` and `internal/ingest/analyzer.go`) to package-level singleton variables, eliminating per-request regex compilation overhead and heap allocations.
- **Zero-Creep Ring Buffer Memory Management**:
  - Replaced re-slicing with in-place `copy-shift` ring buffers for IPC traffic (`ipcTraffic`) and gateway wire traffic logs (`trafficLog`), allowing the Go Garbage Collector to immediately release old payload objects from memory.
- **Database Hot-Swap & Project Switching Thread-Safety**:
  - Protected all database store accesses in `Engine`, `Metrics`, `Atlas`, `FileHealth`, and telemetry recording with synchronized `e.Store()` and nil-store guards.
  - Eliminated concurrent query collisions on SQLite during project activation (`SwitchActiveProject`).
- **SSE Stream Wire Parser Crash Protection**:
  - Replaced unsafe type assertions (`chunk["index"].(float64)`, `cb["id"].(string)`) in Anthropic/OpenAI wire payload analyzers (`internal/proxy/analyzer.go`) with safe comma-ok type assertions, preventing nil interface conversion panics.
- **Unbounded Memory & Session Map Leak Prevention**:
  - Added strict capacity ceiling (250 entries) and LRU eviction for in-memory gateway session tracking (`p.sessions`) in `GatewayProxy`.
  - Capped maximum streamed SSE payload capture buffer (`capturedBuffer`) at 1 MB to prevent heap ballooning on massive LLM token generations.
  - Capped proxy request body ingestion at 32 MB to guard against OOM payloads.
- **Query Timeout Guarantees**:
  - Enforced `s.withTimeout()` across analytical queries (`Thrashing`, `ModelComparison`, `FileHealth`, `AllFilesHealth`, `AllNodeStats`, `RecentTraces`, `ProfilerHotspots`, `ProfilerOverview`), eliminating indefinite connection lockups.
- **Full JSON-RPC IPC Method Compatibility & POSIX Resilience**:
  - Implemented complete method coverage and flexible parameter mapping for `telemetry/report_file_read` (`report_file_read`), `check_guardrail` (`guardrail/check`), `report_telemetry`, `lock_file` (`guardrail/lock`), `unlock_file` (`guardrail/unlock`), `list_locks`, `atlas` (`get_atlas`), `get_file_read_stats`, `get_file_diff_history`, and introspection (`rpc.discover`, `system.listMethods`), eliminating all `-32601 method not found` errors from WrongStack, MCP clients, and autonomous agent probes.
  - Added Darwin/Linux `sockaddr_un.sun_path` length bounds (104 bytes on macOS, 108 bytes on Linux) with automatic `/tmp` fallback to prevent socket creation failures on systems with long home/temp directories.
  - Automatically established `/tmp/wrongtrace.sock` symlinks on POSIX for seamless dual-path agent discovery (`~/.wrongtrace/wrongtrace.sock` $\leftrightarrow$ `/tmp/wrongtrace.sock`).

---

## [0.3.2] - 2026-08-24

### Fixed
- **Committed Web Dist Placeholder Invariant**:
  - Restored clean placeholder UI in `web/dist/index.html` to satisfy `TestCommittedDistIndexIsPlaceholder` and clean-clone embed guarantees without gitignored assets.
- **CI Dependency Parity**:
  - Synchronized `web/package-lock.json` with `web/package.json` for strict `npm ci` execution.

---

## [0.3.1] - 2026-08-24

### Added
- **Live Windows Named Pipe & IPC Inspector (`\\.\pipe\wrongtrace`)**:
  - Real-time JSON-RPC interaction inspector (`IPCTrafficView.tsx`) directly embedded in the Live Feed and Agent Sessions views, displaying incoming request payloads, returned daemon outputs, duration latency in milliseconds, and one-click JSON clipboard copying.
  - Added `RecordIPCTraffic` on `Engine` with WebSocket streaming (`ipc_traffic`) and `GET /api/ipc/traffic` endpoint.
- **Enhanced Universal Agent Observability & WrongStack API Standards**:
  - `GET /api/symbol/history`: Free-form signature querying (`?signature=foo()`, `?name=foo`), case-insensitive suffix/substring matching, whole-file symbol history mode (`?file_path=...`), and AST kind documentation.
  - `GET /api/events/recent`: Robust `since` timestamp parser supporting ISO 8601, RFC 3339 (`2026-08-24T18:00:00Z`), DateTime, and Unix epoch formats; unforced repo scoping.
  - `GET /api/atlas`: Monorepo payload optimization via `?summary=true` (compact directory metrics without file arrays), `?include_symbols=false` (files with health scores, stripped AST trees), and standard `limit` & `offset` pagination.
  - `GET /api/files/activity`: Official `file_path` primary parameter, sorted by `last_activity_at DESC`.
  - `POST /api/guardrail/lock`: 409 Conflict detection and response when a file is actively locked by another agent/owner; override via `"force": true`.
  - Standardized JSON error response format (`{"error": "...", "message": "..."}`) for 404, 405, and API errors.

### Fixed
- **IPC Client Disconnect Error Log Filtering**:
  - Added `isClientDisconnect` check in socket handler to cleanly recognize benign client connection closes (`The pipe is being closed`, `net.ErrClosed`, `io.EOF`) on Windows named pipes without logging false error messages.
- **Port Stability in Dev Runners**:
  - Fixed port drift in `dev.ps1` and `dev.sh` by binding dashboard to `:8000` and daemon to `:8001` with proper environment cleanup on exit.

---

## [0.3.0] - 2026-08-24

### Added
- **Inter-Agent Friction & Cross-Thrashing Matrix ("Who Broke Whose Code?")**:
  - Implemented deep causality tracking via SQLite window functions (`LAG(...) OVER PARTITION BY file_path, node_signature ORDER BY event_time`) identifying the original author model and subsequent overwriting or deleting models.
  - Interactive **Collision Heatmap Grid** visualizing cross-model overwrite frequencies and deleted LOC volumes.
  - Real-time **Inter-Agent Overwrites Stream** displaying time-delta durations ($\Delta T$), action pills (`MODIFIED` / `DELETED`), and expandable syntax-highlighted Rich Diff code snippets.
  - Multi-mode filtering: All Events, Cross-Model Collisions Only (`⚔️`), and Self-Thrashing Loops (`🔄`).
  - Added `/api/metrics/friction` and `/api/metrics/cross-thrash` endpoints.
- **Next-Gen Code Atlas Architecture**:
  - **Immersive Fullscreen Mode**: Added full-viewport interactive canvas mode with smooth transitions and `Escape` key shortcut.
  - **Intelligent Smooth Auto-Arranger (`FlowAutoArranger`)**: Automatic viewport framing and smooth centering animation (`fitView({ duration: 500, padding: 0.25 })`) across package/file/symbol drilldowns and layout switches (`Orbit`, `Tree`, `Grid`).
  - **Visual Color Palette Modes**: Seamlessly toggle between Hierarchy Palette (architecture-coded), Health Heatmap (score-based), and Churn Velocity.
  - **Global Quick Search Keyboard Shortcut**: `/` and `Ctrl+K` for instant AST symbol filtering.
  - **Tabbed Multi-Inspector Drawer**: Organized into Architecture Metrics, AST Symbol Evolution Timeline, and Context Reads / Model Activity breakdown.
- **Model Intelligence & Code Durability Matrix**:
  - Unified table evaluating AI model performance: Quality Tiers (S/A/B/C), 14-Day Code Survival Rate %, True Token ROI ($/survived node), context read volume, and net code longevity.
- **AST Symbol Evolution & Lineage API**:
  - Added `/api/symbol/history`, `/api/symbols/history`, `/api/node/history`, and `/api/nodes/history` routes providing full chronological revision history for any AST node.
  - Added `/api/files/activity` and `/api/file/activity` for per-model file read vs write volume breakdown.

### Fixed
- **AST Parser Multi-Line Diffing Precision**:
  - Resolved single-line diff counting where `normalizeForHash` collapsed newlines into single spaces before assigning to `Node.Body`. `Node.Body` now preserves original multi-line formatting while computing normalized SHA-256 hashes, producing exact `+AddedLines / -DeletedLines` line counts.
- **Diff Inspector Height & Viewport Layout**:
  - Removed restrictive fixed height boundaries on the diff viewer panel, allowing seamless full-page code expansion with sticky timeline navigation.

---

## [0.2.2] - 2026-08-24

### Changed
- **Unified Port 8000 Architecture**: Migrated default HTTP/API/Dashboard entrypoint to port `8000`. Cleaned up legacy `5173` port references across Vite dev server, dev runners (`dev.ps1`, `dev.sh`), and proxy components.
- **High-Signal Focused Console Logging**: Console output now filters noisy background API/polling requests (`/api/*`, health checks) by default while keeping AI Proxy completions and errors active. Full verbose logging remains accessible via `WRONGTRACE_LOG_ALL_HTTP=1`.

### Added
- **Internal Request ID Tagging (`px-xxxx`)**: Every AI proxy request is assigned a unique internal correlation ID stamped on every log line (`[PROXY] [px-xxxx] -> ...`, `[PROXY] [px-xxxx] <- ...`). The ID matches the persisted SQLite traffic ID and UI record for instant multi-agent correlation.
- **PowerShell Real-time Telemetry Feed**: Integrated a colorized live request and proxy log streamer directly into `dev.ps1`.

---

## [0.2.1] - 2026-08-24

### Fixed
- **Ignore-Rule Scoping (watcher + engine)**: Ignore rules are now matched against paths *relative to* the watched root, in both `watcher.pathIgnored` and `Engine.shouldSkip`. Previously the whole absolute path was inspected, so a checkout living under an ancestor named like an ignore entry (`/tmp/...`, `~/build/...`, `C:\bin\...`) matched at its own root: the watcher registered nothing and the engine dropped every file change, so no code events were ever emitted. `core.Config` gains `WatchDir` (back-filled by `PrimeDirectory`) to carry that root.
- **Guardrail Lock Path Folding**: Lock bookkeeping folded separators with `filepath.ToSlash`, a no-op outside Windows, so a lock taken as `internal\core\engine.go` became one opaque segment that matched nothing, not even itself under a different spelling. Both separator styles are now folded explicitly.
- **Thread-Safe Store Access**: `Engine.Store()` is guarded by an `RWMutex` and `profiler.Collector` reaches the store through a `GetStore` callback, removing the data race between the daemon's rebuild path and metric collection.
- **Quota Check Separation**: Split read-only validation (`QuotaLimiter.CheckSpend`) from the mutating `CheckAndRecordSpend`, so a rejected request no longer consumes budget.
- **Proxy Response Header Ordering**: Response headers are written before body streaming begins, fixing dropped headers on streamed completions.
- **Guardrail Lock Reasons**: `lockedFiles` now carries the lock reason (`map[string]string`) so blocked agents are told *why* a file is locked.
- **MCP Guardrail Lock Enforcement**: Integrated file lock checks directly into MCP `check_guardrail` handler so locked files are blocked for agents using MCP.
- **Dynamic Proxy Route Boundary Matching**: Fixed `MatchRoute` prefix matching to enforce strict path boundaries, preventing false prefix matches like `/proxy/zaix` against `/proxy/zai`.
- **Active Node Resurrection Status**: Fixed SQL queries to accurately compute active node lifecycles when code nodes are deleted and subsequently restored.
- **Wasted Spend Zero-Division Guard**: Safeguarded dashboard metrics against negative or miscalculated wasted spend for read-only / inspection models.
- **Dist Placeholder CI Invariant**: Restored the committed `web/dist/index.html` placeholder UI so fresh clones satisfy `//go:embed all:web/dist` without the gitignored `/assets/*` bundles. `TestCommittedDistIndexIsPlaceholder` now enforces this in CI instead of review discipline.

---

## [0.2.0] - 2026-08-23

### Added
- **Flagship Ecosystem Integration**: Native deep telemetry, project auto-discovery, and IPC link for **[WrongStack](https://github.com/wrongstack/wrongstack)**.
- **Universal Multi-Agent Ingestion Engine**: Zero-config auto-discovery and log parsing for 20+ contemporary coding agents including:
  - Google Antigravity & Gemini CLI
  - Claude Code (Anthropic)
  - Cursor (Anysphere)
  - Windsurf (Codeium)
  - Cline & Roo Code
  - MiniMax Code (`minimax-text-01`, `abab6.5s`)
  - Kimi Code (`kimi-k2`, `moonshot-v1-128k`)
  - Replit Agent
  - Zed AI
  - ZCode & GLM (Zhipu AI)
  - Devin (Cognition)
  - Trae (ByteDance)
  - Goose (Block / Square)
  - OpenHands (All-Hands AI)
  - GitHub Copilot
  - Aider
  - Continue.dev
- **Multi-Project Workspace Support**: Multi-workspace management with project auto-detection, isolated SQLite databases (`projects.json`), and instant workspace switching in the dashboard.
- **Interactive Code Atlas**: Graph visualization for packages, modules, and file health scores.
- **Transparent AI Gateway**: Reverse proxy with live token composition tracking, reasoning token (`<think>`) parsing, prompt cache savings calculation, and boundary-safe route matching.
- **OpenTelemetry (OTLP) Ingest**: Support for OTLP traces on `/v1/traces`, calculating P50, P90, P99 runtime latency and memory metrics.
- **File Read Heatmap & Token Telemetry**: Line-level file read tracking correlating agent file reads with token spend and cache hit ratios (`report_file_read`, `get_file_read_stats`).
- **One-Command Setup CLI (`wrongtrace init`)**:
  - Automatically provisions `.mcp.json`, `CLAUDE.md`, `AGENTS.md`, `.cursorrules`, and `.git/hooks/post-commit`.
- **Enhanced Model Context Protocol (MCP) Server**:
  - Implemented `check_guardrail` tool enforcing file locks, health scores, fragility checks, and recommendations.
  - Implemented `lock_file` and `unlock_file` for collaborative multi-agent safety with case-insensitive and suffix-matched path normalization.
  - Implemented `get_file_health_score`, `report_telemetry`, `report_file_read`, and `get_file_read_stats`.
- **Dynamic Real Model Name Extraction**:
  - Replaced hardcoded fallback model assumptions with dynamic regex and JSON extraction from Antigravity `<USER_SETTINGS_CHANGE>`, subagent tool arguments (`invoke_subagent`), and prompt headers.
- **Live 2025/2026 Model Registry & Pricing Seed**:
  - Synced pricing and context windows for Gemini 3.7 Flash, Gemini 2.5 Pro, Claude 3.7 Sonnet, DeepSeek R1, GPT-4.5 Preview, o3-mini, MiniMax Text-01, Kimi K2, and Qwen 2.5 Coder.
- **Comprehensive HTML Observability Report**:
  - Added standalone dark-themed HTML tables for Model ROI Leaderboard, Latency Hotspots, and Thrashing Nodes via `wrongtrace report --format=html`.

### Fixed
- **MCP Guardrail Lock Enforcement**: Integrated file lock checks directly into MCP `check_guardrail` handler so locked files are blocked for agents using MCP.
- **Dynamic Proxy Route Boundary Matching**: Fixed `MatchRoute` prefix matching to enforce strict path boundaries, preventing false prefix matches like `/proxy/zaix` against `/proxy/zai`.
- **Active Node Resurrection Status**: Fixed SQL queries to accurately compute active node lifecycles when code nodes are deleted and subsequently restored.
- **Wasted Spend Zero-Division Guard**: Safeguarded dashboard metrics against negative or miscalculated wasted spend for read-only / inspection models.

### Changed
- **License**: Transitioned to **Business Source License 1.1 (BUSL-1.1)** — free for personal, internal development, and organizational observability, while reserving commercial hosted SaaS rights for WrongStack.
- **Removed Discontinued Projects**: Cleaned legacy/deprecated agents (Inflection Pi, OpenAI Codex API) in favor of active 2025/2026 tools.
- **Thrashing Window Filter**: Enforced SQL-level 24-hour window filter (`julianday(MAX) - julianday(MIN) <= 1.0`) in `HAVING` clause, preventing old historical churn from starving recent thrash events out of the dashboard.
- **Code Atlas Path Matching**: Added multi-format path matching fallback (`relPath`, `cleanPath`, slash-normalized) for Windows backslash compatibility.
- **CORS Middleware**: Added `PUT` and `DELETE` HTTP methods to server CORS configuration.
- **Daemon Memory Footprint**: Set 256MB memory limit ceiling with automated 2-minute GC recycler for lean long-running daemon execution.

---

## [0.1.4] - 2026-08-22

### Changed
- Migrated frontend toolchain to TypeScript 7.0.2.
- Strengthened file watcher debouncing tests under race condition load.
- Verified executable bits and POSIX runner scripts (`dev.sh`).

---

## [0.1.3] - 2026-08-21

### Changed
- Upgraded dashboard bundler to Vite 8 / Rolldown and Tailwind v4.
- Added cross-platform developer runners (`dev.ps1`, `dev.sh`).

---

## [0.1.2] - 2026-08-20

### Changed
- Upgraded dashboard frontend to React 19.

---

## [0.1.1] - 2026-08-15

### Added
- Multi-platform cross-compilation release workflow on GitHub Actions (Linux, Windows, macOS amd64/arm64).

---

## [0.1.0] - 2026-08-01

### Added
- Initial release of WrongTrace single-binary daemon.
- File system watcher (`fsnotify`) with AST semantic diffing.
- Embedded SQLite analytical database with WAL mode.
- Embedded React dashboard via `//go:embed`.
- Windows Named Pipe and Unix Domain Socket IPC listeners.
- Initial MCP stdio server.
