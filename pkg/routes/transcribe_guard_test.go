package routes

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// slowClients opens n connections that send half a body to /transcribe and
// stall, then counts how many the server still holds after wait.
func slowClients(t *testing.T, guard gin.HandlerFunc, n int, readTimeout, wait time.Duration) int {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/send/transcribe", guard, func(c *gin.Context) {
		_, _ = io.Copy(io.Discard, c.Request.Body)
		c.Status(http.StatusOK)
	})
	server := httptest.NewUnstartedServer(engine)
	server.Config.ReadTimeout = readTimeout
	server.Start()
	defer server.Close()

	conns := make([]net.Conn, n)
	for i := range conns {
		conn, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		fmt.Fprintf(conn, "POST /send/transcribe HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 1000\r\n\r\n{\"audio\":\"")
		conns[i] = conn
	}
	time.Sleep(wait)

	held := 0
	buf := make([]byte, 1)
	for _, conn := range conns {
		_ = conn.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
		if _, err := conn.Read(buf); err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				held++ // nothing came back and the socket is still open
			}
		}
	}
	return held
}

// Transcribe takes a short JSON or form body, not a long upload: a stalled
// client must be dropped at the server's ReadTimeout, not kept for an hour.
func TestTranscribeKeepsServerReadTimeout(t *testing.T) {
	const n = 50
	start := time.Now()
	held := slowClients(t, (&Routes{}).transcribeGuard(), n, 200*time.Millisecond, time.Second)
	t.Logf("slow clients still held 1s after a 200ms ReadTimeout: %d/%d (measured in %v)", held, n, time.Since(start).Round(time.Millisecond))
	if held != 0 {
		t.Fatalf("%d/%d stalled connections outlived ReadTimeout", held, n)
	}
}

// Upload routes keep the long window: a big file takes time to arrive.
func TestUploadGuardStillExtendsTheWindow(t *testing.T) {
	if held := slowClients(t, uploadGuard(1<<20), 5, 200*time.Millisecond, time.Second); held != 5 {
		t.Fatalf("upload connections held %d/5, want all", held)
	}
}
