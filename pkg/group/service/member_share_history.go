package group_service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/polymorfa/hypermeow"
	waBinary "github.com/polymorfa/hypermeow/binary"
	"github.com/polymorfa/hypermeow/types"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	"github.com/wamux-dev/wamux/pkg/utils"
)

// Query ID of WA Web's WAWebMexUpdateGroupPropertyJobMutation, used to change
// who may share recent group history with newly added members.
const queryGroupUpdateProperty = "9418211574894172"

type MemberShareHistoryMode struct {
	MembersCanShareHistory bool `json:"membersCanShareHistory" example:"true"`
}

type GetMemberShareHistoryModeStruct struct {
	GroupJID string `json:"groupJid" example:"120363000000000000@g.us"`
}

type SetMemberShareHistoryModeStruct struct {
	GroupJID               string `json:"groupJid" example:"120363000000000000@g.us"`
	MembersCanShareHistory bool   `json:"membersCanShareHistory" example:"true"`
}

func memberShareHistoryModeWire(value bool) string {
	if value {
		return "ALL_MEMBER_SHARE"
	}
	return "ADMIN_SHARE"
}

func parseMemberShareHistoryModeWire(mode string) bool {
	return strings.EqualFold(strings.TrimSpace(mode), "ALL_MEMBER_SHARE")
}

func memberShareHistoryModeFromNode(groupNode *waBinary.Node) (string, bool) {
	if groupNode == nil {
		return "", false
	}
	child, ok := groupNode.GetOptionalChildByTag("member_share_group_history_mode")
	if !ok {
		return "", false
	}
	switch v := child.Content.(type) {
	case []byte:
		if mode := strings.TrimSpace(string(v)); mode != "" {
			return mode, true
		}
	case string:
		if mode := strings.TrimSpace(v); mode != "" {
			return mode, true
		}
	}
	// Be tolerant of attribute-based encodings seen across server revisions.
	for _, key := range []string{"value", "mode", "state"} {
		if mode := child.AttrGetter().OptionalString(key); mode != "" {
			return mode, true
		}
	}
	return "", false
}

// validateGroupPropertyUpdate parses the MEX response and requires the
// update-property state to be ACTIVE, matching WA Web's success check.
func validateGroupPropertyUpdate(data []byte) error {
	if len(data) == 0 {
		return errors.New("group property update returned no data")
	}
	var resp struct {
		Update *struct {
			State string `json:"state"`
		} `json:"xwa2_group_update_property"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return fmt.Errorf("group property update decode: %w", err)
	}
	if resp.Update == nil {
		return errors.New("group property update returned no state")
	}
	if resp.Update.State != "ACTIVE" {
		return fmt.Errorf("group property update failed: state %q", resp.Update.State)
	}
	return nil
}

func (g *groupService) GetMemberShareHistoryMode(data *GetMemberShareHistoryModeStruct, instance *instance_model.Instance) (*MemberShareHistoryMode, error) {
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
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error fetching member-share-history-mode: %v", instance.Id, err)
		return nil, err
	}
	groupNode, ok := resp.GetOptionalChildByTag("group")
	if !ok {
		return nil, errors.New("group info response missing group node")
	}
	mode, found := memberShareHistoryModeFromNode(&groupNode)
	if !found {
		// Groups on older server versions omit the node; WhatsApp's default is
		// that members can share history.
		return &MemberShareHistoryMode{MembersCanShareHistory: true}, nil
	}
	return &MemberShareHistoryMode{MembersCanShareHistory: parseMemberShareHistoryModeWire(mode)}, nil
}

func (g *groupService) SetMemberShareHistoryMode(data *SetMemberShareHistoryModeStruct, instance *instance_model.Instance) error {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}
	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok || recipient.Server != types.GroupServer {
		return errors.New("invalid group jid")
	}
	recipient = utils.CanonicalJID(recipient).ToNonAD()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raw, err := client.DangerousInternals().SendMexIQ(ctx, queryGroupUpdateProperty, map[string]any{
		"group_id": recipient.String(),
		"update": map[string]any{
			"member_share_group_history_mode": memberShareHistoryModeWire(data.MembersCanShareHistory),
		},
	})
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error updating member-share-history-mode: %v", instance.Id, err)
		return err
	}
	if err := validateGroupPropertyUpdate(raw); err != nil {
		return err
	}
	g.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Group member-share-history-mode updated successfully", instance.Id)
	return nil
}
