package send_service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/gabriel-vasile/mimetype"
	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"google.golang.org/protobuf/proto"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
)

// SendStatusMediaStream sends a large status image/video from a spool
// file without loading it into memory (the multipart handler and the URL
// path hand it files the parser/reader already put on disk). Differences
// from the in-memory path, forced by streaming: WebP images are rejected
// (conversion needs the bytes decoded in memory — send JPEG/PNG), and
// streamed images carry no JPEG thumbnail or dimensions (WhatsApp
// renders them fine; the preview just loads the full image). Videos keep
// file-based probe + thumbnail. The file must stay open until it returns.
func (s *sendService) SendStatusMediaStream(data *StatusMediaStruct, file *os.File, instance *instance_model.Instance) (*MessageSendStruct, error) {
	client, err := s.ensureSendClient(instance.Id)
	if err != nil {
		return nil, err
	}
	if data.Type != "image" && data.Type != "video" {
		return nil, errors.New("type must be 'image' or 'video'")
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
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	var uploadType whatsmeow.MediaType
	switch data.Type {
	case "image":
		if mimeType == "image/webp" {
			return nil, errors.New("large WebP status images are not supported; send JPEG or PNG")
		}
		if mimeType != "image/jpeg" && mimeType != "image/png" {
			return nil, fmt.Errorf("invalid file format: '%s'. Only 'image/jpeg' and 'image/png' are accepted for large files", mimeType)
		}
		uploadType = whatsmeow.MediaImage
	case "video":
		if mimeType != "video/mp4" {
			return nil, fmt.Errorf("invalid file format: '%s'. Only 'video/mp4' is accepted", mimeType)
		}
		uploadType = whatsmeow.MediaVideo
	}

	uploaded, err := s.uploadReader(context.Background(), client, file, uploadType)
	if err != nil {
		return nil, err
	}

	var media *waE2E.Message
	var mediaType string
	switch data.Type {
	case "image":
		img := &waE2E.ImageMessage{
			Caption:       proto.String(data.Caption),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			Mimetype:      proto.String(mimeType),
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(size),
		}
		media = &waE2E.Message{ImageMessage: img}
		mediaType = "ImageMessage"
	case "video":
		meta, hasMeta := probeVideoFile(file.Name())
		vid := &waE2E.VideoMessage{
			Caption:       proto.String(data.Caption),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			Mimetype:      proto.String(mimeType),
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(size),
		}
		applyVideoMeta(vid, meta, hasMeta, videoThumbnailFromFile(file.Name(), 72))
		media = &waE2E.Message{VideoMessage: vid}
		mediaType = "VideoMessage"
	}

	return s.deliverStatusMedia(client, data, media, mediaType, instance)
}

// deliverStatusMedia posts an already-built status media message to
// status@broadcast and shapes the response. Shared by the in-memory and
// streamed senders so the two paths cannot drift.
func (s *sendService) deliverStatusMedia(client *whatsmeow.Client, data *StatusMediaStruct, media *waE2E.Message, mediaType string, instance *instance_model.Instance) (*MessageSendStruct, error) {
	messageID := data.Id
	if messageID == "" {
		messageID = client.GenerateMessageID()
	}

	recipient := types.NewJID("status", "broadcast")

	response, err := s.deliverWithContext(context.Background(), instance.Id, client, recipient, media, whatsmeow.SendRequestExtra{ID: messageID})
	if err != nil {
		return nil, err
	}

	messageInfo := types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     recipient,
			Sender:   *client.Store.ID,
			IsFromMe: true,
			IsGroup:  false,
		},
		ID:        messageID,
		Timestamp: time.Now(),
		ServerID:  response.ServerID,
		Type:      mediaType,
	}

	messageSent := &MessageSendStruct{
		Info:    messageInfo,
		Message: media,
		MessageContextInfo: &waE2E.ContextInfo{
			StanzaID:      proto.String(""),
			Participant:   proto.String(""),
			QuotedMessage: &waE2E.Message{Conversation: proto.String("")},
		},
	}

	s.sendStatusWebhook(messageSent, instance, "media")
	return messageSent, nil
}
