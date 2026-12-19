package websocket_producer

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/wamux-dev/wamux/pkg/config"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
)

// BenchmarkProduceToSubscriber measures one event end to end: Produce ->
// subscriber queue -> writePump -> socket -> client read. The subscriber is a
// coder/websocket client in both directions of any server-library swap, so
// the same benchmark compiles and runs before and after.
func BenchmarkProduceToSubscriber(b *testing.B) {
	lm := logger_wrapper.NewLoggerManager(&config.Config{LogDirectory: b.TempDir()})
	p := NewWebsocketProducer(lm)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ServeWs(w, r, "", p)
	}))
	defer srv.Close()

	conn, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(-1) // coder defaults to 32768; frames can carry base64 media
	b.Cleanup(func() { _ = lm.GetLogger("inst").Close() })

	// Wait until the subscriber is registered before timing.
	deadline := time.Now().Add(5 * time.Second)
	for subscriberCount(p) != 1 {
		if time.Now().After(deadline) {
			b.Fatal("subscriber never registered")
		}
		time.Sleep(time.Millisecond)
	}

	for _, size := range []int{4 << 10, 64 << 10} {
		b.Run(fmt.Sprintf("%dKiB", size>>10), func(b *testing.B) {
			payload := bytes.Repeat([]byte("x"), size)
			b.SetBytes(int64(size))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := p.Produce("q", payload, "inst", ""); err != nil {
					b.Fatal(err)
				}
				rctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				_, _, err := conn.Read(rctx)
				cancel()
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
