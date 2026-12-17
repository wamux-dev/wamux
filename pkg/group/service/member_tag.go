package group_service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/polymorfa/hypermeow"
	waBinary "github.com/polymorfa/hypermeow/binary"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	"github.com/wamux-dev/wamux/pkg/utils"
	"google.golang.org/protobuf/proto"
)

// GroupParticipantTag is one member tag (WhatsApp group member label) set by a
// participant for themselves in a group.
type GroupParticipantTag struct {
	ID          string `json:"id" example:"1234567890@lid"`
	PhoneNumber string `json:"phoneNumber,omitempty" example:"5511999999999@s.whatsapp.net"`
	Tag         string `json:"tag" example:"Manager"`
	Timestamp   int64  `json:"timestamp,omitempty" example:"1767225600"`
}

type GetGroupParticipantTagsStruct struct {
	GroupJID string `json:"groupJid" example:"120363000000000000@g.us"`
}

type SetGroupMemberTagStruct struct {
	GroupJID string  `json:"groupJid" example:"120363000000000000@g.us"`
	Tag      *string `json:"tag" example:"Manager"`
}

// normalizeMemberTag validates a member tag per WhatsApp's rules: empty clears
// the tag, otherwise 2-30 characters without @ # $ % / ~ \ or control chars.
func normalizeMemberTag(raw string) (string, error) {
	tag := strings.TrimSpace(raw)
	if tag == "" {
		return "", nil
	}
	runes := []rune(tag)
	if len(runes) < 2 || len(runes) > 30 {
		return "", errors.New("tag must be between 2 and 30 characters")
	}
	if strings.ContainsAny(tag, `@#$%/~\`) {
		return "", errors.New(`tag must not contain @ # $ % / ~ \ characters`)
	}
	for _, r := range tag {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("tag must not contain control characters")
		}
	}
	return tag, nil
}

func parseGroupParticipantTags(groupNode *waBinary.Node) []GroupParticipantTag {
	tags := make([]GroupParticipantTag, 0)
	if groupNode == nil {
		return tags
	}
	for _, child := range groupNode.GetChildrenByTag("participant") {
		ag := child.AttrGetter()
		label := ag.OptionalString("participant_label")
		if label == "" {
			continue
		}
		jid := ag.JID("jid")
		if jid.IsEmpty() {
			continue
		}
		entry := GroupParticipantTag{
			ID:          jid.String(),
			Tag:         label,
			PhoneNumber: ag.OptionalJIDOrEmpty("phone_number").String(),
		}
		if exp := ag.OptionalUnixTime("participant_label_mtime"); !exp.IsZero() {
			entry.Timestamp = exp.Unix()
		} else if mtime := ag.OptionalInt("participant_label_mtime"); mtime > 0 {
			entry.Timestamp = int64(mtime)
		}
		tags = append(tags, entry)
	}
	return tags
}

// GetGroupParticipantTags fetches the member tags participants set for
// themselves in the group. Only participants with a tag are returned.
func (g *groupService) GetGroupParticipantTags(data *GetGroupParticipantTagsStruct, instance *instance_model.Instance) ([]GroupParticipantTag, error) {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}
	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok || recipient.Server != types.GroupServer {
		return nil, errors.New("invalid group jid")
	}
	recipient = utils.CanonicalJID(recipient).ToNonAD()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	resp, err := client.DangerousInternals().SendIQ(ctx, whatsmeow.DangerousInfoQuery{
		Namespace: "w:g2",
		Type:      whatsmeow.DangerousInfoQueryType("get"),
		To:        recipient,
		Content:   []waBinary.Node{{Tag: "query", Attrs: waBinary.Attrs{"request": "interactive"}}},
		Timeout:   20 * time.Second,
	})
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error fetching group member tags: %v", instance.Id, err)
		return nil, err
	}
	groupNode, ok := resp.GetOptionalChildByTag("group")
	if !ok {
		return nil, errors.New("group info response missing group node")
	}
	tags := parseGroupParticipantTags(&groupNode)
	g.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Retrieved %d group member tag(s)", instance.Id, len(tags))
	return tags, nil
}

// SetGroupMemberTag sets (or clears, when tag is empty/null) this account's
// own member tag in the group. WhatsApp transports it as a
// GROUP_MEMBER_LABEL_CHANGE protocol message with a meta member_tag node.
func (g *groupService) SetGroupMemberTag(data *SetGroupMemberTagStruct, instance *instance_model.Instance) error {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}
	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok || recipient.Server != types.GroupServer {
		return errors.New("invalid group jid")
	}
	recipient = utils.CanonicalJID(recipient).ToNonAD()

	raw := ""
	if data.Tag != nil {
		raw = *data.Tag
	}
	tag, err := normalizeMemberTag(raw)
	if err != nil {
		return err
	}

	now := time.Now().Unix()
	msg := &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: waE2E.ProtocolMessage_GROUP_MEMBER_LABEL_CHANGE.Enum(),
		MemberLabel: &waE2E.MemberLabel{
			Label:          proto.String(tag),
			LabelTimestamp: proto.Int64(now),
		},
	}}
	extra := whatsmeow.SendRequestExtra{AdditionalNodes: &[]waBinary.Node{{
		Tag:   "meta",
		Attrs: waBinary.Attrs{"tag_reason": "user_update", "appdata": "member_tag"},
	}}}
	if _, err := client.SendMessage(context.Background(), recipient, msg, extra); err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error setting group member tag: %v", instance.Id, err)
		return fmt.Errorf("setting group member tag: %w", err)
	}
	return nil
}
