# Event delivery and shutdown

Events can leave the process through HTTP webhooks, RabbitMQ, NATS or the
WebSocket stream. RabbitMQ publishes with confirms; the webhook and NATS
producers buffer work, so both implement `Drain(ctx)`.

## Shutdown

On `SIGTERM` the server stops accepting HTTP requests, drains the message
persistence pool, then drains the buffered event producers with an 8-second
budget. A dead webhook endpoint cannot hold shutdown open indefinitely; anything
still queued after the deadline dies with the process.

Look for these lines in `docker logs`:

```
[SHUTDOWN] Persistence queue drained
[SHUTDOWN] Event producers drained
```

## Webhook request contract

Every HTTP webhook POST carries the legacy body-only signature and the additive
event metadata headers:

| Header | Value |
| --- | --- |
| `X-Wamux-Event-Id` | Stable opaque UUID for the logical event. It is generated once when the event is dispatched and stays identical across every endpoint and retry of that event, and in dead-letter replays. |
| `X-Wamux-Timestamp` | Unix timestamp in seconds of the current delivery attempt. Recomputed for each retry. |
| `X-Wamux-Attempt` | Attempt number, starting at `1` and incrementing on each retry. |
| `X-Wamux-Signature` | Lowercase hex HMAC-SHA256 over `timestamp + "." + eventId + "." + attempt + "." + rawBody`, using the instance's signing key (or the global key fallback). |
| `x-hmac-signature` | Legacy signature kept unchanged: lowercase hex HMAC-SHA256 of the raw request body only, using the same key. |

`timestamp`, `eventId` and `attempt` in the signed string are the ASCII header
values and `rawBody` is the exact request body byte sequence. The metadata
headers are sent even for unsigned instances; both signature headers are only
sent when a per-instance or global HMAC key is configured.

Retries preserve `X-Wamux-Event-Id`, increment `X-Wamux-Attempt` and refresh
`X-Wamux-Timestamp`, while both signatures are recomputed for the exact attempt.
Legacy consumers that only verify `x-hmac-signature` keep working unchanged;
new consumers should verify `X-Wamux-Signature` so metadata cannot be replayed
or altered independently of the body.

## Webhook dead-letter queue

Permanently failed webhooks are published to RabbitMQ `WEBHOOK_ERROR_QUEUE_NAME`
(default `webhook_errors`) when RabbitMQ is configured. Each message is:

```json
{
  "url": "https://consumer.example/hook",
  "userID": "instance-id",
  "payload": { "...": "original event" },
  "statusCode": 500,
  "response": "upstream body",
  "attemptTime": "2026-11-14T12:00:00Z",
  "error": "...",
  "eventId": "5c1f0d6a-...",
  "attempt": 5,
  "timestamp": 1763121600
}
```

`eventId`, `attempt` and `timestamp` are additive: they record the logical
event id, the final failed attempt number and its Unix timestamp so replay can
send the same `X-Wamux-Event-Id` with the next `Attempt` and a fresh timestamp.
Older envelopes without these fields replay with a stable payload-derived id
and attempt `1`.

Replay with the bundled CLI. Dry-run is the default and leaves the queue
intact; `-apply` requires the exact plan hash from the dry run:

```bash
docker exec wamux /app/wamux-replay-webhook \
  -amqp 'amqp://admin:admin@wamux_rabbitmq:5672/' -queue webhook_errors

docker exec wamux /app/wamux-replay-webhook \
  -amqp 'amqp://admin:admin@wamux_rabbitmq:5672/' -queue webhook_errors \
  -apply -confirm <planHash>

# Per-instance HMAC signing (same users DB and secrets as the server)
docker exec wamux /app/wamux-replay-webhook \
  -amqp 'amqp://admin:admin@wamux_rabbitmq:5672/' -queue webhook_errors \
  -postgres 'postgresql://wamux_user:...@wamux-database:5432/wamux_users?sslmode=disable' \
  -global-api-key "$GLOBAL_API_KEY" \
  -apply -confirm <planHash>
```

The CLI sends the same `X-Wamux-*` metadata headers and signs both
`x-hmac-signature` and `X-Wamux-Signature` with the instance's own key when it
can read it. Pass `-postgres` (or `POSTGRES_USERS_DB`) and the same encryption
secret the server uses (`-hmac-encryption-key`, `WEBHOOK_HMAC_ENCRYPTION_KEY`,
`GLOBAL_ENCRYPTION_KEY`, or `-global-api-key` to derive it). The key is read
from `instances.hmac_key`, decrypted, and never printed. `-hmac-key` is a
global override; without any key source the replay is unsigned and the plan
says so. A malformed/undecryptable instance key fails that delivery instead of
silently sending an unsigned request. Failed deliveries are nacked back onto
the queue, so a partial replay is safe to rerun.

## NATS JetStream

Set `NATS_JETSTREAM=true` and `NATS_STREAM=WAMUX_EVENTS`, then create the stream
before starting WaMux, for example:

```bash
nats stream add WAMUX_EVENTS \
  --subjects 'sendmessage,*.sendmessage' \
  --storage file --retention limits \
  --max-msg-size 8388608
```

The default JetStream max message size is 1 MiB, while an event can embed up to
`WEBHOOK_BASE64_MAX_BYTES` of media (≈6.7 MiB after base64 for the 5 MiB
default). WaMux checks the stream limit at startup and warns when it is too
small. An event larger than the stream limit is still published on core NATS,
but it is **not durable**; that is why the stream limit should be raised (or
media moved to an object store).

Global subjects are the lower-case event name (`sendmessage`, `message`,
`receipt`); instance subjects are `<instance-id>.<event>`. The producer waits for
the stream ack and uses the SHA-256 of the payload as `Msg-Id`, so a retry inside
JetStream's duplicate window is stored once. If the stream is missing or rejects
the subject, the producer logs a warning and falls back to core NATS rather than
dropping the event.
