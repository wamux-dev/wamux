# Idempotent sends

Every JSON `POST /send/*` route except `/send/album` accepts an `Idempotency-Key`
header (up to 255 characters). Multipart `/send/media` and `/send/status/media`
accept it too: the upload guard enforces `MAX_UPLOAD_BYTES` and parses/spools the
form first, then the key is bound to the form fields plus each file's filename,
size and streaming SHA-256. The first request runs normally; a retry with the
same method, path and exact payload replays the first response and sends
nothing. A file or field that differs under the same key returns `409`.

## Contract

| Situation | Result |
| --- | --- |
| First use | normal `200`/`4xx`; `X-Wamux-Operation-Id` is returned |
| Same key + same body/fields/file, finished | the first status and body are replayed |
| Same key + different body/fields/file | `409` |
| Same key while the first is still in flight | `202 {"status":"pending"}` |
| Same key + same payload while the outcome is ambiguous | `409 IDEMPOTENCY_OPERATION_AMBIGUOUS` (handler is not run again) |
| 408, 5xx or a request deadline after the handler ran | recorded as `ambiguous`, not `failed` |
| Key on a multipart `/send/media` or `/send/status/media` | accepted (streamed hash; no whole-file memory buffer) |
| Key on an album | `400` (each item is its own message) |

The multipart hash is computed after the upload guard has parsed the form, so
large files are read from their spool file in chunks and never loaded whole into
memory. Multipart fields are canonicalized by name (and order for repeated
values), so a retry through another multipart boundary or field order still
matches.

`GET /send/operations?state=pending|sent|failed|ambiguous&limit=50` lists this
instance's records, oldest first. `GET /send/operations/:id` returns one.

## Ambiguous outcomes

A `408`, any `5xx`, or a request context deadline means the message may already
have left the server. Recording that as `failed` would let a retry send a
duplicate and claiming `sent` would be a blind success, so the state is
`ambiguous`:

- `GET /send/operations/:id` and the list expose `state: "ambiguous"` and the
  original status/error for inspection.
- Retrying with the same `Idempotency-Key` and payload returns
  `409 {"error":"IDEMPOTENCY_OPERATION_AMBIGUOUS","status":"ambiguous",...}`
  and does **not** run the handler again.
- 4xx client validation failures remain `failed` and replay their original
  response.

## Recovery

Every new operation reserves a 32-character WhatsApp id before transport and
puts it in `planned_message_id`. If the process dies while the row is
`pending`, or a response was lost and the row is `ambiguous`,
`GET /send/operations/:id` checks whether a message with that id is already in
history and marks the operation `sent` if so (later retries then replay that
success). A missing message is not proof that nothing was sent, so the state is
left unchanged and stays in doubt.

Inspect the pending/ambiguous list after a restart, then check WhatsApp's
history or the recipient before deciding to resend with a new key.

The records live in `send_operations` (migration `0012`). Keep the table when
rolling back: it is the evidence of what was attempted.
