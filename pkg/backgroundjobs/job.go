// Package backgroundjobs provides a PostgreSQL/SQLite-backed durable work
// queue shared by the manager's background features: history-sync jobs,
// media-recovery jobs and media-audit runs.
//
// Each job is owned by at most one worker at a time through a lease. Workers
// must belong to the node that owns the job's instance (when an ownership
// checker is configured); claims from other nodes are released back to the
// queue. Leases are renewed by the runner while a handler runs, so a crashed
// worker's job is automatically resumed by another healthy node once the lease
// expires.
package backgroundjobs

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"
)

const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusWaiting   = "waiting"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// ActiveStatuses are the statuses that still occupy a queue slot.
var ActiveStatuses = []string{StatusQueued, StatusRunning, StatusWaiting}

// ErrNotFound means the job does not exist for the requested instance.
var ErrNotFound = errors.New("background job not found")

// ErrTimeout is returned by handlers whose in-job wait timed out. The runner
// retries it under the normal attempt budget and keeps the final status as
// failed if attempts are exhausted (the handler stores its domain timeout
// state for the API).
var ErrTimeout = errors.New("background job timed out")

// Job is one persisted background work item. Payload and State are JSON
// documents owned by the domain; the generic queue only uses the lifecycle
// columns.
type Job struct {
	ID              string     `gorm:"primaryKey;type:text"`
	InstanceID      string     `gorm:"column:instance_id;type:text;not null;index"`
	Kind            string     `gorm:"column:kind;type:text;not null;index"`
	Status          string     `gorm:"column:status;type:text;not null;default:queued;index"`
	Payload         string     `gorm:"column:payload;type:text;not null;default:''"`
	State           string     `gorm:"column:state;type:text;not null;default:''"`
	Attempts        int        `gorm:"column:attempts;not null;default:0"`
	MaxAttempts     int        `gorm:"column:max_attempts;not null;default:3"`
	OwnerID         string     `gorm:"column:owner_id;type:text;not null;default:''"`
	LeaseUntil      *time.Time `gorm:"column:lease_until"`
	RunAfter        *time.Time `gorm:"column:run_after"`
	CancelRequested bool       `gorm:"column:cancel_requested;not null;default:false"`
	Error           string     `gorm:"column:error;type:text;not null;default:''"`
	StartedAt       *time.Time `gorm:"column:started_at"`
	FinishedAt      *time.Time `gorm:"column:finished_at"`
	CreatedAt       time.Time  `gorm:"column:created_at;not null"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;not null"`
}

// TableName pins the table created by migration 0053.
func (Job) TableName() string { return "background_jobs" }

// Store is the GORM persistence layer for background jobs.
type Store struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

func (s *Store) DB() *gorm.DB { return s.db }

func (s *Store) Create(ctx context.Context, job *Job) error {
	now := time.Now().UTC()
	if job.ID == "" {
		return errors.New("background job id is required")
	}
	if job.InstanceID == "" || job.Kind == "" {
		return errors.New("background job instance_id and kind are required")
	}
	if job.Status == "" {
		job.Status = StatusQueued
	}
	if job.MaxAttempts <= 0 {
		job.MaxAttempts = 3
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = now
	}
	if job.UpdatedAt.IsZero() {
		job.UpdatedAt = now
	}
	return s.db.WithContext(ctx).Create(job).Error
}

func (s *Store) Get(ctx context.Context, id string) (*Job, error) {
	var job Job
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&job).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *Store) GetForInstance(ctx context.Context, id, instanceID string) (*Job, error) {
	var job Job
	err := s.db.WithContext(ctx).Where("id = ? AND instance_id = ?", id, instanceID).First(&job).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *Store) ListForInstance(ctx context.Context, instanceID, kind string, limit int) ([]Job, error) {
	if limit <= 0 {
		limit = 50
	}
	var jobs []Job
	query := s.db.WithContext(ctx).Where("instance_id = ?", instanceID)
	if kind != "" {
		query = query.Where("kind = ?", kind)
	}
	err := query.Order("created_at DESC").Order("updated_at DESC").Limit(limit).Find(&jobs).Error
	return jobs, err
}

func (s *Store) CountActive(ctx context.Context, instanceID, kind string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&Job{}).
		Where("instance_id = ? AND kind = ? AND status IN ?", instanceID, kind, ActiveStatuses).
		Count(&count).Error
	return count, err
}

// ClaimNext atomically claims the oldest due queued job for kinds and assigns
// it to ownerID until now+lease. It skips instances that already have a live
// running/waiting job of the same kind so each instance has at most one active
// job per kind across the cluster.
func (s *Store) ClaimNext(ctx context.Context, kinds []string, ownerID string, now time.Time, lease time.Duration) (*Job, error) {
	if len(kinds) == 0 {
		return nil, nil
	}
	if lease <= 0 {
		lease = 30 * time.Second
	}
	now = now.UTC()
	leaseUntil := now.Add(lease)
	for range 8 {
		var job Job
		err := s.db.WithContext(ctx).
			Where("kind IN ? AND status = ? AND (run_after IS NULL OR run_after <= ?)", kinds, StatusQueued, now).
			Where("attempts < max_attempts").
			Where(`NOT EXISTS (
				SELECT 1 FROM background_jobs running
				WHERE running.instance_id = background_jobs.instance_id
				  AND running.kind = background_jobs.kind
				  AND running.id <> background_jobs.id
				  AND running.status IN ?
				  AND running.lease_until > ?
			)`, []string{StatusRunning, StatusWaiting}, now).
			Order("created_at ASC").Order("id ASC").Limit(1).Find(&job).Error
		if err != nil {
			return nil, err
		}
		if job.ID == "" {
			return nil, nil
		}
		res := s.db.WithContext(ctx).Model(&Job{}).
			Where("id = ? AND status = ? AND attempts = ?", job.ID, StatusQueued, job.Attempts).
			Updates(map[string]any{
				"status":           StatusRunning,
				"owner_id":         ownerID,
				"attempts":         job.Attempts + 1,
				"lease_until":      leaseUntil,
				"started_at":       now,
				"updated_at":       now,
				"cancel_requested": false,
			})
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 1 {
			job.Status = StatusRunning
			job.OwnerID = ownerID
			job.Attempts++
			job.LeaseUntil = &leaseUntil
			job.StartedAt = &now
			job.UpdatedAt = now
			job.CancelRequested = false
			return &job, nil
		}
	}
	return nil, nil
}

// RenewLease extends a running/waiting job's lease. It returns false when the
// worker lost the job (cancelled, finished by another path, or re-claimed).
func (s *Store) RenewLease(ctx context.Context, id, ownerID string, until time.Time) (bool, error) {
	until = until.UTC()
	res := s.db.WithContext(ctx).Model(&Job{}).
		Where("id = ? AND owner_id = ? AND status IN ?", id, ownerID, []string{StatusRunning, StatusWaiting}).
		Updates(map[string]any{"lease_until": until, "updated_at": time.Now().UTC()})
	return res.RowsAffected == 1, res.Error
}

// UpdateOwned updates columns for an active job owned by ownerID.
func (s *Store) UpdateOwned(ctx context.Context, id, ownerID string, fields map[string]any) (bool, error) {
	if len(fields) == 0 {
		return true, nil
	}
	if _, ok := fields["updated_at"]; !ok {
		fields["updated_at"] = time.Now().UTC()
	}
	res := s.db.WithContext(ctx).Model(&Job{}).
		Where("id = ? AND owner_id = ? AND status IN ?", id, ownerID, []string{StatusRunning, StatusWaiting}).
		Updates(fields)
	return res.RowsAffected == 1, res.Error
}

// UpdateForInstance updates columns by job/instance for API cancel/resume.
func (s *Store) UpdateForInstance(ctx context.Context, id, instanceID string, fields map[string]any) (bool, error) {
	if len(fields) == 0 {
		return true, nil
	}
	if _, ok := fields["updated_at"]; !ok {
		fields["updated_at"] = time.Now().UTC()
	}
	res := s.db.WithContext(ctx).Model(&Job{}).
		Where("id = ? AND instance_id = ?", id, instanceID).
		Updates(fields)
	return res.RowsAffected == 1, res.Error
}

func (s *Store) Finish(ctx context.Context, id, ownerID, status, errText string) (bool, error) {
	now := time.Now().UTC()
	if status == "" {
		status = StatusCompleted
	}
	res := s.db.WithContext(ctx).Model(&Job{}).
		Where("id = ? AND owner_id = ? AND status IN ?", id, ownerID, []string{StatusRunning, StatusWaiting}).
		Updates(map[string]any{
			"status":           status,
			"error":            errText,
			"finished_at":      now,
			"owner_id":         "",
			"lease_until":      nil,
			"cancel_requested": false,
			"updated_at":       now,
		})
	return res.RowsAffected == 1, res.Error
}

func (s *Store) Retry(ctx context.Context, id, ownerID, errText string, next time.Time) (bool, error) {
	now := time.Now().UTC()
	next = next.UTC()
	res := s.db.WithContext(ctx).Model(&Job{}).
		Where("id = ? AND owner_id = ? AND status IN ?", id, ownerID, []string{StatusRunning, StatusWaiting}).
		Updates(map[string]any{
			"status":      StatusQueued,
			"owner_id":    "",
			"lease_until": nil,
			"run_after":   next,
			"error":       errText,
			"updated_at":  now,
		})
	return res.RowsAffected == 1, res.Error
}

func (s *Store) ReleaseClaim(ctx context.Context, id, ownerID string, runAfter time.Time) error {
	now := time.Now().UTC()
	if runAfter.IsZero() {
		runAfter = now
	}
	return s.db.WithContext(ctx).Model(&Job{}).
		Where("id = ? AND owner_id = ? AND status IN ?", id, ownerID, []string{StatusRunning, StatusWaiting}).
		Updates(map[string]any{
			"status":      StatusQueued,
			"owner_id":    "",
			"lease_until": nil,
			"run_after":   runAfter.UTC(),
			"attempts":    gorm.Expr("CASE WHEN attempts > 0 THEN attempts - 1 ELSE 0 END"),
			"updated_at":  now,
		}).Error
}

func (s *Store) Cancel(ctx context.Context, id, instanceID string) (*Job, error) {
	now := time.Now().UTC()
	job, err := s.GetForInstance(ctx, id, instanceID)
	if err != nil {
		return nil, err
	}
	if job.Status != StatusQueued && job.Status != StatusRunning && job.Status != StatusWaiting {
		return job, nil
	}
	_, err = s.UpdateForInstance(ctx, id, instanceID, map[string]any{
		"status":           StatusCancelled,
		"cancel_requested": true,
		"finished_at":      now,
		"error":            "cancelled",
		"lease_until":      nil,
		"owner_id":         "",
		"updated_at":       now,
	})
	if err != nil {
		return nil, err
	}
	return s.GetForInstance(ctx, id, instanceID)
}

// Resume resets a finished/cancelled/failed job into a fresh queued job.
func (s *Store) Resume(ctx context.Context, id, instanceID string) (*Job, error) {
	now := time.Now().UTC()
	_, err := s.UpdateForInstance(ctx, id, instanceID, map[string]any{
		"status":           StatusQueued,
		"attempts":         0,
		"owner_id":         "",
		"lease_until":      nil,
		"run_after":        nil,
		"cancel_requested": false,
		"error":            "",
		"started_at":       nil,
		"finished_at":      nil,
		"updated_at":       now,
	})
	if err != nil {
		return nil, err
	}
	return s.GetForInstance(ctx, id, instanceID)
}

// RequeueOwnedByNode requeues jobs left running/waiting by a previous process
// with the same node ID (for example during a clean restart).
func (s *Store) RequeueOwnedByNode(ctx context.Context, nodeID string, now time.Time) (int64, error) {
	return s.requeueActive(ctx, now, "owner_id = ?", nodeID, "resumed after node restart")
}

// RequeueExpired requeues active jobs whose lease lapsed (crashed node).
func (s *Store) RequeueExpired(ctx context.Context, now time.Time) (int64, error) {
	return s.requeueActive(ctx, now, "lease_until IS NOT NULL AND lease_until < ?", now.UTC(), "resumed after worker lease expired")
}

func (s *Store) requeueActive(ctx context.Context, now time.Time, condition string, arg any, reason string) (int64, error) {
	now = now.UTC()
	var affected int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		base := tx.Model(&Job{}).
			Where("status IN ?", []string{StatusRunning, StatusWaiting}).
			Where(condition, arg)
		failed := base.Session(&gorm.Session{}).
			Where("attempts >= max_attempts").
			Updates(map[string]any{
				"status":      StatusFailed,
				"error":       reason + "; attempts exhausted",
				"finished_at": now,
				"owner_id":    "",
				"lease_until": nil,
				"updated_at":  now,
			})
		if failed.Error != nil {
			return failed.Error
		}
		requeued := tx.Model(&Job{}).
			Where("status IN ?", []string{StatusRunning, StatusWaiting}).
			Where(condition, arg).
			Updates(map[string]any{
				"status":           StatusQueued,
				"owner_id":         "",
				"lease_until":      nil,
				"run_after":        now,
				"error":            reason,
				"cancel_requested": false,
				"updated_at":       now,
			})
		if requeued.Error != nil {
			return requeued.Error
		}
		affected = failed.RowsAffected + requeued.RowsAffected
		return nil
	})
	return affected, err
}

// LastStartedAt returns the latest started_at of another job for the same
// instance/kind, used to enforce per-instance rate limits across restarts.
func (s *Store) LastStartedAt(ctx context.Context, instanceID, kind, excludeID string) (time.Time, error) {
	var latest sql.NullTime
	err := s.db.WithContext(ctx).Model(&Job{}).
		Select("MAX(started_at)").
		Where("instance_id = ? AND kind = ? AND id <> ?", instanceID, kind, excludeID).
		Scan(&latest).Error
	if err != nil || !latest.Valid {
		return time.Time{}, err
	}
	return latest.Time, nil
}

// PruneFinishedBefore deletes terminal jobs finished before cutoff.
func (s *Store) PruneFinishedBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	res := s.db.WithContext(ctx).
		Where("status NOT IN ? AND finished_at IS NOT NULL AND finished_at < ?",
			ActiveStatuses, cutoff.UTC()).
		Delete(&Job{})
	return res.RowsAffected, res.Error
}
