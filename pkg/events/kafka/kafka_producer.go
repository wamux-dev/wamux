// Package kafka_producer publishes WaMux events to Apache Kafka. It mirrors
// the RabbitMQ/NATS producers: the dispatch in the whatsmeow service calls
// Produce per instance when Kafka is enabled for that instance, with the
// queue name (<instanceId>.<event>) as the topic and the instance id as the
// message key.
package kafka_producer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
	"github.com/segmentio/kafka-go"
)

var errDisabled = errors.New("kafka disabled: no brokers configured")

// kafkaWriter is the slice of *kafka.Writer the producer needs; tests fake it.
type kafkaWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

// Producer publishes event payloads to Kafka topics.
type Producer struct {
	writer  kafkaWriter
	brokers []string
	logger  *logger_wrapper.LoggerManager
}

// NewKafkaProducer builds a producer for the comma-separated broker list.
// An empty list yields a disabled producer whose Produce fails loudly, so a
// misconfigured deployment is visible in the logs instead of dropping events.
func NewKafkaProducer(brokers string, logger *logger_wrapper.LoggerManager) *Producer {
	var list []string
	for _, b := range strings.Split(brokers, ",") {
		if b = strings.TrimSpace(b); b != "" {
			list = append(list, b)
		}
	}
	p := &Producer{brokers: list, logger: logger}
	if len(list) > 0 {
		p.writer = &kafka.Writer{
			Addr:         kafka.TCP(list...),
			Balancer:     &kafka.Hash{},
			RequiredAcks: kafka.RequireAll,
			Async:        false,
		}
	}
	return p
}

// Produce publishes payload to the topic named queueName, keyed by userID
// (the instance id), matching the RabbitMQ/NATS dispatch contract. The
// enable-string argument (webhookUrl slot) is unused: dispatch already
// gated on the instance's KafkaEnable setting.
func (p *Producer) Produce(queueName string, payload []byte, _ string, userID string) error {
	if p.writer == nil {
		return errDisabled
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	msg := kafka.Message{
		Topic: queueName,
		Key:   []byte(userID),
		Value: payload,
	}
	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		return fmt.Errorf("kafka publish to %s: %w", queueName, err)
	}
	return nil
}

// CreateGlobalQueues is a no-op: topics are auto-created by the broker on
// first publish (kafka-go relies on broker auto-creation by default).
func (p *Producer) CreateGlobalQueues() error { return nil }

// Close flushes and closes the underlying writer.
func (p *Producer) Close() error {
	if p.writer == nil {
		return nil
	}
	return p.writer.Close()
}
