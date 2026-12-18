package backgroundjobs

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/wamux-dev/wamux/pkg/ownership"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/jobs.db"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Job{}); err != nil {
		t.Fatal(err)
	}
	return NewStore(db)
}

func newJob(id, instanceID, kind string) *Job {
	return &Job{
		ID: id, InstanceID: instanceID, Kind: kind, Payload: "{}", State: "{}", MaxAttempts: 3, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
}

func TestStoreClaimLeaseRetryCancelAndQueueLimit(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.Create(ctx, newJob("j1", "inst-1", "history_sync")); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(ctx, newJob("j2", "inst-1", "history_sync")); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(ctx, newJob("j3", "inst-2", "history_sync")); err != nil {
		t.Fatal(err)
	}
	active, err := store.CountActive(ctx, "inst-1", "history_sync")
	if err != nil || active != 2 {
		t.Fatalf("active = %d, err=%v", active, err)
	}
	now := time.Now().UTC()
	first, err := store.ClaimNext(ctx, []string{"history_sync"}, "node-a", now, 30*time.Second)
	if err != nil || first == nil || first.ID != "j1" || first.Attempts != 1 || first.OwnerID != "node-a" {
		t.Fatalf("first claim = %+v, err=%v", first, err)
	}
	// Same instance cannot claim a second job while the first is running, but
	// another instance can.
	second, err := store.ClaimNext(ctx, []string{"history_sync"}, "node-b", now, 30*time.Second)
	if err != nil || second == nil || second.ID != "j3" || second.InstanceID != "inst-2" {
		t.Fatalf("second claim = %+v, err=%v", second, err)
	}
	if blocked, _ := store.ClaimNext(ctx, []string{"history_sync"}, "node-b", now, 30*time.Second); blocked != nil {
		t.Fatalf("claimed same instance while running: %+v", blocked)
	}
	if _, err := store.Cancel(ctx, "j2", "inst-1"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := store.RenewLease(ctx, "j1", "wrong-node", now.Add(time.Minute)); ok {
		t.Fatal("wrong owner renewed lease")
	}
	if ok, err := store.RenewLease(ctx, "j1", "node-a", now.Add(time.Minute)); err != nil || !ok {
		t.Fatalf("renew = %v, %v", ok, err)
	}
	// Retry releases ownership and increments the next attempt only on re-claim.
	next := now.Add(5 * time.Second)
	if ok, err := store.Retry(ctx, "j1", "node-a", "transient", next); err != nil || !ok {
		t.Fatalf("retry = %v, %v", ok, err)
	}
	job, _ := store.Get(ctx, "j1")
	if job.Status != StatusQueued || job.Attempts != 1 || job.OwnerID != "" || job.Error != "transient" {
		t.Fatalf("after retry = %+v", job)
	}
	if early, _ := store.ClaimNext(ctx, []string{"history_sync"}, "node-a", now.Add(time.Second), 30*time.Second); early != nil {
		t.Fatalf("claimed retry before run_after: %+v", early)
	}
	reclaimed, err := store.ClaimNext(ctx, []string{"history_sync"}, "node-a", next.Add(time.Second), 30*time.Second)
	if err != nil || reclaimed == nil || reclaimed.ID != "j1" || reclaimed.Attempts != 2 {
		t.Fatalf("reclaimed = %+v, err=%v", reclaimed, err)
	}
	// A cancelled running job drops its lease and cannot be finished/retried by
	// the old owner.
	cancelled, err := store.Cancel(ctx, "j1", "inst-1")
	if err != nil || cancelled.Status != StatusCancelled || !cancelled.CancelRequested {
		t.Fatalf("cancel = %+v, err=%v", cancelled, err)
	}
	if ok, _ := store.Finish(ctx, "j1", "node-a", StatusCompleted, ""); ok {
		t.Fatal("cancelled job was completed by old owner")
	}
	if ok, _ := store.UpdateOwned(ctx, "j1", "node-a", map[string]any{"state": "x"}); ok {
		t.Fatal("cancelled job was updated by old owner")
	}
	resumed, err := store.Resume(ctx, "j1", "inst-1")
	if err != nil || resumed.Status != StatusQueued || resumed.Attempts != 0 || resumed.Error != "" {
		t.Fatalf("resume = %+v, err=%v", resumed, err)
	}
	// Lease expiration requeues owned/running jobs.
	running, _ := store.ClaimNext(ctx, []string{"history_sync"}, "node-a", now.Add(time.Hour), time.Second)
	if running == nil {
		t.Fatal("expected to claim resumed job")
	}
	if n, err := store.RequeueExpired(ctx, now.Add(time.Hour+2*time.Second)); err != nil || n != 2 {
		t.Fatalf("requeue expired = %d, %v", n, err)
	}
	expired, _ := store.Get(ctx, "j1")
	if expired.Status != StatusQueued || expired.OwnerID != "" || expired.Error == "" {
		t.Fatalf("after expiry = %+v", expired)
	}
	if _, err := store.Get(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing err = %v", err)
	}
}

func TestStoreRequeueOwnedAndPrune(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.Create(ctx, newJob("owned", "inst", "media_audit")); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	claimed, err := store.ClaimNext(ctx, []string{"media_audit"}, "node-1", now, time.Minute)
	if err != nil || claimed == nil {
		t.Fatalf("claim = %+v, %v", claimed, err)
	}
	if n, err := store.RequeueOwnedByNode(ctx, "node-1", now); err != nil || n != 1 {
		t.Fatalf("requeue owned = %d, %v", n, err)
	}
	row, _ := store.Get(ctx, "owned")
	if row.Status != StatusQueued || row.OwnerID != "" {
		t.Fatalf("after requeue owned = %+v", row)
	}
	oldFinished := newJob("old", "inst", "media_audit")
	oldFinished.Status = StatusCompleted
	finished := time.Now().UTC().Add(-48 * time.Hour)
	oldFinished.FinishedAt = &finished
	if err := store.Create(ctx, oldFinished); err != nil {
		t.Fatal(err)
	}
	if n, err := store.PruneFinishedBefore(ctx, time.Now().UTC().Add(-24*time.Hour)); err != nil || n != 1 {
		t.Fatalf("prune = %d, %v", n, err)
	}
	if _, err := store.Get(ctx, "old"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old job still exists: %v", err)
	}
}

func TestRunnerRetriesAndCompletesJobs(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.Create(ctx, newJob("r1", "inst", "kind")); err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int32
	done := make(chan string, 1)
	runner := &Runner{
		Store:        store,
		Kinds:        []string{"kind"},
		OwnerID:      "node-1",
		Poll:         20 * time.Millisecond,
		Workers:      1,
		RetryBackoff: 10 * time.Millisecond,
		Handler: func(_ context.Context, job *Job) error {
			if attempts.Add(1) == 1 {
				return errors.New("temporary failure")
			}
			done <- job.ID
			return nil
		},
	}
	runner.Start()
	defer runner.Drain(context.Background())
	select {
	case id := <-done:
		if id != "r1" {
			t.Fatalf("completed id = %s", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("runner did not complete retried job")
	}
	deadline := time.Now().Add(time.Second)
	for {
		row, _ := store.Get(ctx, "r1")
		if row.Status == StatusCompleted && row.Attempts == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job not completed: %+v", row)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type fakeOwnerChecker struct {
	owner *ownership.Owner
	found bool
}

func (f *fakeOwnerChecker) WhoOwns(context.Context, string) (*ownership.Owner, bool, error) {
	return f.owner, f.found, nil
}

func TestRunnerDefersJobsOwnedByAnotherNode(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.Create(ctx, newJob("owned-job", "inst-1", "kind")); err != nil {
		t.Fatal(err)
	}
	checker := &fakeOwnerChecker{
		found: true,
		owner: &ownership.Owner{InstanceID: "inst-1", NodeID: "node-other", LeaseExpires: time.Now().Add(time.Minute)},
	}
	var runs atomic.Int32
	runner := &Runner{
		Store: store, Kinds: []string{"kind"}, OwnerID: "node-1", Ownership: checker,
		Poll: 15 * time.Millisecond, Workers: 1, RetryBackoff: 10 * time.Millisecond, OwnershipDelay: 60 * time.Millisecond,
		Handler: func(context.Context, *Job) error {
			runs.Add(1)
			return nil
		},
	}
	runner.Start()
	defer runner.Drain(context.Background())
	deadline := time.Now().Add(60 * time.Millisecond)
	for time.Now().Before(deadline) {
		if runs.Load() != 0 {
			t.Fatal("job ran while another node owned the instance")
		}
		time.Sleep(5 * time.Millisecond)
	}
	row, _ := store.Get(ctx, "owned-job")
	if row.Status != StatusQueued || row.RunAfter == nil {
		t.Fatalf("deferred job = %+v", row)
	}
	checker.owner = &ownership.Owner{InstanceID: "inst-1", NodeID: "node-1", LeaseExpires: time.Now().Add(time.Minute)}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		row, _ = store.Get(ctx, "owned-job")
		if row.Status == StatusCompleted && runs.Load() == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job did not run after ownership moved back: %+v runs=%d", row, runs.Load())
}
