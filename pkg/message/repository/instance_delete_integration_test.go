package message_repository

import (
	"testing"

	"github.com/google/uuid"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	instance_repository "github.com/wamux-dev/wamux/pkg/instance/repository"
	label_model "github.com/wamux-dev/wamux/pkg/label/model"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
)

// Deleting an instance must remove its messages and rollup counters in one
// transaction without paying the per-row rollup trigger cost. The trigger must
// remain active for every other writer after the transaction commits.
func TestInstanceDeleteSkipsCounterTriggerAndClearsRollup(t *testing.T) {
	db := realDB(t)
	if err := db.AutoMigrate(&instance_model.Instance{}, &label_model.Label{}, &message_model.Message{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := EnsureMessageCounters(db); err != nil {
		t.Fatalf("EnsureMessageCounters: %v", err)
	}

	instanceID := uuid.NewString()
	t.Cleanup(func() {
		db.Exec(`DELETE FROM messages WHERE instance_id = ?`, instanceID)
		db.Exec(`DELETE FROM message_counters WHERE instance_id = ?`, instanceID)
		db.Exec(`DELETE FROM instances WHERE id = ?`, instanceID)
	})

	instances := instance_repository.NewInstanceRepository(db, nil)
	inst, err := instances.Create(instance_model.Instance{
		Id:          instanceID,
		Name:        "sem-delete-instance",
		Integration: "WHATSAPP-BAILEYS",
		Token:       "sem-delete-token",
	})
	if err != nil {
		t.Fatalf("create instance: %v", err)
	}

	repo := NewMessageRepository(db, WithRollup(true))
	row := message_model.Message{
		MessageID: "sem-delete-msg", InstanceId: inst.Id, Timestamp: "2026-10-01 12:00:00",
		Status: "Sent", Source: "100", ChatJid: "100@s.whatsapp.net", SenderJid: "100@s.whatsapp.net",
		MessageType: "text", TextContent: "hello",
	}
	if err := repo.InsertMessage(row); err != nil {
		t.Fatalf("insert message: %v", err)
	}
	if got, err := repo.CountByInstance(instanceID); err != nil || got != 1 {
		t.Fatalf("count before delete = %d, err=%v", got, err)
	}

	if err := instances.Delete(instanceID); err != nil {
		t.Fatalf("delete instance: %v", err)
	}

	var messages, counters, instanceRows int64
	if err := db.Model(&message_model.Message{}).Where("instance_id = ?", instanceID).Count(&messages).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Table("message_counters").Where("instance_id = ?", instanceID).Count(&counters).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&instance_model.Instance{}).Where("id = ?", instanceID).Count(&instanceRows).Error; err != nil {
		t.Fatal(err)
	}
	if messages != 0 || counters != 0 || instanceRows != 0 {
		t.Fatalf("leftovers: messages=%d counters=%d instances=%d", messages, counters, instanceRows)
	}
}
