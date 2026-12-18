package chat_service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/polymorfa/hypermeow"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	backgroundjobs "github.com/wamux-dev/wamux/pkg/backgroundjobs"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
)

func newDurableChatStore(t *testing.T) *backgroundjobs.Store {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/chat-jobs.db"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&backgroundjobs.Job{}); err != nil {
		t.Fatal(err)
	}
	return backgroundjobs.NewStore(db)
}

func TestDurableHistorySyncJobLifecycleAndRestartResume(t *testing.T) {
	oldInterval, oldTimeout, oldPoll, oldBackoff := historySyncJobMinInterval, historySyncJobResponseTimeout, historySyncJobPollInterval, historySyncJobRetryBackoff
	historySyncJobMinInterval = 0
	historySyncJobResponseTimeout = time.Second
	historySyncJobPollInterval = 5 * time.Millisecond
	historySyncJobRetryBackoff = 5 * time.Millisecond
	t.Cleanup(func() {
		historySyncJobMinInterval, historySyncJobResponseTimeout, historySyncJobPollInterval, historySyncJobRetryBackoff = oldInterval, oldTimeout, oldPoll, oldBackoff
	})
	store := newDurableChatStore(t)
	inst := &instance_model.Instance{Id: "inst-durable"}
	var sent atomic.Int32
	hooks := func() *chatService {
		c := &chatService{
			historyJobSender: func(context.Context, *HistorySyncRequestStruct, *instance_model.Instance) (*whatsmeow.SendResponse, error) {
				sent.Add(1)
				return &whatsmeow.SendResponse{}, nil
			},
			historyJobResponse: func(string, string) (time.Time, int) {
				if sent.Load() > 0 {
					return time.Now().Add(time.Millisecond), int(sent.Load()) + 6
				}
				return time.Time{}, 0
			},
		}
		c.SetJobRuntime(store, "node-1", nil)
		return c
	}
	c := hooks()
	t.Cleanup(func() {
		if c.jobRunner != nil {
			_ = c.jobRunner.Drain(context.Background())
		}
	})
	job, err := c.CreateHistorySyncJob(&HistorySyncRequestStruct{Chat: "5511999999999@s.whatsapp.net", Count: 5}, inst)
	if err != nil {
		t.Fatalf("CreateHistorySyncJob: %v", err)
	}
	waitHistoryStatus := func(svc *chatService, id string, want string) *HistorySyncJob {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			got, err := svc.GetHistorySyncJob(id, inst)
			if err == nil && got.Status == want {
				return got
			}
			time.Sleep(5 * time.Millisecond)
		}
		got, gerr := svc.GetHistorySyncJob(id, inst)
		t.Fatalf("job %s did not reach %s; got=%+v err=%v", id, want, got, gerr)
		return nil
	}
	done := waitHistoryStatus(c, job.ID, HistorySyncJobCompleted)
	if done.Messages != 7 || done.Attempts != 1 {
		t.Fatalf("completed = %+v", done)
	}
	row, err := store.Get(context.Background(), job.ID)
	if err != nil || row.Status != backgroundjobs.StatusCompleted || row.Attempts != 1 {
		t.Fatalf("persisted row = %+v, err=%v", row, err)
	}
	if list := c.ListHistorySyncJobs(inst); len(list) != 1 || list[0].ID != job.ID {
		t.Fatalf("durable list = %+v", list)
	}

	// Simulate a process restart with an interrupted job owned by the same
	// node: StartBackgroundJobs requeues it and the handler resumes to
	// completion with the next attempt number.
	resumeID := "resume-job-1"
	resumeState := HistorySyncJob{
		ID: resumeID, InstanceID: inst.Id, Chat: "5511888888888@s.whatsapp.net", ChatKey: "5511888888888@s.whatsapp.net",
		Status: HistorySyncJobWaiting, Count: 10, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	stateRaw, _ := json.Marshal(&resumeState)
	payloadRaw, _ := json.Marshal(historyJobPayload{
		Request: &HistorySyncRequestStruct{Chat: resumeState.Chat, Count: 10},
		ChatKey: resumeState.ChatKey,
	})
	now := time.Now().UTC()
	if err := store.Create(context.Background(), &backgroundjobs.Job{
		ID: resumeID, InstanceID: inst.Id, Kind: backgroundjobsKindHistorySync,
		Status: backgroundjobs.StatusRunning, Payload: string(payloadRaw), State: string(stateRaw),
		Attempts: 1, MaxAttempts: 3, OwnerID: "node-1", LeaseUntil: &now,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	sent.Store(0)
	c2 := hooks()
	t.Cleanup(func() {
		if c2.jobRunner != nil {
			_ = c2.jobRunner.Drain(context.Background())
		}
	})
	c2.StartBackgroundJobs()
	resumed := waitHistoryStatus(c2, resumeID, HistorySyncJobCompleted)
	if resumed.Attempts != 2 || resumed.Messages != 7 {
		t.Fatalf("resumed job = %+v", resumed)
	}

	// Cancel a queued/waiting job behind the rate limit, then resume it.
	historySyncJobMinInterval = time.Hour
	second, err := c2.CreateHistorySyncJob(&HistorySyncRequestStruct{Chat: "5511777777777@s.whatsapp.net", Count: 10}, inst)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := c2.CancelHistorySyncJob(second.ID, inst)
	if err != nil || cancelled.Status != HistorySyncJobCancelled {
		t.Fatalf("cancel = %+v, err=%v", cancelled, err)
	}
	cancelRow, _ := store.Get(context.Background(), second.ID)
	if cancelRow.Status != backgroundjobs.StatusCancelled || !cancelRow.CancelRequested {
		t.Fatalf("cancelled row = %+v", cancelRow)
	}
	historySyncJobMinInterval = 0
	resumedSecond, err := c2.ResumeHistorySyncJob(second.ID, inst)
	if err != nil || resumedSecond.Status != HistorySyncJobQueued || resumedSecond.Attempts != 0 {
		t.Fatalf("resume = %+v, err=%v", resumedSecond, err)
	}
	waitHistoryStatus(c2, second.ID, HistorySyncJobCompleted)

	// Queue limit: active rows for an instance reject a new job.
	fullInst := &instance_model.Instance{Id: "inst-full"}
	future := time.Now().UTC().Add(time.Hour)
	for i := 0; i < historySyncJobMaxActive; i++ {
		if err := store.Create(context.Background(), &backgroundjobs.Job{
			ID: fmt.Sprintf("full-%d", i), InstanceID: fullInst.Id, Kind: backgroundjobsKindHistorySync,
			Status: backgroundjobs.StatusQueued, Payload: "{}", State: "{}", MaxAttempts: 3,
			RunAfter: &future, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c2.CreateHistorySyncJob(&HistorySyncRequestStruct{Chat: "5511666666666@s.whatsapp.net"}, fullInst); !errors.Is(err, ErrHistorySyncQueueFull) {
		t.Fatalf("queue full err = %v", err)
	}
}
