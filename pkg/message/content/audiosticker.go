package content

import (
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// Field 134 on waE2E.Message carries sticker-with-sound as a
// FutureProofMessage wrapping stickerMessage{audioMessage}. Current
// whatsmeow generates it as a typed field; the hypermeow fork meowcaller
// builds on predates it. These helpers speak the field through protobuf
// unknown fields so the feature works on the hypermeow engine — the
// encoding is wire-identical to the typed field, and received messages
// (which arrive unparsed by generated code) carry it as unknown bytes
// there too.
const audioStickerFieldNumber = 134

// AudioStickerInner returns the message inside field 134, or nil.
func AudioStickerInner(msg *waE2E.Message) *waE2E.Message {
	if msg == nil {
		return nil
	}
	unknown := msg.ProtoReflect().GetUnknown()
	for len(unknown) > 0 {
		num, typ, n := protowire.ConsumeTag(unknown)
		if n < 0 {
			break
		}
		unknown = unknown[n:]
		if num == audioStickerFieldNumber && typ == protowire.BytesType {
			data, m := protowire.ConsumeBytes(unknown)
			if m < 0 {
				break
			}
			fp := &waE2E.FutureProofMessage{}
			if proto.Unmarshal(data, fp) == nil {
				return fp.GetMessage()
			}
			break
		}
		m := protowire.ConsumeFieldValue(num, typ, unknown)
		if m < 0 {
			break
		}
		unknown = unknown[m:]
	}
	return nil
}

// StickerAudioClip returns the clip in StickerMessage field 26 (the
// embedded audioMessage of a sticker-with-sound), or nil. Same
// unknown-field rationale as AudioStickerInner: hypermeow's proto
// predates the generated field.
func StickerAudioClip(sticker *waE2E.StickerMessage) *waE2E.AudioMessage {
	if sticker == nil {
		return nil
	}
	data := unknownBytesField(sticker, 26)
	if data == nil {
		return nil
	}
	audio := &waE2E.AudioMessage{}
	if proto.Unmarshal(data, audio) != nil {
		return nil
	}
	return audio
}

// SetStickerAudioClip embeds audio in StickerMessage field 26.
func SetStickerAudioClip(sticker *waE2E.StickerMessage, audio *waE2E.AudioMessage) {
	if sticker == nil || audio == nil {
		return
	}
	data, err := proto.Marshal(audio)
	if err != nil {
		return
	}
	appendUnknownBytesField(sticker, 26, data)
}

func unknownBytesField(msg proto.Message, num protowire.Number) []byte {
	unknown := msg.ProtoReflect().GetUnknown()
	for len(unknown) > 0 {
		found, typ, n := protowire.ConsumeTag(unknown)
		if n < 0 {
			return nil
		}
		unknown = unknown[n:]
		if found == num && typ == protowire.BytesType {
			data, m := protowire.ConsumeBytes(unknown)
			if m < 0 {
				return nil
			}
			return data
		}
		m := protowire.ConsumeFieldValue(found, typ, unknown)
		if m < 0 {
			return nil
		}
		unknown = unknown[m:]
	}
	return nil
}

func appendUnknownBytesField(msg proto.Message, num protowire.Number, data []byte) {
	out := protowire.AppendTag(nil, num, protowire.BytesType)
	out = protowire.AppendBytes(out, data)
	m := msg.ProtoReflect()
	m.SetUnknown(append(m.GetUnknown(), out...))
}

// WrapAudioSticker returns msg with inner carried in field 134.
// Unknown-field encoding is wire-identical to the generated field, so
// WhatsApp and other clients parse it the same either way.
func WrapAudioSticker(msg, inner *waE2E.Message) *waE2E.Message {
	fpBytes, err := proto.Marshal(&waE2E.FutureProofMessage{Message: inner})
	if err != nil {
		return msg
	}
	out := protowire.AppendTag(nil, audioStickerFieldNumber, protowire.BytesType)
	out = protowire.AppendBytes(out, fpBytes)
	m := msg.ProtoReflect()
	m.SetUnknown(append(m.GetUnknown(), out...))
	return msg
}
