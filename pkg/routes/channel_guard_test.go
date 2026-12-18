package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/wamux-dev/wamux/pkg/channel"
	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	auth_middleware "github.com/wamux-dev/wamux/pkg/middleware"
)

// fixedAuth authenticates every request as one instance.
type fixedAuth struct{ instance *instance_model.Instance }

func (a fixedAuth) Auth(c *gin.Context)      { c.Set("instance", a.instance) }
func (a fixedAuth) AuthAdmin(c *gin.Context) { c.Set("instance", a.instance) }
func (a fixedAuth) SetScopedTokens(auth_middleware.ScopedTokenResolver) {
}

// Routes under the guarded groups that Cloud instances may use: stored history
// and media come from the database; react/markread and the block list and
// profile routes are routed to Cloud.
var cloudAllowed = map[string]bool{
	"POST /user/block":                   true,
	"POST /user/unblock":                 true,
	"GET /user/blocklist":                true,
	"POST /user/profileStatus":           true,
	"POST /user/profilePicture":          true,
	"POST /message/react":                true,
	"POST /message/markread":             true,
	"GET /chat/history":                  true,
	"GET /chat/history/search":           true,
	"GET /chat/history/capabilities":     true,
	"GET /chat/chats":                    true,
	"POST /chat/read":                    true,
	"GET /chat/contacts":                 true,
	"GET /chat/senders":                  true,
	"GET /chat/media-gallery":            true,
	"GET /chat/media/:messageId":         true,
	"POST /chat/media/:messageId/link":   true,
	"GET /chat/media/:messageId/preview": true,
}

var guardedPrefixes = []string{
	"/user/", "/message/", "/chat/", "/group/", "/call/", "/community/",
	"/label/", "/unlabel/", "/newsletter/",
}

// serve runs one request. The no-op handlers panic when reached, which here
// means the request got past every middleware.
func serve(eng *gin.Engine, method, path string) (rec *httptest.ResponseRecorder, reached bool) {
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(method, strings.NewReplacer(":messageId", "M1").Replace(path), strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	defer func() {
		if recover() != nil {
			reached = true
		}
	}()
	eng.ServeHTTP(rec, req)
	return rec, false
}

func unsupportedOnChannel(rec *httptest.ResponseRecorder) bool {
	if rec.Code != http.StatusUnprocessableEntity {
		return false
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return body["error"] == "unsupported_on_channel"
}

func TestCloudInstancesAreRefusedOnWhatsAppWebOnlyRoutes(t *testing.T) {
	cloud := &instance_model.Instance{Id: "cloud-1", Integration: string(channel.KindCloud)}
	web := &instance_model.Instance{Id: "web-1", Integration: string(channel.KindWhatsAppWeb)}
	cloudEng := NewTestRouter(&config.Config{}, fixedAuth{cloud})
	webEng := NewTestRouter(&config.Config{}, fixedAuth{web})

	checked := 0
	for _, route := range cloudEng.Routes() {
		guardedGroup := false
		for _, prefix := range guardedPrefixes {
			guardedGroup = guardedGroup || strings.HasPrefix(route.Path, prefix)
		}
		if !guardedGroup {
			continue
		}
		checked++
		key := route.Method + " " + route.Path

		rec, reached := serve(cloudEng, route.Method, route.Path)
		if cloudAllowed[key] {
			if unsupportedOnChannel(rec) {
				t.Errorf("%s: refused for a Cloud instance, but Cloud supports it", key)
			}
		} else if reached || !unsupportedOnChannel(rec) {
			t.Errorf("%s: a Cloud instance got through (status %d, reached handler %v)", key, rec.Code, reached)
		}

		if rec, _ := serve(webEng, route.Method, route.Path); unsupportedOnChannel(rec) {
			t.Errorf("%s: refused for a WhatsApp Web instance", key)
		}
	}
	if checked < 50 {
		t.Fatalf("checked only %d routes; the route table moved", checked)
	}
}

// Cloud-only routes (credentials, templates, business assets) must refuse a
// WhatsApp Web instance with the same 422, and never refuse a Cloud one.
// Admin-managed (/cloud/apps, /cloud/admin) and public callback routes are
// not instance-auth routes and stay out of this check.
func TestWebInstancesAreRefusedOnCloudOnlyRoutes(t *testing.T) {
	cloud := &instance_model.Instance{Id: "cloud-1", Integration: string(channel.KindCloud)}
	web := &instance_model.Instance{Id: "web-1", Integration: string(channel.KindWhatsAppWeb)}
	cloudEng := NewTestRouter(&config.Config{}, fixedAuth{cloud})
	webEng := NewTestRouter(&config.Config{}, fixedAuth{web})

	excluded := []string{"/cloud/apps", "/cloud/admin/", "/cloud/embedded/callback", "/webhook/cloud"}
	isCloudRoute := func(path string) bool {
		for _, prefix := range excluded {
			if strings.HasPrefix(path, prefix) {
				return false
			}
		}
		return strings.HasPrefix(path, "/cloud/") ||
			strings.HasPrefix(path, "/instance/cloud/") ||
			path == "/template" || strings.HasPrefix(path, "/template/")
	}

	checked := 0
	for _, route := range cloudEng.Routes() {
		if !isCloudRoute(route.Path) {
			continue
		}
		checked++
		key := route.Method + " " + route.Path

		if rec, reached := serve(webEng, route.Method, route.Path); reached || !unsupportedOnChannel(rec) {
			t.Errorf("%s: a WhatsApp Web instance got through (status %d, reached handler %v)", key, rec.Code, reached)
		}
		if rec, _ := serve(cloudEng, route.Method, route.Path); unsupportedOnChannel(rec) {
			t.Errorf("%s: refused for a Cloud instance, but Cloud serves it", key)
		}
	}
	if checked < 70 {
		t.Fatalf("checked only %d cloud routes; the route table moved", checked)
	}
}
