package message_service

import (
	"errors"
	"testing"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
)

type mediaRecoveryRepo struct {
	message_repository.MessageRepository
	row        *message_model.Message
	updates    []string
	updateErr  error
	updateDone bool
}

func (r *mediaRecoveryRepo) GetMessageByIDForInstance(_, _ string) (*message_model.Message, error) {
	return r.row, nil
}

func (r *mediaRecoveryRepo) UpdateMessageMedia(_, messageID, mediaURL, mimetype string) (bool, error) {
	r.updates = append(r.updates, messageID+"|"+mediaURL+"|"+mimetype)
	if r.updateErr != nil {
		return false, r.updateErr
	}
	r.updateDone = true
	return true, nil
}

func (r *mediaRecoveryRepo) GetNextMessageInChat(_, _, _, _ string) (*message_model.Message, error) {
	return nil, nil
}

func TestRecoverMediaRejectsMissingOrNonMediaRows(t *testing.T) {
	svc := &messageService{messageRepository: &mediaRecoveryRepo{}}
	if _, err := svc.RecoverMedia("MSG1", &instance_model.Instance{Id: "inst"}); !errors.Is(err, ErrMediaNotFound) {
		t.Fatalf("missing row error = %v", err)
	}
	if _, err := svc.RecoverMedia("", &instance_model.Instance{Id: "inst"}); !errors.Is(err, ErrMediaNotFound) {
		t.Fatalf("empty id error = %v", err)
	}

	svc.messageRepository = &mediaRecoveryRepo{row: &message_model.Message{MessageID: "MSG1", MessageType: "text"}}
	if _, err := svc.RecoverMedia("MSG1", &instance_model.Instance{Id: "inst"}); !errors.Is(err, ErrMediaNotRecoverable) {
		t.Fatalf("text row error = %v", err)
	}

	svc.messageRepository = &mediaRecoveryRepo{row: &message_model.Message{MessageID: "MSG1", MessageType: message_model.TypeDeleted}}
	if _, err := svc.RecoverMedia("MSG1", &instance_model.Instance{Id: "inst"}); !errors.Is(err, ErrMediaNotFound) {
		t.Fatalf("deleted row error = %v", err)
	}
}

func TestRecoverMediaReportsAlreadyStoredObject(t *testing.T) {
	repo := &mediaRecoveryRepo{row: &message_model.Message{
		MessageID: "MSG1", MessageType: "image", MediaUrl: "https://cdn.test/pic.jpg",
	}}
	svc := &messageService{messageRepository: repo}
	result, err := svc.RecoverMedia("MSG1", &instance_model.Instance{Id: "inst"})
	if err != nil {
		t.Fatalf("RecoverMedia: %v", err)
	}
	if result == nil || result.Status != MediaRecoveryRecovered {
		t.Fatalf("result = %+v", result)
	}
	if len(repo.updates) != 0 {
		t.Fatalf("stored object was rewritten: %v", repo.updates)
	}
}

func TestRecoverMediaWithoutReferenceNeedsANewerAnchor(t *testing.T) {
	repo := &mediaRecoveryRepo{row: &message_model.Message{
		MessageID: "MSG1", MessageType: "image", ChatJid: "5511999999999@s.whatsapp.net",
		SenderJid: "5511999999999@s.whatsapp.net",
	}}
	svc := &messageService{messageRepository: repo}
	_, err := svc.RecoverMedia("MSG1", &instance_model.Instance{Id: "inst"})
	if !errors.Is(err, ErrMediaNotRecoverable) {
		t.Fatalf("error = %v, want ErrMediaNotRecoverable", err)
	}
}

func TestFallbackMediaMimeUsesMessageType(t *testing.T) {
	cases := map[string]string{
		"image":    "image/jpeg",
		"video":    "video/mp4",
		"audio":    "audio/ogg",
		"sticker":  "image/webp",
		"document": "application/octet-stream",
	}
	for kind, want := range cases {
		if got := fallbackMediaMime(kind, ""); got != want {
			t.Errorf("fallbackMediaMime(%q) = %q, want %q", kind, got, want)
		}
	}
	if got := fallbackMediaMime("image", "image/png"); got != "image/png" {
		t.Errorf("existing mime was not kept: %q", got)
	}
}
