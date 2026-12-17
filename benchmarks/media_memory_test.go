package benchmarks

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	localmedia "github.com/wamux-dev/wamux/pkg/media"
	send_service "github.com/wamux-dev/wamux/pkg/sendMessage/service"
)

// Media memory benchmarks.
//
// Goal (Wave 1 of the memory plan): turn "file-backed media" into a measured
// number. The WuzAPI target is ~70 KB of heap allocated per operation, flat
// across 1/25/100 MiB. Each benchmark reports Go's allocation bytes per op
// (-benchmem B/op) and the validation test logs the 1/25/100 MiB ratio.
//
// The measured paths, and how they map to production code:
//   - media-spool-stream: localmedia.CreateTemp + io.Copy from a streaming
//     source, the shape of DownloadToFile/downloadToSpool/readOrSpool once
//     they write to disk. Expected: flat (~tens of KB).
//   - media-send-base64: the real sendService.SendMediaBase64 entry point
//     (decode streams into a spool; <= MaxInMemoryMediaBytes it then reads the
//     file back into memory, > that it streams). The call stops at the client
//     gate (no WhatsApp session in a benchmark), after the memory work.
//   - media-webhook-base64-stream: localmedia.SpoolBase64JSON writing the JSON
//     event to a temp spool file with base64 streamed from a source file. This
//     is the webhook media path above the small-event threshold: memory stays
//     flat (no encoded string or JSON body in RAM).
//   - media-download-stream: io.Copy from a spool/stored file, the shape of
//     /message/downloadmedia streaming via http.ServeContent above 1 MiB.
//     Expected: flat (~tens of KB). Below 1 MiB the response is still an inline
//     data URL (bounded read-back).
//
// Sizes are 1/25/100 MiB. Run one pass with:
//
//	go test ./benchmarks/ -run '^$' -bench 'Media' -benchtime=1x -benchmem
//
// The validation test (TestMediaMemoryScaling) runs each case once and logs
// the PASS/FAIL against the flatness criterion; it does not fail the suite for
// the known-linear baselines.

var mediaMemorySizes = []int64{1 << 20, 25 << 20, 100 << 20}

func sizeLabel(size int64) string { return fmt.Sprintf("%dMiB", size>>20) }

// zeroReader streams zero bytes without allocating.
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// measureAlloc returns the total bytes allocated during run (TotalAlloc delta,
// which includes transient allocations — the same quantity as -benchmem B/op)
// and the live-heap delta (HeapAlloc after run minus before, without a final
// GC). totalAlloc is the primary per-operation heap number.
func measureAlloc(run func()) (totalAlloc uint64, heapDelta int64) {
	runtime.GC()
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	run()

	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc, int64(after.HeapAlloc) - int64(before.HeapAlloc)
}

func spoolStreamOnce(size int64) error {
	f, err := localmedia.CreateTemp()
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := io.Copy(f, io.LimitReader(zeroReader{}, size)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// BenchmarkMediaSpoolStream measures the streaming-to-disk primitive shared by
// inbound downloads, outbound URL sends and the local store.
func BenchmarkMediaSpoolStream(b *testing.B) {
	for _, size := range mediaMemorySizes {
		b.Run(sizeLabel(size), func(b *testing.B) {
			if err := localmedia.SetTempDir(b.TempDir()); err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { _ = localmedia.SetTempDir("") })

			b.SetBytes(size)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := spoolStreamOnce(size); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkMediaSendBase64 measures the real SendMediaBase64 entry point. The
// base64 input string is prepared with the timer stopped: in production it is
// the already-decoded JSON body held by the HTTP handler, not allocated by the
// service.
func BenchmarkMediaSendBase64(b *testing.B) {
	svc, cleanup := newBenchSendService(b)
	b.Cleanup(cleanup)

	media := &send_service.MediaStruct{Type: "document", Number: "5511999999999"}
	inst := &instance_model.Instance{Id: "bench-instance"}

	for _, size := range mediaMemorySizes {
		b.Run(sizeLabel(size), func(b *testing.B) {
			encoded := base64.StdEncoding.EncodeToString(make([]byte, size))

			b.SetBytes(size)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				// Stops at the client gate (no WhatsApp session); the decode
				// to spool (and read-back <=64 MiB) already happened.
				_, _ = svc.SendMediaBase64(media, encoded, inst)
			}
			runtime.KeepAlive(encoded)
		})
	}
}

func newBenchSendService(b *testing.B) (send_service.SendService, func()) {
	b.Helper()
	cfg := &config.Config{
		MaxUploadBytes: 2 << 30,
		LogDirectory:   b.TempDir(),
		LogMaxSize:     1,
		LogMaxBackups:  1,
		LogMaxAge:      1,
	}
	lm := logger_wrapper.NewLoggerManager(cfg)
	svc := send_service.NewSendService(nil, nil, cfg, lm, nil, nil)
	return svc, func() { lm.RemoveLogger("bench-instance") }
}

// BenchmarkMediaWebhookBase64Stream measures the streaming webhook payload
// encode: a JSON template is spooled to disk with base64 streamed from a file
// source (no giant encoded string / JSON byte slice in memory).
func BenchmarkMediaWebhookBase64Stream(b *testing.B) {
	raw := []byte(`{"event":"Message","data":{"Message":{"base64":"` + localmedia.Base64Placeholder + `"}}}`)
	for _, size := range mediaMemorySizes {
		b.Run(sizeLabel(size), func(b *testing.B) {
			if err := localmedia.SetTempDir(b.TempDir()); err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { _ = localmedia.SetTempDir("") })
			src := filepath.Join(b.TempDir(), "source.bin")
			if err := createSizedFile(src, size); err != nil {
				b.Fatal(err)
			}

			b.SetBytes(size)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := spoolWebhookOnce(raw, src); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func spoolWebhookOnce(raw []byte, srcPath string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	path, _, err := localmedia.SpoolBase64JSON(raw, localmedia.Base64Placeholder, f)
	f.Close()
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// BenchmarkMediaDownloadStream measures streaming a spooled/stored file to the
// HTTP response (io.Copy), the /message/downloadmedia path above 1 MiB.
func BenchmarkMediaDownloadStream(b *testing.B) {
	for _, size := range mediaMemorySizes {
		b.Run(sizeLabel(size), func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "media.bin")
			if err := createSizedFile(path, size); err != nil {
				b.Fatal(err)
			}

			b.SetBytes(size)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := streamFileOnce(path); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func createSizedFile(path string, size int64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := f.Truncate(size); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func streamFileOnce(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, f)
	f.Close()
	return err
}

// TestMediaMemoryScaling runs each operation once at 1/25/100 MiB and logs the
// allocation ratio. A flat path passes when every size allocates <= 1.5x the
// 1 MiB cost and <= 1 MiB in absolute terms. Known-linear paths are reported
// as FAIL against the target (the Wave 3 baseline), without failing the suite.
func TestMediaMemoryScaling(t *testing.T) {
	if testing.Short() {
		t.Skip("processes media up to 100 MiB")
	}

	const targetAbsolute = 1 << 20 // 1 MiB generous ceiling; WuzAPI is ~70 KB
	const targetRatio = 1.5

	// setup prepares anything that already exists in production before the
	// operation (the request body, the spooled file, the base64 input) and
	// returns the function whose allocations are measured.
	type op struct {
		name  string
		setup func(t *testing.T, size int64) func()
	}
	ops := []op{
		{
			name: "spool-stream",
			setup: func(t *testing.T, size int64) func() {
				if err := localmedia.SetTempDir(t.TempDir()); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = localmedia.SetTempDir("") })
				return func() {
					if err := spoolStreamOnce(size); err != nil {
						t.Fatal(err)
					}
				}
			},
		},
		{
			name: "webhook-base64-stream",
			setup: func(t *testing.T, size int64) func() {
				if err := localmedia.SetTempDir(t.TempDir()); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = localmedia.SetTempDir("") })
				src := filepath.Join(t.TempDir(), "source.bin")
				if err := createSizedFile(src, size); err != nil {
					t.Fatal(err)
				}
				raw := []byte(`{"event":"Message","data":{"Message":{"base64":"` + localmedia.Base64Placeholder + `"}}}`)
				return func() {
					if err := spoolWebhookOnce(raw, src); err != nil {
						t.Fatal(err)
					}
				}
			},
		},
		{
			name: "downloadmedia-stream",
			setup: func(t *testing.T, size int64) func() {
				path := filepath.Join(t.TempDir(), "media.bin")
				if err := createSizedFile(path, size); err != nil {
					t.Fatal(err)
				}
				return func() {
					if err := streamFileOnce(path); err != nil {
						t.Fatal(err)
					}
				}
			},
		},
		{
			name: "send-media-base64",
			setup: func(t *testing.T, size int64) func() {
				cfg := &config.Config{
					MaxUploadBytes: 2 << 30,
					LogDirectory:   t.TempDir(),
					LogMaxSize:     1,
					LogMaxBackups:  1,
					LogMaxAge:      1,
				}
				lm := logger_wrapper.NewLoggerManager(cfg)
				t.Cleanup(func() { lm.RemoveLogger("bench-instance") })
				svc := send_service.NewSendService(nil, nil, cfg, lm, nil, nil)
				encoded := base64.StdEncoding.EncodeToString(make([]byte, size))
				media := &send_service.MediaStruct{Type: "document", Number: "5511999999999"}
				inst := &instance_model.Instance{Id: "bench-instance"}
				return func() {
					_, _ = svc.SendMediaBase64(media, encoded, inst)
					runtime.KeepAlive(encoded)
				}
			},
		},
	}

	for _, o := range ops {
		allocs := make([]uint64, len(mediaMemorySizes))
		for i, size := range mediaMemorySizes {
			run := o.setup(t, size)
			allocs[i], _ = measureAlloc(run)
		}
		ratio := float64(allocs[len(allocs)-1]) / float64(allocs[0])
		verdict := "PASS"
		if ratio > targetRatio {
			verdict = "FAIL (target: flat <=1.5x and <=1 MiB/op)"
		}
		for _, a := range allocs {
			if a > targetAbsolute {
				verdict = "FAIL (target: flat <=1.5x and <=1 MiB/op)"
			}
		}
		t.Logf("%-26s 1MiB=%6.1f MiB 25MiB=%6.1f MiB 100MiB=%6.1f MiB  ratio(100/1)=%5.1fx  %s",
			o.name,
			float64(allocs[0])/(1<<20),
			float64(allocs[1])/(1<<20),
			float64(allocs[2])/(1<<20),
			ratio,
			verdict,
		)
	}
}
