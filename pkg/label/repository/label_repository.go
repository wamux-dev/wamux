package label_repository

import (
	label_model "github.com/wamux-dev/wamux/pkg/label/model"
	"gorm.io/gorm"
)

type LabelRepository interface {
	GetAllLabelsByInstanceID(instanceID string) ([]label_model.Label, error)
	UpsertLabel(label label_model.Label) error
}

type labelRepository struct {
	db *gorm.DB
}

func (l *labelRepository) GetAllLabelsByInstanceID(instanceID string) ([]label_model.Label, error) {
	var labels []label_model.Label
	err := l.db.Where("instance_id = ?", instanceID).Find(&labels).Error
	if err != nil {
		return nil, err
	}
	return labels, nil
}

func (l *labelRepository) UpsertLabel(label label_model.Label) error {
	return l.db.Where("instance_id = ? AND label_id = ?",
		label.InstanceID,
		label.LabelID,
	).Assign(label_model.Label{
		LabelName:    label.LabelName,
		LabelColor:   label.LabelColor,
		PredefinedId: label.PredefinedId,
		Type:         label.Type,
		IsActive:     label.IsActive,
	}).FirstOrCreate(&label).Error
}

func NewLabelRepository(db *gorm.DB) LabelRepository {
	return &labelRepository{db: db}
}
