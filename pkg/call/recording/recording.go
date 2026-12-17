// Package recording stores a 1:1 call's media on disk: a mono 16 kHz PCM16 WAV
// mixing the peer's audio (inbound) with the local bridge's audio (outbound),
// plus raw H.264 Annex-B access units from the peer's video. Recording is
// opt-in (CALL_RECORDING_ENABLED) and files live under the configured
// recordings directory; operators are responsible for consent and retention.
package recording

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	sampleRate    = 16000
	numChannels   = 1
	bitsPerSample = 16
	wavHeaderSize = 44
	// Per-call size caps so a runaway/long call cannot fill the disk.
	MaxAudioBytes = 512 << 20
	MaxVideoBytes = 1024 << 20
)

// ErrInvalidID is returned when an instance or call id is unsafe as a path
// component.
var ErrInvalidID = errors.New("invalid recording id")

// Info describes one recording. File names are base names inside the instance's
// recordings directory (never absolute server paths).
type Info struct {
	ID              string    `json:"id"`
	CallID          string    `json:"callId"`
	InstanceID      string    `json:"instanceId"`
	StartedAt       time.Time `json:"startedAt"`
	EndedAt         time.Time `json:"endedAt,omitempty"`
	DurationSeconds float64   `json:"durationSeconds"`
	AudioBytes      int64     `json:"audioBytes"`
	VideoBytes      int64     `json:"videoBytes"`
	AudioFile       string    `json:"audioFile"`
	VideoFile       string    `json:"videoFile,omitempty"`
}

// Recorder is an active recording. All methods are safe for concurrent use;
// writes after Close are ignored.
type Recorder struct {
	mu         sync.Mutex
	info       Info
	audioFile  *os.File
	videoFile  *os.File
	audioPath  string
	videoPath  string
	inBuf      []byte
	outBuf     []byte
	audioPCM   int64
	videoBytes int64
	closed     bool
}

func safeComponent(s string) bool {
	if s == "" || s == "." || s == ".." || strings.Contains(s, "..") {
		return false
	}
	return !strings.ContainsAny(s, `/\`)
}

// New creates a WAV + H.264 recorder under dir/<instanceID>/.
func New(dir, instanceID, callID string) (*Recorder, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("recording directory not configured")
	}
	if !safeComponent(instanceID) || !safeComponent(callID) {
		return nil, ErrInvalidID
	}
	instanceDir := filepath.Join(dir, instanceID)
	if err := os.MkdirAll(instanceDir, 0o750); err != nil {
		return nil, err
	}
	base := fmt.Sprintf("%s-%d", callID, time.Now().UnixNano())
	audioPath := filepath.Join(instanceDir, base+".wav")
	videoPath := filepath.Join(instanceDir, base+".h264")

	audioFile, err := os.OpenFile(audioPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o640)
	if err != nil {
		return nil, err
	}
	header := make([]byte, wavHeaderSize)
	writeWAVHeader(header, 0)
	if _, err := audioFile.Write(header); err != nil {
		audioFile.Close()
		os.Remove(audioPath)
		return nil, err
	}
	videoFile, err := os.OpenFile(videoPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		audioFile.Close()
		os.Remove(audioPath)
		return nil, err
	}
	started := time.Now()
	return &Recorder{
		info: Info{
			ID:         base,
			CallID:     callID,
			InstanceID: instanceID,
			StartedAt:  started,
			AudioFile:  filepath.Base(audioPath),
			VideoFile:  filepath.Base(videoPath),
		},
		audioFile: audioFile,
		videoFile: videoFile,
		audioPath: audioPath,
		videoPath: videoPath,
	}, nil
}

// WriteInbound appends the peer's PCM16LE mono 16 kHz audio and mixes it with
// any pending outbound audio.
func (r *Recorder) WriteInbound(pcm []byte) error {
	return r.writeAudio(true, pcm)
}

// WriteOutbound appends the local bridge's PCM16LE mono 16 kHz audio and mixes
// it with any pending inbound audio.
func (r *Recorder) WriteOutbound(pcm []byte) error {
	return r.writeAudio(false, pcm)
}

func (r *Recorder) writeAudio(inbound bool, pcm []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.audioFile == nil || len(pcm) < 2 {
		return nil
	}
	// PCM16 samples are two bytes; ignore a trailing odd byte.
	if len(pcm)%2 == 1 {
		pcm = pcm[:len(pcm)-1]
	}
	if inbound {
		r.inBuf = append(r.inBuf, pcm...)
	} else {
		r.outBuf = append(r.outBuf, pcm...)
	}
	return r.mixLocked(false)
}

// maxUnmatchedAudioBytes bounds how far one side may run ahead with no audio
// from the other before it is mixed with silence (1 second at 16 kHz mono).
const maxUnmatchedAudioBytes = sampleRate * 2

// mixLocked pairs inbound and outbound samples and writes the clipped sum to
// the WAV data section. It waits briefly for both sides so a normal call mixes
// peer + local audio; if one side runs a second ahead (one-way audio, muted
// mic, no bridge) that side is paired with silence so memory stays bounded.
// flush drains everything remaining (used on Close).
func (r *Recorder) mixLocked(flush bool) error {
	for {
		inLen, outLen := len(r.inBuf), len(r.outBuf)
		if inLen < 2 && outLen < 2 {
			return nil
		}
		var takeIn, takeOut int
		switch {
		case inLen >= 2 && outLen >= 2:
			n := inLen
			if outLen < n {
				n = outLen
			}
			n -= n % 2
			takeIn, takeOut = n, n
		case flush:
			takeIn, takeOut = inLen-inLen%2, outLen-outLen%2
		case inLen >= maxUnmatchedAudioBytes:
			takeIn = inLen - inLen%2
		case outLen >= maxUnmatchedAudioBytes:
			takeOut = outLen - outLen%2
		default:
			return nil
		}
		n := takeIn
		if takeOut > n {
			n = takeOut
		}
		if n < 2 {
			return nil
		}
		if r.audioPCM >= MaxAudioBytes {
			r.inBuf = nil
			r.outBuf = nil
			return nil
		}
		remaining := int(MaxAudioBytes - r.audioPCM)
		if remaining < n {
			n = remaining - remaining%2
		}
		if n < 2 {
			r.inBuf = nil
			r.outBuf = nil
			return nil
		}
		buf := make([]byte, n)
		for off := 0; off < n; off += 2 {
			var a, b int16
			if takeIn > 0 && off < takeIn {
				a = int16(binary.LittleEndian.Uint16(r.inBuf[off : off+2]))
			}
			if takeOut > 0 && off < takeOut {
				b = int16(binary.LittleEndian.Uint16(r.outBuf[off : off+2]))
			}
			sum := int32(a) + int32(b)
			if sum > 32767 {
				sum = 32767
			} else if sum < -32768 {
				sum = -32768
			}
			binary.LittleEndian.PutUint16(buf[off:off+2], uint16(int16(sum)))
		}
		if _, err := r.audioFile.Write(buf); err != nil {
			return err
		}
		r.audioPCM += int64(n)
		consumeIn := takeIn
		if consumeIn > n {
			consumeIn = n - n%2
		}
		consumeOut := takeOut
		if consumeOut > n {
			consumeOut = n - n%2
		}
		r.inBuf = r.inBuf[consumeIn:]
		r.outBuf = r.outBuf[consumeOut:]
	}
}

// WriteVideo appends one Annex-B H.264 access unit.
func (r *Recorder) WriteVideo(au []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.videoFile == nil || len(au) == 0 {
		return nil
	}
	if r.videoBytes >= MaxVideoBytes {
		return nil
	}
	n, err := r.videoFile.Write(au)
	r.videoBytes += int64(n)
	return err
}

// Info returns a snapshot of the recording metadata.
func (r *Recorder) Info() Info {
	r.mu.Lock()
	defer r.mu.Unlock()
	info := r.info
	info.AudioBytes = r.audioPCM
	info.VideoBytes = r.videoBytes
	if r.closed {
		return info
	}
	info.DurationSeconds = time.Since(info.StartedAt).Seconds()
	return info
}

// Close finalizes the WAV header, closes both files and returns the metadata.
// Calling Close more than once is safe and returns the same metadata.
func (r *Recorder) Close() (Info, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		info := r.info
		info.AudioBytes = r.audioPCM
		info.VideoBytes = r.videoBytes
		return info, nil
	}
	r.closed = true
	var errs []error

	if r.audioFile != nil {
		if err := r.mixLocked(true); err != nil {
			errs = append(errs, err)
		}
		header := make([]byte, wavHeaderSize)
		writeWAVHeader(header, r.audioPCM)
		if _, err := r.audioFile.WriteAt(header, 0); err != nil {
			errs = append(errs, err)
		}
		if err := r.audioFile.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if r.videoFile != nil {
		if err := r.videoFile.Close(); err != nil {
			errs = append(errs, err)
		}
		if r.videoBytes == 0 {
			_ = os.Remove(r.videoPath)
			r.info.VideoFile = ""
		}
	}
	r.info.EndedAt = time.Now()
	r.info.DurationSeconds = r.info.EndedAt.Sub(r.info.StartedAt).Seconds()
	r.info.AudioBytes = r.audioPCM
	r.info.VideoBytes = r.videoBytes
	return r.info, errors.Join(errs...)
}

// writeWAVHeader fills a canonical 44-byte PCM WAV header for mono 16-bit
// 16 kHz audio with dataBytes of PCM samples.
func writeWAVHeader(h []byte, dataBytes int64) {
	byteRate := uint32(sampleRate * numChannels * bitsPerSample / 8)
	blockAlign := uint16(numChannels * bitsPerSample / 8)
	dataLen := uint32(dataBytes)
	if dataBytes > int64(^uint32(0)-36) {
		dataLen = ^uint32(0) - 36
	}
	copy(h[0:4], "RIFF")
	binary.LittleEndian.PutUint32(h[4:8], 36+dataLen)
	copy(h[8:12], "WAVE")
	copy(h[12:16], "fmt ")
	binary.LittleEndian.PutUint32(h[16:20], 16) // PCM fmt chunk size
	binary.LittleEndian.PutUint16(h[20:22], 1)  // PCM format
	binary.LittleEndian.PutUint16(h[22:24], numChannels)
	binary.LittleEndian.PutUint32(h[24:28], sampleRate)
	binary.LittleEndian.PutUint32(h[28:32], byteRate)
	binary.LittleEndian.PutUint16(h[32:34], blockAlign)
	binary.LittleEndian.PutUint16(h[34:36], bitsPerSample)
	copy(h[36:40], "data")
	binary.LittleEndian.PutUint32(h[40:44], dataLen)
}
