package instance_service

import (
	"errors"
	"testing"

	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	instance_repository "github.com/wamux-dev/wamux/pkg/instance/repository"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

type settingsRepo struct {
	instance_repository.InstanceRepository
	updates   map[string]interface{}
	updateErr error
}

func (r *settingsRepo) UpdateConnectSettings(_ string, updates map[string]interface{}) error {
	r.updates = updates
	return r.updateErr
}

type settingsWhatsmeow struct {
	whatsmeow_service.WhatsmeowService
	runtimeCalls int
	runtimeErr   error
}

func (s *settingsWhatsmeow) UpdateInstanceSettings(string) error {
	s.runtimeCalls++
	return s.runtimeErr
}

func newSettingsService(t *testing.T, runtimeErr error) (instances, *settingsRepo, *settingsWhatsmeow, *instance_model.Instance) {
	t.Helper()
	repo := &settingsRepo{}
	stub := &settingsWhatsmeow{runtimeErr: runtimeErr}
	logs := logger_wrapper.NewLoggerManager(&config.Config{LogDirectory: t.TempDir()})
	t.Cleanup(func() { _ = logs.GetLogger("inst-settings").Close() })

	instance := &instance_model.Instance{
		Id:            "inst-settings",
		Name:          "test",
		Webhook:       "https://old.example/hook",
		Events:        "MESSAGE",
		AutoReconnect: false,
	}
	svc := instances{
		instanceRepository: repo,
		whatsmeowService:   stub,
		loggerWrapper:      logs,
	}
	return svc, repo, stub, instance
}

func TestUpdateSettingsPersistsWithoutStartingClient(t *testing.T) {
	svc, repo, stub, instance := newSettingsService(t, nil)
	webhook := "https://new.example/hook"

	got, events, err := svc.UpdateSettings(&ConnectStruct{
		WebhookUrl: &webhook,
		Subscribe:  []string{"MESSAGE", "READ_RECEIPT", "CONNECTION"},
	}, instance)
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if got != instance {
		t.Fatalf("returned %p, want %p", got, instance)
	}
	if events != "MESSAGE,READ_RECEIPT,CONNECTION" || instance.Events != events {
		t.Fatalf("events = %q, instance.Events = %q", events, instance.Events)
	}
	if instance.Webhook != webhook {
		t.Fatalf("Webhook = %q, want %q", instance.Webhook, webhook)
	}
	if repo.updates["webhook"] != webhook || repo.updates["events"] != events {
		t.Fatalf("updates = %#v", repo.updates)
	}
	if _, ok := repo.updates["auto_reconnect"]; ok {
		t.Fatalf("settings update must not change auto_reconnect: %#v", repo.updates)
	}
	if instance.AutoReconnect {
		t.Fatal("AutoReconnect changed to true")
	}
	if stub.runtimeCalls != 1 {
		t.Fatalf("runtime updates = %d, want 1", stub.runtimeCalls)
	}
}

func TestUpdateSettingsSucceedsWhenInstanceNotRunning(t *testing.T) {
	svc, repo, stub, instance := newSettingsService(t, errors.New("instance not found in runtime"))
	webhook := "https://new.example/hook"

	if _, _, err := svc.UpdateSettings(&ConnectStruct{WebhookUrl: &webhook}, instance); err != nil {
		t.Fatalf("UpdateSettings returned an error for a stopped instance: %v", err)
	}
	if repo.updates["webhook"] != webhook {
		t.Fatalf("updates = %#v", repo.updates)
	}
	if stub.runtimeCalls != 1 {
		t.Fatalf("runtime updates = %d, want 1", stub.runtimeCalls)
	}
}

func TestUpdateSettingsPropagatesRepositoryFailure(t *testing.T) {
	svc, repo, stub, instance := newSettingsService(t, nil)
	repo.updateErr = errors.New("db down")
	webhook := "https://new.example/hook"

	if _, _, err := svc.UpdateSettings(&ConnectStruct{WebhookUrl: &webhook}, instance); err == nil {
		t.Fatal("expected repository failure")
	}
	if stub.runtimeCalls != 0 {
		t.Fatalf("runtime updates = %d, want 0 after failed save", stub.runtimeCalls)
	}
}
