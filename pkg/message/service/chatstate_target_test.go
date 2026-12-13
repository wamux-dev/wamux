package message_service

import (
	"context"
	"errors"
	"testing"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/store"
	"github.com/polymorfa/hypermeow/types"
)

type fakeLIDStore struct {
	store.LIDStore
	lid types.JID
	err error
}

func (f fakeLIDStore) GetLIDForPN(_ context.Context, _ types.JID) (types.JID, error) {
	return f.lid, f.err
}

func clientWithLIDs(lids store.LIDStore) *whatsmeow.Client {
	return whatsmeow.NewClient(&store.Device{LIDs: lids}, nil)
}

// chatstate is routed in the conversation's addressing mode: LID-addressed
// chats drop PN-addressed chatstate silently (verified live), so the
// target resolves to the recipient's LID when the mapping is known.
func TestChatstateTargetPrefersLIDWhenMapped(t *testing.T) {
	pn := types.NewJID("5511999990002", types.DefaultUserServer)
	lid := types.JID{User: "100000000000002", Server: types.HiddenUserServer, Device: 7}

	client := clientWithLIDs(fakeLIDStore{lid: lid})
	if got := chatstateTarget(client, pn); got != lid.ToNonAD() {
		t.Fatalf("mapped: got %s, want %s", got, lid.ToNonAD())
	}

	client = clientWithLIDs(fakeLIDStore{})
	if got := chatstateTarget(client, pn); got != pn {
		t.Fatalf("unmapped: got %s, want recipient %s", got, pn)
	}

	client = clientWithLIDs(fakeLIDStore{err: errors.New("no mapping")})
	if got := chatstateTarget(client, pn); got != pn {
		t.Fatalf("lookup error: got %s, want recipient %s", got, pn)
	}

	if got := chatstateTarget(nil, pn); got != pn {
		t.Fatalf("nil client: got %s, want recipient %s", got, pn)
	}
	if got := chatstateTarget(clientWithLIDs(nil), pn); got != pn {
		t.Fatalf("nil store: got %s, want recipient %s", got, pn)
	}
}
