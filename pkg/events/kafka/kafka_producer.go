// Package kafka_producer publishes WaMux events to Apache Kafka. It mirrors
// the RabbitMQ/NATS producers: the dispatch in the whatsmeow service calls
// Produce per instance when Kafka is enabled for that instance, with the
// queue name (<instanceId>.<event>) as the topic and the instance id as the
// message key.
package kafka_producer

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"time"

	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
	"github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl/plain"
	"github.com/segmentio/kafka-go/sasl/scram"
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

// SaslMechanisms accepted by Options.Mechanism (case-insensitive).
const (
	MechanismPlain       = "PLAIN"
	MechanismScramSHA256 = "SCRAM-SHA-256"
	MechanismScramSHA512 = "SCRAM-SHA-512"
)

// Options carries the optional security settings for managed Kafka
// clusters (SASL authentication and/or TLS). The zero value is the plain,
// unauthenticated local-broker setup.
type Options struct {
	// Mechanism is "", PLAIN, SCRAM-SHA-256 or SCRAM-SHA-512.
	Mechanism string
	Username  string
	Password  string
	// TLS enables TLS to the brokers. Managed clusters require it.
	TLS bool
	// TLSSkipVerify skips CA verification (self-signed brokers only).
	TLSSkipVerify bool
}

// buildTransport turns Options into a kafka.Transport, or nil for the plain
// default. An unknown mechanism or missing credentials is an error: silently
// connecting without auth would fail later with a worse message.
func buildTransport(opts Options) (*kafka.Transport, error) {
	transport := &kafka.Transport{}
	mechanism := strings.ToUpper(strings.TrimSpace(opts.Mechanism))
	mechanism = strings.ReplaceAll(mechanism, "_", "-")
	if mechanism != "" {
		if strings.TrimSpace(opts.Username) == "" {
			return nil, fmt.Errorf("kafka SASL mechanism %s requires a username", mechanism)
		}
		switch mechanism {
		case MechanismPlain:
			transport.SASL = plain.Mechanism{Username: opts.Username, Password: opts.Password}
		case MechanismScramSHA256:
			m, err := scram.Mechanism(scram.SHA256, opts.Username, opts.Password)
			if err != nil {
				return nil, fmt.Errorf("kafka SASL SCRAM-SHA-256: %w", err)
			}
			transport.SASL = m
		case MechanismScramSHA512:
			m, err := scram.Mechanism(scram.SHA512, opts.Username, opts.Password)
			if err != nil {
				return nil, fmt.Errorf("kafka SASL SCRAM-SHA-512: %w", err)
			}
			transport.SASL = m
		default:
			return nil, fmt.Errorf("unsupported kafka SASL mechanism %q: want PLAIN, SCRAM-SHA-256 or SCRAM-SHA-512", opts.Mechanism)
		}
	}
	if opts.TLS {
		transport.TLS = &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: opts.TLSSkipVerify, //nolint:gosec // operator opt-in for self-signed brokers
		}
	}
	if transport.SASL == nil && transport.TLS == nil {
		return nil, nil
	}
	return transport, nil
}

// NewKafkaProducer builds a producer for the comma-separated broker list.
func NewKafkaProducer(brokers string, logger *logger_wrapper.LoggerManager) *Producer {
	return NewKafkaProducerWithOptions(brokers, Options{}, logger)
}

// NewKafkaProducerWithOptions is NewKafkaProducer with SASL/TLS options.
// Invalid security options yield a disabled producer whose Produce fails
// loudly (same as an empty broker list), with the reason logged — a
// misconfigured deployment stays visible instead of dropping events or
// silently downgrading to an unauthenticated connection.
func NewKafkaProducerWithOptions(brokers string, opts Options, logger *logger_wrapper.LoggerManager) *Producer {
	var list []string
	for _, b := range strings.Split(brokers, ",") {
		if b = strings.TrimSpace(b); b != "" {
			list = append(list, b)
		}
	}
	p := &Producer{brokers: list, logger: logger}
	if len(list) == 0 {
		return p
	}
	transport, err := buildTransport(opts)
	if err != nil {
		if logger != nil {
			logger.GetLogger("kafka").LogError("Kafka producer disabled: %v", err)
		}
		return p
	}
	if transport == nil {
		// Explicitly non-nil: a nil *kafka.Transport in the Writer field
		// panics inside kafka-go's pool grab (grabPool on a nil receiver,
		// reproduced live — crashed the process on first publish).
		transport = kafka.DefaultTransport.(*kafka.Transport)
	}
	p.writer = &kafka.Writer{
		Addr:         kafka.TCP(list...),
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		Async:        false,
		Transport:    transport,
	}
	return p
}

// Produce publishes payload to the topic named queueName, keyed by userID
// (the instance id), matching the RabbitMQ/NATS dispatch contract. The
// enable-string argument (webhookUrl slot) is unused: dispatch already
// gated on the instance's KafkaEnable setting.
func (p *Producer) Produce(queueName string, payload []byte, _ string, userID string) (err error) {
	// A panic inside the client must never take the gateway down with it
	// (observed live with a nil transport in kafka-go's pool grab).
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("kafka publish to %s: panic: %v", queueName, r)
		}
	}()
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
