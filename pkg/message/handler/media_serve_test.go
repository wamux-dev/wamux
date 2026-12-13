package message_handler

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func serveFile(t *testing.T, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("<html><script>alert(1)</script>"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := file.Stat()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/chat/media/MSG1", nil)
	(&messageHandler{}).serveOpenedMedia(c, "MSG1", file, info, contentType)
	return w
}

func TestStoredMediaFromSenderCannotRunAsPage(t *testing.T) {
	for _, ct := range []string{"text/html", "image/svg+xml", "application/xhtml+xml", "text/xml", "", "nonsense"} {
		w := serveFile(t, ct)
		if got := w.Header().Get("Content-Type"); got != "application/octet-stream" {
			t.Errorf("%q served as %q", ct, got)
		}
		if !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
			t.Errorf("%q not an attachment: %q", ct, w.Header().Get("Content-Disposition"))
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
			t.Errorf("%q missing nosniff/sandbox: %v", ct, w.Header())
		}
	}
}

func TestStoredPassiveMediaStaysInline(t *testing.T) {
	for _, ct := range []string{"image/jpeg", "image/webp", "video/mp4", "audio/ogg; codecs=opus", "application/pdf"} {
		w := serveFile(t, ct)
		if got := w.Header().Get("Content-Type"); got != ct {
			t.Errorf("%q served as %q", ct, got)
		}
		if w.Header().Get("Content-Disposition") != "" {
			t.Errorf("%q forced to download", ct)
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%q missing nosniff", ct)
		}
	}
}
