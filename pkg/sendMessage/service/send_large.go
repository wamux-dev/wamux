package send_service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gabriel-vasile/mimetype"
	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	localmedia "github.com/wamux-dev/wamux/pkg/media"
)

// MaxInMemoryMediaBytes is the largest file sent from memory, which is what thumbnails
// and audio conversion need. Larger files stream from disk with flat memory.
const MaxInMemoryMediaBytes = 64 << 20

// largeDownloadTimeout bounds one media download by URL, which can run to gigabytes.
const largeDownloadTimeout = 30 * time.Minute

// ErrMediaTooLarge means a file is over MAX_UPLOAD_BYTES.
var ErrMediaTooLarge = errors.New("file is larger than MAX_UPLOAD_BYTES")

// ErrLargeMediaType means the type needs the file in memory. Over the in-memory
// limit only documents and videos can be sent (videos are transcoded to MP4
// from disk when needed).
var ErrLargeMediaType = fmt.Errorf("files over %d MiB must be sent as document or as a video", MaxInMemoryMediaBytes>>20)

// ErrInvalidBase64 marks a /send/media JSON payload whose `url` is
// neither an http(s) URL nor valid standard base64.
var ErrInvalidBase64 = errors.New("invalid base64 encoding")

// SendMediaBase64 decodes a base64 media payload by streaming it into a
// spool file instead of materializing the decoded bytes: the encoded
// string itself is already in memory (the JSON body, capped by
// MAX_UPLOAD_BYTES at the route guard), and this avoids a second
// full-size copy. Documents always upload via SendMediaStream from the spool
// (flat memory at any size); videos above the in-memory limit stream too,
// while images/audio/stickers (and small videos) within the limit take the
// SendMediaFile path because thumbnails/transcoding need the bytes.
func (s *sendService) SendMediaBase64(data *MediaStruct, encoded string, instance *instance_model.Instance) (*MessageSendStruct, error) {
	maxBytes := s.config.MaxUploadBytes
	if maxBytes <= 0 {
		maxBytes = config.DefaultMaxUploadBytes
	}
	file, err := localmedia.CreateTemp()
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	written, err := io.Copy(file, io.LimitReader(
		base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded)), maxBytes+1))
	if err != nil {
		return nil, ErrInvalidBase64
	}
	if written > maxBytes {
		return nil, ErrMediaTooLarge
	}
	streamableType := data.Type == "document"
	if written > MaxInMemoryMediaBytes || streamableType {
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		return s.SendMediaStream(data, file, instance)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	dataBytes, err := io.ReadAll(io.LimitReader(file, MaxInMemoryMediaBytes+1))
	if err != nil {
		return nil, err
	}
	return s.SendMediaFile(data, dataBytes, instance)
}

// SendMediaStream sends a large file without loading it into memory. file must stay
// open until it returns. There is no retry: a failed attempt can cost minutes of
// upload, so the caller decides whether to try again.
func (s *sendService) SendMediaStream(data *MediaStruct, file *os.File, instance *instance_model.Instance) (*MessageSendStruct, error) {
	client, err := s.ensureSendClient(instance.Id)
	if err != nil {
		return nil, err
	}

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	size := uint64(info.Size())

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	detected, err := mimetype.DetectReader(file)
	if err != nil {
		return nil, err
	}
	mimeType := detected.String()

	isNewsletter := strings.Contains(data.Number, "@newsletter")
	uploadFile := file
	uploadPath := file.Name()
	var uploadType whatsmeow.MediaType
	switch data.Type {
	case "document":
		if isNewsletter {
			return nil, errors.New("documents are not supported on WhatsApp channels; use image, video or audio")
		}
		uploadType = whatsmeow.MediaDocument
	case "video":
		if !strings.HasPrefix(mimeType, "video/") {
			// Plain text or another non-video type over the in-memory limit
			// keeps the historical refusal.
			return nil, ErrLargeMediaType
		}
		if mimeType != "video/mp4" || videoNeedsTranscodeFile(uploadPath, mimeType) {
			if !data.convertEnabled() {
				if mimeType != "video/mp4" {
					return nil, fmt.Errorf("Invalid file format: '%s'. Only 'video/mp4' is accepted when convert is false", mimeType)
				}
				return nil, errors.New("Invalid video codecs: video conversion is disabled (convert:false); only MP4 with H.264 video and AAC audio is accepted")
			}
			converted, cerr := convertVideoFileToMP4(uploadPath, s.maxUploadBytes())
			if cerr != nil {
				return nil, cerr
			}
			defer func() {
				converted.Close()
				os.Remove(converted.Name())
			}()
			uploadFile = converted
			uploadPath = converted.Name()
			mimeType = "video/mp4"
			if info, statErr := converted.Stat(); statErr == nil {
				size = uint64(info.Size())
			}
		}
		uploadType = whatsmeow.MediaVideo
	default:
		return nil, ErrLargeMediaType
	}

	if _, err := uploadFile.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	logger := s.loggerWrapper.GetLogger(instance.Id)
	start := time.Now()
	var uploaded whatsmeow.UploadResponse
	if isNewsletter {
		uploaded, err = s.uploadNewsletterReader(context.Background(), client, uploadFile, uploadType)
	} else {
		uploaded, err = s.uploadReader(context.Background(), client, uploadFile, uploadType)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to upload media: %w", err)
	}
	logger.LogInfo("[%s] Large media uploaded in %v, size: %d", instance.Id, time.Since(start), size)

	var media *waE2E.Message
	var mediaType string
	if data.Type == "video" {
		video := &waE2E.VideoMessage{
			Caption:       proto.String(data.Caption),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			Mimetype:      proto.String(mimeType),
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(size),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
		}
		meta, hasMeta := probeVideoFile(uploadPath)
		applyVideoMeta(video, meta, hasMeta, videoThumbnailFromFile(uploadPath, 72))
		if data.ViewOnce {
			video.ViewOnce = proto.Bool(true)
		}
		if data.GifAttribution != "" {
			attribution, err := parseGifAttribution(data.GifAttribution)
			if err != nil {
				return nil, err
			}
			if attribution != waE2E.VideoMessage_NONE {
				video.GifAttribution = attribution.Enum()
			}
		}
		media, mediaType = &waE2E.Message{VideoMessage: video}, "VideoMessage"
	} else {
		document := &waE2E.DocumentMessage{
			FileName:      proto.String(data.Filename),
			Caption:       proto.String(data.Caption),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			Mimetype:      proto.String(mimeType),
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(size),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
		}
		media, mediaType = &waE2E.Message{DocumentMessage: document}, "DocumentMessage"
		if data.Caption != "" {
			media = &waE2E.Message{DocumentWithCaptionMessage: &waE2E.FutureProofMessage{Message: media}}
		}
	}

	return s.SendMessage(instance, media, mediaType, &SendDataStruct{
		Id:              data.Id,
		Number:          data.Number,
		Quoted:          data.Quoted,
		Delay:           data.Delay,
		MentionAll:      data.MentionAll,
		MentionedJID:    data.MentionedJID,
		FormatJid:       data.FormatJid,
		MediaHandle:     uploaded.Handle,
		ForwardingScore: data.ForwardingScore,
		MediaFile:       uploadPath,
	})
}

// readOrSpool reads a body into memory, or, past the in-memory limit, into a temporary
// file the caller must close and remove. Exactly one of the results is set.
//
// It always spools first, regardless of the declared Content-Length: senders can
// omit or lie about it, and the old head-buffering path allocated up to
// MaxInMemoryMediaBytes in RAM before deciding. Files within the in-memory
// limit are read back once (bounded) and the spool is removed.
func readOrSpool(body io.Reader, maxBytes int64, contentLength int64) ([]byte, *os.File, error) {
	_ = contentLength
	_, file, err := spoolToFile(body, maxBytes, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		name := file.Name()
		file.Close()
		os.Remove(name)
		return nil, nil, err
	}
	if info.Size() > MaxInMemoryMediaBytes {
		return nil, file, nil
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		name := file.Name()
		file.Close()
		os.Remove(name)
		return nil, nil, err
	}
	data, rerr := io.ReadAll(io.LimitReader(file, MaxInMemoryMediaBytes+1))
	name := file.Name()
	file.Close()
	os.Remove(name)
	if rerr != nil {
		return nil, nil, rerr
	}
	if int64(len(data)) > MaxInMemoryMediaBytes {
		return nil, nil, ErrMediaTooLarge
	}
	return data, nil, nil
}

// spoolToFile streams r into a temp file, enforcing maxBytes.
func spoolToFile(r io.Reader, maxBytes int64, needed int64) ([]byte, *os.File, error) {
	if err := localmedia.EnsureFreeSpace("", needed); err != nil {
		return nil, nil, err
	}
	file, err := localmedia.CreateTemp()
	if err != nil {
		return nil, nil, err
	}
	written, err := io.Copy(file, io.LimitReader(r, maxBytes+1))
	if err == nil && written > maxBytes {
		err = ErrMediaTooLarge
	}
	if err != nil {
		file.Close()
		os.Remove(file.Name())
		return nil, nil, err
	}
	return nil, file, nil
}
