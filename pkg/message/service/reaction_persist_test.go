package message_service

import (
	"testing"
	"time"

	"github.com/felipeestevanatto/wamux/pkg/config"
	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
	"github.com/polymorfa/hypermeow/types"
)

func TestReactionHistoryRowShape(t *testing.T) {
	own := types.NewJID("5511000000000", types.DefaultUserServer)
	chat := types.NewJID("5511999999999", types.DefaultUserServer)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	row := reactionHistoryRow("inst-1", own, chat, "ENVELOPE1", "TARGET1", "👍", at)
	if row.MessageID != "ENVELOPE1" || row.InstanceId != "inst-1" {
		t.Fatalf("ids = %+v", row)
	}
	if row.MessageType != "reaction" || row.TextContent != "👍" || row.QuotedMessageID != "TARGET1" {
		t.Fatalf("reaction fields = %+v", row)
	}
	if !row.IsFromMe || row.Status != "Sent" || row.ChatJid != chat.String() || row.SenderJid != own.String() {
		t.Fatalf("routing fields = %+v", row)
	}
	if row.Timestamp != "2026-01-02 03:04:05" {
		t.Fatalf("timestamp = %q", row.Timestamp)
	}

	// A removal is stored as an empty emoji, like inbound removals.
	removed := reactionHistoryRow("inst-1", own, chat, "ENVELOPE2", "TARGET1", "", at)
	if removed.TextContent != "" || removed.QuotedMessageID != "TARGET1" {
		t.Fatalf("removal row = %+v", removed)
	}
}

func TestStoreReactionRowGatedOnDatabaseSaveMessages(t *testing.T) {
	logs := logger_wrapper.NewLoggerManager(&config.Config{LogDirectory: t.TempDir()})
	t.Cleanup(func() { _ = logs.GetLogger("inst-1").Close() })
	row := reactionHistoryRow("inst-1", types.EmptyJID, types.EmptyJID, "E1", "T1", "👍", time.Now())

	repo := &editRepo{}
	svc := &messageService{messageRepository: repo, loggerWrapper: logs}
	svc.storeReactionRow(row)
	if len(repo.stored) != 0 {
		t.Fatal("stored without config (must stay off when unconfigured)")
	}

	svc.config = &config.Config{DatabaseSaveMessages: false}
	svc.storeReactionRow(row)
	if len(repo.stored) != 0 {
		t.Fatal("stored with DATABASE_SAVE_MESSAGES=false")
	}

	svc.config = &config.Config{DatabaseSaveMessages: true}
	svc.storeReactionRow(row)
	if len(repo.stored) != 1 || repo.stored[0].QuotedMessageID != "T1" {
		t.Fatalf("stored = %+v, want the reaction row", repo.stored)
	}
}
