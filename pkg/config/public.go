package config

import (
	"fmt"
	"strconv"
	"time"
)

// PublicValue is one non-sensitive runtime setting exposed to the manager's
// About page. Values are built only from explicit Config fields; this file
// never reads os.Environ or any secret-bearing field.
type PublicValue struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func formatByteValue(n int64) string {
	if n <= 0 {
		return strconv.FormatInt(n, 10)
	}
	const (
		kib = 1 << 10
		mib = 1 << 20
		gib = 1 << 30
	)
	switch {
	case n%gib == 0:
		return fmt.Sprintf("%d GiB", n/gib)
	case n%mib == 0:
		return fmt.Sprintf("%d MiB", n/mib)
	case n%kib == 0:
		return fmt.Sprintf("%d KiB", n/kib)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func boolValue(v bool) string { return strconv.FormatBool(v) }
func intValue(v int) string   { return strconv.Itoa(v) }

// PublicValues returns the allowlisted, non-sensitive settings shown on the
// manager's About page. Only explicitly listed Config fields are read; adding a
// field to Config does NOT expose it here. Secrets, DSNs, credentials, keys and
// proxy configuration are deliberately absent.
func (c *Config) PublicValues() []PublicValue {
	if c == nil {
		return []PublicValue{}
	}
	return []PublicValue{
		{Key: "DATABASE_SAVE_MESSAGES", Value: boolValue(c.DatabaseSaveMessages)},
		{Key: "DATABASE_SAVE_HISTORY_SYNC", Value: boolValue(c.DatabaseSaveHistorySync)},
		{Key: "MESSAGE_RETENTION_DAYS", Value: intValue(c.MessageRetentionDays)},
		{Key: "MEDIA_RETENTION_DAYS", Value: intValue(c.MediaRetentionDays)},
		{Key: "WEBHOOK_FILES", Value: boolValue(c.WebhookFiles)},
		{Key: "WEBHOOK_BASE64_MAX_BYTES", Value: formatByteValue(c.WebhookBase64MaxBytes)},
		{Key: "WEBHOOK_INCLUDE_TOKEN", Value: boolValue(c.WebhookIncludeToken)},
		{Key: "MEDIA_LOCAL_STORE", Value: boolValue(c.MediaLocalStore)},
		{Key: "MEDIA_CONCURRENCY", Value: intValue(c.MediaConcurrency)},
		{Key: "MAX_UPLOAD_BYTES", Value: formatByteValue(c.MaxUploadBytes)},
		{Key: "CONNECT_ON_STARTUP", Value: boolValue(c.ConnectOnStartup)},
		{Key: "HISTORY_SYNC_DAYS", Value: intValue(c.HistorySyncDays)},
		{Key: "HISTORY_SYNC_MAX_MB", Value: intValue(c.HistorySyncMaxMB)},
		{Key: "HISTORY_STORAGE_QUOTA_MB", Value: intValue(c.HistoryStorageQuotaMB)},
		{Key: "DASHBOARD_CACHE_TTL_SECONDS", Value: intValue(int(c.DashboardCacheTTL / time.Second))},
		{Key: "RATE_LIMIT_PER_MINUTE", Value: intValue(c.RateLimitPerMinute)},
		{Key: "MAX_INSTANCES", Value: intValue(c.MaxInstances)},
		{Key: "SEND_RATE_LIMIT_PER_MINUTE", Value: intValue(c.SendRateLimitPerMinute)},
		{Key: "SEND_MAX_CONCURRENT", Value: intValue(c.SendMaxConcurrent)},
		{Key: "SEND_DELAY_MS", Value: intValue(c.SendDelayMs)},
		{Key: "SEND_JITTER_MS", Value: intValue(c.SendJitterMs)},
		{Key: "INTEGRATIONS_ALLOW_PRIVATE", Value: boolValue(c.IntegrationsAllowPrivate)},
		{Key: "S3_PUBLIC_READ", Value: boolValue(c.S3PublicRead)},
		{Key: "SWAGGER_ENABLED", Value: boolValue(c.SwaggerEnabled)},
		{Key: "METRICS_AUTH", Value: c.MetricsAuth},
		{Key: "PPROF_ENABLED", Value: boolValue(c.PprofEnabled)},
		{Key: "HTTP_ACCESS_LOG", Value: c.HttpAccessLog},
		{Key: "LOG_OUTPUT", Value: c.LogOutputMode()},
		{Key: "TYPEBOT_CONTACT_RATE_LIMIT", Value: intValue(c.TypebotContactRateLimit)},
	}
}
