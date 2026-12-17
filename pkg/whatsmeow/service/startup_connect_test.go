package whatsmeow_service

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/polymorfa/hypermeow"
	"github.com/wamux-dev/wamux/pkg/channel"
	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	"github.com/wamux-dev/wamux/pkg/safemap"
)

func startupInstances(n int) []*instance_model.Instance {
	out := make([]*instance_model.Instance, n)
	for i := range out {
		out[i] = &instance_model.Instance{Id: fmt.Sprintf("startup-%d", i+1)}
	}
	return out
}

// The concurrency limit must bound actual connection attempts: a worker only
// takes another instance after the previous start signalled that its initial
// connection attempt finished.
func TestStartupConcurrencyCapsInFlightConnections(t *testing.T) {
	const (
		limit = 2
		total = 5
	)
	var mu sync.Mutex
	active, maxActive := 0, 0
	releases := map[string]func(){}
	started := make(chan string, total)

	runner := startupConnectRunner{
		concurrency: limit,
		start: func(id string, ready func()) error {
			mu.Lock()
			active++
			if active > maxActive {
				maxActive = active
			}
			releases[id] = func() {
				mu.Lock()
				active--
				mu.Unlock()
				ready()
			}
			mu.Unlock()
			started <- id
			return nil
		},
		sleep:     func(time.Duration) {},
		randFloat: func() float64 { return 0 },
	}
	done := make(chan struct{})
	go func() {
		runner.run(startupInstances(total))
		close(done)
	}()

	release := func(id string) {
		t.Helper()
		mu.Lock()
		fn := releases[id]
		mu.Unlock()
		if fn == nil {
			t.Fatalf("no release for %s", id)
		}
		fn()
	}
	next := func() string {
		t.Helper()
		select {
		case id := <-started:
			return id
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for a startup attempt")
			return ""
		}
	}

	first := next()
	second := next()
	// Both slots are in flight; no third connection may start yet.
	select {
	case id := <-started:
		t.Fatalf("started %s while %d slots were in use", id, limit)
	case <-time.After(60 * time.Millisecond):
	}

	release(first)
	third := next()
	release(second)
	release(third)
	remaining := 2
	for remaining > 0 {
		release(next())
		remaining--
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("startup runner did not finish")
	}

	mu.Lock()
	defer mu.Unlock()
	if maxActive != limit {
		t.Fatalf("max active connections = %d, want %d", maxActive, limit)
	}
	if active != 0 {
		t.Fatalf("active connections after run = %d, want 0", active)
	}
}

func TestStartupJitterDelaysStart(t *testing.T) {
	const total = 3
	var mu sync.Mutex
	var events []string
	var sleeps []time.Duration

	runner := startupConnectRunner{
		concurrency: 1,
		jitter:      400 * time.Millisecond,
		start: func(id string, ready func()) error {
			mu.Lock()
			events = append(events, "start:"+id)
			mu.Unlock()
			ready()
			return nil
		},
		sleep: func(d time.Duration) {
			mu.Lock()
			events = append(events, "sleep")
			sleeps = append(sleeps, d)
			mu.Unlock()
		},
		randFloat: func() float64 { return 0.25 },
	}
	runner.run(startupInstances(total))

	mu.Lock()
	defer mu.Unlock()
	if len(sleeps) != total {
		t.Fatalf("slept %d times, want %d", len(sleeps), total)
	}
	for _, d := range sleeps {
		if d != 100*time.Millisecond {
			t.Fatalf("jitter delay = %v, want 100ms", d)
		}
	}
	if len(events) != 2*total {
		t.Fatalf("events = %v, want %d sleep/start pairs", events, total)
	}
	for i := 0; i < total; i++ {
		if events[2*i] != "sleep" || events[2*i+1] == "sleep" {
			t.Fatalf("pair %d = %v, want sleep then start", i, events[2*i:2*i+2])
		}
	}
}

// Ownership/connection work must happen only after the jitter wait completes,
// not while an instance is sleeping before connecting.
func TestStartupJitterWaitsBeforeStartingConnection(t *testing.T) {
	sleepStarted := make(chan struct{})
	releaseSleep := make(chan struct{})
	var started atomic.Int32
	var once sync.Once
	runner := startupConnectRunner{
		concurrency: 1,
		jitter:      50 * time.Millisecond,
		start: func(id string, ready func()) error {
			started.Add(1)
			ready()
			return nil
		},
		sleep: func(time.Duration) {
			once.Do(func() { close(sleepStarted) })
			<-releaseSleep
		},
		randFloat: func() float64 { return 1 },
	}
	done := make(chan struct{})
	go func() {
		runner.run(startupInstances(1))
		close(done)
	}()
	select {
	case <-sleepStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("jitter sleep did not start")
	}
	if started.Load() != 0 {
		t.Fatal("start ran while the instance was still waiting on jitter")
	}
	close(releaseSleep)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not finish")
	}
	if started.Load() != 1 {
		t.Fatalf("start calls = %d, want 1", started.Load())
	}
}

// Defaults (both env values 0) preserve the historical synchronous launch loop.
func TestStartupDefaultsKeepCurrentBehavior(t *testing.T) {
	var started atomic.Int32
	var slept atomic.Int32
	runner := startupConnectRunner{
		concurrency: 0,
		jitter:      0,
		start: func(id string, ready func()) error {
			started.Add(1)
			return nil
		},
		sleep:     func(time.Duration) { slept.Add(1) },
		randFloat: func() float64 { return 0.5 },
	}
	runner.run(startupInstances(4))
	if started.Load() != 4 {
		t.Fatalf("start calls = %d, want 4", started.Load())
	}
	if slept.Load() != 0 {
		t.Fatalf("slept %d times with jitter disabled", slept.Load())
	}
}

// A synchronous start error must still release the worker slot (via ready) and
// surface the error instead of deadlocking the pool.
func TestStartupStartErrorDoesNotStallPool(t *testing.T) {
	var started atomic.Int32
	var logged atomic.Int32
	runner := startupConnectRunner{
		concurrency: 1,
		start: func(id string, ready func()) error {
			if started.Add(1) == 1 {
				return fmt.Errorf("boom")
			}
			ready()
			return nil
		},
		sleep:     func(time.Duration) {},
		randFloat: func() float64 { return 0 },
		logError:  func(string, error) { logged.Add(1) },
	}
	done := make(chan struct{})
	go func() {
		runner.run(startupInstances(2))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runner stalled after a start error")
	}
	if started.Load() != 2 || logged.Load() != 1 {
		t.Fatalf("started=%d logged=%d, want 2/1", started.Load(), logged.Load())
	}
}

// Startup completion signalling is idempotent and fires on early return too, so
// a concurrency slot cannot leak when StartClient aborts before connecting.
func TestStartClientSignalsStartupReadyOnce(t *testing.T) {
	logs := logger_wrapper.NewLoggerManager(&config.Config{LogDirectory: t.TempDir()})
	t.Cleanup(func() { _ = logs.GetLogger(testInstanceID).Close() })
	svc := whatsmeowService{
		config:        &config.Config{},
		loggerWrapper: logs,
		clientPointer: safemap.New[*whatsmeow.Client](),
	}
	var calls atomic.Int32
	cd := &ClientData{
		Instance:     &instance_model.Instance{Id: testInstanceID, Integration: string(channel.KindCloud)},
		startupReady: func() { calls.Add(1) },
	}
	svc.StartClient(cd)
	if calls.Load() != 1 {
		t.Fatalf("startupReady calls = %d, want 1", calls.Load())
	}
}
