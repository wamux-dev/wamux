package send_service

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polymorfa/hypermeow"
)

var webmHeader = []byte{
	0x1a, 0x45, 0xdf, 0xa3, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1f,
	0x42, 0x86, 0x81, 0x01, 0x42, 0xf7, 0x81, 0x01, 0x42, 0xf2, 0x81, 0x04,
	0x42, 0xf3, 0x81, 0x08, 0x42, 0x82, 0x84, 'w', 'e', 'b', 'm',
}

func writeScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// fakeMediaTools replaces ffmpeg/ffprobe with shell scripts: ffmpeg writes a
// fixed MP4 fixture to its last argument and records its args; ffprobe prints
// probeJSON. It returns the path of the args log.
func fakeMediaTools(t *testing.T, probeJSON string, output []byte) string {
	t.Helper()
	prevFFmpeg, prevFFprobe := ffmpegBin, ffprobeBin
	t.Cleanup(func() { ffmpegBin, ffprobeBin = prevFFmpeg, prevFFprobe })

	dir := t.TempDir()
	fixture := filepath.Join(dir, "converted.mp4")
	if err := os.WriteFile(fixture, output, 0o644); err != nil {
		t.Fatal(err)
	}
	argsLog := filepath.Join(dir, "ffmpeg-args.log")
	probeFile := filepath.Join(dir, "probe.json")
	if err := os.WriteFile(probeFile, []byte(probeJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	ffmpeg := filepath.Join(dir, "ffmpeg")
	writeScript(t, ffmpeg, `
for arg in "$@"; do out="$arg"; done
if [ "$out" = "pipe:1" ]; then exit 0; fi
printf '%s\n' "$@" > `+shellQuote(argsLog)+`
cp `+shellQuote(fixture)+` "$out"
`)
	ffprobe := filepath.Join(dir, "ffprobe")
	writeScript(t, ffprobe, `cat `+shellQuote(probeFile)+"\n")
	ffmpegBin, ffprobeBin = ffmpeg, ffprobe
	return argsLog
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func compatibleProbe() string {
	return `{"streams":[{"codec_type":"video","codec_name":"h264","pix_fmt":"yuv420p"},{"codec_type":"audio","codec_name":"aac"}]}`
}

func incompatibleProbe() string {
	return `{"streams":[{"codec_type":"video","codec_name":"vp9","pix_fmt":"yuv420p"},{"codec_type":"audio","codec_name":"opus"}]}`
}

func boolPtr(v bool) *bool { return &v }

func TestVideoCodecsCompatible(t *testing.T) {
	cases := []struct {
		name   string
		codecs videoCodecs
		want   bool
	}{
		{"h264 aac", videoCodecs{HasVideo: true, Video: "h264", VideoPix: "yuv420p", HasAudio: true, Audio: "aac"}, true},
		{"h264 silent", videoCodecs{HasVideo: true, Video: "h264", VideoPix: "yuv420p"}, true},
		{"h264 10bit", videoCodecs{HasVideo: true, Video: "h264", VideoPix: "yuv420p10le"}, false},
		{"h264 opus", videoCodecs{HasVideo: true, Video: "h264", VideoPix: "yuv420p", HasAudio: true, Audio: "opus"}, false},
		{"vp9 aac", videoCodecs{HasVideo: true, Video: "vp9", VideoPix: "yuv420p", HasAudio: true, Audio: "aac"}, false},
		{"no video", videoCodecs{HasAudio: true, Audio: "aac"}, false},
	}
	for _, tc := range cases {
		if got := tc.codecs.compatible(); got != tc.want {
			t.Errorf("%s: compatible() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestVideoTranscodeArgsRequestH264AAC(t *testing.T) {
	args := strings.Join(videoTranscodeArgs("/in.webm", "/out.mp4"), " ")
	for _, want := range []string{"-c:v libx264", "-pix_fmt yuv420p", "-c:a aac", "-movflags +faststart", "/out.mp4"} {
		if !strings.Contains(args, want) {
			t.Errorf("args missing %q: %s", want, args)
		}
	}
}

// A valid MP4 (H.264/AAC) is sent untouched when ffprobe confirms compatibility.
func TestValidMP4IsSentWithoutTranscoding(t *testing.T) {
	argsLog := fakeMediaTools(t, compatibleProbe(), mp4Header)
	h := newSendHarness(t)
	payload := append(append([]byte{}, mp4Header...), []byte("input")...)
	var uploaded []byte
	h.upload = func(_ context.Context, _ *whatsmeow.Client, data []byte, kind whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		uploaded = append([]byte(nil), data...)
		h.uploads = append(h.uploads, kind)
		return whatsmeow.UploadResponse{URL: "https://mmg.test/v", DirectPath: "/v", MediaKey: []byte{1}, FileEncSHA256: []byte{2}, FileSHA256: []byte{3}, FileLength: uint64(len(data))}, nil
	}

	if _, err := h.SendMediaFile(&MediaStruct{Number: testNumber, Type: "video", FormatJid: raw()}, payload, h.instance); err != nil {
		t.Fatalf("SendMediaFile: %v", err)
	}
	if !bytes.Equal(uploaded, payload) {
		t.Fatalf("valid MP4 was modified: got %d bytes, want %d", len(uploaded), len(payload))
	}
	if _, err := os.Stat(argsLog); err == nil {
		t.Fatalf("ffmpeg ran for a compatible MP4: %v", readFile(argsLog))
	}
	if h.only(t).msg.GetVideoMessage().GetMimetype() != "video/mp4" {
		t.Fatalf("message = %+v", h.only(t).msg.GetVideoMessage())
	}
}

func readFile(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func TestSendMediaFileTranscodesWebMToMP4(t *testing.T) {
	converted := append(append([]byte{}, mp4Header...), []byte("-converted")...)
	argsLog := fakeMediaTools(t, incompatibleProbe(), converted)
	h := newSendHarness(t)
	var uploaded []byte
	h.upload = func(_ context.Context, _ *whatsmeow.Client, data []byte, kind whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		uploaded = append([]byte(nil), data...)
		h.uploads = append(h.uploads, kind)
		return whatsmeow.UploadResponse{URL: "https://mmg.test/v", DirectPath: "/v", MediaKey: []byte{1}, FileEncSHA256: []byte{2}, FileSHA256: []byte{3}, FileLength: uint64(len(data))}, nil
	}

	if _, err := h.SendMediaFile(&MediaStruct{Number: testNumber, Type: "video", FormatJid: raw()}, webmHeader, h.instance); err != nil {
		t.Fatalf("SendMediaFile: %v", err)
	}
	if !bytes.Equal(uploaded, converted) {
		t.Fatalf("uploaded %q, want converted fixture", uploaded)
	}
	if h.uploads[0] != whatsmeow.MediaVideo {
		t.Errorf("upload type = %v", h.uploads)
	}
	if video := h.only(t).msg.GetVideoMessage(); video.GetMimetype() != "video/mp4" {
		t.Errorf("video mimetype = %q", video.GetMimetype())
	}
	args := readFile(argsLog)
	for _, want := range []string{"-c:v", "libx264", "yuv420p", "aac"} {
		if !strings.Contains(args, want) {
			t.Errorf("ffmpeg args missing %q:\n%s", want, args)
		}
	}
}

// An MP4 container whose codecs are not H.264/AAC is also transcoded.
func TestSendMediaFileTranscodesIncompatibleMP4(t *testing.T) {
	converted := append(append([]byte{}, mp4Header...), []byte("-reencoded")...)
	fakeMediaTools(t, incompatibleProbe(), converted)
	h := newSendHarness(t)
	var uploaded []byte
	h.upload = func(_ context.Context, _ *whatsmeow.Client, data []byte, kind whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		uploaded = append([]byte(nil), data...)
		h.uploads = append(h.uploads, kind)
		return whatsmeow.UploadResponse{URL: "https://mmg.test/v", DirectPath: "/v", MediaKey: []byte{1}, FileEncSHA256: []byte{2}, FileSHA256: []byte{3}, FileLength: uint64(len(data))}, nil
	}
	payload := append(append([]byte{}, mp4Header...), []byte("vp9")...)

	if _, err := h.SendMediaFile(&MediaStruct{Number: testNumber, Type: "video", FormatJid: raw()}, payload, h.instance); err != nil {
		t.Fatalf("SendMediaFile: %v", err)
	}
	if !bytes.Equal(uploaded, converted) {
		t.Fatalf("uploaded %q, want re-encoded fixture", uploaded)
	}
}

func TestSendMediaFileConvertFalseRejectsNonMP4(t *testing.T) {
	argsLog := fakeMediaTools(t, incompatibleProbe(), mp4Header)
	h := newSendHarness(t)
	_, err := h.SendMediaFile(&MediaStruct{Number: testNumber, Type: "video", Convert: boolPtr(false), FormatJid: raw()}, webmHeader, h.instance)
	if err == nil || !strings.Contains(err.Error(), "invalid file format") || !strings.Contains(err.Error(), "convert is false") {
		t.Fatalf("err = %v", err)
	}
	if len(h.sent) != 0 || len(h.uploads) != 0 {
		t.Fatalf("sent %d, uploaded %d", len(h.sent), len(h.uploads))
	}
	if _, err := os.Stat(argsLog); err == nil {
		t.Fatal("ffmpeg ran with convert:false")
	}
}

func TestSendMediaFileConvertFalseRejectsIncompatibleMP4(t *testing.T) {
	fakeMediaTools(t, incompatibleProbe(), mp4Header)
	h := newSendHarness(t)
	_, err := h.SendMediaFile(&MediaStruct{Number: testNumber, Type: "video", Convert: boolPtr(false), FormatJid: raw()}, mp4Header, h.instance)
	if err == nil || !strings.Contains(err.Error(), "invalid video codecs") {
		t.Fatalf("err = %v", err)
	}
	if len(h.sent) != 0 || len(h.uploads) != 0 {
		t.Fatalf("sent %d, uploaded %d", len(h.sent), len(h.uploads))
	}
}

func TestSendMediaFileConvertFalseKeepsCompatibleMP4(t *testing.T) {
	fakeMediaTools(t, compatibleProbe(), append(mp4Header, []byte("-should-not-be-used")...))
	h := newSendHarness(t)
	var uploaded []byte
	h.upload = func(_ context.Context, _ *whatsmeow.Client, data []byte, kind whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		uploaded = append([]byte(nil), data...)
		h.uploads = append(h.uploads, kind)
		return whatsmeow.UploadResponse{URL: "https://mmg.test/v", DirectPath: "/v", MediaKey: []byte{1}, FileEncSHA256: []byte{2}, FileSHA256: []byte{3}, FileLength: uint64(len(data))}, nil
	}
	if _, err := h.SendMediaFile(&MediaStruct{Number: testNumber, Type: "video", Convert: boolPtr(false), FormatJid: raw()}, mp4Header, h.instance); err != nil {
		t.Fatalf("SendMediaFile: %v", err)
	}
	if !bytes.Equal(uploaded, mp4Header) {
		t.Fatalf("compatible MP4 was changed with convert:false")
	}
}

func TestSendMediaStreamTranscodesWebMWithFFmpegFiles(t *testing.T) {
	converted := append(append([]byte{}, mp4Header...), []byte("-streamed")...)
	fakeMediaTools(t, incompatibleProbe(), converted)
	h := newSendHarness(t)
	read := recordStream(h)
	file := largeFile(t, webmHeader)
	got, err := h.SendMediaStream(&MediaStruct{Number: testNumber, Type: "video", FormatJid: raw()}, file, h.instance)
	if err != nil {
		t.Fatalf("SendMediaStream: %v", err)
	}
	if !bytes.Equal(read.Bytes(), converted) {
		t.Fatalf("uploaded %q, want converted fixture", read.Bytes())
	}
	video := h.only(t).msg.GetVideoMessage()
	if video.GetMimetype() != "video/mp4" || video.GetFileLength() != uint64(len(converted)) {
		t.Fatalf("video = %+v", video)
	}
	if got.MediaMimetype != "video/mp4" {
		t.Errorf("sent mimetype = %q", got.MediaMimetype)
	}
	if h.uploads[0] != whatsmeow.MediaVideo {
		t.Errorf("upload type = %v", h.uploads)
	}
}

func TestSendMediaStreamConvertFalseRejectsWebM(t *testing.T) {
	fakeMediaTools(t, incompatibleProbe(), mp4Header)
	h := newSendHarness(t)
	recordStream(h)
	_, err := h.SendMediaStream(&MediaStruct{Number: testNumber, Type: "video", Convert: boolPtr(false), FormatJid: raw()}, largeFile(t, webmHeader), h.instance)
	if err == nil || !strings.Contains(err.Error(), "invalid file format") {
		t.Fatalf("err = %v", err)
	}
	if len(h.uploads) != 0 || len(h.sent) != 0 {
		t.Fatalf("uploaded %d, sent %d", len(h.uploads), len(h.sent))
	}
}

func TestSendMediaStreamConvertFalseRejectsIncompatibleMP4(t *testing.T) {
	fakeMediaTools(t, incompatibleProbe(), mp4Header)
	h := newSendHarness(t)
	recordStream(h)
	_, err := h.SendMediaStream(&MediaStruct{Number: testNumber, Type: "video", Convert: boolPtr(false), FormatJid: raw()}, largeFile(t, mp4Header), h.instance)
	if err == nil || !strings.Contains(err.Error(), "invalid video codecs") {
		t.Fatalf("err = %v", err)
	}
	if len(h.uploads) != 0 || len(h.sent) != 0 {
		t.Fatalf("uploaded %d, sent %d", len(h.uploads), len(h.sent))
	}
}

// When ffmpeg is missing the conversion error names the missing tool instead
// of sending a broken file.
func TestTranscodeWithoutFFmpegReportsClearly(t *testing.T) {
	prev := ffmpegBin
	ffmpegBin = ""
	t.Cleanup(func() { ffmpegBin = prev })
	h := newSendHarness(t)
	_, err := h.SendMediaFile(&MediaStruct{Number: testNumber, Type: "video", FormatJid: raw()}, webmHeader, h.instance)
	if err == nil || !strings.Contains(err.Error(), "ffmpeg is required") {
		t.Fatalf("err = %v", err)
	}
	if len(h.sent) != 0 || len(h.uploads) != 0 {
		t.Fatalf("sent %d, uploaded %d", len(h.sent), len(h.uploads))
	}
}

// Real smoke test: when ffmpeg is installed, convert an MKV with an
// incompatible video codec and audio track to H.264/AAC MP4.
func TestTranscodeRealVideoSmoke(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if ffmpegBin == "" || ffprobeBin == "" {
		t.Skip("ffmpeg/ffprobe not resolved")
	}
	in := ffmpegSample(t, "in.mkv",
		"-f", "lavfi", "-i", "testsrc=duration=1:size=64x48:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=1",
		"-c:v", "mpeg4", "-c:a", "pcm_s16le", "-shortest")
	mp4, err := convertVideoBytesToMP4(in, 0)
	if err != nil {
		t.Fatalf("convertVideoBytesToMP4: %v", err)
	}
	if len(mp4) < 12 || string(mp4[4:8]) != "ftyp" {
		t.Fatalf("output is not MP4: %q", mp4[:min(12, len(mp4))])
	}
	path := filepath.Join(t.TempDir(), "out.mp4")
	if err := os.WriteFile(path, mp4, 0o644); err != nil {
		t.Fatal(err)
	}
	codecs, ok := probeVideoCodecsFile(path)
	if !ok || !codecs.compatible() {
		t.Fatalf("converted codecs = %+v, ok=%v", codecs, ok)
	}
}
