package chat_service

import (
	"context"
	"testing"
	"time"

	"github.com/polymorfa/hypermeow"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
)

func TestHistorySyncJobQueueLifecycle(t *testing.T) {
	oldInterval, oldTimeout, oldPoll, oldBackoff := historySyncJobMinInterval, historySyncJobResponseTimeout, historySyncJobPollInterval, historySyncJobRetryBackoff
	historySyncJobPollInterval = 5 * time.Millisecond
	historySyncJobResponseTimeout = time.Second
	historySyncJobRetryBackoff = 5 * time.Millisecond
	t.Cleanup(func() {
		historySyncJobMinInterval, historySyncJobResponseTimeout, historySyncJobPollInterval, historySyncJobRetryBackoff = oldInterval, oldTimeout, oldPoll, oldBackoff
	})

	sent := 0
	c := &chatService{
		historyJobSender: func(context.Context, *HistorySyncRequestStruct, *instance_model.Instance) (*whatsmeow.SendResponse, error) {
			sent++
			return &whatsmeow.SendResponse{}, nil
		},
		historyJobResponse: func(string, string) (time.Time, int) {
			if sent > 0 {
				return time.Now().Add(time.Millisecond), 7
			}
			return time.Time{}, 0
		},
	}
	inst := &instance_model.Instance{Id: "inst"}
	job, err := c.CreateHistorySyncJob(&HistorySyncRequestStruct{Chat: "5511999999999@s.whatsapp.net", Count: 5}, inst)
	if err != nil {
		t.Fatalf("CreateHistorySyncJob: %v", err)
	}
	if job.Status != HistorySyncJobQueued || job.Count != 5 {
		t.Fatalf("created = %+v", job)
	}
	deadline := time.Now().Add(2 * time.Second)
	var done *HistorySyncJob
	for time.Now().Before(deadline) {
		got, err := c.GetHistorySyncJob(job.ID, inst)
		if err == nil && got.Status == HistorySyncJobCompleted {
			done = got
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if done == nil || done.Messages != 7 || done.Attempts != 1 {
		t.Fatalf("completed job = %+v", done)
	}
	if len(c.ListHistorySyncJobs(inst)) != 1 {
		t.Fatalf("list = %+v", c.ListHistorySyncJobs(inst))
	}

	// A second job waits behind the per-instance rate limit and can be
	// cancelled; resuming requeues it.
	historySyncJobMinInterval = time.Hour
	second, err := c.CreateHistorySyncJob(&HistorySyncRequestStruct{Chat: "5511888888888@s.whatsapp.net", Count: 10}, inst)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := c.CancelHistorySyncJob(second.ID, inst)
	if err != nil || cancelled.Status != HistorySyncJobCancelled {
		t.Fatalf("cancel = %+v, %v", cancelled, err)
	}
	historySyncJobMinInterval = 0
	resumed, err := c.ResumeHistorySyncJob(second.ID, inst)
	if err != nil || resumed.Status != HistorySyncJobQueued {
		t.Fatalf("resume = %+v, %v", resumed, err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, err := c.GetHistorySyncJob(second.ID, inst)
		if err == nil && got.Status == HistorySyncJobCompleted {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("resumed job did not complete")
}
