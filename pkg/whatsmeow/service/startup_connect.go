package whatsmeow_service

import (
	"sync"
	"time"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	"github.com/wamux-dev/wamux/pkg/safego"
)

// startupConnectRunner owns the boot-time connection fan-out. It lives in its
// own type so concurrency, jitter, clock and start can be faked deterministically
// in tests.
type startupConnectRunner struct {
	// concurrency <= 0 keeps the historical behavior: every paired instance is
	// started without a global cap on simultaneous connection attempts.
	concurrency int
	// jitter is the upper bound of a uniform random delay applied before an
	// instance starts connecting. Zero disables it.
	jitter    time.Duration
	start     func(instanceID string, ready func()) error
	sleep     func(time.Duration)
	randFloat func() float64
	logInfo   func(instanceID, message string)
	logError  func(instanceID string, err error)
}

// startupDelay returns the random 0..jitter wait for one instance.
func (r startupConnectRunner) startupDelay() time.Duration {
	if r.jitter <= 0 || r.randFloat == nil {
		return 0
	}
	f := r.randFloat()
	if f <= 0 {
		return 0
	}
	if f >= 1 {
		return r.jitter
	}
	return time.Duration(f * float64(r.jitter))
}

func (r startupConnectRunner) waitJitter() {
	if d := r.startupDelay(); d > 0 {
		if r.sleep != nil {
			r.sleep(d)
		} else {
			time.Sleep(d)
		}
	}
}

// startOne invokes start and, when wait is true, blocks until the initial
// connection attempt signals completion. ready is idempotent so both abort
// paths and StartClient can signal it safely.
func (r startupConnectRunner) startOne(instanceID string, wait bool) {
	var once sync.Once
	readyCh := make(chan struct{})
	ready := func() {
		once.Do(func() { close(readyCh) })
	}
	if r.logInfo != nil {
		r.logInfo(instanceID, "Starting client for user '"+instanceID+"'")
	}
	if err := r.start(instanceID, ready); err != nil {
		ready()
		if r.logError != nil {
			r.logError(instanceID, err)
		}
		return
	}
	if wait {
		<-readyCh
	}
}

// run starts all paired instances. With concurrency > 0 a bounded worker pool
// waits for each connection attempt to finish before picking the next job, so
// the cap applies to real connect work (ownership claim + dial/handshake), not
// merely to the loop that spawns goroutines. Jitter is always awaited before
// start, so no ownership lease or connection is held during the wait.
func (r startupConnectRunner) run(instances []*instance_model.Instance) {
	if len(instances) == 0 {
		return
	}

	if r.concurrency <= 0 {
		if r.jitter <= 0 {
			// Historical sequential launch: StartInstance itself returns
			// promptly and connects in its own goroutine.
			for _, instance := range instances {
				r.startOne(instance.Id, false)
			}
			return
		}
		// No concurrency cap, but spread the herd: each instance sleeps its
		// own jitter independently, then starts.
		for _, instance := range instances {
			id := instance.Id
			safego.Go("startup-connect-jitter", func() {
				r.waitJitter()
				r.startOne(id, false)
			})
		}
		return
	}

	workers := r.concurrency
	if workers > len(instances) {
		workers = len(instances)
	}
	jobs := make(chan string)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				id := id
				safego.Run("startup-connect-worker", func() {
					r.waitJitter()
					r.startOne(id, true)
				})
			}
		}()
	}
	for _, instance := range instances {
		jobs <- instance.Id
	}
	close(jobs)
	wg.Wait()
}
