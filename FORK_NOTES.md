# WaMux — engineering notes

WaMux was originally forked from
[`evolution-foundation/evolution-go`](https://github.com/evolution-foundation/evolution-go)
at `0.7.2` (upstream commit `9337afc`). This document summarises what was changed
and why.

- Per-release detail: [`CHANGELOG.md`](./CHANGELOG.md)
- Full history — PR reviews, feature archaeology and live-test findings:
  [`docs/archive/fork-history.md`](./docs/archive/fork-history.md)

## What changed vs. upstream

- **No license, heartbeat or telemetry.** The activation gate, heartbeat and
  telemetry are gone; the API is fully operational from first boot. The
  `LICENSE`, `NOTICE` and `TRADEMARKS.md` notices are retained (Apache-2.0) and
  the Manager keeps a local `/license/*` compatibility stub so the prebuilt UI
  works without re-enabling activation.
- **Stability.** One shared whatsmeow `sqlstore` container (no leaked Postgres
  pool per reconnect), mutex-guarded shared maps, reconnect
  backoff, paired-session restore on startup, WebSocket multi-subscriber races,
  app-state desync recovery, NATS skipped when unconfigured.
- **Correctness.** Decrypt edits/revokes before forwarding, canonical JIDs,
  bounded avatar/HTTP calls, LID→phone resolution, contact saving, multi-device
  destination routing, disappearing-messages timers, and modern interactive
  message payloads (buttons/lists/carousels/PIX).
- **Engine.** `go.mau.fi/whatsmeow` was replaced by the
  [`polymorfa/hypermeow`](https://github.com/polymorfa/hypermeow) fork,
  pinned to `441faed86d3a` (`v0.0.0-20261204202936-441faed86d3a`, Dec 2026),
  the revision meowcaller's VoIP stack targets. Compat shims remain for
  blocklist wire shape, join-request LID resolution and sender-key preview
  dedupe; sticker-with-sound now uses the typed proto fields. Run
  `scripts/check-engine-surface.sh` before any engine bump to re-audit
  method/proto/event surface gaps. VoIP calls run on
  [`purpshell/meowcaller`](https://github.com/purpshell/meowcaller) (MIT,
  pure Go), wrapped pre-connect in `StartClient`.
- **meowcaller is vendored** in `third_party/meowcaller` (full copy of
  `59cb69003f2b` plus two WaMux patches, wired via a `replace` in the
  root `go.mod`): the dismissal-terminate guard in `onTerminate` and
  FNA-first relay endpoint selection in `getMediaRelayEndpoint`. Together
  they fix instance-to-instance calls, which previously looped on the
  caller's sibling dismissal and then never bridged media (caller and
  callee allocated different relays). See
  `third_party/meowcaller/WAMUX_FORK.md` for the patches and the re-sync
  procedure. The Dockerfile copies the replaced module's `go.mod` before
  `go mod download`; CI lint/test paths (`cmd pkg benchmarks`, main
  module `./...`) deliberately exclude the nested module.
- **Engine audit (2026-12-17): bumped to hypermeow `441faed86d3a` and
  worked around upstream #82 locally.** The fork's v19 migration adds
  `whatsmeow_chat_settings.wasa_root_secret_id` with an unguarded
  `ALTER TABLE ... ADD COLUMN`; databases that already have that column
  from another lineage (tulir/latest-schema creations, older schemas)
  failed with Postgres 42701 or a duplicate-column error on SQLite. v20
  (`whatsmeow_device.is_hosted`) and v21
  (`whatsmeow_event_buffer.group_status`) share the pattern. Instead of
  waiting on the fork, `pkg/whatsmeow/service/sqlstore_upgrade.go` builds
  the container through `dbutil` + `sqlstore.NewWithWrappedDB` with the
  v19–v21 upgrade entries wrapped by `ColumnExists` guards (same dbutil
  version-table/transaction bookkeeping; works on Postgres and SQLite).
  Tests cover the normal v18 path and pre-existing columns at v18/v19/v20
  against real SQLite and Postgres (`TestGuardedUpgradeSQLite`,
  `TestGuardedUpgradePostgres`, gated by `WAMUX_TEST_POSTGRES_DSN`).
  The bump migrated `pkg/message/content/audiosticker.go` to the typed
  `AudioStickerMessage` / `StickerMessage.Audio` fields, regenerated the
  webhook goldens (purely additive fields: `IsAssociatedChild`,
  `IsGroupStatus`, `IsStatusStanza`, `BizPrivacyMode`, `IsHosted`,
  `Class`, two message-info fields), and aligned the vendored
  `third_party/meowcaller/go.mod` pin.
  Surface audit on 2026-12-17 against tulir HEAD `6986d87` (Dec 16): no
  Client methods missing in hypermeow; signature diff only tulir-new
  methods plus identical `Upload` return naming; `waE2E.StickerMessage`
  complete; `waE2E.Message` still lacks the newer
  `AudioStickerPackMessage`, `InstantVideoMessage`,
  `PaymentDetailsMessage`, `VpcRequestMessage`; `events.Message` lacks
  `IsAudioSticker`, `IsBotForwarded`, `IsGroupMentioned`, `IsSpoiler` and
  `types.MessageInfo` lacks `StanzaTag` (all additive gaps, same class as
  before). meowcaller upstream HEAD is still exactly the vendored
  `59cb69003f2b` — no re-sync needed. Still pending: live smokes for
  message, sticker-with-sound and calls against a real account/DB.
  Send-path limitation documented in the send hardening notes below:
  hypermeow's `SendMessage` blocks on `messageSendLock` without checking
  `ctx.Err()` after acquiring the lock; WaMux gates and pre-checks context
  before calling it (see the send deadline note).
- **Send path hardening (Dec 2026).** WaMux bounds synchronous deliveries with
  `SEND_TIMEOUT_SECONDS` (default 60) and waits up to
  `SEND_RECONNECT_WAIT_SECONDS` (default 45, capped by the send deadline) for a
  disconnected/reconnecting instance to expose a connected client, re-reading
  and using the replacement client pointer. Delivery enters the engine through
  a context-aware per-instance gate (`pkg/sendMessage/service/send_delivery.go`)
  so a caller cancelled while queued does not call `SendMessage`; the context
  is propagated into `Client.SendMessage` for the response wait. Only errors
  that prove nothing was sent (pre-send disconnect / `ErrNotConnected`) are
  retried; timeouts, context cancellation, `ErrMessageTimedOut`, server errors
  and guarded-send-uncertain are never retried, avoiding duplicates after a
  possible delivery. Residual engine limitation: hypermeow's
  `messageSendLock.Lock()` does not check `ctx.Err()` after acquiring the lock,
  so a direct engine call outside `sendService` (presence/call paths) can still
  briefly hold it; WaMux's own outbound sends are handled by the gate + deadline.
- **Features.** Versioned manager source, per-instance overview (picture,
  platform, counts), proxy settings and checks, account limits, Typebot,
  webhook HMAC signing, SSRF protection, message history readback, per-instance
  S3 storage and `/server/stats`.

## Reverting to upstream whatsmeow (recorded 2026-12-13)

If the hypermeow fork/meowcaller coupling becomes a liability, returning
to `go.mau.fi/whatsmeow` is a contained change (~half a day including
live re-verification). The coupling was deliberately localized:

- **Lost:** real calls. meowcaller needs hypermeow's dispatch internals,
  so `/call/start|accept|end|active` and the `/call/media/{callId}` bridge go
  away; `/call/reject` (raw stanza) stays. Delete the call registry/
  bridge and the offer gate; routes can return 503 or be removed. The
  manager's Calls page (`Calls.tsx`, `useCallAudio`/`useCallVideo`) must be
  removed or disabled too — with no call engine it has nothing to talk to.
  Also delete `third_party/meowcaller` and the `replace` in `go.mod`.
- **Import paths:** mechanical rename in ~100 files + `go.mod`
  (drop hypermeow/meowcaller/pion/libsignal-fork, restore tulir +
  `go.mau.fi/libsignal`; benchmarks too).
- **Shims to flip back to typed upstream APIs:**
  - `pkg/message/content/audiosticker.go`: already on the typed
    `AudioStickerMessage` / `StickerMessage.Audio` accessors (harmless
    upstream).
  - `pkg/user/service`: raw blocklist IQ → typed
    `UpdateBlocklist/GetBlocklist(dhash)` (upstream sends `pn_jid`
    natively and parses `Items`); keep `BlocklistResponse` shape.
  - `IsNewsletterStatus`: back to `StanzaTag == "status"`.
  - `ResolveLID` is hypermeow-only (2 call sites: blocklist target,
    join-request approval) → `Store.LIDs.GetLIDForPN` + usync fallback
    (already the primary path in both places).
  - Join-request raw-IQ mapping: harmless on tulir; keep or simplify
    after a live check.
  - `store.SetWAVersion` runtime pinning: exists upstream, keep it.
  - SKDM-preview dedupe guard: harmless upstream; keep or remove.
- **Goldens:** regenerate (event fields return — additive).
- **Unchanged:** everything else (Chatwoot, SQS, Kafka SASL, outbox,
  pacing, media pipeline, MCP, manager, Cloud channel). The peer E2E
  batches double as the regression suite for the revert.

## Repository transfer checklist (org move)

GitHub redirects keep old clone URLs working. Order matters:

1. Push `develop` (transfer carries remote state only).
2. Create the org (GitHub UI — API token lacks `admin:org`), add owner.
3. Transfer `FelipeEstevanatto/wamux` → `<org>/wamux`
   (Settings → Transfer, or API `POST /repos/{owner}/{repo}/transfer`).
4. Create team `<org>/wamux-maintainers`, switch `.github/CODEOWNERS`
   from the personal account to the team, set branch protection on
   `develop`.
5. Push the module-rename commit (go.mod + imports to
   `github.com/<org>/wamux`) and update local remotes. GHCR packages do
   **not** transfer — publish new images under `ghcr.io/<org>/wamux`
   (workflows updated in the rename commit); old tags stay pullable
   under the old namespace.
6. Repo secrets and Dependabot travel with the transfer; verify
   workflow runs on the new remote.

## Distribution & compliance

- Apache-2.0. The image ships `LICENSE`, `NOTICE`, `TRADEMARKS.md` and
  `FORK_NOTES.md` in `/app`.
- The license's **usage-notification** condition is satisfied by the Manager's
  **Sobre / About** page; anyone embedding the image inherits that obligation.
- WaMux is an independent project, originally forked from Evolution Go. It is
  **not** affiliated with, endorsed by, or an official release of Evolution
  Foundation.
- Upstream brand assets are not shipped: the unreferenced images under
  `public/images/` were removed, and the manager no longer cleans up legacy
  upstream `localStorage` keys. `make brand-check` keeps them out of the source
  and built assets. The copyright and trademark notices above stay in place.

## Operational notes

These are current behaviours worth knowing; full detail is linked.

- **Typebot** is optional and inert until a bot is configured. It talks to
  Typebot's HTTP chat API (no JS engine, so script blocks don't run; no
  debounce; only text advances a conversation; the per-contact rate limit is on
  by default; one bot per instance; `TYPEBOT_*` is read at boot).
  → [archive §3d](./docs/archive/fork-history.md)
- **Media processing** shells out to `ffmpeg`/`ffprobe`/`pdftoppm`, which live in
  the runtime image, not the Go binary. Run the container, or install those
  tools on the host, or some enhancements degrade silently.
  → [archive §3f](./docs/archive/fork-history.md)
- **Interactive messages**: rendering differs by client — `single_select` lists
  render on mobile but not Web/Desktop; carousels need media on every card; the
  legacy `listMessage` is dead and must not be used.
  → [archive §3g](./docs/archive/fork-history.md)
- **Calls**: six `/call/*` routes (`reject`, `start`, `accept`, `end`,
  `active`, `media/:callId`) implement real 1:1 VoIP via vendored meowcaller,
  with a PCM/H.264 WebSocket media bridge (frames `0x01` PCM16LE 16 kHz,
  `0x02` H.264 Annex-B, `0x03` PLI/FIR → IDR, `0x04` camera orientation in
  quarter turns). The manager has a Calls page (`Calls.tsx` plus the
  `useCallAudio`/`useCallVideo` hooks) that renders the peer's video via
  WebCodecs and sends the browser camera as H.264 640×360/700 kbps.
  → [archive §3e](./docs/archive/fork-history.md)

## Build & run

```bash
make setup     # deps + .env
make dev       # run with -dev
make build     # -> build/wamux
make test      # go test ./...
make swagger   # regenerate the OpenAPI docs
```

Docker: `docker compose up -d --build` (also builds the manager SPA via an
`oven/bun` stage). Manager alone: `make manager-install && make manager-build`.

## Verification

- `go build ./...`, `go vet ./...` and `go test ./...` pass.
- `govulncheck ./...` reports **0** reachable vulnerabilities; the `Security`
  workflow also runs `go test -race` and gitleaks.
- Feature-level live-test notes (interactive rendering, NCT/error 463, presence,
  disappearing messages) are recorded in the archive.

## Known limitations

- Unofficial WhatsApp client: WhatsApp can change or block it; use at your own
  risk.
- `PASSKEY_PUBLIC_URL` must be reachable by the browser for passkey pairing.
- The Typebot integration is best-effort (covered above).
- Local media copies (for in-thread previews) are opt-in; outbound media is not
  uploaded to S3.
