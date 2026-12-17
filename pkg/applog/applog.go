// Package applog holds the process-wide logger instance.
//
// This used to be a thin wrapper over github.com/gomessguii/logger. That package
// is published by an EvolutionAPI engineer, and this fork is deliberately
// independent of Evolution tooling, so it is implemented locally instead. The
// observable behaviour is unchanged: the same coloured "[service] [LEVEL] msg"
// line on stderr, the same DEBUG_ENABLED gating, and the same optional webhook /
// exception-capture hooks — each a little more robust than before (bounded
// webhook request, no panic on marshal).
//
// The sink is zerolog (already a dependency used by the call engine). Lines
// carry correlation fields (trace_id, span_id, request_id, instance_id) when the
// context provides them; see WithRequestID, WithTraceIDs and FromContext.
//
// It deliberately imports (almost) nothing internal: pkg/config logs through it
// and pkg/logger imports pkg/config, so anything else would create an import
// cycle. The one exception is the dependency-free pkg/config/env (constants and
// tiny helpers), which imports nothing and so cannot cycle.
package applog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog"
	config_env "github.com/wamux-dev/wamux/pkg/config/env"
)

// LogLevel is the severity of a log line.
type LogLevel string

const (
	// INFO is an informational message.
	INFO LogLevel = "INFO"
	// ERR is an error message.
	ERR LogLevel = "ERR"
	// WARN is a warning.
	WARN LogLevel = "WARN"
	// DEBUG is a debug message, emitted only when DebugEnabled is set.
	DEBUG LogLevel = "DEBUG"
)

// WebhookConfig controls optional HTTP notification of WARN/ERROR/FATAL lines.
type WebhookConfig struct {
	// URL receives a JSON payload for each qualifying line. Empty disables it.
	URL string `json:"url"`
	// SendError sends ERROR lines.
	SendError bool `json:"sendError"`
	// SendFatal sends FATAL lines.
	SendFatal bool `json:"sendFatal"`
	// SendWarn sends WARN lines.
	SendWarn bool `json:"sendWarn"`

	// client bounds the webhook request; nil means a default with a timeout. A
	// missing timeout would let a hung endpoint pin a goroutine forever.
	client *http.Client
}

// AppLogger is a process-level logger. The zero value is usable but DebugDisabled;
// prefer NewLogger.
type AppLogger struct {
	// ServiceName is shown in the "[service]" prefix.
	ServiceName string
	// LogContextName labels captured exceptions.
	LogContextName string
	// DebugEnabled controls whether DEBUG lines are emitted.
	DebugEnabled bool
	// CaptureExceptionFunc, when set, is called with the wrapped error for
	// ERROR/FATAL lines.
	CaptureExceptionFunc func(err error)
	// WebhookConfig contains settings for webhook notifications.
	WebhookConfig WebhookConfig

	// zlog is the zerolog sink configured by NewLogger. zlogSet keeps a
	// zero-value AppLogger usable: logger() falls back to a fresh sink.
	zlog    zerolog.Logger
	zlogSet bool
}

// output is where process-level lines are written. Tests swap it to capture
// output; production keeps stderr.
var output io.Writer = os.Stderr

// NewLogger creates a Logger.
func NewLogger(serviceName, logContextName string, debugEnabled bool, webhookConfig WebhookConfig) *AppLogger {
	return &AppLogger{
		ServiceName:    serviceName,
		LogContextName: logContextName,
		DebugEnabled:   debugEnabled,
		WebhookConfig:  webhookConfig,
		zlog:           newZerolog(serviceName, output),
		zlogSet:        true,
	}
}

// newZerolog builds a console sink that keeps the historical look:
// timestamp, coloured [LEVEL], and a magenta [service] prefix. Structured
// fields (trace_id, span_id, request_id, instance_id) are appended by zerolog.
func newZerolog(serviceName string, out io.Writer) zerolog.Logger {
	cw := zerolog.ConsoleWriter{
		Out:        out,
		NoColor:    false,
		TimeFormat: time.RFC3339,
		FormatLevel: func(i interface{}) string {
			level := strings.ToUpper(fmt.Sprint(i))
			switch level {
			case "ERROR", "FATAL", "ERR":
				return "\x1b[41m[ERR]\x1b[0m" // red background
			case "WARN":
				return "\x1b[43m[WARN]\x1b[0m" // yellow background
			case "DEBUG":
				return "\x1b[40m\x1b[37m[DEBUG]\x1b[0m" // black/grey
			default:
				return "\x1b[44m[INFO]\x1b[0m" // blue
			}
		},
		FormatMessage: func(i interface{}) string {
			return fmt.Sprintf("\x1b[35m[%s]\x1b[0m %s", serviceName, fmt.Sprint(i))
		},
		PartsOrder: []string{
			zerolog.TimestampFieldName,
			zerolog.LevelFieldName,
			zerolog.MessageFieldName,
		},
	}
	return zerolog.New(cw).With().Timestamp().Logger()
}

func (l *AppLogger) logger() *zerolog.Logger {
	if l.zlogSet {
		return &l.zlog
	}
	lg := newZerolog(l.ServiceName, output)
	return &lg
}

func zerologLevel(logLevel LogLevel) zerolog.Level {
	switch logLevel {
	case ERR:
		return zerolog.ErrorLevel
	case WARN:
		return zerolog.WarnLevel
	case DEBUG:
		return zerolog.DebugLevel
	default:
		return zerolog.InfoLevel
	}
}

// Correlation fields carried through context. They are identifiers only (never
// message content), matching the AGENTS.md logging rule.
type correlationKey uint8

const (
	keyTraceID correlationKey = iota
	keySpanID
	keyRequestID
	keyInstanceID
)

// Correlation is the set of correlation identifiers attached to a log line.
type Correlation struct {
	TraceID    string
	SpanID     string
	RequestID  string
	InstanceID string
}

func (c Correlation) hasAny() bool {
	return c.TraceID != "" || c.SpanID != "" || c.RequestID != "" || c.InstanceID != ""
}

// WithRequestID attaches a request identifier to ctx.
func WithRequestID(ctx context.Context, id string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, keyRequestID, id)
}

// WithTraceIDs attaches a trace/span identifier pair to ctx.
func WithTraceIDs(ctx context.Context, traceID, spanID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if traceID != "" {
		ctx = context.WithValue(ctx, keyTraceID, traceID)
	}
	if spanID != "" {
		ctx = context.WithValue(ctx, keySpanID, spanID)
	}
	return ctx
}

// WithInstanceID attaches an instance identifier to ctx.
func WithInstanceID(ctx context.Context, id string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, keyInstanceID, id)
}

// CorrelationFromContext extracts the correlation identifiers from ctx.
func CorrelationFromContext(ctx context.Context) Correlation {
	if ctx == nil {
		return Correlation{}
	}
	var c Correlation
	if v, ok := ctx.Value(keyTraceID).(string); ok {
		c.TraceID = v
	}
	if v, ok := ctx.Value(keySpanID).(string); ok {
		c.SpanID = v
	}
	if v, ok := ctx.Value(keyRequestID).(string); ok {
		c.RequestID = v
	}
	if v, ok := ctx.Value(keyInstanceID).(string); ok {
		c.InstanceID = v
	}
	return c
}

// FromContext returns a zerolog logger enriched with the correlation fields
// present in ctx. A nil ctx yields the plain service logger.
func (l *AppLogger) FromContext(ctx context.Context) *zerolog.Logger {
	lg := l.logger().With()
	corr := CorrelationFromContext(ctx)
	if corr.TraceID != "" {
		lg = lg.Str("trace_id", corr.TraceID)
	}
	if corr.SpanID != "" {
		lg = lg.Str("span_id", corr.SpanID)
	}
	if corr.RequestID != "" {
		lg = lg.Str("request_id", corr.RequestID)
	}
	if corr.InstanceID != "" {
		lg = lg.Str("instance_id", corr.InstanceID)
	}
	out := lg.Logger()
	return &out
}

// FromContext returns a logger from the process-wide AppLogger enriched with
// the correlation fields present in ctx.
func FromContext(ctx context.Context) *zerolog.Logger {
	return Logger.FromContext(ctx)
}

func (l *AppLogger) event(ctx context.Context, logLevel LogLevel) *zerolog.Event {
	ev := l.logger().WithLevel(zerologLevel(logLevel))
	corr := CorrelationFromContext(ctx)
	if corr.TraceID != "" {
		ev = ev.Str("trace_id", corr.TraceID)
	}
	if corr.SpanID != "" {
		ev = ev.Str("span_id", corr.SpanID)
	}
	if corr.RequestID != "" {
		ev = ev.Str("request_id", corr.RequestID)
	}
	if corr.InstanceID != "" {
		ev = ev.Str("instance_id", corr.InstanceID)
	}
	return ev
}

// Log emits one line at the given level. DEBUG is dropped unless enabled.
func (l *AppLogger) Log(logLevel LogLevel, format string, v ...any) {
	l.LogCtx(context.Background(), logLevel, format, v...)
}

// LogCtx is Log with correlation fields taken from ctx.
func (l *AppLogger) LogCtx(ctx context.Context, logLevel LogLevel, format string, v ...any) {
	if logLevel == DEBUG && !l.DebugEnabled {
		return
	}
	l.event(ctx, logLevel).Msgf(format, v...)
}

// LogInfo logs an informational message.
func (l *AppLogger) LogInfo(format string, v ...any) {
	l.Log(INFO, format, v...)
}

// LogInfoCtx logs an informational message with correlation fields from ctx.
func (l *AppLogger) LogInfoCtx(ctx context.Context, format string, v ...any) {
	l.LogCtx(ctx, INFO, format, v...)
}

// LogError logs an error, invokes the exception hook if set, and optionally
// notifies the webhook.
func (l *AppLogger) LogError(format string, v ...any) {
	l.LogErrorCtx(context.Background(), format, v...)
}

// LogErrorCtx is LogError with correlation fields from ctx.
func (l *AppLogger) LogErrorCtx(ctx context.Context, format string, v ...any) {
	l.capture(format, v...)
	l.LogCtx(ctx, ERR, format, v...)
	if l.WebhookConfig.SendError {
		l.sendWebhookCtx(ctx, ERR, format, v...)
	}
}

// LogFatal logs an error and exits the process with status 1.
func (l *AppLogger) LogFatal(format string, v ...any) {
	l.capture(format, v...)
	l.Log(ERR, format, v...)
	if l.WebhookConfig.SendFatal {
		l.sendWebhook(ERR, format, v...)
	}
	os.Exit(1)
}

// LogWarn logs a warning and optionally notifies the webhook.
func (l *AppLogger) LogWarn(format string, v ...any) {
	l.LogWarnCtx(context.Background(), format, v...)
}

// LogWarnCtx is LogWarn with correlation fields from ctx.
func (l *AppLogger) LogWarnCtx(ctx context.Context, format string, v ...any) {
	l.LogCtx(ctx, WARN, format, v...)
	if l.WebhookConfig.SendWarn {
		l.sendWebhookCtx(ctx, WARN, format, v...)
	}
}

// LogDebug logs a debug message when debug logging is enabled.
func (l *AppLogger) LogDebug(format string, v ...any) {
	l.Log(DEBUG, format, v...)
}

// LogDebugCtx is LogDebug with correlation fields from ctx.
func (l *AppLogger) LogDebugCtx(ctx context.Context, format string, v ...any) {
	l.LogCtx(ctx, DEBUG, format, v...)
}

// capture calls the exception hook, if configured, with the error wrapped in the
// log context. The original behaviour wrapped with %w; this keeps that.
func (l *AppLogger) capture(format string, v ...any) {
	if l.CaptureExceptionFunc == nil {
		return
	}
	l.CaptureExceptionFunc(fmt.Errorf("{%s} => %w", l.LogContextName, fmt.Errorf(format, v...)))
}

// defaultWebhookTimeout bounds one webhook POST.
const defaultWebhookTimeout = 10 * time.Second

// maxWebhookResponseBytes caps what is read back from the endpoint (the body is
// only checked for status, so a broken endpoint must not stream unbounded data).
const maxWebhookResponseBytes = 4 * 1024

// sendWebhook posts one JSON line to the configured endpoint. Failures are
// logged through Log (never sendWebhook) to avoid any recursion.
func (l *AppLogger) sendWebhook(logLevel LogLevel, format string, v ...any) {
	l.sendWebhookCtx(context.Background(), logLevel, format, v...)
}

// sendWebhookCtx is sendWebhook with additive correlation fields. The existing
// payload fields are part of the webhook contract and stay unchanged; the
// correlation fields are omitempty and only appear when present.
func (l *AppLogger) sendWebhookCtx(ctx context.Context, logLevel LogLevel, format string, v ...any) {
	if l.WebhookConfig.URL == "" {
		return
	}

	corr := CorrelationFromContext(ctx)
	payload := struct {
		ServiceName    string   `json:"serviceName"`
		LogContextName string   `json:"logContextName"`
		Message        string   `json:"message"`
		Level          LogLevel `json:"level"`
		Timestamp      string   `json:"timestamp"`
		TraceID        string   `json:"trace_id,omitempty"`
		SpanID         string   `json:"span_id,omitempty"`
		RequestID      string   `json:"request_id,omitempty"`
		InstanceID     string   `json:"instance_id,omitempty"`
	}{
		ServiceName:    l.ServiceName,
		LogContextName: l.LogContextName,
		Message:        fmt.Sprintf(format, v...),
		Level:          logLevel,
		Timestamp:      time.Now().Format(time.RFC3339),
		TraceID:        corr.TraceID,
		SpanID:         corr.SpanID,
		RequestID:      corr.RequestID,
		InstanceID:     corr.InstanceID,
	}

	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		l.Log(ERR, "Failed to marshal webhook payload: %v", err)
		return
	}

	client := l.WebhookConfig.client
	if client == nil {
		client = &http.Client{Timeout: defaultWebhookTimeout}
	}

	resp, err := client.Post(l.WebhookConfig.URL, "application/json", bytes.NewReader(jsonPayload))
	if err != nil {
		l.Log(ERR, "Failed to send webhook: %v", err)
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxWebhookResponseBytes))

	if resp.StatusCode != http.StatusOK {
		l.Log(ERR, "Webhook responded with status: %s", resp.Status)
	}
}

// WithWebhookClient returns a copy of the config with a custom HTTP client,
// mainly so tests can inject a short-timeout or stubbed client.
func (c WebhookConfig) WithWebhookClient(client *http.Client) WebhookConfig {
	c.client = client
	return c
}

// Logger is the process-wide logger, used for startup, configuration, producers
// and other process-level messages. It writes to stderr; per-instance file
// logging lives in pkg/logger.
var Logger = NewLogger(
	"wamux",
	"app",
	debugEnabled(),
	WebhookConfig{},
)

func debugEnabled() bool {
	return config_env.Bool(config_env.WA_DEBUG, false)
}
