package send_service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/store"
	"github.com/polymorfa/hypermeow/types"
	"google.golang.org/protobuf/proto"

	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

func TestExpiredContextDoesNotSend(t *testing.T) {
	h := newSendHarness(t)
	var sent atomic.Int32
	h.deliver = func(context.Context, *whatsmeow.Client, types.JID, *waE2E.Message, whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
		sent.Add(1)
		return whatsmeow.SendResponse{}, nil
	}
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	_, err := h.sendMessageContext(ctx, h.instance, &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("late")},
	}, "ExtendedTextMessage", &SendDataStruct{Number: testNumber, FormatJid: raw()})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context deadline exceeded", err)
	}
	if sent.Load() != 0 {
		t.Fatalf("deliver calls = %d, want 0", sent.Load())
	}
}

// A cancelled/timed-out send must not be retried: the stanza may already have
// been delivered even though the acknowledgement never arrived.
func TestSendTimeoutDoesNotRetryOrDuplicate(t *testing.T) {
	h := newSendHarness(t)
	h.config.SendTimeout = 60 * time.Millisecond
	h.config.SendReconnectWait = time.Second
	var attempts atomic.Int32
	var sawDeadline atomic.Bool
	h.deliver = func(ctx context.Context, _ *whatsmeow.Client, _ types.JID, _ *waE2E.Message, _ whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
		attempts.Add(1)
		if _, ok := ctx.Deadline(); ok {
			sawDeadline.Store(true)
		}
		<-ctx.Done()
		return whatsmeow.SendResponse{}, ctx.Err()
	}

	start := time.Now()
	_, err := h.sendTextWithRetry(&TextStruct{Number: testNumber, Text: "x", FormatJid: raw()}, h.instance, 3)
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
	if attempts.Load() != 1 {
		t.Fatalf("deliver attempts = %d, want 1 (no blind retry after timeout)", attempts.Load())
	}
	if !sawDeadline.Load() {
		t.Fatal("delivery context did not reach deliver with a deadline")
	}
	if elapsed > time.Second {
		t.Fatalf("timed-out send took %v, want bounded by timeout", elapsed)
	}
}

func TestEngineSendTimeoutIsNotRetried(t *testing.T) {
	h := newSendHarness(t)
	h.config.SendTimeout = time.Second
	var attempts atomic.Int32
	h.deliver = func(context.Context, *whatsmeow.Client, types.JID, *waE2E.Message, whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
		attempts.Add(1)
		return whatsmeow.SendResponse{}, whatsmeow.ErrMessageTimedOut
	}
	_, err := h.SendText(&TextStruct{Number: testNumber, Text: "x", FormatJid: raw()}, h.instance)
	if !errors.Is(err, whatsmeow.ErrMessageTimedOut) {
		t.Fatalf("err = %v, want ErrMessageTimedOut", err)
	}
	if attempts.Load() != 1 {
		t.Fatalf("deliver attempts = %d, want 1 (ack timeout is uncertain, never retried)", attempts.Load())
	}
}

// A safe pre-send socket failure may be retried; only then, and after the
// reconnect window rather than blind sleeps.
func TestSafeSocketFailureIsRetried(t *testing.T) {
	h := newSendHarness(t)
	h.config.SendTimeout = time.Second
	h.config.SendReconnectWait = time.Second
	var attempts atomic.Int32
	h.deliver = func(context.Context, *whatsmeow.Client, types.JID, *waE2E.Message, whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
		if attempts.Add(1) == 1 {
			return whatsmeow.SendResponse{}, whatsmeow.ErrNotConnected
		}
		return whatsmeow.SendResponse{ServerID: 7}, nil
	}
	if _, err := h.SendText(&TextStruct{Number: testNumber, Text: "x", FormatJid: raw()}, h.instance); err != nil {
		t.Fatalf("SendText: %v", err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("deliver attempts = %d, want 2", attempts.Load())
	}
}

// The reconnect wait is bounded by the send deadline: a shorter send timeout
// wins and nothing is delivered while the client is still disconnected.
func TestReconnectWaitRespectsSendDeadline(t *testing.T) {
	h := newSendHarness(t)
	h.config.SendTimeout = 80 * time.Millisecond
	h.config.SendReconnectWait = 5 * time.Second
	h.isConnected = func(*whatsmeow.Client) bool { return false }
	var sent atomic.Int32
	h.deliver = func(context.Context, *whatsmeow.Client, types.JID, *waE2E.Message, whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
		sent.Add(1)
		return whatsmeow.SendResponse{}, nil
	}
	start := time.Now()
	_, err := h.sendTextWithRetry(&TextStruct{Number: testNumber, Text: "x", FormatJid: raw()}, h.instance, 3)
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
	if sent.Load() != 0 {
		t.Fatalf("deliver calls = %d, want 0", sent.Load())
	}
	if elapsed > time.Second {
		t.Fatalf("wait took %v, want bounded by 80ms send timeout", elapsed)
	}
}

// With a longer send timeout, the shared reconnect window itself bounds the
// wait and returns a retry-safe disconnected error instead of hanging.
func TestReconnectWaitWindowReturnsDisconnected(t *testing.T) {
	h := newSendHarness(t)
	h.config.SendTimeout = 2 * time.Second
	h.config.SendReconnectWait = 80 * time.Millisecond
	h.isConnected = func(*whatsmeow.Client) bool { return false }
	var sent atomic.Int32
	h.deliver = func(context.Context, *whatsmeow.Client, types.JID, *waE2E.Message, whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
		sent.Add(1)
		return whatsmeow.SendResponse{}, nil
	}
	start := time.Now()
	_, err := h.ensureSendClient(testInstanceID)
	elapsed := time.Since(start)
	if err == nil || !errors.Is(err, whatsmeow_service.ErrClientDisconnected) {
		t.Fatalf("err = %v, want client disconnected", err)
	}
	if sent.Load() != 0 {
		t.Fatalf("deliver calls = %d, want 0", sent.Load())
	}
	if elapsed < 50*time.Millisecond || elapsed > time.Second {
		t.Fatalf("wait took %v, want about 80ms", elapsed)
	}
}

// While a send is waiting for a reconnect, the replacement client published by
// the reconnect path must be picked up and used for delivery.
func TestReconnectWaitRefreshesClientPointer(t *testing.T) {
	h := newSendHarness(t)
	h.config.SendTimeout = 2 * time.Second
	h.config.SendReconnectWait = 2 * time.Second
	own := types.NewJID("5511999990000", types.DefaultUserServer)
	newClient := whatsmeow.NewClient(&store.Device{ID: &own}, nil)
	h.isConnected = func(c *whatsmeow.Client) bool { return c == newClient }
	var deliveredWith atomic.Pointer[whatsmeow.Client]
	h.deliver = func(_ context.Context, client *whatsmeow.Client, _ types.JID, _ *waE2E.Message, _ whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
		deliveredWith.Store(client)
		return whatsmeow.SendResponse{ServerID: 7}, nil
	}
	go func() {
		time.Sleep(150 * time.Millisecond)
		h.clientPointer.Set(testInstanceID, newClient)
	}()

	if _, err := h.SendText(&TextStruct{Number: testNumber, Text: "x", FormatJid: raw()}, h.instance); err != nil {
		t.Fatalf("SendText after reconnect: %v", err)
	}
	if got := deliveredWith.Load(); got != newClient {
		t.Fatalf("delivered with stale client %p, want replacement %p", got, newClient)
	}
}

// A send queued behind another delivery must notice its own deadline and never
// enter the engine after cancellation (the hypermeow messageSendLock hazard).
func TestExpiredWhileWaitingForSendGateDoesNotDeliver(t *testing.T) {
	h := newSendHarness(t)
	h.config.SendTimeout = 5 * time.Second
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	h.deliver = func(_ context.Context, _ *whatsmeow.Client, _ types.JID, _ *waE2E.Message, extra whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
		}
		return whatsmeow.SendResponse{ServerID: 7}, nil
	}

	client := h.clientPointer.Get(testInstanceID)
	firstDone := make(chan error, 1)
	go func() {
		_, err := h.deliverWithContext(context.Background(), testInstanceID, client, testRecipient, &waE2E.Message{}, whatsmeow.SendRequestExtra{ID: "first"})
		firstDone <- err
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first delivery did not enter engine")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := h.deliverWithContext(ctx, testInstanceID, client, testRecipient, &waE2E.Message{}, whatsmeow.SendRequestExtra{ID: "second"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second delivery err = %v, want deadline exceeded", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("deliver calls = %d, want 1 (second cancelled before engine)", calls.Load())
	}
	close(release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first delivery: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first delivery did not finish")
	}
}
