<!--
  WaMux fork notes for the vendored meowcaller copy. This file is WaMux's,
  not upstream's; everything else in this directory is upstream code under
  the LICENSE in this directory.
-->
# WaMux fork of meowcaller

This directory is a full in-tree copy of
[`purpshell/meowcaller`](https://github.com/purpshell/meowcaller) at
`v0.0.0-20261208073839-59cb69003f2b` (still upstream HEAD at copy time),
wired in via a `replace` in the root `go.mod`. WaMux needs behavioural
patches upstream does not have, and Go offers no way to patch a
dependency's internals from the outside. Its `go.mod` hypermeow pin
matches the root module's (`441faed86d3a`; see the engine audit note in
the root `FORK_NOTES.md` for the guarded upgrade compatibility note).

## Patches vs upstream

`engine.go` — `onTerminate`: ignore `accepted_elsewhere` /
`rejected_elsewhere` dismissal terminates once this device has accepted
(call phase at least Connecting). Those terminates are addressed to the
callee account's *other* devices, but WhatsApp fans call stanzas out to
every device and the typed `CallTerminate` event drops the
addressed-device wrapper. When the answering device is a companion whose
accept arrives under a different identity form than the offer's rung list
(phone-number vs LID), the caller's dismissal can name the answering
device itself; ending there tears down the live call — found live with
instance-to-instance calls (the call looped instead of activating media).

A device that is still ringing ends as before, and genuine terminates
(any other reason) still end an accepted call. Outgoing calls are covered
too: they stay in the Calling phase until first RTP (no
Calling→Connecting transition), so the guard also honors
`hasPeerAccepted` — without it, the echo of our own sibling dismissal
tears down an outgoing call right after the peer answers (found live
instance→phone).

`engine.go` — `getMediaRelayEndpoint`: prefer the FNA-marked endpoint for
outbound calls too (previously only inbound). Both sides receive the same
endpoint list over the call's lifetime; upstream's split preference made
the caller allocate a non-FNA relay while the callee allocated the
server-assigned FNA relay, and the two relays never bridged RTP — found
live instance-to-instance (signaling completed, zero media either way).
With FNA-first on both sides, media flows in both directions.

Regression tests: `terminate_dismissal_test.go`.

## What was copied

All Go sources (including `_test.go`), the `mlow` seed `.bin` files, every
`testdata/` directory, `go.mod`, `go.sum` and `LICENSE`. Excluded:
`examples/`, `docs/`, `datasheets/`, `scripts/` and the Markdown guides
(not needed to build or test the module; fetch them upstream if needed).

## Re-syncing with a newer upstream

1. Copy the new revision's Go sources / seeds / testdata over this
   directory (same exclusion list).
2. Re-apply the `onTerminate` patch above (search for "WaMux patch").
3. Drop the new `terminate_dismissal_test.go` back in (step 1 overwrites
   engine tests but not this new file; re-add it if missing).
4. Run the module's tests: `go test ./...` inside this directory.
5. In the WaMux root: `go mod tidy`, full test suite, and
   `scripts/check-engine-surface.sh` (the hypermeow pin must still match
   the one meowcaller targets), then a live instance-to-instance call.
