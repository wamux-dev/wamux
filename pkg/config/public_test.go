package config

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPublicValuesAllowlistAndNoSecretLeak(t *testing.T) {
	cfg := &Config{
		GlobalApiKey:             "super-secret-global-key",
		MinioSecretKey:           "super-secret-minio-key",
		WebhookHmacGlobalKey:     "super-secret-hmac-key",
		WebhookHmacEncryptionKey: []byte("secret-encryption-key-material"),
		DataEncryptionKey:        []byte("secret-data-key-material"),
		AmqpUrl:                  "amqp://user:super-secret-amqp@broker",
		OpenAIAPIKey:             "sk-super-secret-openai",
		CloudAPIAppSecret:        "super-secret-meta-app",
		DatabaseSaveMessages:     true,
		WebhookFiles:             true,
		WebhookBase64MaxBytes:    5 << 20,
		HistorySyncDays:          3650,
		DashboardCacheTTL:        30_000_000_000,
		MetricsAuth:              "admin",
		HttpAccessLog:            "errors",
		SwaggerEnabled:           true,
		PprofEnabled:             false,
		TypebotContactRateLimit:  10,
	}
	values := cfg.PublicValues()
	raw, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	for _, secret := range []string{
		"super-secret-global-key", "super-secret-minio-key",
		"super-secret-hmac-key", "secret-encryption-key", "secret-data-key",
		"super-secret-amqp", "sk-super-secret-openai", "super-secret-meta-app",
	} {
		if strings.Contains(out, secret) {
			t.Fatalf("public values leaked secret %q: %s", secret, out)
		}
	}

	// Only the explicit allowlist may appear in the response.
	allowed := map[string]bool{
		"GLOBAL_API_KEY": false, "POSTGRES_USERS_DB": false, "WEBHOOK_HMAC_KEY": false,
		"OPENAI_API_KEY": false, "AMQP_URL": false, "MINIO_SECRET_KEY": false,
	}
	seen := map[string]PublicValue{}
	for _, item := range values {
		if _, forbidden := allowed[item.Key]; forbidden {
			t.Fatalf("secret-like key exposed: %s", item.Key)
		}
		seen[item.Key] = item
	}
	if len(seen) != len(values) {
		t.Fatalf("duplicate keys in public values: %d vs %d", len(seen), len(values))
	}
	if seen["DATABASE_SAVE_MESSAGES"].Value != "true" ||
		seen["WEBHOOK_BASE64_MAX_BYTES"].Value != "5 MiB" ||
		seen["DASHBOARD_CACHE_TTL_SECONDS"].Value != "30" ||
		seen["METRICS_AUTH"].Value != "admin" {
		t.Fatalf("unexpected formatted values: %+v", seen)
	}
}

func TestNormalizeLogOutput(t *testing.T) {
	for raw, want := range map[string]string{
		"": "file", "file": "file", " FILE ": "file",
		"console": "console", "Console": "console",
		"both": "both", "invalid": "file",
	} {
		cfg := &Config{LogOutput: raw}
		if got := cfg.LogOutputMode(); got != want {
			t.Errorf("LogOutputMode(%q) = %q, want %q", raw, got, want)
		}
		if got := cfg.LogsToFile(); got != (want == "file" || want == "both") {
			t.Errorf("LogsToFile(%q) = %v", raw, got)
		}
		if got := cfg.LogsToConsole(); got != (want == "console" || want == "both") {
			t.Errorf("LogsToConsole(%q) = %v", raw, got)
		}
	}
	var nilCfg *Config
	if nilCfg.LogOutputMode() != "file" || !nilCfg.LogsToFile() || nilCfg.LogsToConsole() {
		t.Fatal("nil Config should default to file output")
	}
}

func TestPublicValuesNilConfig(t *testing.T) {
	var cfg *Config
	if got := cfg.PublicValues(); len(got) != 0 {
		t.Fatalf("nil config returned %v", got)
	}
}
