package webhooksign

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestDeriveEncryptionKeyIsStableAndFixedSize(t *testing.T) {
	a, err := DeriveEncryptionKey("some operator secret")
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	b, err := DeriveEncryptionKey("some operator secret")
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(a) != 32 {
		t.Fatalf("key length = %d, want 32", len(a))
	}
	if string(a) != string(b) {
		t.Fatal("derivation is not deterministic")
	}

	other, _ := DeriveEncryptionKey("some other secret")
	if string(a) == string(other) {
		t.Fatal("different secrets produced the same key")
	}
}

func TestDeriveEncryptionKeyRejectsEmpty(t *testing.T) {
	if _, err := DeriveEncryptionKey(""); err == nil {
		t.Fatal("expected an error for an empty secret")
	}
	if _, err := DeriveEncryptionKey("   "); err == nil {
		t.Fatal("expected an error for a blank secret")
	}
}

func TestGenerateKeyLengthAndUniqueness(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 16; i++ {
		key, err := GenerateKey()
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		if len(key) != 2*MinKeyLength {
			t.Fatalf("key %q has length %d, want %d", key, len(key), 2*MinKeyLength)
		}
		if seen[key] {
			t.Fatalf("duplicate key generated: %q", key)
		}
		seen[key] = true
	}
}

// Sign must match a hand-rolled HMAC-SHA256, because that is exactly what every
// consumer computes when verifying the header.
func TestSignMatchesStdlibHMAC(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	payload := []byte(`{"event":"Message","data":{"id":"abc"}}`)

	mac := hmac.New(sha256.New, key)
	mac.Write(payload)
	want := hex.EncodeToString(mac.Sum(nil))

	got := Sign(key, payload)
	if got != want {
		t.Fatalf("Sign = %s, want %s", got, want)
	}
	if !Verify(key, payload, got) {
		t.Fatal("Verify rejected a valid signature")
	}
}

func TestVerifyRejectsWrongKeyTamperingAndGarbage(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	payload := []byte(`{"event":"Message"}`)
	sig := Sign(key, payload)

	if Verify([]byte("different-key-different-key-000"), payload, sig) {
		t.Fatal("signature verified under the wrong key")
	}
	if Verify(key, []byte(`{"event":"Tampered"}`), sig) {
		t.Fatal("signature verified over tampered payload")
	}
	if Verify(key, payload, "not-hex") {
		t.Fatal("malformed signature was accepted")
	}
	// The header is trimmed before decoding, so surrounding whitespace is OK.
	if !Verify(key, payload, "  "+sig+"\n") {
		t.Fatal("signature with surrounding whitespace was rejected")
	}
}

// SignEvent must sign the documented dot-joined metadata prefix plus the exact
// raw body, and keep the legacy body-only signature unchanged.
func TestEventSignatureMatchesDocumentedConcatenation(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	const timestamp int64 = 1760000000
	const eventID = "evt-123"
	const attempt = 2
	payload := []byte("{\"event\":\"Message\",\"data\":{\"conversation\":\"olá\"}}")

	input := EventSigningInput(timestamp, eventID, attempt, payload)
	wantInput := append([]byte("1760000000.evt-123.2."), payload...)
	if string(input) != string(wantInput) {
		t.Fatalf("EventSigningInput = %q, want %q", input, wantInput)
	}

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("1760000000.evt-123.2."))
	mac.Write(payload)
	want := hex.EncodeToString(mac.Sum(nil))

	got := SignEvent(key, timestamp, eventID, attempt, payload)
	if got != want {
		t.Fatalf("SignEvent = %s, want %s", got, want)
	}
	if got != strings.ToLower(got) || len(got) != 64 {
		t.Fatalf("signature %q is not 64 lowercase hex characters", got)
	}
	if !VerifyEvent(key, timestamp, eventID, attempt, payload, got) {
		t.Fatal("VerifyEvent rejected its own signature")
	}
	// Whitespace around the header value is tolerated like the legacy verifier.
	if !VerifyEvent(key, timestamp, eventID, attempt, payload, "  "+got+"\n") {
		t.Fatal("VerifyEvent rejected a whitespace-padded signature")
	}

	// Every bound input matters: metadata tampering and body tampering fail.
	if VerifyEvent(key, timestamp+1, eventID, attempt, payload, got) {
		t.Fatal("signature verified under a different timestamp")
	}
	if VerifyEvent(key, timestamp, eventID+"x", attempt, payload, got) {
		t.Fatal("signature verified under a different event id")
	}
	if VerifyEvent(key, timestamp, eventID, attempt+1, payload, got) {
		t.Fatal("signature verified under a different attempt")
	}
	if VerifyEvent(key, timestamp, eventID, attempt, append(payload, ' '), got) {
		t.Fatal("signature verified over a different body")
	}
	if VerifyEvent([]byte("different-key-different-key-000"), timestamp, eventID, attempt, payload, got) {
		t.Fatal("signature verified under a different key")
	}
	if VerifyEvent(key, timestamp, eventID, attempt, payload, "not-hex") {
		t.Fatal("malformed signature was accepted")
	}

	// The legacy signature is still the HMAC of the body alone.
	legacy := Sign(key, payload)
	if legacy == got {
		t.Fatal("event signature unexpectedly matched the body-only signature")
	}
	if !Verify(key, payload, legacy) {
		t.Fatal("legacy body-only signature no longer verifies")
	}
}

func TestEventSigningInputPreservesRawBodyBytes(t *testing.T) {
	body := []byte("line1\r\n.\x00\xffbody")
	input := EventSigningInput(42, "id.with.dots", 7, body)
	if len(input) != len("42.id.with.dots.7.")+len(body) {
		t.Fatalf("input length changed: %d", len(input))
	}
	if !bytes.HasSuffix(input, body) {
		t.Fatalf("raw body bytes were altered: %q", input)
	}
	if string(input[:len(input)-len(body)]) != "42.id.with.dots.7." {
		t.Fatalf("prefix = %q", input[:len(input)-len(body)])
	}
}

func TestNewEventIDIsUUIDv4AndUnique(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 32; i++ {
		id, err := NewEventID()
		if err != nil {
			t.Fatalf("NewEventID: %v", err)
		}
		if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
			t.Fatalf("event id %q is not a UUID", id)
		}
		if id[14] != '4' {
			t.Fatalf("event id %q is not version 4", id)
		}
		if !strings.ContainsRune("89ab", rune(id[19])) {
			t.Fatalf("event id %q has invalid variant", id)
		}
		if _, err := hex.DecodeString(strings.ReplaceAll(id, "-", "")); err != nil {
			t.Fatalf("event id %q is not hex: %v", id, err)
		}
		if seen[id] {
			t.Fatalf("duplicate event id %q", id)
		}
		seen[id] = true
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	encKey, _ := DeriveEncryptionKey("unit-test-encryption-secret")
	plaintext := "a-per-instance-signing-key-that-is-32+chars"

	sealed, err := Encrypt(encKey, plaintext)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if sealed == plaintext || strings.Contains(sealed, plaintext) {
		t.Fatal("ciphertext contains the plaintext")
	}

	got, err := Decrypt(encKey, sealed)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got != plaintext {
		t.Fatalf("round trip = %q, want %q", got, plaintext)
	}
}

func TestEncryptUsesRandomNonce(t *testing.T) {
	encKey, _ := DeriveEncryptionKey("unit-test-encryption-secret")
	first, _ := Encrypt(encKey, "same plaintext")
	second, _ := Encrypt(encKey, "same plaintext")
	if first == second {
		t.Fatal("two encryptions produced identical ciphertext (nonce reuse)")
	}
}

func TestDecryptFailsWithWrongKeyOrTamperedCiphertext(t *testing.T) {
	encKey, _ := DeriveEncryptionKey("unit-test-encryption-secret")
	otherKey, _ := DeriveEncryptionKey("a-completely-different-secret")
	sealed, _ := Encrypt(encKey, "secret-value")

	if _, err := Decrypt(otherKey, sealed); err == nil {
		t.Fatal("decrypt succeeded with the wrong key")
	}

	tampered := []byte(sealed)
	tampered[len(tampered)-2] ^= 0x01
	if _, err := Decrypt(encKey, string(tampered)); err == nil {
		t.Fatal("decrypt succeeded on tampered ciphertext")
	}

	if _, err := Decrypt(encKey, "short"); err == nil {
		t.Fatal("decrypt succeeded on truncated ciphertext")
	}
	if _, err := Decrypt(encKey, "!!!not base64!!!"); err == nil {
		t.Fatal("decrypt succeeded on non-base64 input")
	}
}

func TestEncryptRejectsWrongKeySize(t *testing.T) {
	if _, err := Encrypt([]byte("too-short"), "x"); err == nil {
		t.Fatal("expected an error for a non-32-byte key")
	}
}
