package call_handler

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	websocket_producer "github.com/wamux-dev/wamux/pkg/events/websocket"
)

// The media bridge route lives outside the header-auth group so browser
// WebSocket clients (which cannot set headers) can authenticate with a
// short-lived ticket; these cases pin that resolution.
func TestMediaInstanceIDTickets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &callHandler{globalKey: "test-global-key"}
	now := time.Now()

	ctxFor := func(target string) *gin.Context {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest("GET", target, nil)
		return ctx
	}

	instTicket, err := websocket_producer.IssueInstanceTicket("test-global-key", "inst-1", now)
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := h.mediaInstanceID(ctxFor("/call/media/c1?ticket=" + instTicket)); !ok || id != "inst-1" {
		t.Fatalf("instance ticket: got %q ok=%v, want inst-1 true", id, ok)
	}
	// An instance ticket ignores a spoofed ?instanceId=.
	if id, ok := h.mediaInstanceID(ctxFor("/call/media/c1?ticket=" + instTicket + "&instanceId=other")); !ok || id != "inst-1" {
		t.Fatalf("instance ticket with spoofed id: got %q ok=%v, want inst-1 true", id, ok)
	}

	globalTicket, err := websocket_producer.IssueTicket("test-global-key", now)
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := h.mediaInstanceID(ctxFor("/call/media/c1?ticket=" + globalTicket + "&instanceId=inst-2")); !ok || id != "inst-2" {
		t.Fatalf("global ticket + instanceId: got %q ok=%v, want inst-2 true", id, ok)
	}
	if id, ok := h.mediaInstanceID(ctxFor("/call/media/c1?ticket=" + globalTicket)); ok || id != "" {
		t.Fatalf("global ticket without instanceId: got %q ok=%v, want rejection", id, ok)
	}

	expired, err := websocket_producer.IssueInstanceTicket("test-global-key", "inst-1", now.Add(-2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := h.mediaInstanceID(ctxFor("/call/media/c1?ticket=" + expired)); ok || id != "" {
		t.Fatalf("expired ticket: got %q ok=%v, want rejection", id, ok)
	}

	if id, ok := h.mediaInstanceID(ctxFor("/call/media/c1?ticket=garbage")); ok || id != "" {
		t.Fatalf("garbage ticket: got %q ok=%v, want rejection", id, ok)
	}
}
