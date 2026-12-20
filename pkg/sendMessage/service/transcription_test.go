package send_service

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	config "github.com/wamux-dev/wamux/pkg/config"
)

func TestTranscribeAudioBase64(t *testing.T) {
	var gotAuth, gotModel string
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		if strings.Contains(gotBody, `name="model"`) && strings.Contains(gotBody, "gpt-transcribe") {
			gotModel = "gpt-transcribe"
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"olá mundo"}`))
	}))
	defer srv.Close()

	s := &sendService{config: &config.Config{
		OpenAIAPIKey:          "test-key",
		OpenAIBaseURL:         srv.URL,
		OpenAITranscribeModel: "gpt-transcribe",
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
	if gotModel != "gpt-transcribe" {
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
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad audio"}`))
	}))
	defer srv.Close()

	s := &sendService{config: &config.Config{OpenAIAPIKey: "k", OpenAIBaseURL: srv.URL}}
	_, err := s.TranscribeAudio(&TranscribeStruct{Base64: base64.StdEncoding.EncodeToString([]byte("x"))})
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("err = %v, want upstream 400", err)
	}
	// Without an explicit model the service falls back to gpt-transcribe.
	if !strings.Contains(gotBody, "gpt-transcribe") {
		t.Fatalf("default model missing from multipart body: %s", gotBody)
	}
}

func TestTranscribeAudioLanguageFieldByModel(t *testing.T) {
	capture := func(t *testing.T, model string) string {
		t.Helper()
		var gotBody string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			gotBody = string(body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"text":"ok"}`))
		}))
		defer srv.Close()

		s := &sendService{config: &config.Config{
			OpenAIAPIKey:          "k",
			OpenAIBaseURL:         srv.URL,
			OpenAITranscribeModel: model,
		}}
		if _, err := s.TranscribeAudio(&TranscribeStruct{
			Base64:   base64.StdEncoding.EncodeToString([]byte("x")),
			Language: "pt",
		}); err != nil {
			t.Fatal(err)
		}
		return gotBody
	}

	// gpt-transcribe takes languages[] and rejects the singular field.
	body := capture(t, "gpt-transcribe")
	if !strings.Contains(body, `name="languages[]"`) || strings.Contains(body, `name="language"`) {
		t.Fatalf("gpt-transcribe body = %q, want languages[] only", body)
	}
	// Custom OpenAI-compatible endpoints keep the singular language field.
	body = capture(t, "custom-stt-model")
	if !strings.Contains(body, `name="language"`) || strings.Contains(body, `name="languages[]"`) {
		t.Fatalf("custom model body = %q, want language only", body)
	}
}

func TestTranscribeAudioRequiresInput(t *testing.T) {
	s := &sendService{config: &config.Config{OpenAIAPIKey: "k"}}
	if _, err := s.TranscribeAudio(&TranscribeStruct{}); err == nil {
		t.Fatal("expected error for empty input")
	}
}
