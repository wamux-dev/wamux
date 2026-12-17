package send_service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"

	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

const (
	// Defaults mirror SEND_TIMEOUT_SECONDS / SEND_RECONNECT_WAIT_SECONDS and
	// apply when the service is built with a zero value config (tests).
	defaultSendTimeout       = 60 * time.Second
	defaultSendReconnectWait = 45 * time.Second
	sendReconnectPoll        = 100 * time.Millisecond
	sendRetryBackoff         = 200 * time.Millisecond
)

func (s *sendService) sendTimeout() time.Duration {
	if s != nil && s.config != nil && s.config.SendTimeout > 0 {
		return s.config.SendTimeout
	}
	return defaultSendTimeout
}

func (s *sendService) sendReconnectWait() time.Duration {
	if s != nil && s.config != nil && s.config.SendReconnectWait > 0 {
		return s.config.SendReconnectWait
	}
	return defaultSendReconnectWait
}

// newSendContext bounds one synchronous send operation.
func (s *sendService) newSendContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), s.sendTimeout())
}

// withSendDeadline ensures ctx has a deadline bounded by the configured send
// timeout. A caller-supplied shorter deadline is preserved.
func (s *sendService) withSendDeadline(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, s.sendTimeout())
}

func (s *sendService) connectedClient(client *whatsmeow.Client) bool {
	if client == nil {
		return false
	}
	if s != nil && s.isConnected != nil {
		return s.isConnected(client)
	}
	return client.IsConnected()
}

func (s *sendService) currentClient(instanceID string) *whatsmeow.Client {
	if s == nil || s.clientPointer == nil {
		return nil
	}
	return s.clientPointer.Get(instanceID)
}

// ensureSendClientContext returns a connected client for instanceID. When the
// instance has no runtime client it starts one; when an existing client is
// disconnected/reconnecting it polls until a connected client appears (which
// may be a replacement client published by the reconnect path), bounded by
// both ctx and the shared reconnect wait window.
func (s *sendService) ensureSendClientContext(ctx context.Context, instanceID string) (*whatsmeow.Client, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("client wait: %w", err)
	}
	initial := s.currentClient(instanceID)
	if s.connectedClient(initial) {
		return initial, nil
	}
	hadClient := initial != nil
	if initial == nil {
		if s.whatsmeowService == nil {
			return nil, whatsmeow_service.ErrNoActiveSession
		}
		if err := s.whatsmeowService.StartInstance(instanceID); err != nil {
			if s.loggerWrapper != nil {
				s.loggerWrapper.GetLogger(instanceID).LogError("[%s] Failed to start instance while sending: %v", instanceID, err)
			}
			return nil, fmt.Errorf("%w: %v", whatsmeow_service.ErrNoActiveSession, err)
		}
	}

	wait := s.sendReconnectWait()
	waitCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	ticker := time.NewTicker(sendReconnectPoll)
	defer ticker.Stop()

	for {
		// Always re-read the pointer: a reconnect replaces the client object,
		// and callers must use the fresh one.
		if client := s.currentClient(instanceID); s.connectedClient(client) {
			return client, nil
		}
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("waiting for client: %w", err)
		}
		if waitCtx.Err() != nil {
			if hadClient {
				return nil, fmt.Errorf("%w: reconnect wait of %s elapsed", whatsmeow_service.ErrClientDisconnected, wait)
			}
			return nil, fmt.Errorf("%w: connection wait of %s elapsed", whatsmeow_service.ErrNoActiveSession, wait)
		}
		select {
		case <-waitCtx.Done():
		case <-ticker.C:
		}
	}
}

// ensureSendClient is the context-free helper used by send entry points that
// do not thread a shared operation context. It still bounds the wait by the
// configured timeout.
func (s *sendService) ensureSendClient(instanceId string) (*whatsmeow.Client, error) {
	ctx, cancel := s.newSendContext()
	defer cancel()
	return s.ensureSendClientContext(ctx, instanceId)
}

// acquireSendGate serializes WaMux deliveries for one instance in front of
// hypermeow's per-client messageSendLock. hypermeow takes that mutex without
// checking ctx afterwards, so a caller cancelled while queued behind another
// send could still transmit; waiting here is context-aware and re-checking
// ctx.Err() after the gate prevents that in-WaMux race.
func (s *sendService) acquireSendGate(ctx context.Context, instanceID string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, _ := s.deliverGates.LoadOrStore(instanceID, make(chan struct{}, 1))
	gate := raw.(chan struct{})
	select {
	case gate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-gate
			return nil, err
		}
		return func() { <-gate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// deliverWithContext is the single outbound delivery point. It applies the
// configured deadline if ctx has none, verifies ctx before touching the
// engine, ensures a live client (refreshing the pointer), serializes on the
// per-instance gate and propagates ctx all the way to Client.SendMessage.
func (s *sendService) deliverWithContext(
	ctx context.Context,
	instanceID string,
	client *whatsmeow.Client,
	to types.JID,
	msg *waE2E.Message,
	extra whatsmeow.SendRequestExtra,
) (whatsmeow.SendResponse, error) {
	ctx, cancel := s.withSendDeadline(ctx)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return whatsmeow.SendResponse{}, fmt.Errorf("send aborted before delivery: %w", err)
	}

	for {
		if err := ctx.Err(); err != nil {
			return whatsmeow.SendResponse{}, fmt.Errorf("send aborted: %w", err)
		}
		if current := s.currentClient(instanceID); current != nil {
			client = current
		}
		if !s.connectedClient(client) {
			var err error
			client, err = s.ensureSendClientContext(ctx, instanceID)
			if err != nil {
				return whatsmeow.SendResponse{}, err
			}
		}

		release, err := s.acquireSendGate(ctx, instanceID)
		if err != nil {
			return whatsmeow.SendResponse{}, fmt.Errorf("waiting to send: %w", err)
		}

		// While queued on the gate a reconnect may have replaced the client.
		if current := s.currentClient(instanceID); current != nil {
			client = current
		}
		if !s.connectedClient(client) {
			release()
			if _, err := s.ensureSendClientContext(ctx, instanceID); err != nil {
				return whatsmeow.SendResponse{}, err
			}
			continue
		}
		if err := ctx.Err(); err != nil {
			release()
			return whatsmeow.SendResponse{}, fmt.Errorf("send aborted: %w", err)
		}
		var resp whatsmeow.SendResponse
		var sendErr error
		func() {
			defer release()
			resp, sendErr = s.deliver(ctx, client, to, msg, extra)
		}()
		return resp, sendErr
	}
}

// safeToRetrySend reports whether an error proves nothing reached WhatsApp, so
// repeating the send cannot duplicate a message. Timeouts, context errors and
// response/server errors are deliberately not retryable: the stanza may have
// been delivered even though the acknowledgement never arrived.
func safeToRetrySend(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if errors.Is(err, whatsmeow.ErrMessageTimedOut) || errors.Is(err, whatsmeow.ErrServerReturnedError) || errors.Is(err, whatsmeow.ErrGuardedSendUncertain) {
		return false
	}
	if errors.Is(err, whatsmeow_service.ErrClientDisconnected) || errors.Is(err, whatsmeow_service.ErrNoActiveSession) || errors.Is(err, whatsmeow.ErrNotConnected) {
		return true
	}
	msg := err.Error()
	// WaMux's own pre-send readiness errors (and fakes built around them).
	return strings.Contains(msg, "client disconnected") || strings.Contains(msg, "no active session")
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		if ctx == nil {
			return nil
		}
		return ctx.Err()
	}
	if ctx == nil {
		time.Sleep(d)
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
