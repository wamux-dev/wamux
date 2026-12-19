package webhook_producer

import (
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// BenchmarkSQLiteBacklogEnqueueSerial measures one durable enqueue (commit
// acknowledged before return) for a typical 1.4 KiB event.
func BenchmarkSQLiteBacklogEnqueueSerial(b *testing.B) {
	store, err := OpenSQLiteBacklog(filepath.Join(b.TempDir(), "backlog.db"), testBacklogKey(), 0, 0)
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	payload := make([]byte, 1400)
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	now := time.Now().UnixMilli()
	for i := 0; i < b.N; i++ {
		if _, err := store.Enqueue(backlogRow{
			Endpoint: "https://hook.example", EventID: fmt.Sprintf("evt-%d", i), UserID: "inst",
			Payload: payload, EnqueuedAt: now,
		}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSQLiteBacklogEnqueueParallel measures concurrent producers sharing
// group-committed transactions (the steady-state path).
func BenchmarkSQLiteBacklogEnqueueParallel(b *testing.B) {
	store, err := OpenSQLiteBacklog(filepath.Join(b.TempDir(), "backlog.db"), testBacklogKey(), 0, 0)
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	payload := make([]byte, 1400)
	var seq atomic.Int64
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		now := time.Now().UnixMilli()
		for pb.Next() {
			i := seq.Add(1)
			if _, err := store.Enqueue(backlogRow{
				Endpoint: "https://hook.example", EventID: fmt.Sprintf("evt-%d", i), UserID: "inst",
				Payload: payload, EnqueuedAt: now,
			}); err != nil {
				b.Fatal(err)
			}
		}
	})
}
