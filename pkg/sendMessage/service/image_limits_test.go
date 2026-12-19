package send_service

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"testing"

	localmedia "github.com/wamux-dev/wamux/pkg/media"
)

// hugePNGHeader builds a PNG signature + IHDR with attacker-chosen dimensions
// and no pixel data: enough for image.DecodeConfig and for the pre-decode guard.
func hugePNGHeader(width, height uint32) []byte {
	sig := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], width)
	binary.BigEndian.PutUint32(ihdr[4:8], height)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // RGB
	chunkTypeAndData := append([]byte("IHDR"), ihdr...)
	out := append([]byte{}, sig...)
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], 13)
	out = append(out, lenBuf[:]...)
	out = append(out, chunkTypeAndData...)
	var crcBuf [4]byte
	binary.BigEndian.PutUint32(crcBuf[:], crc32.ChecksumIEEE(chunkTypeAndData))
	out = append(out, crcBuf[:]...)
	return out
}

func TestImageDecodeGuardsRejectHugeDimensions(t *testing.T) {
	img := hugePNGHeader(100000, 100000)
	if _, err := convertBytesToWebP(img); !errors.Is(err, localmedia.ErrImageTooLarge) {
		t.Fatalf("convertBytesToWebP err = %v, want ErrImageTooLarge", err)
	}
	if thumb := makeJPEGThumbnail(img, 72); thumb != nil {
		t.Fatalf("makeJPEGThumbnail returned %d bytes for huge image, want nil", len(thumb))
	}
}
