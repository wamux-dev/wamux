package cloud

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestLatestWebhookAtHandlesEmptyAggregate(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		SkipDefaultTransaction: true,
		Logger:                 gormlogger.Discard,
	})
	if err != nil {
		t.Fatalf("open gorm: %v", err)
	}

	mock.ExpectQuery(`SELECT MAX\(processed_at\) FROM "cloud_webhook_events"`).
		WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(nil))

	at, err := NewRepository(db).LatestWebhookAt("")
	if err != nil {
		t.Fatalf("LatestWebhookAt returned error for empty aggregate: %v", err)
	}
	if !at.IsZero() {
		t.Fatalf("LatestWebhookAt = %v, want zero time", at)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
