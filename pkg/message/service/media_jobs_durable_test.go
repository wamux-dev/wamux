package message_service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	backgroundjobs "github.com/wamux-dev/wamux/pkg/backgroundjobs"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	message_content "github.com/wamux-dev/wamux/pkg/message/content"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
)

func newDurableMessageStore(t *testing.T) *backgroundjobs.Store {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/message-jobs.db"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&backgroundjobs.Job{}); err != nil {
		t.Fatal(err)
	}
	return backgroundjobs.NewStore(db)
}

func TestDurableMediaRecoveryJobIsPersisted(t *testing.T) {
	store := newDurableMessageStore(t)
	repo := &mediaRecoveryRepo{missingRows: []message_model.Message{{
		MessageID: "IMG1", MessageType: "image", ChatJid: "5511999999999@s.whatsapp.net",
		SenderJid: "5511999999999@s.whatsapp.net", MediaRef: message_content.MediaRefUnavailableJSON(),
	}}}
	svc := &messageService{messageRepository: repo}
	svc.SetJobRuntime(store, "node-1", nil)
	inst := &instance_model.Instance{Id: "inst"}
	result, err := svc.RecoverChatMedia(&RecoverChatMediaStruct{Chat: "5511999999999@s.whatsapp.net"}, inst)
	if err != nil {
		t.Fatalf("RecoverChatMedia: %v", err)
	}
	if result == nil || result.JobID == "" || result.Status != MediaRecoveryRecovered || result.Unavailable != 1 {
		t.Fatalf("result = %+v", result)
	}
	row, err := store.Get(context.Background(), result.JobID)
	if err != nil || row.Status != backgroundjobs.StatusCompleted {
		t.Fatalf("persisted row = %+v, err=%v", row, err)
	}
	var state MediaRecoveryJob
	if err := json.Unmarshal([]byte(row.State), &state); err != nil || state.Status != MediaRecoveryJobPartial || state.Unavailable != 1 {
		t.Fatalf("state = %+v err=%v", state, err)
	}
	jobs := svc.ListMediaRecoveryJobs(inst)
	if len(jobs) != 1 || jobs[0].JobID != result.JobID || jobs[0].Status != MediaRecoveryJobPartial {
		t.Fatalf("jobs = %+v", jobs)
	}
}

func TestDurableMediaAuditRunsAndPersistsState(t *testing.T) {
	store := newDurableMessageStore(t)
	repo := &mediaRecoveryRepo{statsRows: []message_repository.MediaRecoveryChatStats{{
		ChatJid: "5511999999999@s.whatsapp.net", Total: 3, Recoverable: 1, NeedsHistorySync: 1, Unavailable: 1,
	}}}
	svc := &messageService{messageRepository: repo}
	svc.SetJobRuntime(store, "node-1", nil)
	t.Cleanup(func() {
		if svc.jobRunner != nil {
			_ = svc.jobRunner.Drain(context.Background())
		}
	})
	inst := &instance_model.Instance{Id: "inst"}
	recover := false
	started, err := svc.StartMediaAudit(&MediaAuditRequestStruct{Recover: &recover}, inst)
	if err != nil {
		t.Fatalf("StartMediaAudit: %v", err)
	}
	if started.JobID == "" || started.Status != MediaAuditRunning || started.Totals.Total != 3 {
		t.Fatalf("started = %+v", started)
	}
	active, err := svc.StartMediaAudit(&MediaAuditRequestStruct{Recover: &recover}, inst)
	if err != nil || active.JobID != started.JobID {
		t.Fatalf("active audit = %+v, err=%v", active, err)
	}
	deadline := time.Now().Add(3 * time.Second)
	var finished *MediaAuditState
	var finalRow *backgroundjobs.Job
	for time.Now().Before(deadline) {
		got, err := svc.GetMediaAudit(inst)
		row, rowErr := store.Get(context.Background(), started.JobID)
		// The handler marks the state completed before the runner finalizes
		// the durable row, so wait for both under the race detector.
		if err == nil && rowErr == nil && got.Status == MediaAuditCompleted &&
			row.Status == backgroundjobs.StatusCompleted {
			finished = got
			finalRow = row
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if finished == nil || len(finished.Chats) != 1 || finished.Chats[0].Status != "classified" || finished.Processed == 0 {
		t.Fatalf("finished = %+v, row = %+v", finished, finalRow)
	}

	// Cancel a queued audit row from another instance without letting the
	// worker claim it first (deferred run_after).
	cancelInst := &instance_model.Instance{Id: "inst-cancel"}
	state := MediaAuditState{
		JobID: "audit-cancel", Status: MediaAuditRunning, UpdatedAt: time.Now(), Recover: true, Limit: 20,
		Chats: []MediaAuditChatState{},
	}
	stateRaw, _ := json.Marshal(&state)
	future := time.Now().UTC().Add(time.Hour)
	if err := store.Create(context.Background(), &backgroundjobs.Job{
		ID: "audit-cancel", InstanceID: cancelInst.Id, Kind: backgroundjobsKindMediaAudit,
		Status: backgroundjobs.StatusQueued, Payload: `{"limit":20,"recover":true}`, State: string(stateRaw),
		MaxAttempts: 3, RunAfter: &future, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	cancelled, err := svc.CancelMediaAudit(cancelInst)
	if err != nil || cancelled.Status != MediaAuditCancelled || cancelled.JobID != "audit-cancel" {
		t.Fatalf("cancelled = %+v, err=%v", cancelled, err)
	}
	cancelRow, _ := store.Get(context.Background(), "audit-cancel")
	if cancelRow.Status != backgroundjobs.StatusCancelled {
		t.Fatalf("cancel row = %+v", cancelRow)
	}
}
