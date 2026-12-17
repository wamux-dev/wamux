// Package webhooksign implements HMAC-SHA256 signing of outbound webhook
// payloads and the AES-256-GCM encryption used to keep per-instance signing
// keys at rest.
//
// The legacy contract mirrors what most webhook consumers expect (and what
// WuzAPI ships): every HTTP webhook delivery carries an "x-hmac-signature" header
// holding the lowercase hex HMAC-SHA256 of the raw request body under a key
// that is private to the instance (or a process-global fallback). Consumers
// recompute the digest and compare it constant-time before trusting the body.
//
// Additively, deliveries also carry X-Wamux-Event-Id, X-Wamux-Timestamp and
// X-Wamux-Attempt and sign "<timestamp>.<eventId>.<attempt>.<rawBody>" with the
// same key in X-Wamux-Signature, binding the metadata to the exact body.
//
// The package is intentionally dependency-free so it can be unit-tested
// without a database or a running server.
package webhooksign

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// SignatureHeader is the request header carrying the hex HMAC-SHA256 of the
// body. HTTP header names are case-insensitive; this spelling matches the
// documented contract.
//
// It is the legacy signature kept unchanged for existing consumers. New
// consumers should verify EventSignatureHeader, which binds the event metadata
// headers to the exact request body.
const SignatureHeader = "x-hmac-signature"

// Event metadata and signature headers. Every delivery attempt carries the
// identity, timestamp and attempt; when a signing key is configured it also
// carries EventSignatureHeader over that metadata and the raw body.
const (
	// EventIDHeader identifies one logical event across all endpoints and
	// retries of that event. It is generated once per event, never per attempt.
	EventIDHeader = "X-Wamux-Event-Id"
	// TimestampHeader is the Unix timestamp in seconds of the current attempt.
	TimestampHeader = "X-Wamux-Timestamp"
	// AttemptHeader is the 1-based delivery attempt: 1 on the first send and
	// incremented for every retry.
	AttemptHeader = "X-Wamux-Attempt"
	// EventSignatureHeader is the lowercase hex HMAC-SHA256 of
	// "<timestamp>.<eventId>.<attempt>.<rawBody>" (see SignEvent).
	EventSignatureHeader = "X-Wamux-Signature"
)

// MinKeyLength is the shortest HMAC key the API accepts. 32 bytes (256 bits)
// matches the HMAC-SHA256 output size and gives a comfortable security margin.
// Keys longer than this are hashed down to the digest size internally.
const MinKeyLength = 32

// WebhookHMACDerivationLabel domain-separates the webhook-key encryption key
// derived from GLOBAL_API_KEY from any other use of that secret.
const WebhookHMACDerivationLabel = "wamux:webhook-hmac-encryption:v1:"

// DeriveWebhookHMACEncryptionKey builds the AES key that protects per-instance
// HMAC keys at rest. A dedicated secret wins; otherwise the global API key is
// domain-separated. This is the single source of truth for the server and the
// replay CLI.
func DeriveWebhookHMACEncryptionKey(secret, globalAPIKey string) ([]byte, error) {
	if strings.TrimSpace(secret) != "" {
		return DeriveEncryptionKey(secret)
	}
	if strings.TrimSpace(globalAPIKey) == "" {
		return nil, ErrEmptySecret
	}
	return DeriveEncryptionKey(WebhookHMACDerivationLabel + globalAPIKey)
}

// ErrEmptySecret is returned when DeriveEncryptionKey is handed nothing to
// derive from.
var ErrEmptySecret = errors.New("webhooksign: secret must not be empty")

// DeriveEncryptionKey turns an arbitrary-length secret into a 32-byte AES key.
// SHA-256 gives a fixed-size, uniformly distributed key for any input, so an
// operator can use a passphrase of any length (or a hex/base64 blob) and the
// same secret always yields the same key. This is a key-derivation step over a
// secret, not password storage: there is no verifier or salted hash to attack
// offline, and generated secrets are 256-bit random. A deliberately slow KDF
// would change every derived key and break ciphertext written by older builds.
func DeriveEncryptionKey(secret string) ([]byte, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, ErrEmptySecret
	}
	sum := sha256.Sum256([]byte(secret))
	return sum[:], nil
}

// NewEventID returns a random RFC 4122 version 4 UUID suitable as the stable
// identity of one logical event. Callers generate it once when the event is
// dispatched and keep it across endpoints, retries and dead-letter replay; it
// must never be regenerated per attempt.
func NewEventID() (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", fmt.Errorf("webhooksign: generate event id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// GenerateKey returns a new random key suitable for signing, rendered as a
// 64-character lowercase hex string (32 random bytes). It is what the API
// returns to an operator who asks the server to make one.
func GenerateKey() (string, error) {
	b := make([]byte, MinKeyLength)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", fmt.Errorf("webhooksign: generate key: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// Sign returns the lowercase hex HMAC-SHA256 of payload under key.
func Sign(key, payload []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify reports whether signature is the valid HMAC-SHA256 of payload under
// key. Comparison is constant-time; malformed (non-hex) signatures are
// rejected without leaking how far the comparison got.
func Verify(key, payload []byte, signature string) bool {
	provided, err := hex.DecodeString(strings.TrimSpace(signature))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(payload)
	return hmac.Equal(mac.Sum(nil), provided)
}

// EventSigningInput builds the exact byte string EventSignatureHeader signs:
// the decimal Unix timestamp, event id and decimal attempt joined by ".", then
// ".", followed by the raw request body verbatim:
//
//	<timestamp>.<eventId>.<attempt>.<rawBody>
//
// The body bytes are appended unchanged so consumers can verify against the
// request body they received.
func EventSigningInput(timestamp int64, eventID string, attempt int, body []byte) []byte {
	prefix := strconv.FormatInt(timestamp, 10) + "." + eventID + "." + strconv.Itoa(attempt) + "."
	out := make([]byte, 0, len(prefix)+len(body))
	out = append(out, prefix...)
	out = append(out, body...)
	return out
}

// SignEvent signs the metadata-bound event payload: HMAC-SHA256, lowercase hex,
// under key over EventSigningInput(timestamp, eventID, attempt, body). The
// metadata values must be the exact strings sent in EventIDHeader,
// TimestampHeader and AttemptHeader, and body the exact request body.
func SignEvent(key []byte, timestamp int64, eventID string, attempt int, body []byte) string {
	return Sign(key, EventSigningInput(timestamp, eventID, attempt, body))
}

// VerifyEvent reports whether signature is the valid EventSignatureHeader value
// for these metadata values and body under key. Comparison is constant-time.
func VerifyEvent(key []byte, timestamp int64, eventID string, attempt int, body []byte, signature string) bool {
	return Verify(key, EventSigningInput(timestamp, eventID, attempt, body), signature)
}

// Encrypt seals plaintext with AES-256-GCM and returns base64(nonce||ciphertext),
// which is safe to store in a text column. The random nonce is prepended so no
// separate nonce column is needed.
func Encrypt(encKey []byte, plaintext string) (string, error) {
	gcm, err := newGCM(encKey)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("webhooksign: read nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt reverses Encrypt. A wrong key or a tampered payload fails
// authentication rather than returning garbage.
func Decrypt(encKey []byte, encoded string) (string, error) {
	gcm, err := newGCM(encKey)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("webhooksign: decode ciphertext: %w", err)
	}
	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("webhooksign: ciphertext too short")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("webhooksign: decrypt: %w", err)
	}
	return string(plaintext), nil
}

func newGCM(encKey []byte) (cipher.AEAD, error) {
	if len(encKey) != 32 {
		return nil, fmt.Errorf("webhooksign: encryption key must be 32 bytes, got %d", len(encKey))
	}
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, fmt.Errorf("webhooksign: new cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("webhooksign: new gcm: %w", err)
	}
	return gcm, nil
}
