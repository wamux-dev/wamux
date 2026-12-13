package send_service

import (
	"strings"

	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"google.golang.org/protobuf/proto"
)

// participantMentionJID prefers the phone-number JID when available.
// Mentions require @s.whatsapp.net; participant.JID may be @lid.
func participantMentionJID(p types.GroupParticipant) string {
	if !p.PhoneNumber.IsEmpty() {
		return p.PhoneNumber.String()
	}
	return p.JID.String()
}

// mentionToken is how a JID is written in message text: "@" and the user part.
func mentionToken(jid string) string {
	user, _, _ := strings.Cut(jid, "@")
	user, _, _ = strings.Cut(user, ":")
	return "@" + user
}

// hasMentionToken finds token as a whole number, so "@551" is not found in "@5511".
func hasMentionToken(text, token string) bool {
	for rest := text; ; {
		at := strings.Index(rest, token)
		if at < 0 {
			return false
		}
		rest = rest[at+len(token):]
		if rest == "" || rest[0] < '0' || rest[0] > '9' {
			return true
		}
	}
}

// withMentionTokens adds the tokens the text does not have yet. WhatsApp only tags
// someone when the text has their "@number": with MentionedJID alone, nobody is
// tagged. The clients show the token as the contact's name.
func withMentionTokens(text string, mentionedJIDs []string) string {
	var missing []string
	for _, jid := range mentionedJIDs {
		if token := mentionToken(jid); !hasMentionToken(text, token) {
			missing = append(missing, token)
		}
	}
	if len(missing) == 0 {
		return text
	}
	tokens := strings.Join(missing, " ")
	if text == "" {
		return tokens
	}
	return text + "\n\n" + tokens
}

// autoMentionNumbers extracts "@<digits>" tokens (7–15 digits, the plausible
// phone-number range) from text, in order of first appearance. These are
// what a sender types to tag someone; without a matching ContextInfo entry
// WhatsApp renders the token as plain text.
func autoMentionNumbers(text string) []string {
	var numbers []string
	seen := map[string]bool{}
	for i := 0; i < len(text); i++ {
		if text[i] != '@' {
			continue
		}
		// "@" glued to a word or another "@" is not a mention token.
		if i > 0 {
			prev := text[i-1]
			if prev == '@' || (prev >= '0' && prev <= '9') || prev == '_' ||
				(prev >= 'a' && prev <= 'z') || (prev >= 'A' && prev <= 'Z') {
				continue
			}
		}
		j := i + 1
		for j < len(text) && text[j] >= '0' && text[j] <= '9' {
			j++
		}
		digits := text[i+1 : j]
		if len(digits) < 7 || len(digits) > 15 {
			continue
		}
		if !seen[digits] {
			seen[digits] = true
			numbers = append(numbers, digits)
		}
		i = j - 1
	}
	return numbers
}

// autoMentionJIDs resolves typed "@number" tokens to participant mention
// JIDs. A token matches a participant by phone number (preferred) or by
// JID user (LID participants typed with their LID). The sender is never
// included: "everyone else" semantics, same as mentionAll.
func autoMentionJIDs(participants []types.GroupParticipant, numbers []string, ownUser string) []string {
	if len(numbers) == 0 {
		return nil
	}
	byNumber := map[string]types.GroupParticipant{}
	for _, p := range participants {
		if pn := p.PhoneNumber.User; pn != "" && pn != ownUser {
			byNumber[pn] = p
		}
		if jid := p.JID.User; jid != "" && jid != ownUser {
			if _, ok := byNumber[jid]; !ok {
				byNumber[jid] = p
			}
		}
	}
	var out []string
	for _, n := range numbers {
		if p, ok := byNumber[n]; ok && p.PhoneNumber.User != ownUser {
			out = append(out, participantMentionJID(p))
		}
	}
	return out
}

// mentionText returns the text or caption carries the tokens for a message,
// or "" for types with nowhere to show them.
func mentionText(msg *waE2E.Message, messageType string) string {
	switch messageType {
	case "ExtendedTextMessage":
		if msg.ExtendedTextMessage != nil {
			return msg.ExtendedTextMessage.GetText()
		}
	case "ImageMessage":
		if msg.ImageMessage != nil {
			return msg.ImageMessage.GetCaption()
		}
	case "VideoMessage":
		if msg.VideoMessage != nil {
			return msg.VideoMessage.GetCaption()
		}
	case "DocumentMessage":
		if msg.DocumentMessage != nil {
			return msg.DocumentMessage.GetCaption()
		}
		if msg.GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage() != nil {
			return msg.DocumentWithCaptionMessage.Message.DocumentMessage.GetCaption()
		}
	}
	return ""
}

// dedupeStrings keeps first occurrences, preserving order.
func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := in[:0]
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// writeMentionTokens puts the tokens in the text or caption, for the types that have
// one. The others have nowhere to show them, so nobody is tagged by those.
func writeMentionTokens(msg *waE2E.Message, mentionedJIDs []string) {
	switch {
	case msg.ExtendedTextMessage != nil:
		msg.ExtendedTextMessage.Text = proto.String(withMentionTokens(msg.ExtendedTextMessage.GetText(), mentionedJIDs))
	case msg.ImageMessage != nil:
		msg.ImageMessage.Caption = proto.String(withMentionTokens(msg.ImageMessage.GetCaption(), mentionedJIDs))
	case msg.VideoMessage != nil:
		msg.VideoMessage.Caption = proto.String(withMentionTokens(msg.VideoMessage.GetCaption(), mentionedJIDs))
	case msg.DocumentMessage != nil:
		msg.DocumentMessage.Caption = proto.String(withMentionTokens(msg.DocumentMessage.GetCaption(), mentionedJIDs))
	case msg.GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage() != nil:
		doc := msg.DocumentWithCaptionMessage.Message.DocumentMessage
		doc.Caption = proto.String(withMentionTokens(doc.GetCaption(), mentionedJIDs))
	}
}

// setMessageMentionedJIDs writes ContextInfo.MentionedJID for the given message type.
// DocumentMessage may live under DocumentWithCaptionMessage when a caption is set.
func setMessageMentionedJIDs(msg *waE2E.Message, messageType string, mentionedJIDs []string) {
	if msg == nil || len(mentionedJIDs) == 0 {
		return
	}

	writeMentionTokens(msg, mentionedJIDs)

	switch messageType {
	case "ExtendedTextMessage":
		if msg.ExtendedTextMessage == nil {
			return
		}
		if msg.ExtendedTextMessage.ContextInfo == nil {
			msg.ExtendedTextMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.ExtendedTextMessage.ContextInfo.MentionedJID = mentionedJIDs
	case "ImageMessage":
		if msg.ImageMessage == nil {
			return
		}
		if msg.ImageMessage.ContextInfo == nil {
			msg.ImageMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.ImageMessage.ContextInfo.MentionedJID = mentionedJIDs
	case "VideoMessage":
		if msg.VideoMessage == nil {
			return
		}
		if msg.VideoMessage.ContextInfo == nil {
			msg.VideoMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.VideoMessage.ContextInfo.MentionedJID = mentionedJIDs
	case "PtvMessage":
		if msg.PtvMessage == nil {
			return
		}
		if msg.PtvMessage.ContextInfo == nil {
			msg.PtvMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.PtvMessage.ContextInfo.MentionedJID = mentionedJIDs
	case "AudioMessage":
		if msg.AudioMessage == nil {
			return
		}
		if msg.AudioMessage.ContextInfo == nil {
			msg.AudioMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.AudioMessage.ContextInfo.MentionedJID = mentionedJIDs
	case "DocumentMessage":
		if msg.DocumentMessage != nil {
			if msg.DocumentMessage.ContextInfo == nil {
				msg.DocumentMessage.ContextInfo = &waE2E.ContextInfo{}
			}
			msg.DocumentMessage.ContextInfo.MentionedJID = mentionedJIDs
		} else if msg.DocumentWithCaptionMessage != nil &&
			msg.DocumentWithCaptionMessage.Message != nil &&
			msg.DocumentWithCaptionMessage.Message.DocumentMessage != nil {
			doc := msg.DocumentWithCaptionMessage.Message.DocumentMessage
			if doc.ContextInfo == nil {
				doc.ContextInfo = &waE2E.ContextInfo{}
			}
			doc.ContextInfo.MentionedJID = mentionedJIDs
		}
	case "PollCreationMessage":
		if msg.PollCreationMessage == nil {
			return
		}
		if msg.PollCreationMessage.ContextInfo == nil {
			msg.PollCreationMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.PollCreationMessage.ContextInfo.MentionedJID = mentionedJIDs
	case "StickerMessage":
		if msg.StickerMessage == nil {
			return
		}
		if msg.StickerMessage.ContextInfo == nil {
			msg.StickerMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.StickerMessage.ContextInfo.MentionedJID = mentionedJIDs
	case "LocationMessage":
		if msg.LocationMessage == nil {
			return
		}
		if msg.LocationMessage.ContextInfo == nil {
			msg.LocationMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.LocationMessage.ContextInfo.MentionedJID = mentionedJIDs
	case "ContactMessage":
		if msg.ContactMessage == nil {
			return
		}
		if msg.ContactMessage.ContextInfo == nil {
			msg.ContactMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.ContactMessage.ContextInfo.MentionedJID = mentionedJIDs
	case "ContactsArrayMessage":
		if msg.ContactsArrayMessage == nil {
			return
		}
		if msg.ContactsArrayMessage.ContextInfo == nil {
			msg.ContactsArrayMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.ContactsArrayMessage.ContextInfo.MentionedJID = mentionedJIDs
	case "EventMessage":
		if msg.EventMessage == nil {
			return
		}
		if msg.EventMessage.ContextInfo == nil {
			msg.EventMessage.ContextInfo = &waE2E.ContextInfo{}
		}
		msg.EventMessage.ContextInfo.MentionedJID = mentionedJIDs
	}
}
