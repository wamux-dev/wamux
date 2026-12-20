package logger

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/wamux-dev/wamux/pkg/config"
)

func testLogger(t *testing.T, instanceId string) (*Logger, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{LogDirectory: dir, LogMaxSize: 100, LogMaxBackups: 1, LogMaxAge: 1}
	l := newLogger(instanceId, cfg)
	t.Cleanup(func() { _ = l.Close() })
	return l, filepath.Join(dir, instanceId, "instance.log")
}

func readLines(t *testing.T, path string) []LogEntry {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open log: %v", err)
	}
	defer f.Close()

	var entries []LogEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e LogEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("invalid JSON log line %q: %v", line, err)
		}
		entries = append(entries, e)
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan log: %v", err)
	}
	return entries
}

// Flush must make every line written before it visible in the file.
func TestLoggerFlushPersistsAllLines(t *testing.T) {
	l, path := testLogger(t, "11111111-1111-1111-1111-111111111111")

	const n = 500
	for i := 0; i < n; i++ {
		l.LogInfo("line %d", i)
	}
	l.Flush()

	entries := readLines(t, path)
	if len(entries) != n {
		t.Fatalf("expected %d lines after flush, got %d", n, len(entries))
	}
	if entries[0].Level != "INFO" || entries[0].InstanceId == "" {
		t.Fatalf("unexpected first entry: %+v", entries[0])
	}
}

func TestLogOutputSelectsFileConsoleOrBoth(t *testing.T) {
	previous := consoleOutput
	t.Cleanup(func() { consoleOutput = previous })

	for _, tc := range []struct {
		mode        string
		wantFile    bool
		wantConsole bool
	}{
		{"", true, false},
		{"file", true, false},
		{"console", false, true},
		{"both", true, true},
		{"bogus", true, false},
	} {
		t.Run("mode="+tc.mode, func(t *testing.T) {
			var buf bytes.Buffer
			consoleOutput = &buf
			dir := t.TempDir()
			cfg := &config.Config{
				LogDirectory: dir, LogOutput: tc.mode,
				LogMaxSize: 100, LogMaxBackups: 1, LogMaxAge: 1,
			}
			logger := newLogger("output-mode", cfg)
			logger.LogInfo("hello %s", tc.mode)
			logger.Flush()
			_ = logger.Close()

			path := filepath.Join(dir, "output-mode", "instance.log")
			_, err := os.Stat(path)
			fileExists := err == nil
			if fileExists != tc.wantFile {
				t.Fatalf("mode %q: file exists = %v, want %v (err=%v)", tc.mode, fileExists, tc.wantFile, err)
			}
			if (buf.Len() > 0) != tc.wantConsole {
				t.Fatalf("mode %q: console bytes = %d, want output=%v", tc.mode, buf.Len(), tc.wantConsole)
			}
			if tc.wantFile {
				entries := readLines(t, path)
				if len(entries) != 1 || entries[0].Message != "hello "+tc.mode {
					t.Fatalf("mode %q: file entries = %+v", tc.mode, entries)
				}
			}
			if tc.wantConsole {
				var entry LogEntry
				if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
					t.Fatalf("mode %q: console output is not a JSON log line: %q: %v", tc.mode, buf.String(), err)
				}
				if entry.Message != "hello "+tc.mode || entry.InstanceId != "output-mode" {
					t.Fatalf("mode %q: console entry = %+v", tc.mode, entry)
				}
			}
		})
	}
}

// Concurrent logging must not lose or corrupt lines.
func TestLoggerConcurrentNoLoss(t *testing.T) {
	l, path := testLogger(t, "22222222-2222-2222-2222-222222222222")

	const goroutines = 16
	const perGoroutine = 200

	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < perGoroutine; i++ {
				l.LogInfo("g%d line %d", g, i)
			}
		}(g)
	}
	wg.Wait()
	l.Flush()

	entries := readLines(t, path)
	if len(entries) != goroutines*perGoroutine {
		t.Fatalf("expected %d lines, got %d", goroutines*perGoroutine, len(entries))
	}
}

// Close must flush whatever is still queued.
func TestLoggerCloseFlushes(t *testing.T) {
	l, path := testLogger(t, "33333333-3333-3333-3333-333333333333")

	for i := 0; i < 100; i++ {
		l.LogInfo("line %d", i)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	entries := readLines(t, path)
	if len(entries) != 100 {
		t.Fatalf("expected 100 lines after close, got %d", len(entries))
	}
}

// Manager.Flush for an instance that never logged must not create a logger or
// panic.
func TestLoggerManagerRemoveLoggerReleasesIt(t *testing.T) {
	dir := t.TempDir()
	lm := NewLoggerManager(&config.Config{LogDirectory: dir, LogMaxSize: 100, LogMaxBackups: 1, LogMaxAge: 1})
	l := lm.GetLogger("removed")
	l.LogInfo("hello")
	l.Flush()

	lm.RemoveLogger("removed")
	if !l.closed.Load() {
		t.Fatal("RemoveLogger left the writer open")
	}
	if got := lm.GetLogger("removed"); got != discardLogger {
		t.Fatal("a deleted instance recreated a logger")
	}
	lm.AllowLogger("removed")
	fresh := lm.GetLogger("removed")
	t.Cleanup(func() { _ = fresh.Close() })
	if fresh == l || fresh == discardLogger {
		t.Fatal("AllowLogger did not permit a new writer")
	}
}

func TestLoggerManagerFlushUnknownInstance(t *testing.T) {
	lm := NewLoggerManager(&config.Config{LogDirectory: t.TempDir()})
	lm.Flush("does-not-exist")
}

// An id that is not a single directory name must not create a log file outside
// LogDirectory (or anywhere at all).
func TestLoggerManagerRejectsTraversalID(t *testing.T) {
	dir := t.TempDir()
	lm := NewLoggerManager(&config.Config{LogDirectory: dir, LogMaxSize: 100, LogMaxBackups: 1, LogMaxAge: 1})

	for _, id := range []string{"../escape", "a/b", `a\b`, "..", ".", ""} {
		if got := lm.GetLogger(id); got != discardLogger {
			t.Errorf("GetLogger(%q) did not reject an unsafe id", id)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil {
		t.Fatalf("ReadDir: %v", err)
	} else if len(entries) != 0 {
		t.Fatalf("unsafe ids created %d directories under the log root", len(entries))
	}
}
