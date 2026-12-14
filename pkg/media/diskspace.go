package media

import (
	"errors"
	"fmt"
	"syscall"
)

// ErrInsufficientSpace means the spool filesystem cannot hold the media
// being spooled. Callers fail before copying starts instead of dying
// mid-copy with ENOSPC and a partial file.
var ErrInsufficientSpace = errors.New("insufficient disk space for media spool")

// spoolFloorBytes is the free space required when the spool size is
// unknown (chunked bodies, undeclared lengths): enough for a working set
// of concurrent spools, not a promise about the final size.
const spoolFloorBytes = 256 << 20

// EnsureFreeSpace reports whether dir's filesystem can hold needed bytes
// (the floor when needed <= 0). dir "" means the spool dir. A Statfs
// failure is not fatal: the check must never block uploads on a platform
// or filesystem where it cannot run.
func EnsureFreeSpace(dir string, needed int64) error {
	if dir == "" {
		dir = SpoolDir()
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return nil
	}
	if st.Bsize == 0 {
		return nil
	}
	free := int64(st.Bavail) * int64(st.Bsize)
	if st.Bavail > (1<<62)/uint64(st.Bsize) {
		free = 1 << 62
	}
	need := needed
	if need <= 0 {
		need = spoolFloorBytes
	}
	if free < need {
		return fmt.Errorf("%w: %d bytes free in %s, need ~%d", ErrInsufficientSpace, free, dir, need)
	}
	return nil
}
