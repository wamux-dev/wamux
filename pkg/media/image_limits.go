package media

import "errors"

// Image decode safety limits. Image headers are attacker-controlled (an
// inbound sticker or an outbound upload), and Go's decoders allocate a full
// pixel buffer from the declared dimensions: a tiny compressed file can
// otherwise request gigabytes and get the process OOM-killed.
const (
	MaxDecodeImagePixels    = 25_000_000 // ~100 MiB RGBA at 4 bytes/pixel
	MaxDecodeImageDimension = 16_384
)

// ErrImageTooLarge is returned when an image's declared dimensions exceed the
// decode safety limits.
var ErrImageTooLarge = errors.New("image dimensions exceed decode safety limits")

// ValidateImageDimensions checks width/height from an image header before the
// caller runs a full pixel decode.
func ValidateImageDimensions(width, height int) error {
	if width <= 0 || height <= 0 {
		return ErrImageTooLarge
	}
	if width > MaxDecodeImageDimension || height > MaxDecodeImageDimension {
		return ErrImageTooLarge
	}
	// int64 multiplication avoids overflow on 32-bit builds and hostile values.
	if int64(width)*int64(height) > MaxDecodeImagePixels {
		return ErrImageTooLarge
	}
	return nil
}
