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
  pinned to `90f9e4ec2c88` (Sep 2026), the revision meowcaller's VoIP
  stack targets. Compat shims cover fields the fork's proto predates
  (sticker-with-sound unknown fields, blocklist wire shape, join-request
  LID resolution, sender-key preview dedupe). Run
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
- **Engine audit (Dec 2026): bump to hypermeow HEAD `441faed86d3a` is
  blocked on an upstream migration bug.** HEAD is otherwise compatible
  (vendored meowcaller builds and passes its tests against it, surface
  audit clean, goldens purely additive, typed sticker fields gained), but
  sqlstore upgrade `19-wasa-root-secret.sql` runs an unguarded
  `ADD COLUMN wasa_root_secret_id` and fails with `42701` on databases
  that already have the column from another lineage (tulir/latest-schema
  creations) — instances then fail to start
  (`Failed to create container: failed to upgrade database: ... already
  exists`). Reproduced against a real deployment DB at whatsmeow_version
  18; the pin starts it fine, so the schema is otherwise compatible.
  Filed upstream with a suggested `IF NOT EXISTS` guard (same guard
  advisable for v20/v21). When fixed, the bump commit additionally needs:
  audiosticker helpers migrated to the typed fields, goldens regenerated
  (additive fields), vendored go.mod pin aligned, surface audit rerun,
  and live smokes (message, sticker-with-sound, call). meowcaller upstream
  HEAD is still exactly the vendored `59cb69003f2b` — no re-sync needed.
  tulir is 28 commits past hypermeow's merge point (Nov 10); notable
  unmerged fixes include bot-forwarded/spoiler/audio-sticker unwrapping
  and download hash handling.
  Re-checked 2026-12-14: tulir HEAD `c9d56b9` (Dec 9) and hypermeow HEAD
  `441faed86d3a` are both unchanged since this audit (merge-base
  `c88388f`, still 28 tulir-only commits); pin-vs-tulir and
  HEAD-vs-tulir surface diffs are identical to the above. Still blocked
  solely on upstream #82.
- **Features.** Versioned manager source, per-instance overview (picture,
  platform, counts), proxy settings and checks, account limits, Typebot,
  webhook HMAC signing, SSRF protection, message history readback, per-instance
  S3 storage and `/server/stats`.

## Reverting to upstream whatsmeow (recorded 2026-12-13)

If the hypermeow fork/meowcaller coupling becomes a liability, returning
to `go.mau.fi/whatsmeow` is a contained change (~half a day including
live re-verification). The coupling was deliberately localized:

- **Lost:** real calls. meowcaller needs hypermeow's dispatch internals,
  so `/call/start|accept|end|active` and the `/call/media/{id}` bridge go
  away; `/call/reject` (raw stanza) stays. Delete the call registry/
  bridge and the offer gate; routes can return 503 or be removed (the
  manager has no calls UI). Also delete `third_party/meowcaller` and the
  `replace` in `go.mod`.
- **Import paths:** mechanical rename in ~100 files + `go.mod`
  (drop hypermeow/meowcaller/pion/libsignal-fork, restore tulir +
  `go.mau.fi/libsignal`; benchmarks too).
- **Shims to flip back to typed upstream APIs:**
  - `pkg/message/content/audiosticker.go`: unknown-field helpers →
    typed `AudioStickerMessage` / `StickerMessage.Audio` accessors
    (wire format identical; live stickers keep working).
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
- **Calls**: only `POST /call/reject` exists; a full VoIP stack is a separate
  feature (a reference implementation is noted in the archive).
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
