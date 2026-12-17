package send_service

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/polymorfa/hypermeow/store"
	"github.com/polymorfa/hypermeow/types"
)

func TestSendPollHideVotersAndEndTime(t *testing.T) {
	h := newSendHarness(t)
	const endTime = int64(1893456000000) // 2030-01-01T00:00:00Z in ms
	_, err := h.SendPoll(&PollStruct{
		Number: testNumber, Question: "Lunch?", MaxAnswer: 1, Options: []string{"Yes", "No"},
		HideVoters: true, EndTime: endTime, FormatJid: raw(),
	}, h.instance)
	if err != nil {
		t.Fatalf("SendPoll: %v", err)
	}
	poll := h.only(t).msg.GetPollCreationMessage()
	if poll.GetHideParticipantName() != true || poll.GetEndTime() != endTime {
		t.Fatalf("poll hideVoters=%v endTime=%d", poll.GetHideParticipantName(), poll.GetEndTime())
	}

	// Defaults remain unset for compatibility.
	h2 := newSendHarness(t)
	if _, err := h2.SendPoll(&PollStruct{Number: testNumber, Question: "Q", MaxAnswer: 1, Options: []string{"A", "B"}, FormatJid: raw()}, h2.instance); err != nil {
		t.Fatal(err)
	}
	def := h2.only(t).msg.GetPollCreationMessage()
	if def.HideParticipantName != nil || def.EndTime != nil || def.GetEndTime() != 0 {
		t.Fatalf("default poll unexpectedly set options: %+v", def)
	}
}

type staticSecrets struct {
	store.MsgSecretStore
	secret []byte
	sender types.JID
}

func (s staticSecrets) GetMessageSecret(context.Context, types.JID, types.JID, types.MessageID) ([]byte, types.JID, error) {
	return s.secret, s.sender, nil
}
func (s staticSecrets) PutMessageSecret(context.Context, types.JID, types.JID, types.MessageID, []byte) error {
	return nil
}

func TestSendPollVoteBuildsEncryptedPollUpdate(t *testing.T) {
	h := newSendHarness(t)
	client := h.clientPointer.Get(testInstanceID)
	own := client.Store.ID.ToNonAD()
	client.Store.MsgSecrets = staticSecrets{secret: bytes.Repeat([]byte{7}, 32), sender: own}

	got, err := h.SendPollVote(&PollVoteStruct{
		Number: testNumber, PollMessageID: "POLL1", Votes: []string{"Yes"}, FormatJid: raw(),
	}, h.instance)
	if err != nil {
		t.Fatalf("SendPollVote: %v", err)
	}
	sent := h.only(t)
	update := sent.msg.GetPollUpdateMessage()
	if update == nil {
		t.Fatalf("sent message is not a poll update: %+v", sent.msg)
	}
	key := update.GetPollCreationMessageKey()
	if key.GetID() != "POLL1" || key.GetRemoteJID() != testRecipient.String() || !key.GetFromMe() {
		t.Fatalf("poll creation key = %+v", key)
	}
	if len(update.GetVote().GetEncPayload()) == 0 || len(update.GetVote().GetEncIV()) == 0 {
		t.Fatalf("vote was not encrypted: %+v", update.GetVote())
	}
	if got == nil || sent.extra.ID == "" {
		t.Fatalf("send result = %+v, extra = %+v", got, sent.extra)
	}
}

func TestSendPollVoteRequiresPollSenderForOtherUsersGroupPoll(t *testing.T) {
	h := newSendHarness(t)
	fromMe := false
	_, err := h.SendPollVote(&PollVoteStruct{
		Number: "120363000000000000@g.us", PollMessageID: "POLL1", Votes: []string{"Yes"},
		PollFromMe: &fromMe, FormatJid: raw(),
	}, h.instance)
	if err == nil || !strings.Contains(err.Error(), "pollSender") {
		t.Fatalf("err = %v", err)
	}
	if len(h.sent) != 0 {
		t.Fatal("sent a vote without pollSender")
	}
}

func TestSendPollVoteRejectsChannel(t *testing.T) {
	h := newSendHarness(t)
	_, err := h.SendPollVote(&PollVoteStruct{Number: "123@newsletter", PollMessageID: "POLL1", Votes: []string{"Yes"}}, h.instance)
	if err == nil || !strings.Contains(err.Error(), "channels") {
		t.Fatalf("err = %v", err)
	}
}

func TestSendPollVoteReportsMissingSecret(t *testing.T) {
	h := newSendHarness(t)
	client := h.clientPointer.Get(testInstanceID)
	client.Store.MsgSecrets = staticSecrets{}
	_, err := h.SendPollVote(&PollVoteStruct{Number: testNumber, PollMessageID: "POLL1", Votes: []string{"Yes"}, FormatJid: raw()}, h.instance)
	if err == nil || !strings.Contains(err.Error(), "failed to build poll vote") {
		t.Fatalf("err = %v", err)
	}
	if len(h.sent) != 0 {
		t.Fatal("sent vote without secret")
	}
}
