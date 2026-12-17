package httpguard

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type recordingObserver struct {
	calls []struct {
		method, route string
		status        int
	}
}

func (r *recordingObserver) ObserveHTTP(method, route string, status int, _ time.Duration) {
	r.calls = append(r.calls, struct {
		method, route string
		status        int
	}{method, route, status})
}

func TestMetricsMiddlewareRecordsRouteTemplate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	obs := &recordingObserver{}
	r := gin.New()
	r.Use(Metrics(obs))
	r.GET("/items/:id", func(c *gin.Context) { c.Status(http.StatusCreated) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/items/42", nil))

	if len(obs.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(obs.calls))
	}
	got := obs.calls[0]
	if got.method != "GET" || got.route != "/items/:id" || got.status != http.StatusCreated {
		t.Fatalf("unexpected observation: %+v", got)
	}
}

func TestMetricsMiddlewareLabelsUnmatched(t *testing.T) {
	gin.SetMode(gin.TestMode)
	obs := &recordingObserver{}
	r := gin.New()
	r.Use(Metrics(obs))
	r.GET("/known", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/nope/123", nil))

	if len(obs.calls) != 1 || obs.calls[0].route != "unmatched" || obs.calls[0].status != http.StatusNotFound {
		t.Fatalf("unexpected observation: %+v", obs.calls)
	}
}

func TestMetricsMiddlewareNilObserverIsNoOp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Metrics(nil))
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
}
