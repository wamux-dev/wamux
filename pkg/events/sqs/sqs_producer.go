// Package sqs_producer publishes WaMux events to an Amazon SQS queue. It
// mirrors the Kafka producer: dispatch calls Produce per instance when SQS
// is enabled for that instance, with the instance id as the FIFO message
// group and as a message attribute alongside the queue (event) name.
//
// The SQS Query API is spoken directly with SigV4 signing, so the gateway
// does not gain the AWS SDK's dependency weight for one endpoint.
package sqs_producer

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
)

var errDisabled = errors.New("sqs disabled: queue URL or credentials not configured")

// Producer publishes event payloads to one SQS queue.
type Producer struct {
	queueURL     string
	region       string
	accessKey    string
	secretKey    string
	sessionToken string
	fifo         bool
	httpClient   *http.Client
	logger       *logger_wrapper.LoggerManager
	now          func() time.Time
}

// NewSQSProducer builds a producer for queueURL. An empty queue URL or
// missing credentials yield a disabled producer whose Produce fails loudly
// (same contract as Kafka), so a misconfigured deployment is visible in
// the logs instead of dropping events.
func NewSQSProducer(queueURL, region, accessKey, secretKey, sessionToken string, logger *logger_wrapper.LoggerManager) *Producer {
	p := &Producer{
		queueURL:     strings.TrimSpace(queueURL),
		region:       strings.TrimSpace(region),
		accessKey:    strings.TrimSpace(accessKey),
		secretKey:    secretKey,
		sessionToken: sessionToken,
		httpClient:   &http.Client{Timeout: 10 * time.Second},
		logger:       logger,
		now:          time.Now,
	}
	if p.queueURL == "" || p.accessKey == "" || p.secretKey == "" {
		if logger != nil && p.queueURL != "" {
			logger.GetLogger("sqs").LogError("SQS producer disabled: AWS access key/secret not configured")
		}
		return p
	}
	p.fifo = strings.HasSuffix(p.queueURL, ".fifo")
	if p.region == "" {
		p.region = regionFromQueueURL(p.queueURL)
	}
	return p
}

func (p *Producer) disabled() bool {
	return p.queueURL == "" || p.accessKey == "" || p.secretKey == ""
}

// regionFromQueueURL extracts the region from an AWS queue URL host
// (sqs.<region>.amazonaws.com), defaulting to us-east-1 for custom
// endpoints such as LocalStack.
func regionFromQueueURL(queueURL string) string {
	host := ""
	if u, err := url.Parse(queueURL); err == nil {
		host = u.Hostname()
	}
	parts := strings.Split(host, ".")
	if len(parts) >= 4 && parts[0] == "sqs" && parts[2] == "amazonaws" {
		return parts[1]
	}
	return "us-east-1"
}

// Produce sends payload as one SQS message. userID (the instance id) is
// the FIFO group id and the InstanceId attribute; the event name is the
// suffix of queueName after the last ".".
func (p *Producer) Produce(queueName string, payload []byte, _ string, userID string) error {
	if p.disabled() {
		return errDisabled
	}
	event := queueName
	if i := strings.LastIndex(queueName, "."); i >= 0 {
		event = queueName[i+1:]
	}

	form := url.Values{}
	form.Set("Action", "SendMessage")
	form.Set("Version", "2012-11-05")
	form.Set("MessageBody", string(payload))
	attrs := []struct{ name, value string }{
		{"InstanceId", userID},
		{"QueueName", queueName},
		{"Event", event},
	}
	for i, a := range attrs {
		prefix := fmt.Sprintf("MessageAttribute.%d.", i+1)
		form.Set(prefix+"Name", a.name)
		form.Set(prefix+"Value.StringValue", a.value)
		form.Set(prefix+"Value.DataType", "String")
	}
	if p.fifo {
		form.Set("MessageGroupId", userID)
		sum := sha256.Sum256(payload)
		form.Set("MessageDeduplicationId", hex.EncodeToString(sum[:]))
	}
	body := []byte(form.Encode())

	req, err := http.NewRequest(http.MethodPost, p.queueURL, strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("sqs send: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	p.sign(req, body)

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("sqs send to %s: %w", queueName, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("sqs send to %s: status %d: %s", queueName, resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// CreateGlobalQueues is a no-op: the queue is provisioned outside WaMux.
func (p *Producer) CreateGlobalQueues() error { return nil }

// Close is a no-op: the producer holds no connection pool of its own.
func (p *Producer) Close() error { return nil }

// sign applies AWS Signature Version 4 to req for the sqs service.
func (p *Producer) sign(req *http.Request, body []byte) {
	now := p.now().UTC()
	dateStamp := now.Format("20060102")
	amzDate := now.Format("20060102T150405Z")

	payloadHash := sha256Hex(body)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	req.Header.Set("X-Amz-Date", amzDate)
	if p.sessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", p.sessionToken)
	}

	headers := map[string]string{
		"content-type":         req.Header.Get("Content-Type"),
		"host":                 req.URL.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if p.sessionToken != "" {
		headers["x-amz-security-token"] = p.sessionToken
	}
	var names []string
	for n := range headers {
		names = append(names, n)
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, n := range names {
		fmt.Fprintf(&canonicalHeaders, "%s:%s\n", n, headers[n])
	}
	signedHeaders := strings.Join(names, ";")

	canonicalURI := canonicalURIPath(req.URL.Path)
	canonicalRequest := strings.Join([]string{
		http.MethodPost,
		canonicalURI,
		"", // params are in the body (Query API)
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/sqs/aws4_request", dateStamp, p.region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := deriveSigningKey(p.secretKey, dateStamp, p.region)
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	auth := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		p.accessKey, scope, signedHeaders, signature)
	req.Header.Set("Authorization", auth)
}

func canonicalURIPath(path string) string {
	if path == "" {
		return "/"
	}
	segments := strings.Split(path, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return strings.Join(segments, "/")
}

func deriveSigningKey(secret, dateStamp, region string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "sqs")
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
