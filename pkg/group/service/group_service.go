package group_service

import (
	"context"
	"errors"
	"fmt"
	"github.com/wamux-dev/wamux/pkg/safemap"
	"io"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/polymorfa/hypermeow"
	waBinary "github.com/polymorfa/hypermeow/binary"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/vincent-petithory/dataurl"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	"github.com/wamux-dev/wamux/pkg/ssrf"
	"github.com/wamux-dev/wamux/pkg/utils"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

// groupImageHTTPClient bounds downloads of user-supplied group photo URLs. It is
// SSRF-guarded (see pkg/ssrf).
var groupImageHTTPClient = ssrf.DefaultClient(30 * time.Second)

// maxGroupPhotoBytes caps a single group-photo download. The bytes are held in
// memory and re-uploaded, so an unbounded fetch is a DoS vector.
const maxGroupPhotoBytes = 16 << 20 // 16 MiB

type GroupService interface {
	ListGroups(instance *instance_model.Instance) ([]*types.GroupInfo, error)
	GetGroupInfo(data *GetGroupInfoStruct, instance *instance_model.Instance) (*types.GroupInfo, error)
	GetGroupInviteLink(data *GetGroupInviteLinkStruct, instance *instance_model.Instance) (string, error)
	SetGroupPhoto(data *SetGroupPhotoStruct, instance *instance_model.Instance) (string, error)
	SetGroupName(data *SetGroupNameStruct, instance *instance_model.Instance) error
	SetGroupDescription(data *SetGroupDescriptionStruct, instance *instance_model.Instance) error
	CreateGroup(data *CreateGroupStruct, instance *instance_model.Instance) (gin.H, error)
	UpdateParticipant(data *AddParticipantStruct, instance *instance_model.Instance) error
	UpdateGroupSettings(data *UpdateGroupSettingsStruct, instance *instance_model.Instance) error
	GetGroupRequestParticipants(data *GetGroupRequestParticipantsStruct, instance *instance_model.Instance) ([]EnrichedGroupParticipantRequest, error)
	UpdateGroupRequestParticipants(data *UpdateGroupRequestParticipantsStruct, instance *instance_model.Instance) ([]types.GroupParticipant, error)
	GetMyGroups(instance *instance_model.Instance) ([]types.GroupInfo, error)
	JoinGroupLink(data *JoinGroupStruct, instance *instance_model.Instance) error
	LeaveGroup(data *LeaveGroupStruct, instance *instance_model.Instance) error
	GetGroupParticipantTags(data *GetGroupParticipantTagsStruct, instance *instance_model.Instance) ([]GroupParticipantTag, error)
	SetGroupMemberTag(data *SetGroupMemberTagStruct, instance *instance_model.Instance) error
	GetMemberShareHistoryMode(data *GetMemberShareHistoryModeStruct, instance *instance_model.Instance) (*MemberShareHistoryMode, error)
	SetMemberShareHistoryMode(data *SetMemberShareHistoryModeStruct, instance *instance_model.Instance) error
}

type groupService struct {
	clientPointer    *safemap.Map[*whatsmeow.Client]
	whatsmeowService whatsmeow_service.WhatsmeowService
	loggerWrapper    *logger_wrapper.LoggerManager
}

type SimpleGroupInfo struct {
	JID       types.JID `json:"jid"`
	GroupName string    `json:"groupName"`
}

type GroupCollection struct {
	Groups []SimpleGroupInfo
}

type GetGroupInfoStruct struct {
	GroupJID string `json:"groupJid" example:"120363000000000000@g.us"`
}

type GetGroupInviteLinkStruct struct {
	GroupJID string `json:"groupJid" example:"120363000000000000@g.us"`
	Reset    bool   `json:"reset" example:"false"`
}

type SetGroupPhotoStruct struct {
	GroupJID string `json:"groupJid" example:"120363000000000000@g.us"`
	Image    string `json:"image" example:"data:image/jpeg;base64,/9j/4AAQSkZJRgABAQ..."`
}

type SetGroupNameStruct struct {
	GroupJID string `json:"groupJid" example:"120363000000000000@g.us"`
	Name     string `json:"name" example:"Equipe Vendas"`
}

type SetGroupDescriptionStruct struct {
	GroupJID    string `json:"groupJid" example:"120363000000000000@g.us"`
	Description string `json:"description" example:"Grupo de atendimento da loja"`
}

type CreateGroupStruct struct {
	GroupName    string   `json:"groupName" example:"Equipe Vendas"`
	Participants []string `json:"participants" example:"5511999999999,5511888888888"`
}

type AddParticipantStruct struct {
	GroupJID     types.JID                   `json:"groupJid"`
	Participants []string                    `json:"participants" example:"5511999999999"`
	Action       whatsmeow.ParticipantChange `json:"action" example:"add"`
	// AutoInvite, for action=add only, sends a private group invite to
	// participants whose direct add was blocked and returned an invite code.
	// Defaults to true; send false to keep only the failed add result.
	AutoInvite *bool `json:"autoInvite,omitempty" example:"true"`
}

type JoinGroupStruct struct {
	Code string `json:"code" example:"AbCdEfGhIjKlMnOpQrStUv"`
}

type LeaveGroupStruct struct {
	GroupJID types.JID `json:"groupJid"`
}

type UpdateGroupSettingsStruct struct {
	GroupJID string `json:"groupJid" example:"120363000000000000@g.us"`
	Action   string `json:"action" example:"announcement"` // announcement, not_announcement, locked, unlocked
}

type GetGroupRequestParticipantsStruct struct {
	GroupJID string `json:"groupJid"`
}

// Estrutura enriquecida com PushName
type EnrichedGroupParticipantRequest struct {
	JID         types.JID `json:"JID"`
	RequestedAt time.Time `json:"RequestedAt"`
	PushName    string    `json:"PushName"`
}

type UpdateGroupRequestParticipantsStruct struct {
	GroupJID     string   `json:"groupJid"`
	Action       string   `json:"action"` // approve, reject
	Participants []string `json:"participants"`
}

func (g *groupService) ensureClientConnected(instanceId string) (*whatsmeow.Client, error) {
	return whatsmeow_service.EnsureClientConnected(context.Background(), g.clientPointer, g.whatsmeowService, g.loggerWrapper, instanceId, nil)
}

func (g *groupService) ListGroups(instance *instance_model.Instance) ([]*types.GroupInfo, error) {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	resp, err := client.GetJoinedGroups(context.Background())
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error getting groups: %v", instance.Id, err)
		return nil, err
	}

	gc := new(GroupCollection)
	for _, info := range resp {
		simpleGroup := SimpleGroupInfo{
			JID:       info.JID,
			GroupName: info.GroupName.Name,
		}
		gc.Groups = append(gc.Groups, simpleGroup)
	}

	return resp, nil
}

func (g *groupService) GetGroupInfo(data *GetGroupInfoStruct, instance *instance_model.Instance) (*types.GroupInfo, error) {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return nil, errors.New("invalid group jid")
	}

	resp, err := client.GetGroupInfo(context.Background(), recipient)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error mute chat: %v", instance.Id, err)
		return nil, err
	}

	return resp, nil
}

func (g *groupService) GetGroupInviteLink(data *GetGroupInviteLinkStruct, instance *instance_model.Instance) (string, error) {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid group jid")
	}

	resp, err := client.GetGroupInviteLink(context.Background(), recipient, data.Reset)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error mute chat: %v", instance.Id, err)
		return "", err
	}

	return resp, nil
}

func (g *groupService) SetGroupPhoto(data *SetGroupPhotoStruct, instance *instance_model.Instance) (string, error) {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid group jid")
	}

	var fileData []byte

	if strings.HasPrefix(data.Image, "http://") || strings.HasPrefix(data.Image, "https://") {
		resp, err := groupImageHTTPClient.Get(data.Image)
		if err != nil {
			g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Could not download image from URL", instance.Id)
			return "", fmt.Errorf("failed to fetch image from URL: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Group photo URL returned HTTP %s", instance.Id, resp.Status)
			return "", fmt.Errorf("failed to fetch image: HTTP %s", resp.Status)
		}

		fileData, err = io.ReadAll(io.LimitReader(resp.Body, maxGroupPhotoBytes+1))
		if err != nil {
			g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Could not read image data from URL", instance.Id)
			return "", fmt.Errorf("failed to read image data: %v", err)
		}
		if len(fileData) > maxGroupPhotoBytes {
			g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Group photo exceeds %d bytes", instance.Id, maxGroupPhotoBytes)
			return "", fmt.Errorf("image exceeds %d bytes", maxGroupPhotoBytes)
		}

	} else if strings.HasPrefix(data.Image, "data:image/jpeg;base64,") || strings.HasPrefix(data.Image, "data:image/png;base64,") {
		dataURL, err := dataurl.DecodeString(data.Image)
		if err != nil {
			g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Could not decode base64 encoded data from payload", instance.Id)
			return "", err
		}
		fileData = dataURL.Data
	} else {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Image data should start with \"data:image/jpeg;base64,\" or be a valid URL", instance.Id)
		return "", errors.New("image data should be a valid URL or start with \"data:image/jpeg;base64,\"")
	}

	pictureID, err := client.SetGroupPhoto(context.Background(), recipient, fileData)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error setting group photo: %v", instance.Id, err)
		return "", err
	}

	return pictureID, nil
}

func (g *groupService) SetGroupName(data *SetGroupNameStruct, instance *instance_model.Instance) error {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return errors.New("invalid group jid")
	}

	g.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Attempting to set group name for %s", instance.Id, recipient.String())

	err = client.SetGroupName(context.Background(), recipient, data.Name)
	if err != nil {
		// Log mais detalhado para erro 409
		if strings.Contains(err.Error(), "409") || strings.Contains(err.Error(), "conflict") {
			g.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] WhatsApp returned 409 conflict when setting name. This usually means: rate limit, duplicate content, or insufficient permissions", instance.Id)
		}
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error setting group name: %v", instance.Id, err)
		return err
	}

	g.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Group name set successfully", instance.Id)
	return nil
}

func (g *groupService) SetGroupDescription(data *SetGroupDescriptionStruct, instance *instance_model.Instance) error {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return errors.New("invalid group jid")
	}

	g.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Attempting to set group description for %s", instance.Id, recipient.String())

	// Use SetGroupTopic instead of SetGroupDescription (proper WhatsApp method)
	// Empty strings for previousID and newID will be auto-filled by the library
	err = client.SetGroupTopic(context.Background(), recipient, "", "", data.Description)
	if err != nil {
		// Log mais detalhado para erro 409
		if strings.Contains(err.Error(), "409") || strings.Contains(err.Error(), "conflict") {
			g.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] WhatsApp returned 409 conflict when setting description. This usually means: rate limit, duplicate content, or insufficient permissions", instance.Id)
		}
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error setting group description: %v", instance.Id, err)
		return err
	}

	g.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Group description set successfully", instance.Id)
	return nil
}

func (g *groupService) CreateGroup(data *CreateGroupStruct, instance *instance_model.Instance) (gin.H, error) {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	participants, err := normalizeParticipantJIDs(data.Participants)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return nil, err
	}

	resp, err := client.CreateGroup(context.Background(), whatsmeow.ReqCreateGroup{
		Name:         data.GroupName,
		Participants: participants,
	})
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error create group: %v", instance.Id, err)
		return nil, err
	}

	var failed []types.JID
	for _, participant := range resp.Participants {
		if participant.Error != 0 {
			failed = append(failed, participant.JID)
		}
	}

	var added []types.JID
	infoResp, err := client.GetGroupInfo(context.Background(), resp.JID)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error get group info: %v", instance.Id, err)
		return nil, err
	}
	for _, add := range infoResp.Participants {
		added = append(added, add.JID)
	}

	response := gin.H{
		"jid":    resp.JID,
		"name":   resp.Name,
		"owner":  resp.OwnerJID,
		"added":  added,
		"failed": failed,
	}

	return response, nil
}

// normalizeParticipantJIDs parses participant phone numbers / LIDs / group JIDs
// into JIDs ready to send to WhatsApp.
//
// utils.ParseJID (via CreateJID) prefixes phone numbers with "+", e.g.
// "+5514999999999@s.whatsapp.net". WhatsApp cannot resolve that form for group
// create/add-participant operations: the IQ is dropped and whatsmeow returns
// "info query timed out". CanonicalJID strips the "+" and leaves LID/group JIDs
// untouched.
func normalizeParticipantJIDs(numbers []string) ([]types.JID, error) {
	participants := make([]types.JID, 0, len(numbers))
	for _, number := range numbers {
		recipient, ok := utils.ParseJID(number)
		if !ok {
			return nil, errors.New("invalid phone number")
		}
		participants = append(participants, utils.CanonicalJID(recipient))
	}
	return participants, nil
}

func (g *groupService) UpdateParticipant(data *AddParticipantStruct, instance *instance_model.Instance) error {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	participants, err := normalizeParticipantJIDs(data.Participants)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return err
	}

	results, err := client.UpdateGroupParticipants(context.Background(), data.GroupJID, participants, data.Action)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error create group: %v", instance.Id, err)
		return err
	}

	// Adding a participant can be blocked by their privacy settings; WhatsApp
	// then returns an add_request invite code. Offer the private invite
	// fallback automatically (best-effort) unless the caller disabled it.
	if data.Action == whatsmeow.ParticipantChangeAdd && (data.AutoInvite == nil || *data.AutoInvite) {
		invites := blockedParticipantInvites(results)
		if len(invites) > 0 {
			groupName := ""
			if info, ierr := client.GetGroupInfo(context.Background(), data.GroupJID); ierr == nil && info != nil {
				groupName = info.GroupName.Name
			}
			sent, failed := deliverBlockedInvites(context.Background(), data.GroupJID, groupName, invites,
				func(ctx context.Context, jid types.JID, msg *waE2E.Message) error {
					_, err := client.SendMessage(ctx, jid, msg)
					return err
				})
			log := g.loggerWrapper.GetLogger(instance.Id)
			if sent > 0 {
				log.LogInfo("[%s] Sent %d private group invite(s) to blocked participants", instance.Id, sent)
			}
			if failed > 0 {
				log.LogWarn("[%s] Failed to send %d private group invite(s) to blocked participants", instance.Id, failed)
			}
		}
	}

	return nil
}

func (g *groupService) GetMyGroups(instance *instance_model.Instance) ([]types.GroupInfo, error) {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	if client.Store.ID == nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] cannot get my groups: instance is not logged in", instance.Id)
		return nil, errors.New("instance is not logged in")
	}

	resp, err := client.GetJoinedGroups(context.Background())
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error getting joined groups: %v", instance.Id, err)
		return nil, err
	}

	return filterGroupsOwnedBy(resp, *client.Store.ID, client.Store.LID), nil
}

// filterGroupsOwnedBy returns the groups owned by the account identified by
// selfPN (phone-number JID, Store.ID) and/or selfLID (LID, Store.LID).
//
// WhatsApp reports group owners using LID addressing on modern accounts
// (GroupInfo.AddressingMode == "lid"): OwnerJID holds the owner's LID while
// OwnerPN holds their phone-number JID. Since the account's own identifiers are
// Store.ID (PN) and Store.LID, matching only OwnerJID against Store.ID misses
// groups this account actually owns.
//
// The comparison deliberately works on the raw JID structs instead of
// round-tripping through utils.ParseJID: CreateJID intentionally prefixes phone
// numbers with "+", so a parsed JID never equals the digits-only owner JID
// returned by WhatsApp and the filter matched nothing. ToNonAD normalizes away
// the device/agent suffix on both sides.
func filterGroupsOwnedBy(groups []*types.GroupInfo, selfPN, selfLID types.JID) []types.GroupInfo {
	self := make(map[types.JID]struct{}, 2)
	if !selfPN.IsEmpty() {
		self[selfPN.ToNonAD()] = struct{}{}
	}
	if !selfLID.IsEmpty() {
		self[selfLID.ToNonAD()] = struct{}{}
	}

	owned := make([]types.GroupInfo, 0)
	for _, group := range groups {
		if _, ok := self[group.OwnerJID.ToNonAD()]; ok {
			owned = append(owned, *group)
			continue
		}
		if !group.OwnerPN.IsEmpty() {
			if _, ok := self[group.OwnerPN.ToNonAD()]; ok {
				owned = append(owned, *group)
			}
		}
	}
	return owned
}

func (g *groupService) JoinGroupLink(data *JoinGroupStruct, instance *instance_model.Instance) error {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	_, err = client.JoinGroupWithLink(context.Background(), data.Code)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error create group: %v", instance.Id, err)
		return err
	}

	return nil
}

func (g *groupService) LeaveGroup(data *LeaveGroupStruct, instance *instance_model.Instance) error {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	err = client.LeaveGroup(context.Background(), data.GroupJID)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error leave group: %v", instance.Id, err)
		return err
	}

	return nil
}

func (g *groupService) UpdateGroupSettings(data *UpdateGroupSettingsStruct, instance *instance_model.Instance) error {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating group jid", instance.Id)
		return errors.New("invalid group jid")
	}

	// Validate action
	validActions := map[string]bool{
		"announcement":     true,
		"not_announcement": true,
		"locked":           true,
		"unlocked":         true,
		"approval_on":      true,
		"approval_off":     true,
		"admin_add":        true,
		"all_member_add":   true,
	}

	if !validActions[data.Action] {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Invalid action: %s", instance.Id, data.Action)
		return errors.New("invalid action. Valid actions: announcement, not_announcement, locked, unlocked, approval_on, approval_off, admin_add, all_member_add")
	}

	// Apply settings based on action
	switch data.Action {
	case "announcement":
		err = client.SetGroupAnnounce(context.Background(), recipient, true)
	case "not_announcement":
		err = client.SetGroupAnnounce(context.Background(), recipient, false)
	case "locked":
		err = client.SetGroupLocked(context.Background(), recipient, true)
	case "unlocked":
		err = client.SetGroupLocked(context.Background(), recipient, false)
	case "approval_on":
		err = client.SetGroupJoinApprovalMode(context.Background(), recipient, true)
	case "approval_off":
		err = client.SetGroupJoinApprovalMode(context.Background(), recipient, false)
	case "admin_add":
		err = client.SetGroupMemberAddMode(context.Background(), recipient, "admin_add")
	case "all_member_add":
		err = client.SetGroupMemberAddMode(context.Background(), recipient, "all_member_add")
	}

	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error updating group settings: %v", instance.Id, err)
		return err
	}

	g.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Group settings updated successfully: %s", instance.Id, data.Action)
	return nil
}

func (g *groupService) GetGroupRequestParticipants(data *GetGroupRequestParticipantsStruct, instance *instance_model.Instance) ([]EnrichedGroupParticipantRequest, error) {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating group jid", instance.Id)
		return nil, errors.New("invalid group jid")
	}

	requests, err := client.GetGroupRequestParticipants(context.Background(), recipient)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error getting group request participants: %v", instance.Id, err)
		return nil, err
	}

	g.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Retrieved %d pending group requests", instance.Id, len(requests))

	// Enriquecer com informações de usuário (PushName)
	enrichedRequests := make([]EnrichedGroupParticipantRequest, len(requests))
	jidsToFetch := make([]types.JID, 0, len(requests))

	for _, req := range requests {
		if req.JID.User != "" {
			jidsToFetch = append(jidsToFetch, req.JID)
		}
	}

	// Buscar informações de usuário em lote
	userInfoMap := make(map[types.JID]types.UserInfo)
	if len(jidsToFetch) > 0 {
		userInfoMap, err = client.GetUserInfo(context.Background(), jidsToFetch)
		if err != nil {
			g.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Could not fetch user info: %v", instance.Id, err)
			// Continuar sem pushName se falhar
		}
	}

	// Montar resposta enriquecida
	for i, req := range requests {
		enrichedRequests[i] = EnrichedGroupParticipantRequest{
			JID:         req.JID,
			RequestedAt: req.RequestedAt,
			PushName:    "",
		}

		// Tentar obter PushName
		lookupJID := req.JID

		if userInfo, found := userInfoMap[lookupJID]; found {
			// VerifiedName é ponteiro, verificar se não é nil
			if userInfo.VerifiedName != nil && userInfo.VerifiedName.Details.GetVerifiedName() != "" {
				enrichedRequests[i].PushName = userInfo.VerifiedName.Details.GetVerifiedName()
			}
		}

		// Tentar obter do store de contatos se não tiver VerifiedName
		if enrichedRequests[i].PushName == "" && client.Store.Contacts != nil {
			if contactInfo, err := client.Store.Contacts.GetContact(context.Background(), lookupJID); err == nil && contactInfo.PushName != "" {
				enrichedRequests[i].PushName = contactInfo.PushName
			} else if contactInfo.FullName != "" {
				enrichedRequests[i].PushName = contactInfo.FullName
			}
		}
	}

	return enrichedRequests, nil
}

// pendingRequestByUser reads the raw membership_approval_requests IQ,
// whose nodes carry both jid (LID) and phone_number attributes. The typed
// GetGroupRequestParticipants API drops phone_number, and the local LID
// store may not hold the pair — either gap makes PN-addressed approvals
// hang server-side, so this raw read is the authoritative mapping.
func pendingRequestByUser(ctx context.Context, client *whatsmeow.Client, group types.JID) map[string]types.JID {
	out := map[string]types.JID{}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := client.DangerousInternals().SendIQ(ctx, whatsmeow.DangerousInfoQuery{
		Namespace: "w:g2",
		Type:      whatsmeow.DangerousInfoQueryType("get"),
		To:        group,
		Content:   []waBinary.Node{{Tag: "membership_approval_requests"}},
		Timeout:   10 * time.Second,
	})
	if err != nil || resp == nil {
		return out
	}
	requests, ok := resp.GetOptionalChildByTag("membership_approval_requests")
	if !ok {
		return out
	}
	for _, child := range requests.GetChildrenByTag("membership_approval_request") {
		ag := child.AttrGetter()
		jid := ag.JID("jid")
		if jid.IsEmpty() {
			continue
		}
		out[strings.TrimPrefix(jid.User, "+")] = jid
		if pn := ag.OptionalJIDOrEmpty("phone_number"); !pn.IsEmpty() {
			out[strings.TrimPrefix(pn.User, "+")] = jid
		}
	}
	return out
}

func (g *groupService) UpdateGroupRequestParticipants(data *UpdateGroupRequestParticipantsStruct, instance *instance_model.Instance) ([]types.GroupParticipant, error) {
	client, err := g.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	recipient, ok := utils.ParseJID(data.GroupJID)
	if !ok {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating group jid", instance.Id)
		return nil, errors.New("invalid group jid")
	}

	// Validate action
	var action whatsmeow.ParticipantRequestChange
	switch data.Action {
	case "approve":
		action = whatsmeow.ParticipantChangeApprove
	case "reject":
		action = whatsmeow.ParticipantChangeReject
	default:
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Invalid action: %s", instance.Id, data.Action)
		return nil, errors.New("invalid action. Valid actions: approve, reject")
	}

	// Parse participants JIDs. Join requests are keyed by the requester's
	// LID in LID-addressed groups: addressing the approval IQ with the
	// phone-number JID is silently dropped by the server (the call hangs
	// until the IQ timeout — reproduced live). The pending-request list
	// is authoritative for the JID form, so map inputs through it first
	// (by LID user or resolved PN), then fall back to generic PN→LID.
	requestByUser := pendingRequestByUser(context.Background(), client, recipient)
	if requests, rerr := client.GetGroupRequestParticipants(context.Background(), recipient); rerr == nil {
		for _, req := range requests {
			requestByUser[strings.TrimPrefix(req.JID.User, "+")] = req.JID
			if client.Store != nil && client.Store.LIDs != nil {
				if pn, err := client.Store.LIDs.GetPNForLID(context.Background(), req.JID); err == nil && !pn.IsEmpty() {
					requestByUser[strings.TrimPrefix(pn.User, "+")] = req.JID
				}
			}
		}
	}
	// The local LID store may not hold the pair (observed live), so also
	// map from the group's own participant list, which carries both the
	// LID and phone-number JIDs per member.
	if info, ierr := client.GetGroupInfo(context.Background(), recipient); ierr == nil && info != nil {
		for _, p := range info.Participants {
			lid := p.JID
			if !p.LID.IsEmpty() {
				lid = p.LID
			}
			if lid.IsEmpty() {
				continue
			}
			requestByUser[strings.TrimPrefix(lid.User, "+")] = lid
			if !p.PhoneNumber.IsEmpty() {
				requestByUser[strings.TrimPrefix(p.PhoneNumber.User, "+")] = lid
			}
			if p.JID.Server == types.DefaultUserServer && lid.Server == types.HiddenUserServer {
				requestByUser[strings.TrimPrefix(p.JID.User, "+")] = lid
			}
		}
	}
	var participants []types.JID
	for _, participant := range data.Participants {
		participantJID, ok := utils.ParseJID(participant)
		if !ok {
			g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating participant jid: %s", instance.Id, participant)
			return nil, errors.New("invalid participant jid: " + participant)
		}
		if mapped, ok := requestByUser[strings.TrimPrefix(participantJID.User, "+")]; ok {
			participantJID = mapped
		} else if participantJID.Server == types.DefaultUserServer {
			// Bounded: ResolveLID's usync fallback can hang for minutes
			// on LID-hidden users. Fail fast instead of sending an IQ
			// the server silently drops (2m30s timeout observed live).
			rctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			lid, err := client.ResolveLID(rctx, participantJID)
			cancel()
			if err == nil && !lid.IsEmpty() {
				participantJID = lid
			} else {
				g.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] could not resolve %s to LID for %s: %v (known mappings: %d)", instance.Id, participantJID.String(), data.Action, err, len(requestByUser))
				return nil, fmt.Errorf("participant %s has no pending join request (use the JID from GET /group/requestparticipants)", participant)
			}
		}
		participants = append(participants, participantJID)
	}

	results, err := client.UpdateGroupRequestParticipants(context.Background(), recipient, participants, action)
	if err != nil {
		g.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error updating group request participants: %v", instance.Id, err)
		return nil, err
	}

	g.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Successfully %sd %d participants", instance.Id, data.Action, len(participants))
	return results, nil
}

func NewGroupService(
	clientPointer *safemap.Map[*whatsmeow.Client],
	whatsmeowService whatsmeow_service.WhatsmeowService,
	loggerWrapper *logger_wrapper.LoggerManager,
) GroupService {
	return &groupService{
		clientPointer:    clientPointer,
		whatsmeowService: whatsmeowService,
		loggerWrapper:    loggerWrapper,
	}
}
