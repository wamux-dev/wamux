package proxy_pool_repository

import (
	"context"
	"errors"
	"time"

	proxy_pool_model "github.com/wamux-dev/wamux/pkg/proxypool/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrPoolExhausted means enabled pool entries exist but every one has reached
// its max_devices capacity.
var ErrPoolExhausted = errors.New("proxy pool exhausted")

// ErrEntryInUse means an entry still has instances assigned to it.
var ErrEntryInUse = errors.New("proxy pool entry still has assigned instances")

// ErrEntryNotFound is returned by transactional deletes when the row vanished.
var ErrEntryNotFound = errors.New("proxy pool entry not found")

type ProxyPoolRepository interface {
	List(ctx context.Context) ([]proxy_pool_model.ProxyPoolEntry, error)
	Get(ctx context.Context, id string) (*proxy_pool_model.ProxyPoolEntry, error)
	Create(ctx context.Context, entry *proxy_pool_model.ProxyPoolEntry) error
	Update(ctx context.Context, id string, updates map[string]interface{}) error
	Delete(ctx context.Context, id string) error
	CountAssignments(ctx context.Context, proxyID string) (int64, error)
	ListAssignedInstances(ctx context.Context, proxyID string) ([]string, error)
	GetAssignment(ctx context.Context, instanceID string) (*proxy_pool_model.ProxyPoolAssignment, error)
	AssignLeastLoaded(ctx context.Context, instanceID string) (*proxy_pool_model.ProxyPoolEntry, error)
	Release(ctx context.Context, instanceID string) (bool, error)
}

type proxyPoolRepository struct {
	db *gorm.DB
}

func NewProxyPoolRepository(db *gorm.DB) ProxyPoolRepository {
	return &proxyPoolRepository{db: db}
}

type countRow struct {
	ProxyID string
	Count   int64
}

func (r *proxyPoolRepository) counts(ctx context.Context) (map[string]int64, error) {
	var rows []countRow
	if err := r.db.WithContext(ctx).
		Model(&proxy_pool_model.ProxyPoolAssignment{}).
		Select("proxy_id, count(*) as count").
		Group("proxy_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		out[row.ProxyID] = row.Count
	}
	return out, nil
}

func (r *proxyPoolRepository) List(ctx context.Context) ([]proxy_pool_model.ProxyPoolEntry, error) {
	entries := make([]proxy_pool_model.ProxyPoolEntry, 0)
	if err := r.db.WithContext(ctx).Order("created_at ASC, id ASC").Find(&entries).Error; err != nil {
		return nil, err
	}
	counts, err := r.counts(ctx)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].AssignedCount = counts[entries[i].ID]
	}
	return entries, nil
}

func (r *proxyPoolRepository) Get(ctx context.Context, id string) (*proxy_pool_model.ProxyPoolEntry, error) {
	var entry proxy_pool_model.ProxyPoolEntry
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&entry).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	count, err := r.CountAssignments(ctx, id)
	if err != nil {
		return nil, err
	}
	entry.AssignedCount = count
	return &entry, nil
}

func (r *proxyPoolRepository) Create(ctx context.Context, entry *proxy_pool_model.ProxyPoolEntry) error {
	now := time.Now().UTC()
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now
	}
	entry.UpdatedAt = now
	// Select all columns so an explicit enabled=false is persisted instead of
	// being replaced by the column's default true.
	return r.db.WithContext(ctx).Select("*").Create(entry).Error
}

func (r *proxyPoolRepository) Update(ctx context.Context, id string, updates map[string]interface{}) error {
	if len(updates) == 0 {
		return nil
	}
	updates["updated_at"] = time.Now().UTC()
	return r.db.WithContext(ctx).
		Model(&proxy_pool_model.ProxyPoolEntry{}).
		Where("id = ?", id).
		Updates(updates).Error
}

func (r *proxyPoolRepository) Delete(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&proxy_pool_model.ProxyPoolAssignment{}).
			Where("proxy_id = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrEntryInUse
		}
		res := tx.Where("id = ?", id).Delete(&proxy_pool_model.ProxyPoolEntry{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrEntryNotFound
		}
		return nil
	})
}

func (r *proxyPoolRepository) CountAssignments(ctx context.Context, proxyID string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&proxy_pool_model.ProxyPoolAssignment{}).
		Where("proxy_id = ?", proxyID).
		Count(&count).Error
	return count, err
}

func (r *proxyPoolRepository) ListAssignedInstances(ctx context.Context, proxyID string) ([]string, error) {
	var ids []string
	err := r.db.WithContext(ctx).
		Model(&proxy_pool_model.ProxyPoolAssignment{}).
		Where("proxy_id = ?", proxyID).
		Order("instance_id ASC").
		Pluck("instance_id", &ids).Error
	return ids, err
}

func (r *proxyPoolRepository) GetAssignment(ctx context.Context, instanceID string) (*proxy_pool_model.ProxyPoolAssignment, error) {
	var assignment proxy_pool_model.ProxyPoolAssignment
	err := r.db.WithContext(ctx).Where("instance_id = ?", instanceID).First(&assignment).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &assignment, nil
}

// AssignLeastLoaded picks the enabled entry with the fewest assignments that
// still has capacity, ties going to the oldest entry, and stores a sticky
// assignment. An existing assignment is returned as-is without consuming a new
// slot. Postgres locks the candidate rows so concurrent connects cannot both
// take the last slot; SQLite transactionally serialises writes.
func (r *proxyPoolRepository) AssignLeastLoaded(ctx context.Context, instanceID string) (*proxy_pool_model.ProxyPoolEntry, error) {
	var chosen *proxy_pool_model.ProxyPoolEntry
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing proxy_pool_model.ProxyPoolAssignment
		err := tx.Where("instance_id = ?", instanceID).First(&existing).Error
		if err == nil {
			var entry proxy_pool_model.ProxyPoolEntry
			e2 := tx.Where("id = ?", existing.ProxyID).First(&entry).Error
			if e2 == nil {
				chosen = &entry
				return nil
			}
			if !errors.Is(e2, gorm.ErrRecordNotFound) {
				return e2
			}
			// The assignment points at a deleted entry (only possible after an
			// out-of-band database edit). Drop the stale row and reassign.
			if err := tx.Where("instance_id = ?", instanceID).Delete(&proxy_pool_model.ProxyPoolAssignment{}).Error; err != nil {
				return err
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		query := tx.Model(&proxy_pool_model.ProxyPoolEntry{}).Where("enabled = ?", true)
		if tx.Dialector.Name() == "postgres" {
			query = query.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		entries := make([]proxy_pool_model.ProxyPoolEntry, 0)
		if err := query.Order("created_at ASC, id ASC").Find(&entries).Error; err != nil {
			return err
		}
		// Another transaction for the same instance may have committed while we
		// waited for the row locks; reuse its assignment instead of colliding.
		var raced proxy_pool_model.ProxyPoolAssignment
		if rerr := tx.Where("instance_id = ?", instanceID).First(&raced).Error; rerr == nil {
			var entry proxy_pool_model.ProxyPoolEntry
			if eerr := tx.Where("id = ?", raced.ProxyID).First(&entry).Error; eerr == nil {
				chosen = &entry
				return nil
			}
		} else if !errors.Is(rerr, gorm.ErrRecordNotFound) {
			return rerr
		}
		if len(entries) == 0 {
			// Empty pool or only disabled entries: leave the instance direct.
			return nil
		}

		var rows []countRow
		if err := tx.Model(&proxy_pool_model.ProxyPoolAssignment{}).
			Select("proxy_id, count(*) as count").
			Group("proxy_id").
			Scan(&rows).Error; err != nil {
			return err
		}
		counts := make(map[string]int64, len(rows))
		for _, row := range rows {
			counts[row.ProxyID] = row.Count
		}

		var best *proxy_pool_model.ProxyPoolEntry
		var bestCount int64
		for i := range entries {
			entry := &entries[i]
			if entry.MaxDevices <= 0 {
				continue
			}
			count := counts[entry.ID]
			if count >= int64(entry.MaxDevices) {
				continue
			}
			if best == nil || count < bestCount {
				best = entry
				bestCount = count
			}
		}
		if best == nil {
			return ErrPoolExhausted
		}

		now := time.Now().UTC()
		assignment := &proxy_pool_model.ProxyPoolAssignment{
			InstanceID: instanceID,
			ProxyID:    best.ID,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := tx.Create(assignment).Error; err != nil {
			return err
		}
		best.AssignedCount = bestCount + 1
		chosen = best
		return nil
	})
	if err != nil {
		return nil, err
	}
	return chosen, nil
}

func (r *proxyPoolRepository) Release(ctx context.Context, instanceID string) (bool, error) {
	res := r.db.WithContext(ctx).
		Where("instance_id = ?", instanceID).
		Delete(&proxy_pool_model.ProxyPoolAssignment{})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}
