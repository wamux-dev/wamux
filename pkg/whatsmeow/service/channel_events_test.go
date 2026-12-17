package whatsmeow_service

import (
	"testing"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
)

func eventsPtr(events ...string) *[]string {
	return &events
}

func TestPerChannelEventSubscriptionsFilterIndependently(t *testing.T) {
	f := newRoutingFixture(t)
	instance := &instance_model.Instance{
		Id:              testInstanceID,
		Webhook:         "https://hook.example",
		Events:          "MESSAGE",
		WebSocketEnable: "enabled",
		WebsocketEvents: "CONNECTION",
		RabbitmqEnable:  "enabled",
		RabbitmqEvents:  "NONE",
		NatsEnable:      "enabled",
		NatsEvents:      "PRESENCE",
		KafkaEnable:     "enabled",
		KafkaEvents:     "ALL",
		SqsEnable:       "enabled",
		SqsEvents:       "MESSAGE",
	}

	// Message: webhook + Kafka + SQS (websocket chose CONNECTION, RabbitMQ
	// chose NONE, NATS chose PRESENCE).
	f.svc.CallWebhook(instance, "q", routedPayload(t, "Message", nil))
	if len(f.webhook.queues) != 1 || len(f.kafka.queues) != 1 || len(f.sqs.queues) != 1 {
		t.Fatalf("message sinks: webhook=%d kafka=%d sqs=%d, want 1/1/1",
			len(f.webhook.queues), len(f.kafka.queues), len(f.sqs.queues))
	}
	if len(f.ws.queues) != 0 || len(f.rabbit.queues) != 0 || len(f.nats.queues) != 0 {
		t.Fatalf("message leaked to ws=%d rabbit=%d nats=%d",
			len(f.ws.queues), len(f.rabbit.queues), len(f.nats.queues))
	}

	// Connection: only WebSocket (webhook and SQS have MESSAGE; RabbitMQ NONE;
	// NATS PRESENCE; Kafka ALL).
	f.svc.CallWebhook(instance, "q", routedPayload(t, "Connected", nil))
	if len(f.ws.queues) != 1 || len(f.kafka.queues) != 2 {
		t.Fatalf("connection sinks: ws=%d kafka=%d, want 1/2",
			len(f.ws.queues), len(f.kafka.queues))
	}
	if len(f.webhook.queues) != 1 || len(f.sqs.queues) != 1 || len(f.rabbit.queues) != 0 || len(f.nats.queues) != 0 {
		t.Fatalf("connection leaked: webhook=%d sqs=%d rabbit=%d nats=%d",
			len(f.webhook.queues), len(f.sqs.queues), len(f.rabbit.queues), len(f.nats.queues))
	}
}

func TestEmptyChannelEventsInheritInstanceEvents(t *testing.T) {
	f := newRoutingFixture(t)
	instance := &instance_model.Instance{
		Id:              testInstanceID,
		Webhook:         "https://hook.example",
		Events:          "MESSAGE,CONNECTION",
		WebSocketEnable: "enabled",
		RabbitmqEnable:  "enabled",
	}

	f.svc.CallWebhook(instance, "q", routedPayload(t, "Message", nil))
	if len(f.webhook.queues) != 1 || len(f.ws.queues) != 1 || len(f.rabbit.queues) != 1 {
		t.Fatalf("inherited message sinks: webhook=%d ws=%d rabbit=%d, want 1/1/1",
			len(f.webhook.queues), len(f.ws.queues), len(f.rabbit.queues))
	}
}

func TestWebhookToggleAndByEvents(t *testing.T) {
	f := newRoutingFixture(t)
	disabled := false
	instance := &instance_model.Instance{
		Id:              testInstanceID,
		Webhook:         "https://hook.example",
		WebhookEnabled:  &disabled,
		WebhookByEvents: true,
		Events:          "MESSAGE",
		WebSocketEnable: "enabled",
		WebsocketEvents: "MESSAGE",
	}

	f.svc.CallWebhook(instance, "q", routedPayload(t, "Message", nil))
	if len(f.webhook.queues) != 0 {
		t.Fatalf("webhook delivered %d events while disabled", len(f.webhook.queues))
	}
	if len(f.ws.queues) != 1 {
		t.Fatalf("websocket delivered %d, want 1", len(f.ws.queues))
	}

	enabled := true
	instance.WebhookEnabled = &enabled
	f.svc.CallWebhook(instance, "q", routedPayload(t, "Message", nil))
	if len(f.webhook.queues) != 1 {
		t.Fatalf("enabled webhook delivered %d, want 1", len(f.webhook.queues))
	}

	if got := appendEventToWebhookURLs("https://hook.example/", "Message"); got != "https://hook.example/message" {
		t.Fatalf("suffix = %q", got)
	}
	if got := appendEventToWebhookURLs("https://a.example,https://b.example/base", "QRCode"); got != "https://a.example/qrcode,https://b.example/base/qrcode" {
		t.Fatalf("multi suffix = %q", got)
	}
	if got := appendEventToWebhookURLs(`["https://a.example","https://b.example"]`, "Connected"); got != "https://a.example/connected,https://b.example/connected" {
		t.Fatalf("json suffix = %q", got)
	}
	if got := appendEventToWebhookURLs("", "Message"); got != "" {
		t.Fatalf("empty url = %q", got)
	}
}
