package config

import (
	"database/sql"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	applog "github.com/wamux-dev/wamux/pkg/applog"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	config_env "github.com/wamux-dev/wamux/pkg/config/env"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

type Config struct {
	PostgresAuthDB       string
	postgresUsersDB      string
	DatabaseSaveMessages bool
	// DatabaseSaveHistorySync also stores the batches a history sync delivers.
	DatabaseSaveHistorySync bool
	GlobalApiKey            string
	WaDebug                 string
	WebhookFiles            bool
	// MediaLocalStore keeps attachment copies under <dataDir>/media for manager
	// previews. Defaults to true; set MEDIA_LOCAL_STORE=false to disable.
	MediaLocalStore           bool
	ConnectOnStartup          bool
	StartupConnectConcurrency int
	StartupConnectJitterMs    int
	RerequestFromPhone        bool
	OsName                    string
	AmqpUrl                   string
	AmqpGlobalEnabled         bool
	WebhookUrl                string
	ClientName                string
	ApiAudioConverter         string
	ApiAudioConverterKey      string
	MinioEndpoint             string
	MinioAccessKey            string
	MinioSecretKey            string
	MinioBucket               string
	MinioUseSSL               bool
	MinioEnabled              bool
	MinioRegion               string
	WhatsappVersionMajor      int
	WhatsappVersionMinor      int
	WhatsappVersionPatch      int
	ProxyProtocol             string
	ProxyHost                 string
	ProxyPort                 string
	ProxyUsername             string
	ProxyPassword             string
	ProxyPoolFallback         string
	AmqpGlobalEvents          []string
	AmqpSpecificEvents        []string
	// KafkaBrokers is the comma-separated Kafka broker list (KAFKA_BROKERS).
	KafkaBrokers string
	// Kafka SASL/TLS for managed clusters (KAFKA_SASL_*, KAFKA_TLS_*).
	KafkaSaslMechanism         string
	KafkaSaslUsername          string
	KafkaSaslPassword          string
	KafkaTLSEnabled            bool
	KafkaTLSInsecureSkipVerify bool
	// SQS event transport (WAMUX_SQS_QUEUE_URL + standard AWS_* credentials).
	SqsQueueURL       string
	SqsRegion         string
	AwsAccessKeyID    string
	AwsSecretKey      string
	AwsSessionToken   string
	NatsUrl           string
	NatsGlobalEnabled bool
	NatsGlobalEvents  []string
	// NatsJetStream publishes through NATS_STREAM instead of core NATS. The
	// stream must already exist; a missing stream falls back to core NATS.
	NatsJetStream     bool
	NatsStream        string
	EventIgnoreGroup  bool
	EventIgnoreStatus bool
	QrcodeMaxCount    int
	// QrcodeTerminal draws pairing codes in the instance log and on the terminal.
	QrcodeTerminal  bool
	CheckUserExists bool

	// WebhookHmacGlobalKey signs webhook deliveries for instances that have no
	// per-instance key. Empty disables the global fallback.
	WebhookHmacGlobalKey string
	// WebhookHmacEncryptionKey is the 32-byte AES-256-GCM key used to encrypt
	// per-instance HMAC keys at rest. It is always populated: a dedicated
	// secret is used when configured, otherwise one is derived from
	// GLOBAL_API_KEY so the feature works out of the box.
	WebhookHmacEncryptionKey []byte
	// DataEncryptionKey is the 32-byte AES-256-GCM key used to encrypt other
	// per-instance secrets at rest (currently the S3 secret key). Derived from
	// the same configured secret as WebhookHmacEncryptionKey.
	DataEncryptionKey []byte
	// WebhookErrorQueueName is the RabbitMQ queue for webhooks that failed
	// permanently. Empty disables the dead-letter path.
	WebhookErrorQueueName string
	// WebhookBacklogBackend selects the webhook backlog: "memory" (default) or
	// "sqlite" (durable across restarts/crashes).
	WebhookBacklogBackend string
	// WebhookBacklogPath is the SQLite file path (default resolved next to the
	// data dir: <dataDir>/dbdata/webhook_backlog.db).
	WebhookBacklogPath    string
	WebhookBacklogMaxRows int
	// WebhookBacklogMaxBytes bounds the durable backlog payload/spool bytes.
	WebhookBacklogMaxBytes int64

	// Typebot flood/loop protections. See pkg/typebot/service/protection.go.
	TypebotContactRateLimit  int
	TypebotContactRateWindow int
	TypebotSendRateLimit     int
	TypebotSendRateBurst     int

	// SwaggerEnabled controls whether the public /swagger documentation routes
	// are registered. Defaults to true.
	SwaggerEnabled bool

	// MetricsAuth controls GET /metrics: "admin" requires the global API key,
	// "loopback" accepts only a loopback TCP peer, and "none" is public.
	// Defaults to "admin": the metrics carry instance ids and queue depths.
	MetricsAuth string

	// AvatarRateLimitPerMinute/AvatarRateBurst bound profile-picture queries per
	// instance. 0 disables the limiter.
	AvatarRateLimitPerMinute int
	AvatarRateBurst          int

	// PprofEnabled exposes the Go net/http/pprof handlers under /debug/pprof
	// (CPU, heap, goroutine profiles) for benchmarking. Off by default: it
	// exposes internals and should never be left on in production. Auth is not
	// applied to these routes (go's handlers are mounted directly), so keep it
	// off on any host reachable from the internet.
	PprofEnabled bool

	// ReconnectConflictLimit caps consecutive 440 (session replaced) closes.
	// 0 means unlimited; after the cap, automatic reconnect stays blocked.
	ReconnectConflictLimit int
	// History sync depth requested from the phone when a device links.
	HistorySyncDays       int
	HistorySyncMaxMB      int
	HistoryStorageQuotaMB int
	// WatchdogMode is off|report|on. Report mode logs what it would rebuild.
	WatchdogMode        string
	WatchdogMaxRebuilds int
	// InstanceIdleEvictMinutes evicts a disconnected instance's runtime client
	// after N minutes (0 = disabled). The DB row and session are kept.
	InstanceIdleEvictMinutes int
	// IntegrationsAllowPrivate permits tenant-configured webhook/Typebot/Chatwoot/AI/per-instance S3
	// endpoints to resolve to private addresses. Off by default.
	IntegrationsAllowPrivate bool
	// S3PublicRead grants public s3:GetObject on the global bucket. Off by
	// default: media URLs are presigned.
	S3PublicRead bool
	// WebhookIncludeToken includes the instance token in event payloads.
	// Default true for compatibility.
	WebhookIncludeToken bool
	// Opt-in retention for auxiliary tables. 0 keeps rows forever.
	SendOperationRetentionDays  int
	ChatReadRetentionDays       int
	ChatStateRetentionDays      int
	TypebotSessionRetentionDays int
	PollVoteRetentionDays       int

	// Logger configurations
	LogMaxSize    int
	LogMaxBackups int
	LogMaxAge     int
	LogDirectory  string
	// LogOutput selects where per-instance logs are written: "file" (default),
	// "console" (stderr) or "both". Process-level logs always go to stderr.
	LogOutput   string
	LogCompress bool
	// LogLevel is the lowest level the per-instance logs keep: DEBUG, INFO,
	// WARN or ERROR (LOG_LEVEL, default INFO).
	LogLevel string

	// DashboardCacheTTL bounds how long the dashboard's message aggregations
	// (/server/stats and /instance/overview counts) may be served from memory.
	// Those queries are whole-table scans, so caching keeps the DB cost
	// independent of how many dashboards are open. Zero disables the cache.
	DashboardCacheTTL time.Duration

	// MessageRetentionDays is how long persisted messages are kept. A background
	// job deletes anything older, in batches; zero keeps them forever.
	MessageRetentionDays int
	// MediaRetentionDays is how long locally stored media is kept. 0 keeps it
	// forever. Defaults to MessageRetentionDays, so media goes with its message.
	MediaRetentionDays int
	// WebhookBase64MaxBytes is the largest file embedded as base64 in an event.
	WebhookBase64MaxBytes int64
	// MaxUploadBytes is the largest file /send/media accepts.
	MaxUploadBytes int64
	// MediaConcurrency bounds concurrent heavy media operations
	// (downloads, uploads, ffmpeg conversions).
	MediaConcurrency int
	// MediaTmpDir is the temp dir for media work files ("" = OS default).
	MediaTmpDir string
	// MinFreeDiskBytes / MinFreeDiskPercent make /server/ready (and
	// /server/health) return 503 when the data filesystem drops below the
	// threshold. Zero disables the corresponding check.
	MinFreeDiskBytes   int64
	MinFreeDiskPercent float64
	// TracingEnabled turns on OpenTelemetry OTLP/gRPC trace export.
	// TracingEndpoint is the collector endpoint (host:port or
	// http(s)://host:port); empty defaults to localhost:4317 when enabled.
	TracingEnabled  bool
	TracingEndpoint string
	// CallRecordingEnabled enables the /call/recording/* endpoints; files are
	// written under CallRecordingDir (default <dataDir>/call-recordings).
	CallRecordingEnabled bool
	CallRecordingDir     string
	// SendDelayMs/SendJitterMs are the deployment-wide send-pacing defaults
	// (per-instance values win when set). See the envio-seguro guide.
	SendDelayMs  int
	SendJitterMs int
	// SendTimeout bounds one synchronous message delivery attempt (including
	// waiting for a reconnect and queuing for the engine send). Zero uses the
	// default 60s. SendReconnectWait is how long a send waits for a
	// disconnected/reconnecting instance before failing; zero uses 45s.
	SendTimeout       time.Duration
	SendReconnectWait time.Duration
	// AuthStoreUpgradeTimeout bounds the shared whatsmeow sqlstore schema
	// upgrade while the process-wide auth store mutex is held. Zero uses 60s.
	AuthStoreUpgradeTimeout time.Duration
	// OpenAI*: optional transcription endpoint (POST /send/transcribe).
	OpenAIAPIKey          string
	OpenAIBaseURL         string
	OpenAITranscribeModel string
	// OutboxWorkers/OutboxPollMs tune the async send outbox workers.
	OutboxWorkers int
	OutboxPollMs  int

	// WhatsApp Cloud API (official WABA transport).
	CloudAPIEnabled             bool
	CloudAPIGraphBaseURL        string
	CloudAPIGraphVersion        string
	CloudAPIAppID               string
	CloudAPIAppSecret           string
	CloudAPIVerifyToken         string
	CloudAPIHTTPTimeout         time.Duration
	CloudAPIMediaTimeout        time.Duration
	CloudAPIMaxWebhookBytes     int64
	CloudAPIMaxHeaderBytes      int64
	CloudAPIMaxMediaBytes       int64
	CloudAPIMediaWorkers        int
	CloudAPIWindowHours         int
	CloudAPIRPS                 float64
	CloudAPIEmbeddedConfigID    string
	CloudAPIEmbeddedRedirectURI string
	// Separate programs. Parsed and documented now so a deployment can reserve
	// operational policy, but none is enabled by the core send path.
	CloudGroupsEnabled  bool
	CloudCallingEnabled bool
	CloudFlowsEnabled   bool
	// HttpAccessLog selects the request log: "errors", "all" or "off".
	HttpAccessLog string

	// DatabaseMaxOpenConns / DatabaseMaxIdleConns size the Postgres connection
	// pools (users DB, auth DB and the whatsmeow store). The default of 25/5 is
	// shared across every instance and the dashboard; a busy server with many
	// instances should raise MaxOpenConns (and may need Postgres
	// max_connections / a pooler to match).
	DatabaseMaxOpenConns int
	DatabaseMaxIdleConns int

	// DBPoolBudgetPerNode and DBNodeCount let the pool sizing account for a
	// cluster: Postgres max_connections is shared, and this process opens THREE
	// pools (auth, users, whatsmeow key store). DBPoolBudgetPerNode (when > 0)
	// caps the TOTAL connections this node may open across the two query pools (users and auth; the whatsmeow store shares auth);
	// DBNodeCount is how many nodes share the database, so the effective budget
	// is budget/nodeCount and each pool gets a third. 0 keeps the raw
	// DB_MAX_OPEN_CONNS values (backwards compatible).
	DBPoolBudgetPerNode int
	DBNodeCount         int

	// HTTP-layer abuse protection. RateLimitPerMinute bounds requests per
	// credential (instance token / admin key) or per IP when unauthenticated;
	// 0 disables it. CorsAllowedOrigins is an allowlist ("*" opts into
	// reflecting any origin); empty means same-origin only — the old `*` +
	// credentials combination was both unsafe and spec-invalid.
	RateLimitPerMinute int
	CorsAllowedOrigins []string
	// TrustedProxies lists the proxy IPs/CIDRs whose X-Forwarded-For is believed.
	// Empty trusts none. The rate limiter keys anonymous traffic on the client IP,
	// so trusting every peer would let any caller pick their own bucket.
	TrustedProxies []string

	// CompressionEnabled gzip-encodes responses for clients that accept it. On
	// by default; set HTTP_COMPRESSION=false when a proxy in front already
	// compresses, so the body is not encoded twice.
	CompressionEnabled bool

	// Per-tenant resource limits. MaxInstances caps how many instances one
	// deployment accepts (0 = unlimited). SendRateLimitPerMinute bounds
	// POST /send/* per instance token (0 = unlimited). SendMaxConcurrent bounds
	// in-flight sends per instance (0 = unlimited), so one tenant firing 1000
	// parallel media uploads cannot occupy every send worker.
	MaxInstances           int
	SendRateLimitPerMinute int
	SendMaxConcurrent      int

	// Horizontal scaling / failover. NodeID identifies this process in the
	// instance_ownership table (defaults to hostname). OwnershipLeaseTTLSeconds
	// is how long a node's claim survives without a heartbeat before another
	// node may adopt the instance.
	NodeID                   string
	OwnershipLeaseTTLSeconds int

	// Go runtime memory tuning (see pkg/gctune). GoMemoryLimitMB: 0 derives the
	// soft limit from the container's cgroup limit, >0 sets it explicitly in
	// MiB, <0 disables. GoGCPercent: 0 leaves the Go default. The reclaimer
	// returns idle heap to the OS; interval 0 disables it.
	GoMemoryLimitMB                int
	GoGCPercent                    int
	GoMemoryReclaimIntervalSeconds int
	GoMemoryReclaimMinIdleMB       int
}

// EnsureDBExists connects to postgres (without the target database) and creates it if it doesn't exist.
func (c *Config) EnsureDBExists(dsn string) error {
	return ensureDBExists(dsn)
}

// ensureDBExists connects to postgres (without the target database) and creates it if it doesn't exist.
func ensureDBExists(dsn string) error {
	dbName, adminDSN, err := extractDBNameAndAdminDSN(dsn)
	if err != nil {
		return err
	}

	db, err := sql.Open("pgx", adminDSN)
	if err != nil {
		return fmt.Errorf("failed to connect to postgres for auto-setup: %v", err)
	}
	defer db.Close()

	var exists bool
	err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)", dbName).Scan(&exists)
	if err != nil {
		return fmt.Errorf("failed to check database existence: %v", err)
	}

	if !exists {
		applog.Logger.LogInfo("[CONFIG] Database %q not found, creating it automatically...", dbName)
		_, err = db.Exec(fmt.Sprintf("CREATE DATABASE %q", dbName))
		if err != nil {
			return fmt.Errorf("failed to create database %q: %v", dbName, err)
		}
		applog.Logger.LogInfo("[CONFIG] Database %q created successfully", dbName)
	}

	return nil
}

// extractDBNameAndAdminDSN parses a DSN (URL or key=value) and returns the database name
// and a DSN pointing to the "postgres" maintenance database.
func extractDBNameAndAdminDSN(dsn string) (string, string, error) {
	// Try URL format: postgres://user:pass@host:port/dbname?...
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return "", "", fmt.Errorf("failed to parse DSN URL: %v", err)
		}
		dbName := strings.TrimPrefix(u.Path, "/")
		u.Path = "/postgres"
		return dbName, u.String(), nil
	}

	// Key=value format: host=... user=... password=... dbname=... sslmode=...
	parts := strings.Fields(dsn)
	kvMap := make(map[string]string, len(parts))
	for _, p := range parts {
		kv := strings.SplitN(p, "=", 2)
		if len(kv) == 2 {
			kvMap[kv[0]] = kv[1]
		}
	}
	dbName, ok := kvMap["dbname"]
	if !ok || dbName == "" {
		return "", "", fmt.Errorf("could not extract dbname from DSN")
	}
	kvMap["dbname"] = "postgres"
	adminParts := make([]string, 0, len(kvMap))
	for k, v := range kvMap {
		adminParts = append(adminParts, k+"="+v)
	}
	return dbName, strings.Join(adminParts, " "), nil
}

// gormLoggerConfig keeps SQL logging useful without the default logger's two
// expensive failure modes: logging expected "record not found" lookups as
// errors, and dumping full multi-thousand-row batch SQL values on slow syncs.
// Parameterized queries also keep message/token values out of stdout logs.
func gormLoggerConfig() gormlogger.Config {
	return gormlogger.Config{
		SlowThreshold:             2 * time.Second,
		LogLevel:                  gormlogger.Warn,
		IgnoreRecordNotFoundError: true,
		ParameterizedQueries:      true,
		Colorful:                  false,
	}
}

func newGormLogger() gormlogger.Interface {
	return gormlogger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), gormLoggerConfig())
}

func (c *Config) CreateUsersDB() (*gorm.DB, error) {
	applog.Logger.LogDebug("Connecting to database on: %s", c.postgresUsersDB)

	dbDSN := c.postgresUsersDB
	if dbDSN == "" {
		return nil, fmt.Errorf("POSTGRES_USERS_DB is required")
	}

	if err := ensureDBExists(dbDSN); err != nil {
		applog.Logger.LogWarn("[CONFIG] Auto-setup failed (will try connecting anyway): %v", err)
	}

	db, err := gorm.Open(
		postgres.Open(dbDSN),
		&gorm.Config{Logger: newGormLogger()},
	)
	if err != nil {
		return nil, err
	}

	// Configurar pool de conexões no GORM
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get GORM sql.DB: %v", err)
	}

	// Configurar pool de conexões para evitar conexões ociosas não fechadas
	sqlDB.SetMaxOpenConns(c.DatabaseMaxOpenConns)
	sqlDB.SetMaxIdleConns(c.DatabaseMaxIdleConns)
	sqlDB.SetConnMaxLifetime(5 * time.Minute) // Reconectar após 5 minutos para evitar timeouts
	sqlDB.SetConnMaxIdleTime(1 * time.Minute) // Fechar conexões ociosas após 1 minuto

	return db, nil
}

func Load() *Config {
	postgresAuthDB := os.Getenv(config_env.POSTGRES_AUTH_DB)

	postgresUsersDB := os.Getenv(config_env.POSTGRES_USERS_DB)
	if postgresUsersDB == "" {
		applog.Logger.LogFatal("[CONFIG] required database configuration variable POSTGRES_USERS_DB is missing. Please check your environment configuration.")
	}

	databaseSaveMessages := config_env.Bool(config_env.DATABASE_SAVE_MESSAGES, true)
	databaseSaveHistorySync := config_env.Bool(config_env.DATABASE_SAVE_HISTORY_SYNC, true)

	logDirectory := logDirectoryFromEnv(os.Getenv(config_env.LOG_DIRECTORY))
	globalApiKey := requireAPIKey(resolveGlobalAPIKey(os.Getenv(config_env.GLOBAL_API_KEY), logDirectory))
	warnIfWeakGlobalAPIKey(globalApiKey)

	clientName := envOr(config_env.CLIENT_NAME, "wamux")

	waDebug := whatsmeowLogLevel(os.Getenv(config_env.WA_DEBUG))

	webhookFiles := config_env.Bool(config_env.WEBHOOKFILES, true)

	// Keep local attachment copies for the manager's previews. On by default;
	// set MEDIA_LOCAL_STORE=false to restore the no-local-copy behaviour.
	mediaLocalStore := config_env.Bool(config_env.MEDIA_LOCAL_STORE, true)

	// Reconnect already-paired instances on boot. Default is true: a server
	// restart should not require the operator to reconnect every instance.
	// Instances deliberately disconnected through the API persist
	// auto_reconnect=false and are left down (see ConnectOnStartup).
	connectOnStartup := config_env.Bool(config_env.CONNECT_ON_STARTUP, true)
	startupConnectConcurrency := nonNegativeIntEnv(os.Getenv(config_env.STARTUP_CONNECT_CONCURRENCY))
	startupConnectJitterMs := nonNegativeIntEnv(os.Getenv(config_env.STARTUP_CONNECT_JITTER_MS))

	osName := envOr(config_env.OS_NAME, "WaMux")

	amqpUrl := os.Getenv(config_env.AMQP_URL)

	// Validate AMQP URL format
	if err := validateAMQPURL(amqpUrl); err != nil {
		applog.Logger.LogFatal("[CONFIG] AMQP URL validation failed: %v", err)
	}

	amqpGlobalEnabled := config_env.Bool(config_env.AMQP_GLOBAL_ENABLED, false)

	webhookUrl := os.Getenv(config_env.WEBHOOK_URL)

	apiAudioConverter := os.Getenv(config_env.API_AUDIO_CONVERTER)
	apiAudioConverterKey := os.Getenv(config_env.API_AUDIO_CONVERTER_KEY)

	whatsappVersionMajor := os.Getenv(config_env.WHATSAPP_VERSION_MAJOR)
	whatsappVersionMinor := os.Getenv(config_env.WHATSAPP_VERSION_MINOR)
	whatsappVersionPatch := os.Getenv(config_env.WHATSAPP_VERSION_PATCH)

	proxyProtocol := os.Getenv(config_env.PROXY_PROTOCOL)
	proxyHost := os.Getenv(config_env.PROXY_HOST)
	proxyPort := os.Getenv(config_env.PROXY_PORT)
	proxyUsername := os.Getenv(config_env.PROXY_USERNAME)
	proxyPassword := os.Getenv(config_env.PROXY_PASSWORD)
	proxyPoolFallback := strings.ToLower(strings.TrimSpace(os.Getenv(config_env.PROXY_POOL_FALLBACK)))
	if proxyPoolFallback == "" {
		proxyPoolFallback = "block"
	}
	if proxyPoolFallback != "block" && proxyPoolFallback != "direct" {
		applog.Logger.LogWarn("[CONFIG] invalid PROXY_POOL_FALLBACK %q; using block", proxyPoolFallback)
		proxyPoolFallback = "block"
	}

	eventIgnoreGroup := config_env.Bool(config_env.EVENT_IGNORE_GROUP, false)
	eventIgnoreStatus := config_env.Bool(config_env.EVENT_IGNORE_STATUS, false)
	qrcodeMaxCount := os.Getenv(config_env.QRCODE_MAX_COUNT)
	qrcodeTerminal := config_env.Bool(config_env.QRCODE_TERMINAL, true)
	checkUserExists := config_env.Bool(config_env.CHECK_USER_EXISTS, true)

	// Webhook HMAC signing. A global key is optional (it signs deliveries for
	// instances without their own key); the encryption key always exists so
	// per-instance keys can be stored without extra configuration.
	webhookHmacGlobalKey := strings.TrimSpace(os.Getenv(config_env.WEBHOOK_HMAC_KEY))
	if webhookHmacGlobalKey != "" && len(webhookHmacGlobalKey) < webhooksign.MinKeyLength {
		applog.Logger.LogWarn("[CONFIG] %s is shorter than %d characters; use a longer, random key", config_env.WEBHOOK_HMAC_KEY, webhooksign.MinKeyLength)
	}

	hmacEncSecret := os.Getenv(config_env.WEBHOOK_HMAC_ENCRYPTION_KEY)
	hmacEncSource := config_env.WEBHOOK_HMAC_ENCRYPTION_KEY
	if hmacEncSecret == "" {
		hmacEncSecret = os.Getenv(config_env.GLOBAL_ENCRYPTION_KEY)
		hmacEncSource = config_env.GLOBAL_ENCRYPTION_KEY
	}
	if hmacEncSecret == "" {
		// Derive a stable key from the always-present global API key so
		// per-instance keys survive restarts without any extra configuration.
		// Setting WEBHOOK_HMAC_ENCRYPTION_KEY decouples the two secrets.
		hmacEncSource = config_env.GLOBAL_API_KEY + " (derived; set " + config_env.WEBHOOK_HMAC_ENCRYPTION_KEY + " to decouple)"
		// Every secret at rest (instance tokens, Meta app secrets, Chatwoot and
		// S3 credentials) is then encrypted under the admin key: anyone holding
		// it plus a database dump can decrypt them all, and rotating the admin
		// key orphans them. Pinning WEBHOOK_HMAC_ENCRYPTION_KEY to
		// WebhookHMACDerivationLabel+<current GLOBAL_API_KEY> yields the same key
		// bytes, so existing data stays readable after the admin key changes.
		applog.Logger.LogWarn("[CONFIG] data at rest is encrypted with a key derived from %s; set %s (or %s) so the admin key can be rotated independently",
			config_env.GLOBAL_API_KEY, config_env.WEBHOOK_HMAC_ENCRYPTION_KEY, config_env.GLOBAL_ENCRYPTION_KEY)
	}
	webhookHmacEncryptionKey, err := webhooksign.DeriveWebhookHMACEncryptionKey(hmacEncSecret, globalApiKey)
	if err != nil {
		applog.Logger.LogFatal("[CONFIG] failed to derive the webhook HMAC encryption key: %v", err)
	}
	applog.Logger.LogInfo("[CONFIG] webhook HMAC key encryption source: %s", hmacEncSource)

	// Dead-letter queue for permanently failed webhooks (RabbitMQ only).
	webhookErrorQueueName := strings.TrimSpace(os.Getenv(config_env.WEBHOOK_ERROR_QUEUE_NAME))
	if webhookErrorQueueName == "" {
		webhookErrorQueueName = "webhook_errors"
	}

	webhookBacklogBackend := strings.ToLower(strings.TrimSpace(os.Getenv(config_env.WEBHOOK_BACKLOG_BACKEND)))
	if webhookBacklogBackend == "" {
		webhookBacklogBackend = "memory"
	}
	if webhookBacklogBackend != "memory" && webhookBacklogBackend != "sqlite" {
		applog.Logger.LogWarn("[CONFIG] invalid %s=%q; using memory", config_env.WEBHOOK_BACKLOG_BACKEND, webhookBacklogBackend)
		webhookBacklogBackend = "memory"
	}
	webhookBacklogPath := strings.TrimSpace(os.Getenv(config_env.WEBHOOK_BACKLOG_PATH))
	webhookBacklogMaxRows := positiveIntOr(os.Getenv(config_env.WEBHOOK_BACKLOG_MAX_ROWS), 100000)
	webhookBacklogMaxBytes := webhookBacklogMaxBytesEnv()

	// Swagger is served by default; set SWAGGER_ENABLED=false to disable it. The
	// docs are public (no apikey), so this is the switch for locking down /swagger
	// on an internet-facing deployment.
	swaggerEnabled := config_env.Bool(config_env.SWAGGER_ENABLED, true)
	metricsAuth := strings.ToLower(strings.TrimSpace(os.Getenv(config_env.METRICS_AUTH)))
	switch metricsAuth {
	case "none", "loopback", "admin":
	default:
		metricsAuth = "admin"
	}
	// Defaults sized for a manager chat-list load (dozens of avatars):
	// 30/min exhausted on the first paint and the UI cached the failures.
	avatarRate := envInt(config_env.AVATAR_RATE_LIMIT_PER_MINUTE, 120)
	avatarBurst := envInt(config_env.AVATAR_RATE_LIMIT_BURST, 20)
	pprofEnabled := config_env.Bool(config_env.PPROF_ENABLED, false)

	rerequestFromPhone := config_env.Bool(config_env.REREQUEST_FROM_PHONE, false)

	// Convertendo para int com valores padrão caso estejam vazios
	major := 0
	if whatsappVersionMajor != "" {
		major, _ = strconv.Atoi(whatsappVersionMajor)
	}
	minor := 0
	if whatsappVersionMinor != "" {
		minor, _ = strconv.Atoi(whatsappVersionMinor)
	}
	patch := 0
	if whatsappVersionPatch != "" {
		patch, _ = strconv.Atoi(whatsappVersionPatch)
	}

	qrMaxCount := 5 // Valor padrão
	if qrcodeMaxCount != "" {
		// A malformed value must not silently disable the QR limit (0 means
		// "unlimited" downstream), so keep the default on parse failure.
		parsed, err := strconv.Atoi(qrcodeMaxCount)
		if err != nil {
			fmt.Printf("invalid QRCODE_MAX_COUNT %q, using default %d: %v\n", qrcodeMaxCount, qrMaxCount, err)
		} else if parsed < 0 {
			fmt.Printf("invalid QRCODE_MAX_COUNT %d (negative), using default %d\n", parsed, qrMaxCount)
		} else {
			qrMaxCount = parsed
		}
	}

	amqpGlobalEvents := strings.Split(os.Getenv(config_env.AMQP_GLOBAL_EVENTS), ",")
	if len(amqpGlobalEvents) == 1 && amqpGlobalEvents[0] == "" {
		amqpGlobalEvents = []string{}
	}

	amqpSpecificEvents := strings.Split(os.Getenv(config_env.AMQP_SPECIFIC_EVENTS), ",")
	if len(amqpSpecificEvents) == 1 && amqpSpecificEvents[0] == "" {
		amqpSpecificEvents = []string{}
	}

	natsUrl := os.Getenv(config_env.NATS_URL)
	natsGlobalEnabled := config_env.Bool(config_env.NATS_GLOBAL_ENABLED, false)
	natsGlobalEvents := strings.Split(os.Getenv(config_env.NATS_GLOBAL_EVENTS), ",")
	if len(natsGlobalEvents) == 1 && natsGlobalEvents[0] == "" {
		natsGlobalEvents = []string{}
	}
	natsJetStream := config_env.Bool(config_env.NATS_JETSTREAM, false)
	natsStream := strings.TrimSpace(os.Getenv(config_env.NATS_STREAM))
	if natsStream == "" {
		natsStream = "WAMUX_EVENTS"
	}

	logOutputRaw := strings.ToLower(strings.TrimSpace(os.Getenv(config_env.LOG_OUTPUT)))
	logOutput := "file"
	if logOutputRaw != "" {
		if mode, ok := normalizeLogOutput(logOutputRaw); ok {
			logOutput = mode
		} else {
			applog.Logger.LogWarn("[CONFIG] invalid %s=%q; using file", config_env.LOG_OUTPUT, logOutputRaw)
		}
	}

	// Logger configurations
	logMaxSize, _ := strconv.Atoi(os.Getenv(config_env.LOG_MAX_SIZE))
	if logMaxSize == 0 {
		logMaxSize = 100 // Default 100MB
	}

	logMaxBackups, _ := strconv.Atoi(os.Getenv(config_env.LOG_MAX_BACKUPS))
	if logMaxBackups == 0 {
		logMaxBackups = 5 // Default 5 backups
	}

	logMaxAge, _ := strconv.Atoi(os.Getenv(config_env.LOG_MAX_AGE))
	if logMaxAge == 0 {
		logMaxAge = 30 // Default 30 days
	}

	logCompress := config_env.Bool(config_env.LOG_COMPRESS, true)

	// The dashboard aggregations are whole-table scans, so they are cached for a
	// short while by default. Set DASHBOARD_CACHE_TTL_SECONDS=0 to disable.
	dashboardCacheTTL := 30 * time.Second
	if raw := os.Getenv(config_env.DASHBOARD_CACHE_TTL_SECONDS); raw != "" {
		seconds, err := strconv.Atoi(raw)
		if err != nil || seconds < 0 {
			applog.Logger.LogWarn("[CONFIG] invalid %s=%q, using the default of 30s", config_env.DASHBOARD_CACHE_TTL_SECONDS, raw)
		} else {
			dashboardCacheTTL = time.Duration(seconds) * time.Second
		}
	}

	// Persisted messages are pruned after this many days; 0 keeps them forever.
	messageRetentionDays := 365
	if raw := os.Getenv(config_env.MESSAGE_RETENTION_DAYS); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil || days < 0 {
			applog.Logger.LogWarn("[CONFIG] invalid %s=%q, using the default of 365 days", config_env.MESSAGE_RETENTION_DAYS, raw)
		} else {
			messageRetentionDays = days
		}
	}

	// Postgres pool sizing. 25/5 is a conservative default shared by every
	// instance and the dashboard; raise MaxOpenConns on a busier server.
	dbMaxOpen, dbMaxIdle := parseDBPoolConfig(
		os.Getenv(config_env.DB_MAX_OPEN_CONNS),
		os.Getenv(config_env.DB_MAX_IDLE_CONNS),
	)

	// Cluster-aware pool budget. This process opens THREE Postgres pools (auth,
	// users, whatsmeow key store), so on a multi-node deployment a fixed 25 each
	// quickly exhausts Postgres max_connections: N nodes ask for 75*N. When
	// DB_POOL_BUDGET_PER_NODE is set, cap the total across the node's two query
	// pools and divide it by the node count; each pool then gets half. The
	// ownership advisory-lock pool is separate and not part of this budget. Unset (0) keeps
	// the historical behaviour.
	dbPoolBudget := 0
	nodeCount := 1
	if raw := strings.TrimSpace(os.Getenv(config_env.DB_POOL_BUDGET_PER_NODE)); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			dbPoolBudget = n
		}
	}
	if raw := strings.TrimSpace(os.Getenv(config_env.DB_NODE_COUNT)); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 1 {
			nodeCount = n
		}
	}
	if dbPoolBudget > 0 {
		perNode := dbPoolBudget / nodeCount
		if perNode < 3 {
			perNode = 3 // at least one connection per pool
		}
		perPool := perNode / 2
		if perPool < 1 {
			perPool = 1
		}
		if perPool < dbMaxOpen {
			applog.Logger.LogWarn("[CONFIG] DB pool capped by budget: DB_MAX_OPEN_CONNS=%d -> %d (budget %d/node over %d node(s), 2 pools)", dbMaxOpen, perPool, dbPoolBudget, nodeCount)
			dbMaxOpen = perPool
		}
		if dbMaxIdle > dbMaxOpen {
			dbMaxIdle = dbMaxOpen
		}
	}

	// HTTP abuse protection. Default 600/min per credential is generous enough
	// for a busy integration yet still bounds brute force and floods; a
	// self-hosted install can raise or zero it. CORS defaults to same-origin.
	rateLimitPerMinute, _ := strconv.Atoi(strings.TrimSpace(os.Getenv(config_env.RATE_LIMIT_PER_MINUTE)))
	if rateLimitPerMinute < 0 {
		rateLimitPerMinute = 0
	}
	if _, set := os.LookupEnv(config_env.RATE_LIMIT_PER_MINUTE); !set {
		rateLimitPerMinute = 600
	}
	corsAllowedOrigins := parseCSV(os.Getenv(config_env.CORS_ALLOWED_ORIGINS))
	trustedProxies := resolveTrustedProxies(os.Getenv(config_env.TRUSTED_PROXIES))

	// Response compression. On unless explicitly disabled, because a proxy in
	// front that already compresses would otherwise double-encode every body.
	compressionEnabled := config_env.Bool(config_env.HTTP_COMPRESSION, true)

	// Per-tenant resource limits. Instances and sends are bounded so one tenant
	// cannot exhaust the shared pools or WhatsApp connections. 0 disables each.
	maxInstances, _ := strconv.Atoi(strings.TrimSpace(os.Getenv(config_env.MAX_INSTANCES)))
	if maxInstances < 0 {
		maxInstances = 0
	}
	sendRateLimitPerMinute, _ := strconv.Atoi(strings.TrimSpace(os.Getenv(config_env.SEND_RATE_LIMIT_PER_MINUTE)))
	if sendRateLimitPerMinute < 0 {
		sendRateLimitPerMinute = 0
	}
	sendMaxConcurrent, _ := strconv.Atoi(strings.TrimSpace(os.Getenv(config_env.SEND_MAX_CONCURRENT)))
	if sendMaxConcurrent < 0 {
		sendMaxConcurrent = 0
	}

	// Horizontal scaling identity + lease. NODE_ID identifies this process in
	// instance_ownership. It must be STABLE across restarts: if it changes, the
	// node no longer recognises its own previous lease and has to wait for it to
	// expire before reconnecting. A container hostname is NOT stable (it changes
	// on every recreate), so the default is CLIENT_NAME — stable, and correct for
	// the common one-node-per-client-name case. Multi-node deployments MUST set
	// NODE_ID explicitly (a distinct value per node).
	nodeID := strings.TrimSpace(os.Getenv(config_env.NODE_ID))
	if nodeID == "" {
		if name := strings.TrimSpace(clientName); name != "" {
			nodeID = name
		} else if hostname, err := os.Hostname(); err == nil {
			nodeID = hostname
		} else {
			nodeID = "node-unknown"
		}
	}
	ownershipLeaseTTLSeconds, _ := strconv.Atoi(strings.TrimSpace(os.Getenv(config_env.OWNERSHIP_LEASE_TTL_SECONDS)))
	if ownershipLeaseTTLSeconds <= 0 {
		ownershipLeaseTTLSeconds = 60
	}

	// Go runtime memory tuning. See pkg/gctune. Defaults: derive the soft limit
	// from the cgroup, leave GOGC alone, reclaim idle heap every 5 minutes.
	goMemoryLimitMB := envIntSigned(config_env.GO_MEMORY_LIMIT_MB, 0)
	goGCPercent := envInt(config_env.GOGC_PERCENT, 0)
	goReclaimInterval := envInt(config_env.GO_MEMORY_RECLAIM_INTERVAL_SECONDS, 300)
	goReclaimMinIdle := envInt(config_env.GO_MEMORY_RECLAIM_MIN_IDLE_MB, 64)

	// Typebot protections. The per-contact limit is on by default (it only
	// affects senders bursting many messages); the per-instance send ceiling is
	// off by default (a badly tuned value would delay legitimate replies).
	typebotContactRateLimit := envInt(config_env.TYPEBOT_CONTACT_RATE_LIMIT, 10)
	typebotContactRateWindow := envInt(config_env.TYPEBOT_CONTACT_RATE_WINDOW, 60)
	typebotSendRateLimit := envInt(config_env.TYPEBOT_SEND_RATE_LIMIT, 0)
	typebotSendRateBurst := envInt(config_env.TYPEBOT_SEND_RATE_BURST, 20)

	// Reconnect and session hygiene.
	reconnectConflictLimit := envInt(config_env.RECONNECT_CONFLICT_LIMIT, 10)
	// Full history request limits. 0 disables RequireFullSync (StartClient
	// treats a zero limit as "do not request the deep backfill"). The defaults
	// match the 1-year message retention and cap each link at 1 GiB.
	historySyncDays := envInt(config_env.HISTORY_SYNC_DAYS, 365)
	historySyncMaxMB := envInt(config_env.HISTORY_SYNC_MAX_MB, 1024)
	historyStorageQuotaMB := envInt(config_env.HISTORY_STORAGE_QUOTA_MB, 1024)
	watchdogMode := strings.ToLower(strings.TrimSpace(os.Getenv(config_env.WATCHDOG_MODE)))
	switch watchdogMode {
	case "off", "report", "on":
	default:
		watchdogMode = "report"
	}
	watchdogMaxRebuilds := envInt(config_env.WATCHDOG_MAX_REBUILDS, 5)
	if watchdogMaxRebuilds < 1 {
		watchdogMaxRebuilds = 5
	}
	instanceIdleEvictMinutes := envInt(config_env.INSTANCE_IDLE_EVICT_MINUTES, 0)

	// Tenant-configured integration endpoints are guarded unless the operator
	// explicitly allows private destinations (an internal n8n/MinIO setup).
	integrationsAllowPrivate := config_env.Bool(config_env.INTEGRATIONS_ALLOW_PRIVATE, false)
	s3PublicRead := config_env.Bool(config_env.S3_PUBLIC_READ, false)
	webhookIncludeToken := config_env.Bool(config_env.WEBHOOK_INCLUDE_TOKEN, true)

	// WhatsApp Cloud API. Disabled by default so upgrading an existing
	// deployment does not register public webhook routes until the operator
	// opts in.
	cloudAPIEnabled := config_env.Bool("CLOUD_API_ENABLED", false)
	cloudGraphBase := strings.TrimSpace(os.Getenv("CLOUD_API_GRAPH_BASE_URL"))
	if cloudGraphBase == "" {
		cloudGraphBase = "https://graph.facebook.com"
	}
	cloudGraphVersion := strings.TrimSpace(os.Getenv("CLOUD_API_GRAPH_VERSION"))
	if cloudGraphVersion == "" {
		cloudGraphVersion = "v27.0"
	}
	cloudAPITimeout := envInt("CLOUD_API_HTTP_TIMEOUT_SECONDS", 30)
	cloudAPIMediaTimeout := envInt("CLOUD_API_MEDIA_TIMEOUT_SECONDS", 120)
	cloudAPIMaxWebhookBytes := int64(envInt("CLOUD_API_MAX_WEBHOOK_BYTES", 4<<20))
	cloudAPIMaxHeaderBytes := int64(envInt("CLOUD_API_MAX_RESPONSE_HEADER_BYTES", 1<<20))
	cloudAPIMaxMediaBytes := int64(envInt("CLOUD_API_MAX_MEDIA_BYTES", 100<<20))
	cloudAPIMediaWorkers := envInt("CLOUD_API_MEDIA_WORKERS", 2)
	cloudAPIWindowHours := envInt("CLOUD_API_WINDOW_HOURS", 24)
	cloudAPIRPS, _ := strconv.ParseFloat(strings.TrimSpace(os.Getenv("CLOUD_API_RPS")), 64)
	if cloudAPIRPS <= 0 {
		cloudAPIRPS = 8
	}

	// Auxiliary-table retention. Off unless configured; send operations get a
	// short default because an idempotency key is only useful for retries.
	sendOperationRetentionDays := envInt(config_env.SEND_OPERATION_RETENTION_DAYS, 30)
	chatReadRetentionDays := envInt(config_env.CHAT_READ_RETENTION_DAYS, 0)
	chatStateRetentionDays := envInt(config_env.CHAT_STATE_RETENTION_DAYS, 0)
	typebotSessionRetentionDays := envInt(config_env.TYPEBOT_SESSION_RETENTION_DAYS, 0)
	pollVoteRetentionDays := envInt(config_env.POLL_VOTE_RETENTION_DAYS, 0)

	config := &Config{
		PostgresAuthDB:              postgresAuthDB,
		postgresUsersDB:             postgresUsersDB,
		DatabaseSaveMessages:        databaseSaveMessages,
		DatabaseSaveHistorySync:     databaseSaveHistorySync,
		GlobalApiKey:                globalApiKey,
		WaDebug:                     waDebug,
		WebhookFiles:                webhookFiles,
		MediaLocalStore:             mediaLocalStore,
		ConnectOnStartup:            connectOnStartup,
		StartupConnectConcurrency:   startupConnectConcurrency,
		StartupConnectJitterMs:      startupConnectJitterMs,
		OsName:                      osName,
		AmqpUrl:                     amqpUrl,
		AmqpGlobalEnabled:           amqpGlobalEnabled,
		WebhookUrl:                  webhookUrl,
		ClientName:                  clientName,
		ApiAudioConverter:           apiAudioConverter,
		ApiAudioConverterKey:        apiAudioConverterKey,
		WhatsappVersionMajor:        major,
		WhatsappVersionMinor:        minor,
		WhatsappVersionPatch:        patch,
		ProxyProtocol:               proxyProtocol,
		ProxyHost:                   proxyHost,
		ProxyPort:                   proxyPort,
		ProxyUsername:               proxyUsername,
		ProxyPassword:               proxyPassword,
		ProxyPoolFallback:           proxyPoolFallback,
		EventIgnoreGroup:            eventIgnoreGroup,
		EventIgnoreStatus:           eventIgnoreStatus,
		QrcodeMaxCount:              qrMaxCount,
		QrcodeTerminal:              qrcodeTerminal,
		CheckUserExists:             checkUserExists, // Default true, set to false to disable
		SwaggerEnabled:              swaggerEnabled,
		MetricsAuth:                 metricsAuth,
		AvatarRateLimitPerMinute:    avatarRate,
		AvatarRateBurst:             avatarBurst,
		PprofEnabled:                pprofEnabled,
		TypebotContactRateLimit:     typebotContactRateLimit,
		TypebotContactRateWindow:    typebotContactRateWindow,
		TypebotSendRateLimit:        typebotSendRateLimit,
		TypebotSendRateBurst:        typebotSendRateBurst,
		ReconnectConflictLimit:      reconnectConflictLimit,
		HistorySyncDays:             historySyncDays,
		HistorySyncMaxMB:            historySyncMaxMB,
		HistoryStorageQuotaMB:       historyStorageQuotaMB,
		WatchdogMode:                watchdogMode,
		WatchdogMaxRebuilds:         watchdogMaxRebuilds,
		InstanceIdleEvictMinutes:    instanceIdleEvictMinutes,
		IntegrationsAllowPrivate:    integrationsAllowPrivate,
		S3PublicRead:                s3PublicRead,
		WebhookIncludeToken:         webhookIncludeToken,
		SendOperationRetentionDays:  sendOperationRetentionDays,
		ChatReadRetentionDays:       chatReadRetentionDays,
		ChatStateRetentionDays:      chatStateRetentionDays,
		TypebotSessionRetentionDays: typebotSessionRetentionDays,
		PollVoteRetentionDays:       pollVoteRetentionDays,
		RerequestFromPhone:          rerequestFromPhone,
		AmqpGlobalEvents:            amqpGlobalEvents,
		AmqpSpecificEvents:          amqpSpecificEvents,
		KafkaBrokers:                strings.TrimSpace(os.Getenv(config_env.KAFKA_BROKERS)),
		KafkaSaslMechanism:          strings.TrimSpace(os.Getenv(config_env.KAFKA_SASL_MECHANISM)),
		KafkaSaslUsername:           strings.TrimSpace(os.Getenv(config_env.KAFKA_SASL_USERNAME)),
		KafkaSaslPassword:           os.Getenv(config_env.KAFKA_SASL_PASSWORD),
		KafkaTLSEnabled:             config_env.Bool(config_env.KAFKA_TLS_ENABLED, false),
		KafkaTLSInsecureSkipVerify:  config_env.Bool(config_env.KAFKA_TLS_INSECURE_SKIP_VERIFY, false),
		SqsQueueURL:                 strings.TrimSpace(os.Getenv(config_env.WAMUX_SQS_QUEUE_URL)),
		SqsRegion:                   sqsRegion(),
		AwsAccessKeyID:              strings.TrimSpace(os.Getenv(config_env.AWS_ACCESS_KEY_ID)),
		AwsSecretKey:                os.Getenv(config_env.AWS_SECRET_ACCESS_KEY),
		AwsSessionToken:             os.Getenv(config_env.AWS_SESSION_TOKEN),
		NatsUrl:                     natsUrl,
		NatsGlobalEnabled:           natsGlobalEnabled,
		NatsGlobalEvents:            natsGlobalEvents,
		NatsJetStream:               natsJetStream,
		NatsStream:                  natsStream,
		WebhookHmacGlobalKey:        webhookHmacGlobalKey,
		WebhookHmacEncryptionKey:    webhookHmacEncryptionKey,
		DataEncryptionKey:           webhookHmacEncryptionKey,
		WebhookErrorQueueName:       webhookErrorQueueName,
		WebhookBacklogBackend:       webhookBacklogBackend,
		WebhookBacklogPath:          webhookBacklogPath,
		WebhookBacklogMaxRows:       webhookBacklogMaxRows,
		WebhookBacklogMaxBytes:      webhookBacklogMaxBytes,
		LogMaxSize:                  logMaxSize,
		LogMaxBackups:               logMaxBackups,
		LogMaxAge:                   logMaxAge,
		LogDirectory:                logDirectory,
		LogOutput:                   logOutput,
		LogLevel:                    instanceLogLevel(os.Getenv(config_env.LOG_LEVEL)),
		LogCompress:                 logCompress,
		DashboardCacheTTL:           dashboardCacheTTL,
		MessageRetentionDays:        messageRetentionDays,
		MediaRetentionDays:          mediaRetentionDays(messageRetentionDays),
		WebhookBase64MaxBytes:       webhookBase64MaxBytes(),
		MaxUploadBytes:              maxUploadBytes(),
		MediaConcurrency:            mediaConcurrency(),
		MediaTmpDir:                 strings.TrimSpace(os.Getenv(config_env.WAMUX_MEDIA_TMPDIR)),
		MinFreeDiskBytes:            minFreeDiskBytesEnv(),
		MinFreeDiskPercent:          minFreeDiskPercentEnv(),
		TracingEnabled:              config_env.Bool(config_env.OTEL_TRACING_ENABLED, false),
		TracingEndpoint:             tracingEndpoint(),
		CallRecordingEnabled:        config_env.Bool(config_env.CALL_RECORDING_ENABLED, false),
		CallRecordingDir:            strings.TrimSpace(os.Getenv(config_env.CALL_RECORDING_DIR)),
		SendDelayMs:                 nonNegativeIntEnv(os.Getenv(config_env.WAMUX_SEND_DELAY_MS)),
		SendJitterMs:                nonNegativeIntEnv(os.Getenv(config_env.WAMUX_SEND_JITTER_MS)),
		SendTimeout:                 time.Duration(positiveIntOr(os.Getenv(config_env.SEND_TIMEOUT_SECONDS), 60)) * time.Second,
		SendReconnectWait:           time.Duration(positiveIntOr(os.Getenv(config_env.SEND_RECONNECT_WAIT_SECONDS), 45)) * time.Second,
		AuthStoreUpgradeTimeout:     time.Duration(positiveIntOr(os.Getenv(config_env.AUTH_STORE_UPGRADE_TIMEOUT_SECONDS), 60)) * time.Second,
		OutboxWorkers:               positiveIntOr(os.Getenv(config_env.WAMUX_OUTBOX_WORKERS), 2),
		OutboxPollMs:                positiveIntOr(os.Getenv(config_env.WAMUX_OUTBOX_POLL_MS), 1000),
		OpenAIAPIKey:                strings.TrimSpace(os.Getenv(config_env.OPENAI_API_KEY)),
		OpenAIBaseURL:               openAIBaseURL(),
		OpenAITranscribeModel:       openAITranscribeModel(),
		CloudAPIEnabled:             cloudAPIEnabled,
		CloudAPIGraphBaseURL:        cloudGraphBase,
		CloudAPIGraphVersion:        cloudGraphVersion,
		CloudAPIAppID:               strings.TrimSpace(os.Getenv("CLOUD_API_APP_ID")),
		CloudAPIAppSecret:           os.Getenv("CLOUD_API_APP_SECRET"),
		CloudAPIVerifyToken:         os.Getenv("CLOUD_API_VERIFY_TOKEN"),
		CloudAPIHTTPTimeout:         time.Duration(cloudAPITimeout) * time.Second,
		CloudAPIMediaTimeout:        time.Duration(cloudAPIMediaTimeout) * time.Second,
		CloudAPIMaxWebhookBytes:     cloudAPIMaxWebhookBytes,
		CloudAPIMaxHeaderBytes:      cloudAPIMaxHeaderBytes,
		CloudAPIMaxMediaBytes:       cloudAPIMaxMediaBytes,
		CloudAPIMediaWorkers:        cloudAPIMediaWorkers,
		CloudAPIWindowHours:         cloudAPIWindowHours,
		CloudAPIRPS:                 cloudAPIRPS,
		CloudAPIEmbeddedConfigID:    strings.TrimSpace(os.Getenv("CLOUD_API_EMBEDDED_CONFIG_ID")),
		CloudAPIEmbeddedRedirectURI: strings.TrimSpace(os.Getenv("CLOUD_API_EMBEDDED_REDIRECT_URI")),
		CloudGroupsEnabled:          config_env.Bool("CLOUD_GROUPS", false),
		CloudCallingEnabled:         config_env.Bool("CLOUD_CALLING", false),
		CloudFlowsEnabled:           config_env.Bool("CLOUD_FLOWS", false),
		HttpAccessLog:               strings.ToLower(strings.TrimSpace(os.Getenv(config_env.HTTP_ACCESS_LOG))),
		DatabaseMaxOpenConns:        dbMaxOpen,
		DatabaseMaxIdleConns:        dbMaxIdle,
		DBPoolBudgetPerNode:         dbPoolBudget,
		DBNodeCount:                 nodeCount,
		RateLimitPerMinute:          rateLimitPerMinute,
		CorsAllowedOrigins:          corsAllowedOrigins,
		TrustedProxies:              trustedProxies,
		CompressionEnabled:          compressionEnabled,
		MaxInstances:                maxInstances,
		SendRateLimitPerMinute:      sendRateLimitPerMinute,
		SendMaxConcurrent:           sendMaxConcurrent,
		NodeID:                      nodeID,
		OwnershipLeaseTTLSeconds:    ownershipLeaseTTLSeconds,

		// Go runtime memory tuning (see pkg/gctune).
		GoMemoryLimitMB:                goMemoryLimitMB,
		GoGCPercent:                    goGCPercent,
		GoMemoryReclaimIntervalSeconds: goReclaimInterval,
		GoMemoryReclaimMinIdleMB:       goReclaimMinIdle,
	}

	minioEnabled := config_env.Bool(config_env.MINIO_ENABLED, false)
	if minioEnabled {
		config.MinioEnabled = true
		loadMinioConfig(config)
	}

	return config
}

func loadMinioConfig(config *Config) {
	minioEndpoint := os.Getenv(config_env.MINIO_ENDPOINT)
	panicIfEmpty(config_env.MINIO_ENDPOINT, minioEndpoint)

	minioAccessKey := os.Getenv(config_env.MINIO_ACCESS_KEY)
	panicIfEmpty(config_env.MINIO_ACCESS_KEY, minioAccessKey)

	minioSecretKey := os.Getenv(config_env.MINIO_SECRET_KEY)
	panicIfEmpty(config_env.MINIO_SECRET_KEY, minioSecretKey)

	minioBucket := os.Getenv(config_env.MINIO_BUCKET)
	panicIfEmpty(config_env.MINIO_BUCKET, minioBucket)

	minioUseSSL := config_env.Bool(config_env.MINIO_USE_SSL, false)

	minioRegion := os.Getenv(config_env.MINIO_REGION)

	config.MinioEndpoint = minioEndpoint
	config.MinioAccessKey = minioAccessKey
	config.MinioSecretKey = minioSecretKey
	config.MinioBucket = minioBucket
	config.MinioUseSSL = minioUseSSL
	config.MinioRegion = minioRegion
}

// parseDBPoolConfig turns the DB_MAX_OPEN_CONNS/DB_MAX_IDLE_CONNS strings into
// pool sizes. It defaults to 25/5, clamps invalid values back to the defaults,
// and never lets idle exceed open.
func parseDBPoolConfig(openRaw, idleRaw string) (int, int) {
	const defOpen, defIdle = 25, 5

	open := defOpen
	if openRaw != "" {
		n, err := strconv.Atoi(openRaw)
		if err != nil || n < 1 {
			applog.Logger.LogWarn("[CONFIG] invalid DB_MAX_OPEN_CONNS=%q, using the default of %d", openRaw, defOpen)
		} else {
			open = n
		}
	}

	idle := defIdle
	if idleRaw != "" {
		n, err := strconv.Atoi(idleRaw)
		if err != nil || n < 0 {
			applog.Logger.LogWarn("[CONFIG] invalid DB_MAX_IDLE_CONNS=%q, using the default of %d", idleRaw, defIdle)
		} else {
			idle = n
		}
	}

	if idle > open {
		idle = open
	}
	return open, idle
}

// parseCSV splits a comma-separated env value, trimming spaces and dropping
// empties, so an unset or blank variable yields a nil (empty) slice.
// defaultWebhookBase64MaxBytes keeps images and voice notes inline for existing
// integrations, while a file's in-memory copies stay in the tens of MB.
const defaultWebhookBase64MaxBytes = 5 << 20

func webhookBase64MaxBytes() int64 {
	raw := strings.TrimSpace(os.Getenv(config_env.WEBHOOK_BASE64_MAX_BYTES))
	if raw == "" {
		return defaultWebhookBase64MaxBytes
	}
	limit, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || limit < 0 {
		applog.Logger.LogWarn("[CONFIG] invalid %s=%q, using the default of %d", config_env.WEBHOOK_BASE64_MAX_BYTES, raw, int64(defaultWebhookBase64MaxBytes))
		return defaultWebhookBase64MaxBytes
	}
	return limit
}

// DefaultMaxUploadBytes is the size usually quoted as WhatsApp's own limit.
const DefaultMaxUploadBytes = 2 << 30

// webhookBacklogMaxBytesEnv parses WEBHOOK_BACKLOG_MAX_BYTES (default 1 GiB).
func webhookBacklogMaxBytesEnv() int64 {
	const fallback = int64(1 << 30)
	raw := strings.TrimSpace(os.Getenv(config_env.WEBHOOK_BACKLOG_MAX_BYTES))
	if raw == "" {
		return fallback
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		applog.Logger.LogWarn("[CONFIG] invalid %s=%q, using the default of %d", config_env.WEBHOOK_BACKLOG_MAX_BYTES, raw, fallback)
		return fallback
	}
	return n
}

func maxUploadBytes() int64 {
	raw := strings.TrimSpace(os.Getenv(config_env.MAX_UPLOAD_BYTES))
	if raw == "" {
		return DefaultMaxUploadBytes
	}
	limit, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || limit <= 0 {
		applog.Logger.LogWarn("[CONFIG] invalid %s=%q, using the default of %d", config_env.MAX_UPLOAD_BYTES, raw, DefaultMaxUploadBytes)
		return DefaultMaxUploadBytes
	}
	return limit
}

func mediaRetentionDays(messageDays int) int {
	raw := strings.TrimSpace(os.Getenv(config_env.MEDIA_RETENTION_DAYS))
	if raw == "" {
		return messageDays
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days < 0 {
		applog.Logger.LogWarn("[CONFIG] invalid %s=%q, using %d day(s)", config_env.MEDIA_RETENTION_DAYS, raw, messageDays)
		return messageDays
	}
	return days
}

// nonNegativeIntEnv parses a non-negative integer env value; anything
// invalid or negative is 0 (feature off).
func nonNegativeIntEnv(raw string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n > 0 {
		return n
	}
	return 0
}

// positiveIntOr parses a positive integer env value, falling back when
// unset, invalid or non-positive.
func positiveIntOr(raw string, fallback int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n > 0 {
		return n
	}
	return fallback
}

// openAIBaseURL defaults to the public OpenAI API base.
// sqsRegion prefers WAMUX_SQS_REGION, then the standard AWS_REGION; empty
// lets the producer derive it from the queue URL host.
func sqsRegion() string {
	if v := strings.TrimSpace(os.Getenv(config_env.WAMUX_SQS_REGION)); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv(config_env.AWS_REGION))
}

func openAIBaseURL() string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv(config_env.OPENAI_BASE_URL)), "/"); v != "" {
		return v
	}
	return "https://api.openai.com/v1"
}

// openAITranscribeModel defaults to gpt-transcribe.
func openAITranscribeModel() string {
	if v := strings.TrimSpace(os.Getenv(config_env.OPENAI_TRANSCRIBE_MODEL)); v != "" {
		return v
	}
	return "gpt-transcribe"
}

// mediaConcurrency parses WAMUX_MEDIA_CONCURRENCY, defaulting to 2 so a
// burst of large attachments cannot monopolise the process (matches the WuzAPI
// default; operators can raise it explicitly).
func mediaConcurrency() int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(config_env.WAMUX_MEDIA_CONCURRENCY))); err == nil && n > 0 {
		return n
	}
	return 2
}

// minFreeDiskBytesEnv parses MIN_FREE_DISK_BYTES (0 = disabled). Invalid or
// negative values warn and disable the check rather than aborting boot.
func minFreeDiskBytesEnv() int64 {
	raw := strings.TrimSpace(os.Getenv(config_env.MIN_FREE_DISK_BYTES))
	if raw == "" {
		return 0
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		applog.Logger.LogWarn("[CONFIG] invalid %s=%q, disk readiness check disabled", config_env.MIN_FREE_DISK_BYTES, raw)
		return 0
	}
	return n
}

// minFreeDiskPercentEnv parses MIN_FREE_DISK_PERCENT (0..100, 0 = disabled).
func minFreeDiskPercentEnv() float64 {
	raw := strings.TrimSpace(os.Getenv(config_env.MIN_FREE_DISK_PERCENT))
	if raw == "" {
		return 0
	}
	pct, err := strconv.ParseFloat(raw, 64)
	if err != nil || pct < 0 || pct > 100 {
		applog.Logger.LogWarn("[CONFIG] invalid %s=%q, disk readiness check disabled", config_env.MIN_FREE_DISK_PERCENT, raw)
		return 0
	}
	return pct
}

func tracingEndpoint() string {
	ep := strings.TrimSpace(os.Getenv(config_env.OTEL_EXPORTER_OTLP_ENDPOINT))
	if ep == "" && config_env.Bool(config_env.OTEL_TRACING_ENABLED, false) {
		return "localhost:4317"
	}
	return ep
}

// normalizeLogOutput accepts the three documented destinations. Empty is not
// valid here; callers choose the default. Values are case-insensitive/trimmed.
func normalizeLogOutput(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "file":
		return "file", true
	case "console":
		return "console", true
	case "both":
		return "both", true
	default:
		return "", false
	}
}

// LogOutputMode returns the normalized per-instance log destination. Empty or
// unknown values fall back to "file" so tests and zero-value configs keep the
// historical file-logging behaviour.
func (c *Config) LogOutputMode() string {
	if c == nil {
		return "file"
	}
	if mode, ok := normalizeLogOutput(c.LogOutput); ok {
		return mode
	}
	return "file"
}

// LogsToFile reports whether per-instance log lines are written to
// <LOG_DIRECTORY>/<instanceId>/instance.log.
func (c *Config) LogsToFile() bool {
	mode := c.LogOutputMode()
	return mode == "file" || mode == "both"
}

// LogsToConsole reports whether per-instance log lines are written to stderr.
func (c *Config) LogsToConsole() bool {
	mode := c.LogOutputMode()
	return mode == "console" || mode == "both"
}

// instanceLogLevel normalises LOG_LEVEL. Anything unknown is the default, INFO,
// so a typo cannot switch the logs off.
func instanceLogLevel(raw string) string {
	switch level := strings.ToUpper(strings.TrimSpace(raw)); level {
	case "DEBUG", "INFO", "WARN", "ERROR":
		return level
	case "WARNING":
		return "WARN"
	}
	return "INFO"
}

// whatsmeowLogLevel turns DEBUG_ENABLED into a whatsmeow level. The raw value used
// to be passed straight through, and whatsmeow treats any name it does not know as
// DEBUG, so DEBUG_ENABLED=0 logged every protocol node. Empty means the default.
func whatsmeowLogLevel(raw string) string {
	level := strings.ToUpper(strings.TrimSpace(raw))
	switch level {
	case "DEBUG", "INFO", "WARN", "ERROR":
		return level
	}
	if config_env.Bool(config_env.WA_DEBUG, false) {
		return "DEBUG"
	}
	return ""
}

func parseCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func panicIfEmpty(key, value string) {
	if value == "" {
		if !config_env.Bool(config_env.WA_DEBUG, false) {
			applog.Logger.LogInfo("You are NOT on development mode")
		}
		applog.Logger.LogFatal("[CONFIG] required configuration variable is missing. Please check your environment configuration.")
	}
}

// validateAMQPURL validates if the AMQP URL has the correct scheme and format
func validateAMQPURL(amqpURL string) error {
	if amqpURL == "" {
		return nil // Empty URL is allowed (RabbitMQ disabled)
	}

	// Parse the URL
	parsedURL, err := url.Parse(amqpURL)
	if err != nil {
		return fmt.Errorf("invalid AMQP URL format: %v", err)
	}

	// Check if scheme is valid
	if parsedURL.Scheme != "amqp" && parsedURL.Scheme != "amqps" {
		return fmt.Errorf("AMQP scheme must be either 'amqp://' or 'amqps://', got: '%s://'", parsedURL.Scheme)
	}

	// Check if host is present
	if parsedURL.Host == "" {
		return fmt.Errorf("AMQP URL must include a host")
	}

	applog.Logger.LogInfo("[CONFIG] AMQP URL validation successful: %s://%s", parsedURL.Scheme, parsedURL.Host)
	return nil
}

// envInt reads an integer from the environment, falling back to the default
// when the variable is absent or not a number. An invalid value does not stop
// the service: the default is safe, and a misconfigured protection should not
// prevent boot.
func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		applog.Logger.LogWarn("[CONFIG] %s inválido (%q), usando %d", key, raw, fallback)
		return fallback
	}
	return value
}

// envIntSigned is envInt that also accepts negatives (e.g. -1 disables).
func envIntSigned(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		applog.Logger.LogWarn("[CONFIG] %s inválido (%q), usando %d", key, raw, fallback)
		return fallback
	}
	return value
}
