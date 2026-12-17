package whatsmeow_service

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	localmedia "github.com/wamux-dev/wamux/pkg/media"
)

// streamDownloadTimeout allows for WhatsApp's largest attachments, which the
// in-memory path's five minutes would not.
const streamDownloadTimeout = 30 * time.Minute

// mediaSource is an attachment to stream to disk.
type mediaSource struct {
	media     whatsmeow.DownloadableMessage
	extension string
	mimeType  string
	// declaredSize is the sender-declared length (0 when undeclared). It
	// only sizes the disk-space pre-check, never trust decisions.
	declaredSize int64
}

// streamableMedia returns the message's attachment when it is larger than limit,
// which is the size that may be held in memory and embedded as base64. Stickers
// never qualify: they are small, and are converted to PNG in memory.
func streamableMedia(msg *waE2E.Message, limit int64) *mediaSource {
	for _, m := range []*waE2E.Message{msg, msg.GetAssociatedChildMessage().GetMessage()} {
		if m == nil {
			continue
		}
		if img := m.GetImageMessage(); img != nil && int64(img.GetFileLength()) > limit {
			return &mediaSource{media: img, extension: ".jpg", mimeType: "image/jpeg", declaredSize: int64(img.GetFileLength())}
		}
		if audio := m.GetAudioMessage(); audio != nil && int64(audio.GetFileLength()) > limit {
			return &mediaSource{media: audio, extension: ".ogg", mimeType: "audio/ogg", declaredSize: int64(audio.GetFileLength())}
		}
		if doc := m.GetDocumentMessage(); doc != nil && int64(doc.GetFileLength()) > limit {
			return &mediaSource{media: doc, extension: getExtensionFromMimeType(doc.GetMimetype()), mimeType: doc.GetMimetype(), declaredSize: int64(doc.GetFileLength())}
		}
		if video := m.GetVideoMessage(); video != nil && int64(video.GetFileLength()) > limit {
			return &mediaSource{media: video, extension: ".mp4", mimeType: "video/mp4", declaredSize: int64(video.GetFileLength())}
		}
	}
	return nil
}

// fileBackedMedia returns the message's first attachment (top-level or
// associated child, stickers included) for the spool-first path. The
// declared length decides nothing here: senders can omit or lie about
// it, so every remaining media message downloads to a temp file and the
// actual size on disk decides between a bounded read-back (<= limit,
// legacy in-memory flows including sticker conversion) and streamed
// storage (> limit). streamableMedia above already claimed the
// declared-oversize cases; this covers everything else. Stickers join
// the spool too: over the limit they store streamed without conversion
// (a pathological size WhatsApp's own sticker caps keep theoretical).
func fileBackedMedia(msg *waE2E.Message) *mediaSource {
	if msg == nil {
		return nil
	}
	for _, m := range []*waE2E.Message{msg, msg.GetAssociatedChildMessage().GetMessage()} {
		if m == nil {
			continue
		}
		if img := m.GetImageMessage(); img != nil {
			return &mediaSource{media: img, extension: ".jpg", mimeType: "image/jpeg", declaredSize: int64(img.GetFileLength())}
		}
		if audio := m.GetAudioMessage(); audio != nil {
			return &mediaSource{media: audio, extension: ".ogg", mimeType: "audio/ogg", declaredSize: int64(audio.GetFileLength())}
		}
		if doc := m.GetDocumentMessage(); doc != nil {
			return &mediaSource{media: doc, extension: getExtensionFromMimeType(doc.GetMimetype()), mimeType: doc.GetMimetype(), declaredSize: int64(doc.GetFileLength())}
		}
		if video := m.GetVideoMessage(); video != nil {
			return &mediaSource{media: video, extension: ".mp4", mimeType: "video/mp4", declaredSize: int64(video.GetFileLength())}
		}
		if st := stickerMessageOf(m); st != nil {
			return &mediaSource{media: st, extension: ".webp", mimeType: "image/webp", declaredSize: int64(st.GetFileLength())}
		}
	}
	return nil
}

// downloadToSpool fetches an attachment to a temp file and
// decides by its real size. Within limit the bytes are read back (bounded
// by limit) and the caller continues on the legacy in-memory path; over
// limit the file is stored like a streamed download. handled=false means
// the temp path failed and the caller should use the legacy download.
func (mycli *MyClient) downloadToSpool(messageID, author string, source *mediaSource, limit int64) (data []byte, streamed streamedMedia, handled bool) {
	logger := mycli.loggerWrapper.GetLogger(mycli.userID)

	if err := localmedia.EnsureFreeSpace("", 0); err != nil {
		logger.LogError("[%s] Not downloading media %s: %v", mycli.userID, messageID, err)
		return nil, streamedMedia{}, false
	}
	file, err := localmedia.CreateTemp()
	if err != nil {
		logger.LogError("[%s] Could not create a file for media %s: %v", mycli.userID, messageID, err)
		return nil, streamedMedia{}, false
	}
	defer os.Remove(file.Name())
	defer file.Close()

	ctx, cancel := context.WithTimeout(context.Background(), streamDownloadTimeout)
	defer cancel()

	release, err := localmedia.AcquireMedia(ctx)
	if err != nil {
		logger.LogError("[%s] Media gate busy for %s: %v", mycli.userID, messageID, err)
		return nil, streamedMedia{}, false
	}
	defer release()

	if err := mycli.WAClient.DownloadToFile(ctx, source.media, file); err != nil {
		logger.LogError("[%s] Failed to download media %s: %v", mycli.userID, messageID, err)
		return nil, streamedMedia{}, false
	}
	info, err := file.Stat()
	if err != nil {
		logger.LogError("[%s] Could not stat unknown-size media %s: %v", mycli.userID, messageID, err)
		return nil, streamedMedia{}, false
	}

	if info.Size() > limit {
		return nil, mycli.storeStreamedFile(ctx, messageID, author, source, file, info.Size()), true
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		logger.LogError("[%s] Could not rewind unknown-size media %s: %v", mycli.userID, messageID, err)
		return nil, streamedMedia{}, false
	}
	data, err = io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit {
		logger.LogError("[%s] Could not read back unknown-size media %s: %v", mycli.userID, messageID, err)
		return nil, streamedMedia{}, false
	}
	return data, streamedMedia{}, true
}

// downloadToFile is the real download for streamMedia. whatsmeow verifies the MAC
// and SHA-256 from the file, so nothing is lost over the in-memory path.
func (mycli *MyClient) downloadToFile(source *mediaSource) func(context.Context, *os.File) error {
	return func(ctx context.Context, file *os.File) error {
		return mycli.WAClient.DownloadToFile(ctx, source.media, file)
	}
}

// streamedMedia reports where a streamed file ended up.
type streamedMedia struct {
	// url is what the event should carry: the object store's URL if there is one,
	// else the API path of the local copy. Empty when the file was not kept.
	url string
	// objectURL is set when an object store has the file, and local when the
	// local store does.
	objectURL string
	local     bool
}

// streamMedia downloads a large attachment to a file and hands it to whichever
// stores want it. Memory use stays flat whatever the size. A file nothing would
// keep is not downloaded at all.
func (mycli *MyClient) streamMedia(messageID, author string, source *mediaSource, download func(context.Context, *os.File) error) streamedMedia {
	logger := mycli.loggerWrapper.GetLogger(mycli.userID)
	var result streamedMedia

	storage, delivery := mycli.service.MediaStorageFor(mycli.Instance)
	toObjectStore := storage != nil && (delivery == "s3" || delivery == "both")
	toLocal := mycli.config.MediaLocalStore && localmedia.Configured()
	if !toObjectStore && !toLocal {
		logger.LogWarn("[%s] Media too large to embed and no store is configured; not downloading - ID: %s", mycli.userID, messageID)
		return result
	}

	if err := localmedia.EnsureFreeSpace("", source.declaredSize); err != nil {
		logger.LogWarn("[%s] Not downloading media %s: %v", mycli.userID, messageID, err)
		return result
	}

	file, err := localmedia.CreateTemp()
	if err != nil {
		logger.LogError("[%s] Could not create a file for media %s: %v", mycli.userID, messageID, err)
		return result
	}
	// Removing a path Adopt already moved is a harmless no-op.
	defer os.Remove(file.Name())
	defer file.Close()

	ctx, cancel := context.WithTimeout(context.Background(), streamDownloadTimeout)
	defer cancel()

	release, err := localmedia.AcquireMedia(ctx)
	if err != nil {
		logger.LogError("[%s] Media gate busy for %s: %v", mycli.userID, messageID, err)
		return result
	}
	defer release()

	start := time.Now()
	if err := download(ctx, file); err != nil {
		logger.LogError("[%s] Failed to download media %s: %v", mycli.userID, messageID, err)
		return result
	}
	info, err := file.Stat()
	if err != nil {
		logger.LogError("[%s] Could not read downloaded media %s: %v", mycli.userID, messageID, err)
		return result
	}
	logger.LogInfo("[%s] Media streamed to disk - ID: %s, Size: %d bytes, Duration: %v", mycli.userID, messageID, info.Size(), time.Since(start))

	return mycli.storeStreamedFile(ctx, messageID, author, source, file, info.Size())
}

// storeStreamedFile hands an already-downloaded temp file to whichever
// stores want it. Shared by streamMedia and the unknown-size path, which
// only learns the size after downloading to disk.
func (mycli *MyClient) storeStreamedFile(ctx context.Context, messageID, author string, source *mediaSource, file *os.File, size int64) streamedMedia {
	logger := mycli.loggerWrapper.GetLogger(mycli.userID)
	var result streamedMedia

	storage, delivery := mycli.service.MediaStorageFor(mycli.Instance)
	toObjectStore := storage != nil && (delivery == "s3" || delivery == "both")
	toLocal := mycli.config.MediaLocalStore && localmedia.Configured()

	if toObjectStore {
		if _, err := file.Seek(0, 0); err != nil {
			logger.LogError("[%s] Could not rewind media %s: %v", mycli.userID, messageID, err)
		} else if url, err := storage.StoreReader(ctx, file, size, localmedia.ObjectName(mycli.userID, author, messageID, source.extension), source.mimeType); err != nil {
			logger.LogError("[%s] Failed to store media %s in S3/Minio: %v", mycli.userID, messageID, err)
		} else {
			result.objectURL, result.url = url, url
		}
	}

	if toLocal {
		// Inbound: never replace a stored file (the sender picks the id). An
		// existing file is this message's earlier copy, so it still counts.
		if err := localmedia.AdoptNew(mycli.userID, messageID, file.Name()); err != nil && !errors.Is(err, localmedia.ErrExists) {
			logger.LogWarn("[%s] Failed to store media locally - ID: %s: %v", mycli.userID, messageID, err)
		} else {
			result.local = true
			if result.url == "" {
				result.url = localmedia.URLPath(messageID)
			}
		}
	}
	return result
}
