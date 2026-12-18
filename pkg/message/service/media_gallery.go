package message_service

import (
	"errors"
	"strings"
	"time"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
)

const (
	galleryDefaultLimit = 60
	galleryMaxLimit     = 200
)

// MediaGalleryQuery is the filtered, keyset-paginated media gallery request.
type MediaGalleryQuery struct {
	Chat     string `form:"chat" json:"chat" example:"5511999999999@s.whatsapp.net"`
	Limit    int    `form:"limit" json:"limit" example:"60"`
	Before   string `form:"before" json:"before" example:"2026-12-18 10:00:00"`
	BeforeID string `form:"before_id" json:"before_id" example:"3EB0..."`
	From     string `form:"from" json:"from" example:"2026-12-01"`
	Until    string `form:"until" json:"until" example:"2026-12-18"`
	Type     string `form:"type" json:"type" example:"image"`
	Sender   string `form:"sender" json:"sender" example:"5511999999999"`
	State    string `form:"state" json:"state" example:"unavailable"`
}

func normalizeGalleryTimestamp(value string, endOfDay bool) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if len(value) == len("2006-01-02") {
		if _, err := time.ParseInLocation("2006-01-02", value, time.Local); err != nil {
			return "", errors.New("invalid date")
		}
		if endOfDay {
			return value + " 23:59:59", nil
		}
		return value + " 00:00:00", nil
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.Local().Format("2006-01-02 15:04:05"), nil
	}
	if _, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local); err != nil {
		return "", errors.New("invalid date")
	}
	return value, nil
}

func senderUser(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if i := strings.IndexAny(value, "@:"); i >= 0 {
		value = value[:i]
	}
	return strings.TrimPrefix(value, "+")
}

// GetMediaGallery returns a true keyset-paginated media page with date,
// sender, type and attachment-state filters.
func (m *messageService) GetMediaGallery(data *MediaGalleryQuery, instance *instance_model.Instance) (*HistoryPage, error) {
	if data == nil || instance == nil || strings.TrimSpace(data.Chat) == "" {
		return nil, errors.New("invalid request")
	}
	chatJid, ok := m.canonicalChat(instance.Id, data.Chat)
	if !ok {
		return nil, errors.New("invalid chat")
	}
	limit := data.Limit
	if limit <= 0 {
		limit = galleryDefaultLimit
	}
	if limit > galleryMaxLimit {
		limit = galleryMaxLimit
	}
	state := strings.TrimSpace(data.State)
	switch state {
	case "", "all", "stored", "missing", "recoverable", "needs_history_sync", "unavailable":
	default:
		return nil, errors.New("invalid media state")
	}
	if state == "all" {
		state = ""
	}
	mediaType := strings.TrimSpace(data.Type)
	switch mediaType {
	case "", "image", "video", "audio", "document", "sticker":
	default:
		return nil, errors.New("invalid media type")
	}
	from, err := normalizeGalleryTimestamp(data.From, false)
	if err != nil {
		return nil, errors.New("invalid date")
	}
	until, err := normalizeGalleryTimestamp(data.Until, true)
	if err != nil {
		return nil, errors.New("invalid date")
	}
	if from != "" && until != "" && from > until {
		return nil, errors.New("invalid date range")
	}
	sender := senderUser(data.Sender)
	filter := message_repository.GalleryFilter{
		Before: strings.TrimSpace(data.Before), BeforeID: strings.TrimSpace(data.BeforeID),
		From: from, Until: until, Type: mediaType, Sender: sender, State: state, Limit: limit + 1,
	}
	var all []message_model.Message
	for _, variant := range m.chatJidVariants(instance.Id, chatJid) {
		rows, err := m.messageRepository.ListGalleryMessages(instance.Id, variant, filter)
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
	}
	merged := mergeMessagesByID(all)
	hasMore := len(merged) > limit
	if hasMore {
		merged = merged[:limit]
	}
	annotateMediaStates(merged)
	return historyPage(merged, limit, hasMore, true), nil
}
