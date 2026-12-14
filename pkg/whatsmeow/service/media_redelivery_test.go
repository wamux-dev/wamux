package whatsmeow_service

import (
	"testing"

	"github.com/polymorfa/hypermeow/proto/waE2E"
)

// A message processed again (a restart empties the dedupe cache, or it expired)
// must land on the object it already has. A fresh key per upload leaves the first
// object unreferenced, and retention never finds it.
func TestRedeliveredMediaReusesItsObject(t *testing.T) {
	h := mediaHarness(t, []byte("the file"))
	storage := &recordingStorage{}
	h.svc.storage, h.svc.deliveryMode = storage, "s3"
	for i := 0; i < 3; i++ {
		h.cli.processedMessages.Flush()
		h.one(t, mediaMessage(t, &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}))
	}
	if len(storage.names) != 1 {
		t.Fatalf("3 deliveries of one message made %d objects: %v", len(storage.names), storage.names)
	}
}

// Another sender in the same chat reusing the id must not get the same key,
// or its upload would replace the original's object.
func TestOtherSenderGetsItsOwnObject(t *testing.T) {
	h := mediaHarness(t, []byte("the file"))
	storage := &recordingStorage{}
	h.svc.storage, h.svc.deliveryMode = storage, "s3"

	first := inGroup(t, mediaMessage(t, &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}))
	h.one(t, first)
	h.cli.processedMessages.Flush()
	second := inGroup(t, mediaMessage(t, &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}))
	second.Info.Sender = mustJID(t, "5511000000002@s.whatsapp.net")
	h.one(t, second)

	if len(storage.names) != 2 {
		t.Fatalf("two senders shared a key: %v", storage.names)
	}
}

// Objects written per message when the same message is processed b.N times
// with the dedupe cache empty each time (a restart, or the TTL expiring).
func BenchmarkRedeliveredMediaUpload(b *testing.B) {
	h := mediaHarness(b, []byte("the file"))
	storage := &recordingStorage{}
	h.svc.storage, h.svc.deliveryMode = storage, "s3"
	msg := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.cli.processedMessages.Flush()
		h.cli.processEvent(mediaMessage(b, msg))
		for len(h.svc.webhooks) > 0 {
			<-h.svc.webhooks
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(len(storage.names)), "objects")
}
