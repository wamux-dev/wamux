package message_repository

import (
	"encoding/json"
	"strings"
	"testing"

	message_content "github.com/wamux-dev/wamux/pkg/message/content"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
)

func TestAttachHistoryMediaRefsFillsOnlyMissingDescriptors(t *testing.T) {
	repo := NewMessageRepository(realDB(t))

	missing := contentRow("sem-media-missing", "older")
	missing.MessageType = "image"
	live := contentRow("sem-media-live", "live")
	live.MessageType = "image"
	live.MediaUrl = "/chat/media/sem-media-live"
	live.MediaRef = json.RawMessage(`{"type":"image","direct_path":"/old"}`)
	tomb := contentRow("sem-media-tomb", "")
	if err := repo.InsertMessages([]message_model.Message{missing, live, tomb}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.MarkMessageDeleted(tomb, []string{semChat}, true); err != nil {
		t.Fatal(err)
	}

	ref := json.RawMessage(`{"type":"image","direct_path":"/direct/new","media_key":"AQID"}`)
	attached, err := repo.AttachHistoryMediaRefs([]message_model.Message{
		{InstanceId: "sem", MessageID: "sem-media-missing", MediaRef: ref},
		{InstanceId: "sem", MessageID: "sem-media-live", MediaRef: json.RawMessage(`{"type":"image","direct_path":"/incoming"}`)},
		{InstanceId: "sem", MessageID: "sem-media-tomb", MediaRef: ref},
	})
	if err != nil {
		t.Fatalf("AttachHistoryMediaRefs: %v", err)
	}
	if attached != 1 {
		t.Fatalf("attached = %d, want 1", attached)
	}

	filled := storedRow(t, repo, "sem-media-missing")
	if !strings.Contains(string(filled.MediaRef), "/direct/new") {
		t.Fatalf("missing row media ref = %s", filled.MediaRef)
	}
	if !strings.Contains(string(storedRow(t, repo, "sem-media-live").MediaRef), "/old") {
		t.Fatalf("live media ref was overwritten: %s", storedRow(t, repo, "sem-media-live").MediaRef)
	}
	deleted := storedRow(t, repo, "sem-media-tomb")
	if deleted.MessageType != message_model.TypeDeleted || len(deleted.MediaRef) != 0 || string(deleted.MediaRef) == "null" {
		t.Fatalf("tombstone media ref = %+v", deleted)
	}
}

func TestListMissingMediaMessagesReturnsNewestMissingMedia(t *testing.T) {
	repo := NewMessageRepository(realDB(t))
	older := contentRow("sem-missing-older", "")
	older.MessageType = "image"
	older.Timestamp = "2026-10-01 10:00:00"
	newer := contentRow("sem-missing-newer", "")
	newer.MessageType = "video"
	newer.Timestamp = "2026-10-01 11:00:00"
	stored := contentRow("sem-missing-stored", "")
	stored.MessageType = "image"
	stored.MediaUrl = "/chat/media/sem-missing-stored"
	stored.Timestamp = "2026-10-01 12:00:00"
	text := contentRow("sem-missing-text", "hi")
	text.Timestamp = "2026-10-01 13:00:00"
	if err := repo.InsertMessages([]message_model.Message{older, newer, stored, text}); err != nil {
		t.Fatal(err)
	}
	rows, err := repo.ListMissingMediaMessages("sem", semChat, 10)
	if err != nil {
		t.Fatalf("ListMissingMediaMessages: %v", err)
	}
	if len(rows) != 2 || rows[0].MessageID != "sem-missing-newer" || rows[1].MessageID != "sem-missing-older" {
		t.Fatalf("rows = %+v", rows)
	}
	limited, err := repo.ListMissingMediaMessages("sem", semChat, 1)
	if err != nil || len(limited) != 1 || limited[0].MessageID != "sem-missing-newer" {
		t.Fatalf("limited rows = %+v, err=%v", limited, err)
	}
}

func TestMediaRecoveryStatsStoredListAndOlderNewer(t *testing.T) {
	repo := NewMessageRepository(realDB(t))
	older := contentRow("sem-stats-older", "hit")
	older.Timestamp = "2026-10-01 09:00:00"
	older.MessageType = "image"
	older.MediaRef = json.RawMessage(`{"type":"image","direct_path":"/direct/a","media_key":"AQID"}`)
	unavailable := contentRow("sem-stats-unavailable", "")
	unavailable.Timestamp = "2026-10-01 09:01:00"
	unavailable.MessageType = "video"
	unavailable.MediaRef = message_content.MediaRefUnavailableJSON()
	stored := contentRow("sem-stats-stored", "")
	stored.Timestamp = "2026-10-01 09:02:00"
	stored.MessageType = "document"
	stored.MediaUrl = "/chat/media/sem-stats-stored"
	if err := repo.InsertMessages([]message_model.Message{older, unavailable, stored}); err != nil {
		t.Fatal(err)
	}
	stats, err := repo.MediaRecoveryChatStats("sem", semChat, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 1 || stats[0].Total != 2 || stats[0].Recoverable != 1 || stats[0].Unavailable != 1 || stats[0].NeedsHistorySync != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	storedRows, err := repo.ListStoredMediaMessages("sem", semChat, 10)
	if err != nil || len(storedRows) != 1 || storedRows[0].MessageID != "sem-stats-stored" {
		t.Fatalf("stored rows = %+v, err=%v", storedRows, err)
	}
	storedOlder := storedRow(t, repo, "sem-stats-older")
	newer, err := repo.ListMessagesNewer("sem", semChat, storedOlder.Timestamp, storedOlder.Id, 10)
	if err != nil || len(newer) < 2 || newer[0].MessageID != "sem-stats-unavailable" {
		t.Fatalf("newer rows = %+v, err=%v", newer, err)
	}
}

func TestMarkMediaRefUnavailableOnlyMarksMissingMedia(t *testing.T) {
	repo := NewMessageRepository(realDB(t))
	row := contentRow("sem-unavailable-missing", "")
	row.MessageType = "image"
	live := contentRow("sem-unavailable-live", "")
	live.MessageType = "image"
	live.MediaUrl = "/chat/media/sem-unavailable-live"
	if err := repo.InsertMessages([]message_model.Message{row, live}); err != nil {
		t.Fatal(err)
	}
	ok, err := repo.MarkMediaRefUnavailable("sem", "sem-unavailable-missing")
	if err != nil || !ok {
		t.Fatalf("MarkMediaRefUnavailable = %v, %v", ok, err)
	}
	stored := storedRow(t, repo, "sem-unavailable-missing")
	if !message_content.IsMediaRefUnavailable(stored.MediaRef) {
		t.Fatalf("stored marker = %s", stored.MediaRef)
	}
	ok, err = repo.MarkMediaRefUnavailable("sem", "sem-unavailable-live")
	if err != nil || ok {
		t.Fatalf("stored media should not be marked: %v, %v", ok, err)
	}
}

func TestUpdateMessageMediaRecordAndSkipsTombstone(t *testing.T) {
	repo := NewMessageRepository(realDB(t))
	row := contentRow("sem-media-update", "")
	row.MessageType = "video"
	if err := repo.InsertMessage(row); err != nil {
		t.Fatal(err)
	}
	ok, err := repo.UpdateMessageMedia("sem", "sem-media-update", "/chat/media/sem-media-update", "video/mp4")
	if err != nil || !ok {
		t.Fatalf("UpdateMessageMedia = %v, %v", ok, err)
	}
	stored := storedRow(t, repo, "sem-media-update")
	if stored.MediaUrl != "/chat/media/sem-media-update" || stored.MediaMimetype != "video/mp4" {
		t.Fatalf("updated row = %+v", stored)
	}

	if _, err := repo.MarkMessageDeleted(*stored, []string{semChat}, true); err != nil {
		t.Fatal(err)
	}
	ok, err = repo.UpdateMessageMedia("sem", "sem-media-update", "/chat/media/restored", "video/mp4")
	if err != nil || ok {
		t.Fatalf("tombstone update = %v, %v; want false, nil", ok, err)
	}
	if got := storedRow(t, repo, "sem-media-update"); got.MessageType != message_model.TypeDeleted || got.MediaUrl != "" {
		t.Fatalf("tombstone restored: %+v", got)
	}
}

func TestGetNextMessageInChat(t *testing.T) {
	repo := NewMessageRepository(realDB(t))
	older := contentRow("sem-next-older", "old")
	older.Timestamp = "2026-10-01 10:00:00"
	newer := contentRow("sem-next-newer", "new")
	newer.Timestamp = "2026-10-01 11:00:00"
	if err := repo.InsertMessages([]message_model.Message{older, newer}); err != nil {
		t.Fatal(err)
	}
	storedOlder := storedRow(t, repo, "sem-next-older")
	next, err := repo.GetNextMessageInChat("sem", semChat, storedOlder.Timestamp, storedOlder.Id)
	if err != nil {
		t.Fatal(err)
	}
	if next == nil || next.MessageID != "sem-next-newer" {
		t.Fatalf("next = %+v", next)
	}
	last, err := repo.GetNextMessageInChat("sem", semChat, next.Timestamp, next.Id)
	if err != nil {
		t.Fatal(err)
	}
	if last != nil {
		t.Fatalf("expected no newer message, got %+v", last)
	}
}
