package sqs_producer

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/felipeestevanatto/wamux/pkg/config"
	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
)

func testLogger() *logger_wrapper.LoggerManager {
	return logger_wrapper.NewLoggerManager(&config.Config{})
}

func TestProduceSignsAndSendsAttributes(t *testing.T) {
	var gotAuth, gotToken string
	var gotForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotToken = r.Header.Get("X-Amz-Security-Token")
		body, _ := io.ReadAll(r.Body)
		gotForm, _ = url.ParseQuery(string(body))
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p := NewSQSProducer(srv.URL+"/123456789012/wamux-events", "eu-west-1", "AKIDEXAMPLE", "secret", "token123", testLogger())
	p.now = func() time.Time { return time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC) }
	if err := p.Produce("inst-1.MESSAGE", []byte(`{"hello":1}`), "enabled", "inst-1"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20261212/eu-west-1/sqs/aws4_request") {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if gotToken != "token123" {
		t.Fatalf("security token header = %q", gotToken)
	}
	if gotForm.Get("Action") != "SendMessage" || gotForm.Get("MessageBody") != `{"hello":1}` {
		t.Fatalf("form = %v", gotForm)
	}
	if gotForm.Get("MessageAttribute.1.Name") != "InstanceId" || gotForm.Get("MessageAttribute.1.Value.StringValue") != "inst-1" {
		t.Fatalf("attribute 1 = %v", gotForm)
	}
	if gotForm.Get("MessageAttribute.3.Value.StringValue") != "MESSAGE" {
		t.Fatalf("event attribute = %q", gotForm.Get("MessageAttribute.3.Value.StringValue"))
	}
	if _, ok := gotForm["MessageGroupId"]; ok {
		t.Fatal("standard queues must not carry MessageGroupId")
	}
}

func TestProduceFIFOGroupAndDedup(t *testing.T) {
	var gotForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotForm, _ = url.ParseQuery(string(body))
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p := NewSQSProducer(srv.URL+"/123456789012/wamux-events.fifo", "", "AKID", "secret", "", testLogger())
	if err := p.Produce("inst-9.MESSAGE", []byte("{}"), "enabled", "inst-9"); err != nil {
		t.Fatal(err)
	}
	if gotForm.Get("MessageGroupId") != "inst-9" {
		t.Fatalf("group id = %q", gotForm.Get("MessageGroupId"))
	}
	if gotForm.Get("MessageDeduplicationId") == "" {
		t.Fatal("FIFO requires a deduplication id")
	}
	if p.region != "us-east-1" {
		t.Fatalf("custom endpoint region = %q, want us-east-1 default", p.region)
	}
}

func TestRegionFromAWSURL(t *testing.T) {
	got := regionFromQueueURL("https://sqs.sa-east-1.amazonaws.com/123456789012/q")
	if got != "sa-east-1" {
		t.Fatalf("region = %q", got)
	}
}

func TestProduceDisabledWithoutCredentials(t *testing.T) {
	p := NewSQSProducer("https://sqs.us-east-1.amazonaws.com/123/q", "", "", "", "", testLogger())
	if err := p.Produce("a.b", []byte("x"), "enabled", "u"); !errors.Is(err, errDisabled) {
		t.Fatalf("err = %v, want errDisabled", err)
	}
	p = NewSQSProducer("", "", "AKID", "secret", "", testLogger())
	if err := p.Produce("a.b", []byte("x"), "enabled", "u"); !errors.Is(err, errDisabled) {
		t.Fatalf("err = %v, want errDisabled", err)
	}
}

func TestProduceSurfacesHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("<Error><Code>AccessDenied</Code></Error>"))
	}))
	defer srv.Close()
	p := NewSQSProducer(srv.URL+"/q", "us-east-1", "AKID", "secret", "", testLogger())
	err := p.Produce("inst.MESSAGE", []byte("{}"), "enabled", "inst")
	if err == nil || !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "AccessDenied") {
		t.Fatalf("err = %v", err)
	}
}
