package message_service

import (
	"testing"
	"time"

	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	config "github.com/wamux-dev/wamux/pkg/config"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
)

type raceRepo struct {
	message_repository.MessageRepository
	original *message_model.Message
	deleted  *message_model.Message
	inserted []message_model.Message
}

func (r *raceRepo) GetMessageByIDForInstance(_, _ string) (*message_model.Message, error) {
	return r.original, nil
}

func (r *raceRepo) MarkMessageDeleted(row message_model.Message, _ []string, _ bool) (bool, error) {
	r.deleted = &row
	return true, nil
}

func (r *raceRepo) InsertMessage(m message_model.Message) error {
	r.inserted = append(r.inserted, m)
	return nil
}

func raceService(t *testing.T, repo *raceRepo) *messageService {
	t.Helper()
	cfg := &config.Config{LogDirectory: t.TempDir()}
	logs := logger_wrapper.NewLoggerManager(cfg)
	t.Cleanup(func() { _ = logs.GetLogger("i").Close() })
	return &messageService{messageRepository: repo, loggerWrapper: logs}
}

// The outbound row is written by a goroutine after the send returns. A delete
// that arrives before that write must still create the local tombstone.
func TestDeleteBeforePersistWritesTombstone(t *testing.T) {
	repo := &raceRepo{} // original not persisted yet
	svc := raceService(t, repo)

	svc.tombstoneRevoked("i", "msg-1", types.NewJID("5511999999999", types.DefaultUserServer))

	if repo.deleted == nil {
		t.Fatal("no tombstone was written for a just-sent message")
	}
	if repo.deleted.MessageID != "msg-1" {
		t.Fatalf("tombstone target = %q", repo.deleted.MessageID)
	}
}

// Same race for an edit: without the original row, the edit used to be dropped
// and the async original later showed the old text.
func TestEditBeforePersistRecordsEdit(t *testing.T) {
	repo := &raceRepo{}
	svc := raceService(t, repo)
	chat := types.NewJID("5511999999999", types.DefaultUserServer)

	svc.recordEdit("i", "msg-1", "edit-1", "new text", time.Now(), chat, types.NewJID("5511888888888", types.DefaultUserServer))

	if len(repo.inserted) != 1 {
		t.Fatalf("inserted %d rows, want 1", len(repo.inserted))
	}
	row := repo.inserted[0]
	if row.MessageType != "edit" || row.QuotedMessageID != "msg-1" || row.TextContent != "new text" {
		t.Fatalf("edit row = %+v", row)
	}
	if row.ChatJid != chat.String() || !row.IsFromMe {
		t.Fatalf("edit row chat/fromMe = %q/%v", row.ChatJid, row.IsFromMe)
	}
}

func TestValidateEditTarget(t *testing.T) {
	now := time.Now()
	chat := "5511999999999@s.whatsapp.net"
	fresh := &message_model.Message{
		ChatJid: chat, IsFromMe: true, MessageType: "text",
		Timestamp: now.Add(-time.Minute).Format("2006-01-02 15:04:05"),
	}
	if err := validateEditTarget(fresh, []string{chat}, now); err != nil {
		t.Fatalf("fresh edit: %v", err)
	}

	old := *fresh
	old.Timestamp = now.Add(-16 * time.Minute).Format("2006-01-02 15:04:05")
	if err := validateEditTarget(&old, []string{chat}, now); err != ErrEditExpired {
		t.Fatalf("old edit = %v, want ErrEditExpired", err)
	}

	other := *fresh
	other.IsFromMe = false
	if err := validateEditTarget(&other, []string{chat}, now); err != ErrEditRestricted {
		t.Fatalf("inbound edit = %v, want ErrEditRestricted", err)
	}

	deleted := *fresh
	deleted.MessageType = message_model.TypeDeleted
	if err := validateEditTarget(&deleted, []string{chat}, now); err != ErrEditRestricted {
		t.Fatalf("deleted edit = %v, want ErrEditRestricted", err)
	}

	if err := validateEditTarget(fresh, []string{"5511888888888@s.whatsapp.net"}, now); err != ErrEditRestricted {
		t.Fatalf("wrong chat edit = %v, want ErrEditRestricted", err)
	}
}

// The edited payload must match the original's kind: text for text, the same
// media type with the new caption for media, and a rejection for types
// WhatsApp does not let the sender edit.
func TestBuildEditedContentMatchesOriginalType(t *testing.T) {
	for _, typ := range []string{"", "text"} {
		got, ok := buildEditedContent(typ, "fixed")
		if !ok || got.GetExtendedTextMessage().GetText() != "fixed" {
			t.Fatalf("type %q: got %+v ok=%v", typ, got, ok)
		}
	}
	captions := []struct {
		typ string
		get func(*waE2E.Message) string
	}{
		{"image", func(m *waE2E.Message) string { return m.GetImageMessage().GetCaption() }},
		{"video", func(m *waE2E.Message) string { return m.GetVideoMessage().GetCaption() }},
		{"document", func(m *waE2E.Message) string { return m.GetDocumentMessage().GetCaption() }},
	}
	for _, tc := range captions {
		got, ok := buildEditedContent(tc.typ, "new caption")
		if !ok {
			t.Fatalf("type %q: not editable", tc.typ)
		}
		if caption := tc.get(got); caption != "new caption" {
			t.Errorf("type %q: caption = %q", tc.typ, caption)
		}
		if got.GetExtendedTextMessage() != nil {
			t.Errorf("type %q: media edit must not be an ExtendedTextMessage", tc.typ)
		}
	}
	for _, typ := range []string{"audio", "sticker", "poll", "location", "contact", "album", "edit", "deleted"} {
		if got, ok := buildEditedContent(typ, "fixed"); ok || got != nil {
			t.Errorf("type %q: got %+v ok=%v, want rejection", typ, got, ok)
		}
	}
}

func TestValidateDeleteTarget(t *testing.T) {
	now := time.Now()
	chat := "5511999999999@s.whatsapp.net"
	fresh := &message_model.Message{
		ChatJid: chat, IsFromMe: true, MessageType: "text",
		Timestamp: now.Add(-time.Hour).Format("2006-01-02 15:04:05"),
	}
	if err := validateDeleteTarget(fresh, []string{chat}, now); err != nil {
		t.Fatalf("fresh delete: %v", err)
	}
	if err := validateDeleteTarget(nil, []string{chat}, now); err != nil {
		t.Fatalf("missing row (just-sent race) must pass: %v", err)
	}

	old := *fresh
	old.Timestamp = now.Add(-49 * time.Hour).Format("2006-01-02 15:04:05")
	if err := validateDeleteTarget(&old, []string{chat}, now); err != ErrDeleteExpired {
		t.Fatalf("49h delete = %v, want ErrDeleteExpired", err)
	}

	// Inside the two-day window but past the edit window: deletes allowed.
	almost := *fresh
	almost.Timestamp = now.Add(-47 * time.Hour).Format("2006-01-02 15:04:05")
	if err := validateDeleteTarget(&almost, []string{chat}, now); err != nil {
		t.Fatalf("47h delete: %v", err)
	}

	other := *fresh
	other.IsFromMe = false
	if err := validateDeleteTarget(&other, []string{chat}, now); err != ErrDeleteRestricted {
		t.Fatalf("inbound delete = %v, want ErrDeleteRestricted", err)
	}

	deleted := *fresh
	deleted.MessageType = message_model.TypeDeleted
	if err := validateDeleteTarget(&deleted, []string{chat}, now); err != ErrDeleteRestricted {
		t.Fatalf("deleted delete = %v, want ErrDeleteRestricted", err)
	}

	if err := validateDeleteTarget(fresh, []string{"5511888888888@s.whatsapp.net"}, now); err != ErrDeleteRestricted {
		t.Fatalf("wrong chat delete = %v, want ErrDeleteRestricted", err)
	}
}
