package server_handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	call_service "github.com/wamux-dev/wamux/pkg/call/service"
	producer_interfaces "github.com/wamux-dev/wamux/pkg/events/interfaces"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

func TestHealthReturns503WhenDiskBelowThreshold(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &serverHandler{version: "test", dataDir: t.TempDir()}
	h.SetDiskThresholds(1<<62, 0) // impossible threshold

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	h.HealthHandler(c)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["ready"] != false {
		t.Fatalf("ready = %v, want false", body["ready"])
	}
	checks, _ := body["checks"].(map[string]any)
	disk, _ := checks["disk"].(map[string]any)
	if disk == nil || disk["ok"] != false {
		t.Fatalf("disk check = %+v", checks)
	}
}

func TestHealthReturns503WhenDatabasePingFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &serverHandler{version: "test"}
	h.SetReadinessCheck(func(context.Context) error { return errors.New("db down") })

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	h.ReadyHandler(c)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["ready"] != false {
		t.Fatalf("ready = %v", body["ready"])
	}
	checks, _ := body["checks"].(map[string]any)
	pg, _ := checks["postgres"].(map[string]any)
	if pg == nil || pg["ok"] != false {
		t.Fatalf("postgres check = %+v", checks)
	}
}

func TestReadyReturns200WhenChecksPass(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &serverHandler{
		version:  "test",
		dataDir:  t.TempDir(),
		overview: fakeHealthOverview{stats: whatsmeow_service.RuntimeStats{InstancesTotal: 2, InstancesConnected: 1}},
	}
	h.SetReadinessCheck(func(context.Context) error { return nil })
	h.SetDiskThresholds(0, 0)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	h.ReadyHandler(c)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["ready"] != true || body["status"] != "ok" {
		t.Fatalf("ready=%v status=%v", body["ready"], body["status"])
	}
	checks, _ := body["checks"].(map[string]any)
	if checks["postgres"] == nil || checks["disk"] == nil {
		t.Fatalf("checks missing: %+v", checks)
	}
}

func TestNewObservabilitySeriesRender(t *testing.T) {
	o := NewObservability(nil, nil)
	o.ObserveHTTP("GET", "/x", 200, 15*time.Millisecond)
	o.ObserveEvent("webhook", "ok", 5*time.Millisecond)
	o.ObserveEventDelivery("webhook", "ok", 20*time.Millisecond)
	o.ObserveEventDeadLetter("webhook", "queue_full")
	o.ObserveCallStarted("inst-1", true)
	o.ObserveCallAnswered("inst-1", true, 800*time.Millisecond)
	o.ObserveCallBridgeFrame("audio_out")
	o.ObserveCallBridgeDrop("audio_upload")
	o.ObserveCallVideoKeyframeRequest()
	o.ObserveCallMediaError("video_send")
	o.ObserveCallEnded("inst-1", true, 30*time.Second, "completed")

	out := o.Render()
	for _, want := range []string{
		`http_requests_total{method="GET",route="/x",status="200"} 1`,
		`http_request_duration_seconds_count{method="GET",route="/x",status="200"} 1`,
		`wamux_events_total{broker="webhook",result="ok"} 1`,
		`wamux_events_delivery_total{broker="webhook",result="ok"} 1`,
		`wamux_events_dlq_total{broker="webhook",reason="queue_full"} 1`,
		`wamux_events_last_delivery_age_seconds{broker="webhook"}`,
		`wamux_calls_active{instance="inst-1"} 0`,
		`wamux_calls_total{direction="incoming",result="started"} 1`,
		`wamux_calls_total{direction="incoming",result="answered"} 1`,
		`wamux_calls_total{direction="incoming",result="completed"} 1`,
		`wamux_call_bridge_frames_total{kind="audio_out"} 1`,
		`wamux_call_bridge_drops_total{kind="audio_upload"} 1`,
		`wamux_call_video_keyframes_total 1`,
		`wamux_call_media_errors_total{stage="video_send"} 1`,
	} {
		if !containsLine(out, want) {
			t.Fatalf("metrics output missing %q:\n%s", want, out)
		}
	}
}

func containsLine(out, prefix string) bool {
	for _, line := range splitLines(out) {
		if len(line) >= len(prefix) && line[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

var (
	_ producer_interfaces.Observer = (*Observability)(nil)
	_ call_service.Observer        = (*Observability)(nil)
)
