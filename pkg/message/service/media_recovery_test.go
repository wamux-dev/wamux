package message_service

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sync"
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
	storedRows        []message_model.Message
	olderRows         []message_model.Message
	newerRows         []message_model.Message
	galleryRows       []message_model.Message
	galleryFilters    []message_repository.GalleryFilter
	statsRows         []message_repository.MediaRecoveryChatStats
	updates           []string
	unavailableMarked []string
	updateErr         error
	updateDone        bool
	mu                sync.Mutex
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

func (r *mediaRecoveryRepo) MediaRecoveryChatStats(_, _ string, _ int) ([]message_repository.MediaRecoveryChatStats, error) {
	return r.statsRows, nil
}

func (r *mediaRecoveryRepo) ListStoredMediaMessages(_, _ string, _ int) ([]message_model.Message, error) {
	return r.storedRows, nil
}

func (r *mediaRecoveryRepo) ListMessagesFiltered(_, _ string, _ message_repository.MessageFilter) ([]message_model.Message, error) {
	return r.olderRows, nil
}

func (r *mediaRecoveryRepo) ListMessagesNewer(_, _, _, _ string, _ int) ([]message_model.Message, error) {
	return r.newerRows, nil
}

func (r *mediaRecoveryRepo) ListGalleryMessages(_, _ string, filter message_repository.GalleryFilter) ([]message_model.Message, error) {
	r.galleryFilters = append(r.galleryFilters, filter)
	limit := filter.Limit
	if limit > len(r.galleryRows) {
		limit = len(r.galleryRows)
	}
	return r.galleryRows[:limit], nil
}

func (r *mediaRecoveryRepo) MarkMediaRefUnavailable(_, messageID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.unavailableMarked = append(r.unavailableMarked, messageID)
	if r.row != nil && r.row.MessageID == messageID {
		r.row.MediaRef = message_content.MediaRefUnavailableJSON()
	}
	return true, nil
}

func (r *mediaRecoveryRepo) markedIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.unavailableMarked...)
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
	if marked := repo.markedIDs(); len(marked) != 1 || marked[0] != "MSG1" {
		t.Fatalf("unavailableMarked = %v", marked)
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
		result.Pending != 0 || result.Unavailable != 1 || result.JobID == "" {
		t.Fatalf("result = %+v", result)
	}
	jobs := svc.ListMediaRecoveryJobs(&instance_model.Instance{Id: "inst"})
	if len(jobs) != 1 || jobs[0].Unavailable != 1 || jobs[0].Status != MediaRecoveryJobPartial {
		t.Fatalf("jobs = %+v", jobs)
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

func TestMediaStateClassification(t *testing.T) {
	cases := []struct {
		name string
		row  message_model.Message
		want string
	}{
		{"stored", message_model.Message{MessageType: "image", MediaUrl: "/chat/media/m1"}, "stored"},
		{"non-media", message_model.Message{MessageType: "text"}, ""},
		{"unavailable", message_model.Message{MessageType: "image", MediaRef: message_content.MediaRefUnavailableJSON()}, "unavailable"},
		{"needs sync", message_model.Message{MessageType: "image"}, "needs_history_sync"},
	}
	for _, tc := range cases {
		if got := mediaStateOf(&tc.row); got != tc.want {
			t.Errorf("%s: mediaStateOf = %q, want %q", tc.name, got, tc.want)
		}
	}
	rows := []message_model.Message{{MessageType: "image"}, {MessageType: "text"}}
	annotateMediaStates(rows)
	if rows[0].MediaState != "needs_history_sync" || rows[1].MediaState != "" {
		t.Fatalf("annotated = %+v", rows)
	}
}

func TestFallbackHistoryRequestBuilders(t *testing.T) {
	recent := buildRecentConversationsRequest(25, 20)
	pm := recent.GetProtocolMessage()
	if pm == nil || pm.GetPeerDataOperationRequestMessage() == nil {
		t.Fatal("recent request missing peer message")
	}
	peer := pm.GetPeerDataOperationRequestMessage()
	if int32(peer.GetPeerDataOperationRequestType()) != 15 {
		t.Fatalf("recent type = %d", peer.GetPeerDataOperationRequestType())
	}
	raw, err := proto.Marshal(peer)
	if err != nil {
		t.Fatal(err)
	}
	foundRecent := false
	for len(raw) > 0 {
		field, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			t.Fatal("bad tag")
		}
		raw = raw[n:]
		if typ == protowire.BytesType {
			b, bn := protowire.ConsumeBytes(raw)
			if bn < 0 {
				t.Fatal("bad bytes")
			}
			if field == 13 {
				foundRecent = len(b) > 0
			}
			raw = raw[bn:]
		} else {
			_, vn := protowire.ConsumeVarint(raw)
			if vn < 0 {
				t.Fatal("bad varint")
			}
			raw = raw[vn:]
		}
	}
	if !foundRecent {
		t.Fatal("recentConversationsOnDemandRequest (field 13) missing")
	}

	full := buildFullHistorySyncOnDemandRequest()
	fp := full.GetProtocolMessage().GetPeerDataOperationRequestMessage()
	if fp.GetPeerDataOperationRequestType() != waE2E.PeerDataOperationRequestType_FULL_HISTORY_SYNC_ON_DEMAND {
		t.Fatalf("full type = %v", fp.GetPeerDataOperationRequestType())
	}
	if fp.GetFullHistorySyncOnDemandRequest().GetFullHistorySyncOnDemandConfig().GetHistoryDurationDays() != 365 {
		t.Fatalf("full config = %+v", fp.GetFullHistorySyncOnDemandRequest())
	}
}

func TestMediaAuditDryRunAndIdleStates(t *testing.T) {
	repo := &mediaRecoveryRepo{statsRows: []message_repository.MediaRecoveryChatStats{
		{ChatJid: "5511999999999@s.whatsapp.net", Total: 3, Recoverable: 1, NeedsHistorySync: 1, Unavailable: 1},
	}}
	svc := &messageService{messageRepository: repo}
	if idle, err := svc.GetMediaAudit(&instance_model.Instance{Id: "inst"}); err != nil || idle.Status != MediaAuditIdle {
		t.Fatalf("idle = %+v, err=%v", idle, err)
	}
	recover := false
	started, err := svc.StartMediaAudit(&MediaAuditRequestStruct{Recover: &recover}, &instance_model.Instance{Id: "inst"})
	if err != nil {
		t.Fatalf("StartMediaAudit: %v", err)
	}
	if started.Totals.Total != 3 || started.Totals.Chats != 1 || len(started.Chats) != 1 {
		t.Fatalf("started = %+v", started)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		state, _ := svc.GetMediaAudit(&instance_model.Instance{Id: "inst"})
		if state.Status == MediaAuditCompleted {
			if state.Chats[0].Processed == 0 || state.Chats[0].Status != "classified" {
				t.Fatalf("completed state = %+v", state)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("audit did not complete")
}

func TestGetHistoryContextReturnsCenteredWindow(t *testing.T) {
	target := &message_model.Message{
		Id: "id-target", MessageID: "TARGET", ChatJid: "5511999999999@s.whatsapp.net",
		MessageType: "image", Timestamp: "2026-01-02 10:00:00", MediaRef: message_content.MediaRefUnavailableJSON(),
	}
	repo := &mediaRecoveryRepo{
		row: target,
		olderRows: []message_model.Message{
			{Id: "id-o1", MessageID: "O1", ChatJid: target.ChatJid, Timestamp: "2026-01-02 09:59:59", MessageType: "text"},
			{Id: "id-o2", MessageID: "O2", ChatJid: target.ChatJid, Timestamp: "2026-01-02 09:59:58", MessageType: "text"},
		},
		newerRows: []message_model.Message{
			{Id: "id-n2", MessageID: "N2", ChatJid: target.ChatJid, Timestamp: "2026-01-02 10:00:02", MessageType: "text"},
			{Id: "id-n1", MessageID: "N1", ChatJid: target.ChatJid, Timestamp: "2026-01-02 10:00:01", MessageType: "text"},
		},
	}
	svc := &messageService{messageRepository: repo}
	result, err := svc.GetHistoryContext(
		&HistoryContextQuery{Chat: target.ChatJid, MessageID: "TARGET", Limit: 3},
		&instance_model.Instance{Id: "inst"},
	)
	if err != nil {
		t.Fatalf("GetHistoryContext: %v", err)
	}
	if result.TargetMessageID != "TARGET" || len(result.Messages) != 3 {
		t.Fatalf("result = %+v", result)
	}
	want := []string{"N1", "TARGET", "O1"}
	for i, id := range want {
		if result.Messages[i].MessageID != id {
			t.Fatalf("messages[%d] = %s, want %s (all=%v)", i, result.Messages[i].MessageID, id, result.Messages)
		}
	}
	if result.Messages[1].MediaState != "unavailable" || !result.HasOlder || !result.HasNewer {
		t.Fatalf("flags/state = %+v", result)
	}
	// At the newest edge the unused newer half of the window is filled with
	// older messages instead of returning a short page.
	edgeTarget := &message_model.Message{
		Id: "id-newest", MessageID: "NEWEST", ChatJid: "5511999999999@s.whatsapp.net",
		Timestamp: "2026-01-02 10:00:00", MessageType: "text",
	}
	repo.row = edgeTarget
	repo.newerRows = nil
	repo.olderRows = []message_model.Message{
		{Id: "id-o1", MessageID: "O1", ChatJid: edgeTarget.ChatJid, Timestamp: "2026-01-02 09:59:59", MessageType: "text"},
		{Id: "id-o2", MessageID: "O2", ChatJid: edgeTarget.ChatJid, Timestamp: "2026-01-02 09:59:58", MessageType: "text"},
		{Id: "id-o3", MessageID: "O3", ChatJid: edgeTarget.ChatJid, Timestamp: "2026-01-02 09:59:57", MessageType: "text"},
		{Id: "id-o4", MessageID: "O4", ChatJid: edgeTarget.ChatJid, Timestamp: "2026-01-02 09:59:56", MessageType: "text"},
	}
	edge, err := svc.GetHistoryContext(
		&HistoryContextQuery{Chat: edgeTarget.ChatJid, MessageID: "NEWEST", Limit: 5},
		&instance_model.Instance{Id: "inst"},
	)
	if err != nil || len(edge.Messages) != 5 || edge.Messages[0].MessageID != "NEWEST" {
		t.Fatalf("edge context = %+v, %v", edge, err)
	}
	// A target that belongs to a different chat is rejected.
	other, err := svc.GetHistoryContext(
		&HistoryContextQuery{Chat: "5511888888888@s.whatsapp.net", MessageID: "TARGET"},
		&instance_model.Instance{Id: "inst"},
	)
	if !errors.Is(err, ErrMessageContextNotFound) || other != nil {
		t.Fatalf("foreign chat target = %+v, %v", other, err)
	}
}

func TestArchiveChatMediaIncludesManifest(t *testing.T) {
	repo := &mediaRecoveryRepo{
		storedRows: []message_model.Message{{
			MessageID: "m1", Timestamp: "2026-01-02 10:00:00", MessageType: "image",
			FileName: "photo.jpg", FileSize: 10, MediaMimetype: "image/jpeg", MediaUrl: "/chat/media/m1",
		}},
		missingRows: []message_model.Message{{
			MessageID: "m2", Timestamp: "2026-01-02 10:01:00", MessageType: "image",
			MediaRef: message_content.MediaRefUnavailableJSON(),
		}},
	}
	svc := &messageService{messageRepository: repo}
	var buf bytes.Buffer
	written, err := svc.ArchiveChatMedia("5511999999999@s.whatsapp.net", &instance_model.Instance{Id: "inst"}, &buf)
	if err != nil {
		t.Fatalf("ArchiveChatMedia: %v", err)
	}
	if written != 0 {
		t.Fatalf("written = %d, want 0 without a local file", written)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "manifest.json" {
		t.Fatalf("entries = %+v", zr.File)
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(rc)
	rc.Close()
	var manifest struct {
		Stored  []map[string]any `json:"stored"`
		Missing []map[string]any `json:"missing"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Stored) != 1 || manifest.Stored[0]["message_id"] != "m1" || len(manifest.Missing) != 1 || manifest.Missing[0]["message_id"] != "m2" {
		t.Fatalf("manifest = %s", raw)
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

func TestGetMediaGalleryFilterForwardingAndPagination(t *testing.T) {
	repo := &mediaRecoveryRepo{galleryRows: []message_model.Message{
		{Id: "q1", MessageID: "M1", MessageType: "image", Timestamp: "2026-01-03 10:00:00",
			SenderJid: "5511999999999@s.whatsapp.net", MediaRef: message_content.MediaRefUnavailableJSON()},
		{Id: "q2", MessageID: "M2", MessageType: "image", Timestamp: "2026-01-02 10:00:00",
			SenderJid: "5511999999999@s.whatsapp.net", MediaUrl: "/chat/media/M2"},
		{Id: "q3", MessageID: "M3", MessageType: "image", Timestamp: "2026-01-02 09:00:00",
			SenderJid: "5511888888888@s.whatsapp.net"},
	}}
	svc := &messageService{messageRepository: repo}
	inst := &instance_model.Instance{Id: "inst"}
	page, err := svc.GetMediaGallery(&MediaGalleryQuery{
		Chat: "5511999999999@s.whatsapp.net", Limit: 2, Type: "image", Sender: "+5511999999999@s.whatsapp.net",
		State: "unavailable", From: "2026-01-01", Until: "2026-01-03",
	}, inst)
	if err != nil {
		t.Fatalf("GetMediaGallery: %v", err)
	}
	if len(repo.galleryFilters) != 1 {
		t.Fatalf("filters = %+v", repo.galleryFilters)
	}
	f := repo.galleryFilters[0]
	if f.Limit != 3 || f.Type != "image" || f.Sender != "5511999999999" || f.State != "unavailable" ||
		f.From != "2026-01-01 00:00:00" || f.Until != "2026-01-03 23:59:59" {
		t.Fatalf("forwarded filter = %+v", f)
	}
	if !page.HasMore || len(page.Messages) != 2 || page.NextCursor == nil || page.NextCursor.BeforeID != "q2" {
		t.Fatalf("page = %+v", page)
	}
	if page.Messages[0].MediaState != "unavailable" || page.Messages[1].MediaState != "stored" {
		t.Fatalf("states = %+v", page.Messages)
	}
	page2, err := svc.GetMediaGallery(&MediaGalleryQuery{
		Chat: "5511999999999@s.whatsapp.net", Limit: 3, Before: page.NextCursor.Before, BeforeID: page.NextCursor.BeforeID,
	}, inst)
	if err != nil || page2.HasMore {
		t.Fatalf("page2 = %+v, err=%v", page2, err)
	}
	if got := repo.galleryFilters[1]; got.Before != page.NextCursor.Before || got.BeforeID != page.NextCursor.BeforeID {
		t.Fatalf("cursor filter = %+v", got)
	}
	if _, err := svc.GetMediaGallery(&MediaGalleryQuery{Chat: "5511999999999@s.whatsapp.net", State: "bogus"}, inst); err == nil {
		t.Fatal("invalid state should fail")
	}
	if _, err := svc.GetMediaGallery(&MediaGalleryQuery{Chat: "5511999999999@s.whatsapp.net", From: "2026-01-04", Until: "2026-01-03"}, inst); err == nil {
		t.Fatal("invalid date range should fail")
	}
}

func TestGetHistoryContextDirectionalPages(t *testing.T) {
	target := &message_model.Message{
		Id: "id-target", MessageID: "TARGET", ChatJid: "5511999999999@s.whatsapp.net",
		MessageType: "text", Timestamp: "2026-01-02 10:00:00",
	}
	repo := &mediaRecoveryRepo{
		row: target,
		olderRows: []message_model.Message{
			{Id: "id-o3", MessageID: "O3", ChatJid: target.ChatJid, Timestamp: "2026-01-02 09:59:57", MessageType: "text"},
			{Id: "id-o2", MessageID: "O2", ChatJid: target.ChatJid, Timestamp: "2026-01-02 09:59:58", MessageType: "text"},
			{Id: "id-o1", MessageID: "O1", ChatJid: target.ChatJid, Timestamp: "2026-01-02 09:59:59", MessageType: "text"},
		},
		newerRows: []message_model.Message{
			{Id: "id-n1", MessageID: "N1", ChatJid: target.ChatJid, Timestamp: "2026-01-02 10:00:01", MessageType: "text"},
			{Id: "id-n2", MessageID: "N2", ChatJid: target.ChatJid, Timestamp: "2026-01-02 10:00:02", MessageType: "text"},
			{Id: "id-n3", MessageID: "N3", ChatJid: target.ChatJid, Timestamp: "2026-01-02 10:00:03", MessageType: "text"},
		},
	}
	svc := &messageService{messageRepository: repo}
	inst := &instance_model.Instance{Id: "inst"}
	older, err := svc.GetHistoryContext(&HistoryContextQuery{
		Chat: target.ChatJid, MessageID: "TARGET", Limit: 2, Direction: "older",
	}, inst)
	if err != nil || len(older.Messages) != 2 || !older.HasOlder || older.HasNewer ||
		older.Messages[0].MessageID != "O1" || older.Messages[1].MessageID != "O2" {
		t.Fatalf("older = %+v, err=%v", older, err)
	}
	newer, err := svc.GetHistoryContext(&HistoryContextQuery{
		Chat: target.ChatJid, MessageID: "TARGET", Limit: 2, Direction: "newer",
	}, inst)
	if err != nil || len(newer.Messages) != 2 || newer.HasOlder || !newer.HasNewer ||
		newer.Messages[0].MessageID != "N2" || newer.Messages[1].MessageID != "N1" {
		t.Fatalf("newer = %+v, err=%v", newer, err)
	}
	if _, err := svc.GetHistoryContext(&HistoryContextQuery{
		Chat: target.ChatJid, MessageID: "TARGET", Direction: "sideways",
	}, inst); err == nil {
		t.Fatal("invalid direction should fail")
	}
}

func TestContactInfoParsesPhoneWithoutLiveClient(t *testing.T) {
	svc := &messageService{}
	info, err := svc.ContactInfo(&instance_model.Instance{Id: "inst"}, "5511999999999@s.whatsapp.net")
	if err != nil {
		t.Fatalf("ContactInfo: %v", err)
	}
	if info.Jid != "5511999999999@s.whatsapp.net" || info.ChatJid != "5511999999999@s.whatsapp.net" ||
		info.Phone != "5511999999999" || info.Number != "5511999999999" || info.Name != "5511999999999" {
		t.Fatalf("info = %+v", info)
	}
	if _, err := svc.ContactInfo(&instance_model.Instance{Id: "inst"}, "not a jid"); err == nil {
		t.Fatal("invalid jid should fail")
	}
}
