package outbox

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// Store is the persistence slice the service and worker need. The GORM
// implementation below is the production one; tests provide a fake with the
// same claim semantics.
type Store interface {
	Insert(ctx context.Context, job *Job) error
	GetByIdempotencyKey(ctx context.Context, instanceID, key string) (*Job, error)
	GetByID(ctx context.Context, instanceID, id string) (*Job, error)
	// ClaimDue atomically moves the oldest due queued job to sending for
	// serverID and returns it (attempts already incremented). Nil, nil when
	// nothing is due.
	ClaimDue(ctx context.Context, serverID string, now time.Time) (*Job, error)
	MarkSent(ctx context.Context, id, messageID string) error
	MarkRetry(ctx context.Context, id, errText string, nextAttempt time.Time) error
	MarkFailed(ctx context.Context, id, errText string) error
	// ReleaseClaim returns a claimed job to queued without burning an
	// attempt (used when the instance lease belongs to another node).
	ReleaseClaim(ctx context.Context, id string) error
	// ResetStuck requeues jobs stuck in sending since before the cutoff
	// (a worker died mid-send). Returns how many were reset.
	ResetStuck(ctx context.Context, before time.Time) (int64, error)
}

// ownershipRecheckDelay defers re-claiming a job whose instance lease belongs
// to another node, so this worker does not spin on it every poll.
const ownershipRecheckDelay = 30 * time.Second

// GormStore is the production Store over the users database.
type GormStore struct {
	db *gorm.DB
}

func NewGormStore(db *gorm.DB) *GormStore { return &GormStore{db: db} }

func (s *GormStore) Insert(ctx context.Context, job *Job) error {
	return s.db.WithContext(ctx).Create(job).Error
}

func (s *GormStore) GetByIdempotencyKey(ctx context.Context, instanceID, key string) (*Job, error) {
	var job Job
	err := s.db.WithContext(ctx).
		Where("instance_id = ? AND idempotency_key = ?", instanceID, key).
		First(&job).Error
	if err == gorm.ErrRecordNotFound {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *GormStore) GetByID(ctx context.Context, instanceID, id string) (*Job, error) {
	var job Job
	err := s.db.WithContext(ctx).
		Where("instance_id = ? AND id = ?", instanceID, id).
		First(&job).Error
	if err == gorm.ErrRecordNotFound {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *GormStore) ClaimDue(ctx context.Context, serverID string, now time.Time) (*Job, error) {
	// A few tries: a concurrent claim can win the row between Find and the
	// conditional update, in which case we simply look for the next one.
	for range 5 {
		var job Job
		err := s.db.WithContext(ctx).
			Where("status = ? AND (next_attempt_at IS NULL OR next_attempt_at <= ?)", StatusQueued, now).
			Order("created_at ASC").
			Limit(1).
			Find(&job).Error
		if err != nil {
			return nil, err
		}
		if job.ID == "" {
			return nil, nil
		}
		res := s.db.WithContext(ctx).Model(&Job{}).
			Where("id = ? AND status = ?", job.ID, StatusQueued).
			Updates(map[string]any{
				"status":     StatusSending,
				"server_id":  serverID,
				"attempts":   gorm.Expr("attempts + 1"),
				"updated_at": now,
			})
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 1 {
			job.Status = StatusSending
			job.ServerID = serverID
			job.Attempts++
			job.UpdatedAt = now
			return &job, nil
		}
	}
	return nil, nil
}

func (s *GormStore) MarkSent(ctx context.Context, id, messageID string) error {
	return s.db.WithContext(ctx).Model(&Job{}).Where("id = ?", id).
		Updates(map[string]any{
			"status":            StatusSent,
			"result_message_id": messageID,
			"server_id":         "",
		}).Error
}

func (s *GormStore) MarkRetry(ctx context.Context, id, errText string, nextAttempt time.Time) error {
	return s.db.WithContext(ctx).Model(&Job{}).Where("id = ?", id).
		Updates(map[string]any{
			"status":          StatusQueued,
			"last_error":      errText,
			"next_attempt_at": nextAttempt,
			"server_id":       "",
		}).Error
}

func (s *GormStore) MarkFailed(ctx context.Context, id, errText string) error {
	return s.db.WithContext(ctx).Model(&Job{}).Where("id = ?", id).
		Updates(map[string]any{
			"status":     StatusFailed,
			"last_error": errText,
			"server_id":  "",
		}).Error
}

func (s *GormStore) ReleaseClaim(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Model(&Job{}).Where("id = ?", id).
		Updates(map[string]any{
			"status":          StatusQueued,
			"server_id":       "",
			"attempts":        gorm.Expr("CASE WHEN attempts > 0 THEN attempts - 1 ELSE 0 END"),
			"next_attempt_at": time.Now().Add(ownershipRecheckDelay),
			"updated_at":      time.Now(),
		}).Error
}

func (s *GormStore) ResetStuck(ctx context.Context, before time.Time) (int64, error) {
	res := s.db.WithContext(ctx).Model(&Job{}).
		Where("status = ? AND updated_at < ?", StatusSending, before).
		Updates(map[string]any{
			"status":     StatusQueued,
			"server_id":  "",
			"updated_at": time.Now(),
		})
	return res.RowsAffected, res.Error
}
