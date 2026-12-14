package whatsmeow_service

import (
	"context"
	"testing"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/store"
	"github.com/polymorfa/hypermeow/types"
)

type fakeLIDMapping struct {
	store.LIDStore
	pn  types.JID
	lid types.JID
}

func (f fakeLIDMapping) GetPNForLID(_ context.Context, _ types.JID) (types.JID, error) {
	return f.pn, nil
}

func (f fakeLIDMapping) GetLIDForPN(_ context.Context, _ types.JID) (types.JID, error) {
	return f.lid, nil
}

func clientWithMapping(pn, lid types.JID) *whatsmeow.Client {
	return whatsmeow.NewClient(&store.Device{LIDs: fakeLIDMapping{pn: pn, lid: lid}}, nil)
}

// The subscription must cover both addressing forms: WhatsApp routes
// presence/chatstate in the conversation's mode, and a subscription in
// only one form does not deliver the other (verified live).
func TestPresenceSubscribeFormsCoverBothAddressingModes(t *testing.T) {
	pn := types.NewJID("5511999990002", types.DefaultUserServer)
	lid := types.JID{User: "100000000000002", Server: types.HiddenUserServer}
	client := clientWithMapping(pn, lid)

	want := []types.JID{pn, lid}
	for _, peer := range []types.JID{pn, lid} {
		got := presenceSubscribeForms(client, peer)
		if len(got) != len(want) {
			t.Fatalf("peer %s: forms = %v, want %v", peer, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("peer %s: forms = %v, want %v", peer, got, want)
			}
		}
	}

	// Without a mapping store the peer form is the only subscription.
	bare := whatsmeow.NewClient(&store.Device{}, nil)
	if got := presenceSubscribeForms(bare, pn); len(got) != 1 || got[0] != pn {
		t.Fatalf("unmapped: forms = %v, want [%s]", got, pn)
	}
}

// Groups subscribe the group JID itself (one form; no PN/LID alternate).
// Verified live: with that subscription, member composing arrives as
// ChatPresence{Chat: group, Sender: participant, IsGroup: true}.
func TestPresenceSubscribeFormsForGroupIsTheGroupOnly(t *testing.T) {
	group := types.JID{User: "120363000000000001", Server: types.GroupServer}
	pn := types.NewJID("5511999990002", types.DefaultUserServer)
	lid := types.JID{User: "100000000000002", Server: types.HiddenUserServer}
	client := clientWithMapping(pn, lid)

	got := presenceSubscribeForms(client, group)
	if len(got) != 1 || got[0] != group {
		t.Fatalf("group forms = %v, want [%s]", got, group)
	}
}
