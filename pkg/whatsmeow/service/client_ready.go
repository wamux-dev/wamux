package whatsmeow_service

import (
	"context"
	"errors"
	"time"

	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
	"github.com/felipeestevanatto/wamux/pkg/safemap"
	"github.com/polymorfa/hypermeow"
)

// ErrNoActiveSession and ErrClientDisconnected are the sentinel forms of the
// error strings every service used to build inline. The messages are kept
// identical: handlers surface them verbatim to API clients.
var (
	ErrNoActiveSession    = errors.New("no active session found")
	ErrClientDisconnected = errors.New("client disconnected")
)

// clientReadyWait is the max time to wait after StartInstance before failing.
const clientReadyWait = 2 * time.Second

type clientStarter interface {
	StartInstance(instanceID string) error
}

// EnsureClientConnected returns the instance's connected WhatsApp client,
// starting the instance when none exists yet and polling (ctx-aware) for it
// to connect. An existing but disconnected client is an error, not a restart:
// the caller decides whether to reconnect. connected overrides the default
// IsConnected check; nil means client.IsConnected.
//
// This replaces the per-service copies that slept a blind two seconds after
// StartInstance; polling returns as soon as the client connects, within the
// same wait window.
func EnsureClientConnected(ctx context.Context, clients *safemap.Map[*whatsmeow.Client], starter clientStarter, logger *logger_wrapper.LoggerManager, instanceID string, connected func(*whatsmeow.Client) bool) (*whatsmeow.Client, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if connected == nil {
		connected = func(c *whatsmeow.Client) bool { return c.IsConnected() }
	}
	log := logger.GetLogger(instanceID)

	client := clients.Get(instanceID)
	log.LogInfo("[%s] Checking client connection status - Client exists: %v", instanceID, client != nil)

	if client == nil {
		log.LogInfo("[%s] No client found, attempting to start new instance", instanceID)
		if err := starter.StartInstance(instanceID); err != nil {
			log.LogError("[%s] Failed to start instance: %v", instanceID, err)
			return nil, ErrNoActiveSession
		}

		log.LogInfo("[%s] Instance started, waiting up to %s for connection...", instanceID, clientReadyWait)
		client = waitForClientReady(ctx, clients, instanceID, connected, clientReadyWait)
		if client == nil {
			log.LogError("[%s] New client validation failed - Exists: %v, Connected: %v",
				instanceID, client != nil, client != nil && connected(client))
			return nil, ErrNoActiveSession
		}
	} else if !connected(client) {
		log.LogError("[%s] Existing client is disconnected - Connected status: %v",
			instanceID, client.IsConnected())
		return nil, ErrClientDisconnected
	}

	log.LogInfo("[%s] Client successfully validated - Connected: %v", instanceID, client.IsConnected())
	return client, nil
}

func waitForClientReady(ctx context.Context, clients *safemap.Map[*whatsmeow.Client], instanceID string, connected func(*whatsmeow.Client) bool, maxWait time.Duration) *whatsmeow.Client {
	deadline := time.Now().Add(maxWait)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		if client := clients.Get(instanceID); client != nil && connected(client) {
			return client
		}
		if time.Now().After(deadline) {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
