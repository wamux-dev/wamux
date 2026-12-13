package kafka_producer

import (
	"context"
	"errors"
	"testing"

	"github.com/felipeestevanatto/wamux/pkg/config"
	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
	"github.com/segmentio/kafka-go"
)

type fakeWriter struct {
	msgs []kafka.Message
	err  error
}

func (f *fakeWriter) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	f.msgs = append(f.msgs, msgs...)
	return f.err
}

func (f *fakeWriter) Close() error { return nil }

func testLogger() *logger_wrapper.LoggerManager {
	return logger_wrapper.NewLoggerManager(&config.Config{})
}

func TestProducePublishesWithTopicAndKey(t *testing.T) {
	fake := &fakeWriter{}
	p := &Producer{writer: fake, brokers: []string{"localhost:9092"}, logger: testLogger()}

	if err := p.Produce("inst-1.MESSAGE", []byte(`{"hello":1}`), "enabled", "inst-1"); err != nil {
		t.Fatal(err)
	}
	if len(fake.msgs) != 1 {
		t.Fatalf("published %d messages, want 1", len(fake.msgs))
	}
	msg := fake.msgs[0]
	if msg.Topic != "inst-1.MESSAGE" {
		t.Fatalf("topic = %q, want inst-1.MESSAGE", msg.Topic)
	}
	if string(msg.Key) != "inst-1" {
		t.Fatalf("key = %q, want inst-1", msg.Key)
	}
	if string(msg.Value) != `{"hello":1}` {
		t.Fatalf("value = %s", msg.Value)
	}
}

func TestProduceDisabledWithoutBrokers(t *testing.T) {
	p := NewKafkaProducer("", testLogger())
	if err := p.Produce("t", []byte("x"), "enabled", "u"); !errors.Is(err, errDisabled) {
		t.Fatalf("err = %v, want errDisabled", err)
	}
}

func TestProducePropagatesWriterError(t *testing.T) {
	fake := &fakeWriter{err: errors.New("broker down")}
	p := &Producer{writer: fake, brokers: []string{"localhost:9092"}, logger: testLogger()}
	if err := p.Produce("t", []byte("x"), "enabled", "u"); err == nil {
		t.Fatal("expected writer error to propagate")
	}
}

func TestBuildTransport(t *testing.T) {
	if tr, err := buildTransport(Options{}); err != nil || tr != nil {
		t.Fatalf("empty options: tr=%v err=%v, want nil transport", tr, err)
	}
	if tr, err := buildTransport(Options{Mechanism: "SCRAM-SHA-256", Username: "u", Password: "p", TLS: true}); err != nil || tr == nil || tr.SASL == nil || tr.TLS == nil {
		t.Fatalf("scram+tls: tr=%v err=%v", tr, err)
	} else if tr.SASL.Name() != "SCRAM-SHA-256" {
		t.Fatalf("sasl mechanism = %q", tr.SASL.Name())
	}
	if tr, err := buildTransport(Options{Mechanism: "plain", Username: "u"}); err != nil || tr == nil || tr.SASL.Name() != "PLAIN" {
		t.Fatalf("plain: tr=%v err=%v", tr, err)
	}
	if tr, err := buildTransport(Options{Mechanism: "SCRAM_SHA_512", Username: "u", Password: "p"}); err != nil || tr == nil || tr.SASL.Name() != "SCRAM-SHA-512" {
		t.Fatalf("underscore scram-512: tr=%v err=%v", tr, err)
	}
	if _, err := buildTransport(Options{Mechanism: "OAUTHBEARER", Username: "u"}); err == nil {
		t.Fatal("unknown mechanism must error, not silently downgrade")
	}
	if _, err := buildTransport(Options{Mechanism: "PLAIN"}); err == nil {
		t.Fatal("mechanism without username must error")
	}
}

func TestProducerWithInvalidOptionsIsDisabledLoudly(t *testing.T) {
	p := NewKafkaProducerWithOptions("localhost:9092", Options{Mechanism: "BOGUS", Username: "u"}, testLogger())
	if err := p.Produce("t", []byte("x"), "enabled", "u"); !errors.Is(err, errDisabled) {
		t.Fatalf("err = %v, want errDisabled", err)
	}
	p = NewKafkaProducerWithOptions("localhost:9092", Options{Mechanism: "SCRAM-SHA-256", Username: "u", Password: "p", TLS: true}, testLogger())
	if p.writer == nil {
		t.Fatal("valid SASL/TLS options must build a writer")
	}
}

func TestCreateGlobalQueuesIsNoOp(t *testing.T) {
	if err := NewKafkaProducer("", testLogger()).CreateGlobalQueues(); err != nil {
		t.Fatal(err)
	}
}
