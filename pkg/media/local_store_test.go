package media

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalStoreSaveOpenRemove(t *testing.T) {
	root := t.TempDir()
	if err := Configure(filepath.Join(root, "media")); err != nil {
		t.Fatalf("Configure: %v", err)
	}

	want := []byte("hello attachment")
	if err := Save("instance-1", "msg-1", want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !Exists("instance-1", "msg-1") {
		t.Fatalf("expected stored media to exist")
	}

	f, info, err := Open("instance-1", "msg-1")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f.Close()
	if info.Size() != int64(len(want)) {
		t.Fatalf("size = %d, want %d", info.Size(), len(want))
	}
	got, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("content = %q, want %q", got, want)
	}

	if err := Remove("instance-1", "msg-1"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if Exists("instance-1", "msg-1") {
		t.Fatalf("expected media to be removed")
	}
}

func TestLocalStoreAudioSidecar(t *testing.T) {
	root := t.TempDir()
	if err := Configure(filepath.Join(root, "media")); err != nil {
		t.Fatalf("Configure: %v", err)
	}

	if err := Save("instance-1", "msg-1", []byte("webp-bytes")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := SaveAudio("instance-1", "msg-1", []byte("ogg-bytes")); err != nil {
		t.Fatalf("SaveAudio: %v", err)
	}
	if AudioURLPath("msg-1") != "/chat/media/msg-1?audio=1" {
		t.Fatalf("AudioURLPath = %q", AudioURLPath("msg-1"))
	}

	f, info, err := OpenAudio("instance-1", "msg-1")
	if err != nil {
		t.Fatalf("OpenAudio: %v", err)
	}
	defer f.Close()
	if info.Size() != int64(len("ogg-bytes")) {
		t.Fatalf("audio size = %d", info.Size())
	}
	got, _ := io.ReadAll(f)
	if string(got) != "ogg-bytes" {
		t.Fatalf("audio content = %q", got)
	}

	// The image side is untouched by the audio save.
	img, _, err := Open("instance-1", "msg-1")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer img.Close()
	imgBytes, _ := io.ReadAll(img)
	if string(imgBytes) != "webp-bytes" {
		t.Fatalf("image content = %q, want webp-bytes", imgBytes)
	}

	if err := Remove("instance-1", "msg-1"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, _, err := OpenAudio("instance-1", "msg-1"); err == nil {
		t.Fatal("audio sidecar survived Remove")
	}
}

func TestLocalStoreRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	if err := Configure(filepath.Join(root, "media")); err != nil {
		t.Fatalf("Configure: %v", err)
	}

	if err := Save("../escape", "msg", []byte("x")); err == nil {
		t.Fatalf("expected traversal in instance id to be rejected")
	}
	if err := Save("instance", "../escape", []byte("x")); err == nil {
		t.Fatalf("expected traversal in message id to be rejected")
	}

	// The escape path must not have been created.
	if _, err := os.Stat(filepath.Join(root, "escape")); err == nil {
		t.Fatalf("traversal wrote outside the store root")
	}
}

func TestOpenMissingFile(t *testing.T) {
	root := t.TempDir()
	if err := Configure(filepath.Join(root, "media")); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if _, _, err := Open("instance", "missing"); err == nil {
		t.Fatalf("expected an error for a missing file")
	}
}

func TestURLPath(t *testing.T) {
	if got := URLPath("abc123"); got != "/chat/media/abc123" {
		t.Fatalf("URLPath = %q", got)
	}
}

// Adopt is what keeps a large file out of memory, so it must land exactly where
// Open looks.
func TestAdoptMovesTempFileIntoPlace(t *testing.T) {
	if err := Configure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(resetStore)

	file, err := CreateTemp()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("video bytes"); err != nil {
		t.Fatal(err)
	}
	file.Close()

	if err := Adopt("inst", "msg", file.Name()); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	opened, info, err := Open("inst", "msg")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer opened.Close()
	if info.Size() != int64(len("video bytes")) {
		t.Fatalf("size = %d", info.Size())
	}
	if _, err := os.Stat(file.Name()); !os.IsNotExist(err) {
		t.Fatal("temp file still exists after Adopt")
	}
}

func TestAdoptRejectsTraversal(t *testing.T) {
	if err := Configure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(resetStore)

	file, err := CreateTemp()
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	if err := Adopt("inst", "../escape", file.Name()); err == nil {
		t.Fatal("expected a traversal id to be refused")
	}
}

func TestRemoveOlderThanKeepsRecentFiles(t *testing.T) {
	if err := Configure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(resetStore)

	if err := Save("inst", "old", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := Save("inst", "new", []byte("x")); err != nil {
		t.Fatal(err)
	}
	stale, err := CreateTemp() // a crash left this behind
	if err != nil {
		t.Fatal(err)
	}
	stale.Close()

	past := time.Now().Add(-48 * time.Hour)
	old, _, err := Open("inst", "old")
	if err != nil {
		t.Fatal(err)
	}
	old.Close()
	if err := os.Chtimes(old.Name(), past, past); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(stale.Name(), past, past); err != nil {
		t.Fatal(err)
	}

	removed, err := RemoveOlderThan(time.Now().Add(-24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if removed != 2 {
		t.Fatalf("removed %d, want 2", removed)
	}
	if Exists("inst", "old") || !Exists("inst", "new") {
		t.Fatalf("old=%v new=%v", Exists("inst", "old"), Exists("inst", "new"))
	}
}

func TestRemoveInstanceDeletesOnlyThatInstance(t *testing.T) {
	if err := Configure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(resetStore)

	if err := Save("gone", "m", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := Save("kept", "m", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := RemoveInstance("gone"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveInstance(".."); err != nil {
		t.Fatal(err)
	}
	if Exists("gone", "m") || !Exists("kept", "m") {
		t.Fatalf("gone=%v kept=%v", Exists("gone", "m"), Exists("kept", "m"))
	}
}

func resetStore() {
	mu.Lock()
	store = nil
	tempDirOverride = ""
	mu.Unlock()
}

func TestSaveFromStoresAndLeavesNoTempFile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "media")
	if err := Configure(root); err != nil {
		t.Fatalf("Configure: %v", err)
	}

	if err := SaveFrom("instance-1", "big", strings.NewReader("large file")); err != nil {
		t.Fatalf("SaveFrom: %v", err)
	}

	f, info, err := Open("instance-1", "big")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f.Close()
	if info.Size() != int64(len("large file")) {
		t.Errorf("size = %d", info.Size())
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("disk error") }

func TestSaveFromCleansUpAfterAFailure(t *testing.T) {
	root := filepath.Join(t.TempDir(), "media")
	if err := Configure(root); err != nil {
		t.Fatalf("Configure: %v", err)
	}

	if err := SaveFrom("instance-1", "big", failingReader{}); err == nil {
		t.Fatal("want an error")
	}

	if Exists("instance-1", "big") {
		t.Error("stored a partial file")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("left behind: %v", entries)
	}
}

func TestAdoptRejectsTempPathOutsideRoot(t *testing.T) {
	if err := Configure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(resetStore)

	outside, err := os.CreateTemp("", "wamux-outside-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(outside.Name())
	outside.Close()

	if err := Adopt("inst", "msg", outside.Name()); err == nil {
		t.Fatal("Adopt accepted a temp file from outside the store root")
	}
	if _, err := os.Stat(outside.Name()); err != nil {
		t.Fatal("Adopt moved a file it should have refused")
	}
}

func TestSaveNewNeverReplaces(t *testing.T) {
	root := t.TempDir()
	if err := Configure(filepath.Join(root, "media")); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if err := SaveNew("inst", "msg", []byte("first")); err != nil {
		t.Fatalf("SaveNew: %v", err)
	}
	if err := SaveNew("inst", "msg", []byte("second")); !errors.Is(err, ErrExists) {
		t.Fatalf("second SaveNew err = %v, want ErrExists", err)
	}

	temp, err := CreateTemp()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = temp.WriteString("streamed")
	temp.Close()
	if err := AdoptNew("inst", "msg", temp.Name()); !errors.Is(err, ErrExists) {
		t.Fatalf("AdoptNew over existing err = %v, want ErrExists", err)
	}
	os.Remove(temp.Name())

	f, _, err := Open("inst", "msg")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, _ := io.ReadAll(f)
	if string(got) != "first" {
		t.Fatalf("stored file replaced: %q", got)
	}

	// AdoptNew into a free slot moves the temp file in.
	temp2, _ := CreateTemp()
	_, _ = temp2.WriteString("fresh")
	temp2.Close()
	if err := AdoptNew("inst", "msg2", temp2.Name()); err != nil {
		t.Fatalf("AdoptNew: %v", err)
	}
	if _, err := os.Stat(temp2.Name()); !os.IsNotExist(err) {
		t.Fatalf("temp file left behind: %v", err)
	}
	if !Exists("inst", "msg2") {
		t.Fatal("adopted file missing")
	}
}

func TestMessageIDCannotNameCompanionFile(t *testing.T) {
	root := t.TempDir()
	if err := Configure(filepath.Join(root, "media")); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	for _, id := range []string{"X" + AudioSuffix, "X" + previewSuffix} {
		if err := Save("inst", id, []byte("x")); err == nil {
			t.Errorf("Save accepted companion-file id %q", id)
		}
	}
}

func TestObjectNameIsScopedAndStable(t *testing.T) {
	a := ObjectName("inst-1", "chat|in|alice", "ABC", ".jpg")
	if a != ObjectName("inst-1", "chat|in|alice", "ABC", ".jpg") {
		t.Fatalf("the same message got two keys")
	}
	if !strings.HasPrefix(a, "inst-1_ABC_") || !strings.HasSuffix(a, ".jpg") {
		t.Fatalf("unexpected name %q", a)
	}
	for _, other := range []string{
		ObjectName("inst-2", "chat|in|alice", "ABC", ".jpg"),
		ObjectName("inst-1", "chat|in|mallory", "ABC", ".jpg"),
		ObjectName("inst-1", "chat|out|alice", "ABC", ".jpg"),
	} {
		if other == a {
			t.Fatalf("another tenant or author shares %q", a)
		}
	}
	evil := ObjectName("inst", "x", "../../x/y", "_../../etc/passwd")
	if strings.Contains(evil, "/") || strings.Contains(evil, "..") {
		t.Fatalf("unsafe name %q", evil)
	}
}

// WAMUX_MEDIA_TMPDIR must drive every spool/work temp file, including the
// pattern-based work files used by conversions, and clearing it must fall back
// to the store root.
func TestSetTempDirOverridesSpoolDir(t *testing.T) {
	root := t.TempDir()
	if err := Configure(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(resetStore)

	override := filepath.Join(t.TempDir(), "spool")
	if err := SetTempDir(override); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = SetTempDir("") })

	if got := SpoolDir(); got != override {
		t.Fatalf("SpoolDir = %q, want %q", got, override)
	}

	f, err := CreateTemp()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if filepath.Dir(f.Name()) != override {
		t.Fatalf("CreateTemp wrote to %q, want %q", filepath.Dir(f.Name()), override)
	}

	w, err := CreateTempPattern("wamux-video-out-*.mp4")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(w.Name())
	defer w.Close()
	if filepath.Dir(w.Name()) != override {
		t.Fatalf("CreateTempPattern wrote to %q, want %q", filepath.Dir(w.Name()), override)
	}
	if !strings.HasPrefix(filepath.Base(w.Name()), "wamux-video-out-") {
		t.Fatalf("pattern ignored: %q", w.Name())
	}

	if err := SetTempDir(""); err != nil {
		t.Fatal(err)
	}
	if got := SpoolDir(); got != root {
		t.Fatalf("cleared SpoolDir = %q, want store root %q", got, root)
	}
}
