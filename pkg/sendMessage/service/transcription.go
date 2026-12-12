package send_service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"time"
)

// ErrTranscriptionNotConfigured marks transcription calls made without an
// OpenAI key configured (OPENAI_API_KEY unset).
var ErrTranscriptionNotConfigured = errors.New("transcription is not configured (set OPENAI_API_KEY)")

// TranscribeStruct is the transcription request: audio by URL or base64.
type TranscribeStruct struct {
	Url      string `json:"url" example:"https://example.com/audio.ogg"`
	Base64   string `json:"base64,omitempty"`
	Filename string `json:"filename,omitempty" example:"audio.ogg"`
	Language string `json:"language,omitempty" example:"pt"`
}

var transcriptionHTTPClient = &http.Client{Timeout: 2 * time.Minute}

// TranscribeAudio sends audio (by URL or base64) to the configured OpenAI
// transcription endpoint and returns the plain text. It is channel-agnostic:
// transcription is a utility over already-received media, not a send.
func (s *sendService) TranscribeAudio(data *TranscribeStruct) (string, error) {
	if s.config == nil || strings.TrimSpace(s.config.OpenAIAPIKey) == "" {
		return "", ErrTranscriptionNotConfigured
	}
	audio, filename, err := transcriptionAudioBytes(data)
	if err != nil {
		return "", err
	}

	model := strings.TrimSpace(s.config.OpenAITranscribeModel)
	if model == "" {
		model = "whisper-1"
	}
	base := strings.TrimRight(strings.TrimSpace(s.config.OpenAIBaseURL), "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}
	if _, err := part.Write(audio); err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}
	if err := mw.WriteField("model", model); err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}
	if data.Language != "" {
		if err := mw.WriteField("language", data.Language); err != nil {
			return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
		}
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), transcriptionHTTPClient.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/audio/transcriptions", &buf)
	if err != nil {
		return "", fmt.Errorf("failed to create transcription request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.config.OpenAIAPIKey)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := transcriptionHTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("transcription request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("failed to read transcription response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return "", fmt.Errorf("transcription upstream status %d: %s", resp.StatusCode, snippet)
	}
	var parsed struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("failed to parse transcription response: %w", err)
	}
	return strings.TrimSpace(parsed.Text), nil
}

// transcriptionAudioBytes resolves the request's audio (URL fetch through the
// SSRF-guarded media client, or decoded base64) under the remote-media cap.
func transcriptionAudioBytes(data *TranscribeStruct) ([]byte, string, error) {
	switch {
	case data.Url != "":
		audio, err := fetchRemoteMedia(data.Url)
		if err != nil {
			return nil, "", err
		}
		name := data.Filename
		if name == "" {
			name = path.Base(data.Url)
		}
		return audio, safeTranscriptionFilename(name), nil
	case data.Base64 != "":
		audio, err := base64.StdEncoding.DecodeString(data.Base64)
		if err != nil {
			return nil, "", fmt.Errorf("invalid base64: %w", err)
		}
		if int64(len(audio)) > maxRemoteMediaBytes {
			return nil, "", fmt.Errorf("audio exceeds %d bytes", maxRemoteMediaBytes)
		}
		return audio, safeTranscriptionFilename(data.Filename), nil
	default:
		return nil, "", errors.New("url or base64 is required")
	}
}

func safeTranscriptionFilename(name string) string {
	name = path.Base(strings.TrimSpace(name))
	if name == "" || name == "." || name == "/" {
		return "audio.ogg"
	}
	return name
}
