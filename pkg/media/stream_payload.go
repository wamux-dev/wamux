package media

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"os"
)

// Base64Placeholder is the JSON-safe token event builders put in a media
// payload's base64 field. SpoolBase64JSON replaces it with the streamed base64
// encoding of the media bytes so the payload never holds the giant string.
const Base64Placeholder = "__WAMUX_BASE64_STREAM__"

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// SpoolBase64JSON writes raw JSON to a temp spool file, replacing the base64
// field placeholder with the standard base64 of src streamed in chunks. The
// field is matched as {"base64":"<placeholder>"} so user text that happens to
// contain the placeholder cannot capture the replacement. prefix/suffix bytes
// (including the surrounding JSON quotes) come from raw, so the result is valid
// JSON with identical structure to embedding the encoded string. Returns the
// temp path and total size; the caller owns the file (delete it once delivered).
func SpoolBase64JSON(raw []byte, placeholder string, src io.Reader) (path string, size int64, err error) {
	if placeholder == "" {
		return "", 0, errors.New("media: empty base64 placeholder")
	}
	const fieldPrefix = `"base64":"`
	needle := []byte(fieldPrefix + placeholder)
	idx := -1
	if pos := bytes.Index(raw, needle); pos >= 0 {
		idx = pos + len(fieldPrefix)
	} else if pos := bytes.Index(raw, []byte(placeholder)); pos >= 0 {
		// Fallback for callers using a JSON field with another name.
		idx = pos
	}
	if idx < 0 {
		return "", 0, errors.New("media: base64 placeholder not found in payload")
	}
	f, err := CreateTempPattern("wamux-webhook-*.json")
	if err != nil {
		return "", 0, err
	}
	name := f.Name()
	cleanup := func(e error) (string, int64, error) {
		f.Close()
		os.Remove(name)
		return "", 0, e
	}
	cw := &countingWriter{w: f}
	if _, err := cw.Write(raw[:idx]); err != nil {
		return cleanup(err)
	}
	enc := base64.NewEncoder(base64.StdEncoding, cw)
	if _, err := io.Copy(enc, src); err != nil {
		_ = enc.Close()
		return cleanup(err)
	}
	if err := enc.Close(); err != nil {
		return cleanup(err)
	}
	if _, err := cw.Write(raw[idx+len(placeholder):]); err != nil {
		return cleanup(err)
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", 0, err
	}
	return name, cw.n, nil
}
