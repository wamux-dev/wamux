package recording

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestRecorderMixesAudioAndWritesWAVVideo(t *testing.T) {
	dir := t.TempDir()
	rec, err := New(dir, "inst-1", "call-1")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	in := make([]byte, 4) // two samples: 1000, -1000
	putI16 := func(b []byte, v int16) { binary.LittleEndian.PutUint16(b, uint16(v)) }
	putI16(in[0:2], 1000)
	putI16(in[2:4], -1000)
	out := make([]byte, 4) // two samples: 500, 30000 (second clips when summed)
	putI16(out[0:2], 500)
	putI16(out[2:4], 30000)

	if err := rec.WriteInbound(in); err != nil {
		t.Fatal(err)
	}
	if err := rec.WriteOutbound(out); err != nil {
		t.Fatal(err)
	}
	if err := rec.WriteVideo([]byte{0, 0, 0, 1, 0x65}); err != nil {
		t.Fatal(err)
	}

	info, err := rec.Close()
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	if info.AudioBytes != 4 || info.VideoBytes != 5 {
		t.Fatalf("bytes: audio=%d video=%d", info.AudioBytes, info.VideoBytes)
	}
	if info.VideoFile == "" || info.AudioFile == "" || filepath.IsAbs(info.AudioFile) {
		t.Fatalf("unexpected file names: %+v", info)
	}

	wav, err := os.ReadFile(filepath.Join(dir, "inst-1", info.AudioFile))
	if err != nil {
		t.Fatalf("read wav: %v", err)
	}
	if string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" || string(wav[36:40]) != "data" {
		t.Fatalf("bad WAV header: %q", wav[:44])
	}
	if got := binary.LittleEndian.Uint32(wav[40:44]); got != 4 {
		t.Fatalf("data chunk size = %d, want 4", got)
	}
	s1 := int16(binary.LittleEndian.Uint16(wav[44:46]))
	s2 := int16(binary.LittleEndian.Uint16(wav[46:48]))
	if s1 != 1500 || s2 != 29000 {
		t.Fatalf("mixed samples = %d, %d; want 1500, 29000", s1, s2)
	}

	video, err := os.ReadFile(filepath.Join(dir, "inst-1", info.VideoFile))
	if err != nil {
		t.Fatalf("read video: %v", err)
	}
	if len(video) != 5 || video[4] != 0x65 {
		t.Fatalf("video = %v", video)
	}

	// Closing again is idempotent.
	if _, err := rec.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestRecorderRemovesEmptyVideoAndRejectsUnsafeIDs(t *testing.T) {
	dir := t.TempDir()
	rec, err := New(dir, "inst-1", "call-2")
	if err != nil {
		t.Fatal(err)
	}
	info, err := rec.Close()
	if err != nil {
		t.Fatal(err)
	}
	if info.VideoFile != "" {
		t.Fatalf("empty video should be removed, got %q", info.VideoFile)
	}
	if _, err := os.Stat(filepath.Join(dir, "inst-1", info.AudioFile)); err != nil {
		t.Fatalf("audio file missing: %v", err)
	}

	for _, tc := range [][2]string{
		{"../escape", "call"},
		{"inst", "../call"},
		{"", "call"},
		{"inst", "a/b"},
	} {
		if _, err := New(dir, tc[0], tc[1]); err == nil {
			t.Fatalf("New(%q, %q) succeeded, want error", tc[0], tc[1])
		}
	}
	if _, err := New("", "inst", "call"); err == nil {
		t.Fatal("empty dir should be rejected")
	}
}
