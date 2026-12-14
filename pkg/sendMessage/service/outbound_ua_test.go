package send_service

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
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
	if albumFile, err := fetchAlbumMediaToFile(srv.URL, 1<<20); err != nil {
		t.Fatalf("fetchAlbumMediaToFile: %v", err)
	} else {
		albumFile.Close()
		os.Remove(albumFile.Name())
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

func TestFetchStickerDataBase64AndDataURI(t *testing.T) {
	t.Parallel()
	raw := []byte("RIFF....WEBPVP8 ")
	b64 := base64.StdEncoding.EncodeToString(raw)
	got, err := fetchStickerData(context.Background(), b64)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("raw base64: got %q err %v", got, err)
	}
	got, err = fetchStickerData(context.Background(), "data:image/webp;base64,"+b64)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("data URI: got %q err %v", got, err)
	}
	if _, err := fetchStickerData(context.Background(), "not a url nor base64!!"); err == nil {
		t.Fatal("garbage sticker input must fail")
	}
}
