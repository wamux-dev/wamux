package send_service

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	config "github.com/felipeestevanatto/wamux/pkg/config"
)

func TestTranscribeAudioBase64(t *testing.T) {
	var gotAuth, gotModel string
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		if strings.Contains(gotBody, `name="model"`) && strings.Contains(gotBody, "whisper-1") {
			gotModel = "whisper-1"
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"olá mundo"}`))
	}))
	defer srv.Close()

	s := &sendService{config: &config.Config{
		OpenAIAPIKey:          "test-key",
		OpenAIBaseURL:         srv.URL,
		OpenAITranscribeModel: "whisper-1",
	}}
	text, err := s.TranscribeAudio(&TranscribeStruct{
		Base64:   base64.StdEncoding.EncodeToString([]byte("fakeoggbytes")),
		Filename: "voice.ogg",
	})
	if err != nil {
		t.Fatal(err)
	}
	if text != "olá mundo" {
		t.Fatalf("text = %q, want olá mundo", text)
	}
	if gotAuth != "Bearer test-key" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if gotModel != "whisper-1" {
		t.Fatalf("model field not found in multipart body: %s", gotBody)
	}
	if !strings.Contains(gotBody, "fakeoggbytes") {
		t.Fatalf("audio bytes missing from upload: %s", gotBody)
	}
}

func TestTranscribeAudioNotConfigured(t *testing.T) {
	s := &sendService{config: &config.Config{}}
	_, err := s.TranscribeAudio(&TranscribeStruct{Base64: base64.StdEncoding.EncodeToString([]byte("x"))})
	if !errors.Is(err, ErrTranscriptionNotConfigured) {
		t.Fatalf("err = %v, want ErrTranscriptionNotConfigured", err)
	}
}

func TestTranscribeAudioUpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad audio"}`))
	}))
	defer srv.Close()

	s := &sendService{config: &config.Config{OpenAIAPIKey: "k", OpenAIBaseURL: srv.URL}}
	_, err := s.TranscribeAudio(&TranscribeStruct{Base64: base64.StdEncoding.EncodeToString([]byte("x"))})
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("err = %v, want upstream 400", err)
	}
}

func TestTranscribeAudioRequiresInput(t *testing.T) {
	s := &sendService{config: &config.Config{OpenAIAPIKey: "k"}}
	if _, err := s.TranscribeAudio(&TranscribeStruct{}); err == nil {
		t.Fatal("expected error for empty input")
	}
}
