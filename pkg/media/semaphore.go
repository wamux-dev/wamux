package media

import (
	"context"
	"sync"
)

// Semaphore bounds how many heavy media operations (downloads, uploads,
// conversions) run at once, so a burst of large attachments cannot crowd
// out everything else in the process. A nil Semaphore is a no-op: Acquire
// always succeeds immediately.
type Semaphore struct {
	ch chan struct{}
}

// NewSemaphore returns a Semaphore allowing limit concurrent holders.
// A non-positive limit is treated as 1.
func NewSemaphore(limit int) *Semaphore {
	if limit <= 0 {
		limit = 1
	}
	return &Semaphore{ch: make(chan struct{}, limit)}
}

// Acquire takes one slot, blocking until one frees up or ctx is done. The
// returned release func frees the slot and is safe to call more than once.
func (s *Semaphore) Acquire(ctx context.Context) (func(), error) {
	if s == nil {
		return func() {}, nil
	}
	select {
	case s.ch <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() { <-s.ch })
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// DefaultMediaConcurrency is the process-wide cap on heavy media operations
// (download/upload/conversion) when WAMUX_MEDIA_CONCURRENCY is not set. It
// matches the WuzAPI default of 2; operators can raise it explicitly.
const DefaultMediaConcurrency = 2

var (
	gateMu    sync.RWMutex
	mediaGate = NewSemaphore(DefaultMediaConcurrency)
)

// ConfigureConcurrency replaces the process-wide media gate. Non-positive
// limits fall back to DefaultMediaConcurrency. Called at boot from
// WAMUX_MEDIA_CONCURRENCY.
func ConfigureConcurrency(limit int) {
	if limit <= 0 {
		limit = DefaultMediaConcurrency
	}
	gateMu.Lock()
	mediaGate = NewSemaphore(limit)
	gateMu.Unlock()
}

// AcquireMedia takes one slot from the process-wide media gate shared by
// outbound sends, inbound WhatsApp downloads and Cloud media operations. It
// bounds bytes in flight regardless of the per-path worker pools (which remain
// dispatch pools, not the global cap).
func AcquireMedia(ctx context.Context) (func(), error) {
	gateMu.RLock()
	s := mediaGate
	gateMu.RUnlock()
	return s.Acquire(ctx)
}
