package instance_service

import (
	"strings"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	event_types "github.com/wamux-dev/wamux/pkg/internal/event_types"
)

// normalizeEventSubscriptions turns a requested event list into the stored
// comma-separated form. An explicit empty list is persisted as NONE so
// "unmark all" can stop every event, ALL collapses the list to the literal ALL
// fast-path, and unknown names are dropped.
func normalizeEventSubscriptions(events []string) string {
	if len(events) == 0 {
		return event_types.NONE
	}
	out := make([]string, 0, len(events))
	for _, arg := range events {
		arg = strings.TrimSpace(arg)
		if arg == "" {
			continue
		}
		if arg == event_types.ALL {
			return event_types.ALL
		}
		if arg == event_types.NONE {
			return event_types.NONE
		}
		if !event_types.IsEventType(arg) {
			continue
		}
		seen := false
		for _, existing := range out {
			if existing == arg {
				seen = true
				break
			}
		}
		if !seen {
			out = append(out, arg)
		}
	}
	if len(out) == 0 {
		return event_types.NONE
	}
	return strings.Join(out, ",")
}

// applyConnectSettings mutates instance only for fields explicitly provided.
// Empty subscribe keeps existing Events; defaults to MESSAGE only when Events is empty.
// Empty producer strings keep existing values; send "disabled" or "false" to turn off.
func applyConnectSettings(instance *instance_model.Instance, data *ConnectStruct) map[string]interface{} {
	updates := map[string]interface{}{}
	if instance == nil || data == nil {
		return updates
	}

	if data.Subscribe != nil {
		eventString := normalizeEventSubscriptions(data.Subscribe)
		instance.Events = eventString
		updates["events"] = eventString
	} else if instance.Events == "" {
		instance.Events = event_types.MESSAGE
		updates["events"] = event_types.MESSAGE
	}

	if data.WebhookUrl != nil {
		instance.Webhook = *data.WebhookUrl
		updates["webhook"] = *data.WebhookUrl
		// Legacy clients disable the webhook by writing "disabled"; keep the
		// explicit toggle in sync if they do not send webhookEnabled.
		if *data.WebhookUrl == "disabled" && data.WebhookEnabled == nil {
			disabled := false
			instance.WebhookEnabled = &disabled
			updates["webhook_enabled"] = false
		}
	}
	if data.WebhookEnabled != nil {
		enabled := *data.WebhookEnabled
		instance.WebhookEnabled = &enabled
		updates["webhook_enabled"] = enabled
	}
	if data.WebhookByEvents != nil {
		instance.WebhookByEvents = *data.WebhookByEvents
		updates["webhook_by_events"] = *data.WebhookByEvents
	}
	if data.WebhookBase64 != nil {
		value := *data.WebhookBase64
		instance.WebhookBase64 = &value
		updates["webhook_base64"] = value
	}
	if data.RabbitmqEnable != "" {
		instance.RabbitmqEnable = data.RabbitmqEnable
		updates["rabbitmq_enable"] = data.RabbitmqEnable
	}
	if data.NatsEnable != "" {
		instance.NatsEnable = data.NatsEnable
		updates["nats_enable"] = data.NatsEnable
	}
	if data.KafkaEnable != "" {
		instance.KafkaEnable = data.KafkaEnable
		updates["kafka_enable"] = data.KafkaEnable
	}
	if data.SqsEnable != "" {
		instance.SqsEnable = data.SqsEnable
		updates["sqs_enable"] = data.SqsEnable
	}
	if data.WebSocketEnable != "" {
		instance.WebSocketEnable = data.WebSocketEnable
		updates["web_socket_enable"] = data.WebSocketEnable
	}
	if data.WebsocketEvents != nil {
		value := normalizeEventSubscriptions(*data.WebsocketEvents)
		instance.WebsocketEvents = value
		updates["websocket_events"] = value
	}
	if data.RabbitmqEvents != nil {
		value := normalizeEventSubscriptions(*data.RabbitmqEvents)
		instance.RabbitmqEvents = value
		updates["rabbitmq_events"] = value
	}
	if data.NatsEvents != nil {
		value := normalizeEventSubscriptions(*data.NatsEvents)
		instance.NatsEvents = value
		updates["nats_events"] = value
	}
	if data.KafkaEvents != nil {
		value := normalizeEventSubscriptions(*data.KafkaEvents)
		instance.KafkaEvents = value
		updates["kafka_events"] = value
	}
	if data.SqsEvents != nil {
		value := normalizeEventSubscriptions(*data.SqsEvents)
		instance.SqsEvents = value
		updates["sqs_events"] = value
	}
	if data.SendDelayMs != nil {
		instance.SendDelayMs = *data.SendDelayMs
		updates["send_delay_ms"] = *data.SendDelayMs
	}
	if data.SendJitterMs != nil {
		instance.SendJitterMs = *data.SendJitterMs
		updates["send_jitter_ms"] = *data.SendJitterMs
	}

	return updates
}

func splitSubscribedEvents(events string) []string {
	if events == "" {
		return []string{event_types.MESSAGE}
	}
	parts := strings.Split(events, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return []string{event_types.MESSAGE}
	}
	return out
}
