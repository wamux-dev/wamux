package instance_handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/felipeestevanatto/wamux/pkg/config"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	instance_service "github.com/felipeestevanatto/wamux/pkg/instance/service"
)

type infoStubService struct {
	instance_service.InstanceService
	err   error
	calls int
}

func (s *infoStubService) Info(string) (*instance_model.Instance, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return &instance_model.Instance{Id: "x"}, nil
}

func TestInfoMapsMissingInstanceTo404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	validUUID := "3fa85f64-5717-4562-b3fc-2c963f66afa6"

	cases := []struct {
		name string
		id   string
		err  error
		want int
	}{
		{"deleted instance is 404, not 500", validUUID, gorm.ErrRecordNotFound, http.StatusNotFound},
		{"other errors stay 500", validUUID, errors.New("db down"), http.StatusInternalServerError},
		{"malformed id is 400", "not-a-uuid", nil, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &infoStubService{err: tc.err}
			r := gin.New()
			h := NewInstanceHandler(svc, &config.Config{})
			r.GET("/instance/info/:instanceId", h.Info)

			req := httptest.NewRequest(http.MethodGet, "/instance/info/"+tc.id, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", w.Code, tc.want, w.Body.String())
			}
		})
	}
}
