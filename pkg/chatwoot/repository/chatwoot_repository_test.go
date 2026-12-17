package chatwoot_repository

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func newMockChatwootRepo(t *testing.T) (*chatwootRepository, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	gormDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		SkipDefaultTransaction: true,
		Logger:                 gormlogger.Discard,
	})
	if err != nil {
		t.Fatalf("open gorm: %v", err)
	}
	return NewChatwootRepository(gormDB).(*chatwootRepository), mock
}

func configRows(baseURL string) *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows([]string{
		"id", "instance_id", "enabled", "base_url", "account_id", "inbox_id",
		"token", "webhook_secret", "created_at", "updated_at",
	}).AddRow("cfg-1", "inst-1", true, baseURL, int64(1), int64(2), "enc-token", "", now, now)
}

func TestGetActiveConfigIsCached(t *testing.T) {
	repo, mock := newMockChatwootRepo(t)
	mock.ExpectQuery(`SELECT \* FROM "chatwoot_configs" WHERE instance_id`).WillReturnRows(configRows("https://chatwoot.example"))

	for i := 0; i < 3; i++ {
		cfg, err := repo.GetActiveConfig("inst-1")
		if err != nil {
			t.Fatalf("GetActiveConfig %d: %v", i, err)
		}
		if cfg == nil || cfg.BaseURL != "https://chatwoot.example" {
			t.Fatalf("GetActiveConfig %d = %+v", i, cfg)
		}
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected extra queries: %v", err)
	}
}

func TestGetActiveConfigCachesNegativeResult(t *testing.T) {
	repo, mock := newMockChatwootRepo(t)
	mock.ExpectQuery(`SELECT \* FROM "chatwoot_configs" WHERE instance_id`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "instance_id", "enabled"}))

	for i := 0; i < 3; i++ {
		cfg, err := repo.GetActiveConfig("inst-1")
		if err != nil {
			t.Fatalf("GetActiveConfig %d: %v", i, err)
		}
		if cfg != nil {
			t.Fatalf("expected nil config, got %+v", cfg)
		}
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected extra queries: %v", err)
	}
}

func TestGetActiveConfigReturnsCopy(t *testing.T) {
	repo, mock := newMockChatwootRepo(t)
	mock.ExpectQuery(`SELECT \* FROM "chatwoot_configs" WHERE instance_id`).WillReturnRows(configRows("https://chatwoot.example"))

	first, err := repo.GetActiveConfig("inst-1")
	if err != nil {
		t.Fatal(err)
	}
	first.BaseURL = "mutated"

	second, err := repo.GetActiveConfig("inst-1")
	if err != nil {
		t.Fatal(err)
	}
	if second.BaseURL != "https://chatwoot.example" {
		t.Fatalf("cached config mutated through returned copy: %q", second.BaseURL)
	}
}

func TestUpdateConfigInvalidatesCache(t *testing.T) {
	repo, mock := newMockChatwootRepo(t)
	mock.ExpectQuery(`SELECT \* FROM "chatwoot_configs" WHERE instance_id`).WillReturnRows(configRows("https://chatwoot.example"))
	mock.ExpectExec(`UPDATE "chatwoot_configs"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT \* FROM "chatwoot_configs" WHERE instance_id`).WillReturnRows(configRows("https://new.example"))

	if _, err := repo.GetActiveConfig("inst-1"); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateConfig("cfg-1", map[string]interface{}{"enabled": false}); err != nil {
		t.Fatalf("UpdateConfig: %v", err)
	}
	got, err := repo.GetActiveConfig("inst-1")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.BaseURL != "https://new.example" {
		t.Fatalf("cache not invalidated after update: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
