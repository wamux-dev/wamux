package content

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// MediaRef is the compact, serialisable description of an attachment's
// encrypted media payload. WhatsApp puts these fields in every media proto (and
// in history sync messages), but only for as long as the message sits in a live
// event. Persisting this small subset lets WaMux fetch the file again later,
// after the original direct path expired or after a history sync that skipped
// the bytes.
//
// It deliberately excludes captions, thumbnails and context info: this is only
// what a download needs, never message content. The JSON is stored in the
// messages table under a hidden column and never returned by the history API.
type MediaRef struct {
	Type              string `json:"type"`
	Mimetype          string `json:"mimetype,omitempty"`
	FileName          string `json:"file_name,omitempty"`
	URL               string `json:"url,omitempty"`
	DirectPath        string `json:"direct_path"`
	MediaKey          []byte `json:"media_key"`
	FileSHA256        []byte `json:"file_sha256,omitempty"`
	FileEncSHA256     []byte `json:"file_enc_sha256,omitempty"`
	FileLength        uint64 `json:"file_length,omitempty"`
	MediaKeyTimestamp int64  `json:"media_key_timestamp,omitempty"`
	IsAnimated        bool   `json:"is_animated,omitempty"`
}

// ErrInvalidMediaRef is returned when a stored descriptor cannot build a
// downloadable WhatsApp media message.
var ErrInvalidMediaRef = errors.New("invalid media reference")

// MediaRefUnavailableType marks a history-synced media row that WhatsApp
// returned without a usable direct path or media key. Recording the marker
// stops the manager from looping forever on an attachment that cannot be
// fetched from history sync.
const MediaRefUnavailableType = "unavailable"

// MediaRefUnavailableJSON is the stored marker for an attachment whose history
// sync message had no recoverable media reference.
func MediaRefUnavailableJSON() json.RawMessage {
	return json.RawMessage(`{"type":"unavailable"}`)
}

// IsMediaRefUnavailable reports whether raw is the unavailable marker.
func IsMediaRefUnavailable(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var ref struct {
		Type string `json:"type"`
	}
	return json.Unmarshal(raw, &ref) == nil && ref.Type == MediaRefUnavailableType
}

func newMediaRef(kind, mimeType, fileName, url, directPath string, mediaKey, fileSHA, fileEncSHA []byte, fileLength uint64, mediaKeyTimestamp int64, animated bool) *MediaRef {
	if directPath == "" || len(mediaKey) == 0 {
		return nil
	}
	return &MediaRef{
		Type:              kind,
		Mimetype:          mimeType,
		FileName:          fileName,
		URL:               url,
		DirectPath:        directPath,
		MediaKey:          mediaKey,
		FileSHA256:        fileSHA,
		FileEncSHA256:     fileEncSHA,
		FileLength:        fileLength,
		MediaKeyTimestamp: mediaKeyTimestamp,
		IsAnimated:        animated,
	}
}

func mediaRefOf(msg *waE2E.Message) *MediaRef {
	if msg == nil {
		return nil
	}
	msg = unwrap(msg)
	switch {
	case msg.GetImageMessage() != nil:
		m := msg.GetImageMessage()
		return newMediaRef("image", m.GetMimetype(), "", m.GetURL(), m.GetDirectPath(),
			m.GetMediaKey(), m.GetFileSHA256(), m.GetFileEncSHA256(), m.GetFileLength(), m.GetMediaKeyTimestamp(), false)
	case msg.GetVideoMessage() != nil:
		m := msg.GetVideoMessage()
		return newMediaRef("video", m.GetMimetype(), "", m.GetURL(), m.GetDirectPath(),
			m.GetMediaKey(), m.GetFileSHA256(), m.GetFileEncSHA256(), m.GetFileLength(), m.GetMediaKeyTimestamp(), false)
	case msg.GetAudioMessage() != nil:
		m := msg.GetAudioMessage()
		return newMediaRef("audio", m.GetMimetype(), "", m.GetURL(), m.GetDirectPath(),
			m.GetMediaKey(), m.GetFileSHA256(), m.GetFileEncSHA256(), m.GetFileLength(), m.GetMediaKeyTimestamp(), false)
	case msg.GetDocumentMessage() != nil:
		m := msg.GetDocumentMessage()
		return newMediaRef("document", m.GetMimetype(), m.GetFileName(), m.GetURL(), m.GetDirectPath(),
			m.GetMediaKey(), m.GetFileSHA256(), m.GetFileEncSHA256(), m.GetFileLength(), m.GetMediaKeyTimestamp(), false)
	case msg.GetStickerMessage() != nil:
		m := msg.GetStickerMessage()
		return newMediaRef("sticker", m.GetMimetype(), "", m.GetURL(), m.GetDirectPath(),
			m.GetMediaKey(), m.GetFileSHA256(), m.GetFileEncSHA256(), m.GetFileLength(), m.GetMediaKeyTimestamp(), m.GetIsAnimated())
	}
	return nil
}

// MediaRefFromMessage extracts the attachment descriptor from a WhatsApp
// message, including a view-once wrapper, sticker-with-sound wrapper or
// associated child message. It returns nil when the message has no downloadable
// media or carries no decryptable reference.
func MediaRefFromMessage(msg *waE2E.Message) *MediaRef {
	if msg == nil {
		return nil
	}
	if child := msg.GetAssociatedChildMessage().GetMessage(); child != nil {
		if ref := mediaRefOf(child); ref != nil {
			return ref
		}
	}
	return mediaRefOf(msg)
}

// MediaRefJSON returns the JSON stored in messages.media_ref, or nil when the
// message has no media descriptor.
func MediaRefJSON(msg *waE2E.Message) json.RawMessage {
	ref := MediaRefFromMessage(msg)
	if ref == nil {
		return nil
	}
	raw, err := json.Marshal(ref)
	if err != nil {
		return nil
	}
	return raw
}

// ParseMediaRef decodes a stored descriptor. Invalid or incomplete values are
// treated as absent, so callers can fall back to a history-sync request.
func ParseMediaRef(raw []byte) *MediaRef {
	if len(raw) == 0 {
		return nil
	}
	var ref MediaRef
	if err := json.Unmarshal(raw, &ref); err != nil {
		return nil
	}
	if ref.Type == "" || ref.DirectPath == "" || len(ref.MediaKey) == 0 {
		return nil
	}
	return &ref
}

// Downloadable builds the WhatsApp proto needed by Client.Download/DownloadToFile.
func (r *MediaRef) Downloadable() (whatsmeow.DownloadableMessage, error) {
	if r == nil || r.DirectPath == "" || len(r.MediaKey) == 0 {
		return nil, ErrInvalidMediaRef
	}
	url := proto.String(r.URL)
	mime := proto.String(r.Mimetype)
	directPath := proto.String(r.DirectPath)
	mediaKey := append([]byte(nil), r.MediaKey...)
	fileSHA := append([]byte(nil), r.FileSHA256...)
	fileEncSHA := append([]byte(nil), r.FileEncSHA256...)
	var fileLength *uint64
	if r.FileLength > 0 {
		fileLength = proto.Uint64(r.FileLength)
	}
	var mediaKeyTimestamp *int64
	if r.MediaKeyTimestamp > 0 {
		mediaKeyTimestamp = proto.Int64(r.MediaKeyTimestamp)
	}
	switch r.Type {
	case "image":
		return &waE2E.ImageMessage{
			URL: url, Mimetype: mime, FileSHA256: fileSHA, FileLength: fileLength,
			MediaKey: mediaKey, FileEncSHA256: fileEncSHA, DirectPath: directPath,
			MediaKeyTimestamp: mediaKeyTimestamp,
		}, nil
	case "video":
		return &waE2E.VideoMessage{
			URL: url, Mimetype: mime, FileSHA256: fileSHA, FileLength: fileLength,
			MediaKey: mediaKey, FileEncSHA256: fileEncSHA, DirectPath: directPath,
			MediaKeyTimestamp: mediaKeyTimestamp,
		}, nil
	case "audio":
		return &waE2E.AudioMessage{
			URL: url, Mimetype: mime, FileSHA256: fileSHA, FileLength: fileLength,
			MediaKey: mediaKey, FileEncSHA256: fileEncSHA, DirectPath: directPath,
			MediaKeyTimestamp: mediaKeyTimestamp,
		}, nil
	case "document":
		doc := &waE2E.DocumentMessage{
			URL: url, Mimetype: mime, FileSHA256: fileSHA, FileLength: fileLength,
			MediaKey: mediaKey, FileEncSHA256: fileEncSHA, DirectPath: directPath,
			MediaKeyTimestamp: mediaKeyTimestamp,
		}
		if r.FileName != "" {
			doc.FileName = proto.String(r.FileName)
		}
		return doc, nil
	case "sticker":
		return &waE2E.StickerMessage{
			URL: url, Mimetype: mime, FileSHA256: fileSHA, FileEncSHA256: fileEncSHA,
			MediaKey: mediaKey, DirectPath: directPath, FileLength: fileLength,
			MediaKeyTimestamp: mediaKeyTimestamp, IsAnimated: proto.Bool(r.IsAnimated),
		}, nil
	default:
		return nil, fmt.Errorf("%w: unknown media type %q", ErrInvalidMediaRef, r.Type)
	}
}
