package server_handler

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

// SetReadinessCheck wires a dependency ping (the database). Nil disables the
// check. The function must respect ctx cancellation.
func (s *serverHandler) SetReadinessCheck(fn func(context.Context) error) {
	s.readyCheck = fn
}

// SetDiskThresholds configures the readiness disk checks. Zero disables the
// corresponding threshold.
func (s *serverHandler) SetDiskThresholds(minBytes int64, minPercent float64) {
	s.minFreeDiskBytes = minBytes
	s.minFreeDiskPercent = minPercent
}

// healthReport builds the shared health/readiness payload and reports whether
// the process is ready to serve traffic. Critical checks (configured disk
// thresholds, database ping, config error) flip ready to false; the soft
// "no connected instances" signal only marks the status degraded.
func (s *serverHandler) healthReport(ctx context.Context) (gin.H, bool) {
	body := gin.H{
		"status":  "ok",
		"version": s.version,
		"uptime":  int64(time.Since(s.startTime).Seconds()),
		"ready":   true,
	}
	ready := true
	checks := gin.H{}

	if s.configError != "" {
		body["status"] = "degraded"
		body["error"] = s.configError
		ready = false
	}

	if s.readyCheck != nil {
		pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := s.readyCheck(pctx)
		cancel()
		if err != nil {
			checks["postgres"] = gin.H{"ok": false, "error": err.Error()}
			body["status"] = "degraded"
			body["reason"] = "database check failed"
			ready = false
		} else {
			checks["postgres"] = gin.H{"ok": true}
		}
	}

	if s.dataDir != "" {
		if total, _, available, ok := diskUsage(s.dataDir); ok && total > 0 {
			freePercent := float64(available) / float64(total) * 100
			diskOK := true
			if s.minFreeDiskBytes > 0 && int64(available) < s.minFreeDiskBytes {
				diskOK = false
			}
			if s.minFreeDiskPercent > 0 && freePercent < s.minFreeDiskPercent {
				diskOK = false
			}
			checks["disk"] = gin.H{
				"ok":          diskOK,
				"freeBytes":   gaugeInt64(available),
				"totalBytes":  gaugeInt64(total),
				"freePercent": math.Round(freePercent*100) / 100,
			}
			if !diskOK {
				body["status"] = "degraded"
				body["reason"] = "disk space below threshold"
				ready = false
			}
		}
	}

	if s.overview != nil {
		if mp, ok := s.overview.(MetricsProvider); ok {
			rs := mp.RuntimeStats()
			body["instances"] = gin.H{
				"total":     rs.InstancesTotal,
				"connected": rs.InstancesConnected,
			}
			body["persist"] = gin.H{
				"queueDepth": rs.PersistQueueDepth,
				"capacity":   rs.PersistQueueCapacity,
				"dropped":    rs.PersistDropped,
			}
			// A process with known instances but none connected is degraded, not
			// healthy — surface that so a check can act on it.
			if rs.InstancesTotal > 0 && rs.InstancesConnected == 0 {
				body["status"] = "degraded"
				body["reason"] = "no connected instances"
			}
		}
	}

	if s.observability != nil && s.observability.cloud != nil {
		snap := s.observability.cloud.CloudHealth()
		cloudBody := gin.H{
			"credentials": snap.Credentials,
			"registered":  snap.Registered,
			"verified":    snap.Verified,
			"contacts":    snap.Contacts,
			"templates":   snap.Templates,
		}
		if !snap.LastWebhookAt.IsZero() {
			cloudBody["lastWebhookAt"] = snap.LastWebhookAt.UTC().Format(time.RFC3339)
			cloudBody["lastWebhookAgeSeconds"] = int64(time.Since(snap.LastWebhookAt).Seconds())
		}
		body["cloud"] = cloudBody
	}

	if len(checks) > 0 {
		body["checks"] = checks
	}
	body["ready"] = ready
	return body, ready
}

func (s *serverHandler) writeHealth(ctx *gin.Context) {
	base := context.Background()
	if ctx.Request != nil {
		base = ctx.Request.Context()
	}
	body, ready := s.healthReport(base)
	status := http.StatusOK
	if !ready {
		status = http.StatusServiceUnavailable
	}
	ctx.JSON(status, body)
}

// HealthHandler serves GET /server/health: a compact liveness/readiness summary
// that is cheap for an orchestrator or uptime check to poll. Returns 503 when a
// critical readiness check (configured disk thresholds, database ping, config
// error) fails; the JSON body always explains why.
// @Summary Health check
// @Description Public readiness summary in JSON (counts only), cheap enough for an orchestrator to poll. Returns 503 when a critical check fails (database, configured disk thresholds, config error).
// @Tags Server
// @Produce json
// @Success 200 {object} object "status and counts"
// @Failure 503 {object} object "not ready: database or disk check failed"
// @Router /server/health [get]
func (s *serverHandler) HealthHandler(ctx *gin.Context) {
	s.writeHealth(ctx)
}

// ReadyHandler serves GET /server/ready as an explicit readiness alias of
// /server/health (503 when a critical check fails). Kept separate so
// orchestrators can distinguish Kubernetes-style readiness from the
// human-oriented health summary without changing the existing endpoint.
// @Summary Readiness check
// @Description Readiness probe: same JSON as /server/health; 503 when not ready.
// @Tags Server
// @Produce json
// @Success 200 {object} object "ready"
// @Failure 503 {object} object "not ready"
// @Router /server/ready [get]
func (s *serverHandler) ReadyHandler(ctx *gin.Context) {
	s.writeHealth(ctx)
}

// Keep the metrics provider referenced even when health lives in this file.
var _ = whatsmeow_service.RuntimeStats{}
