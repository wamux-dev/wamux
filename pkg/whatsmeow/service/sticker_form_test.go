package whatsmeow_service

import (
	"bytes"
	"image"
	"testing"

	"github.com/chai2010/webp"
)

func TestStickerStoredFormKeepsAnimatedWebP(t *testing.T) {
	animated := append([]byte("RIFF\x10\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00ANIM"), make([]byte, 32)...)

	out, ext, mime, fellBack := stickerStoredForm(animated, false)
	if !bytes.Equal(out, animated) || ext != ".webp" || mime != "image/webp" || fellBack {
		t.Fatalf("animated by bytes: ext=%q mime=%q fellBack=%v", ext, mime, fellBack)
	}

	out, ext, mime, fellBack = stickerStoredForm([]byte("not-a-webp"), true)
	if string(out) != "not-a-webp" || ext != ".webp" || mime != "image/webp" || fellBack {
		t.Fatalf("animated by flag: ext=%q mime=%q fellBack=%v", ext, mime, fellBack)
	}
}

func TestStickerStoredFormConvertsStaticWebPToPNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var webpBuf bytes.Buffer
	if err := webp.Encode(&webpBuf, img, &webp.Options{Lossless: true}); err != nil {
		t.Fatalf("encode static webp: %v", err)
	}

	out, ext, mime, fellBack := stickerStoredForm(webpBuf.Bytes(), false)
	if ext != ".png" || mime != "image/png" || fellBack {
		t.Fatalf("static: ext=%q mime=%q fellBack=%v", ext, mime, fellBack)
	}
	pngMagic := []byte{0x89, 'P', 'N', 'G'}
	if !bytes.HasPrefix(out, pngMagic) {
		t.Fatalf("converted bytes are not PNG: %x", out[:4])
	}
}

func TestStickerStoredFormFallsBackOnGarbage(t *testing.T) {
	out, ext, mime, fellBack := stickerStoredForm([]byte("garbage"), false)
	if string(out) != "garbage" || ext != ".webp" || mime != "image/webp" || !fellBack {
		t.Fatalf("garbage: ext=%q mime=%q fellBack=%v", ext, mime, fellBack)
	}
}
