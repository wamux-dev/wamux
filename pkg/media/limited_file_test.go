package media

import (
	"errors"
	"os"
	"testing"
)

func TestLimitedFileRejectsOversizedWrites(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "limited-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	limited := NewLimitedFile(f, 4)
	if _, err := limited.Write([]byte("abcd")); err != nil {
		t.Fatalf("write within limit: %v", err)
	}
	if _, err := limited.Write([]byte("e")); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("write past limit error = %v", err)
	}
	if !limited.Exceeded() {
		t.Fatal("Exceeded should be true")
	}
	if err := limited.Truncate(10); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("truncate past limit error = %v", err)
	}
	if _, err := limited.WriteAt([]byte("ab"), 3); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("writeat past limit error = %v", err)
	}
	if got, _ := os.ReadFile(f.Name()); string(got) != "abcd" {
		t.Fatalf("file = %q, want abcd", got)
	}
}
