package user_service

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/polymorfa/hypermeow/types"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
)

func pictureServer(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	// The real client refuses local addresses.
	previous := profilePictureHTTPClient
	profilePictureHTTPClient = srv.Client()
	t.Cleanup(func() { profilePictureHTTPClient = previous })
	return srv.URL
}

func TestFetchProfilePicture(t *testing.T) {
	url := pictureServer(t, func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("image")) })
	got, err := fetchProfilePicture(url)
	if err != nil || string(got) != "image" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestFetchProfilePictureRefusesOversizedImage(t *testing.T) {
	url := pictureServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Write(bytes.Repeat([]byte{1}, maxProfilePictureBytes+1))
	})
	if _, err := fetchProfilePicture(url); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("err = %v", err)
	}
}

// An error page must not be uploaded as the profile picture.
func TestFetchProfilePictureRefusesErrorStatus(t *testing.T) {
	url := pictureServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("<html>not found</html>"))
	})
	if _, err := fetchProfilePicture(url); err == nil {
		t.Fatal("expected an error")
	}
}

func TestAvatarJIDHasNoPicture(t *testing.T) {
	cases := map[string]bool{
		"status@broadcast":              true,
		"120363000000000000@newsletter": true,
		"0@s.whatsapp.net":              true,
		"5511999990001@s.whatsapp.net":  false,
		"120363000000000001@g.us":       false,
		"100000000000001@lid":           false,
	}
	for raw, want := range cases {
		jid, err := types.ParseJID(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if got := avatarJIDHasNoPicture(jid); got != want {
			t.Errorf("avatarJIDHasNoPicture(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestFetchAvatarSkipsBroadcastAndPlaceholderWithoutNetwork(t *testing.T) {
	instance := &instance_model.Instance{Id: "avatar-skip-instance"}
	for _, raw := range []string{"status@broadcast", "0@s.whatsapp.net"} {
		jid, err := types.ParseJID(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		pic, code, cause := (&userService{}).fetchAvatar(context.Background(), nil, instance, jid, false)
		if pic != nil || code != "" || cause != nil {
			t.Errorf("fetchAvatar(%q) = (%v, %q, %v), want definitive no-picture", raw, pic, code, cause)
		}
	}
}
