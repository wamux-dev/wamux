package cloud

import (
	"context"
	"testing"
	"time"

	"github.com/wamux-dev/wamux/pkg/config"
)

func TestRunMediaWorkerSkipsWhenCloudAPIDisabled(t *testing.T) {
	svc := &Service{cfg: &config.Config{CloudAPIEnabled: false}}
	done := make(chan struct{})
	go func() {
		svc.RunMediaWorker(context.Background())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunMediaWorker kept running with Cloud API disabled")
	}
}
