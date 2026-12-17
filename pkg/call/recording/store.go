package recording

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrNotFound is returned by Store.Get when the recording does not exist (or
// belongs to another instance).
var ErrNotFound = errors.New("recording not found")

// Store persists recording metadata. The audio/video bytes stay on disk; this
// table is the queryable catalog (per instance/call, durations, sizes, files).
type Store interface {
	Save(info Info) error
	List(instanceID string) ([]Info, error)
	ListByCall(instanceID, callID string) ([]Info, error)
	Get(instanceID, id string) (Info, error)
}

type recordingRow struct {
	ID              string     `gorm:"primaryKey;type:text"`
	InstanceID      string     `gorm:"column:instance_id;not null;index"`
	CallID          string     `gorm:"column:call_id;not null;index"`
	StartedAt       time.Time  `gorm:"column:started_at;not null"`
	EndedAt         *time.Time `gorm:"column:ended_at"`
	DurationSeconds float64    `gorm:"column:duration_seconds;not null;default:0"`
	AudioBytes      int64      `gorm:"column:audio_bytes;not null;default:0"`
	VideoBytes      int64      `gorm:"column:video_bytes;not null;default:0"`
	AudioFile       string     `gorm:"column:audio_file;not null;default:''"`
	VideoFile       string     `gorm:"column:video_file;not null;default:''"`
	CreatedAt       time.Time  `gorm:"column:created_at;autoCreateTime"`
}

func (recordingRow) TableName() string { return "call_recordings" }

func rowFromInfo(info Info) recordingRow {
	row := recordingRow{
		ID:              info.ID,
		InstanceID:      info.InstanceID,
		CallID:          info.CallID,
		StartedAt:       info.StartedAt,
		DurationSeconds: info.DurationSeconds,
		AudioBytes:      info.AudioBytes,
		VideoBytes:      info.VideoBytes,
		AudioFile:       info.AudioFile,
		VideoFile:       info.VideoFile,
	}
	if !info.EndedAt.IsZero() {
		t := info.EndedAt
		row.EndedAt = &t
	}
	return row
}

func infoFromRow(row recordingRow) Info {
	info := Info{
		ID:              row.ID,
		InstanceID:      row.InstanceID,
		CallID:          row.CallID,
		StartedAt:       row.StartedAt,
		DurationSeconds: row.DurationSeconds,
		AudioBytes:      row.AudioBytes,
		VideoBytes:      row.VideoBytes,
		AudioFile:       row.AudioFile,
		VideoFile:       row.VideoFile,
	}
	if row.EndedAt != nil {
		info.EndedAt = *row.EndedAt
	}
	return info
}

// GormStore is the SQL-backed Store. It works on Postgres and SQLite.
type GormStore struct {
	db *gorm.DB
}

func NewGormStore(db *gorm.DB) Store {
	return &GormStore{db: db}
}

func (s *GormStore) Save(info Info) error {
	if s == nil || s.db == nil || info.ID == "" {
		return nil
	}
	row := rowFromInfo(info)
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"ended_at", "duration_seconds", "audio_bytes", "video_bytes", "audio_file", "video_file"}),
	}).Create(&row).Error
}

func (s *GormStore) List(instanceID string) ([]Info, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	var rows []recordingRow
	q := s.db.Order("started_at DESC")
	if instanceID != "" {
		q = q.Where("instance_id = ?", instanceID)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(rows))
	for _, row := range rows {
		out = append(out, infoFromRow(row))
	}
	return out, nil
}

func (s *GormStore) Get(instanceID, id string) (Info, error) {
	if s == nil || s.db == nil {
		return Info{}, ErrNotFound
	}
	var row recordingRow
	if err := s.db.Where("instance_id = ? AND id = ?", instanceID, id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Info{}, ErrNotFound
		}
		return Info{}, err
	}
	return infoFromRow(row), nil
}

func (s *GormStore) ListByCall(instanceID, callID string) ([]Info, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	var rows []recordingRow
	if err := s.db.Where("instance_id = ? AND call_id = ?", instanceID, callID).
		Order("started_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(rows))
	for _, row := range rows {
		out = append(out, infoFromRow(row))
	}
	return out, nil
}
