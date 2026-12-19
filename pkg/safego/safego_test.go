package safego

import (
	"strings"
	"sync"
	"testing"
)

func TestRunRecoversPanic(t *testing.T) {
	ran := false
	Run("test-run", func() {
		ran = true
		panic("boom")
	})
	if !ran {
		t.Fatal("function did not run")
	}
}

func TestGoRecoversPanicAndAllowsLaterWork(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(2)
	Go("test-go-panic", func() {
		defer wg.Done()
		panic("boom")
	})
	Go("test-go-ok", func() {
		defer wg.Done()
	})
	wg.Wait()
}

func TestRunErrConvertsPanicToError(t *testing.T) {
	err := RunErr("test-err", func() error {
		panic("boom")
	})
	if err == nil || !strings.Contains(err.Error(), "test-err") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("RunErr = %v, want component and panic message", err)
	}
	if err := RunErr("test-ok", func() error { return nil }); err != nil {
		t.Fatalf("RunErr no panic = %v, want nil", err)
	}
}
