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
