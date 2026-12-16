package instance_handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	instance_service "github.com/wamux-dev/wamux/pkg/instance/service"
)

type settingsStubService struct {
	instance_service.InstanceService
	calls  int
	data   *instance_service.ConnectStruct
	events string
	err    error
}

func (s *settingsStubService) UpdateSettings(data *instance_service.ConnectStruct, instance *instance_model.Instance) (*instance_model.Instance, string, error) {
	s.calls++
	s.data = data
	if s.err != nil {
		return nil, "", s.err
	}
	if len(data.Subscribe) > 0 {
		instance.Events = strings.Join(data.Subscribe, ",")
	}
	if data.WebhookUrl != nil {
		instance.Webhook = *data.WebhookUrl
	}
	s.events = instance.Events
	return instance, instance.Events, nil
}

func TestUpdateSettingsHandlerBindsAndReturnsSettings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &settingsStubService{}
	h := NewInstanceHandler(svc, &config.Config{})
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("instance", &instance_model.Instance{Id: "inst-1", Jid: "5511@s.whatsapp.net"})
	})
	r.PUT("/instance/settings", h.UpdateSettings)

	req := httptest.NewRequest(http.MethodPut, "/instance/settings", strings.NewReader(`{"webhookUrl":"https://example.com/hook","subscribe":["MESSAGE","READ_RECEIPT"]}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	if svc.calls != 1 || svc.data == nil {
		t.Fatalf("service calls = %d, data = %#v", svc.calls, svc.data)
	}
	if svc.data.WebhookUrl == nil || *svc.data.WebhookUrl != "https://example.com/hook" {
		t.Fatalf("webhookUrl = %v", svc.data.WebhookUrl)
	}
	var body struct {
		Data struct {
			Jid         string `json:"jid"`
			WebhookUrl  string `json:"webhookUrl"`
			EventString string `json:"eventString"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Data.Jid != "5511@s.whatsapp.net" || body.Data.WebhookUrl != "https://example.com/hook" || body.Data.EventString != "MESSAGE,READ_RECEIPT" {
		t.Fatalf("response = %+v", body.Data)
	}
}
