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

func TestCreateGlobalQueuesIsNoOp(t *testing.T) {
	if err := NewKafkaProducer("", testLogger()).CreateGlobalQueues(); err != nil {
		t.Fatal(err)
	}
}
