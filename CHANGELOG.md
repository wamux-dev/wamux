# WaMux - Changelog

## 1.5.3 — runtime lock isolation and safer deploy defaults

Read [the release notes](.github/release-notes/1.5.3.md) first: ownership lock
pool isolation, safer history-sync defaults, a durable webhook shutdown fix and
deployment healthcheck/template fixes.

### 🐛 Fixes
- **Ownership locks no longer starve the Postgres auth pool.** `cmd/wamux/main.go` now opens a dedicated Postgres pool for the per-instance session advisory locks (separate from `authDB` and its whatsmeow key store), bounds claim/lease calls with deadlines, fails/releases cleanly on lease errors, and releases holders on instance delete/cache clear/shutdown and early `StartClient` exits. `/instance/connect` and force-reconnect now go through `StartInstance` so they acquire ownership instead of bypassing the single-writer guard. `DB_POOL_BUDGET_PER_NODE` now accounts for the two actual query pools (users + auth) instead of three.
- **Full history sync and media downloads have safer defaults.** New links request at most 365 days / 1 GiB / 1 GiB instead of 10 years / 10 GiB, `HISTORY_SYNC_* = 0` now disables `RequireFullSync` instead of silently falling back to the old maximum, and messages excluded by `IgnoreStatus`/`IgnoreGroups`/`EVENT_IGNORE_*` are no longer routed to media download workers.
- **Durable webhook backlog shutdown race fixed.** If `Drain` starts between the durable producer's closing check and its in-memory enqueue, the committed SQLite row and spool file are now retained for replay on the next start instead of being deleted and dead-lettered.
- **Deployment config/template drift fixed.** The root compose forwards `.env` through `env_file` and maps `INTEGRATIONS_ALLOW_PRIVATE` instead of the obsolete `SSRF_PROTECTION`, defaults `DATABASE_SAVE_MESSAGES` to true, raises the default memory limit to 2g, updates logging variables and Postgres `max_connections`, and the templates/docs now document the missing history/startup/disk/token settings and corrected defaults.
- **Image healthcheck waits for readiness.** The Docker `HEALTHCHECK` now probes `/server/ready` instead of `/server/ok`, so orchestrators only report the container healthy once the server and its dependencies are ready.

## Unreleased

## 1.5.2 — faster manager, durable webhooks, and Bun 1.5

Read [the release notes](.github/release-notes/1.5.2.md) first: durable webhook backlog,
restart-safe jobs, richer messages/media UI, a faster manager and the Bun 1.5
toolchain for both the manager and the TypeScript SDK.

### ✨ Features
- **Durable SQLite webhook backlog (phase 2).** `WEBHOOK_BACKLOG_BACKEND=sqlite` persists every accepted webhook delivery before it enters the in-memory work queue and replays pending rows on startup, so a restart/deploy/crash no longer drops the backlog. The store uses SQLite WAL (`synchronous=NORMAL`) with group-committed inserts (concurrent producers share one transaction; a lone event commits immediately), encrypts per-delivery HMAC keys at rest with the deployment encryption key, spills payloads larger than 64 KiB to shared temp files (streamed over HTTP on delivery), stores logical row/byte quotas (`WEBHOOK_BACKLOG_MAX_ROWS`/`_MAX_BYTES`, default 100k / 1 GiB) with `queue_full` dead-lettering on overflow, persists attempt counts/next eligible time before retry sleeps, and deletes spool files only after the last referencing row is finalized. The in-memory queue keeps only lightweight metadata while queued; payloads load per delivery, so heap stays flat behind dead endpoints. `WEBHOOK_BACKLOG_BACKEND` defaults to `memory` (unchanged behavior); path defaults to `<dataDir>/dbdata/webhook_backlog.db`. Benchmarks for 1.4 KiB events (SQLite WAL, modernc): ~160 µs/enqueue serial and ~60 µs/enqueue with concurrent producers sharing group-committed transactions (~23 MB/s). Tests cover encrypted-at-rest keys, quota rejection, restart replay with signature verification, and shared spool cleanup.
- **Agent model default switched to `gpt-6-luna`.** The Manager AI form prefill and placeholder, the API model example and the related test fixtures now use `gpt-6-luna` instead of the previous default model, which its provider deprecated ahead of shutdown. Existing per-instance agent configs keep their stored model until an operator changes them. The evaluation harness below now takes the previous/baseline model explicitly via `AI_EVAL_BASELINE_MODEL` while defaulting the candidate to `gpt-6-luna`, so future switches keep the same benchmark gate.
- **AI agent model evaluation harness (benchmark-before-switch).** New gated scenario `benchmarks/ai_agent_eval_test.go` compares a baseline agent model against a candidate on synthetic, realistic WhatsApp support conversations (hours, prices, returns, complaint/greeting handling, history follow-ups, EN/ES prompts, no-invention guards for unknown shipping/stock, a personal-data guard, and a short-answer length cap) with identical system prompt, history and temperature. Answers are scored deterministically (accent-folded required/forbidden substrings plus length, pinned offline by `TestAIAgentEvalScoring`); `TestAIAgentModelEval` compares an explicitly supplied baseline model (`AI_EVAL_BASELINE_MODEL`) against the candidate (default `gpt-6-luna`), reports per-case verdicts with latency/token totals, and fails when the candidate scores below the baseline overall or on critical cases, or when the run is incomplete (upstream errors). It skips without `AI_EVAL_API_KEY` (or `OPENAI_API_KEY`) so CI never calls a paid API implicitly. The agent model default was switched to `gpt-6-luna` separately (see the entry above); the harness remains the gate for future switches.
- **Messages inbox separates WhatsApp Status updates and shows who posted each story.** Status broadcasts get their own Status tab and label instead of being counted as a contact, the conversation preview names the latest poster, and each author's consecutive stories are grouped under one header. Status threads have a dedicated text/image/video composer with per-chat draft persistence; message actions that do not apply to stories are hidden, and the Messages header now links directly to the selected instance settings.
- **Missing attachments can be recovered from the manager.** Stored media rows now keep a hidden WhatsApp media descriptor (new `messages.media_ref` column), and `POST /chat/media/{messageId}/retry` downloads the file using it (or asks the phone for a small on-demand history sync when a legacy history-synced row has no descriptor yet), stores it in the local/object store and updates the message. The newest or only message in a conversation is now covered too by requesting the initial reverse history window, and a marker records history media that WhatsApp returns without a recoverable descriptor so the UI reports it as unavailable instead of polling forever. Missing `[image]`, `[video]`, `[audio]` and "Not saved" document cards now offer a **Get file** button instead of only a placeholder, with automatic short retries and server-side completion while WhatsApp responds.
- **Per-conversation missing-media recovery.** New `POST /chat/media/recover` finds the newest missing attachments in a conversation, requests one history batch that covers them and downloads every attachment whose reference arrives in that batch in the background; the Messages header exposes a **Recover missing media** action when the open thread has placeholders. Responses include a `job_id` tracked by `GET /chat/media-recovery/jobs`, and the manager shows live progress. Single-message recovery responses also include the recovered `media_url`/`media_mimetype` so loaded older pages update without a full thread reload.
- **Media audit, archive and richer gallery.** `POST /chat/media-recovery/audit` classifies missing attachments per instance/chat (`recoverable`, `needs_history_sync`, `unavailable`) and runs bounded recovery in the background with status/cancel endpoints in the manager's Instance Settings diagnostics panel. `GET /chat/media-recovery/archive` streams a ZIP with stored media plus a `manifest.json`; the media gallery now includes missing/unavailable placeholders, filters by state/type, lazy-loads image/video/PDF previews, supports in-place retry and one-click archive download. History rows expose computed `media_state`.
- **Newer newest-message fallbacks and background history-sync jobs.** When reverse history returns no usable target descriptor, recovery now probes WhatsApp's `RECENT_CONVERSATIONS_ON_DEMAND` and `FULL_HISTORY_SYNC_ON_DEMAND` peer requests before narrowing further, and media-retry failures with missing/refused responses or integrity mismatch mark the attachment unavailable instead of looping. New `/chat/history-sync/jobs` routes queue one job per chat, process them one at a time with a per-instance rate limit, report messages/attempts/state, and support cancel/resume; metrics and logs record job outcomes and media audit/recovery outcomes.
- **Instant deep jumps, windowed threads, normalized cache and offline send queue.** `GET /chat/history/context` returns a centered window for a search hit; the manager opens it instantly with a back-to-latest banner instead of paging through older history. Long threads use dynamic-height windowing with measured row heights, scroll anchoring and automatic older-page loading, and a normalized LRU thread cache paints a previously visited chat before revalidation. Replies, reactions and a new Share action remain available where WhatsApp permits; network/offline send failures queue visibly in the composer with per-item/retry-all and remove controls (text metadata plus IndexedDB/media blobs) while drafts stay per chat.

### ⚡ Performance
- **TypeScript SDK generated types were refreshed from the current OpenAPI spec (683 definitions, up from 631)** and now include the group-call/recording/label types. The new `sdk-tests` CI job checks their freshness on every push.
- **TypeScript SDK toolchain moved to Bun 1.5.** `sdk/typescript` now installs with `bun.lock`, builds via `bun x tsc` on TypeScript 7, tests with `bun test` and generates/checks API types with `bun scripts/gen-types.mjs`; `scripts/publish-sdk.sh` stamps the version with `bun pm pkg set` and publishes with `bun publish`. Node is no longer needed to develop or publish the SDK (the built ESM package still runs on Node ≥ 20). A `sdk-tests` CI job runs install/check/build/test with Bun 1.5.
- **Manager tests run on the built-in Bun 1.5 runner.** `vitest` and `@vitest/coverage-v8` are gone: `bun run test` is `bun test --isolate`, configured in `bunfig.toml` for the jsdom environment and the shared setup preload. Tests keep their `from 'vitest'` imports (Bun resolves them to the built-in module) and `bun-types/vitest` supplies typings; all 388 tests pass with no vitest package installed. The shared `waitForUI` helper wraps `vi.waitFor` in `act()`, removing the React warnings Bun emitted while async queries settled.
- **Manager toolchain is Bun 1.5 end to end.** The old `jsdom >= 30.1` blocker (`vm.createContext(DONT_CONTEXTIFY)` returning a different `globalThis` under Bun 1.4, oven-sh/bun #45102/#45198) is fixed upstream: the Docker manager stage and the `manager-tests` workflow now pin Bun 1.5, `jsdom` stays un-pinned at 31, and the Node fallback note is gone from the manager README. The remaining object-URL test shim is a Vitest 5 + jsdom 31 issue, not a Bun constraint.
- **Manager live updates are incremental and the authenticated shell loads lazily.** Live text/outbound `Message`/`SendMessage` events now fold straight into the TanStack Query thread cache and patch chat previews/counts in place; `Receipt` events advance statuses only forward without refetching history, while edits, revokes, reactions and media whose stored URL is not yet in the payload keep the newest-page fallback. Messages bubbles sit behind a memoized boundary with stable dispatchers, background tabs skip `usePolling` ticks, and `Layout` plus Radix overlays are split out of the public entry: initial preloaded JS drops from ~194 KiB to ~160 KiB gzip, and the notification-all and per-instance WebSocket subscribers now share one multiplexed connection per credentials/scopes with `instanceId` filtering instead of opening two sockets.
- **Conversation list and Messages screen scale better.** The chat list filter now uses `useDeferredValue` (and the thread-search result list renders from one deferred snapshot), lists above 40 conversations mount only the visible window through the shared dynamic-height virtualizer, and unread badges animate with compositor-only fade/zoom classes. `Messages.tsx` was split into `ChatList`, `ThreadHeader`, `MessageList`, `useMessageThreadData` (queries + incremental live updates) and `useThreadView` (merged thread/groups/virtual window), cutting the page by roughly 900 lines.
- **Webhook backlog no longer charges disk-spooled payloads against the RAM byte budget.** The per-endpoint 64 MiB budget now counts only in-memory (`[]byte`) payloads; deliveries whose JSON body lives in a spool file (streamed media base64) are bounded only by the 256-count endpoint queue, since their payload is already on disk. A pending-delivery study behind a hanging endpoint (300 × 1 MiB offered) went from 72 accepted / 0 extra RAM-limited headroom to 264 accepted (256 queued + 8 in flight) with retained heap of ~0.7 MiB for the spooled deliveries (vs ~72 MiB for an equivalent []byte backlog, which keeps its 64 MiB budget). `BacklogStats` now tracks queued payload bytes (RAM + spooled logical size) and the oldest queued delivery age, exposed as `wamux_webhook_backlog_bytes` and `wamux_webhook_backlog_oldest_age_seconds` alongside `evo_webhook_inflight`; `TestSpoolBacklogExceedsRamByteBudget` pins the new spool semantics.
- **Media recovery and manager caches are bounded.** Recovery downloads now stream to disk through a size-limited file wrapper, check free space and the global media gate before writing, use a longer streaming timeout, and save large media-retry responses directly to S3-only or local storage instead of holding them in memory. History descriptor backfills use one bulk PostgreSQL update per chunk, and the manager bounds blob URL/avatar caches (revoking evicted object URLs with active ref counting) plus windows long loaded threads so deep jumps mount a focused slice instead of every loaded bubble.
- **Media retry is flat-memory for large files.** `HandleMediaRetry` downloads re-uploaded media to a temp file instead of buffering it in memory, caching only small attachments and persisting large ones straight to the configured storage.
- **Large threads and media galleries stay bounded.** Dynamic row virtualization renders only the visible rows plus overscan, media gallery previews fetch lazily when near the viewport, and normalized thread snapshots are capped to 25 conversations for instant switches.
- **Postgres driver consolidated on pgx.** The direct `database/sql` handles (hypermeow auth store, startup DB bootstrap, replay tool) now use the pgx stdlib driver instead of `lib/pq` (removed from `go.mod`), so one driver serves GORM and raw SQL and hypermeow's native array path (`ANY($1)`) applies. Same-container benchmarks (1000x, count=3): raw insert 1.31ms→0.99ms and 3294→1244 B/op, raw batch 7.76ms→5.69ms, raw read 646µs→360µs, with the GORM control unchanged; stripped binary −391 KiB. Dialect name passed to hypermeow stays `"postgres"` (it is a dialect, not the driver name).
- **WebSocket stack consolidated on `coder/websocket`.** The events websocket producer and the call media bridge now use `coder/websocket` (already carried by hypermeow/meowcaller) instead of the archived `gorilla/websocket` (removed from `go.mod`): deadlines become per-write contexts, liveness is proven by the writer pump's `Ping`, and origin checks opt out explicitly (`InsecureSkipVerify`) to preserve the previous always-allow behavior. New `BenchmarkProduceToSubscriber` (4KiB/64KiB, count=3) before/after: 4KiB ~135µs/70 allocs → ~149µs/79 allocs (per-write context cost, ~14µs/event), 64KiB ~382µs→~342µs median; stripped binary −71 KiB more (−462 KiB total with the driver swap).

### 🐛 Fixes
- **API tester path validation and response rendering.** Missing required path parameters now show an inline error and never issue malformed requests like `PUT /ai/`; path inputs are seeded from every `{placeholder}` in the Swagger path even when parameter metadata is absent. Response headers are converted through `AxiosHeaders.toJSON()` instead of the nonexistent `forEach()` method, so every endpoint (including 404 and other error responses) renders its status, headers and body instead of failing with `forEach is not a function`.
- **Code-scanning hardening.** Manager PWA assets (`sw.js`, `manifest.webmanifest`, `icons/icon-192.png`, `icons/icon-512.png`) are served through a fixed allowlist instead of joining request paths, per-instance log directory creation is confined with `os.OpenRoot`, webhook signing input avoids an overflow-prone allocation hint, TypeScript SDK base-URL slash trimming is iterative instead of regex-based, and the manager i18n test uses `replaceAll`. Review confirmed the outbound webhook/media/avatar fetches already use SSRF-guarded transports and that SHA-256 for random bearer-token lookup and stable HMAC key derivation is not password hashing (passwords use bcrypt); those CodeQL findings are dismissed as mitigated/false positive.
- **Process crash hardening: panic isolation, image-decode and JSON-upload memory bounds, atomic QR counter.** Background workers (`bgpool`, durable `backgroundjobs` runner, outbox, cloud media worker, message persistence pool, audit worker, ownership heartbeat, history/media watchers) and fire-and-forget goroutines (webhook/queue dispatch, plugin processors, recovery events, reconnect/watchdog/startup paths) now run through `pkg/safego`, which logs the panic with its stack and keeps the process alive instead of terminating every instance. Image encoders/decoders now validate `DecodeConfig` dimensions with `media.ValidateImageDimensions` (25 MP / 16384 px cap) before full pixel decode on outbound media, WebP conversion and inbound sticker conversion, closing compressed-image OOM bombs. JSON upload routes keep their 2 GiB multipart cap but are limited to 128 MiB JSON bodies (base64 media is bound in memory before streaming; use multipart for larger files). `MyClient.qrcodeCount` is now `atomic.Int64`, removing the QR rotation/dispatch data race.
- **History-sync job status is only terminal once its durable row is finalized.** `GET /chat/history-sync/jobs` no longer reports `completed`/`timeout`/`failed` while the background job row is still `running` (handlers persist the state just before returning; the runner finalizes the row right after). Polls now observe a status the durable row has committed, avoiding a crash window where a job appeared completed in memory but restarted as running. Also fixes the Security workflow failures after the driver/websocket swaps: unchecked `conn.CloseNow` in the call handler, and the Postgres identity-cache benchmark opening hypermeow with the removed `postgres` driver instead of pgx.
- **Manager media recovery for newest and older rows is reliable.** Reverse on-demand history includes the newest message without needing a newer anchor, server-side watchers finish downloads after slow history sync, and the manager patches the recovered message in place (including older loaded pages). History-synced media whose WhatsApp payload omits `directPath`/`mediaKey` is reported as unavailable rather than looping in `pending`. Failed network sends are retained locally and retried on reconnect, with visible queue status and manual controls.
- **Transcription default migrated to `gpt-transcribe`.** `POST /send/transcribe` now defaults to `gpt-transcribe` in both the config loader and the service fallback (previously the oldest OpenAI transcription model, deprecated with an announced shutdown), and sends the language hint as `languages[]` for that model — which rejects the singular `language` field — while custom OpenAI-compatible endpoints keep the singular field. The `OPENAI_*` variables are now documented in both `.env.example` templates, and the root Docker Compose template forwards them to the app service (the examples already passed the whole env file).

### 🗂️ Durable background jobs, gallery scale and messaging polish
- **Background jobs survive restarts and coordinate nodes.** New `background_jobs` table (migration `0053_background_jobs`) persists history-sync jobs, media recovery jobs and media audit runs with atomic claims, node ownership checks, lease renewal and expiry requeueing, per-instance queue limits (25 history jobs, 50 recovery jobs, one active audit), 7-day finished-job retention and automatic retry with backoff. Recovery/audit handlers persist progress after each tick/chat so interrupted work resumes where it stopped.
- **Status and quoted replies show real people, clickable into a contact sidebar.** Every Status story now labels its author (resolved from contacts/PushName/LID mappings, refreshed when new senders appear), quotes in groups resolve and show the quoted sender's display name rather than their number, and both sender and quoted names open a left contact-info sidebar with avatar, name, number, copy-number and open-conversation actions (`GET /chat/contact-info`). Status stories expose Share and explicit unsupported-action/insight messaging instead of hiding controls silently.
- **True paginated gallery and richer filters.** `GET /chat/media-gallery` adds keyset pagination with date range, sender, media-type and attachment-state filters; the manager gallery uses `useInfiniteQuery` with auto/button load-more and server-side filters instead of a capped per-type fetch.
- **Album-aware virtualization and context navigation.** Thread virtualization now groups album items into measured rows instead of disabling itself whenever an album is present, observes row resizes for dynamic media heights with scroll anchoring, and the jump-context window can load older/newer pages around a search hit and streams live messages into the open context.
- **Status composer polish and offline status posts.** Status media supports drag/drop and paste, shows upload percent and retry on failure, and queues offline/network-failed text or media statuses through the persistent offline send queue with retry controls. Status conversation previews and story headers also refresh when newly discovered senders post.

## 1.5.1 — build metadata in images

Read [the release notes](.github/release-notes/1.5.1.md) first: image-only patch
with no API or schema changes.

### 🐛 Fixes
- **Published images now report their real commit and commit date.** The final
  Docker stage declares `COMMIT_SHA`/`COMMIT_DATE` (removing BuildKit's
  `UndefinedVar` warning and empty OCI labels), and the `Dev image (develop)` and
  `Release (main)` workflows compute and pass the checked-out commit SHA and
  author date as build args, so `/` and the manager's About page show the actual
  build provenance instead of `unknown`.

## 1.5.0 — RBAC, realtime calls, telemetry, and safer delivery

Read [the release notes](.github/release-notes/1.5.0.md) first: this cycle adds RBAC users and scoped tokens, group calls and recording downloads, OpenTelemetry/metrics/readiness, stable signed webhook headers, idempotent multipart sends, and a much faster manager.

### 🐛 Fixes
- **Instance log noise on onboarding and harmless events is gone.** Expected
  settings sync before a runtime client exists no longer logs a `WARN`
  (`MyClient not found in runtime`); first pairing seeds or reuses the user-info
  cache instead of warning/erroring when `Connect -> StartClient` bypasses
  `startInstance`; and hypermeow `BusinessName` notifications (persisted in the
  contact store, no webhook payload) are consumed without an
  `Unhandled event` warning.
- **Single avatar lookups skip broadcasts, newsletters and placeholder JIDs.**
  `/user/avatar` now settles `status@broadcast`, newsletter and
  `0@s.whatsapp.net` targets immediately as "no picture" instead of timing out
  in the profile-picture IQ and logging an ERROR; batch `/user/avatars` matches.
- **Docs corrected for the current calls and media implementation.** `FORK_NOTES.md`, the fork history and the calls wiki no longer claim only `/call/reject` exists or that the manager has no calls UI: they document the six `/call/*` routes, the WebSocket media bridge including the `0x03` PLI/FIR and `0x04` orientation frames, and the Calls page. `alternativas.md` now reflects `1.4.1`, the branding conditions retained in `LICENSE`, and the file-backed media pipeline with its residual memory hot spots; the Cloud calling plan marks the 1:1 engine as implemented while WABA media remains control-plane only.
- **Auth store upgrade has a deadline and releases its mutex on timeout.**
  The one-time whatsmeow sqlstore schema upgrade now runs under
  `AUTH_STORE_UPGRADE_TIMEOUT_SECONDS` (default 60s) instead of
  `context.Background()`, so a Postgres connection that stalls mid-upgrade
  cannot block every `StartClient`/reconnect forever; the shared auth-store
  mutex is released and the next attempt retries.
- **WhatsApp Web version lookup keeps the last known-good revision and
  negative-caches failures.** After one successful fetch, an expired cache or a
  failed/429 `sw.js` lookup serves the last-good version instead of falling
  back to an obsolete hardcoded revision; failures are negative-cached for 30s
  so reconnects do not stampede the endpoint.
- **Synchronous sends have a deadline, a bounded reconnect wait and no blind retries.**
  `SEND_TIMEOUT_SECONDS` (default 60) bounds each delivery attempt — reconnect
  wait, per-instance send queue and the engine response wait — and
  `SEND_RECONNECT_WAIT_SECONDS` (default 45) bounds how long a send waits for a
  disconnected/reconnecting instance to publish a connected client, refreshing
  the client pointer after reconnection. Timeouts, cancellations and ambiguous
  socket/response errors are never retried, so a message that may have been
  delivered is not duplicated; only pre-send socket failures are retried, with
  backoff bounded by the deadline. A context-aware per-instance send gate also
  keeps a cancelled caller from entering hypermeow's unguarded
  `messageSendLock` wait.
- **hypermeow updated to `441faed86d3a` without startup failures on pre-existing schema columns.**
  The engine bump brings typed sticker-with-sound fields and additive webhook
  payload fields (existing keys unchanged); webhook goldens were regenerated.
  Auth-store upgrades v19–v21 are now guarded by column checks in WaMux for
  Postgres and SQLite, so databases that already have `wasa_root_secret_id`,
  `is_hosted` or `group_status` (upstream issue #82) upgrade to v22 instead of
  aborting with 42701 or a duplicate-column error. The vendored meowcaller
  `go.mod` pin was aligned with the engine.
- **Deleting large instances no longer pays the rollup trigger cost per message.**
  Instance deletion sets a transaction-local guard so the `message_counters_sync`
  trigger skips per-row counter updates, then removes that instance's rollup rows
  in one statement. Deleting an instance with ~115k messages dropped from ~10s
  to tens of milliseconds while keeping the rollup consistent for other writers.
- **View-once handling is explicit.** Undecryptable `view_once` events are
  forwarded as `messageType: "view_once_unavailable"` with
  `viewOnceUnavailable: true` instead of an empty/unknown message, and their
  receipts no longer create blank history rows. Readable `viewOnceMessage` /
  `V2` containers unwrap their inner media and carry `viewOnce: true` in the
  Message webhook payload.
- **Phone-sent messages to LID-addressed chats keep their phone-number JID in webhook payloads.**
  The multi-device destination and direct-message `Info.Chat`/`Info.Sender`
  JIDs are resolved through the local LID store before building the webhook,
  matching history storage (`CanonicalChatJID`). Integrations no longer create
  a duplicate LID contact/conversation for the same WhatsApp chat.
- **Large JSON media uploads no longer hit the 4 MiB JID-validation cap.**
  `/send/media`, `/send/album` and `/send/async/media` JSON bodies with base64
  media above the middleware's small-body limit are now passed through untouched
  to the route's `MAX_UPLOAD_BYTES` guard (chunked bodies are restored without
  fully buffering them), instead of returning `413 request body exceeds 4194304
  bytes`.

### ⚡ Performance
- **`WAMUX_MEDIA_TMPDIR` drives every media spool/work file and the global media gate defaults to 2.** `localmedia.SetTempDir` is wired at boot so incoming downloads, albums, transcription, GIF/video conversion and Cloud uploads all use the configured temp dir instead of scattered `os.CreateTemp` calls. One process-wide semaphore now bounds outbound sends, inbound WhatsApp downloads and Cloud media downloads; `WAMUX_MEDIA_CONCURRENCY` defaults to `2` (WuzAPI's default) and can still be raised. New `benchmarks/media_memory_test.go` measures allocated bytes per operation at 1/25/100 MiB: spooling is flat (~tens of KB), while base64 webhook encoding (~100x) and `/message/downloadmedia` read-back (~113x) are recorded as the baseline to close next.
- **Boot-time reconnects can be capped and jittered.** `STARTUP_CONNECT_CONCURRENCY`
  limits how many paired instances are actually connecting at once during
  `ConnectOnStartup` (`0` keeps the previous unlimited launch), and
  `STARTUP_CONNECT_JITTER_MS` applies a per-instance random `0..N` ms delay. The
  ownership lease is claimed only when the connection actually starts, never
  while waiting on jitter or a concurrency slot.
- **Lower idle CPU, database and log overhead.** GORM no longer logs expected
  `record not found` lookups and logs parameterized SQL only for errors or
  queries slower than 2s; Chatwoot caches the active config (including negative
  results) per instance with write invalidation; the outbox throttles its
  `ResetStuck` sweep to once per 30s instead of every poll per worker; the Cloud
  media worker does not start when `CLOUD_API_ENABLED=false`; `LatestWebhookAt`
  handles the empty-table `MAX()` NULL without a scan error on health checks.

### ✨ Features
- **Streaming webhook media base64 and automated PostgreSQL major upgrades.** Media event payloads with embedded base64 now put a placeholder in the event map and stream the base64 from the media bytes into a temp JSON spool file (`media.SpoolBase64JSON`); the webhook producer gained `ProduceSignedEventFile` which delivers the spooled JSON over HTTP without materializing it in memory, computing both HMAC signatures in the same streaming pass, retrying per attempt and deleting the spool file after the last endpoint attempt (webhook-only routing never reads the whole body into RAM; other enabled brokers read the spool once). The media memory benchmark shows `webhook-base64-stream` flat at 1/25/100 MiB. For databases, `wamux/scripts/pg-upgrade.sh` automates major upgrades for Docker Compose stacks: dumps globals + every database (gzip, verified), copies the old data volume to a timestamped backup volume, swaps image/mount path via `POSTGRES_IMAGE`/`POSTGRES_VOLUME_PATH` (compose files interpolate both), boots a fresh cluster, recreates databases with their owners, restores with `ON_ERROR_STOP=1`, verifies table counts, and rolls back automatically to the old volume/image/env on failure; `--dry-run`, `--yes`, custom compose/env/db/app service options and a `make pg-upgrade` target are included.
- **Instance settings now include the detailed logs viewer.** Each instance's
  settings page has a **Logs** section (also linked in the desktop/mobile
  section navigation) with the same level filters (ERROR/WARN/INFO/DEBUG), text
  search, line limit (100/500/1000), live refresh toggle and refresh button as
  the Dashboard, without a dismiss button or auto-scroll on open.
- **Follow-up: group video grid, RBAC password login, recording downloads, document streaming.** The manager renders a per-participant video grid for group calls (WebCodecs decoder per participant from `0x05` frames, up to 9 tiles, with orientation). RBAC users can have a bcrypt password (migration `0051_rbac_user_password`) and obtain a 24h session token via public `POST /rbac/login`; the manager Login page gains an "Email & password" tab (admin users) alongside API key. Finalized recordings can be downloaded per instance via `GET /call/recordings/{id}/download` (mixed WAV, or `?kind=video` for raw H.264). `SendMediaBase64` now streams documents from the spool at any size (flat memory; the media memory benchmark shows PASS for the document path).
- **RBAC users and scoped API tokens.** New `rbac_users` / `rbac_tokens` tables (migration `0050_rbac`) and admin routes `/rbac/users` + `/rbac/tokens` manage named users with roles (`admin`, `operator`, `viewer`) and `wmx_...` tokens (SHA-256 hashed at rest, returned once, optional expiry and comma-separated `instanceIds` scope). The auth middleware resolves RBAC tokens: admin tokens work on admin routes like the global key, operator tokens on instance routes (with `X-Instance-Id`/`?instanceId=` when the scope is not a single instance), viewer tokens are read-only (GET/HEAD/OPTIONS); revoked/expired tokens are rejected with 401 and out-of-scope instances with 403. The manager gains an **Access** page (users, token creation showing the secret once, revoke, copy) in pt/en/es/fr.
- **Group calls (WhatsApp Web).** New routes `POST /call/group/start` (group roster by JID or 2+ ad-hoc targets; optional video), `GET /call/group/state`, and `POST /call/group/add|ring|admit|deny|hand` expose the vendored meowcaller group-call control plane. The media bridge receives server-mixed group audio as `0x01` and per-participant group video as new `0x05` frames (`uint16` participant-id length + id + orientation byte + H.264 Annex-B). The Calls page can start a group call, shows a roster panel and raises/lowers the hand.
- **Memory pipeline completion.** `readOrSpool` now always spools first regardless of declared `Content-Length` (chunked/unknown bodies no longer allocate a 64 MiB head); `POST /message/downloadmedia` streams files above 1 MiB directly via `http.ServeContent` (`DownloadedMedia`) while keeping the JSON data URL for small media; the legacy S3 `Store([]byte)` call sites now spool to a temp file and use `StoreReader`; the webhook media base64 field is now streamed from a spool file (replacing the earlier single-allocation `EncodeBase64String` step). The media memory benchmark now measures the streaming path instead of the old read-back (flat PASS).
- **Recording metadata catalog.** Finalized call recordings persist metadata in the new `call_recordings` table (migration `0049_call_recordings`: id, instance, call, start/end, duration, audio/video bytes and file names) and are listed by `GET /call/recordings`.
- **AI provider Flowise + Chatwoot deep link.** The AI agent now supports `provider: "flowise"` (base URL + chatflow ID in the model field, or a full `/prediction/...` URL; optional API key; sessionId override from context messages) alongside OpenAI-compatible, Dify and webhook/n8n. Chatwoot session rows gain an "Open conversation" link to `${baseUrl}/app/accounts/${accountId}/conversations/${conversationId}`.
- **OpenTelemetry tracing.** `OTEL_TRACING_ENABLED=true` installs an OTLP/gRPC tracer provider (`OTEL_EXPORTER_OTLP_ENDPOINT`, default `localhost:4317`, service name/version resource, batch export) and a `Tracing` Gin middleware creates a `METHOD route` server span per request, extracts the inbound W3C `traceparent`, echoes the trace context on the response, records HTTP status/errors, and injects `trace_id`/`span_id` into request context so applog and instance logs correlate. The W3C propagator is always installed; tracing off leaves spans as no-ops.
- **Readiness with thresholds and `/server/ready`.** `/server/health` and the new `/server/ready` return 503 when a critical check fails: the database ping (users + auth DBs), disk free space below `MIN_FREE_DISK_BYTES` / `MIN_FREE_DISK_PERCENT` (both 0 = off), or a boot config error. Responses carry `ready` and a `checks` map (`postgres`, `disk` with free bytes/percent); soft degraded signals (no connected instances) stay HTTP 200.
- **HTTP, event and call metrics.** The dependency-free registry gained histograms and a three-label counter. New series: `http_requests_total{method,route,status}` / `http_request_duration_seconds` (matched route template, 404s as `unmatched`), `wamux_events_total{broker,result}`, `wamux_events_delivery_total{broker,result}` (real webhook delivery outcomes), `wamux_events_dlq_total{broker,reason}`, `wamux_events_last_delivery_age_seconds{broker}`, and call series `wamux_calls_active{instance}`, `wamux_calls_total{direction,result}`, `wamux_call_duration_seconds`, `wamux_call_setup_duration_seconds`, `wamux_call_bridge_frames_total{kind}`, `wamux_call_bridge_drops_total{kind}`, `wamux_call_video_keyframes_total`, `wamux_call_media_errors_total{stage}`, `wamux_call_recordings_total{result}`.
- **1:1 call recording.** `CALL_RECORDING_ENABLED=true` enables `POST /call/recording/start|stop`: a new `pkg/call/recording` recorder mixes peer + local PCM16 into a mono 16 kHz WAV and stores peer H.264 Annex-B access units per call under `CALL_RECORDING_DIR` (default `<dataDir>/call-recordings/<instanceId>/`), with per-call size caps and automatic finalization when the call ends. The Calls page shows Record/Stop recording buttons and the API returns file metadata.
- **Call media stability.** Browser audio capture now uses an AudioWorklet (resampling to 16 kHz and emitting 60 ms frames) with the legacy ScriptProcessor fallback, an adaptive jitter buffer (grows after underruns, drops frames when the horizon exceeds 250 ms), echoCancellation/noiseSuppression/autoGainControl constraints and mute propagation to the worklet. Outbound video adapts across 350/700/1200 kbps tiers from the encoder queue depth and debounces PLI/FIR keyframe requests (200 ms).
- **Reusable sessions panel and multi-bot Typebot.** Extracted `SessionsPanel` (search, status filter, multi-select bulk delete with confirmation, per-row toggle/delete) and used it in Typebot and Chatwoot settings. Typebot settings now list all configured bots with edit/duplicate/new actions (first enabled still answers at runtime) instead of editing only the active one.
- **API Tester: cancel, history, copy as cURL.** Executions use an `AbortController` with a Cancel button; the last 20 requests persist in localStorage (method/url/status/duration, clickable to reselect the endpoint, clearable); responses expose Copy cURL for the exact request sent.
- **Bulk instance actions in the manager.** Instance cards gain a selection checkbox and the header exposes bulk connect, disconnect and delete (with confirmation for destructive actions). Operations run in parallel with `Promise.allSettled` and report completed/failed/skipped-without-token counts; actions optimistically update the list and refetch to reconcile. New `bulk` i18n namespace in pt/en/es/fr.
- **Request ID and correlated structured logs.** A `RequestID` middleware accepts a safe inbound `X-Request-ID` (<=128 chars, bounded charset) or generates a UUID, echoes it, and carries it in the request context so logs attach `request_id`. The process logger now uses zerolog with `trace_id`/`span_id`/`request_id`/`instance_id` fields (and additive fields in the optional log webhook payload), per-instance JSON log entries gained optional `trace_id`/`span_id`/`request_id`, and context-aware `LogInfoCtx/LogWarnCtx/LogErrorCtx/LogDebugCtx` helpers were added. `trace_id`/`span_id` are ready for the OpenTelemetry phase.
- **I18n parity gate and tooling.** `bun run i18n:check` validates pt/en/es/fr keys, placeholders and empty values; `namespaces.test.ts` now checks every namespace per language, placeholder parity and non-empty values; `I18nContext.test.tsx` covers `<html lang>`/locale switching; static index/manifest descriptions use neutral English.
- **Manager navigation and About diagnostics.** The language picker is a native-language dropdown in the top bar (without a redundant heading); the sidebar keeps the collapse control beside the product name, the message-notification toggle, and a compact footer with only version, client name and GitHub; appearance (accent color and density) moved into the About page, which also now shows the build version, commit hash and commit date stamped via `COMMIT_SHA`/`COMMIT_DATE` build args plus an explicit server-side allowlist of non-sensitive runtime settings and their current values — built from typed `config.Config` fields only, never reading `os.Environ` or secret fields. Signing out now asks for confirmation first. Spanish and French join Portuguese and English (4 locales, matching Evolution Manager v2).
- **Webhook deliveries now carry stable event identity and metadata-bound signatures.**
  Every HTTP webhook attempt adds `X-Wamux-Event-Id` (a UUID fixed per logical
  event across endpoints, retries and dead-letter replay), `X-Wamux-Timestamp`
  (Unix seconds of the attempt), `X-Wamux-Attempt` (1, 2, ... on retries) and
  `X-Wamux-Signature` (HMAC-SHA256 over
  `timestamp + "." + eventId + "." + attempt + "." + rawBody` using the same
  per-instance/global key). Retries preserve the event id, increment the attempt
  and refresh the timestamp and signatures. The legacy `x-hmac-signature`
  header (HMAC of the raw body only) and its unsigned fallback are unchanged, so
  existing consumers keep working; the dead-letter envelope now also records
  `eventId`, `attempt` and `timestamp`, and `wamux-replay-webhook` sends the same
  headers and dual signatures.
- **Idempotent multipart media sends and explicit ambiguous outcomes.**
  `/send/media` and `/send/status/media` now accept `Idempotency-Key` on
  multipart uploads: the upload guard runs first and the middleware hashes
  form fields plus each file's filename/size/SHA-256 by streaming the spooled
  part, replaying the first response without resending. Responses that may
  have left the server (408, 5xx, request deadline) are recorded as
  `ambiguous` instead of `failed`; `GET /send/operations` exposes and filters
  that state, same-key retries return `409 IDEMPOTENCY_OPERATION_AMBIGUOUS`
  without rerunning the handler, and reconciliation against the planned
  message id still promotes a proven `pending`/`ambiguous` operation to `sent`.
- **Admin proxy pool with sticky least-loaded assignment.** Migration
  `0048_proxy_pool` adds the pool entries (`max_devices`, encrypted password)
  and sticky instance assignments. `/instance/create` and `/instance/connect`
  assign the least-loaded enabled proxy when the instance has no explicit
  proxy, keeping explicit per-instance/global `PROXY_HOST` proxies untouched;
  passwords are masked as `xxxxx` in responses and encrypted at rest (pool slot
  assignments store only the ciphertext). Pool fallback is configurable with
  `PROXY_POOL_FALLBACK=block` (default `503`) or `direct`, and admin routes
  under `/instance/proxy-pool` list/create/update/delete entries and release an
  instance's slot. Existing instance proxy routes and behavior are unchanged.
- **S3/MinIO uploads reconcile lost responses instead of duplicating or
  overwriting.** After an ambiguous `PutObject` failure the store checks the key
  with `HEAD`, recovers committed uploads as success, refuses to overwrite a
  conflicting object (`ErrObjectConflict`), and retries only when the key is
  confirmed absent using a conditional `If-None-Match: *` write after rewinding
  a seekable reader. Definitive 4xx errors are not retried and non-seekable
  readers never blind-retry.
- **Group member-share-history mode.** New
  `GET /group/settings/security/member-share-history-mode?groupJid=...` and
  `PUT /group/settings/security/member-share-history-mode`
  (`membersCanShareHistory`) expose WhatsApp's group setting for whether all
  members or admins only may share message history with new members, matching
  WAHA's `member-share-history-mode` API via the MEX group property mutation.
- **Group member tags.** New `GET /group/participants/tags?groupJid=...`
  lists the member tags participants set for themselves in a group, and
  `PUT /group/participants/tags/my` sets/clears this account's own tag (2–30
  chars, sent as a `GROUP_MEMBER_LABEL_CHANGE` protocol message with the
  WhatsApp `member_tag` meta node). Incoming tag changes are emitted as the
  additive `GroupParticipantTag` event (delivered to `GROUP` subscribers) with
  `groupJid`, `participant`, `participantAlt`, `tag` (`null` when removed),
  `timestamp` and `messageId`, and are no longer treated as persistence chat
  messages.
- **Automatic private invite fallback when adding a group participant is
  blocked.** `POST /group/participant` with `action: "add"` now inspects the
  per-participant `AddRequest` codes returned by WhatsApp when a direct add is
  refused and best-effort sends a private `GroupInviteMessage` to each blocked
  participant, preserving the existing success/error response. Pass
  `autoInvite: false` to disable the fallback.
- **Polls support `hideVoters`/`endTime` and casting votes.** `POST /send/poll`
  accepts optional `hideVoters` (WhatsApp `hideParticipantName`) and `endTime`
  (Unix milliseconds) while keeping the existing payload unchanged by default.
  New `POST /send/poll/vote` casts encrypted votes on an existing poll (for a
  poll created by this instance, or with `pollFromMe:false` + `pollSender` for
  another participant's poll).
- **Group Status arrives as a normal group `Message` event.** Statuses posted
  to a group (`groupStatusMessage` / `groupStatusMessageV2` wrappers or a
  `contextInfo.isGroupStatus` marker) are unwrapped to their normal content
  (text/image/video/etc.) and flagged with `data.isGroupStatus: true` in the
  Message webhook payload, while ordinary messages keep their exact payload.
- **Chatwoot marks conversations read on phone replies.** New config field
  `markAsReadOnPhoneReply` (default `true`, accepted by `POST /chatwoot` and
  `PUT /chatwoot/:id`, added by migration `0047`) marks the mapped Chatwoot
  conversation as seen by the agent (`POST .../update_last_seen`) when a reply
  is sent from the WhatsApp phone or another linked device, clearing its unread
  count without mirroring the message. Set it to `false` to keep the old
  behaviour.
- **Labels expose `type` and `isActive`.** `GET /label/list` now returns the
  WhatsApp label/list type (`type`: `5` CUSTOM, `4` PREDEFINED, `16` LEAD, `0`
  NONE, `1` UNREAD, `2` GROUPS, `3` FAVORITES, etc.) and whether a built-in
  list is active (`isActive`); existing rows default to type `0` and active.
  `POST /label/edit` accepts optional `type` (0–17, validated) and `isActive`
  fields, which are forwarded in the label edit app-state action. Migration
  `0047_labels_type_active_chatwoot_phone_reply` adds the columns.
- **Outbound video transcoding to MP4 H.264/AAC.** `/send/media` now converts
  non-MP4 videos (WebM, MOV/MKV, etc.) and MP4s carrying incompatible codecs
  (e.g. VP9/HEVC/Opus) to WhatsApp-friendly MP4 (H.264 video, AAC audio when
  present) automatically, both in memory and through the disk-spooled streaming
  path for large files. Conversion is bounded by `WAMUX_MEDIA_CONCURRENCY` and
  the media timeouts, respects `MAX_UPLOAD_BYTES` on the output, and can be
  disabled with `convert: false` (JSON) or multipart `convert=false`, in which
  case such videos are rejected with a clear error. Valid MP4s (H.264/AAC) are
  still sent unchanged, and GIF-to-MP4 conversion now asks ffmpeg for H.264
  explicitly.
- **AI agent per instance (OpenAI-compatible, Dify and webhook/n8n).** New `/ai` routes and `ai_configs` / `ai_sessions` tables (migration `0046_ai_agent`) store one agent config per instance with encrypted API key, system prompt, context window, temperature/max tokens and timeout. OpenAI-compatible providers keep per-contact history, Dify stores `conversation_id`, and webhook/n8n receives a JSON payload and accepts plain text or common JSON reply fields. Manager gained the **IA / Bots** section with provider tabs and session cleanup; Baileys and Cloud inbound paths both dispatch text messages. See `docs/wiki/recursos-avancados/ai-agent.md`.
- **Chatwoot parity options.** Added `signMessages` + `signDelimiter`, `conversationPending`, `reopenConversation` and `ignoreJids` to Chatwoot configs/API/Manager (migration `0045_chatwoot_options`). Pending conversations call `toggle_status`, resolved conversations are reopened before forwarding, ignored JIDs are skipped for text/media, and agent replies can be signed with the sender name.
- **Per-instance Webhook Base64 and behavior toggles.** New `webhookBase64` override (null inherits global `WEBHOOK_FILES`) controls base64 embedding per instance while still allowing S3/local media processing when disabled; `readStatus` marks only Status broadcasts as read; `syncFullHistory` controls the full history request on device link (migration `0044_instance_webhook_base64_behavior`). All three are exposed in the Manager.
- **Webhook and event settings match Evolution API's per-channel model.** Instance settings now have an explicit webhook enable toggle, `webhookByEvents` (appends the event name to the webhook URL), and independent event subscriptions for Webhook, WebSocket, RabbitMQ, NATS, Kafka and SQS — stored in new `*_events` columns (migration `0043_instance_channel_events`). Each channel filters only the events selected for it; an empty channel list inherits the instance `events` for backwards compatibility, while `NONE` means explicitly no events (unmark all). The manager replaces the tri-state producer selects with switches (off by default), groups events per channel in tabs, adds Mark All / Unmark All and renders every backend-supported event as a switch, including `SEND_MESSAGE` (message sent), `BUTTON_CLICK`, `PICTURE`, `USER_ABOUT` and `PASSKEY` (pairing) which were previously missing from the UI. Chatwoot, Typebot and S3 options also use the same switches, and the advanced settings expose the existing reject-call message field.
- **Settings updates no longer require connecting an instance.** `PUT /instance/settings`
  accepts the same `webhookUrl`, `subscribe`, producer and send-delay fields as
  `POST /instance/connect`, persists them, and updates a running client in place
  without starting, restarting or reconnecting it. This removes the connect side
  effect from webhook sync workflows.
- **Receipt webhooks include original message direction.** When message history
  is stored, `Receipt` payloads add `data.MessageFromMe` (a map of message ID to
  boolean) derived from the stored message's `IsFromMe`. Ids with no known
  direction are omitted so consumers can still fall back.

## 1.4.1 — file-backed media, SDK, and browser video

Read [the release notes](.github/release-notes/1.4.1.md) first: media handling streams through spool files end to end, object keys are redelivery-stable, and `/send/transcribe` keeps the server's normal timeouts.

### ✨ Features
- **Peer video orientation is honored in the manager.** The bridge
  forwards the RTP display orientation as a `0x04` control frame
  (deduplicated; clockwise quarter turns) and the calls page rotates
  portrait frames upright on the canvas. Outbound camera capture is
  portrait-aware: portrait cameras encode a portrait stream instead
  of a stretched landscape frame.
- **Typebot now has a manager page.** Instance settings gain a Typebot
  section (enabled, viewer URL, flow name, description, session expiry,
  finish keyword, unknown-message fallback, per-message delay,
  listening-from-me / stop-from-me toggles, linked sessions with
  pause/resume/end) over the existing instance-token API. The backend
  intentionally allows several bots per instance (first enabled wins);
  the section edits the active one.
- **SDK Phase 2: generated OpenAPI types + `client.raw()`.** All 631
  swagger definitions now generate as a typed `ApiTypes` namespace
  (`sdk/typescript/src/generated/types.ts`, via `scripts/gen-types.mjs`
  with a `--check` freshness mode run by the publish script), giving
  compile-time shapes for the long tail (groups, Cloud, newsletters)
  through the new `client.raw<T>(method, path, body?)` escape hatch.
- **Browser camera sends video in manager calls (Phase 2).** Joined
  video calls gain a Share camera toggle: `getUserMedia` frames are
  drawn to a 640x360 canvas and encoded as Annex-B H.264
  (`avc1.640028`, ~700kbps, IDR every ~2s) into the media bridge.
  Peer PLI/FIR now surfaces as a payload-less `0x03` control frame so
  the encoder forces an IDR on demand. A small self-preview shows
  while sharing. Camera access needs a secure context (HTTPS /
  localhost), as with any `getUserMedia`.
- **Albums and base64 media no longer buffer whole payloads.** Album
  items spool to temp files during preparation (URL fetch and streamed
  base64 decode) and are read back one at a time at send — or streamed
  for large MP4s — instead of holding up to 30 items in RAM; spool
  files are cleaned up on success, prepare failure, and rollback.
  `/send/media` JSON base64 now decodes by streaming into a spool file
  (`SendMediaBase64`): small payloads behave exactly as before, large
  documents/MP4s upload from disk, invalid base64 stays a 400. The
  encoded JSON string itself remains in memory once (bounded by
  `MAX_UPLOAD_BYTES` at the route guard) — multipart/URL are the
  fully-streaming paths for giant files.
- **Inbound media always lands on disk first.** WhatsApp Web
  attachments (including stickers and associated-child media, with
  lying or absent declared lengths) download to a spool file; the
  real size decides between a bounded read-back for the in-memory
  flows and streamed storage. Cloud inbound media jobs stream the
  Graph download to a spool file (SHA-256 checked as it copies) and
  store via reader/AdoptNew instead of buffering up to 100MiB.
- **Cloud media uploads and downloads stream instead of buffering.**
  The Cloud channel uploads spool files to Meta via a new reader path
  (multipart assembled in a temp file, declared-size caps enforced
  before upload, local copy saved from the seeker); transcription
  spools audio and its OpenAI multipart body to disk (single copy);
  `/message/downloadmedia` serves the local store copy when present
  and otherwise streams the WhatsApp download to a spool file under
  `MAX_UPLOAD_BYTES` (declared length refused up front) instead of
  buffering unbounded bytes for the data URL.
- **Status media over 64 MiB now streams from disk instead of being
  rejected.** Multipart uploads the parser spooled and URL downloads
  past the in-memory limit go through a new `SendStatusMediaStream`
  (file-based probe/thumbnail for video; streamed images carry no
  thumbnail/dimensions and large WebP is rejected with a clear error).
  The shared deliver tail guarantees both paths behave identically.
- **Official TypeScript SDK (`@wamux/sdk`, in `sdk/typescript/`).**
  Zero-dependency client on global `fetch` covering the core surface:
  server health/stats, instance CRUD + connect/QR/pair, send
  (text/link/media multipart-or-URL/contact/poll/location), chats +
  history with `hasMore`, message react/edit/delete/download, and user
  info/check/avatar(s)/block. Admin vs instance-token clients via
  `withInstanceToken`; envelope unwrapping; `WaMuxError` carries the
  API's stable error `code`. Long-tail endpoints remain on the
  OpenAPI/wiki contract for now.
- **Peer video now renders in the manager calls panel.** Inbound
  Annex-B H.264 from the media bridge is converted to AVCC and decoded
  with WebCodecs onto a canvas (SPS/PPS cached in-band, drop-deltas when
  the decoder falls behind, synthetic 30fps clock since bridge frames
  carry no timestamps). Browsers without `VideoDecoder` keep the
  audio-only notice.
- **Chatwoot now has a manager page.** Instance settings gain a Chatwoot
  section (enabled, base URL, account/inbox IDs, write-only agent token and
  webhook secret, public webhook URL with copy button, linked sessions
  with unlink) over the existing instance-token API. Creating a second
  config for an instance is now refused with `409 CHATWOOT_CONFIG_EXISTS`
  instead of silently shadowing the first row, which reads/writes only
  ever see.
- **`POST /user/avatars` resolves a whole chat list in one call.** Up to
  100 numbers per request (string or array, like `/user/info`), one result
  per input in input order. Cache hits cost no limiter tokens, duplicates
  and PN/LID forms of the same chat collapse into one WhatsApp query, and
  the limiter is charged once per unique uncached JID. Empty `url` with no
  `error` is a definitive no-picture (newsletters/broadcasts settle
  immediately instead of timing out); tagged per-item errors
  (`rate_limited`, `timeout`, `error`) mean "not fetched" and must
  not be cached as missing. Malformed numbers are rejected up front by
  JID validation (400) like every /user route. When every fetched entry is rate-limited the
  endpoint answers `429 AVATAR_RATE_LIMITED` like the single-avatar one.

### 🐛 Fixes
- **Typing indicators now arrive from group members too.** Receiving side
  subscribes the group JID when the first group message of a session
  arrives (DMs unchanged); a live pair spike showed the baseline
  delivering nothing and the group subscription delivering `composing`
  with `Chat`=group and `Sender`=participant. Outbound group chatstate
  needed no change — it already routed once delivery was unlocked.
- **Media spool temps no longer leak or fill the disk silently.**
  Multipart temp parts are removed after every upload request (the guard
  now defers `RemoveAll`), crash-orphaned `.incoming-*` spool files are
  swept after 24h even with retention disabled, and spooling paths
  (outbound URL/media, inbound large/unknown-size downloads, multipart
  intake) refuse up front with a clear error when the filesystem cannot
  hold the declared size instead of dying mid-copy.
- **Object-store keys are stable across redeliveries; transcribe keeps
  normal timeouts.** Random per-upload keys orphaned a copy on every
  redelivery (dedupe TTL expiry, restart, retried Cloud media job);
  keys now derive from instance + message + an author hash, so a
  redelivery overwrites its own object while another tenant or sender
  still gets a different key (measured: 1000 redeliveries went from 1000
  objects to 1). `/send/transcribe` keeps its size cap but no longer
  extends read/write deadlines to an hour — stalled clients are dropped
  at the server's `ReadTimeout` (5m) like any other route.
- **Instance settings sections no longer reload in a loop.** The
  mount-load hook keys on the load function's identity; inline closures
  changed identity on every render the load itself triggered, re-running
  the fetch endlessly (with instant responses this starves the event
  loop outright). All settings sections now pass stable callbacks.


## 1.4.0 — security hardening, manager calls, and typing indicators

Read [the release notes](.github/release-notes/1.4.0.md) first: stored-media serving changed (non-passive types are now attachments), object-store keys are per instance and per author, and migration `0042` backfills phone-side reads.

### 🔒 Security
- **A resent message id can no longer rewrite someone else's message.** The
  sender picks a message id and every group member sees it. A content upsert
  now only replaces a row written by the same author (or a receipt
  placeholder), inbound media never replaces a stored file (`SaveNew` /
  `AdoptNew`), and ids ending in `.audio` / `.preview.jpg` are refused so they
  cannot name another message's companion file.
- **Object-store keys are per instance and per author.** Inbound media was stored
  as `wamux-medias/<messageId><ext>` (Cloud: the sender's file name) in a
  bucket shared by every instance, so tenants and senders could overwrite each
  other's objects. Keys are now `<instance>_<message>_<author hash><ext>`
  (Cloud API: `<instance>_<message>_<file name>`, Meta assigns those ids). A
  redelivered message overwrites its own object instead of adding a copy;
  existing objects and their URLs are unchanged.
- **Chatwoot webhooks reject replays.** `X-Chatwoot-Timestamp` must be within
  5 minutes, and a message id is acted on once, so a captured delivery can no
  longer resend an agent reply.
- **`wamux-mcp` HTTP no longer runs open.** Without `WAMUX_MCP_HTTP_TOKEN` it
  refuses to listen on anything but loopback, and requests carrying an
  `Origin` header (a web page) are refused.
- **Stored media can no longer run as a page.** A file's type comes from its
  sender: anything but raster images, audio, video and PDF is now served as an
  `application/octet-stream` attachment, always with `nosniff` and a sandbox
  CSP. The manager also re-types such blobs before making `blob:` URLs, and its
  page now sends a Content-Security-Policy (inline scripts allowed by hash).
- **Embedded Signup state is single-use and per instance.** The public callback
  accepts a state once, so a leaked state cannot swap in another account's
  WABA, and `/cloud/embedded/assets` only answers the instance that started it.
  A failed callback now needs a new signup.
- **Request bodies are capped everywhere.** 16 MiB on every route without files,
  public ones included; file routes and `/send/transcribe` keep
  `MAX_UPLOAD_BYTES`, now also enforced on chunked JSON bodies.
  `/send/transcribe` keeps the server's read timeout: only file uploads get
  the one-hour window.
- **CORS wildcards keep their scheme.** `https://*.example.com` no longer admits
  `http://` origins.
- **Startup warns when stored secrets are encrypted under the admin key.** Set
  `WEBHOOK_HMAC_ENCRYPTION_KEY` (or `GLOBAL_ENCRYPTION_KEY`) so
  `GLOBAL_API_KEY` can be rotated independently.

### 🐛 Fixes
- **Group avatars now show in the manager, and missing pictures are not
  errors.** `ChatAvatar` never fetched group pictures (a wrong assumption
  that the avatar endpoint cannot resolve group JIDs — it can), so groups
  always showed the generic glyph. Groups now fetch through the same
  endpoint (channels still show the glyph: newsletter avatars time out
  there). The backend avatar service also maps not-set/hidden pictures
  to `200 data:null` with a cached miss instead of propagating WhatsApp's
  error text as a 500. Avatar rate-limit defaults raised (120/min, burst
  20 — sized for a chat-list load) and the UI retries rate-limited
  avatars with jittered backoff instead of caching the failure for the
  session (transient 429s may still appear in DevTools on a cold load).
- **Browser media-bridge clients can authenticate; outgoing calls survive
  sibling dismissals.** The `/call/media` WebSocket sat behind the
  header-auth group, so ticket-authenticated browser clients got a 401
  before the handler's ticket logic ran — ticketed media requests now
  pass through to the handler's own auth. The vendored meowcaller's
  dismissal guard also honors peer acceptance on outgoing calls (they
  stay in the Calling phase until first RTP), so the echo of our own
  sibling dismissal no longer tears down a just-answered outgoing call.
- **Typing indicators (`composing`) now reach recipients in LID-addressed
  chats.** `POST /message/presence` sends the raw chatstate node, which
  WhatsApp routes in the conversation's addressing mode: addressed to the
  phone-number JID it was silently dropped (verified live both
  directions, phone and companion recipients). The service now resolves
  the recipient's LID when known and addresses chatstate there, and
  subscribes to the recipient's presence first (the server only relays
  chatstate between mutually subscribed devices; subscriptions reset on
  reconnect). Receiving side: an instance now auto-subscribes to a 1:1
  peer when their first message arrives (both addressing forms), the way
  phones subscribe on chat activity. Receiving instances should still
  run `alwaysOnline` — unavailable devices are skipped by the server.

### ✨ Features
- **Manager calls panel.** New Calls page lists an instance's active calls
  (2s polling), starts outgoing voice/video calls, and answers/rejects/ends
  them. "Join audio" opens the media bridge in the browser — microphone
  captured and resampled to 16 kHz PCM, peer audio played back (video
  frames are not rendered in the browser). Attaching the bridge to a
  ringing call answers it, as with the API.
- **`POST /send/contact` can send several contact cards at once.** The
  optional `contacts` array (`[{fullName, phone, organization}]`, plus an
  optional `displayName` title) sends a `ContactsArrayMessage` when it has
  2+ entries — the same shape Baileys, WAHA (`sendContactVcard`) and
  Evolution API expose — and keeps the single-card shape for one entry.
  The legacy `vcard` object is unchanged; sending both is a 400. The
  Cloud channel maps the array onto its existing multi-contact payload.
  History rows for contact arrays now carry the display name instead of
  empty text.
- **Instance-to-instance calls now activate media.** Two WaMux instances
  on opposite ends of a call previously looped (the caller's
  accepted-elsewhere dismissal tore down the answering instance) and,
  with that survived, never bridged RTP (caller and callee allocated
  different relays). meowcaller is now vendored in
  `third_party/meowcaller` with two WaMux patches — ignore
  dismissal terminates once this device accepted, and prefer the
  FNA-marked relay endpoint on both sides — wired via a `go.mod`
  `replace`. See `third_party/meowcaller/WAMUX_FORK.md`. Verified live:
  instance↔instance audio measured on both bridges, and tone/phone
  audio in both instance↔phone directions.
- **`POST /message/edit` now edits media captions.** Editing an image,
  video or document message sends the same media type carrying the new
  caption, matching what WhatsApp clients send; the media itself is
  unchanged. Types WhatsApp does not let the sender edit (audio, stickers,
  polls, ...) are now rejected up front with `WHATSAPP_EDIT_RESTRICTED`
  instead of sending a text edit the peer ignores. Inbound edits that arrive
  while their original is still landing (e.g. still downloading media) are
  now re-verified once the original is stored instead of being dropped;
  unverifiable edits are still dropped.

### 🐛 Fixes
- **Manager unread badges now clear when a chat is read on the phone.** A
  read receipt from this account on another device — WhatsApp mirrors phone
  reads to companions as a plain `read` receipt from the account's own JID,
  not `read-self` — advances the chat's read position (canonical and
  alternate JID forms) and clears the marked-unread flag, like the existing
  app-state path. Previously the receipt only fired its webhook and flipped
  message statuses, so chats read on the primary device kept showing as
  unread in the manager until opened there. Migration `0042` backfills
  `chat_reads` from inbound messages already marked `Read`/`Played` (that
  status on inbound rows only ever came from phone reads), clearing badges
  that were stuck before this fix. It only ever moves a position forward.

## 1.3.0 — real calls, Chatwoot, and the hypermeow engine

Read [the release notes](.github/release-notes/1.3.0.md) first: the Go module
moved to `github.com/wamux-dev/wamux`, the engine swapped to hypermeow
(a few inbound webhook fields are gone), and migrations `0040`–`0041`
run on start.

### 📦 Dependencies
- **Module renamed: `github.com/felipeestevanatto/wamux` →
  `github.com/wamux-dev/wamux`** (org transfer). GitHub redirects keep
  old clone URLs working; downstream Go consumers should update imports
  at the 1.3.0 boundary. GHCR images publish under
  `ghcr.io/wamux-dev/wamux` from this release (older tags remain under
  the old namespace). See `FORK_NOTES.md` for the transfer checklist.
- Bumped `github.com/pion/dtls/v3` to v3.1.14 (via meowcaller), fixing
  CVE-2026-135388/135389/135390/135392 that failed the Trivy image scan.
- **Engine swap: `go.mau.fi/whatsmeow` → `github.com/polymorfa/hypermeow`**
  (pinned to `v0.0.0-20260906031440-90f9e4ec2c88`, the revision meowcaller
  targets — newer hypermeow restructured the dispatch loop meowcaller's
  raw `<call>` hook reflects into), the fork the pure-Go VoIP library
  (meowcaller) builds on — prerequisite for real voice/video calls. The fork's proto predates a few recent
  whatsmeow fields, shimmed via protobuf unknown fields: sticker-with-sound
  (Message field 134 + StickerMessage field 26) keeps working, blocklist
  responses keep their `Items/PN/Active` shape via a local response type,
  and `IsNewsletterStatus` is read from hypermeow's bool instead of
  `StanzaTag`. Golden webhook payloads lost only the fields hypermeow
  predates (`StanzaTag`, `IsSpoiler`, `IsGroupMentioned`, `IsBotForwarded`,
  `IsAudioSticker`, two `MsgBotInfo` fields). Full Go suite green; live
  session-store compatibility verified against the running deploy.
- Bumped `github.com/klauspost/compress` (indirect, via minio-go) from v1.20.0
  to v1.20.2, fixing CVE-2026-116591 (HIGH, denial of service via crafted zstd
  compressed input in `compress/zstd`) that failed the Trivy image scan.
- Image bases moved to `alpine:3.25.0` and `golang:1.27.5-alpine` (Go 1.27.5),
  which carries **FFmpeg 9.1** instead of 8.1.4. Alpine stable branches never
  take major version bumps, so this requires the base move; the build and
  runtime stages stay on the same Alpine major.minor (musl). All FFmpeg/ffprobe
  command shapes used for media sends (Opus conversion, GIF to MP4, video
  thumbnails and probing) verified against FFmpeg 9.1.
- Bumped direct Go dependencies: `golang.org/x/net` v0.62.0 → v0.65.0 (fixes
  GO-2026-7051, reachable through outbound HTTP calls; `govulncheck` reports 0
  vulnerabilities again), `gabriel-vasile/mimetype` v1.4.15 (retracted) →
  v1.4.16, `minio-go/v7` v7.4.1, `nats.go` v1.56.0, `amqp091-go` v1.17.0,
  `x/image` v0.49.0, `modernc.org/sqlite` v1.64.0 and `goccy/go-json` v0.12.0.

### ✨ Features
- **Real voice/video calls with a media bridge.** `POST /call/start`
  (`{number, video}`), `/call/accept`, `/call/end`, `GET /call/active`,
  and `GET /call/media/{callId}` — a WebSocket carrying PCM16LE 16 kHz
  audio frames and Annex-B H.264 video access units both ways — powered
  by meowcaller's pure-Go VoIP stack on the hypermeow engine (wrapped
  pre-connect in StartClient; inbound offers still flow through the
  existing CallOffer webhook/auto-reject path). Attaching the bridge to
  a ringing call answers it. `/call/reject` now routes through the VoIP
  engine when the call is tracked, falling back to the raw reject
  stanza otherwise.
- **Chatwoot integration (API-first).** Per-instance Chatwoot config
  (token/webhook-secret AES-encrypted at rest, never returned),
  WhatsApp↔Chatwoot contact/conversation mapping, inbound text+media
  forwarded as incoming Chatwoot messages, and a secret-signed webhook
  receiver that routes agent replies (text and attachments) back to
  WhatsApp. 1:1 only; groups/status/own messages ignored; no tick sync
  or manager page yet. Migration 0041.
- **File-backed media pipeline for unknown-size attachments.** Inbound
  media with no declared length previously downloaded fully into RAM
  (`[]byte` + base64 + JSON copies, unbounded). It now downloads to a
  temp file via whatsmeow's `DownloadToFile` and only enters memory when
  the real size fits the webhook base64 limit; larger files are stored
  streamed like declared-large ones. Outbound URL sends with a known
  `Content-Length` above 64 MiB likewise spool straight to disk instead
  of reading a 64 MiB head first.
- **SQS event transport.** Per-instance `sqsEnable` publishes events to
  one global SQS queue (`WAMUX_SQS_QUEUE_URL` + standard `AWS_*`
  credentials, SigV4-signed Query API with no AWS SDK). Message
  attributes carry instance/queue/event; FIFO queues use the instance id
  as group and a payload-hash deduplication id. Manager gains an SQS
  enable select next to Kafka.
- **Kafka SASL/TLS for managed clusters.** `KAFKA_SASL_MECHANISM`
  (`PLAIN`, `SCRAM-SHA-256`, `SCRAM-SHA-512`), `KAFKA_SASL_USERNAME` /
  `KAFKA_SASL_PASSWORD`, `KAFKA_TLS_ENABLED` and
  `KAFKA_TLS_INSECURE_SKIP_VERIFY` env vars. Invalid combinations disable
  the producer loudly instead of silently connecting unauthenticated.
- **History-sync progress fields on the Baileys channel.** `HistorySync`
  webhook events now carry additive `progress`, `chunkOrder`, `syncType`,
  `isLatest` and storage counters (inserted/skipped/failed) next to the raw
  payload, mirroring the Cloud channel's chunk event — subscribers no
  longer parse the whole proto to track an import.
- **Auto-mentions from `@number` tokens in group sends.** `@<digits>`
  already typed in the text/caption now resolve to that participant's
  mention JID automatically (best-effort: a failed group lookup logs and
  sends untagged rather than failing). Explicit `mentionedJid` and
  `mentionAll` merge into one `ContextInfo` instead of the explicit list
  overwriting the mention-all list.
- **Newsletter follow/leave/mute endpoints.** `POST /newsletter/follow`,
  `/leave`, `/mute` and `/unmute` (previously only live-updates
  subscription existed), wrapping the whatsmeow follow/unfollow/mute-toggle
  calls.
- **`gifAttribution` passthrough on media sends.** `POST /send/media`
  accepts `gifAttribution` (`GIPHY`, `TENOR`, `KLIPY`) as a JSON field and
  multipart form field, mapping to the proto `VideoMessage.gifAttribution`
  so clients show the source credit on GIF bubbles. Unknown values are
  rejected with an error instead of being silently dropped. The multipart
  path also stopped dropping `viewOnce`, `gifPlayback` and
  `forwardingScore`.

### 🐛 Fixes
- **Inbound group messages were dropped as duplicates.** On hypermeow a
  group stanza first dispatches the sender-key-distribution message as a
  `Message` event, then retries and dispatches the real content under
  the same id; the dedupe recorder consumed the id on the preview, so
  the real message was dropped as a repeat. Phones received the
  messages, WaMux history/webhooks did not (found by two-instance peer
  testing). Ignore-typed previews no longer consume the dedupe slot.
- **Join-request approvals by phone number hung ~2m30s.** LID-addressed
  groups key requests by LID and silently drop PN-addressed approval
  IQs. Approvals now resolve PN→LID from the raw request-list IQ (its
  `phone_number` attrs, which the typed API drops) with a bounded
  fallback and a fast, clear error instead of the hang.
- **Block/unblock on LID accounts.** The Sep engine's blocklist IQ lacks
  `pn_jid` for blocks (server 400) and the "+"-prefixed PN form hangs;
  block/unblock now resolve the (LID, PN) pair and send the raw IQ with
  both attrs, and blocklist reads preserve `pn_jid`/`active`. Also
  `/user/info` and `/user/check` accept a single-string `number` (the
  JID middleware's normalization broke the []string bind).
- **Kafka producer crashed the process on first publish** when no
  SASL/TLS was configured: a nil `*kafka.Transport` panics in kafka-go's
  pool grab. The default transport is now substituted explicitly, and
  `Produce` recovers panics from the client as errors.
- **Inbound sticker-with-sound media was never downloaded.** The media
  block keyed only on the top-level `stickerMessage`, but sound stickers
  arrive wrapped in field 134 — history recorded the row while the image
  and embedded clip were never fetched (found by two-instance peer
  testing; live-verified fix: audio now stored and served).
- **`downloadmedia` with `{id, audio: true}` now serves the stored clip.**
  It previously demanded a full proto payload, which sticker-with-sound
  fields don't survive in JSON on engines without the generated fields.
  Sticker sends also accept base64/data-URI sticker bytes (mirroring
  album media), so animated stickers no longer need a public URL.
- **`/user/info` and `/user/check` accept a single-string `number`.** The
  JID middleware normalizes `number` to a JID string, but the DTO bound
  `[]string`, so the common single-number shape always 400'd on unmarshal.
- **Global history search and react validation.** `/chat/history/search`
  rejected an empty `chat`, breaking the manager's cross-conversation
  palette search (the service already supports all-chats search);
  `/message/react` without an id returned 500 instead of 400.
- **Manager shows the server's error message again.** The API client rejected
  with plain objects, so the `error instanceof Error` checks used across the
  manager never matched and every failure showed a generic fallback (login
  also misclassified 403s). Rejections are now an `ApiError` carrying the
  HTTP status.
- **`forwardingScore` now applies to Buttons, Product and Event messages**
  (and their ephemeral timer reaches `ContextInfo` too). The forwarding and
  context switches lacked those three message types, so the score was
  silently dropped for them.
- **Media-by-URL sends send a descriptive `User-Agent`.** Caller-supplied
  fetches (media, album items, stickers, link previews/thumbnails, product
  images) used Go's default agent, which some hosts (e.g. Wikimedia) answer
  with 403; the downloads now carry `WaMux/1.0`.
- **Reaction removal works with an empty reaction.** `POST /message/react`
  rejected `reaction: ""` (and an omitted field) with 400; an empty reaction
  now removes the existing one, like the literal `"remove"` already did.
- **`GET /instance/info/{id}` returns 404 for a missing instance** (and 400
  for a malformed id) instead of 500; other lookup failures stay 500.
- **The webhook can be cleared via the API.** Sending `"webhookUrl": ""` to
  `POST /instance/connect` now clears the instance webhook; omitting the
  field still leaves it untouched (previously no value could clear it).
- **Manager: voice-note recording.** The composer gained a microphone
  button (replacing send while the draft is empty, WhatsApp-style) with a
  recording bar — live timer, cancel, send — that uploads the clip through
  the existing audio send path. Recording now behaves like WhatsApp's: a
  live waveform while talking, pause to preview what was recorded (with
  seekable playback), resume to continue the same take, or trash to
  discard it; the timer excludes paused time.
- **Manager: emoji picker, skip-link, live announcements, denser dashboard.** The composer gained a curated emoji grid; the layout gained a skip-to-content link and screen-reader announcements for messages arriving outside the open chat; the messages-per-day chart now zero-fills quiet days so gaps keep their slot on the axis.
- **Manager: global palette search and chat media gallery.** Ctrl/Cmd+K
  now searches message text across every instance/conversation (debounced,
  deep-links into the thread at the exact hit via `?instance=&chat=&jump=`,
  also used by notification clicks), and the thread header gained a media
  gallery grid fed by per-type history queries. Opening a gallery item
  older than the loaded pages now shows just that item instead of the
  wrong viewer position.
- **Manager: browser notifications and installable PWA.** An opt-in header
  bell requests Notification permission and alerts on inbound messages
  while the tab is hidden (clicking opens the conversation). The manager
  ships a manifest, icons and a network-first service worker under
  `/manager/`, making it installable; the Go server now serves those files
  alongside the SPA and never caches the worker itself.
- **Delete-for-everyone now enforces WhatsApp's rules up front.** The
  delete route previously revoked blindly: out-of-window or foreign
  revokes were silently ignored by recipients while the local copy was
  tombstoned anyway, and failures surfaced as opaque 500s. It now
  pre-validates like edit does (own message, matching chat, two-day
  window from the stored timestamp) and returns stable 400 codes
  (`WHATSAPP_DELETE_TIME_EXPIRED` / `WHATSAPP_DELETE_RESTRICTED`), which
  the manager localizes in its delete/edit toasts (`ApiError` gained a
  `code` field).
- **Manager: message actions and per-chat drafts.** Bubbles gained an
  actions menu (reply with a quote chip in the composer, edit your own
  text messages in place, delete for everyone with confirmation, copy
  text), and composer drafts are now saved per conversation in
  localStorage instead of one global string following you between chats.
- **Manager: message reactions.** Bubbles gained a hover react button with
  a preset emoji picker (picking your current emoji again removes it), and
  incoming reactions render as chips on the reacted message instead of
  thread rows of their own. Own reactions are now also persisted to
  history (Baileys `React` previously never wrote a row, and Cloud
  reaction rows carried no target id), and the manager applies them
  optimistically so the chip appears/clears instantly with rollback on
  error.
- **Manager appearance preferences.** The header gained an appearance menu:
  accent color presets (green/blue/violet/amber, token-driven so bubbles,
  charts and sidebar follow) and a comfortable/compact density toggle for
  chat bubbles and settings cards, both persisted and applied pre-paint.
  Also: Inter is now actually loaded (self-hosted variable font instead of
  per-OS fallbacks), the dashboard connection chart uses theme tokens, and
  message bubbles get more vertical breathing room.
- **Manager stickers and reactions look like WhatsApp.** Stickers render
  borderless (no bubble background/padding) at sticker size, sound
  stickers carry a speaker badge that toggles the clip instead of a
  separate player, and reaction chips now overlap the bubble's bottom
  corner with per-emoji sender counts instead of sitting inline.
- **Animated stickers keep their animation.** Inbound stickers were
  re-encoded to a first-frame PNG for storage (and outbound webhook
  payloads likewise), freezing animations; animated WebP now stays WebP
  end-to-end (static stickers keep the historical PNG form).
- **Manager plays sticker-with-sound clips.** Sound stickers render their
  embedded audio with inline playback controls under the sticker image.
- **Stickers with sound are sent and preserved.** `POST /send/sticker`
  accepts an optional `audio` URL: the clip is uploaded as audio and
  embedded in the sticker inside the `audioStickerMessage` envelope real
  clients send (WhatsApp Web only; Cloud rejects it). Inbound sound
  stickers now keep their clip — downloaded beside the sticker image,
  pointed at by the new `audio_media_url`/`audio_mimetype` history fields
  (migration 0039), served at `GET /chat/media/{id}?audio=1` and via
  `POST /message/downloadmedia` with `"audio": true` — instead of silently
  losing the sound. The webhook already carried `IsAudioSticker` and the
  embedded `audioMessage` references.
- **Manager: Kafka toggle and send pacing in instance settings.** The
  webhook/producers card gained the Kafka producer select (parity with
  RabbitMQ/NATS/WebSocket) and per-instance send delay/jitter inputs
  (`sendDelayMs`/`sendJitterMs`, 0 = server default). Also fixed: the
  manager's connect helper synthesised `webhookUrl: ""` on every connect,
  which — since the API learned to treat an explicit empty string as
  "clear" — wiped the webhook on plain QR connects; only explicitly set
  fields are sent now.
- **MCP server grew tools and an HTTP transport.** `wamux-mcp` now also
  offers templates (list/send), polls, groups (list/info), and chat
  listings, and can serve a stateless `POST /mcp` endpoint (`-http` /
  `WAMUX_MCP_HTTP`, optional `WAMUX_MCP_HTTP_TOKEN` bearer auth) alongside
  stdio. Malformed Cloud webhook timestamps are now logged instead of
  silently falling back to the current time.
- **Cloud-only routes refuse WhatsApp Web instances cleanly.** Credentials,
  templates and business-asset routes now sit behind `cloudOnly()`, the
  inverse of `whatsAppWebOnly()`: a Baileys token gets 422
  `unsupported_on_channel` instead of an opaque missing-credentials error.
- **Cloud API send builders match Meta's rules.** Stickers no longer carry
  a caption and static stickers are capped at Meta's 100KB (animated keep
  500KB); mixed reply+URL button sets are rejected locally instead of
  earning a Meta error; product/product-list messages require body text
  and cap header/footer at 60 characters; contacts omit empty phone/email
  lists and derive `first_name` from the first name token; only one target
  (`to` or `recipient`) is sent per payload; an already-uploaded Meta
  media id (`MediaID` on the channel message) is sent as-is without a
  re-upload; template create/update keep the known components when Meta's
  response omits them instead of caching `null`; the app verify-token
  comparison is constant-time.
- **Cloud API media upload now sends the fields Meta requires.**
  `messaging_product=whatsapp` was missing and the file part was labelled
  `application/octet-stream` instead of the media MIME type. Template
  deletion by name+language deletes by hsm id when the synced row knows it
  (the name-based delete removes every language). Graph rate-limit codes
  that arrive on HTTP 400 (131048 etc.) are now retryable for idempotent
  calls, and mapped errors carry Meta's own message/details in `details`.
- **Cloud API: failed statuses are no longer dropped with their batch.**
  Meta sends `error_data` as an object (`{"details": ...}`) on failed
  delivery statuses; it was typed as a string, so the whole webhook change
  failed to unmarshal and every message/status in it was silently skipped.
  It is now kept raw and the detail text extracted either way. Inbound
  `edit`/`revoke` messages (coexistence numbers) are modelled like the
  Business-app echoes — edit rows point at the original with the new
  content, revokes tombstone the original in that chat — instead of blank
  rows; `type:"unsupported"` messages keep Meta's error text, top-level
  webhook errors are logged, and the signature fallback tries every
  configured app instead of only the first ten.
- **History reads are documented as eventually consistent.** Outbound
  messages are persisted asynchronously after the WhatsApp send returns and
  inbound ones via the event pipeline, so a just-sent message can take a
  moment to appear in `GET /chat/history`.

### 🧹 Cleanup
- Removed dead code superseded since the fork: duplicate `CreateAuthDB`, the
  single-hook `SetWebhookHook`, connected-instance repository getters
  (replaced by the paired-instance ones), unused label CRUD, proxy helpers, a
  MinIO constructor wrapper and unused cloud response types. Deliberate
  extension points (`WithHTTPClient`, cloud error predicates,
  `SendGuard.InFlight`) were kept.
- **CI now tests the stack that ships.** The security workflow's Postgres moved
  16 → 18 and RabbitMQ 3 → 4.3 to match compose and the smoke test; MinIO is
  one digest-pinned Chainguard build everywhere instead of floating `:latest`
  across two images. Bun, `govulncheck` (v1.11.0), Trivy (0.77.0) and
  `golangci-lint` (v2.16.0) are pinned, and every job has a timeout. The
  manager's dependencies were refreshed within their ranges (unused `date-fns`
  and `@types/uuid` dropped), and the stale merged `fix/high-severity-review`
  branch was deleted.
- **CI supply chain tightened.** Every GitHub Action is pinned by commit SHA
  (Dependabot keeps them current), repeated setup lives in composite actions,
  and the example compose files pin the app version to the `VERSION` file
  (guarded in the release workflow) instead of floating `:latest`, with the
  app service's container hardening copied over from the main compose.
- **Manager internals**: the Vite/Vitest configs are typechecked by the build,
  `console.error` is lint-banned outside tests, test setup/mounting is shared,
  and coverage is available opt-in via `--coverage`. The Cloud API client is
  its own module, polling goes through one `usePolling` hook, the settings
  page's proxy/storage/security sections are separate components with
  React Hook Form forms, and `Messages`' bubble/avatar/thread helpers moved
  out of the page file.
- **Shared helpers replace copied glue** (no behavior change): one
  ctx-aware client-ready poll (`EnsureClientConnected`, sentinels instead of
  string-matched errors) for the ten services that each had a copy, one
  `Instance()` extraction for the 125 handler copies, shared JSON handling
  across the five JID validators, one `ContextInfo` slot behind
  `SendMessage`'s three switches, and one temp-file helper for media
  probing/conversion. `CheckUser` and the newsletter service now take the
  request context. Returned error messages are English throughout.

## 1.2.0 — the official Cloud API, faster events, and accurate docs

Read [the release notes](.github/release-notes/1.2.0.md) first: some webhook
payloads change shape, and migrations `0018`–`0035` run on start (`0026` indexes
`messages`, which holds writes to it while it builds).

### 🚀 The Cloud API channel
- **WhatsApp Cloud API (WABA) channel.** Instances can select
  `WHATSAPP-BUSINESS` with encrypted Meta credentials, BSUID/phone identity,
  signed webhooks, phone registration, text/media/template/interactive sends,
  the 24-hour window, template/account events and diagnostics. Disabled by
  default with `CLOUD_API_ENABLED=false`.
- Cloud sends never auto-retry a `POST /messages` after an ambiguous timeout;
  the operation is surfaced as `cloud_send_outcome_unknown`.
- **BSUID identity continuity.** `user_id_update` merges old/new BSUIDs and phone
  identities into one canonical contact in one transaction, preserving message
  history and the latest service window. Contact/identity/reconcile endpoints and
  the `CloudIdentityChanged` event make repairs auditable.
- **Cloud observability and per-phone limits.** `/metrics` now exposes Graph
  request counts/latency, send/webhook results, signature failures, window
  expiries, media backlog, unknown outcomes and rate-limit state. Sends are paced
  per phone number, with a Postgres `cloud_rate_buckets` bucket shared by replicas
  and a memory/SQLite fallback.
- **Typed webhooks and unknown-field fallback.** Every known webhook field has a
  typed payload or explicit account-event handler; unknown fields return `200`
  and are stored with `event_type=unknown` instead of being dropped.
- **`wamuxctl`.** A separate operator CLI provides doctor, status, send,
  template, account-event, contact, raw API and coverage commands, with dry-run
  and token redaction.
- **Business Management and payload expansion.** Instance-scoped phone/WABA
  assets, code registration, analytics and catalog/product operations are
  available, along with CTA URL, product, product-list, catalog and contact-request
  message payloads.
- **Embedded Signup.** Server-side OAuth state, encrypted token storage, asset
  discovery and manager selection flow (`/cloud/embedded/*`).
- **Opt-in Groups, Calling and Flows programs.** Separate packages, routes,
  flags, migrations and CLI commands. Calling is a control plane only; media
  actions return an explicit 501 until a TURN/SFU service is attached.

### 🚀 Cloud API additions
- **Manager:** the Cloud API card gains a **Profile** tab (about, description,
  address, email, websites, category, picture), a **Blocked** tab, a
  coexistence option in Embedded Signup and a "sync contacts and history" panel
  with the 24-hour deadline, a **Send** action on approved templates (marketing
  templates can go through the Marketing Messages API), and the onboarding
  status of the Marketing Messages API. The whole card is now translated
  (Portuguese and English); it was English-only.
- **Coexistence.** Embedded Signup can onboard a number already used with the
  WhatsApp Business app (`{"coexistence": true}`), and `POST
  /cloud/coexistence/sync` asks Meta for the app's contacts and history.
  Messages sent from the phone app (`smb_message_echoes`) are stored and emitted
  as `SendMessage` (`fromBusinessApp`), history chunks are stored and reported as
  `HistorySync`, and the app's contacts become `Contact` events. They were only
  raw account events before.
- **Block list and business profile.** `/user/block`, `/user/unblock`,
  `/user/blocklist`, `/user/profileStatus` and `/user/profilePicture` work on
  Cloud instances; `GET/POST /cloud/profile` and `POST /cloud/profile/picture`
  manage the whole profile.
- **New messages:** media carousel on `/send/carousel`, and Cloud-only
  `/send/location-request`, `/send/call-button` and `/send/address` (India).
  Address and Flow answers arrive decoded in `data.nfmReply`.
- **Marketing Messages API:** `/send/template` with `"marketingMessages": true`
  (and optional `productPolicy`), plus `GET /cloud/marketing-messages/status`.

### 🐛 Fixes (Cloud API)
- **A Cloud (`WHATSAPP-BUSINESS`) instance no longer gets a WhatsApp Web
  session.** Routes that need WhatsApp Web (`/user/*`, `/group/*`, most of
  `/message/*` and `/chat/*`, `/label/*`, `/newsletter/*`, `/community/*`,
  `/call/*`) reached a service that, finding no client, started one: that paired
  a new device for the Cloud instance, could write the global proxy into its
  row, and failed after two seconds with "no active session found". They now
  return `422 unsupported_on_channel`, and `StartInstance`/`StartClient` refuse a
  Cloud instance outright.
- `/message/react` and `/message/markread` work on Cloud instances (they were
  advertised but went to WhatsApp Web).
- The Cloud capability report shows Groups, Calls and Flows as available when
  `CLOUD_GROUPS`/`CLOUD_CALLING`/`CLOUD_FLOWS` is on, instead of always "not
  implemented".
- Cloud webhooks carry what was parsed but dropped, without removing any key:
  button/list reply ids in `data.reply` plus a `ButtonClick` event, location
  coordinates, the replied-to message, the raw Meta message (`data.cloudMessage`)
  for contacts/orders/Flow replies, and the WhatsApp Web keys (`data.Info`,
  `data.Message`; `Chat`/`MessageIDs`/`Type` on receipts) so one parser reads
  both channels.
- Cloud events are handed to the global AMQP/NATS queues only when one is
  enabled, like WhatsApp Web events.
- Messages in a Groups API group were stored and sent to webhooks as a 1:1 chat
  with their author, and opened that author's 24-hour window. They now belong to
  the group (`Info.Chat` = group, `Info.IsGroup`, `key.participant`) and open no
  window; Typebot ignores them. Group receipts name the group and the member.
- Receipts carry Meta's `pricing`, `conversation` and `biz_opaque_callback_data`
  (as `bizOpaqueCallbackData`), plus the raw status in `cloudStatus`; they were
  dropped.
- `from_parent_user_id` is read, and each message in a batched webhook is
  matched to its own sender in `contacts[]` instead of the first one.
- The Embedded Signup URL follows `CLOUD_API_GRAPH_VERSION` instead of a fixed
  `v27.0`.

### ⚡ Performance
- `LOG_LEVEL` (`DEBUG`, `INFO`, `WARN`, `ERROR`; default `INFO`) sets the
  lowest level kept in the per-instance logs, and a filtered line is dropped
  before it is formatted. With `WARN`, an inbound message costs about a quarter
  less CPU (~22 µs → ~17 µs; a receipt ~13 µs → ~9 µs). The per-instance logs
  no longer keep `DEBUG` lines by default; set `LOG_LEVEL=DEBUG` to get them back.
- The `Message` webhook payload is built as a typed struct and encoded once,
  instead of encoded, decoded into a map, changed and encoded again. An inbound
  message costs about half the CPU and allocations (~61 µs/227 allocs →
  ~32 µs/101 allocs). The payload has the same fields and values, with two
  visible differences: keys inside `data` come in a different order (JSON
  objects are unordered; the golden files were regenerated), and integers above
  2^53 are now exact instead of rounded through float64.
- The `SendMessage` webhook for media sends and the `SendStatus` webhook no
  longer encode the message, decode it into a map and encode it again: media
  keys (`base64`, `base64Omitted`) are added by a typed wrapper, and a status
  message is encoded directly. Same content; keys may come in a different order,
  and integers above 2^53 are now exact.
- Events no instance subscribes to are no longer encoded to JSON and decoded
  again just to be dropped. With the default subscriptions (MESSAGE,
  SEND_MESSAGE), a receipt now costs about half the CPU and allocations
  (~16 µs/72 allocs → ~9 µs/36 allocs); receipts, presence and typing events are
  the most frequent ones. Global AMQP/NATS queues still receive every event.
  Webhook routing by subscription is now one function, `webhookWanted`, shared by
  `CallWebhook` and the pre-check.
- The URL pattern used for link previews on `/send/text` is compiled once instead
  of on every send (~7.4 µs and 50 allocations saved per text message).
- The manager's startup bundle is about 56 kB gzipped smaller. Home and Login are
  lazy-loaded, so zod and react-hook-form no longer load for signed-in visits, and
  each page's translations now ship in that page's chunk instead of up front
  (`i18n/namespaces.test.ts` fails if a file uses a namespace without importing it).
- The manager refetches stale data when the tab regains focus, so instance state is
  current after coming back to the tab.
- An open conversation in the manager refreshes with one request per incoming
  message, receipt or poll, instead of one per loaded page: the newest page is
  fetched and merged into the scrolled-back history (`utils/threadMerge.ts`).
- Icons and small helpers no longer ride in the shared startup vendor chunk, so
  each page ships only the icons it uses (about 5 kB gzipped less at startup).

### 📦 Dependencies
- Upgraded `go.mau.fi/whatsmeow` from 2026-11-16 (`19d61352436f`) to 2026-11-30
  (`189ca997a8a8`). What changes for WaMux:
  - **Group-mention, spoiler and audio-sticker messages are unwrapped.** They used
    to reach the webhook and history wrapped (`groupMentionedMessage.message`,
    `spoilerMessage.message`, `audioStickerMessage.message`), so history stored
    them as `unknown` with no text, Typebot never saw their text and audio
    stickers were not downloaded. Now `data.Message` holds the inner message
    (for example `conversation`), like any other message. **Integrations that
    read the wrapped shape must read the inner fields instead.**
  - `Message` webhooks gain three flags: `IsAudioSticker`, `IsGroupMentioned`,
    `IsSpoiler`.
  - Unencrypted media (encrypted hash equal to the plain hash) downloads
    instead of failing, and a hash or MAC mismatch fails at once instead of
    retrying every media host.
  - Event messages are sent with the `event` type and metadata the official
    apps use, instead of as text.
  - `REREQUEST_FROM_PHONE=false` (the default) is now fully honoured: the phone
    is no longer asked to resend some undecryptable messages anyway, and
    messages the sender dropped are never re-requested.
  - Undecryptable messages in the Meta AI side chat are ignored quietly instead
    of raising `UndecryptableMessage`.

### 🔒 Security
- Upgraded `github.com/gorilla/websocket` to the patched revision that fixes
  GO-2026-6278 (weak PRNG for WebSocket mask keys), clearing the eight
  govulncheck findings. CodeQL actions moved from v3 to v4 (Node 24).
- Clamped unsigned resource counters before publishing them as int64 metrics and
  signed version/quota settings before converting them to uint32, so malformed
  values can no longer wrap into unrelated numbers.
- Reject non-directory instance ids in the logger, contain media and log paths
  explicitly under their configured roots, and refuse to adopt a temp file from
  outside the media store. Log queries are now capped at 1000 entries so a query
  parameter cannot trigger an unbounded allocation.
- The image runs `apk upgrade` on its Alpine base, so the image scan no longer
  fails on fixed busybox and OpenSSL CVEs that a new base tag has not picked up.

### 📚 Docs
- The README has a hero image (`docs/assets/hero.png`, rendered from
  `docs/assets/hero.html` by `scripts/render-hero.sh`), a tested quick start
  that creates an instance, links it and sends a message, and a feature list
  that covers both channels.
- Swagger covers every route: about 130 operations were added (the whole Cloud
  API including Groups/Flows/Calling, the Cloud-only sends, `/metrics`,
  `/server/health`) and the spec was regenerated (it predated
  `POST /send/template` and the whatsmeow upgrade). `TestEveryRouteIsInSwagger`
  now fails when a route has no Swagger entry.
- The wiki's webhook examples showed a payload WaMux never sent (`"event":
  "MESSAGE"`, `data.key.remoteJid`, `data.message`); they now show the real one
  (`"event": "Message"`, `data.Info`, `data.Message`, `instanceId`), as do the
  receiver samples, the QR code, call and message-status examples.
- The event categories list all 21 real names and what each delivers; invented
  ones (`GROUP_UPDATE`, `MESSAGE_SENT`, `CONNECTION_UPDATE`...) are gone, and the
  default subscription (`MESSAGE`, `SEND_MESSAGE`) is documented.
- Wrong routes fixed (`DELETE /instance/logout`, `/label/list`,
  `/message/downloadmedia`, `/chat/history-sync`, no `/send/audio`); the API
  reference lists all routes; poll results, `/chat/ephemeral`, group settings
  and join requests, `/message/subscribe`, `/send/event`, `/send/status/*`,
  `/user/lid`, `/user/savecontact` and `/cloud/apps` are documented; the manager
  README matches the code.

### 🧹 Cleanup
- Removed the unreferenced upstream brand/donation images under `public/images/`
  and the manager's legacy upstream `localStorage` cleanup. The manager bundle
  was rebuilt without those strings; `make brand-check` guards shipped paths.

### 🔧 CI
- The archive comparison's "S3/HMAC/health" feature list is allowlisted, so gitleaks no longer treats it as a generic API key.
- A push to `main` that leaves `VERSION` on an already published release skips publish instead of failing.

## 1.1.0 — health, retention, and private media

Upgrade notes are in `.github/release-notes/1.1.0.md`.

### ⚡ Performance
- Audit writes are asynchronous and token reads are deduplicated per actor/target
  for one minute, so `/instance/all` no longer pays a DB insert per request. In a
  live 1,000-request benchmark it went from ~624 to ~1,277 req/s (baseline ~1,164).
- Per-instance log writers start with a 4 KB batch buffer and a 4,096-line queue
  instead of reserving ~450 KB each. Deleting an instance closes its writer and
  leaves a tombstone so a late background log cannot recreate it. Heap under a
  101-instance load dropped from ~76 MB to ~38 MB.
- `EncryptExistingTokens` no longer re-encrypts already-encrypted rows on every
  boot (reads hydrate the plaintext field). This removes one DB write and one log
  writer per instance at startup.
- `/instance/inventory` omits `health` for instances that never ran in this
  process, keeping the fleet response at its previous size.

### 📚 Docs
- Corrected the Evolution API comparison (Baileys, not whatsmeow), the WebSocket
  examples (instance tickets), the webhook retry description (exponential 2–60 s),
  the passkey CORS requirement (`CORS_ALLOWED_ORIGINS`) and the defaults for
  `WEBHOOK_FILES`/`MEDIA_LOCAL_STORE`.

### 🚀 Release
- **`main` publishes a pre-release; promotion is manual.** The version and
  `sha-<short>` tags are pushed without moving `latest`. **Actions → Promote
  release** retags the same digest to `latest` and `<major>.<minor>` and marks the
  GitHub Release latest. The publish job fails on an existing tag instead of
  overwriting it.

### 🔒 Security
- **Instance token can be omitted from event payloads.** `WEBHOOK_INCLUDE_TOKEN=false`
  removes `instanceToken` from webhook, RabbitMQ, NATS and WebSocket deliveries;
  `instanceId` and `instanceName` remain for routing. The default stays `true` for
  compatibility.
- **Tenant-configured endpoints are SSRF-guarded.** Webhook URLs, Typebot URLs
  and per-instance S3 endpoints now use the DNS-pinned guard. Loopback, RFC1918,
  link-local/metadata and CGNAT destinations require the explicit
  `INTEGRATIONS_ALLOW_PRIVATE=true` opt-in.
- **S3 is private by default.** The global bucket no longer receives a public
  `s3:GetObject` policy unless `S3_PUBLIC_READ=true`; media URLs are presigned.
  A per-instance `publicUrl` remains an explicit public-read signal.

### ✨ Features
- **S3 cleanup for expired media.** When message retention deletes rows, objects
  in the global MinIO/S3 bucket are removed only if no remaining message still
  references their URL. Per-instance S3 buckets are not pruned yet (they need a
  per-instance object tracker); this is called out as a remaining limitation.
- **Auxiliary-table retention.** The cleanup job can now prune
  `send_operations` (30 days by default), `chat_reads`, `chat_states`,
  `typebot_sessions` and `poll_votes` with per-table env knobs; `0` keeps a table
  forever. `evo_cleanup_deleted_total{table}` reports deleted rows.
- **Global message search.** `GET /chat/history/search` now accepts `q` without
  `chat`, searching every conversation of the instance with the same filters and
  keyset pagination. A new `(instance_id, timestamp DESC)` index backs the page.
- **Manager: Storage and Security sections.** Per-instance S3 (endpoint, bucket,
  credentials, test/remove), webhook HMAC (save, generate once, remove) and the
  connection health verdict are editable/visible from instance settings.
- **Idle runtime eviction.** `INSTANCE_IDLE_EVICT_MINUTES` (default `0`, off)
  removes a disconnected instance's in-memory client after the window, bounding
  memory for fleets with many offline instances. The DB row, JID and session are
  kept; a manual connect resumes it. A pending reconnect or in-flight pairing is
  never evicted.
- **Played status.** A `played` receipt now stores `Played`, above `Read` in the
  delivery order; late read/delivered receipts cannot move it back. The manager
  shows the played tick. History rows with WhatsApp status `PLAYED` import as
  `Played` instead of `Read`.
- **Socket watchdog.** `WATCHDOG_MODE` (`report` default, `on`, `off`) detects an
  instance whose state reads `open` but whose websocket is closed or whose
  keepalive is silent. Report mode logs; `on` rebuilds that one socket through the
  normal reconnect path, never logs out, and stops after `WATCHDOG_MAX_REBUILDS`.
  Unacked sends and a slow event queue are never triggers.
- **Per-instance health verdict.** `/instance/status`, `/instance/inventory` and
  `/metrics` expose the last event/inbound/ack, reconnect opens/drops in a
  10-minute window, conflicts, event-handler age and a verdict
  (`ok`, `reconnecting`, `looping`, `stalled`, `closed`) with reasons. Memory
  only, no DB/Redis I/O and no message content.
- **Local audit log.** Instance create/delete/rename, proxy/S3/HMAC changes,
  advanced settings and token reads are recorded in `audit_logs` with actor,
  action, target and a secret-free detail object. `GET /server/audit` (admin key)
  returns the newest entries. No external call.
- **Instance-scoped WebSocket tickets.** `POST /ws/ticket` now accepts an
  instance token and signs the instance id into the ticket. `/ws` subscribes that
  socket only to its own instance; the global key/ticket still opens any (or all)
  instance streams. Existing `?token=<global key>` integrations keep working.

### 🐛 Fixes
- **Reconnect backoff survives a 440 loop.** The counter was cleared on every
  `Connected` event; a replaced session opens briefly each attempt, so the
  budget reset forever. It is now cleared only after 60 s of continuous
  connection.
- **Non-retryable closes stop the loop.** Logged out, banned, primary-device-gone
  and replaced sessions persist a clear disconnect reason and suppress automatic
  reconnect; the session is kept for a manual connect. `RECONNECT_CONFLICT_LIMIT`
  (default 10, `0` = unlimited) caps consecutive 440s.
- **One bad row no longer drops a history batch.** A failed chunk is retried and
  then written row by row; the log reports inserted/skipped/duplicate/failed and
  why rows were skipped.
- **History depth is configurable.** `HISTORY_SYNC_DAYS`, `HISTORY_SYNC_MAX_MB`
  and `HISTORY_STORAGE_QUOTA_MB` replace the fixed 3650 d / 2 GB values
  (defaults: 3650 d / 10 GB / 10 GB).
- **Weak API keys are flagged.** A published example or a key shorter than 32
  characters logs a warning; the generated-key path is unchanged.

## 1.0.1 — albums, idempotent sends, and a clearer manager

Upgrade notes are in `.github/release-notes/1.0.1.md`.

### ✨ Manager
- Instance settings has a section list (connection, webhooks, events, proxy,
  behavior, danger). Webhook, events, proxy and behavior show when they have
  unsaved changes, and each save button stays on its own form.
- The inbox empty state links to Instances when nothing is connected. Storage
  warnings explain the limitation in plain language, with the server setting
  behind “how to turn this on”. A chat shows its name, with the number
  underneath, instead of a raw JID.
- An instance card opens that instance’s messages, its actions stay visible,
  and the list no longer stops at 24. Counts follow the selected language.
- `/messages` shows unread messages like WhatsApp: a count on each conversation, a
  divider at the first unread message, opening there, and a count on the jump-to-latest
  button while scrolled up. A chat counts as read when you reach its newest message, or
  when it is read on the phone. Older messages and recovered history start as read.

### 🔌 API
- `GET /chat/chats` adds `unread_count` and `last_read_at`, and `POST /chat/read` moves
  that position. It only tracks reading in the history: nothing is sent to WhatsApp, so
  no blue ticks (migration `0011`).
- **Albums** — `POST /send/album` sends 2–30 images/videos as one WhatsApp album, with
  per-item captions and the reply/mentions on the first item. Incoming album containers
  are classified as `album` and no longer stored as blank history rows.
- **Keyset history pagination** — `/chat/history` and `/chat/history/search` accept
  `keyset=true` plus the `before`/`before_id` cursor returned in `next_cursor`, so pages
  are exact even when many messages share one second. `GET /chat/history/capabilities`
  publishes the contract. The old `before`-only cursor still works.
- **Idempotent sends** — JSON `POST /send/*` except `/send/album` accepts an
  `Idempotency-Key`. A retry with the same body replays the first response without
  sending again; the same key with a different body is `409`. `GET /send/operations` and
  `GET /send/operations/:id` report the state (migration `0012`).
- **`/metrics` auth** — `METRICS_AUTH=admin` (default), `loopback` or `none`. The default
  now requires the global API key because the series include instance ids and queue depths.
- **Avatar cache** — `/user/avatar` caches a picture for 10 minutes and a missing picture
  for one minute per instance+JID+preview, so scrolling the manager no longer queries
  WhatsApp per avatar.
- **NATS JetStream** — `NATS_JETSTREAM=true` with `NATS_STREAM` publishes events through
  an existing stream, waits for the ack and uses a payload hash as the message id so a
  retry inside the duplicate window is not stored twice. A missing stream falls back to
  core NATS.
- **History sync request** — `POST /chat/history-sync` accepts `chat` + `timestamp` as
  well as `messageInfo`, clamps `count` to 100 and verifies group membership. An empty
  body is now `400` instead of a panic.
- **History pages** add `has_more` and `contract_version`; `next_cursor` is returned only
  when another page exists.
- **Idempotent sends** reserve a 32-character native WhatsApp id before transport
  (`planned_message_id`, migration `0013`) and reconcile a pending operation against the
  stored message when status is read.
- **Albums** store `album_id`/`album_index` (migration `0014`) and the manager renders one
  album container in item order.
- **Fleet inventory** — `GET /instance/inventory` returns connection state and a SHA-256
  owner fingerprint without tokens or raw JIDs.
- **`/metrics`** now exposes RSS, peak/virtual memory, heap, sys, goroutines, cgroup
  memory/CPU quota, GC count/pause, CPU seconds and uptime.
- **Chat state** — archived, pinned, muted and marked-unread state from WhatsApp events
  and history sync is stored (migration `0015`) and shown in the chat list.
- **LID mapping** — `POST /chat/lidMapping` batch-resolves up to 200 LIDs and phone
  numbers in both directions, returning `null` for unknown entries.
- **History filters** — `/chat/history` and `/chat/history/search` accept `after`,
  `until`, `type` and `from_me` in addition to the cursor.
- **Replay signing** — `wamux-replay-webhook` reads and decrypts the per-instance HMAC
  key from `instances.hmac_key`, so replayed events satisfy signature-checking
  consumers; `-hmac-key` remains a global override.
- **Avatar limits** — `AVATAR_RATE_LIMIT_PER_MINUTE` and `AVATAR_RATE_LIMIT_BURST`
  replace the hardcoded 30/min burst-5 (`0` disables).

### 🐛 Fixes
- **Button, carousel and product images** keep their real type. A PNG stays
  `image/png`, a still WebP is re-encoded as JPEG, and a video is sent only when
  the bytes are MP4. A header or card whose URL fails is not sent.
- **Albums** revoke the container and the items already accepted when a later
  item fails, and the API returns only the error.
- **Instance saves** no longer write the decrypted token back into the plaintext
  column. Encrypting a token also clears that column.
- **Idempotency-Key** covers every JSON send except albums. A retry of a location,
  poll, sticker, contact, interactive message or status was sent again.
- **Albums** fetch every item before sending the container. A URL item was
  downloaded from an empty address, and the API returned an error after earlier
  items had already been delivered.
- **WebP images** are re-encoded as JPEG before upload. The file was sent with a
  JPEG type and the original WebP bytes.
- **Chat list** preview skips a revoked message when the conversation still has
  an earlier visible one, instead of showing an empty tombstone.
- **`QRCODE_MAX_COUNT`** stops the instance. It restarted instead, with the count back at
  zero, so an unscanned instance rotated codes forever. `/instance/connect` starts again.
  The count now also survives the restart between batches of codes, or a limit above
  one batch was never reached.
- **Logout** finishes even if saving the state fails. WhatsApp has already ended the
  session by then, so it no longer answers `500` and leaves the client behind.
- **Message writes** are retried, since WhatsApp will not deliver an acked message again.
- **Inbound edits only apply from the original author.** The manager compares sender and
  direction before folding an edit into its target, and ingest rejects an edit whose
  stored target is missing/deleted, in another chat, or from another sender. Rejected
  edits are not stored and the webhook carries a `rejected` reason.
- **Caller-supplied media/link URLs always block private destinations.** DNS pinning and
  redirect revalidation still apply; `SSRF_PROTECTION` only remains as the explicit
  escape hatch for configured internal services.
- **Idempotency fingerprints are canonical JSON**, so a retry with the same fields in a
  different order replays instead of returning `409`.
- **Edit/delete immediately after a send** now writes the local tombstone/edit row even
  when the async outbound insert has not run yet. Edits reject inbound, deleted or
  older-than-15-minute targets with `WHATSAPP_EDIT_RESTRICTED`/`WHATSAPP_EDIT_TIME_EXPIRED`.
- **Inbound media is verified** against `FileLength` and `FileSHA256` before it reaches
  local/S3 storage; mismatches set `mediaError` and are not served.
- **Avatar queries** are cached for 10 minutes, misses for 15, invalidated by
  `Picture`/`Contact` events and limited to a 30/min burst-5 bucket per instance.
- **NATS JetStream** compares the stream's max message size with the expected event size
  at startup and logs the exact `--max-msg-size` to use; oversized events fall back to
  core NATS with an explicit warning instead of silently losing durability.
- **Shutdown flushes accepted events.** Webhooks wait for their backlog (bounded by the
  shutdown deadline) and NATS drains its publish buffer before the process exits, so a
  deploy no longer drops work that `Produce` had already accepted.
- **Album containers** no longer appear as blank `unknown` messages in history or the
  manager; the items are stored normally.
- **`POST /chat/history-sync`** no longer panics on `{}` and no longer asks for history
  from a group the account is not in.
- **Offline instances** read LID and phone chats as one, and rows stored under a LID move
  to the phone number at boot once it is known.
- Merged LID and phone chats add up their unread counts.
- A file upload accepts `ptv`, as URLs always did.
- Two nodes starting together could fail installing the message counters, and a Typebot
  cache could refresh twice. Both came up once tests ran in random order.

### 🧪 Project
- Tests run shuffled in CI, CodeQL and dependency review run on the code, and the image
  smoke test checks every migration was applied.
- Media uploads and URLs share one delivery path (`send_media.go`), and the repeated event
  JSON handling is one helper.

### ✨ Deployment
- whatsmeow moved to `19d61352436f` (16 November 2026), with libsignal 0.2.3.
  Block and unblock pass an empty blocklist hash so the API still returns the
  updated list. Message webhooks gain `StanzaTag` and still include
  `IsNewsletterStatus`.
- Image bases moved to `alpine:3.24.4`, `golang:1.27.4-alpine` and
  `oven/bun:1.4.4-alpine`. The Go module version matches the image.
- **A new install needs no configuration.** `docker compose up -d` works with no `.env`.
  `GLOBAL_API_KEY` is generated on first boot into `global-api-key` on the data volume,
  and is never logged. `DATABASE_SAVE_MESSAGES` now defaults to `true`, `CLIENT_NAME` to
  `wamux` and `OS_NAME` to `WaMux`.
- **`TRUSTED_PROXIES` defaults to private addresses**, so a reverse proxy on the same
  host, Docker network or LAN needs no setup. Public clients still cannot set their own
  address. `TRUSTED_PROXIES=none` restores the strict behaviour.
- **History sync stays within retention.** Messages `MESSAGE_RETENTION_DAYS` old or more
  and status posts are skipped, so a sync no longer writes rows the cleanup would delete.
- A missing MinIO/S3 bucket is created on start. It used to be left to the operator, and
  every upload failed until then.
- The image has a `HEALTHCHECK`.
- The image ships `wamux-replay-webhook`, a dry-run-first CLI for replaying the RabbitMQ
  webhook dead-letter queue with a plan hash and `-apply -confirm`.
- The compose examples default to `latest`, not `dev`. `docker-compose.yml` replaces
  `docker-compose.ghcr.yml`, reads an optional `.env` and uses port 8081, as do the
  others. `init-db.sql` is gone: databases are created on boot.
- `docker-compose.full.yml` no longer sends events to a sample `WEBHOOK_URL`, its admin
  consoles only listen on localhost, its passwords can be set in `.env`, and it boots:
  `minio/minio` is replaced.

## 1.0.0 — complete message history, large files, a React dashboard

Upgrade notes are in `.github/release-notes/1.0.0.md`.

### ⚡ Performance
- **Large media streams to disk** — files above `WEBHOOK_BASE64_MAX_BYTES` (5 MiB)
  are downloaded straight to a file and handed to the local store and S3/MinIO, so
  memory stays flat whatever the size. A file nothing would keep is not downloaded.
- **`ListChats`** — a skip scan replaces reading every message: 1.6 s to 42 ms on an
  instance with 1M messages. Results are identical.
- **Inserts** — GORM's implicit transaction is skipped for single-statement writes
  (1.15 ms to 0.50 ms per row), and two redundant indexes are gone (migration `0009`).
- **Request log** — `HTTP_ACCESS_LOG` defaults to `errors`.
- **Auto-read** — one call off the dispatch path, instead of two with one blocking.

### 🔌 API
- Pairing QR codes are drawn in the instance log and on the terminal, so an instance
  can be paired from `docker logs`. `QRCODE_TERMINAL=false` turns this off.
- `POST /chat/markunread` shows a chat as unread on the account's devices.
- `GET /chat/media/:messageId/preview` gives a JPEG of a stored PDF's first page.
- History adds `file_name`, `file_size`, `is_forwarded`, `page_count` and
  `file_thumbnail`, for new messages.
- `POST /chat/media/:messageId/link` gives a 5-minute link that downloads one stored
  file without an API key.
- `/send/media` accepts files up to `MAX_UPLOAD_BYTES` (2 GiB by default), by upload or
  by URL, up from 64 MiB. Files over 64 MiB stream through disk with flat memory and
  must be a document or an MP4 video. Refused files now answer `413` with the reason,
  not a `500` saying "cannot read file".
- `POST /instance/create` accepts `websocketEnable`. The manager turns it on.
- `GET /chat/history/search` finds text in one conversation, ignoring case.
- `POST /ws/ticket` issues a short-lived credential for `/ws`.

### 📚 Docs
- The compatibility table now shows real results per client. PIX failed everywhere,
  lists were missing on Desktop and carousels were missing on the phone app, even
  with a `200` and a `Read` receipt.
- The channel guide no longer claims documents and polls work there.

### ✨ Manager
- Loading a page keeps the sidebar and header on screen and shows a skeleton of that
  page, instead of replacing the whole app with a generic grid.
- Mensagens por dia shows the exact count on each column.
- Downloaded photos, videos and audio get a real name and extension, such as
  `WaMux Image 2026-11-06 at 00.06.12.jpg`, instead of the bare message id.
- The media viewer fills the screen, with zoom by wheel, pinch, double click or keyboard,
  panning, rotation, and the file's name, size, dimensions and date.
- Documents show as larger cards like WhatsApp's, with a colored type badge, the page
  count and a preview. PDFs get their first page, rendered the first time it is viewed.
- Files in `/messages` show their name, type and size with a download button, like
  WhatsApp, and messages are marked Forwarded. Downloads go straight to disk, and a
  document or a large video is no longer loaded into the page to draw the chat.
- Dates, numbers, form errors and connection errors follow the chosen language.
- The sidebar collapses to icons, with titles on hover.
- The divider between conversations and chat on `/messages` can be dragged, or moved
  with the arrow keys. A double click resets it.
- Edited messages show the new text and an "Edited" label.
- Message bubbles have a small gap, and the jump-to-latest button no longer covers
  the media preview's close button.
- The dashboard is now part of the manager, in React, instead of a separate page in
  an iframe: translated, themed, and complete on phones. It no longer loads Chart.js
  from a CDN or keeps its own copy of the global API key, and copies left in the
  browser are removed. `/dashboard` redirects to `/manager`.
- Dashboard logs sit with the selected instance, as colored rows instead of raw
  JSON. Filter by level (on the server, so older errors are found) and by text,
  choose how many lines to load, or follow them live.
- `/manager` sends `Cache-Control: no-cache`, so a deploy shows up on the next load.
- New Events page: a live feed from every instance, with filters by instance, type
  and text, pause, and the JSON of each event. Tokens and keys are hidden, long
  content is cut, and instances with WebSocket off are listed with a link to fix it.
- The unfinished Settings page is gone. Its options live in the header and in each
  instance's settings.
- Deleting an instance, disconnecting it or removing its proxy asks in a themed,
  translated dialog instead of the browser's `confirm`, or not asking at all.
- `/messages` can search the open conversation on the server, including messages
  not loaded yet, and jump to a result.

### 🔒 Security
- The global API key no longer reaches the access log through `/ws?token=`.
- The manager opens `/ws` with a signed ticket from `POST /ws/ticket`, valid for 30
  seconds, so the global API key stays out of URLs and proxy logs. `?token=` still
  works for existing integrations.

### 🐛 Fixes
- **Revoked messages** — a message deleted for everyone no longer stays readable. Its
  row becomes a `deleted` tombstone with no text, media details or preview, its local
  file is removed and any edits go with it. An object store copy is not removed. A
  revoke only counts inside the chat it arrived in, and in a direct chat only for the
  sender's own messages. `delete` rows now carry `quoted_message_id`.
- **Retry receipts** — a revoked message can no longer be sent again in reply to a
  recipient's retry receipt.
- **History sync** — batches are now stored, so **Recuperar** can show what the phone
  sends back. Stored rows are never changed by a sync, media is not downloaded, and
  `DATABASE_SAVE_HISTORY_SYNC=false` turns this off.
- **Repeated messages** — a message delivered twice fires its webhook and Typebot once.
- **Logs** — vCards and whole call, presence, label, app-state and undecryptable
  message events no longer reach the logs or stdout.
- **Docs** — `WADEBUG` and `LOGTYPE` were documented, but the server reads
  `DEBUG_ENABLED` and `LOG_TYPE`.
- **Mexican and Argentine numbers** — `formatJid` no longer rewrites them. Mexican
  13-digit numbers lost two digits, one of them from the subscriber number, and
  Argentine `549...` mobiles lost the 9, so sends could fail as "not registered".
- Dashboard totals counted receipts for messages that were never stored, such as
  status posts. Those rows are no longer counted and are removed after a day, and migration `0010` clears the existing ones. The receipt
  still reaches its message when it arrives first.
- `mentionAll` and `mentionedJid` tagged nobody unless the text already had `@number`.
  The API now adds the missing tokens to text and captions, and `mentionAll` leaves
  out the sender.
- `GET /instance/logs` stopped at the end of the UTC day in timezones west of UTC, so
  in `-03` nothing logged after 21:00 showed until local midnight.
- A poll sent to a channel fails with a clear error instead of retrying into a `479`,
  and the document error no longer suggests polls.
- Polls, events and products are stored with their question or title, instead of as
  empty or `unknown` messages.
- `formatJid: false` was ignored: every send reformatted the number anyway. Numbers
  now go out as given.
- Carousels never honored `formatJid`, and uploaded the error page as the card's
  media when an image or video failed to download.
- Link previews use `og:title`, and an inline SVG's title no longer replaces the
  page title.
- `/messages` kept polling off whenever the socket was open, so an instance with
  WebSocket disabled never refreshed until the page was reloaded.
- Routine messages no longer log as `WARN`: presence updates, skipped webhooks, QR
  timeouts, new devices and subscription changes. Failed logouts of an unpaired
  QR session are no longer reported at all.
- **`DEBUG_ENABLED=0` no longer enables debug logging.** whatsmeow treats unknown
  levels as DEBUG, so it logged every protocol node.
- **Stored media is pruned** — files were never deleted, so retention only applied
  to rows. New `MEDIA_RETENTION_DAYS`, and deleting an instance removes its media.
- `GET /chat/media/:messageId` now serves files up to 2 GiB, not 64 MiB.
- **Label colors** — `label_color` and `predefined_id` were saved as memory
  addresses. Existing rows correct themselves on the label's next edit.
- **`ButtonClick`** — `phone`, `jid`, `pushName`, `messageId`, `chat` and `fromMe`
  were always null. `phone` stays empty when only a LID is known.
- **`LoggedOut`** was delivered twice, to webhooks and to global queues.
- **Delivered receipts** now update every message they cover, not only the first.
- **History pagination lost messages** — the `before` cursor is exclusive with
  one-second precision, so a page ending partway through a second dropped the rest
  of it. Pages now end on a whole second, and may run slightly over `limit`.
- **Message status only moves forward** — a late Delivered no longer overwrites
  Read, and a send recorded after its receipt no longer resets it to Sent.
- **Batches with a repeated message id** no longer fall back to row-by-row inserts.
- **`WEBHOOK_URL`** now receives events from instances with no webhook of their
  own, as documented. An instance set to `disabled` opts out.
- **RabbitMQ and NATS `"true"`** published nothing, though the instance looked
  enabled.
- **RabbitMQ** waits for the broker's confirm, so a lost message is now an error,
  and reuses channels: 9.7 ms to 5.8 ms per message. Reconnects no longer race.
- **Captioned documents** we send are stored as `document` with their caption.
- **`ffmpeg`, `ffprobe` and `pdftoppm`** are killed after a time limit instead of
  being able to hang a send forever.
- **Profile pictures** are capped at 16 MiB, and an error page is no longer uploaded.
- **Undecryptable IDs starting 66/67** reconnect through the backoff, off the event
  path, instead of inline once per message.
- **A `null` JSON body** returns 400 on every endpoint instead of panicking.
- **Message edits arrived as an unreadable blob** — they were decrypted after the
  LID was swapped for the phone number, which changes the key. They now reach
  webhooks flagged `IsEdit` with the new text, and are stored as `edit`.
- **Buttons** are stored as `interactive` and `buttons_response`, not `unknown`.
- **Captioned documents we send** keep their mimetype.
- **Edits made through `POST /message/edit`** are now stored, so history shows them.

### ⚠️ Behaviour changes
- With `DATABASE_SAVE_MESSAGES=true`, the history sent after pairing is now stored.
  This can add many rows to `messages`; set `DATABASE_SAVE_HISTORY_SYNC=false` to keep
  the old behaviour. The webhook is unchanged.
- Events for files above the limit carry `mediaUrl` and `base64Omitted: true`
  instead of `base64`. `mediaUrl` is an API path needing the instance token, unless
  an object store is configured. Outbound media follows the same limit.
- Auto-read no longer marks messages that are ignored (groups, status).
- An instance with an empty `events` value now receives `MESSAGE` and
  `SEND_MESSAGE`. That default never applied, so it received nothing.
- `GET /chat/history` can return slightly more than `limit` rows.
- With `WEBHOOK_URL` set, instances without a webhook start sending to it.
- Instances with `rabbitmqEnable` or `natsEnable` set to `"true"` start publishing.

## 1.0.0 — security, teardown and performance

### 🔒 Security
- **Tenant isolation** — `GET`/`PUT /instance/:instanceId/advanced-settings` now
  return `403` unless the id is the token's own instance. Any instance token
  could previously read or change another instance's settings.
- **Credential guessing** — failed authentication is budgeted per IP (30 per
  window). The limiter keys on the presented credential, so rotating keys used
  to bypass it entirely. Credentials already active in the window are not
  affected by a neighbour's failures.
- **`X-Forwarded-For`** — no longer trusted by default. **Behind a reverse proxy,
  set the new `TRUSTED_PROXIES`**, or every client shares the proxy's IP for rate
  limiting. An invalid list stops the boot.

### 🐛 Fixes
- **Message history across instances** — uniqueness is now per instance
  (migration `0008`). Two instances sharing a conversation overwrote each other's
  row, because WhatsApp message ids are only unique per account.
- **Rollup deadlocks** — batches now take `message_counters` rows in one order;
  concurrent batches used to deadlock under load.
- **Client teardown** — a new one-shot `killswitch` replaces the kill channels.
  Reconnects no longer leak a loop and its client, deletes are always noticed,
  and an `alwaysOnline` presence goroutine can no longer swallow the signal.
- **`POST /instance/disconnect` and `DELETE /instance/logout`** now leave the
  client down; the teardown loop used to start it again.

### ⚡ Performance
- **Media no longer blocks an instance** — messages that need a download run on a
  bounded pool instead of whatsmeow's one-at-a-time dispatch, where a slow file
  held up every later message and receipt. They can now finish after later events.
- **Slow consumers only affect themselves** — WebSocket subscribers get a bounded
  queue, write deadlines and ping/pong, and are disconnected if they fall behind.
  Webhooks are budgeted per endpoint, so one dead URL can no longer drop other
  tenants' events; events refused by a full backlog go to the dead-letter queue.
- **`encoding/json` is the default build** — `go_json` compiled an encoder for
  WhatsApp's protobuf types on first use, stalling the first message after every
  boot for ~3 s and holding 175 MB of heap, to save ~2 µs per event. Set
  `GO_JSON_TAG=go_json` to opt back in.
- **Large media is limited to 2 at a time** — files of 8 MiB or more peak at about
  20x their size in memory, so they run on their own small pool.
- **Rate limiter** — expired windows are swept once per window rather than on each
  new key, which let junk keys slow every request.

## 0.11.1 — messages workspace, auto-reconnect, security

A focused follow-up to 0.11.0: a rebuilt Messages workspace, safer boot-time
reconnect behaviour, dashboard identity resolution, and a clean dependency/CI
baseline. No breaking API or data changes.

### 🆕 Manager
- **Messages workspace** — chats, history, contacts, sender names and server
  flags now use TanStack Query, with infinite history pagination, optimistic
  sends, WebSocket-driven invalidation and polling fallback when real time is
  unavailable.
- **Richer thread** — day separators, quoted-message previews, sender grouping,
  linkified text, unsupported-message placeholders and a "jump to latest"
  action.
- **New conversation flow** — searchable contacts/groups, recent chats and
  phone-number entry in a dedicated dialog. Recover-history moved to the thread
  header.
- **Media** — image/video lightbox with navigation and download, document
  cards, upload progress, drag/drop and clipboard-paste attachments.
- **Mobile polish** — responsive header, bottom-sheet new-chat dialog, safe-area
  composer and improved mobile thread navigation.
- **Message tests** — the interactive button/list/carousel tester moved from the
  instance cards to the Messages header, leaving card footers less crowded.

### 🔧 API / reliability
- **Boot-time reconnect** — paired instances reconnect after a restart by
  default. A new `auto_reconnect` intent survives restarts, while an explicit
  API disconnect or logout keeps the instance down (migration 0007).
- **Dashboard identities** — “Conversas mais ativas” resolves LIDs to phone
  numbers and saved contact names even when the owning instance is offline.
  Also fixes a nil contact-store panic in `/server/stats`.

### 🔐 Dependencies / CI
- `golang.org/x/net` 0.62.0 and the patched `golang.org/x/crypto`; manager
  `axios`, `zod`, `vite` and transitive overrides updated. `govulncheck` and
  `bun audit` are clean.
- Workflows pinned to `ubuntu-24.04`; `setup-go` v7 and `gitleaks-action` v3.
- Fixed a race-job flake caused by async test loggers writing during temp-dir
  cleanup.

### 🐳 Container image
`docker pull ghcr.io/felipeestevanatto/wamux:0.11.1`

## 0.11.0 — manager connection flow, API hardening

A smoother instance connection flow in the manager, plus API and database fixes
for paired instances, instance creation and unknown routes. No breaking API or
data changes.

### 🆕 Features
- **One-click connect** — the instance card now connects with the saved
  settings. The QR dialog opens immediately with inline progress instead of
  showing a toast first.
- **Faster scan detection** — the QR dialog checks the instance every ~2s,
  updates as soon as WhatsApp confirms the scan, and offers a manual
  "I've scanned it" action.
- **Connection settings in Instance Settings** — removed the duplicate connect
  configuration modal. Webhook, events, event producers, advanced options and
  proxy remain in Instance Settings; a new Connection card adds phone pairing
  with a copyable pairing code and automatic connection detection.
- **Already-paired instances** — the manager now shows a "reconnecting existing
  session" state instead of an empty QR/error when the instance already has a
  stored WhatsApp session.

### 🔧 Fixes
- **Multiple encrypted instance tokens** — replaced the `UNIQUE(token)`
  constraint with a partial unique index covering only non-empty legacy tokens
  (migration 0006). Creating a second encrypted instance no longer fails with a
  duplicate-key error.
- **QR for paired instances** — `GET /instance/qr` returns
  `{paired:true, connected:...}` instead of a phantom 400. It resumes the stored
  session once and never replaces a client that is still connecting.
- **Fail fast on unpaired instances** — chat, group, user, label, newsletter and
  instance endpoints now return structured errors instead of proceeding with an
  unpaired instance; invalid instance IDs are rejected early.
- **Unknown API routes** — return a NestJS-style JSON 404 instead of the HTML
  default.
- **Manager card footer** — pinned to the bottom of the card, regardless of how
  much instance detail is shown.

### 🧪 Testing
- Added coverage for paired-instance guards, QR behavior, migration 0006 and
  unknown-route responses.
- Pinned jsdom to 30.0.0 for Bun compatibility.

### 🐳 Container image
`docker pull ghcr.io/felipeestevanatto/wamux:0.11.0`

## 0.10.0 — manager overhaul, HTTP compression, performance

Manager UX overhaul, response compression, two measured performance
optimizations, a whatsmeow update, and a new benchmark suite. No breaking API or
data changes.

### 🆕 Features
- **Manager overhaul** — full i18n across every page and component, accessible
  dialogs, a command palette, a connection-status banner and a no-flash theme.
- **Manager data layer** — instances moved to TanStack Query with optimistic
  delete/disconnect, per-page error boundaries, route prefetching, and the
  bundle decoupled from `@evoapi/design-system` and split for faster loads.
- **Messages screen** — conversation tabs (contacts / groups / channels),
  avatars, group sender names, live receipt updates and "load older"
  pagination.
- **HTTP compression** — gzip responses for clients that accept it, on by
  default; set `HTTP_COMPRESSION=false` when a proxy already compresses. Boolean
  env parsing is now consistent across the app.

### ⚡ Performance
- **Identity cache** (`pkg/whatsmeow/identitycache`) — memoizes whatsmeow's
  per-device `IsTrustedIdentity`, which is one SELECT per device inside the
  group-send loop and is not batched. Against Postgres, 600-device lookups drop
  from ~0.6–0.9 s to ~0.2 ms (~2000–3000x).
- **Go heap tuning** (`pkg/gctune`) — derives a soft memory limit from the
  container's cgroup limit (or `GO_MEMORY_LIMIT_MB`), optional `GOGC_PERCENT`,
  and a periodic idle-heap reclaimer (`GO_MEMORY_RECLAIM_*`).

### 🔧 Fixes
- `gin.Static` no longer blocks on its pre-written 404 when compression is
  enabled.
- Memory benchmark made robust on busy runners (peak-relative assertion).

### 📦 Dependencies
- `go.mau.fi/whatsmeow` updated to 2026-10-05: `GetBlocklist` gained an optional
  `dhash` cache hash, and a new WASA-root-secret migration is applied
  automatically on startup.

### 🧪 Testing
- New `benchmarks/` suite with validation tests: group-send crypto, the HTTP
  request pipeline, webhook signing, persistence, idle memory, the identity
  cache, and apime/wa-rs comparisons.

### 🐳 Container image
`docker pull ghcr.io/felipeestevanatto/wamux:0.10.0`

## 0.9.2 — docs, security and cleanup

- Security: removed a leaked credential (a `GLOBAL_API_KEY` and Postgres
  password) and rewrote git history to purge it; `.env.example` now uses a
  placeholder; gitleaks allowlists doc/env placeholders. Rotate those values if
  used.
- Docs: fixed broken links/ports, added `SECURITY.md`, rewrote `README.md`,
  moved pre-fork history to `docs/changelog-upstream.md` and full engineering
  history to `docs/archive/fork-history.md` (`FORK_NOTES.md` is now a summary).
- No API or data changes.

## 0.9.1 — security and CI fixes

- Go toolchain bumped to 1.26.8 (`go.mod` + `golang:1.26.8-alpine`), clearing 26
  standard-library advisories reported by `govulncheck`.
- `github.com/quic-go/quic-go` bumped to v0.59.1 (GO-2026-5676, HTTP/3 QPACK).
- gitleaks: `jsonx` benchmark uses an all-zero placeholder token; added
  `.gitleaks.toml` allowlisting that fixture. No API or data changes.

## 0.9.0 — renamed to WaMux

Rebrand from the `evo-gofork` community fork to **WaMux** (independent project,
originally forked from Evolution Go).

- Product name, manager UI and documentation rebranded to WaMux.
- Go module `github.com/evolution-foundation/evolution-go` →
  `github.com/felipeestevanatto/wamux`.
- Image `ghcr.io/felipeestevanatto/evo-gofork` →
  `ghcr.io/felipeestevanatto/wamux`.
- Env prefix `EVOGO_` → `WAMUX_`; databases `evogo_*` → `wamux_*`; volumes and
  containers `evolution_go_*` → `wamux_*`.
- Attribution to Evolution Go / Evolution Foundation retained in `LICENSE`,
  `NOTICE` and `TRADEMARKS.md` (Apache License 2.0).

## Unreleased

Three additive features, all disabled/unchanged by default unless configured.

### 🆕 New Features
- **Webhook HMAC signing** — HTTP webhook deliveries can carry an
  `x-hmac-signature` header (hex HMAC-SHA256 of the exact body). Configure a
  per-instance key with `POST /instance/hmac` (`GET`/`DELETE` to inspect/clear)
  or a global `WEBHOOK_HMAC_KEY`; per-instance wins. Keys are encrypted at rest
  (AES-256-GCM) with `WEBHOOK_HMAC_ENCRYPTION_KEY` (falls back to
  `GLOBAL_ENCRYPTION_KEY`, then a key derived from `GLOBAL_API_KEY`). No key
  configured means deliveries are byte-for-byte unchanged.
- **Message history readback** — message rows now persist content
  (`chat_jid`, `sender_jid`, `message_type`, `text_content`, `media_url`,
  `media_mimetype`, `quoted_message_id`, `is_from_me`), exposed via
  `GET /chat/history?chat=…&limit=&before=` (keyset-paginated) and
  `GET /chat/chats?limit=`. Status-only receipts no longer overwrite content or
  reorder a message. Requires `DATABASE_SAVE_MESSAGES=true`.
- **Group join requests** — `POST /group/requestparticipants` (list pending
  requests) and `POST /group/updaterequestparticipants` (`approve`/`reject`),
  wiring service methods that already existed but were never exposed.
- **Per-instance S3 storage** — `POST/GET/DELETE /instance/s3` and
  `POST /instance/s3/test` let one instance use its own S3-compatible bucket
  (overriding the global MinIO config) with a `mediaDelivery` mode of `base64`,
  `s3` or `both`. The secret is encrypted at rest; the config is cached and
  rebuilt on change.
- **Messages screen (manager)** — the manager's `/manager/messages` page lists an
  instance's conversations (`GET /chat/chats`, split into Contatos / Grupos /
  Canais), reads a thread back (`GET /chat/history`) with "load older"
  pagination, sends text and media (`POST /send/text`, multipart
  `POST /send/media` for photo/video/audio/document), can start a new
  conversation from a typed number, applies inbound/receipt updates live over
  `/ws` (with a connection indicator), and has a refresh button with feedback.
- **Messages screen polish** — the conversation list now groups contacts/groups/
  channels behind **tabs with counts** (All / Contacts / Groups / Channels)
  instead of stacked sections, and each row shows a rounded avatar (profile
  picture for contacts, a glyph for groups), the phone number, and the message
  count. The filter field gains a clear (✕) button. Group and channel threads
  now label **who sent each message** (coloured by sender), and — the reported
  bug — a group's real subject is shown instead of `Grupo <id>`: the stored chat
  JID is resolved to the group name server-side (new `GET /chat/contacts` and
  `GET /chat/senders`; `GET /chat/chats` rows now carry a `name`). Contact
  avatars are fetched **lazily** via a shared `IntersectionObserver`, so opening
  a list of 50 conversations no longer fires 50 avatar requests at once — only
  the rows about to be seen load their picture.
- **Local attachment previews (opt-in)** — when `MEDIA_LOCAL_STORE=true`,
  incoming and outgoing media is also stored on the data volume
  (`<dataDir>/media/<instanceId>/<messageId>`) and served by
  `GET /chat/media/:messageId` (instance-authenticated). This makes the manager
  render real image/video/audio previews and document links in the thread even
  without MinIO/S3; the manager fetches the path as a blob and uses an object
  URL. When an object store is configured its URL is preferred. Controlled by
  `MEDIA_LOCAL_STORE` (**default `false`**, i.e. the previous behaviour: media is
  only forwarded to the webhook and never written to disk). Inbound copies also
  require `WEBHOOK_FILES=true`; outbound copies require
  `DATABASE_SAVE_MESSAGES=true`. Only messages stored while enabled have bytes
  available.
- **Feature-flag reporting** — `GET /server/stats` now exposes
  `storage.historyEnabled`, `storage.mediaLocal` and `storage.webhookFiles`. The
  manager reads them and shows an inline note when attachments are not being
  stored (so a file showing only `[image]`/`[document]` is explained) and when
  history readback is off.
- **On-demand recovery (manager)** — the Messages screen can list the instance's
  contacts (`GET /user/contacts`) to start a chat, and a **Recuperar** button
  asks the phone for older messages of the open chat (`POST /chat/history-sync`
  with the newest known message as the cursor). Inbound `HistorySync` batches were
  forwarded to the webhook but not persisted at this point.

### 🔒 Security
- **Instance tokens encrypted at rest** (`pkg/tokencrypt`) — tokens are stored
  as a deterministic HMAC-SHA256 (`token_hash`, for auth lookup) plus an
  AES-256-GCM ciphertext (`token_enc`), never plaintext. Existing rows are
  backfilled once at startup; the plaintext column is cleared. The auth lookup
  is by hash, so the credential is not compared byte-by-byte.
- **Container runs as a non-root user** (UID 10001) with `cap_drop: ALL` and
  `no-new-privileges` in the compose.
- **`/debug/pprof` requires the admin key** (and stays off unless
  `PPROF_ENABLED=true`).
- **CI security workflow** (`.github/workflows/security.yml`): `govulncheck`,
  `go vet` + `go test -race`, and a gitleaks secret scan, on push/PR/weekly.

### 🛡️ Resource safety
- **Rate-limiter no longer locks the operator out** — health/observability
  routes (`/`, `/server/ok`, `/server/health`, `/metrics`, `/favicon.ico`,
  `/license/*`) are exempt from the limiter, so an orchestrator/scrape burst
  never makes the service look down; and the admin/global key gets its **own,
  more generous bucket** (10x, min 600/min) separate from per-instance/per-IP
  traffic, so a dense dashboard/load burst cannot 429 the operator. Found by a
  load test that tripped the shared bucket.
- **Stored media serving is capped** at 64 MiB per request (`413` above it),
  with the read bounded by a `SectionReader`.
- **Cluster-aware DB pool budget** (`DB_POOL_BUDGET_PER_NODE`, `DB_NODE_COUNT`):
  the three per-node pools (auth, users, key store) are divided out of a shared
  budget so N nodes do not exhaust Postgres `max_connections` (default keeps the
  previous 25/5).

### ⚡ Performance
- **Docker build cache + leaner binary** — the build stage now uses BuildKit
  cache mounts for `/go/pkg/mod` and `/root/.cache/go-build`, so a source change
  no longer lands on an empty `GOCACHE` and recompiles the whole dependency
  tree. Measured on the `build` target, one file changed:
  **`go build` 38s → 3.1s, total 60s → 8s**; a cold build also drops from 135s to
  82s because `go mod download` is cached. The binary is additionally built with
  `-trimpath -ldflags "-s -w"`: **80.2 MiB → 58.6 MiB (−27%)**, verified to still
  run (`--help`). The mounts are exported to CI through the existing
  `cache-to: type=gha` in the publish workflows.
- **Batched message persistence** — `persistPool` now coalesces queued messages
  into batches (up to 100 rows, flushed within a 20 ms window) instead of one
  `INSERT` per message, and `MessageRepository.InsertMessages` groups rows by
  their ON CONFLICT update-set so receipt semantics are preserved. Measured
  against real Postgres: **3.54 ms → 79.7 µs per message** (~44×), which turns a
  history sync from thousands of round trips into tens. A failed batch falls back
  to per-message writes so nothing is lost.
- **Selectable fast JSON** (`pkg/jsonx`) — the JSON entry point delegates to
  `encoding/json` by default and to `goccy/go-json` with `-tags go_json` (the
  image builds with it). Measured: Marshal **3783 → 2467 ns (−35%)**, allocs
  **41 → 6**; Unmarshal **6193 → 2971 ns (−52%)**. No new dependency (goccy was
  already vendored via Gin); arm64-safe (sonic was avoided).
- **gzip response compression** (`pkg/httpguard.Compression`) — the JSON API and
  the manager SPA were served uncompressed. A middleware now gzip-encodes
  compressible responses (JSON/JS/CSS/HTML/SVG, ≥1 KB) for clients that send
  `Accept-Encoding: gzip`, removing ~60–80% of JSON and ~65–75% of JS on the wire.
  No new dependency. Responses are buffered up to 1 MiB and stream through
  uncompressed beyond that (so `/chat/media/:messageId` is never held in memory),
  already-encoded bodies and `206 Partial Content` are left alone, and WebSocket
  upgrades are untouched. Disable with `HTTP_COMPRESSION=false` when a proxy in
  front already compresses.

### 🧪 Testing
- **HTTP route-table tests** (`pkg/routes`) — this package had **0% coverage**,
  so a route mounted under the wrong method, path or middleware group (or a
  handler left off) was invisible to the suite. `NewTestRouter` wires the full
  `AssignRoutes` table to no-op handlers, letting a test assert every endpoint
  group is registered, that `/swagger` follows `SWAGGER_ENABLED`, that protected
  routes 401 without a valid key (and that the admin route rejects an instance
  token), and that an unknown path is a 404.
- **Parser fuzzing** (`go test -fuzz`, run on every PR and via `make fuzz`) —
  already fuzzed: the JID builder/parser (`utils`), the SSRF URL pre-check, the
  webhook HMAC verifier and AES-GCM decryptor, the token "looks encrypted"
  backfill discriminator, the media path-traversal guard, and the message
  summary classifier. Fuzzing immediately surfaced two real edges — a captured
  `@s.whatsapp.net` JID with an empty user part, and the `+`-prefix display form
  — and encoded both as documented invariants.
- **Manager tests (Vitest + fast-check)** — the SPA had no test runner; it now
  has one (`bun run test`) covering the `/ws` frame parser with property tests
  (never throws, drops non-object payloads, round-trips valid frames). CI gains
  `fuzz-parsers` and `manager-tests` jobs.

### 🔧 Improvements
- **Per-process resource stats & benchmarking** —
  - `GET /server/stats` now separates **this service's** usage (`system.process`:
    RSS, peak RSS, heap, goroutines, GC, CPU seconds) from clearly-labelled
    **host** context (`system.host`). The old host-only numbers were useless on a
    shared machine. RSS comes from `/proc/self` and the container's cgroup, so it
    is attributable to the API even when other workloads run on the box.
  - `PPROF_ENABLED=true` (off by default) mounts `/debug/pprof` (CPU, heap,
    goroutine, …) using only the standard library — no new dependency.
  - `scripts/bench.sh` drives a load against a running node (throughput + RSS
    before/after) and `make bench` runs allocation benchmarks over the hot paths;
    use `benchstat` to compare before/after.
- **Observability** — a dependency-free Prometheus exporter at `GET /metrics`
  and a compact readiness probe at `GET /server/health`:
  - `evo_connections_up` / `evo_instances_total` — the "one silently failed to
    reconnect" signal
  - `evo_webhook_inflight` — webhook delivery back-pressure
  - `evo_persist_queue_depth` / `_capacity` / `evo_persist_dropped_total` —
    message-persistence saturation
  - `evo_bg_dropped_total` — dropped background jobs
  - `evo_sends_total` / `evo_send_failures_total` / `evo_send_latency_last_ms`
  - `/server/health` returns JSON (`status`, `instances`, `persist`) and reports
    `degraded` when instances are known but none are connected.
  Both endpoints are public, like the other health routes, and expose only
  counts — never message contents. `/metrics` includes a per-instance series
  (`evo_instance_connected{instance="…"}`) so a scrape shows *which* instance is
  down, not just how many.
- **Per-tenant limits & single-writer scaling** —
  - `MAX_INSTANCES` caps how many instances the deployment accepts (`409` past
    the limit).
  - `SEND_RATE_LIMIT_PER_MINUTE` and `SEND_MAX_CONCURRENT` bound `POST /send/*`
    per instance, so one tenant cannot starve the shared pools.
  - **Single-writer guard**: before connecting, a node takes a Postgres advisory
    lock per instance (`pkg/ownership`). A second replica refuses to
    double-connect ("already connected on another node") instead of racing —
    this was the one correctness bug that made horizontal scaling unsafe.
  - **Ownership lease + heartbeat + failover**: `instance_ownership` records
    which node owns each instance and until when; a heartbeat renews it, and
    after a node dies its leases expire so another node adopts the instances.
    No manual intervention. This is the state the routing layer reads; automatic
    request routing to the owning node is not yet wired (each node still serves
    the instances it holds, and clients should target the owning node).
    Single-node installs are unaffected (no Postgres ⇒ the guard is inert).
- **Production hardening** —
  - **Cross-tenant isolation**: a new `GetMessageByIDForInstance` repository
    lookup scopes by `instance_id`, and `GET /message/status` plus
    `GET /chat/media/:messageId` now use it, so a known message id from one
    tenant can no longer be read with another tenant's token. Covered by
    isolation tests.
  - **HTTP rate limiting**: per-credential (instance token / admin key) or
    per-IP token bucket (`RATE_LIMIT_PER_MINUTE`, default 600/min, `0` disables)
    with `429` + `Retry-After`, protecting `apikey` brute force and `POST
    /send/*` floods.
  - **CORS allowlist**: replaced the `Access-Control-Allow-Origin: *` +
    credentials combination (spec-invalid and unsafe) with a configurable
    allowlist (`CORS_ALLOWED_ORIGINS`); empty means same-origin only.
  - **Bounded background work**: fire-and-forget event work (poll votes, account
    limit refresh, app-state recovery, auto-read) now runs through a fixed-size
    `bgpool` worker pool instead of an unbounded goroutine per event.
  - **One DB pool source of truth**: `DB_MAX_OPEN_CONNS` / `DB_MAX_IDLE_CONNS`
    now size the Postgres auth pool and the whatsmeow key store too (they were
    hardcoded to 25/5).
  - **Versioned migrations**: schema changes now run through ordered, recorded
    steps in `schema_migrations` (with idempotent, reviewable SQL) after the
    additive `AutoMigrate` bootstrap.
- **Public info banner** — `GET /` now answers with a JSON welcome/health
  payload (`status`, `message`, `version`, `clientName`, `manager`,
  `documentation`, `whatsappWebVersion`, and `error` when a boot/config problem
  was detected), mirroring the Evolution API banner. The manager landing page
  (`/manager` → `/manager/home`) reads it to show version and service status.
- **Webhook dead-letter queue** — webhooks that fail permanently (retries
  exhausted, or a non-retryable response) are published to RabbitMQ
  `WEBHOOK_ERROR_QUEUE_NAME` (default `webhook_errors`) with the URL, user,
  original payload, last status/response and error, when `AMQP_URL` is set.
- **SSRF protection (opt-in)** — outbound fetches of caller-supplied URLs
  (media by URL, link previews, stickers, avatars, group photos, button/carousel
  headers) can refuse loopback, private, link-local (cloud metadata), CGNAT and
  multicast destinations, connecting to the validated IP so redirects and DNS
  rebinding are covered too. Enabled by `SSRF_PROTECTION=true`; the default
  (`false`) is permissive so updating the fork does not break senders that fetch
  media from an internal host (self-hosted MinIO, Typebot, internal CDN).
- **Tests** — new unit/integration coverage for `pkg/webhooksign`, `pkg/ssrf`,
  `pkg/message/content`, the webhook producer's signing path, the message
  repository (upsert column selection, pagination, chats) and the
  HMAC/history HTTP handlers.

### 🐛 Bug Fixes
- **Chat history: one conversation per contact** — a 1:1 chat could be stored
  twice, once under its LID (`…@lid`) and once under its phone-number JID, so it
  showed as two conversations. Chat and sender are now canonicalized to the
  phone-number JID when persisting, and `/chat/chats` + `/chat/history` merge
  rows already stored under a LID (resolved via the whatsmeow LID store).
- **Manager: `/manager/messages` on a direct load** — the page now loads the
  instance list itself (previously it reported "no connected instance" until
  another page populated the store), and a **Mensagens** entry was added to the
  sidebar.
- **Manager: sending a file failed with "URL is required"** — the HTTP client's
  default `Content-Type: application/json` made axios serialize the multipart
  FormData to JSON, dropping the file. The media upload now removes that header
  so the browser sends `multipart/form-data`; the composer also shows a
  thumbnail and file size for the pending attachment.
- **Manager: read receipts** — sent messages now show the blue double check when
  the status is `Read` (previously `Read` and `Delivered` looked identical).
- **Repo: `manager/dist` build output is no longer committed** — Vite emits
  content-hashed filenames, so tracking them added a new blob on every build.
  `manager/dist/assets/` and `manager/dist/index.html` are now git-ignored
  (regenerated by `make manager-build` and the Docker build);
  `manager/dist/dashboard.html` stays tracked.

## 0.8.1

Rebrand do painel para **WaMux** (fork comunitário, não oficial), remoção
completa do fluxo de licença no manager, code-splitting das páginas e o
dashboard self-hosted embutido na aba Dashboard. Fluxo de publicação separado:
`main` gera release versionada, `develop` publica uma tag `dev` única.

> **Build comunitário não oficial.** Não é afiliado, endossado ou uma release
> oficial da Evolution Foundation. Veja `README.md` e `NOTICE`.

## 0.8.0

Community fork release on top of `0.7.2` (see `FORK_NOTES.md` for the full
list). Highlights: vendored manager source + dependency refresh, a large set of
API/manager features, a security audit pass, and a whatsmeow API audit.

> **Unofficial community build.** Not affiliated with, endorsed by, or an
> official release of Evolution Foundation. See `README.md` and `NOTICE`.

### 🐛 Bug Fixes
- **`PairError` is handled** — pairing failures after pair-success (e.g. the
  device identity could not be stored) were only visible as an "Unhandled
  event" warning, and a passkey ceremony stayed stuck until its TTL. Now the
  error is logged, surfaced on the passkey ceremony (`SetError`) and forwarded
  as a `PairError` webhook to PASSKEY/QRCODE subscribers.
- **Media retry for expired media** — `/message/downloadmedia` now accepts
  optional message context (`id`/`chat`/`fromMe`/`isGroup`/`participant`). When a
  download fails with 403/404/410, the server asks the sender's phone to
  re-upload the media (`SendMediaRetryReceipt`) and handles the
  `events.MediaRetry` response (decrypt, refresh the direct path, re-download,
  cache the bytes); a later request with the same `id` returns them. Previously
  such media stayed permanently undownloadable.
- **Security hardening from an audit** — parameterised the `ForceUpdateJid`
  device lookup (SQL injection via `POST /instance/forcereconnect/:id`), bumped
  the vulnerable dependencies (`x/image`, `pgx/v5`, `amqp091-go`; `govulncheck`
  now reports 0 reachable CVEs), added UUID validation before the log-path join
  in `GetLogs`, purge the whatsmeow device (sessions/keys/contacts) when an
  instance is deleted, and compare the admin key in constant time. The proxy
  password is no longer returned by `GET /instance/proxy/:id` (it reports
  `hasPassword`; an empty password on save keeps the stored one). See
  `docs/archive/fork-history.md` §3j.
- **Sent messages are now persisted** — previously only received messages were
  stored, so per-instance counts and `/server/stats` ignored outbound traffic.
  `SendMessage` records `Status="Sent"`, `IsFromMe` echoes are recorded as sent,
  and receipt upserts carry `instance_id`.
- **`GET /group/myall` always returned an empty list** — the owner filter
  compared `types.GroupInfo.OwnerJID` against a JID parsed with `utils.ParseJID`,
  which prefixes phone numbers with `"+"`, so it never equalled WhatsApp's owner
  JID; and on LID-addressed accounts the owner is reported as a LID while the
  account's own `Store.ID` is a phone number. The filter now normalises both
  sides (`ToNonAD()`) and matches `OwnerJID`/`OwnerPN` against both `Store.ID`
  and `Store.LID`.
- **Permanent error 463 on cold sends for instances paired before v0.7.2**
  (#124) — those instances never received the NCT salt (their one-time
  HistorySync ran under the old fork), and whatsmeow only re-reads app-state
  categories that are not yet marked synced, so the salt was never backfilled.
  On `Connected`, when no salt is stored, the fork now forces a `regular_high`
  full sync once per instance (rate-limited to one try per 6 h), mirroring
  Baileys' `ensureNctSaltSynced()`.
- **Push notifications suppressed after connecting** (#70/#54/#55) — `POST
  /message/presence`, `POST /message/subscribe` and the periodic presence loop
  could leave the linked device "available" even when `alwaysOnline=false`,
  which makes WhatsApp stop notifying the operator's phone. Those paths now
  restore `Unavailable` (or stop the loop) after their brief online window, and
  turning `alwaysOnline` off via `PUT /instance/:id/advanced-settings` applies
  it immediately.
- **Passkey events never reached a webhook, and `ALL` was position-dependent**
  (#105/#107) — `PasskeyRequest`/`PasskeyConfirmation`/`PasskeyError` had no
  case in the subscription filter and were silently dropped; a `PASSKEY` event
  type was added (also delivered to `QRCODE` subscribers). Subscribing with
  `ALL` first no longer expands to a list that omits `"ALL"`; the literal is
  persisted so the all-events fast-path works. An in-flight passkey ceremony is
  now cleared on `Disconnected`/`StreamReplaced` instead of being left stale.

### ✨ Features
- **More webhook events** — `PrivacySettings`, `Blocklist` (with its per-JID
  changes) and the newsletter events `NewsletterLiveUpdate` /
  `NewsletterMuteChange` are now forwarded. `PrivacySettings`/`Blocklist` go to
  CONNECTION subscribers and the newsletter events to NEWSLETTER subscribers.
- **`AccountReachoutTimelock` webhook** — whatsmeow's
  `NotifyAccountReachoutTimelock` (the account-level reach-out timelock behind
  error 463) is now forwarded to CONNECTION subscribers, so operators learn
  about a lock before cold sends start failing. `GET /instance/limits` still
  exposes the same data on demand.
- **Device platform in the instance info** — `GET /instance/overview/:id` now
  also returns `platform`/`businessName` from the whatsmeow device store (the
  phone that scanned the QR, e.g. `android`/`ios`), shown as "Dispositivo" on
  the instance cards and settings. whatsmeow has no phone *model* string.
- **Manager UI additions** — the Instances page now shows each connected
  account's profile picture, contact count, chat count and message count (from
  `GET /instance/overview/:instanceId`); instance settings gain a token **copy**
  button and a **Proxy** card (set/test/reconnect/delete); the phone number no
  longer shows the WhatsApp `:device` suffix; the sidebar shows the running
  version and a GitHub link; and the Dashboard placeholder is replaced by a
  small system-wide view (instances, messages, contacts, host metrics,
  messages/day).
- **Per-instance message and chat counts** — the `messages` table gained a
  nullable `instance_id` column, filled on insert and exposed as `messagesCount`
  / `chatsCount` in `/instance/overview/:instanceId`; deleting an instance now
  cleans up its messages by `instance_id`.
- **Swagger docs regenerated** — `docs/` now reflects the fork's routes
  (`/chat/ephemeral`, `/send/event`, `/send/product`, `/typebot/*`,
  `/instance/overview/:id`, `/server/stats`, `/instance/limits/:id`, …) and no
  longer lists the removed `/license/*` paths. The frontend API Tester reads the
  live `/swagger/doc.json`, so it is current. Use `make swagger`
  (`swag init --parseDependency`) after route/annotation changes.
- **Typebot integration** — bot CRUD, per-contact sessions, `startChat`/
  `continueChat`, plus flood/loop protections and a `TypebotAutoPaused` alert.
  Endpoints under `/typebot` (instance-token auth). Config:
  `TYPEBOT_CONTACT_RATE_LIMIT`, `TYPEBOT_CONTACT_RATE_WINDOW`,
  `TYPEBOT_SEND_RATE_LIMIT`, `TYPEBOT_SEND_RATE_BURST`.
- **`POST /send/event`** — WhatsApp event/calendar message (`waE2E.EventMessage`);
  ISO 8601 or epoch times.
- **`POST /send/product`** — catalog product card (`waE2E.ProductMessage`).
- **`PUT /instance/name/:instanceId`** — rename an instance (id/token unchanged).
- **`GET /server/stats`** and **`GET /dashboard`** — runtime/host metrics and
  message aggregates, plus a self-hosted dashboard page.
- **`GET /instance/overview/:instanceId`** — the connected account's own profile
  picture, push name and local contact count (AuthAdmin). `GET /server/stats`
  now also returns `system.version`, and `/dashboard` shows the profile picture,
  contact count, running version and a GitHub link (see `docs/archive/fork-history.md` §3i).
- **Multiple webhooks per instance** — the `Webhook` field accepts a JSON array or
  a newline/comma/semicolon separated list; the payload is delivered to each URL.
- **`POST /user/savecontact`** route aligned (with a legacy `POST /user/contacts`
  alias) and app-state desync recovery.

### 🔧 Improvements
- **Reconnect on `StreamError` / `KeepAliveTimeout`** — whatsmeow only emits
  `StreamError` for unrecognised stream errors and never acts on
  `KeepAliveTimeout` itself. Both now heal the socket via the same reconnect
  machinery as `Disconnected` (extracted into `scheduleReconnect`), so a dead
  socket is recovered instead of waiting for the TCP layer. A single keepalive
  blip is ignored (acts on the second consecutive timeout).
- **Reactions use `BuildReaction`/`BuildMessageKey`** — the message key's
  `FromMe` is now derived from the author (comparing against both our phone
  number and our LID) and the group participant is set only for group messages,
  instead of trusting the API's `fromMe`/`participant` verbatim. The
  author-derivation is a unit-tested helper.
- **Bound retry-receipt concurrency** — `SetMaxParallelRetryReceiptHandling(10)`
  before connect. whatsmeow's default is unlimited, so a burst of
  undecryptable messages (each triggering a retry receipt) could spawn
  unbounded goroutines.
- **Wait for the connection instead of sleeping** — `ensureClientConnected` and
  `Reconnect` used fixed `time.Sleep(2s)` guesses before checking the client.
  They now use `client.WaitForConnection(timeout)` (whatsmeow's supported wait),
  so a slow connect is no longer failed early and a fast one returns
  immediately.
- **Manager frontend source is now vendored and built in-repo** — the React SPA
  source lives at `wamux-manager/` (taken from upstream's `develop`
  branch, the only place it exists) and is built into `manager/dist` by
  `make manager-build` or the Dockerfile's `oven/bun` stage. Two QR bugs from the
  `ecosb2b/evo-go-v2` fork are fixed: the QR modal read the fields capitalised
  (`data.Qrcode`/`data.Code`) while the API returns lowercase, and the
  auto-refresh effect had `onRefresh`/`instance` in its deps, so the interval
  reset before it ever fired. See `docs/archive/fork-history.md` §3i.
- **Animated WebP stickers** are uploaded untouched instead of being re-encoded,
  which previously failed on animated WebP and flattened static WebP.
- **Interactive buttons/Pix** rewritten to the `native_flow` payloads WhatsApp
  actually renders (reply/CTA top-level `interactiveMessage`; Pix via
  `ViewOnceMessage`). Reply/CTA relay node later completed with the
  `actual_actors`/`host_storage`/`privacy_mode_ts` attributes, `quality_control`
  child and `native_flow v="9"`; confirmed rendering on mobile.
- **Shared sqlstore container** no longer caches a transient database failure.

### 🐛 Bug Fixes
- **`POST /send/event` and `POST /send/product` failed with `invalid
  messageType`** — `SendMessage` now registers both types (quoted and
  non-quoted ContextInfo).
- **Mentions were ignored on `EventMessage`** — `mentionAll`/`mentionedJid` now
  apply to events too.
- **`POST /group/create` and `POST /group/participant` hung with
  `"info query timed out"` for phone-number participants** — `utils.ParseJID`
  emitted `+<number>@s.whatsapp.net`, which WhatsApp cannot resolve, so the
  request IQ was dropped (passing a LID worked, which hid the bug). Participants
  are now canonicalised with `utils.CanonicalJID` (strips the `+`, leaves
  LID/group JIDs untouched) before being sent.


---

Earlier upstream history (up to `v0.7.2`) is in [`docs/changelog-upstream.md`](./docs/changelog-upstream.md).
