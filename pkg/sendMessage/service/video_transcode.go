package send_service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	localmedia "github.com/wamux-dev/wamux/pkg/media"
)

// videoCodecs is the subset of an ffprobe result that decides whether a video
// is already acceptable to WhatsApp as MP4 (H.264 video, AAC audio when
// present). Videos with any other codec need transcoding.
type videoCodecs struct {
	Video    string
	VideoPix string
	Audio    string
	HasVideo bool
	HasAudio bool
}

func (c videoCodecs) compatible() bool {
	if !c.HasVideo || c.Video != "h264" {
		return false
	}
	// WhatsApp clients are happiest with 8-bit 4:2:0 H.264. Other profiles
	// (e.g. yuv422p/yuv444p/10-bit) are decoded inconsistently on phones.
	if c.VideoPix != "" && c.VideoPix != "yuv420p" && c.VideoPix != "yuvj420p" {
		return false
	}
	return !c.HasAudio || c.Audio == "aac"
}

// probeVideoCodecsFile asks ffprobe for the first video and audio stream of a
// file. It returns ok=false when ffprobe is unavailable or the file cannot be
// probed, matching probeVideo's best-effort contract.
func probeVideoCodecsFile(path string) (videoCodecs, bool) {
	if ffprobeBin == "" || path == "" {
		return videoCodecs{}, false
	}
	cmd, cancel := mediaCommand(mediaThumbnailTimeout, ffprobeBin,
		"-v", "error",
		"-show_entries", "stream=codec_type,codec_name,pix_fmt",
		"-of", "json",
		path,
	)
	defer cancel()
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return videoCodecs{}, false
	}
	var parsed struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			PixFmt    string `json:"pix_fmt"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return videoCodecs{}, false
	}
	var codecs videoCodecs
	for _, stream := range parsed.Streams {
		switch stream.CodecType {
		case "video":
			if !codecs.HasVideo {
				codecs.HasVideo = true
				codecs.Video = stream.CodecName
				codecs.VideoPix = stream.PixFmt
			}
		case "audio":
			if !codecs.HasAudio {
				codecs.HasAudio = true
				codecs.Audio = stream.CodecName
			}
		}
	}
	return codecs, codecs.HasVideo
}

// probeVideoCodecs probes an in-memory file. The bytes go to a temp file
// because MP4/MOV need a seekable input.
func probeVideoCodecs(data []byte) (videoCodecs, bool) {
	if ffprobeBin == "" || len(data) == 0 {
		return videoCodecs{}, false
	}
	var codecs videoCodecs
	var ok bool
	if err := withTempBytes("wamux-vcodec-*", data, func(path string) error {
		codecs, ok = probeVideoCodecsFile(path)
		return nil
	}); err != nil {
		return videoCodecs{}, false
	}
	return codecs, ok
}

// videoNeedsTranscodeBytes reports whether an in-memory video has to be
// converted to H.264/AAC MP4. Any non-MP4 video needs conversion. An MP4 is
// only probed when ffprobe is available; when the probe fails the existing
// behaviour is kept (send the bytes as given) so a missing tool never turns a
// previously accepted upload into a failure.
func videoNeedsTranscodeBytes(data []byte, mimeType string) bool {
	if mimeType != "video/mp4" {
		return true
	}
	if ffprobeBin == "" {
		return false
	}
	codecs, ok := probeVideoCodecs(data)
	if !ok {
		return false
	}
	return !codecs.compatible()
}

// videoNeedsTranscodeFile is the file-based equivalent used by the streaming
// path, which must not read the whole video into memory.
func videoNeedsTranscodeFile(path, mimeType string) bool {
	if mimeType != "video/mp4" {
		return true
	}
	if ffprobeBin == "" {
		return false
	}
	codecs, ok := probeVideoCodecsFile(path)
	if !ok {
		return false
	}
	return !codecs.compatible()
}

// videoTranscodeArgs builds the ffmpeg conversion to a broadly compatible MP4:
// H.264 (yuv420p, even dimensions) plus AAC audio when the input has audio.
// Kept separate so tests can pin the codec/output contract without invoking
// ffmpeg.
func videoTranscodeArgs(inPath, outPath string) []string {
	return []string{
		"-v", "error",
		"-y",
		"-i", inPath,
		"-map", "0:v:0",
		"-map", "0:a:0?",
		"-sn", "-dn",
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", "23",
		"-pix_fmt", "yuv420p",
		"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2",
		"-c:a", "aac",
		"-b:a", "128k",
		"-movflags", "+faststart",
		outPath,
	}
}

// runVideoTranscode runs ffmpeg over files already created by the caller.
// The caller is responsible for the media semaphore (acquireMedia) and for
// cleaning up the output file on error.
func runVideoTranscode(inPath, outPath string) error {
	if ffmpegBin == "" {
		return fmt.Errorf("ffmpeg is required to convert video but was not found")
	}
	cmd, cancel := mediaCommand(mediaConvertTimeout, ffmpegBin, videoTranscodeArgs(inPath, outPath)...)
	defer cancel()
	out, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if len(detail) > 2048 {
			detail = detail[:2048] + "..."
		}
		if detail == "" {
			return fmt.Errorf("failed to transcode video to MP4 (H.264/AAC): %v", err)
		}
		return fmt.Errorf("failed to transcode video to MP4 (H.264/AAC): %s", detail)
	}
	return nil
}

// convertVideoBytesToMP4 transcodes an in-memory video to MP4 H.264/AAC. The
// input and output are handled as temp files so ffmpeg's muxer gets seekable
// files and memory stays bounded by the input slice the caller already holds.
func convertVideoBytesToMP4(fileData []byte, maxBytes int64) ([]byte, error) {
	if ffmpegBin == "" {
		return nil, fmt.Errorf("ffmpeg is required to convert video but was not found")
	}
	var converted []byte
	err := withTempBytes("wamux-video-in-*", fileData, func(inPath string) error {
		out, err := localmedia.CreateTempPattern("wamux-video-out-*.mp4")
		if err != nil {
			return err
		}
		outPath := out.Name()
		if cerr := out.Close(); cerr != nil {
			os.Remove(outPath)
			return cerr
		}
		defer os.Remove(outPath)
		if err := runVideoTranscode(inPath, outPath); err != nil {
			return err
		}
		info, err := os.Stat(outPath)
		if err != nil {
			return err
		}
		if info.Size() == 0 {
			return errors.New("failed to transcode video to MP4: empty output")
		}
		if maxBytes > 0 && info.Size() > maxBytes {
			return ErrMediaTooLarge
		}
		data, err := os.ReadFile(outPath)
		if err != nil {
			return err
		}
		if len(data) == 0 {
			return errors.New("failed to transcode video to MP4: empty output")
		}
		converted = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	return converted, nil
}

// convertVideoFileToMP4 transcodes a spooled video into a new temp file and
// returns it open at position 0. The caller must close and remove the returned
// file. Only one media conversion slot is held at a time (WAMUX_MEDIA_CONCURRENCY).
func convertVideoFileToMP4(inPath string, maxBytes int64) (*os.File, error) {
	if ffmpegBin == "" {
		return nil, fmt.Errorf("ffmpeg is required to convert video but was not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	release, err := acquireMedia(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	out, err := localmedia.CreateTempPattern("wamux-video-out-*.mp4")
	if err != nil {
		return nil, err
	}
	outPath := out.Name()
	if cerr := out.Close(); cerr != nil {
		os.Remove(outPath)
		return nil, cerr
	}
	if err := runVideoTranscode(inPath, outPath); err != nil {
		os.Remove(outPath)
		return nil, err
	}
	info, err := os.Stat(outPath)
	if err != nil {
		os.Remove(outPath)
		return nil, err
	}
	if info.Size() == 0 {
		os.Remove(outPath)
		return nil, errors.New("failed to transcode video to MP4: empty output")
	}
	if maxBytes > 0 && info.Size() > maxBytes {
		os.Remove(outPath)
		return nil, ErrMediaTooLarge
	}
	file, err := os.Open(outPath)
	if err != nil {
		os.Remove(outPath)
		return nil, err
	}
	return file, nil
}

// convertEnabled reports whether the caller left automatic conversion on. A
// missing flag defaults to true, preserving the historical behaviour.
func (m *MediaStruct) convertEnabled() bool {
	return m == nil || m.Convert == nil || *m.Convert
}

// maxUploadBytes returns the configured upload cap, falling back to the
// documented default when the service was built without a config.
func (s *sendService) maxUploadBytes() int64 {
	if s != nil && s.config != nil && s.config.MaxUploadBytes > 0 {
		return s.config.MaxUploadBytes
	}
	return 1024 * 1024 * 1024 * 2
}
