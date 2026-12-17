package instance_service

import (
	"errors"
	"testing"

	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	instance_repository "github.com/wamux-dev/wamux/pkg/instance/repository"
	event_types "github.com/wamux-dev/wamux/pkg/internal/event_types"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
)

func TestApplyConnectSettings(t *testing.T) {
	webhookDisabled := "disabled"
	webhookEmpty := ""
	tests := []struct {
		name            string
		instance        instance_model.Instance
		data            ConnectStruct
		wantEvents      string
		wantRabbitmq    string
		wantWebhook     string
		wantUpdatesKeys []string
		wantNoUpdateKey string
	}{
		{
			name: "empty subscribe keeps existing events",
			instance: instance_model.Instance{
				Events:         "MESSAGE,SEND_MESSAGE,CONNECTION",
				RabbitmqEnable: "enabled",
			},
			data:            ConnectStruct{},
			wantEvents:      "MESSAGE,SEND_MESSAGE,CONNECTION",
			wantRabbitmq:    "enabled",
			wantUpdatesKeys: nil,
			wantNoUpdateKey: "events",
		},
		{
			name: "empty subscribe and empty events defaults to MESSAGE",
			instance: instance_model.Instance{
				Events: "",
			},
			data:            ConnectStruct{},
			wantEvents:      event_types.MESSAGE,
			wantUpdatesKeys: []string{"events"},
		},
		{
			name:     "subscribe ALL is persisted literally so the fast-path works",
			instance: instance_model.Instance{},
			data: ConnectStruct{
				Subscribe: []string{"ALL"},
			},
			wantEvents:      event_types.ALL,
			wantUpdatesKeys: []string{"events"},
		},
		{
			name:     "subscribe ALL is recognised in any position",
			instance: instance_model.Instance{},
			data: ConnectStruct{
				Subscribe: []string{"MESSAGE", "ALL"},
			},
			wantEvents:      event_types.ALL,
			wantUpdatesKeys: []string{"events"},
		},
		{
			name: "empty rabbitmqEnable preserves enabled",
			instance: instance_model.Instance{
				Events:         "MESSAGE",
				RabbitmqEnable: "enabled",
			},
			data: ConnectStruct{
				Subscribe: []string{"MESSAGE"},
			},
			wantEvents:      "MESSAGE",
			wantRabbitmq:    "enabled",
			wantNoUpdateKey: "rabbitmq_enable",
		},
		{
			name: "rabbitmqEnable disabled is written",
			instance: instance_model.Instance{
				Events:         "MESSAGE",
				RabbitmqEnable: "enabled",
			},
			data: ConnectStruct{
				RabbitmqEnable: "disabled",
			},
			wantEvents:      "MESSAGE",
			wantRabbitmq:    "disabled",
			wantUpdatesKeys: []string{"rabbitmq_enable"},
		},
		{
			name: "webhook disabled is written",
			instance: instance_model.Instance{
				Events:  "MESSAGE",
				Webhook: "https://example.com/hook",
			},
			data: ConnectStruct{
				WebhookUrl: &webhookDisabled,
			},
			wantEvents:      "MESSAGE",
			wantWebhook:     "disabled",
			wantUpdatesKeys: []string{"webhook"},
		},
		{
			name: "explicit empty webhookUrl clears the webhook",
			instance: instance_model.Instance{
				Events:  "MESSAGE",
				Webhook: "https://example.com/hook",
			},
			data: ConnectStruct{
				WebhookUrl: &webhookEmpty,
			},
			wantEvents:      "MESSAGE",
			wantUpdatesKeys: []string{"webhook"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inst := tt.instance
			updates := applyConnectSettings(&inst, &tt.data)

			if inst.Events != tt.wantEvents {
				t.Fatalf("Events = %q, want %q", inst.Events, tt.wantEvents)
			}
			if tt.wantRabbitmq != "" && inst.RabbitmqEnable != tt.wantRabbitmq {
				t.Fatalf("RabbitmqEnable = %q, want %q", inst.RabbitmqEnable, tt.wantRabbitmq)
			}
			if _, written := updates["webhook"]; written && inst.Webhook != tt.wantWebhook {
				t.Fatalf("Webhook = %q, want %q", inst.Webhook, tt.wantWebhook)
			}
			for _, key := range tt.wantUpdatesKeys {
				if _, ok := updates[key]; !ok {
					t.Fatalf("expected updates to contain %q, got %#v", key, updates)
				}
			}
			if tt.wantNoUpdateKey != "" {
				if _, ok := updates[tt.wantNoUpdateKey]; ok {
					t.Fatalf("expected updates to omit %q, got %#v", tt.wantNoUpdateKey, updates)
				}
			}
		})
	}
}

func TestApplyConnectSettingsPerChannelEventsAndToggles(t *testing.T) {
	inst := instance_model.Instance{
		Events: "MESSAGE",
	}
	disabled := false
	byEvents := true
	custom := []string{"CONNECTION", "MESSAGE"}
	none := []string{}
	all := []string{"MESSAGE", "ALL"}
	updates := applyConnectSettings(&inst, &ConnectStruct{
		WebhookEnabled:  &disabled,
		WebhookByEvents: &byEvents,
		WebsocketEvents: &custom,
		RabbitmqEvents:  &none,
		NatsEvents:      &all,
		KafkaEvents:     &[]string{"BAD_NAME"},
		SqsEvents:       &[]string{"READ_RECEIPT", "READ_RECEIPT"},
	})

	if updates["webhook_enabled"] != false || updates["webhook_by_events"] != true {
		t.Fatalf("webhook flag updates = %#v", updates)
	}
	if inst.WebsocketEvents != "CONNECTION,MESSAGE" || updates["websocket_events"] != "CONNECTION,MESSAGE" {
		t.Fatalf("websocket events = %q updates=%#v", inst.WebsocketEvents, updates)
	}
	if inst.RabbitmqEvents != event_types.NONE || updates["rabbitmq_events"] != event_types.NONE {
		t.Fatalf("rabbitmq events = %q", inst.RabbitmqEvents)
	}
	if inst.NatsEvents != event_types.ALL || updates["nats_events"] != event_types.ALL {
		t.Fatalf("nats events = %q", inst.NatsEvents)
	}
	if inst.KafkaEvents != event_types.NONE {
		t.Fatalf("unknown-only kafka events = %q, want NONE", inst.KafkaEvents)
	}
	if inst.SqsEvents != "READ_RECEIPT" {
		t.Fatalf("deduped sqs events = %q", inst.SqsEvents)
	}
	// Events untouched when subscribe is omitted (nil).
	if inst.Events != "MESSAGE" {
		t.Fatalf("events changed without subscribe: %q", inst.Events)
	}
}

func TestApplyConnectSettingsExplicitEmptySubscribeStoresNone(t *testing.T) {
	inst := instance_model.Instance{Events: "MESSAGE"}
	updates := applyConnectSettings(&inst, &ConnectStruct{Subscribe: []string{}})
	if inst.Events != event_types.NONE || updates["events"] != event_types.NONE {
		t.Fatalf("events = %q updates=%#v, want NONE", inst.Events, updates)
	}
}

func TestApplyConnectSettingsWebhookBase64(t *testing.T) {
	inst := instance_model.Instance{Events: "MESSAGE"}
	off := false
	updates := applyConnectSettings(&inst, &ConnectStruct{WebhookBase64: &off})
	if inst.WebhookBase64 == nil || *inst.WebhookBase64 || updates["webhook_base64"] != false {
		t.Fatalf("webhook base64 = %v updates=%#v", inst.WebhookBase64, updates)
	}
	on := true
	updates = applyConnectSettings(&inst, &ConnectStruct{WebhookBase64: &on})
	if inst.WebhookBase64 == nil || !*inst.WebhookBase64 || updates["webhook_base64"] != true {
		t.Fatalf("webhook base64 = %v updates=%#v", inst.WebhookBase64, updates)
	}
}

func TestApplyConnectSettingsLegacyDisabledWebhookDisablesToggle(t *testing.T) {
	inst := instance_model.Instance{Events: "MESSAGE", Webhook: "https://hook.example"}
	disabled := "disabled"
	updates := applyConnectSettings(&inst, &ConnectStruct{WebhookUrl: &disabled})
	if inst.Webhook != "disabled" || updates["webhook"] != "disabled" {
		t.Fatalf("webhook = %q updates=%#v", inst.Webhook, updates)
	}
	if inst.WebhookEnabled == nil || *inst.WebhookEnabled {
		t.Fatalf("WebhookEnabled = %v, want false", inst.WebhookEnabled)
	}
	if updates["webhook_enabled"] != false {
		t.Fatalf("webhook_enabled update = %#v", updates["webhook_enabled"])
	}
}

type createRepo struct {
	instance_repository.InstanceRepository
	created instance_model.Instance
}

func (r *createRepo) GetInstanceByName(string) (*instance_model.Instance, error) {
	return nil, errors.New("not found")
}

func (r *createRepo) Create(instance instance_model.Instance) (*instance_model.Instance, error) {
	r.created = instance
	return &instance, nil
}

// The manager asks for this at creation, because its live pages depend on it. Other
// API clients keep the old default by not sending it.
func TestCreateStoresTheWebSocketChoice(t *testing.T) {
	for name, want := range map[string]string{"requested": "enabled", "left out": ""} {
		t.Run(name, func(t *testing.T) {
			repo := &createRepo{}
			cfg := &config.Config{LogDirectory: t.TempDir()}
			logs := logger_wrapper.NewLoggerManager(cfg)
			t.Cleanup(func() { logs.Flush("x") })
			svc := instances{instanceRepository: repo, config: cfg, loggerWrapper: logs}

			if _, err := svc.Create(&CreateStruct{InstanceId: "x", Name: "One", Token: "token", WebSocketEnable: want}); err != nil {
				t.Fatalf("Create: %v", err)
			}

			if repo.created.WebSocketEnable != want {
				t.Fatalf("WebSocketEnable = %q, want %q", repo.created.WebSocketEnable, want)
			}
		})
	}
}
