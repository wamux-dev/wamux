package media

import (
	"errors"
	"io"
	"os"
)

// ErrFileTooLarge is returned by LimitedFile when a download tries to write
// beyond its configured byte limit.
var ErrFileTooLarge = errors.New("media exceeds the size limit")

// LimitedFile wraps an *os.File and rejects writes past a hard size limit. It
// satisfies whatsmeow's File interface so download clients can stream straight
// to disk without first buffering an oversized attachment in memory.
type LimitedFile struct {
	*os.File
	limit    int64
	exceeded bool
}

// NewLimitedFile returns a LimitedFile over file. A non-positive limit leaves
// writes unbounded.
func NewLimitedFile(file *os.File, limit int64) *LimitedFile {
	if file == nil {
		return nil
	}
	return &LimitedFile{File: file, limit: limit}
}

// Exceeded reports whether a write was rejected because of the limit.
func (l *LimitedFile) Exceeded() bool {
	return l != nil && l.exceeded
}

func (l *LimitedFile) check(offset, length int64) error {
	if l.limit <= 0 {
		return nil
	}
	if offset < 0 || length > l.limit || offset > l.limit-length {
		l.exceeded = true
		return ErrFileTooLarge
	}
	return nil
}

// Write checks the current file offset before writing.
func (l *LimitedFile) Write(p []byte) (int, error) {
	if l.limit > 0 {
		offset, err := l.File.Seek(0, io.SeekCurrent)
		if err != nil {
			return 0, err
		}
		if err := l.check(offset, int64(len(p))); err != nil {
			return 0, err
		}
	}
	return l.File.Write(p)
}

// WriteAt checks an explicit offset before writing.
func (l *LimitedFile) WriteAt(p []byte, off int64) (int, error) {
	if err := l.check(off, int64(len(p))); err != nil {
		return 0, err
	}
	return l.File.WriteAt(p, off)
}

// Truncate rejects enlarging the file past the limit.
func (l *LimitedFile) Truncate(size int64) error {
	if l.limit > 0 && size > l.limit {
		l.exceeded = true
		return ErrFileTooLarge
	}
	return l.File.Truncate(size)
}
