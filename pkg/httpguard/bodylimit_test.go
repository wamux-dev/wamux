package httpguard

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func bodyLimitEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	eng := gin.New()
	eng.Use(BodyLimit(10, map[string]struct{}{"/upload": {}}))
	read := func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	}
	eng.POST("/json", read)
	eng.POST("/upload", read)
	return eng
}

func TestBodyLimitCapsChunkedAndDeclaredBodies(t *testing.T) {
	eng := bodyLimitEngine()
	cases := []struct {
		name   string
		path   string
		body   string
		length int64 // -1 = chunked (no declared length)
		want   int
	}{
		{"small", "/json", "12345", 5, http.StatusOK},
		{"declared too large", "/json", strings.Repeat("x", 11), 11, http.StatusRequestEntityTooLarge},
		{"chunked too large", "/json", strings.Repeat("x", 50), -1, http.StatusRequestEntityTooLarge},
		{"exempt route", "/upload", strings.Repeat("x", 50), -1, http.StatusOK},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.ContentLength = tc.length
		w := httptest.NewRecorder()
		eng.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, w.Code, tc.want)
		}
	}
}
