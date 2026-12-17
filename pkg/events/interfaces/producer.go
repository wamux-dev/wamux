package producer_interfaces

import "context"

type Producer interface {
	Produce(queueName string, payload []byte, webhookUrl string, userID string) error
	CreateGlobalQueues() error
}

// SignedProducer is implemented by producers that can authenticate a delivered
// payload with an HMAC key. Only the HTTP webhook producer needs it; queue
// producers (AMQP, NATS) and the WebSocket producer keep the plain Producer
// contract. Callers type-assert so adding signing did not change every
// implementation.
type SignedProducer interface {
	Producer
	// ProduceSigned behaves like Produce but adds the "x-hmac-signature"
	// header holding the hex HMAC-SHA256 of the payload under hmacKey. An empty
	// key produces an unsigned delivery, identical to Produce.
	ProduceSigned(queueName string, payload []byte, webhookUrl string, userID string, hmacKey []byte) error
}

// EventProducer is implemented by producers that can tag every endpoint and
// retry of one logical event with a stable event id alongside the signed
// delivery. It is optional: callers type-assert so existing producers and test
// doubles keep the plain Producer/SignedProducer contract.
type EventProducer interface {
	SignedProducer
	// ProduceSignedEvent behaves like ProduceSigned and additionally labels
	// every endpoint and retry of this event with eventID. An empty eventID asks
	// the producer to create one. An empty hmacKey delivers the metadata headers
	// unsigned, like ProduceSigned.
	ProduceSignedEvent(queueName string, payload []byte, webhookUrl string, userID string, hmacKey []byte, eventID string) error
}

// DepthReporter is implemented by producers that can report their in-flight
// depth, for the /metrics endpoint.
type DepthReporter interface {
	QueueDepth() int
}

// Drainer flushes work a producer has already accepted. It is optional: the
// shutdown path type-asserts, so a producer without buffered work needs no
// method. Drain must stop accepting new work and return when the backlog is
// flushed or ctx expires.
type Drainer interface {
	Drain(ctx context.Context) error
}
