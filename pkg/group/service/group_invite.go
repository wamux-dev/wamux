package group_service

import (
	"context"
	"time"

	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"google.golang.org/protobuf/proto"
)

// blockedInvite is one participant whose direct add was refused and for whom
// WhatsApp returned a private invite code in AddRequest.
type blockedInvite struct {
	JID        types.JID
	Code       string
	Expiration time.Time
}

// blockedParticipantInvites selects participants from an UpdateGroupParticipants
// result that can be invited privately. Participants already in the group,
// unregistered numbers or other failures without an AddRequest are ignored.
func blockedParticipantInvites(results []types.GroupParticipant) []blockedInvite {
	invites := make([]blockedInvite, 0)
	for _, participant := range results {
		if participant.Error == 0 || participant.AddRequest == nil || participant.AddRequest.Code == "" {
			continue
		}
		target := participant.JID
		if target.IsEmpty() {
			target = participant.PhoneNumber
		}
		if target.IsEmpty() {
			continue
		}
		invites = append(invites, blockedInvite{
			JID:        target.ToNonAD(),
			Code:       participant.AddRequest.Code,
			Expiration: participant.AddRequest.Expiration,
		})
	}
	return invites
}

// buildPrivateGroupInvite constructs the private group invite message sent to
// a participant whose privacy settings blocked a direct add. invitation
// expiration is Unix seconds (as returned by WhatsApp's add_request node).
func buildPrivateGroupInvite(groupJID types.JID, groupName, code string, expiration time.Time) *waE2E.Message {
	invite := &waE2E.GroupInviteMessage{
		GroupJID:   proto.String(groupJID.String()),
		InviteCode: proto.String(code),
		GroupName:  proto.String(groupName),
	}
	if !expiration.IsZero() {
		invite.InviteExpiration = proto.Int64(expiration.Unix())
	}
	return &waE2E.Message{GroupInviteMessage: invite}
}

// deliverBlockedInvites sends one private invite message per blocked
// participant using send, returning how many were sent and failed. Callers
// treat this as best-effort so the add response contract stays unchanged.
func deliverBlockedInvites(
	ctx context.Context,
	groupJID types.JID,
	groupName string,
	invites []blockedInvite,
	send func(context.Context, types.JID, *waE2E.Message) error,
) (sent int, failed int) {
	for _, invite := range invites {
		msg := buildPrivateGroupInvite(groupJID, groupName, invite.Code, invite.Expiration)
		if err := send(ctx, invite.JID, msg); err != nil {
			failed++
			continue
		}
		sent++
	}
	return sent, failed
}
