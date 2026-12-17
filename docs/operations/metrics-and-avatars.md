# Metrics and avatar cache

## `/metrics`

`METRICS_AUTH` controls the Prometheus endpoint:

| Value | Behaviour |
| --- | --- |
| `admin` (default) | requires `apikey: $GLOBAL_API_KEY` |
| `loopback` | only a loopback TCP peer can scrape; forwarded headers do not grant access |
| `none` | public, the pre-1.1 behaviour |

The series include instance ids, connection state, send latency and queue depth.
Prefer `admin` or `loopback` on an internet-facing deployment. The health probes
`/server/ok` and `/server/health` stay public.

Readiness: `/server/health` and `/server/ready` return `503` when a critical
check fails — the database ping, a configured disk threshold
(`MIN_FREE_DISK_BYTES` / `MIN_FREE_DISK_PERCENT`, both `0` = off) or a boot
config error. The JSON body always carries `ready` and a `checks` map
(`postgres`, `disk`) explaining the verdict. `/server/ok` stays a plain liveness
endpoint (always 200).

HTTP and event metrics: `http_requests_total{method,route,status}` and
`http_request_duration_seconds{...}` (route is the matched template, 404s use
`unmatched`), `wamux_events_total{broker,result}` (dispatch attempts),
`wamux_events_delivery_total{broker,result}` (real async delivery outcomes, e.g.
webhook HTTP), `wamux_events_dlq_total{broker,reason}` and
`wamux_events_last_delivery_age_seconds{broker}`.

Call metrics: `wamux_calls_active{instance}`, `wamux_calls_total{direction,result}`,
`wamux_call_duration_seconds`, `wamux_call_setup_duration_seconds`,
`wamux_call_bridge_frames_total{kind}`, `wamux_call_bridge_drops_total{kind}`,
`wamux_call_video_keyframes_total`, `wamux_call_media_errors_total{stage}` and
`wamux_call_recordings_total{result}`.

Tracing: set `OTEL_TRACING_ENABLED=true` (and optionally
`OTEL_EXPORTER_OTLP_ENDPOINT`, default `localhost:4317`) to export OTLP/gRPC
spans. Every HTTP request gets a server span (`METHOD route`) with the
W3C `traceparent` extracted from the request and echoed on the response; when
tracing is off the W3C propagator is still installed and `request_id`
correlation works via the `X-Request-ID` header.

## Avatar cache

`POST /user/avatar` caches per instance + resolved JID + `preview` flag:

- a found picture for 10 minutes;
- "no picture" for 15 minutes;
- temporary failures are not cached;
- `Picture` and `Contact` events invalidate both forms for that contact.

Concurrent misses for the same key are collapsed into one WhatsApp profile query.
Each instance also has a 120/min, burst-20 bucket by default
(`AVATAR_RATE_LIMIT_PER_MINUTE`, `AVATAR_RATE_LIMIT_BURST`); exceeding it returns
`429` with `AVATAR_RATE_LIMITED` and `Retry-After: 60`. Set either to `0` to
disable the limiter. The cache is in-process, so a restart
starts cold and a multi-node deployment queries once per node.
