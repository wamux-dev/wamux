package chatwoot_repository

import (
	chatwoot_model "github.com/felipeestevanatto/wamux/pkg/chatwoot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ChatwootRepository interface {
	GetConfigByInstance(instanceID string) (*chatwoot_model.ChatwootConfig, error)
	GetActiveConfig(instanceID string) (*chatwoot_model.ChatwootConfig, error)
	CreateConfig(cfg *chatwoot_model.ChatwootConfig) error
	UpdateConfig(id string, updates map[string]interface{}) error
	DeleteConfig(id string) error

	GetSessionByRemoteJid(instanceID, remoteJid string) (*chatwoot_model.ChatwootSession, error)
	GetSessionByConversation(instanceID string, conversationID int64) (*chatwoot_model.ChatwootSession, error)
	UpsertSession(session *chatwoot_model.ChatwootSession) error
	ListSessions(instanceID string) ([]chatwoot_model.ChatwootSession, error)
	DeleteSession(id string) error
}

type chatwootRepository struct {
	db *gorm.DB
}

func NewChatwootRepository(db *gorm.DB) ChatwootRepository {
	return &chatwootRepository{db: db}
}

func (r *chatwootRepository) GetConfigByInstance(instanceID string) (*chatwoot_model.ChatwootConfig, error) {
	var cfg chatwoot_model.ChatwootConfig
	err := r.db.Where("instance_id = ?", instanceID).Order("created_at asc").First(&cfg).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (r *chatwootRepository) GetActiveConfig(instanceID string) (*chatwoot_model.ChatwootConfig, error) {
	var cfg chatwoot_model.ChatwootConfig
	err := r.db.Where("instance_id = ? AND enabled = ?", instanceID, true).Order("created_at asc").First(&cfg).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (r *chatwootRepository) CreateConfig(cfg *chatwoot_model.ChatwootConfig) error {
	return r.db.Create(cfg).Error
}

func (r *chatwootRepository) UpdateConfig(id string, updates map[string]interface{}) error {
	return r.db.Model(&chatwoot_model.ChatwootConfig{}).Where("id = ?", id).Updates(updates).Error
}

func (r *chatwootRepository) DeleteConfig(id string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("config_id = ?", id).Delete(&chatwoot_model.ChatwootSession{}).Error; err != nil {
			return err
		}
		return tx.Delete(&chatwoot_model.ChatwootConfig{}, "id = ?", id).Error
	})
}

func (r *chatwootRepository) GetSessionByRemoteJid(instanceID, remoteJid string) (*chatwoot_model.ChatwootSession, error) {
	var s chatwoot_model.ChatwootSession
	err := r.db.Where("instance_id = ? AND remote_jid = ?", instanceID, remoteJid).First(&s).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *chatwootRepository) GetSessionByConversation(instanceID string, conversationID int64) (*chatwoot_model.ChatwootSession, error) {
	var s chatwoot_model.ChatwootSession
	err := r.db.Where("instance_id = ? AND conversation_id = ?", instanceID, conversationID).Order("updated_at desc").First(&s).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *chatwootRepository) UpsertSession(session *chatwoot_model.ChatwootSession) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "instance_id"}, {Name: "remote_jid"}},
		DoUpdates: clause.AssignmentColumns([]string{"config_id", "push_name", "contact_id", "conversation_id", "updated_at"}),
	}).Create(session).Error
}

func (r *chatwootRepository) ListSessions(instanceID string) ([]chatwoot_model.ChatwootSession, error) {
	var sessions []chatwoot_model.ChatwootSession
	err := r.db.Where("instance_id = ?", instanceID).Order("updated_at desc").Find(&sessions).Error
	return sessions, err
}

func (r *chatwootRepository) DeleteSession(id string) error {
	return r.db.Delete(&chatwoot_model.ChatwootSession{}, "id = ?", id).Error
}
