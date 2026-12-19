package media

import "testing"

func TestValidateImageDimensions(t *testing.T) {
	if err := ValidateImageDimensions(4000, 3000); err != nil {
		t.Fatalf("normal image rejected: %v", err)
	}
	for _, tc := range []struct {
		w, h int
	}{
		{0, 100}, {-1, 100}, {100, 0},
		{MaxDecodeImageDimension + 1, 1},
		{1, MaxDecodeImageDimension + 1},
		{10000, 10000}, // 100 MP > 25 MP
	} {
		if err := ValidateImageDimensions(tc.w, tc.h); err != ErrImageTooLarge {
			t.Fatalf("ValidateImageDimensions(%d,%d) = %v, want ErrImageTooLarge", tc.w, tc.h, err)
		}
	}
}
