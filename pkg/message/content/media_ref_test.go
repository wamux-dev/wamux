package content

import (
	"testing"

	"github.com/polymorfa/hypermeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestMediaRefRoundTrip(t *testing.T) {
	msg := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		URL:               proto.String("https://example.test/image"),
		Mimetype:          proto.String("image/jpeg"),
		DirectPath:        proto.String("/direct/image"),
		MediaKey:          []byte{1, 2, 3, 4},
		FileSHA256:        []byte{5, 6, 7, 8},
		FileEncSHA256:     []byte{9, 10, 11, 12},
		FileLength:        proto.Uint64(1234),
		MediaKeyTimestamp: proto.Int64(1700000000),
	}}
	raw := MediaRefJSON(msg)
	if len(raw) == 0 {
		t.Fatal("expected a media reference")
	}
	ref := ParseMediaRef(raw)
	if ref == nil {
		t.Fatal("stored reference did not parse")
	}
	if ref.Type != "image" || ref.Mimetype != "image/jpeg" || ref.DirectPath != "/direct/image" ||
		ref.FileLength != 1234 || len(ref.MediaKey) != 4 || len(ref.FileSHA256) != 4 || len(ref.FileEncSHA256) != 4 {
		t.Fatalf("unexpected reference: %+v", ref)
	}
	downloadable, err := ref.Downloadable()
	if err != nil {
		t.Fatalf("Downloadable: %v", err)
	}
	img, ok := downloadable.(*waE2E.ImageMessage)
	if !ok {
		t.Fatalf("Downloadable = %T, want *waE2E.ImageMessage", downloadable)
	}
	if img.GetDirectPath() != "/direct/image" || img.GetFileLength() != 1234 || string(img.GetMediaKey()) != string([]byte{1, 2, 3, 4}) {
		t.Fatalf("built proto = %+v", img)
	}
}

func TestMediaRefDocumentAndSticker(t *testing.T) {
	doc := MediaRefJSON(&waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
		Mimetype:   proto.String("application/pdf"),
		FileName:   proto.String("report.pdf"),
		DirectPath: proto.String("/direct/doc"),
		MediaKey:   []byte("doc-key"),
	}})
	ref := ParseMediaRef(doc)
	if ref == nil || ref.Type != "document" || ref.FileName != "report.pdf" {
		t.Fatalf("document reference = %+v", ref)
	}
	downloadable, err := ref.Downloadable()
	if err != nil {
		t.Fatalf("document Downloadable: %v", err)
	}
	if got := downloadable.(*waE2E.DocumentMessage).GetFileName(); got != "report.pdf" {
		t.Fatalf("document filename = %q", got)
	}

	sticker := ParseMediaRef(MediaRefJSON(&waE2E.Message{StickerMessage: &waE2E.StickerMessage{
		Mimetype:   proto.String("image/webp"),
		DirectPath: proto.String("/direct/sticker"),
		MediaKey:   []byte("sticker-key"),
		IsAnimated: proto.Bool(true),
	}}))
	if sticker == nil || !sticker.IsAnimated || sticker.Type != "sticker" {
		t.Fatalf("sticker reference = %+v", sticker)
	}
	built, err := sticker.Downloadable()
	if err != nil {
		t.Fatalf("sticker Downloadable: %v", err)
	}
	if !built.(*waE2E.StickerMessage).GetIsAnimated() {
		t.Fatal("animated flag was not preserved")
	}
}

func TestMediaRefFromAssociatedChildAndWrappers(t *testing.T) {
	child := &waE2E.Message{VideoMessage: &waE2E.VideoMessage{
		Mimetype:   proto.String("video/mp4"),
		DirectPath: proto.String("/direct/video"),
		MediaKey:   []byte("video-key"),
	}}
	msg := &waE2E.Message{AssociatedChildMessage: &waE2E.FutureProofMessage{Message: child}}
	ref := MediaRefFromMessage(msg)
	if ref == nil || ref.Type != "video" || ref.DirectPath != "/direct/video" {
		t.Fatalf("associated child reference = %+v", ref)
	}

	wrapped := &waE2E.Message{ViewOnceMessageV2: &waE2E.FutureProofMessage{Message: &waE2E.Message{
		ImageMessage: &waE2E.ImageMessage{DirectPath: proto.String("/direct/once"), MediaKey: []byte("once-key")},
	}}}
	if ref := MediaRefFromMessage(wrapped); ref == nil || ref.DirectPath != "/direct/once" {
		t.Fatalf("wrapped reference = %+v", ref)
	}
}

func TestMediaRefRejectsIncompleteDescriptors(t *testing.T) {
	if ref := MediaRefJSON(&waE2E.Message{ImageMessage: &waE2E.ImageMessage{DirectPath: proto.String("/direct/only")}}); ref != nil {
		t.Fatalf("missing media key should not create a reference: %s", ref)
	}
	if ref := MediaRefJSON(&waE2E.Message{Conversation: proto.String("hello")}); ref != nil {
		t.Fatalf("text message should not create a reference: %s", ref)
	}
	if ParseMediaRef([]byte(`{"type":"image","direct_path":"/d"}`)) != nil {
		t.Fatal("incomplete stored JSON should not parse")
	}
	if _, err := (&MediaRef{Type: "unknown", DirectPath: "/d", MediaKey: []byte{1}}).Downloadable(); err == nil {
		t.Fatal("unknown media type should fail")
	}
	if !IsMediaRefUnavailable(MediaRefUnavailableJSON()) {
		t.Fatal("unavailable marker was not detected")
	}
	if ParseMediaRef(MediaRefUnavailableJSON()) != nil {
		t.Fatal("unavailable marker must not parse as a downloadable reference")
	}
	if IsMediaRefUnavailable(nil) || IsMediaRefUnavailable([]byte(`{"type":"image"}`)) {
		t.Fatal("non-marker JSON was treated as unavailable")
	}
}
