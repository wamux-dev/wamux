package send_service

import (
	"testing"

	"github.com/polymorfa/hypermeow/proto/waE2E"
)

func TestParseGifAttribution(t *testing.T) {
	cases := map[string]waE2E.VideoMessage_Attribution{
		"NONE":    waE2E.VideoMessage_NONE,
		"none":    waE2E.VideoMessage_NONE,
		"GIPHY":   waE2E.VideoMessage_GIPHY,
		"giphy":   waE2E.VideoMessage_GIPHY,
		"Tenor":   waE2E.VideoMessage_TENOR,
		"KLIPY":   waE2E.VideoMessage_KLIPY,
		" klipy ": waE2E.VideoMessage_KLIPY,
	}
	for in, want := range cases {
		got, err := parseGifAttribution(in)
		if err != nil {
			t.Fatalf("parseGifAttribution(%q): %v", in, err)
		}
		if got != want {
			t.Fatalf("parseGifAttribution(%q) = %v, want %v", in, got, want)
		}
	}
	if _, err := parseGifAttribution("imgur"); err == nil {
		t.Fatal("unknown attribution must be rejected, not silently dropped")
	}
	if _, err := parseGifAttribution(""); err == nil {
		t.Fatal("empty attribution must be rejected by the helper (callers skip empty)")
	}
}
