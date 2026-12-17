package aiagent_repository

import (
	"time"

	"github.com/patrickmn/go-cache"
	aiagent_model "github.com/wamux-dev/wamux/pkg/aiagent/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const activeConfigCacheTTL = 30 * time.Second

type AIRepository interface {
	GetConfigByInstance(instanceID string) (*aiagent_model.AIConfig, error)
	GetActiveConfig(instanceID string) (*aiagent_model.AIConfig, error)
	CreateConfig(cfg *aiagent_model.AIConfig) error
	UpdateConfig(id string, updates map[string]interface{}) error
	DeleteConfig(instanceID, id string) error

	GetSessionByRemoteJid(instanceID, remoteJid string) (*aiagent_model.AISession, error)
	UpsertSession(session *aiagent_model.AISession) error
	ListSessions(instanceID string) ([]aiagent_model.AISession, error)
	DeleteSession(instanceID, id string) error
}

type aiRepository struct {
	db                *gorm.DB
	activeConfigCache *cache.Cache
}

func NewAIRepository(db *gorm.DB) AIRepository {
	return &aiRepository{
		db:                db,
		activeConfigCache: cache.New(activeConfigCacheTTL, 2*activeConfigCacheTTL),
	}
}

func (r *aiRepository) invalidateActiveConfig() {
	if r.activeConfigCache != nil {
		r.activeConfigCache.Flush()
	}
}

func (r *aiRepository) GetConfigByInstance(instanceID string) (*aiagent_model.AIConfig, error) {
	var cfg aiagent_model.AIConfig
	err := r.db.Where("instance_id = ?", instanceID).First(&cfg).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (r *aiRepository) GetActiveConfig(instanceID string) (*aiagent_model.AIConfig, error) {
	if r.activeConfigCache != nil {
		if v, ok := r.activeConfigCache.Get(instanceID); ok {
			if cached, ok := v.(*aiagent_model.AIConfig); ok && cached != nil {
				copied := *cached
				return &copied, nil
			}
			return nil, nil
		}
	}

	var cfg aiagent_model.AIConfig
	err := r.db.Where("instance_id = ? AND enabled = ?", instanceID, true).First(&cfg).Error
	if err == gorm.ErrRecordNotFound {
		if r.activeConfigCache != nil {
			r.activeConfigCache.Set(instanceID, (*aiagent_model.AIConfig)(nil), cache.DefaultExpiration)
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if r.activeConfigCache != nil {
		cached := cfg
		r.activeConfigCache.Set(instanceID, &cached, cache.DefaultExpiration)
	}
	return &cfg, nil
}

func (r *aiRepository) CreateConfig(cfg *aiagent_model.AIConfig) error {
	err := r.db.Create(cfg).Error
	if err == nil {
		r.invalidateActiveConfig()
	}
	return err
}

func (r *aiRepository) UpdateConfig(id string, updates map[string]interface{}) error {
	err := r.db.Model(&aiagent_model.AIConfig{}).Where("id = ?", id).Updates(updates).Error
	if err == nil {
		r.invalidateActiveConfig()
	}
	return err
}

func (r *aiRepository) DeleteConfig(instanceID, id string) error {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("instance_id = ?", instanceID).Delete(&aiagent_model.AISession{}).Error; err != nil {
			return err
		}
		return tx.Where("instance_id = ? AND id = ?", instanceID, id).Delete(&aiagent_model.AIConfig{}).Error
	})
	if err == nil {
		r.invalidateActiveConfig()
	}
	return err
}

func (r *aiRepository) GetSessionByRemoteJid(instanceID, remoteJid string) (*aiagent_model.AISession, error) {
	var session aiagent_model.AISession
	err := r.db.Where("instance_id = ? AND remote_jid = ?", instanceID, remoteJid).First(&session).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

func (r *aiRepository) UpsertSession(session *aiagent_model.AISession) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "instance_id"}, {Name: "remote_jid"}},
		DoUpdates: clause.AssignmentColumns([]string{"conversation_id", "history", "updated_at"}),
	}).Create(session).Error
}

func (r *aiRepository) ListSessions(instanceID string) ([]aiagent_model.AISession, error) {
	var sessions []aiagent_model.AISession
	err := r.db.Where("instance_id = ?", instanceID).Order("updated_at desc").Find(&sessions).Error
	return sessions, err
}

func (r *aiRepository) DeleteSession(instanceID, id string) error {
	return r.db.Where("instance_id = ? AND id = ?", instanceID, id).
		Delete(&aiagent_model.AISession{}).Error
}
