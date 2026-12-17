package content

import (
	"github.com/polymorfa/hypermeow/proto/waE2E"
)

// AudioStickerInner returns the message inside the audioStickerMessage
// wrapper (field 134), or nil.
func AudioStickerInner(msg *waE2E.Message) *waE2E.Message {
	if msg == nil {
		return nil
	}
	return msg.GetAudioStickerMessage().GetMessage()
}

// StickerAudioClip returns the embedded audio clip of a sticker-with-sound
// (StickerMessage's audioMessage field), or nil.
func StickerAudioClip(sticker *waE2E.StickerMessage) *waE2E.AudioMessage {
	if sticker == nil {
		return nil
	}
	return sticker.GetAudioMessage()
}

// SetStickerAudioClip embeds audio in a StickerMessage.
func SetStickerAudioClip(sticker *waE2E.StickerMessage, audio *waE2E.AudioMessage) {
	if sticker == nil || audio == nil {
		return
	}
	sticker.Audio = &waE2E.StickerMessage_AudioMessage{AudioMessage: audio}
}

// WrapAudioSticker returns msg with inner wrapped in the audioStickerMessage
// future-proof envelope (field 134), the form real clients send for
// sticker-with-sound.
func WrapAudioSticker(msg, inner *waE2E.Message) *waE2E.Message {
	if msg == nil {
		return nil
	}
	msg.AudioStickerMessage = &waE2E.FutureProofMessage{Message: inner}
	return msg
}
