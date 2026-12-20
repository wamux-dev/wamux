package whatsmeow_service

import (
	"os"
	"time"

	producer_interfaces "github.com/wamux-dev/wamux/pkg/events/interfaces"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	"github.com/wamux-dev/wamux/pkg/safego"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

// StreamWebhookService is implemented by the whatsmeow service to deliver an
// event whose full JSON payload lives in a seekable spool file (streamed
// base64 media). metaJSON is the same payload with a small placeholder instead
// of the base64 value, used only to route subscriptions.
type StreamWebhookService interface {
	CallWebhookStream(instance *instance_model.Instance, queueName, spoolPath string, size int64, metaJSON []byte)
}

// CallWebhookStream consumes spoolPath. For webhook-only routing (the common
// case) it hands the file to the webhook producer and streams it over HTTP
// without materializing the payload in memory; when another sink/global queue
// is enabled it materializes the JSON bytes once for those APIs.
func (w *whatsmeowService) CallWebhookStream(instance *instance_model.Instance, queueName, spoolPath string, size int64, metaJSON []byte) {
	eventType, dataChat, infoChat, ok := parseWebhookEvent(metaJSON)
	if !ok {
		_ = os.Remove(spoolPath)
		return
	}

	sinks := w.wantedEventSinks(instance, eventType, dataChat, infoChat)
	global := w.config != nil && (w.config.AmqpGlobalEnabled || w.config.NatsGlobalEnabled)
	if !sinks.any() && !global {
		w.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Event %s dropped: no channel subscribed", instance.Id, eventType)
		_ = os.Remove(spoolPath)
		return
	}
	w.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Event received of type %s", instance.Id, eventType)

	needsBytes := global || sinks.rabbitmq || sinks.nats || sinks.kafka || sinks.sqs || sinks.websocket
	if !needsBytes && sinks.webhook && w.webhookDeliveryPossible(instance) {
		if fileProducer, ok := w.webhookProducer.(producer_interfaces.FileEventProducer); ok {
			webhookURL := instance.Webhook
			if instance.WebhookByEvents && eventType != "" && webhookURL != "" && webhookURL != "disabled" {
				webhookURL = appendEventToWebhookURLs(webhookURL, eventType)
			}
			key := w.webhookSigningKey(instance)
			eventID, idErr := webhooksign.NewEventID()
			if idErr != nil {
				w.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] could not generate webhook event id: %v", instance.Id, idErr)
			}
			start := time.Now()
			err := fileProducer.ProduceSignedEventFile(queueName, spoolPath, size, webhookURL, instance.Id, key, eventID)
			w.observeEvent("webhook", err, start)
			if err != nil {
				w.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to send message to webhook: %s", instance.Id, err)
				_ = os.Remove(spoolPath)
			} else {
				w.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Message sent to webhook successfully", instance.Id)
			}
			return
		}
	}

	if !needsBytes && (!sinks.webhook || !w.webhookDeliveryPossible(instance)) {
		_ = os.Remove(spoolPath)
		return
	}

	raw, err := os.ReadFile(spoolPath)
	_ = os.Remove(spoolPath)
	if err != nil {
		w.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to read spooled webhook payload: %v", instance.Id, err)
		return
	}
	if global {
		safego.Go("global-queue-dispatch", func() { w.SendToGlobalQueues(eventType, raw, instance.Id) })
	}
	w.sendToEventSinks(instance, queueName, raw, eventType, sinks)
}
