package message_service

import (
	"errors"
	"testing"
	"time"

	"github.com/polymorfa/hypermeow/proto/waE2E"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	message_content "github.com/wamux-dev/wamux/pkg/message/content"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

type mediaRecoveryRepo struct {
	message_repository.MessageRepository
	row               *message_model.Message
	missingRows       []message_model.Message
	updates           []string
	unavailableMarked []string
	updateErr         error
	updateDone        bool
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

func (r *mediaRecoveryRepo) ListMissingMediaMessages(_, _ string, _ int) ([]message_model.Message, error) {
	return r.missingRows, nil
}

func (r *mediaRecoveryRepo) MarkMediaRefUnavailable(_, messageID string) (bool, error) {
	r.unavailableMarked = append(r.unavailableMarked, messageID)
	if r.row != nil && r.row.MessageID == messageID {
		r.row.MediaRef = message_content.MediaRefUnavailableJSON()
	}
	return true, nil
}

type fakeHistorySyncService struct {
	whatsmeow_service.WhatsmeowService
	at time.Time
}

func (f *fakeHistorySyncService) LastHistorySyncForChat(string, ...string) (time.Time, int) {
	return f.at, 0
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

func TestRecoverMediaReportsUnavailableHistoryMarker(t *testing.T) {
	repo := &mediaRecoveryRepo{row: &message_model.Message{
		MessageID: "MSG1", MessageType: "image", ChatJid: "5511999999999@s.whatsapp.net",
		SenderJid: "5511999999999@s.whatsapp.net",
		MediaRef:  message_content.MediaRefUnavailableJSON(),
	}}
	svc := &messageService{messageRepository: repo}
	_, err := svc.RecoverMedia("MSG1", &instance_model.Instance{Id: "inst"})
	if !errors.Is(err, ErrMediaNotRecoverable) {
		t.Fatalf("error = %v, want ErrMediaNotRecoverable", err)
	}
}

func TestReverseHistoryRequestCarriesModeField(t *testing.T) {
	req := buildReverseHistoryRequest("5511999999999@s.whatsapp.net", false, 5)
	pm := req.GetProtocolMessage()
	if pm == nil || pm.GetPeerDataOperationRequestMessage() == nil {
		t.Fatalf("request = %+v", req)
	}
	peer := pm.GetPeerDataOperationRequestMessage()
	if peer.GetPeerDataOperationRequestType() != waE2E.PeerDataOperationRequestType_HISTORY_SYNC_ON_DEMAND {
		t.Fatalf("request type = %v", peer.GetPeerDataOperationRequestType())
	}
	hs := peer.GetHistorySyncOnDemandRequest()
	if hs == nil || hs.GetChatJID() != "5511999999999@s.whatsapp.net" || hs.GetOnDemandMsgCount() != 5 {
		t.Fatalf("history request = %+v", hs)
	}
	raw, err := proto.Marshal(hs)
	if err != nil {
		t.Fatal(err)
	}
	foundMode := false
	for len(raw) > 0 {
		field, typ, m := protowire.ConsumeTag(raw)
		if m < 0 {
			t.Fatalf("consume tag: %d", m)
		}
		raw = raw[m:]
		switch typ {
		case protowire.VarintType:
			v, vn := protowire.ConsumeVarint(raw)
			if vn < 0 {
				t.Fatalf("consume varint: %d", vn)
			}
			if field == 8 && v == 1 {
				foundMode = true
			}
			raw = raw[vn:]
		case protowire.BytesType:
			_, bn := protowire.ConsumeBytes(raw)
			if bn < 0 {
				t.Fatalf("consume bytes: %d", bn)
			}
			raw = raw[bn:]
		default:
			t.Fatalf("unexpected wire type %d", typ)
		}
	}
	if !foundMode {
		t.Fatal("mode field 8=1 not present in marshalled request")
	}
}

func TestRecoveryWatcherMarksTargetUnavailableAfterEmptyHistoryResponse(t *testing.T) {
	repo := &mediaRecoveryRepo{row: &message_model.Message{
		MessageID: "MSG1", MessageType: "image", ChatJid: "5511999999999@s.whatsapp.net",
		SenderJid: "5511999999999@s.whatsapp.net",
	}}
	svc := &messageService{
		messageRepository: repo,
		whatsmeowService:  &fakeHistorySyncService{at: time.Now()},
	}
	svc.startRecoveryWatcher(&instance_model.Instance{Id: "inst"}, "MSG1", "5511999999999@s.whatsapp.net", time.Now().Add(-time.Second))
	time.Sleep(1700 * time.Millisecond)
	if len(repo.unavailableMarked) != 1 || repo.unavailableMarked[0] != "MSG1" {
		t.Fatalf("unavailableMarked = %v", repo.unavailableMarked)
	}
}

func TestRecoverChatMediaReportsUnavailableHistoryMedia(t *testing.T) {
	repo := &mediaRecoveryRepo{missingRows: []message_model.Message{{
		MessageID: "IMG1", MessageType: "image", ChatJid: "5511999999999@s.whatsapp.net",
		SenderJid: "5511999999999@s.whatsapp.net", MediaRef: message_content.MediaRefUnavailableJSON(),
	}}}
	svc := &messageService{messageRepository: repo}
	result, err := svc.RecoverChatMedia(
		&RecoverChatMediaStruct{Chat: "5511999999999@s.whatsapp.net"},
		&instance_model.Instance{Id: "inst"},
	)
	if err != nil {
		t.Fatalf("RecoverChatMedia: %v", err)
	}
	if result == nil || result.Status != MediaRecoveryRecovered || result.Total != 1 ||
		result.Pending != 0 || result.Unavailable != 1 {
		t.Fatalf("result = %+v", result)
	}
}

func TestRecoverChatMediaWithNothingMissing(t *testing.T) {
	svc := &messageService{messageRepository: &mediaRecoveryRepo{}}
	result, err := svc.RecoverChatMedia(
		&RecoverChatMediaStruct{Chat: "5511999999999@s.whatsapp.net"},
		&instance_model.Instance{Id: "inst"},
	)
	if err != nil {
		t.Fatalf("RecoverChatMedia: %v", err)
	}
	if result == nil || result.Status != MediaRecoveryRecovered || result.Total != 0 {
		t.Fatalf("result = %+v", result)
	}
	if _, err := svc.RecoverChatMedia(&RecoverChatMediaStruct{Chat: "not a jid"}, &instance_model.Instance{Id: "inst"}); err == nil {
		t.Fatal("invalid chat should fail")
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
