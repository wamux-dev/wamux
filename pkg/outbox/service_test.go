package outbox

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/polymorfa/hypermeow/types"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	"github.com/wamux-dev/wamux/pkg/ownership"
	send_service "github.com/wamux-dev/wamux/pkg/sendMessage/service"
)

// fakeStore mirrors the GormStore claim semantics in memory.
type fakeStore struct {
	mu         sync.Mutex
	jobs       map[string]*Job
	resetCalls int
}

func newFakeStore() *fakeStore { return &fakeStore{jobs: map[string]*Job{}} }

func (f *fakeStore) Insert(_ context.Context, job *Job) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs[job.ID] = job
	return nil
}

func (f *fakeStore) GetByIdempotencyKey(_ context.Context, instanceID, key string) (*Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, j := range f.jobs {
		if j.InstanceID == instanceID && j.IdempotencyKey != nil && *j.IdempotencyKey == key {
			cp := *j
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeStore) GetByID(_ context.Context, instanceID, id string) (*Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	if !ok || j.InstanceID != instanceID {
		return nil, ErrNotFound
	}
	cp := *j
	return &cp, nil
}

func (f *fakeStore) ClaimDue(_ context.Context, serverID string, now time.Time) (*Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var best *Job
	for _, j := range f.jobs {
		if j.Status != StatusQueued {
			continue
		}
		if j.NextAttemptAt != nil && j.NextAttemptAt.After(now) {
			continue
		}
		if best == nil || j.CreatedAt.Before(best.CreatedAt) {
			best = j
		}
	}
	if best == nil {
		return nil, nil
	}
	best.Status = StatusSending
	best.ServerID = serverID
	best.Attempts++
	best.UpdatedAt = now
	cp := *best
	return &cp, nil
}

func (f *fakeStore) MarkSent(_ context.Context, id, messageID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs[id].Status = StatusSent
	f.jobs[id].ResultMessageID = messageID
	f.jobs[id].ServerID = ""
	return nil
}

func (f *fakeStore) MarkRetry(_ context.Context, id, errText string, next time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs[id].Status = StatusQueued
	f.jobs[id].LastError = errText
	f.jobs[id].NextAttemptAt = &next
	f.jobs[id].ServerID = ""
	return nil
}

func (f *fakeStore) MarkFailed(_ context.Context, id, errText string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs[id].Status = StatusFailed
	f.jobs[id].LastError = errText
	f.jobs[id].ServerID = ""
	return nil
}

func (f *fakeStore) ReleaseClaim(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	j := f.jobs[id]
	j.Status = StatusQueued
	j.ServerID = ""
	next := time.Now().Add(ownershipRecheckDelay)
	j.NextAttemptAt = &next
	if j.Attempts > 0 {
		j.Attempts--
	}
	return nil
}

func (f *fakeStore) ResetStuck(_ context.Context, before time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resetCalls++
	var n int64
	for _, j := range f.jobs {
		if j.Status == StatusSending && j.UpdatedAt.Before(before) {
			j.Status = StatusQueued
			j.ServerID = ""
			n++
		}
	}
	return n, nil
}

type fakeSender struct {
	textCalls  int
	mediaCalls int
	failTimes  int
}

func (f *fakeSender) SendText(_ *send_service.TextStruct, _ *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	f.textCalls++
	if f.failTimes > 0 {
		f.failTimes--
		return nil, errors.New("whatsapp unreachable")
	}
	return &send_service.MessageSendStruct{Info: types.MessageInfo{ID: "WAMID-TEXT"}}, nil
}

func (f *fakeSender) SendMediaUrl(_ *send_service.MediaStruct, _ *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	f.mediaCalls++
	return &send_service.MessageSendStruct{Info: types.MessageInfo{ID: "WAMID-MEDIA"}}, nil
}

type fakeInstances struct{ inst *instance_model.Instance }

func (f fakeInstances) GetInstanceByID(id string) (*instance_model.Instance, error) {
	if f.inst == nil || f.inst.Id != id {
		return nil, errors.New("instance not found")
	}
	return f.inst, nil
}

type fakeOwnership struct {
	owner *ownership.Owner
	found bool
}

func (f fakeOwnership) WhoOwns(_ context.Context, _ string) (*ownership.Owner, bool, error) {
	return f.owner, f.found, nil
}

func newTestService(store Store, sender Sender, owner OwnershipChecker) *Service {
	return NewService(store, sender, fakeInstances{&instance_model.Instance{Id: "inst-1"}}, owner, "node-a", 1, time.Second, nil)
}

func TestEnqueueDeduplicatesByIdempotencyKey(t *testing.T) {
	svc := newTestService(newFakeStore(), &fakeSender{}, nil)
	ctx := context.Background()

	job, dup, err := svc.Enqueue(ctx, "inst-1", KindText, []byte(`{"number":"1","text":"hi"}`), "key-1")
	if err != nil {
		t.Fatal(err)
	}
	if dup {
		t.Fatal("first enqueue flagged duplicate")
	}
	again, dup, err := svc.Enqueue(ctx, "inst-1", KindText, []byte(`{"number":"1","text":"hi"}`), "key-1")
	if err != nil {
		t.Fatal(err)
	}
	if !dup || again.ID != job.ID {
		t.Fatalf("second enqueue = (%v, dup=%v), want same job dup=true", again.ID, dup)
	}
}

func TestProcessAvailableSendsAndMarksSent(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{}
	svc := newTestService(store, sender, nil)

	job, _, err := svc.Enqueue(context.Background(), "inst-1", KindText, []byte(`{"number":"5511","text":"hi"}`), "")
	if err != nil {
		t.Fatal(err)
	}
	if !svc.processAvailable(context.Background()) {
		t.Fatal("expected a job to be claimed")
	}
	got, err := store.GetByID(context.Background(), "inst-1", job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusSent || got.ResultMessageID != "WAMID-TEXT" {
		t.Fatalf("job = %+v, want sent/WAMID-TEXT", got)
	}
	if sender.textCalls != 1 {
		t.Fatalf("sender calls = %d, want 1", sender.textCalls)
	}
}

func TestProcessAvailableRetriesThenSucceeds(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{failTimes: 1}
	svc := newTestService(store, sender, nil)
	ctx := context.Background()

	job, _, err := svc.Enqueue(ctx, "inst-1", KindText, []byte(`{"number":"5511","text":"hi"}`), "")
	if err != nil {
		t.Fatal(err)
	}
	svc.processAvailable(ctx)
	got, _ := store.GetByID(ctx, "inst-1", job.ID)
	if got.Status != StatusQueued || got.Attempts != 1 || got.LastError == "" {
		t.Fatalf("after failure job = %+v, want queued/attempts=1/error set", got)
	}
	// Make the retry due and deliver.
	store.mu.Lock()
	store.jobs[job.ID].NextAttemptAt = nil
	store.mu.Unlock()
	svc.processAvailable(ctx)
	got, _ = store.GetByID(ctx, "inst-1", job.ID)
	if got.Status != StatusSent {
		t.Fatalf("after retry job status = %s, want sent", got.Status)
	}
}

func TestProcessAvailableSkipsOtherNodeLease(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{}
	owner := fakeOwnership{owner: &ownership.Owner{InstanceID: "inst-1", NodeID: "node-b"}, found: true}
	svc := newTestService(store, sender, owner)
	ctx := context.Background()

	job, _, err := svc.Enqueue(ctx, "inst-1", KindText, []byte(`{"number":"5511","text":"hi"}`), "")
	if err != nil {
		t.Fatal(err)
	}
	svc.processAvailable(ctx)
	got, _ := store.GetByID(ctx, "inst-1", job.ID)
	if got.Status != StatusQueued || got.Attempts != 0 {
		t.Fatalf("job = %+v, want released queued with no attempt burned", got)
	}
	if sender.textCalls != 0 {
		t.Fatal("sender must not be called for another node's instance")
	}
}

func TestProcessAvailableThrottlesStuckSweep(t *testing.T) {
	store := newFakeStore()
	svc := newTestService(store, &fakeSender{}, nil)
	ctx := context.Background()

	svc.processAvailable(ctx)
	svc.processAvailable(ctx)
	store.mu.Lock()
	calls := store.resetCalls
	store.mu.Unlock()
	if calls != 1 {
		t.Fatalf("ResetStuck calls in one interval = %d, want 1", calls)
	}

	svc.lastStuckSweep.Store(time.Now().Add(-stuckSweepInterval - time.Second).UnixNano())
	svc.processAvailable(ctx)
	store.mu.Lock()
	calls = store.resetCalls
	store.mu.Unlock()
	if calls != 2 {
		t.Fatalf("ResetStuck calls after interval = %d, want 2", calls)
	}
}

func TestEnqueueRejectsUnknownKind(t *testing.T) {
	svc := newTestService(newFakeStore(), &fakeSender{}, nil)
	if _, _, err := svc.Enqueue(context.Background(), "inst-1", "carrier-pigeon", []byte(`{}`), ""); err == nil {
		t.Fatal("expected error for unknown kind")
	}
}

var _ = uuid.NewString
