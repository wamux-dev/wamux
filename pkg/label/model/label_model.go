package label_model

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Label struct {
	Id           string `json:"id" gorm:"type:uuid;primaryKey"`
	InstanceID   string `json:"instance_id" gorm:"type:uuid"`
	LabelID      string `json:"label_id"`
	LabelName    string `json:"label_name"`
	LabelColor   string `json:"label_color"`
	PredefinedId string `json:"predefined_id"`
	// Type is WhatsApp's label/list type (LabelEditAction.ListType):
	// 5 CUSTOM, 4 PREDEFINED, 16 LEAD, 0 NONE, 1 UNREAD, 2 GROUPS, 3 FAVORITES...
	Type int `json:"type" gorm:"not null;default:0" example:"5"`
	// IsActive is false for built-in lists the user turned off.
	IsActive bool `json:"isActive" gorm:"not null;default:true" example:"true"`
}

func (m *Label) BeforeCreate(tx *gorm.DB) (err error) {
	m.Id = uuid.New().String()
	return
}
