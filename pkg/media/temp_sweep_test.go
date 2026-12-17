package media

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEnsureFreeSpace(t *testing.T) {
	dir := t.TempDir()

	if err := EnsureFreeSpace(dir, 1); err != nil {
		t.Fatalf("1 byte needed: %v, want nil", err)
	}
	if err := EnsureFreeSpace(dir, 1<<62); !errors.Is(err, ErrInsufficientSpace) {
		t.Fatalf("huge needed: %v, want ErrInsufficientSpace", err)
	}
	// A dir Statfs cannot read must not block uploads.
	if err := EnsureFreeSpace(filepath.Join(dir, "missing"), 1); err != nil {
		t.Fatalf("missing dir: %v, want nil", err)
	}
}

func TestRemoveStaleTempsOnlyRemovesOldTopLevelTemps(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	old := now.Add(-48 * time.Hour)

	write := func(name string, mod time.Time) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o751); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o640); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
		return path
	}

	staleTemp := write(".incoming-123456", old)
	freshTemp := write(".incoming-789012", now)
	staleWebhookSpool := write("wamux-webhook-987654.json", old)
	freshWebhookSpool := write("wamux-webhook-112233.json", now)
	staleOther := write("keep.txt", old)
	storedMedia := write(filepath.Join("inst-1", "msg1.jpg"), old)

	removed, err := RemoveStaleTemps(now.Add(-24*time.Hour), dir, "", filepath.Join(dir, "missing"))
	if err != nil {
		t.Fatalf("RemoveStaleTemps: %v", err)
	}
	if removed != 2 {
		t.Fatalf("removed = %d, want 2", removed)
	}
	for path, want := range map[string]bool{
		staleTemp:         false,
		freshTemp:         true,
		staleWebhookSpool: false,
		freshWebhookSpool: true,
		staleOther:        true,
		storedMedia:       true,
	} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Fatalf("%s exists=%v, want exists=%v (err %v)", path, err == nil, want, err)
		}
	}
}
