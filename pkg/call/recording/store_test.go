package recording

import (
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestGormStoreSavesAndListsRecordings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/rec.db"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&recordingRow{}); err != nil {
		t.Fatal(err)
	}
	store := NewGormStore(db)

	started := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)
	ended := started.Add(30 * time.Second)
	info := Info{
		ID:              "rec-1",
		InstanceID:      "inst-1",
		CallID:          "call-1",
		StartedAt:       started,
		EndedAt:         ended,
		DurationSeconds: 30,
		AudioBytes:      32000,
		VideoBytes:      5000,
		AudioFile:       "rec-1.wav",
		VideoFile:       "rec-1.h264",
	}
	if err := store.Save(info); err != nil {
		t.Fatalf("Save: %v", err)
	}
	// Upsert update on close.
	info.AudioBytes = 64000
	if err := store.Save(info); err != nil {
		t.Fatalf("Save update: %v", err)
	}

	got, err := store.List("inst-1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 || got[0].ID != "rec-1" || got[0].AudioBytes != 64000 {
		t.Fatalf("List = %+v", got)
	}
	if got[0].EndedAt.IsZero() {
		t.Fatal("EndedAt not persisted")
	}

	byCall, err := store.ListByCall("inst-1", "call-1")
	if err != nil || len(byCall) != 1 {
		t.Fatalf("ListByCall = %+v err=%v", byCall, err)
	}
	if other, _ := store.List("inst-2"); len(other) != 0 {
		t.Fatalf("other instance sees %d rows", len(other))
	}
	gotOne, err := store.Get("inst-1", "rec-1")
	if err != nil || gotOne.ID != "rec-1" || gotOne.AudioFile != "rec-1.wav" {
		t.Fatalf("Get = %+v err=%v", gotOne, err)
	}
	if _, err := store.Get("inst-2", "rec-1"); err != ErrNotFound {
		t.Fatalf("other instance Get err = %v", err)
	}
}
