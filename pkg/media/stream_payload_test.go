package media

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestSpoolBase64JSONReplacesPlaceholderWithStreamedEncoding(t *testing.T) {
	if err := SetTempDir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = SetTempDir("") })

	src := bytes.Repeat([]byte{1, 2, 3, 4}, 1024)
	// The caption deliberately contains the placeholder before the base64 field:
	// replacement must target the base64 field, not the user's caption text.
	raw := []byte(`{"event":"Message","data":{"Message":{"caption":"` + Base64Placeholder + `","base64":"` + Base64Placeholder + `"}}}`)
	path, size, err := SpoolBase64JSON(raw, Base64Placeholder, bytes.NewReader(src))
	if err != nil {
		t.Fatalf("SpoolBase64JSON: %v", err)
	}
	defer os.Remove(path)

	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() != size || size <= int64(len(raw)) {
		t.Fatalf("size = %d, stat = %d, want > template %d", size, st.Size(), len(raw))
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), `"base64":"`+Base64Placeholder+`"`) {
		t.Fatal("placeholder left in the base64 field of spooled payload")
	}
	var parsed struct {
		Event string `json:"event"`
		Data  struct {
			Message struct {
				Base64  string `json:"base64"`
				Caption string `json:"caption"`
			} `json:"Message"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("spooled payload is not valid JSON: %v", err)
	}
	if parsed.Event != "Message" || parsed.Data.Message.Caption != Base64Placeholder {
		t.Fatalf("parsed = %+v", parsed)
	}
	decoded, err := base64.StdEncoding.DecodeString(parsed.Data.Message.Base64)
	if err != nil || !bytes.Equal(decoded, src) {
		t.Fatalf("base64 round trip failed: len=%d err=%v", len(decoded), err)
	}
}

func TestSpoolBase64JSONErrors(t *testing.T) {
	if _, _, err := SpoolBase64JSON([]byte(`{"base64":"none"}`), Base64Placeholder, strings.NewReader("x")); err == nil {
		t.Fatal("missing placeholder accepted")
	}
	if _, _, err := SpoolBase64JSON([]byte(Base64Placeholder), "", strings.NewReader("x")); err == nil {
		t.Fatal("empty placeholder accepted")
	}
}
