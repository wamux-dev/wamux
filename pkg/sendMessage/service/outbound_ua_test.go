package send_service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Some hosts (Wikimedia among them) answer Go's default user agent with 403,
// which broke media-by-URL sends. Every caller-supplied fetch must send the
// descriptive agent instead.
func TestOutboundFetchesSendUserAgent(t *testing.T) {
	var agents []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agents = append(agents, r.Header.Get("User-Agent"))
		_, _ = w.Write([]byte("payload"))
	}))
	defer srv.Close()

	if _, err := fetchRemoteMedia(srv.URL); err != nil {
		t.Fatalf("fetchRemoteMedia: %v", err)
	}
	if _, err := fetchStickerData(context.Background(), srv.URL); err != nil {
		t.Fatalf("fetchStickerData: %v", err)
	}
	// fetchLinkThumbnail swallows errors (a non-image body just yields no
	// thumbnail); the request must still have gone out with the agent.
	fetchLinkThumbnail(srv.URL)
	if _, err := fetchAlbumMedia(srv.URL); err != nil {
		t.Fatalf("fetchAlbumMedia: %v", err)
	}
	if _, err := productImageBytes(&ProductStruct{ImageURL: srv.URL}); err != nil {
		t.Fatalf("productImageBytes: %v", err)
	}
	if _, _, _, err := fetchLinkMetadata(srv.URL); err != nil {
		t.Fatalf("fetchLinkMetadata: %v", err)
	}

	if len(agents) != 6 {
		t.Fatalf("server saw %d requests, want 6", len(agents))
	}
	for i, ua := range agents {
		if ua != outboundUserAgent {
			t.Fatalf("request %d user agent = %q, want %q", i, ua, outboundUserAgent)
		}
	}
}
