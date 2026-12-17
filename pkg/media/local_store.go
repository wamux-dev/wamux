// Package media stores message attachments on local disk so the manager can
// preview them without an object store (MinIO/S3).
//
// Files live under <dataDir>/media/<instanceId>/<messageId>. The store is
// process-wide and configured once at startup; when it is not configured (or a
// save fails) callers simply fall back to the previous behaviour (base64 or a
// type placeholder in the UI).
package media

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	mu    sync.RWMutex
	store *LocalStore
	// tempDirOverride is the optional spool/work directory set at boot from
	// WAMUX_MEDIA_TMPDIR. Empty means fall back to the store root, then the
	// OS temp dir.
	tempDirOverride string
)

// ErrNotConfigured is returned when Configure was never called.
var ErrNotConfigured = errors.New("media store not configured")

// LocalStore writes attachment bytes under a root directory.
type LocalStore struct {
	root string
}

// Configure initialises the process-wide store rooted at root. It is safe to
// call once at startup.
func Configure(root string) error {
	if err := os.MkdirAll(root, 0o751); err != nil {
		return err
	}
	mu.Lock()
	store = &LocalStore{root: root}
	mu.Unlock()
	return nil
}

// SetTempDir sets the process-wide directory for media spool and work temp
// files (WAMUX_MEDIA_TMPDIR), overriding the store root and the OS temp dir for
// every CreateTemp/CreateTempPattern caller. An empty dir clears the override.
// The directory is created when missing; a bad path is a boot error rather
// than a surprise at the first upload.
func SetTempDir(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		mu.Lock()
		tempDirOverride = ""
		mu.Unlock()
		return nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(abs, 0o751); err != nil {
		return err
	}
	mu.Lock()
	tempDirOverride = abs
	mu.Unlock()
	return nil
}

func spoolOverride() string {
	mu.RLock()
	defer mu.RUnlock()
	return tempDirOverride
}

func current() *LocalStore {
	mu.RLock()
	defer mu.RUnlock()
	return store
}

// safeName rejects path separators and traversal, so a crafted id cannot escape
// the store root.
func safeName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	return !strings.ContainsAny(name, `/\`)
}

// messagePath builds the one path every read/write of a message's media goes
// through. Ids must be single path components; the resolved path is then
// checked to be inside the store root. Both checks are deliberately explicit
// so static analysis can follow them.
func messagePath(s *LocalStore, instanceID, messageID string) (string, error) {
	for _, part := range []string{instanceID, messageID} {
		if part == "" || part == "." || part == ".." ||
			strings.Contains(part, "/") || strings.Contains(part, "\\") || strings.Contains(part, "..") {
			return "", errors.New("invalid media id")
		}
	}
	// Message ids come from the sender. An id ending in a companion-file suffix
	// would name another message's sticker audio or PDF preview ("X.audio" is
	// X's audio), letting a stranger overwrite or serve it.
	if strings.HasSuffix(messageID, AudioSuffix) || strings.HasSuffix(messageID, previewSuffix) {
		return "", errors.New("invalid media id")
	}
	root, err := filepath.Abs(s.root)
	if err != nil {
		return "", err
	}
	path, err := filepath.Abs(filepath.Join(root, instanceID, messageID))
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(path, root+string(os.PathSeparator)) {
		return "", errors.New("invalid media id")
	}
	return path, nil
}

// URLPath is the authenticated API path that serves a stored message's media.
func URLPath(messageID string) string {
	return "/chat/media/" + messageID
}

// AudioSuffix marks the clip embedded in a sticker-with-sound message. The
// sticker image keeps the plain message path; the audio lives beside it,
// like the PDF preview sidecar.
const AudioSuffix = ".audio"

// AudioURLPath is the API path serving a sticker's embedded audio.
func AudioURLPath(messageID string) string {
	return URLPath(messageID) + "?audio=1"
}

// SaveAudio stores the audio clip embedded in a sticker message.
func SaveAudio(instanceID, messageID string, data []byte) error {
	s := current()
	if s == nil {
		return ErrNotConfigured
	}
	path, err := messagePath(s, instanceID, messageID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o751); err != nil {
		return err
	}
	return os.WriteFile(path+AudioSuffix, data, 0o640)
}

// OpenAudio returns a sticker message's embedded audio clip.
func OpenAudio(instanceID, messageID string) (*os.File, fs.FileInfo, error) {
	s := current()
	if s == nil {
		return nil, nil, ErrNotConfigured
	}
	path, err := messagePath(s, instanceID, messageID)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(path + AudioSuffix)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

// Save writes data for one message. Overwrites any existing file.
func Save(instanceID, messageID string, data []byte) error {
	s := current()
	if s == nil {
		return ErrNotConfigured
	}
	path, err := messagePath(s, instanceID, messageID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o751); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o640)
}

// Open returns the stored file for one message plus its stat info.
func Open(instanceID, messageID string) (*os.File, fs.FileInfo, error) {
	s := current()
	if s == nil {
		return nil, nil, ErrNotConfigured
	}
	path, err := messagePath(s, instanceID, messageID)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

// Exists reports whether a message's media is stored.
func Exists(instanceID, messageID string) bool {
	s := current()
	if s == nil {
		return false
	}
	path, err := messagePath(s, instanceID, messageID)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// Remove deletes a message's stored media, if present.
func Remove(instanceID, messageID string) error {
	s := current()
	if s == nil {
		return nil
	}
	path, err := messagePath(s, instanceID, messageID)
	if err != nil {
		return nil
	}
	_ = os.Remove(path + previewSuffix) // Most files never had one.
	_ = os.Remove(path + AudioSuffix)
	err = os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Configured reports whether the store is active.
func Configured() bool {
	return current() != nil
}

// tempPattern names in-progress downloads, directly under the store root so that
// Adopt is a rename on the same filesystem.
const tempPattern = ".incoming-*"

// SpoolDir is the directory CreateTemp writes to: the WAMUX_MEDIA_TMPDIR
// override when set, else the store root when a local store is configured,
// else the OS temp dir.
func SpoolDir() string {
	if dir := spoolOverride(); dir != "" {
		return dir
	}
	if s := current(); s != nil {
		return s.root
	}
	return os.TempDir()
}

// CreateTemp opens a file to download into, named with the .incoming- pattern.
func CreateTemp() (*os.File, error) {
	return CreateTempPattern(tempPattern)
}

// CreateTempPattern opens a temporary work file in SpoolDir with the given
// pattern (for example "wamux-video-out-*.mp4"). Every media spool and work
// file goes through here so WAMUX_MEDIA_TMPDIR controls all of them.
func CreateTempPattern(pattern string) (*os.File, error) {
	dir := SpoolDir()
	// Recreate the root if it was removed externally (or by a test TempDir
	// cleanup) instead of failing every spool with ENOENT.
	if err := os.MkdirAll(dir, 0o751); err != nil {
		return nil, err
	}
	return os.CreateTemp(dir, pattern)
}

// WriteTempBytes spools data into a new temp file in SpoolDir and returns the
// file rewound to the start. Callers own closing and removing it. It lets
// callers that only hold bytes use reader-based uploads (StoreReader).
func WriteTempBytes(data []byte) (*os.File, error) {
	f, err := CreateTempPattern("wamux-spool-*")
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(data); err != nil {
		name := f.Name()
		f.Close()
		os.Remove(name)
		return nil, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		name := f.Name()
		f.Close()
		os.Remove(name)
		return nil, err
	}
	return f, nil
}

// EncodeBase64String encodes data to a standard base64 string with a single
// string allocation (strings.Builder.String does not copy). It replaces
// base64.StdEncoding.EncodeToString on the webhook media path, which allocated
// both the encoded byte slice and the string copy.
func EncodeBase64String(data []byte) string {
	var b strings.Builder
	b.Grow(base64.StdEncoding.EncodedLen(len(data)))
	enc := base64.NewEncoder(base64.StdEncoding, &b)
	_, _ = enc.Write(data)
	_ = enc.Close()
	return b.String()
}

// RemoveStaleTemps deletes crash-orphaned spool files (CreateTemp's temps)
// last modified before cutoff. It only looks one level deep: stored media
// lives in per-instance subdirectories and is never touched here
// (retention owns those). Dirs default to the spool dir (os.TempDir when no
// store is configured) plus any extras; empty entries are skipped and a
// missing dir is not an error.
func RemoveStaleTemps(cutoff time.Time, dirs ...string) (int, error) {
	roots := []string{}
	seen := map[string]bool{}
	add := func(d string) {
		if d == "" {
			return
		}
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		if !seen[abs] {
			seen[abs] = true
			roots = append(roots, abs)
		}
	}
	add(SpoolDir())
	for _, d := range dirs {
		add(d)
	}

	prefix := strings.TrimSuffix(tempPattern, "*")
	removed := 0
	var firstErr error
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			if firstErr == nil && !errors.Is(err, fs.ErrNotExist) {
				firstErr = err
			}
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasPrefix(e.Name(), prefix) {
				continue
			}
			info, err := e.Info()
			if err != nil || !info.ModTime().Before(cutoff) {
				continue
			}
			if err := os.Remove(filepath.Join(root, e.Name())); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			removed++
		}
	}
	return removed, firstErr
}

// SaveFrom stores a file too large to hold in memory.
func SaveFrom(instanceID, messageID string, r io.Reader) error {
	if current() == nil {
		return ErrNotConfigured
	}
	temp, err := CreateTemp()
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name()) // A no-op once Adopt has moved it.
	defer temp.Close()
	if _, err := io.Copy(temp, r); err != nil {
		return err
	}
	return Adopt(instanceID, messageID, temp.Name())
}

// Adopt moves a file made by CreateTemp into place as a message's media. The bytes
// never pass through memory, which is the point: Save needs them all at once.
func Adopt(instanceID, messageID, tempPath string) error {
	s := current()
	if s == nil {
		return ErrNotConfigured
	}
	path, err := messagePath(s, instanceID, messageID)
	if err != nil {
		return err
	}
	// tempPath is supplied by SaveFrom, but Adopt is exported: never let a
	// caller rename an arbitrary file into the store as a message.
	absRoot, err := filepath.Abs(s.root)
	if err != nil {
		return err
	}
	absTemp, err := filepath.Abs(tempPath)
	if err != nil {
		return err
	}
	if filepath.Dir(absTemp) != absRoot || !strings.HasPrefix(absTemp, absRoot+string(os.PathSeparator)) {
		return errors.New("invalid temp path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o751); err != nil {
		return err
	}
	if err := os.Chmod(absTemp, 0o640); err != nil {
		return err
	}
	return os.Rename(absTemp, path)
}

// RemoveInstance deletes everything stored for one instance.
func RemoveInstance(instanceID string) error {
	s := current()
	if s == nil || !safeName(instanceID) {
		return nil
	}
	return os.RemoveAll(filepath.Join(s.root, instanceID))
}

// RemoveOlderThan deletes stored files last modified before cutoff and returns how
// many went. That covers temp files a crash left behind. It keeps going past a
// file it cannot remove and reports the first error.
func RemoveOlderThan(cutoff time.Time) (int, error) {
	s := current()
	if s == nil {
		return 0, nil
	}

	removed := 0
	var firstErr error
	err := filepath.WalkDir(s.root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if firstErr == nil {
				firstErr = walkErr
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.ModTime().Before(cutoff) {
			return nil
		}
		if err := os.Remove(path); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return nil
		}
		removed++
		return nil
	})
	if firstErr == nil {
		firstErr = err
	}
	return removed, firstErr
}

// ErrExists is returned by SaveNew and AdoptNew when the message already has a
// stored file.
var ErrExists = fs.ErrExist

// SaveNew is Save for inbound media: it never replaces a file that is already
// stored. A message id is chosen by the sender, so anyone who saw an id (every
// group member does) could otherwise resend it and swap the stored file.
func SaveNew(instanceID, messageID string, data []byte) error {
	s := current()
	if s == nil {
		return ErrNotConfigured
	}
	path, err := messagePath(s, instanceID, messageID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o751); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

// AdoptNew is Adopt for inbound media: the temp file is linked into place only
// if the message has no stored file yet (link fails on an existing name, where
// rename would replace it). The temp file is removed either way.
func AdoptNew(instanceID, messageID, tempPath string) error {
	s := current()
	if s == nil {
		return ErrNotConfigured
	}
	path, err := messagePath(s, instanceID, messageID)
	if err != nil {
		return err
	}
	absRoot, err := filepath.Abs(s.root)
	if err != nil {
		return err
	}
	absTemp, err := filepath.Abs(tempPath)
	if err != nil {
		return err
	}
	if filepath.Dir(absTemp) != absRoot || !strings.HasPrefix(absTemp, absRoot+string(os.PathSeparator)) {
		return errors.New("invalid temp path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o751); err != nil {
		return err
	}
	if err := os.Chmod(absTemp, 0o640); err != nil {
		return err
	}
	if err := os.Link(absTemp, path); err != nil {
		if errors.Is(err, os.ErrExist) {
			// A stored file already exists: this temp copy is redundant.
			// Remove it (the comment above promises removal either way)
			// instead of leaking one spool file per replay.
			_ = os.Remove(absTemp)
		}
		return err
	}
	return os.Remove(absTemp)
}

// ObjectName is the object-store key for one message's media. The global bucket
// is shared by every instance, and message ids (and document file names) come
// from the sender, so the key carries the instance and a hash of author: who
// wrote the message (chat, direction and sender), as the caller knows it. Another
// tenant, or a stranger reusing an id, gets a different key and can never
// replace the object. The key is the same every time the same message is
// stored, so a redelivery overwrites its own object instead of orphaning it.
// Only [A-Za-z0-9._-] survive from the inputs, so a key never gains a folder.
func ObjectName(instanceID, author, messageID, suffix string) string {
	name := objectSafe(instanceID) + "_" + objectSafe(messageID)
	if author != "" {
		sum := sha256.Sum256([]byte(author))
		name += "_" + hex.EncodeToString(sum[:8])
	}
	return name + objectSafe(suffix)
}

func objectSafe(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return strings.ReplaceAll(b.String(), "..", "__")
}
