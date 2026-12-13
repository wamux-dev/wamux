package routes

import (
	"testing"

	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
)

// Every exempt pattern must name a real POST route: a typo would leave the
// real upload route under the default cap, cutting large uploads short.
func TestLargeBodyRoutesAreRegistered(t *testing.T) {
	eng := NewTestRouter(&config.Config{}, fixedAuth{&instance_model.Instance{Id: "i"}})
	posts := map[string]bool{}
	for _, r := range eng.Routes() {
		if r.Method == "POST" {
			posts[r.Path] = true
		}
	}
	// Registered only when their optional handler is wired, which the test
	// router does not do.
	optional := map[string]bool{"/send/async/media": true}
	for path := range LargeBodyRoutes {
		if !posts[path] && !optional[path] {
			t.Errorf("LargeBodyRoutes lists %q, which is not a POST route", path)
		}
	}
}
