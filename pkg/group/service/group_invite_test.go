package group_service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
)

func TestBlockedParticipantInvitesSelectsOnlyAddRequests(t *testing.T) {
	exp := time.Unix(1893456000, 0)
	results := []types.GroupParticipant{
		{JID: types.NewJID("5511900000001", types.DefaultUserServer), Error: 403, AddRequest: &types.GroupParticipantAddRequest{Code: "CODE1", Expiration: exp}},
		{JID: types.NewJID("5511900000002", types.DefaultUserServer), Error: 409},                                                               // already member
		{JID: types.NewJID("5511900000003", types.DefaultUserServer), Error: 404, AddRequest: &types.GroupParticipantAddRequest{Code: "CODE3"}}, // server-provided invite code is still actionable
		{JID: types.NewJID("5511900000004", types.DefaultUserServer), Error: 0},
		{PhoneNumber: types.NewJID("5511900000005", types.DefaultUserServer), Error: 403, AddRequest: &types.GroupParticipantAddRequest{Code: "CODE5"}},
		{Error: 403, AddRequest: &types.GroupParticipantAddRequest{Code: "NOJID"}},
	}
	// Only entries with Error != 0, an AddRequest code and a usable JID/phone
	// are selected.
	invites := blockedParticipantInvites(results)
	if len(invites) != 3 {
		t.Fatalf("invites = %+v, want 3", invites)
	}
	if invites[0].JID.User != "5511900000001" || invites[0].Code != "CODE1" || invites[0].Expiration != exp {
		t.Errorf("invite 0 = %+v", invites[0])
	}
	if invites[1].JID.User != "5511900000003" || invites[1].Code != "CODE3" {
		t.Errorf("invite 1 = %+v", invites[1])
	}
	if invites[2].JID.User != "5511900000005" || invites[2].Code != "CODE5" {
		t.Errorf("invite 2 = %+v", invites[2])
	}
}

func TestBlockedParticipantInvitesEmptyWhenNoAddRequest(t *testing.T) {
	results := []types.GroupParticipant{
		{JID: types.NewJID("5511900000001", types.DefaultUserServer), Error: 403},
		{JID: types.NewJID("5511900000002", types.DefaultUserServer), Error: 403, AddRequest: &types.GroupParticipantAddRequest{}},
	}
	if got := blockedParticipantInvites(results); len(got) != 0 {
		t.Fatalf("invites = %+v, want none", got)
	}
}

func TestBuildPrivateGroupInviteMessage(t *testing.T) {
	group := types.NewJID("120363000000000001", types.GroupServer)
	exp := time.Unix(1893456000, 0)
	msg := buildPrivateGroupInvite(group, "Equipe", "CODE1", exp)
	invite := msg.GetGroupInviteMessage()
	if invite == nil {
		t.Fatal("message is not a group invite")
	}
	if invite.GetGroupJID() != group.String() || invite.GetInviteCode() != "CODE1" ||
		invite.GetInviteExpiration() != exp.Unix() || invite.GetGroupName() != "Equipe" {
		t.Fatalf("invite = %+v", invite)
	}
	// Zero expiration leaves the field unset.
	noExp := buildPrivateGroupInvite(group, "Equipe", "CODE1", time.Time{}).GetGroupInviteMessage()
	if noExp.InviteExpiration != nil {
		t.Fatalf("zero expiration set: %+v", noExp)
	}
}

func TestDeliverBlockedInvitesBestEffort(t *testing.T) {
	group := types.NewJID("120363000000000001", types.GroupServer)
	exp := time.Unix(1893456000, 0)
	invites := []blockedInvite{
		{JID: types.NewJID("5511900000001", types.DefaultUserServer), Code: "OK1", Expiration: exp},
		{JID: types.NewJID("5511900000002", types.DefaultUserServer), Code: "FAIL", Expiration: exp},
		{JID: types.NewJID("5511900000003", types.DefaultUserServer), Code: "OK3", Expiration: exp},
	}
	var sentTo []types.JID
	var messages []*waE2E.Message
	sent, failed := deliverBlockedInvites(context.Background(), group, "Equipe", invites,
		func(_ context.Context, jid types.JID, msg *waE2E.Message) error {
			sentTo = append(sentTo, jid)
			messages = append(messages, msg)
			if msg.GetGroupInviteMessage().GetInviteCode() == "FAIL" {
				return errors.New("send failed")
			}
			return nil
		})
	if sent != 2 || failed != 1 {
		t.Fatalf("sent=%d failed=%d, want 2/1", sent, failed)
	}
	if len(sentTo) != 3 || len(messages) != 3 {
		t.Fatalf("attempted %d sends, %d messages", len(sentTo), len(messages))
	}
	for _, msg := range messages {
		if msg.GetGroupInviteMessage().GetGroupJID() != group.String() {
			t.Errorf("wrong group on invite: %+v", msg.GetGroupInviteMessage())
		}
	}
}
