package media

import (
	"context"
	"testing"
	"time"
)

func TestSemaphoreLimitsConcurrency(t *testing.T) {
	s := NewSemaphore(2)
	ctx := context.Background()

	r1, err := s.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := s.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}

	ctx2, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := s.Acquire(ctx2); err == nil {
		t.Fatal("third acquire should time out while both slots are held")
	}

	r1()
	r3, err := s.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	r3()
	r2()
}

func TestSemaphoreReleaseIsIdempotent(t *testing.T) {
	s := NewSemaphore(1)
	release, err := s.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release()
	release() // second call must not deadlock or panic
}

func TestSemaphoreNilIsNoOp(t *testing.T) {
	var s *Semaphore
	release, err := s.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestSemaphoreNonPositiveLimitIsOne(t *testing.T) {
	s := NewSemaphore(0)
	release, err := s.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.Acquire(ctx); err == nil {
		t.Fatal("limit 0 should behave as limit 1")
	}
}

func TestConfigureConcurrencyBoundsGlobalGate(t *testing.T) {
	ConfigureConcurrency(2)
	t.Cleanup(func() { ConfigureConcurrency(DefaultMediaConcurrency) })

	ctx := context.Background()
	r1, err := AcquireMedia(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := AcquireMedia(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer r1()
	defer r2()

	waitCtx, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	if _, err := AcquireMedia(waitCtx); err == nil {
		t.Fatal("third AcquireMedia should block while the configured limit of 2 is held")
	}
}
