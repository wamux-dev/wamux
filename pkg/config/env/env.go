package config_env

const (
	POSTGRES_AUTH_DB           = "POSTGRES_AUTH_DB"
	POSTGRES_USERS_DB          = "POSTGRES_USERS_DB"
	POSTGRES_HOST              = "POSTGRES_HOST"
	POSTGRES_PORT              = "POSTGRES_PORT"
	POSTGRES_USER              = "POSTGRES_USER"
	POSTGRES_PASSWORD          = "POSTGRES_PASSWORD"
	POSTGRES_DB                = "POSTGRES_DB"
	DATABASE_SAVE_MESSAGES     = "DATABASE_SAVE_MESSAGES"
	DATABASE_SAVE_HISTORY_SYNC = "DATABASE_SAVE_HISTORY_SYNC"
	GLOBAL_API_KEY             = "GLOBAL_API_KEY"
	WA_DEBUG                   = "DEBUG_ENABLED"
	// SSRF_PROTECTION, when true, refuses outbound fetches to private/loopback hosts.
	SSRF_PROTECTION = "SSRF_PROTECTION"
	// INTEGRATIONS_ALLOW_PRIVATE lets tenant-configured webhook/Typebot/S3
	// destinations reach private addresses. Off by default.
	INTEGRATIONS_ALLOW_PRIVATE = "INTEGRATIONS_ALLOW_PRIVATE"
	LOGTYPE                    = "LOG_TYPE"
	WEBHOOKFILES               = "WEBHOOK_FILES"
	// WEBHOOK_BASE64_MAX_BYTES is the largest file embedded as base64 in an event.
	// Larger files are streamed to storage and the event carries mediaUrl instead.
	// 0 never embeds. Defaults to 5 MiB.
	WEBHOOK_BASE64_MAX_BYTES = "WEBHOOK_BASE64_MAX_BYTES"
	// MAX_UPLOAD_BYTES is the largest file /send/media accepts, by upload or by URL.
	// Files over 64 MiB stream through disk. Defaults to 2 GiB.
	MAX_UPLOAD_BYTES = "MAX_UPLOAD_BYTES"
	// MEDIA_LOCAL_STORE keeps a copy of message attachments on the data volume
	// so the manager can preview them without MinIO/S3. Disable to restore the
	// previous behaviour (no local copies written).
	MEDIA_LOCAL_STORE = "MEDIA_LOCAL_STORE"
	// WAMUX_MEDIA_CONCURRENCY bounds concurrent heavy media operations
	// (downloads, uploads, ffmpeg conversions). Defaults to 2.
	WAMUX_MEDIA_CONCURRENCY = "WAMUX_MEDIA_CONCURRENCY"
	// WAMUX_MEDIA_TMPDIR is the directory for media temp files (probing,
	// thumbnails, GIF conversion). Empty means the OS temp dir.
	WAMUX_MEDIA_TMPDIR = "WAMUX_MEDIA_TMPDIR"
	// WAMUX_SEND_DELAY_MS / WAMUX_SEND_JITTER_MS are the deployment-wide
	// defaults for per-instance send pacing; instance fields win when set.
	WAMUX_SEND_DELAY_MS  = "WAMUX_SEND_DELAY_MS"
	WAMUX_SEND_JITTER_MS = "WAMUX_SEND_JITTER_MS"
	// SEND_TIMEOUT_SECONDS bounds one synchronous delivery attempt: waiting
	// for the client to reconnect, the per-instance send gate and the engine
	// SendMessage response wait. Defaults to 60 seconds.
	SEND_TIMEOUT_SECONDS = "SEND_TIMEOUT_SECONDS"
	// AUTH_STORE_UPGRADE_TIMEOUT_SECONDS bounds the one-time whatsmeow auth
	// store schema upgrade while holding the shared container mutex. Defaults
	// to 60 seconds so a stuck database cannot block every StartClient forever.
	AUTH_STORE_UPGRADE_TIMEOUT_SECONDS = "AUTH_STORE_UPGRADE_TIMEOUT_SECONDS"
	// SEND_RECONNECT_WAIT_SECONDS is the shared window a send waits for a
	// disconnected/reconnecting instance to expose a connected client before
	// failing. Defaults to 45 seconds.
	SEND_RECONNECT_WAIT_SECONDS = "SEND_RECONNECT_WAIT_SECONDS"
	// WAMUX_OUTBOX_WORKERS / WAMUX_OUTBOX_POLL_MS tune the async send
	// outbox workers (POST /send/async/*).
	WAMUX_OUTBOX_WORKERS = "WAMUX_OUTBOX_WORKERS"
	WAMUX_OUTBOX_POLL_MS = "WAMUX_OUTBOX_POLL_MS"
	CONNECT_ON_STARTUP   = "CONNECT_ON_STARTUP"
	// STARTUP_CONNECT_CONCURRENCY bounds how many paired instances are
	// actually connecting at once when the server boots. 0 keeps the
	// historical behavior (no limit).
	STARTUP_CONNECT_CONCURRENCY = "STARTUP_CONNECT_CONCURRENCY"
	// STARTUP_CONNECT_JITTER_MS adds a uniform random delay of 0..N ms before
	// each paired instance's startup connection, spreading a large boot herd.
	// 0 disables jitter.
	STARTUP_CONNECT_JITTER_MS = "STARTUP_CONNECT_JITTER_MS"
	REREQUEST_FROM_PHONE      = "REREQUEST_FROM_PHONE"
	OS_NAME                   = "OS_NAME"
	AMQP_URL                  = "AMQP_URL"
	AMQP_GLOBAL_ENABLED       = "AMQP_GLOBAL_ENABLED"
	AMQP_GLOBAL_EVENTS        = "AMQP_GLOBAL_EVENTS"
	AMQP_SPECIFIC_EVENTS      = "AMQP_SPECIFIC_EVENTS"
	// KAFKA_BROKERS is the comma-separated Kafka broker list for the
	// per-instance Kafka event transport (kafkaEnable). Empty disables it.
	KAFKA_BROKERS = "KAFKA_BROKERS"
	// KAFKA_SASL_MECHANISM / _USERNAME / _PASSWORD authenticate to managed
	// Kafka clusters: PLAIN, SCRAM-SHA-256 or SCRAM-SHA-512.
	KAFKA_SASL_MECHANISM = "KAFKA_SASL_MECHANISM"
	KAFKA_SASL_USERNAME  = "KAFKA_SASL_USERNAME"
	KAFKA_SASL_PASSWORD  = "KAFKA_SASL_PASSWORD"
	// KAFKA_TLS_ENABLED turns TLS on for broker connections;
	// KAFKA_TLS_INSECURE_SKIP_VERIFY skips CA verification (self-signed only).
	KAFKA_TLS_ENABLED              = "KAFKA_TLS_ENABLED"
	KAFKA_TLS_INSECURE_SKIP_VERIFY = "KAFKA_TLS_INSECURE_SKIP_VERIFY"
	// SQS event transport: one queue for all instances (per-instance
	// sqsEnable opt-in), standard AWS credential env names. The region
	// falls back to AWS_REGION, then to the queue URL host.
	WAMUX_SQS_QUEUE_URL   = "WAMUX_SQS_QUEUE_URL"
	WAMUX_SQS_REGION      = "WAMUX_SQS_REGION"
	AWS_REGION            = "AWS_REGION"
	AWS_ACCESS_KEY_ID     = "AWS_ACCESS_KEY_ID"
	AWS_SECRET_ACCESS_KEY = "AWS_SECRET_ACCESS_KEY"
	AWS_SESSION_TOKEN     = "AWS_SESSION_TOKEN"
	WEBHOOK_URL           = "WEBHOOK_URL"
	// WEBHOOK_HMAC_KEY is a process-global webhook signing key. It is used for
	// instances that have no per-instance key configured.
	WEBHOOK_HMAC_KEY = "WEBHOOK_HMAC_KEY"
	// WEBHOOK_HMAC_ENCRYPTION_KEY (or GLOBAL_ENCRYPTION_KEY) encrypts the
	// per-instance HMAC keys at rest. When neither is set the key is derived
	// from GLOBAL_API_KEY so the service works with no extra configuration.
	WEBHOOK_HMAC_ENCRYPTION_KEY = "WEBHOOK_HMAC_ENCRYPTION_KEY"
	GLOBAL_ENCRYPTION_KEY       = "GLOBAL_ENCRYPTION_KEY"
	// WEBHOOK_ERROR_QUEUE_NAME is the RabbitMQ queue that receives webhooks
	// which failed permanently (all retries exhausted, or a non-retryable
	// response). Used only when AMQP_URL is set.
	WEBHOOK_ERROR_QUEUE_NAME = "WEBHOOK_ERROR_QUEUE_NAME"
	// WEBHOOK_BACKLOG_BACKEND selects the webhook delivery backlog: "memory"
	// (default) or "sqlite" (durable across restarts/crashes).
	WEBHOOK_BACKLOG_BACKEND = "WEBHOOK_BACKLOG_BACKEND"
	// WEBHOOK_BACKLOG_PATH is the SQLite file for the durable backlog (default
	// <dataDir>/dbdata/webhook_backlog.db).
	WEBHOOK_BACKLOG_PATH = "WEBHOOK_BACKLOG_PATH"
	// WEBHOOK_BACKLOG_MAX_ROWS / _MAX_BYTES bound the durable backlog; inserts
	// beyond the quota are rejected (queue_full dead-letter reason).
	WEBHOOK_BACKLOG_MAX_ROWS  = "WEBHOOK_BACKLOG_MAX_ROWS"
	WEBHOOK_BACKLOG_MAX_BYTES = "WEBHOOK_BACKLOG_MAX_BYTES"
	CLIENT_NAME               = "CLIENT_NAME"
	API_AUDIO_CONVERTER       = "API_AUDIO_CONVERTER"
	API_AUDIO_CONVERTER_KEY   = "API_AUDIO_CONVERTER_KEY"
	// OPENAI_* configure the optional audio transcription endpoint
	// (POST /send/transcribe). No key configured means the endpoint
	// answers 503.
	OPENAI_API_KEY          = "OPENAI_API_KEY"
	OPENAI_BASE_URL         = "OPENAI_BASE_URL"
	OPENAI_TRANSCRIBE_MODEL = "OPENAI_TRANSCRIBE_MODEL"
	MINIO_ENDPOINT          = "MINIO_ENDPOINT"
	MINIO_ACCESS_KEY        = "MINIO_ACCESS_KEY"
	MINIO_SECRET_KEY        = "MINIO_SECRET_KEY"
	MINIO_BUCKET            = "MINIO_BUCKET"
	MINIO_USE_SSL           = "MINIO_USE_SSL"
	MINIO_ENABLED           = "MINIO_ENABLED"
	MINIO_REGION            = "MINIO_REGION"
	WHATSAPP_VERSION_MAJOR  = "WHATSAPP_VERSION_MAJOR"
	WHATSAPP_VERSION_MINOR  = "WHATSAPP_VERSION_MINOR"
	WHATSAPP_VERSION_PATCH  = "WHATSAPP_VERSION_PATCH"
	PROXY_PROTOCOL          = "PROXY_PROTOCOL"
	PROXY_HOST              = "PROXY_HOST"
	PROXY_PORT              = "PROXY_PORT"
	PROXY_USERNAME          = "PROXY_USERNAME"
	PROXY_PASSWORD          = "PROXY_PASSWORD"
	// PROXY_POOL_FALLBACK controls what connect/create does when every enabled
	// proxy pool entry is at max_devices capacity: "block" (default, 503) or
	// "direct" (connect without a proxy, saving nothing).
	PROXY_POOL_FALLBACK          = "PROXY_POOL_FALLBACK"
	NATS_URL                     = "NATS_URL"
	NATS_GLOBAL_ENABLED          = "NATS_GLOBAL_ENABLED"
	NATS_GLOBAL_EVENTS           = "NATS_GLOBAL_EVENTS"
	NATS_JETSTREAM               = "NATS_JETSTREAM"
	NATS_STREAM                  = "NATS_STREAM"
	EVENT_IGNORE_GROUP           = "EVENT_IGNORE_GROUP"
	EVENT_IGNORE_STATUS          = "EVENT_IGNORE_STATUS"
	QRCODE_MAX_COUNT             = "QRCODE_MAX_COUNT"
	QRCODE_TERMINAL              = "QRCODE_TERMINAL"
	CHECK_USER_EXISTS            = "CHECK_USER_EXISTS"
	SWAGGER_ENABLED              = "SWAGGER_ENABLED"
	METRICS_AUTH                 = "METRICS_AUTH"
	AVATAR_RATE_LIMIT_PER_MINUTE = "AVATAR_RATE_LIMIT_PER_MINUTE"
	AVATAR_RATE_LIMIT_BURST      = "AVATAR_RATE_LIMIT_BURST"
	// PPROF_ENABLED exposes /debug/pprof for profiling. Off by default.
	PPROF_ENABLED = "PPROF_ENABLED"
	// MIN_FREE_DISK_BYTES / MIN_FREE_DISK_PERCENT make the readiness probe fail
	// (503) when the data filesystem drops below the threshold. 0 disables.
	MIN_FREE_DISK_BYTES   = "MIN_FREE_DISK_BYTES"
	MIN_FREE_DISK_PERCENT = "MIN_FREE_DISK_PERCENT"
	// OTEL_TRACING_ENABLED turns on OpenTelemetry OTLP/gRPC trace export.
	// OTEL_EXPORTER_OTLP_ENDPOINT is the collector endpoint (host:port or
	// http(s)://host:port); defaults to localhost:4317 when tracing is enabled.
	OTEL_TRACING_ENABLED        = "OTEL_TRACING_ENABLED"
	OTEL_EXPORTER_OTLP_ENDPOINT = "OTEL_EXPORTER_OTLP_ENDPOINT"
	// CALL_RECORDING_ENABLED turns on the 1:1 call recording endpoints. Files
	// are written under CALL_RECORDING_DIR (default <dataDir>/call-recordings).
	CALL_RECORDING_ENABLED = "CALL_RECORDING_ENABLED"
	CALL_RECORDING_DIR     = "CALL_RECORDING_DIR"

	// Go runtime memory tuning (see pkg/gctune).
	// GO_MEMORY_LIMIT_MB: 0 = derive from the cgroup limit, >0 = explicit soft
	// limit in MiB, <0 = disable. GOGC_PERCENT: 0 leaves the Go default.
	// GO_MEMORY_RECLAIM_INTERVAL_SECONDS / GO_MEMORY_RECLAIM_MIN_IDLE_MB bound
	// the periodic return of idle heap to the OS.
	GO_MEMORY_LIMIT_MB                 = "GO_MEMORY_LIMIT_MB"
	GOGC_PERCENT                       = "GOGC_PERCENT"
	GO_MEMORY_RECLAIM_INTERVAL_SECONDS = "GO_MEMORY_RECLAIM_INTERVAL_SECONDS"
	GO_MEMORY_RECLAIM_MIN_IDLE_MB      = "GO_MEMORY_RECLAIM_MIN_IDLE_MB"

	// Typebot flood/loop protections, read at boot.
	TYPEBOT_CONTACT_RATE_LIMIT  = "TYPEBOT_CONTACT_RATE_LIMIT"
	TYPEBOT_CONTACT_RATE_WINDOW = "TYPEBOT_CONTACT_RATE_WINDOW"
	TYPEBOT_SEND_RATE_LIMIT     = "TYPEBOT_SEND_RATE_LIMIT"
	TYPEBOT_SEND_RATE_BURST     = "TYPEBOT_SEND_RATE_BURST"

	// Logger configurations
	LOG_MAX_SIZE    = "LOG_MAX_SIZE"
	LOG_MAX_BACKUPS = "LOG_MAX_BACKUPS"
	LOG_MAX_AGE     = "LOG_MAX_AGE"
	LOG_DIRECTORY   = "LOG_DIRECTORY"
	LOG_COMPRESS    = "LOG_COMPRESS"
	// LOG_LEVEL is the lowest level written to the per-instance logs.
	LOG_LEVEL = "LOG_LEVEL"

	// How long the dashboard's message aggregations may be cached (seconds).
	DASHBOARD_CACHE_TTL_SECONDS = "DASHBOARD_CACHE_TTL_SECONDS"

	// How long persisted messages are kept before the cleanup job removes them.
	MESSAGE_RETENTION_DAYS = "MESSAGE_RETENTION_DAYS"
	// MEDIA_RETENTION_DAYS is how long locally stored media is kept (0 keeps it
	// forever). Defaults to MESSAGE_RETENTION_DAYS.
	MEDIA_RETENTION_DAYS = "MEDIA_RETENTION_DAYS"
	// HTTP_ACCESS_LOG is "errors" (default), "all" or "off".
	HTTP_ACCESS_LOG = "HTTP_ACCESS_LOG"

	// Postgres connection-pool sizing.
	DB_MAX_OPEN_CONNS = "DB_MAX_OPEN_CONNS"
	DB_MAX_IDLE_CONNS = "DB_MAX_IDLE_CONNS"
	// DB_POOL_BUDGET_PER_NODE caps total connections across the node's three
	// pools; DB_NODE_COUNT divides it by the number of nodes sharing Postgres.
	DB_POOL_BUDGET_PER_NODE = "DB_POOL_BUDGET_PER_NODE"
	DB_NODE_COUNT           = "DB_NODE_COUNT"
	// RATE_LIMIT_PER_MINUTE bounds HTTP requests per credential/IP (0 disables).
	RATE_LIMIT_PER_MINUTE = "RATE_LIMIT_PER_MINUTE"
	// TRUSTED_PROXIES is a comma-separated list of proxy IPs or CIDRs allowed to
	// set X-Forwarded-For. Empty trusts none, so the client IP is the socket peer.
	TRUSTED_PROXIES = "TRUSTED_PROXIES"
	// CORS_ALLOWED_ORIGINS is a comma-separated allowlist ("*" reflects any).
	CORS_ALLOWED_ORIGINS = "CORS_ALLOWED_ORIGINS"
	// HTTP_COMPRESSION gzip-encodes responses; "false" disables it.
	HTTP_COMPRESSION = "HTTP_COMPRESSION"
	// MAX_INSTANCES caps how many instances one deployment accepts (0 = unlimited).
	MAX_INSTANCES = "MAX_INSTANCES"
	// SEND_RATE_LIMIT_PER_MINUTE bounds POST /send/* per instance (0 = unlimited).
	SEND_RATE_LIMIT_PER_MINUTE = "SEND_RATE_LIMIT_PER_MINUTE"
	// SEND_MAX_CONCURRENT bounds in-flight sends per instance (0 = unlimited).
	SEND_MAX_CONCURRENT = "SEND_MAX_CONCURRENT"
	// NODE_ID identifies this process in the instance_ownership table.
	NODE_ID = "NODE_ID"
	// OWNERSHIP_LEASE_TTL_SECONDS is the ownership lease lifetime.
	OWNERSHIP_LEASE_TTL_SECONDS = "OWNERSHIP_LEASE_TTL_SECONDS"
	// RECONNECT_CONFLICT_LIMIT caps consecutive 440 (session replaced) closes.
	// 0 = unlimited.
	RECONNECT_CONFLICT_LIMIT = "RECONNECT_CONFLICT_LIMIT"
	// History-sync depth requested from the phone when a device links.
	HISTORY_SYNC_DAYS        = "HISTORY_SYNC_DAYS"
	HISTORY_SYNC_MAX_MB      = "HISTORY_SYNC_MAX_MB"
	HISTORY_STORAGE_QUOTA_MB = "HISTORY_STORAGE_QUOTA_MB"
	// WATCHDOG_MODE is off|report|on; WATCHDOG_MAX_REBUILDS caps consecutive
	// rebuilds that did not produce a healthy socket.
	WATCHDOG_MODE         = "WATCHDOG_MODE"
	WATCHDOG_MAX_REBUILDS = "WATCHDOG_MAX_REBUILDS"
	// INSTANCE_IDLE_EVICT_MINUTES evicts a disconnected instance's runtime
	// client after N minutes (0 = disabled). The DB row and session are kept.
	INSTANCE_IDLE_EVICT_MINUTES = "INSTANCE_IDLE_EVICT_MINUTES"
	// S3_PUBLIC_READ grants public s3:GetObject on the global bucket. Off by
	// default: media URLs are presigned.
	S3_PUBLIC_READ = "S3_PUBLIC_READ"
	// WEBHOOK_INCLUDE_TOKEN includes the instance token in event payloads.
	// Default true for Evolution API compatibility; false omits it everywhere.
	WEBHOOK_INCLUDE_TOKEN = "WEBHOOK_INCLUDE_TOKEN"
	// Opt-in retention for auxiliary tables. 0 keeps rows forever.
	SEND_OPERATION_RETENTION_DAYS  = "SEND_OPERATION_RETENTION_DAYS"
	CHAT_READ_RETENTION_DAYS       = "CHAT_READ_RETENTION_DAYS"
	CHAT_STATE_RETENTION_DAYS      = "CHAT_STATE_RETENTION_DAYS"
	TYPEBOT_SESSION_RETENTION_DAYS = "TYPEBOT_SESSION_RETENTION_DAYS"
	POLL_VOTE_RETENTION_DAYS       = "POLL_VOTE_RETENTION_DAYS"
)
