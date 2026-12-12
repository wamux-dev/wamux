package auth_middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	"github.com/gin-gonic/gin"
)

func TestInstanceHelper(t *testing.T) {
	gin.SetMode(gin.TestMode)

	assert500 := func(t *testing.T, w *httptest.ResponseRecorder) {
		t.Helper()
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500; body=%s", w.Code, w.Body.String())
		}
		var body map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode body: %v (%s)", err, w.Body.String())
		}
		if body["error"] != "instance not found" {
			t.Fatalf("error = %q, want %q", body["error"], "instance not found")
		}
	}

	t.Run("missing instance writes 500 instead of panicking", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		if inst, ok := Instance(c); ok || inst != nil {
			t.Fatalf("Instance() = (%v, %v), want (nil, false)", inst, ok)
		}
		assert500(t, w)
	})

	t.Run("returns the attached instance", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		want := &instance_model.Instance{Id: "abc"}
		c.Set("instance", want)
		if inst, ok := Instance(c); !ok || inst != want {
			t.Fatalf("Instance() = (%v, %v), want the attached instance", inst, ok)
		}
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want nothing written", w.Code)
		}
	})

	t.Run("wrong type writes 500", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("instance", "not-an-instance")
		if inst, ok := Instance(c); ok || inst != nil {
			t.Fatalf("Instance() = (%v, %v), want (nil, false)", inst, ok)
		}
		assert500(t, w)
	})
}
