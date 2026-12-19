// Package safego isolates panics in background work.
//
// Go terminates the whole process when a goroutine panics and nothing in that
// goroutine recovers it. gin.Recovery only protects the HTTP handler goroutine,
// so a panic in a worker pool, a background job or a fire-and-forget goroutine
// takes every instance down. These helpers log the panic with its stack and
// keep the rest of the process running.
package safego

import (
	"fmt"
	"runtime/debug"

	applog "github.com/wamux-dev/wamux/pkg/applog"
)

func logPanic(component string, recovered any) {
	applog.Logger.LogError("[PANIC] %s recovered: %v\n%s", component, recovered, debug.Stack())
}

// Recover is intended for defer: defer safego.Recover("component").
func Recover(component string) {
	if r := recover(); r != nil {
		logPanic(component, r)
	}
}

// Run executes fn in the current goroutine, recovering and logging any panic.
func Run(component string, fn func()) {
	defer Recover(component)
	fn()
}

// Go starts fn in a new goroutine that recovers and logs panics instead of
// crashing the process.
func Go(component string, fn func()) {
	go Run(component, fn)
}

// RunErr executes fn and converts a panic into an error (also logged with its
// stack), for callers that have their own error/retry handling such as the
// durable background-job runner.
func RunErr(component string, fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			logPanic(component, r)
			err = fmt.Errorf("%s panicked: %v", component, r)
		}
	}()
	return fn()
}
