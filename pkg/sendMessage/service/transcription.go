package send_service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	localmedia "github.com/wamux-dev/wamux/pkg/media"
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
	audioFile, filename, err := transcriptionAudioFile(data)
	if err != nil {
		return "", err
	}
	defer os.Remove(audioFile.Name())
	defer audioFile.Close()

	model := strings.TrimSpace(s.config.OpenAITranscribeModel)
	if model == "" {
		model = "gpt-transcribe"
	}
	base := strings.TrimRight(strings.TrimSpace(s.config.OpenAIBaseURL), "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}

	// The multipart body is assembled in a spool file (not a bytes.Buffer):
	// audio up to the 64MiB cap then exists exactly once, on disk.
	bodyFile, err := localmedia.CreateTemp()
	if err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}
	defer os.Remove(bodyFile.Name())
	defer bodyFile.Close()
	mw := multipart.NewWriter(bodyFile)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}
	if _, err := io.Copy(part, audioFile); err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}
	if err := mw.WriteField("model", model); err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}
	if data.Language != "" {
		// gpt-transcribe takes languages[] (a list) instead of the singular
		// language field older models accept; sending both is rejected.
		field := "language"
		if model == "gpt-transcribe" {
			field = "languages[]"
		}
		if err := mw.WriteField(field, data.Language); err != nil {
			return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
		}
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}
	bodyInfo, err := bodyFile.Stat()
	if err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}
	if _, err := bodyFile.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("failed to prepare transcription upload: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), transcriptionHTTPClient.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/audio/transcriptions", bodyFile)
	if err != nil {
		return "", fmt.Errorf("failed to create transcription request: %w", err)
	}
	req.ContentLength = bodyInfo.Size()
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

// transcriptionAudioFile resolves the request's audio (URL fetch through
// the SSRF-guarded media client, or streamed base64 decode) into a spool
// file under the remote-media cap, so the bytes exist once, on disk.
// The caller removes and closes the file. The base64 JSON string itself
// is already in memory (request body) — decoding streams from it without
// a second full copy.
func transcriptionAudioFile(data *TranscribeStruct) (*os.File, string, error) {
	switch {
	case data.Url != "":
		file, err := downloadRemoteMediaToFile(data.Url)
		if err != nil {
			return nil, "", err
		}
		name := data.Filename
		if name == "" {
			name = path.Base(data.Url)
		}
		return file, safeTranscriptionFilename(name), nil
	case data.Base64 != "":
		file, err := localmedia.CreateTemp()
		if err != nil {
			return nil, "", err
		}
		written, err := io.Copy(file, io.LimitReader(
			base64.NewDecoder(base64.StdEncoding, strings.NewReader(data.Base64)),
			maxRemoteMediaBytes+1))
		if err != nil {
			file.Close()
			os.Remove(file.Name())
			return nil, "", fmt.Errorf("invalid base64: %w", err)
		}
		if written > maxRemoteMediaBytes {
			file.Close()
			os.Remove(file.Name())
			return nil, "", fmt.Errorf("audio exceeds %d bytes", maxRemoteMediaBytes)
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			file.Close()
			os.Remove(file.Name())
			return nil, "", err
		}
		return file, safeTranscriptionFilename(data.Filename), nil
	default:
		return nil, "", errors.New("url or base64 is required")
	}
}

// downloadRemoteMediaToFile streams a caller-supplied URL to a spool file
// under the same guards fetchRemoteMedia applies in memory (media
// semaphore, status check, remote-media cap) plus a disk-space pre-check.
func downloadRemoteMediaToFile(rawURL string) (*os.File, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	release, err := acquireMedia(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to download media: %w", err)
	}
	req.Header.Set("User-Agent", outboundUserAgent)
	resp, err := mediaHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to download media: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("failed to download media: HTTP status %d", resp.StatusCode)
	}
	if err := localmedia.EnsureFreeSpace("", resp.ContentLength); err != nil {
		return nil, err
	}
	file, err := localmedia.CreateTemp()
	if err != nil {
		return nil, err
	}
	written, err := io.Copy(file, io.LimitReader(resp.Body, maxRemoteMediaBytes+1))
	if err != nil {
		file.Close()
		os.Remove(file.Name())
		return nil, err
	}
	if written > maxRemoteMediaBytes {
		file.Close()
		os.Remove(file.Name())
		return nil, fmt.Errorf("remote body exceeds %d bytes", maxRemoteMediaBytes)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		file.Close()
		os.Remove(file.Name())
		return nil, err
	}
	return file, nil
}

func safeTranscriptionFilename(name string) string {
	name = path.Base(strings.TrimSpace(name))
	if name == "" || name == "." || name == "/" {
		return "audio.ogg"
	}
	return name
}
