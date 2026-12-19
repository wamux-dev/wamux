package user_service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/wamux-dev/wamux/pkg/avatarcache"
	"github.com/wamux-dev/wamux/pkg/safego"
	"github.com/wamux-dev/wamux/pkg/safemap"
	"golang.org/x/sync/singleflight"

	"github.com/polymorfa/hypermeow"
	waBinary "github.com/polymorfa/hypermeow/binary"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	"github.com/wamux-dev/wamux/pkg/ssrf"
	"github.com/wamux-dev/wamux/pkg/utils"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

// avatarRequestTimeout bounds POST /user/avatar so clients (e.g. Chatwoot at 12s)
// get a clear HTTP error instead of a hung connection waiting for the ~75s IQ default.
const avatarRequestTimeout = 8 * time.Second

// profileNameTimeout bounds the account-level profile-name IQ so POST
// /user/profileName can never hang (issue #176).
const profileNameTimeout = 15 * time.Second

// profilePictureHTTPClient bounds downloads of user-supplied profile-picture URLs.
// It is SSRF-guarded: avatar URLs come from the request and must not be able to
// reach loopback/private/link-local hosts. See pkg/ssrf.
var profilePictureHTTPClient = ssrf.DefaultClient(30 * time.Second)

// userInfoRequestTimeout bounds the usync IQ on POST /user/info.
const userInfoRequestTimeout = 10 * time.Second

// pictureURLEnrichBudget is the total wall-clock budget for best-effort PictureURL
// enrichment after usync (shared across all users in the response).
const pictureURLEnrichBudget = 5 * time.Second

// ErrAvatarRateLimited tells the caller to back off profile-picture queries.
var ErrAvatarRateLimited = errors.New("avatar rate limit exceeded")

type UserService interface {
	GetUser(ctx context.Context, data *CheckUserStruct, instance *instance_model.Instance) (*UserCollection, error)
	CheckUser(ctx context.Context, data *CheckUserStruct, instance *instance_model.Instance) (*CheckUserCollection, error)
	GetAvatar(ctx context.Context, data *GetAvatarStruct, instance *instance_model.Instance) (*types.ProfilePictureInfo, error)
	GetAvatars(ctx context.Context, data *GetAvatarsStruct, instance *instance_model.Instance) ([]AvatarResult, error)
	GetContacts(instance *instance_model.Instance) ([]ContactInfo, error)
	SaveContact(data *SaveContactStruct, instance *instance_model.Instance) error
	GetPrivacy(instance *instance_model.Instance) (types.PrivacySettings, error)
	SetPrivacy(data *PrivacyStruct, instance *instance_model.Instance) (*types.PrivacySettings, error)
	BlockContact(data *BlockStruct, instance *instance_model.Instance) (*BlocklistResponse, error)
	UnlockContact(data *BlockStruct, instance *instance_model.Instance) (*BlocklistResponse, error)
	GetBlockList(instance *instance_model.Instance) (*BlocklistResponse, error)
	SetProfilePicture(data *SetProfilePictureStruct, instance *instance_model.Instance) (bool, error)
	SetProfileName(data *SetProfileNameStruct, instance *instance_model.Instance) (bool, error)
	SetProfileStatus(data *SetProfileStatusStruct, instance *instance_model.Instance) (bool, error)
	ResolveLid(data *ResolveLidStruct, instance *instance_model.Instance) (*ResolveLidResult, error)
}

// BlocklistResponse preserves the blocklist wire shape from before the
// hypermeow engine swap (Items with PN/LID + Active), which hypermeow's
// Blocklist type (bare JIDs) would otherwise change.
type BlocklistResponse struct {
	AddressingMode string          `json:"AddressingMode"`
	DHash          string          `json:"DHash"`
	Items          []BlocklistItem `json:"Items"`
}

type BlocklistItem struct {
	LID    types.JID `json:"LID,omitempty"`
	PN     types.JID `json:"PN,omitempty"`
	Active bool      `json:"Active"`
}

// fetchBlocklist reads the blocklist via raw IQ so pn_jid/active attrs
// survive (the Sep engine's typed parser drops both, which degraded
// BlocklistResponse items to LID-only with Active=true). Mirrors the
// newer engine's parse: LID = jid attr, PN = pn_jid attr, Active =
// active attr.
func fetchBlocklist(client *whatsmeow.Client) (*BlocklistResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resp, err := client.DangerousInternals().SendIQ(ctx, whatsmeow.DangerousInfoQuery{
		Namespace: "blocklist",
		Type:      whatsmeow.DangerousInfoQueryType("get"),
		To:        types.ServerJID,
		Timeout:   30 * time.Second,
	})
	if err != nil {
		return nil, err
	}
	list, ok := resp.GetOptionalChildByTag("list")
	if !ok {
		return nil, errors.New("blocklist response has no list")
	}
	out := &BlocklistResponse{Items: []BlocklistItem{}}
	ag := list.AttrGetter()
	out.DHash = ag.String("dhash")
	out.AddressingMode = ag.OptionalString("addressing_mode")
	for _, child := range list.GetChildren() {
		cag := child.AttrGetter()
		jid := cag.JID("jid")
		if !cag.OK() {
			continue
		}
		out.Items = append(out.Items, BlocklistItem{
			LID:    jid,
			PN:     cag.OptionalJIDOrEmpty("pn_jid"),
			Active: cag.OptionalBool("active"),
		})
	}
	return out, nil
}

type userService struct {
	clientPointer    *safemap.Map[*whatsmeow.Client]
	whatsmeowService whatsmeow_service.WhatsmeowService
	loggerWrapper    *logger_wrapper.LoggerManager

	// Concurrent misses for the same contact collapse into one WhatsApp query.
	// The process-wide answer cache lives in pkg/avatarcache so the event loop
	// can invalidate it when a picture changes.
	avatarFetch singleflight.Group
}

type ContactInfo struct {
	Jid          string `json:"Jid"`
	Found        bool   `json:"Found"`
	FirstName    string `json:"FirstName"`
	FullName     string `json:"FullName"`
	PushName     string `json:"PushName"`
	BusinessName string `json:"BusinessName"`
}

type UserInfo struct {
	VerifiedName *types.VerifiedName
	Status       string
	PictureID    string
	PictureURL   string
	Devices      []types.JID
	LID          *string // The local ID (if available)
}

type UserCollection struct {
	Users map[types.JID]UserInfo
}

type User struct {
	Query        string
	IsInWhatsapp bool
	JID          string
	RemoteJID    string
	LID          *string
	VerifiedName string
}

type CheckUserCollection struct {
	Users []User
}

type CheckUserStruct struct {
	Number    []string `json:"number" example:"5511999999999"`
	FormatJid *bool    `json:"formatJid,omitempty" example:"false"`
}

type GetAvatarStruct struct {
	Number  string `json:"number" example:"5511999999999"`
	Preview bool   `json:"preview" example:"false"`
}

// Profile-picture fetches are independent IQs and the limiter already bounds
// how many are spent per minute (default burst 20). Match that burst so a
// screenful of chat rows resolves in one wave rather than queueing behind a
// five-worker gate; requests beyond the burst settle as rate_limited without
// touching the network.
const avatarBatchWorkers = 20

// MaxAvatarBatch caps POST /user/avatars so one request cannot fan out an
// unbounded number of WhatsApp profile-picture queries.
const MaxAvatarBatch = 100

// Stable per-item error tags for AvatarResult. Empty error with empty URL
// is a definitive "no picture"; a tagged error means "not fetched" and
// must not be cached by clients as a missing picture.
const (
	avatarErrRateLimited = "rate_limited"
	avatarErrTimeout     = "timeout"
	avatarErrError       = "error"
	avatarErrInvalidJID  = "invalid_jid"
)

type GetAvatarsStruct struct {
	Number  []string `json:"number" example:"5511999999999"`
	Preview bool     `json:"preview" example:"true"`
}

// AvatarResult is one entry of a batch avatar response, aligned with the
// input order. JID echoes the input string as sent (post-middleware).
type AvatarResult struct {
	JID   string `json:"jid"`
	URL   string `json:"url,omitempty"`
	ID    string `json:"id,omitempty"`
	Type  string `json:"type,omitempty"`
	Error string `json:"error,omitempty"`
}

type BlockStruct struct {
	Number string `json:"number" example:"5511999999999"`
}

type SetProfilePictureStruct struct {
	Image string `json:"image" example:"data:image/jpeg;base64,/9j/4AAQSkZJRgABAQ..."`
}

type SetProfileNameStruct struct {
	Name string `json:"name" example:"Minha Loja"`
}

type SetProfileStatusStruct struct {
	Status string `json:"status" example:"Disponivel para atendimento"`
}

type ResolveLidStruct struct {
	Lid      string `json:"lid" example:"1234567890@lid"`
	GroupJid string `json:"groupJid,omitempty" example:"120363000000000000@g.us"`
}

type ResolveLidResult struct {
	Lid         string `json:"lid"`
	PhoneNumber string `json:"phoneNumber"`
	JID         string `json:"jid"`
}

type PrivacyStruct struct {
	GroupAdd     types.PrivacySetting `json:"groupAdd" example:"all"`
	LastSeen     types.PrivacySetting `json:"lastSeen" example:"contacts"`
	Status       types.PrivacySetting `json:"status" example:"contacts"`
	Profile      types.PrivacySetting `json:"profile" example:"all"`
	ReadReceipts types.PrivacySetting `json:"readReceipts" example:"all"`
	CallAdd      types.PrivacySetting `json:"callAdd" example:"all"`
	Online       types.PrivacySetting `json:"online" example:"all"`
}

func (u *userService) ensureClientConnected(instanceId string) (*whatsmeow.Client, error) {
	return whatsmeow_service.EnsureClientConnected(context.Background(), u.clientPointer, u.whatsmeowService, u.loggerWrapper, instanceId, nil)
}

func (u *userService) ensureClientConnectedCtx(ctx context.Context, instanceId string) (*whatsmeow.Client, error) {
	return whatsmeow_service.EnsureClientConnected(ctx, u.clientPointer, u.whatsmeowService, u.loggerWrapper, instanceId, nil)
}

func (u *userService) GetUser(ctx context.Context, data *CheckUserStruct, instance *instance_model.Instance) (*UserCollection, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	client, err := u.ensureClientConnectedCtx(ctx, instance.Id)
	if err != nil {
		return nil, err
	}

	var jids []types.JID
	for _, arg := range data.Number {
		jid, ok := utils.ParseJID(arg)
		if !ok {
			return nil, errors.New("invalid phone number")
		}
		jid = utils.CanonicalJID(jid).ToNonAD()
		// Usync is more reliable on PN JIDs; resolve @lid via store when possible.
		if jid.Server == types.HiddenUserServer && client.Store.LIDs != nil {
			if pn, lidErr := client.Store.LIDs.GetPNForLID(ctx, jid); lidErr == nil && !pn.IsEmpty() {
				u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Resolved LID %s to PN %s for usync", instance.Id, jid, pn)
				jid = utils.CanonicalJID(pn).ToNonAD()
			}
		}
		jids = append(jids, jid)
	}

	usyncCtx, cancel := context.WithTimeout(ctx, userInfoRequestTimeout)
	defer cancel()
	resp, err := client.GetUserInfo(usyncCtx, jids)
	if err != nil {
		return nil, err
	}

	uc := new(UserCollection)
	uc.Users = make(map[types.JID]UserInfo)

	enrichDeadline := time.Now().Add(pictureURLEnrichBudget)
	skipPictureEnrich := false

	for jid, whatsmeowInfo := range resp {
		// Consultar LID Store para obter LID associado ao JID
		var lidStr *string
		if client.Store.LIDs != nil {
			if lid, err := client.Store.LIDs.GetLIDForPN(ctx, jid); err == nil && !lid.IsEmpty() {
				lidString := fmt.Sprintf("%v", lid)
				lidStr = &lidString
			}
		}

		pictureURL := ""
		if !skipPictureEnrich && whatsmeowInfo.PictureID != "" {
			remaining := time.Until(enrichDeadline)
			if remaining <= 0 {
				skipPictureEnrich = true
				u.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] PictureURL enrich budget exhausted; skipping remaining users", instance.Id)
			} else {
				pic, picErr := u.fetchProfilePicture(ctx, client, jid, true, remaining)
				if picErr != nil {
					u.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Failed to enrich PictureURL for %s: %v", instance.Id, jid, picErr)
					if errors.Is(picErr, whatsmeow.ErrIQRateOverLimit) {
						skipPictureEnrich = true
						u.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Stopping PictureURL enrich after rate-overlimit", instance.Id)
					}
				} else if pic != nil {
					pictureURL = pic.URL
				}
			}
		}

		// Converter para nossa estrutura UserInfo que inclui LID
		info := UserInfo{
			VerifiedName: whatsmeowInfo.VerifiedName,
			Status:       whatsmeowInfo.Status,
			PictureID:    whatsmeowInfo.PictureID,
			PictureURL:   pictureURL,
			Devices:      whatsmeowInfo.Devices,
			LID:          lidStr,
		}
		uc.Users[jid] = info
	}

	return uc, nil
}

func (u *userService) CheckUser(ctx context.Context, data *CheckUserStruct, instance *instance_model.Instance) (*CheckUserCollection, error) {
	client, err := u.ensureClientConnectedCtx(ctx, instance.Id)
	if err != nil {
		return nil, err
	}

	// Set formatJid to false by default for CheckUser
	formatJid := false
	if data.FormatJid != nil {
		formatJid = *data.FormatJid
	}

	// First attempt with the requested formatJid setting
	uc, shouldRetry := u.performCheckUser(ctx, client, data.Number, formatJid, instance.Id)
	if !shouldRetry {
		return uc, nil
	}

	// If formatJid was true and we got false results, retry with formatJid=false
	if formatJid {
		u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Some users not found with formatJid=true, retrying with formatJid=false", instance.Id)
		ucRetry, _ := u.performCheckUser(ctx, client, data.Number, false, instance.Id)

		// Merge results: use retry results for users that weren't found in first attempt
		return u.mergeCheckUserResults(uc, ucRetry), nil
	}

	return uc, nil
}

// performCheckUser executes the actual user check with specified formatJid
func (u *userService) performCheckUser(ctx context.Context, client *whatsmeow.Client, numbers []string, formatJid bool, instanceId string) (*CheckUserCollection, bool) {
	// Use centralized function to prepare numbers for WhatsApp check
	phoneNumbers, err := utils.PrepareNumbersForWhatsAppCheck(numbers, &formatJid)
	if err != nil {
		u.loggerWrapper.GetLogger(instanceId).LogWarn("[%s] Failed to prepare numbers for WhatsApp check: %v", instanceId, err)
		return nil, false
	}

	resp, err := client.IsOnWhatsApp(ctx, phoneNumbers)
	if err != nil {
		u.loggerWrapper.GetLogger(instanceId).LogError("[%s] Failed to check users on WhatsApp: %v", instanceId, err)
		return nil, false
	}

	uc := new(CheckUserCollection)
	shouldRetry := false

	for _, item := range resp {
		// Consultar LID Store para obter LID associado ao JID
		var lidStr *string
		if client.Store.LIDs != nil {
			if lid, err := client.Store.LIDs.GetLIDForPN(ctx, item.JID); err == nil && !lid.IsEmpty() {
				lidString := fmt.Sprintf("%v", lid)
				lidStr = &lidString
			}
		}

		// Determine the RemoteJID to use for messaging
		remoteJID := item.Query // Default to original query
		if item.IsIn {
			// When user exists on WhatsApp, use the JID returned by WhatsApp
			remoteJID = fmt.Sprintf("%v", item.JID)
		} else if formatJid {
			// If user not found and we used formatJid=true, we should retry with formatJid=false
			shouldRetry = true
		}

		if item.VerifiedName != nil {
			var msg = User{
				Query:        item.Query,
				IsInWhatsapp: item.IsIn,
				JID:          fmt.Sprintf("%v", item.JID),
				RemoteJID:    remoteJID,
				LID:          lidStr,
				VerifiedName: item.VerifiedName.Details.GetVerifiedName(),
			}
			uc.Users = append(uc.Users, msg)
		} else {
			var msg = User{
				Query:        item.Query,
				IsInWhatsapp: item.IsIn,
				JID:          fmt.Sprintf("%v", item.JID),
				RemoteJID:    remoteJID,
				LID:          lidStr,
				VerifiedName: "",
			}
			uc.Users = append(uc.Users, msg)
		}
	}

	return uc, shouldRetry
}

// mergeCheckUserResults merges results from two CheckUser attempts
// Priority: if a user is found in retry (formatJid=false), use that result
func (u *userService) mergeCheckUserResults(original, retry *CheckUserCollection) *CheckUserCollection {
	if retry == nil {
		return original
	}

	// Create a map of retry results by original query for quick lookup
	retryMap := make(map[string]User)
	for _, user := range retry.Users {
		retryMap[user.Query] = user
	}

	// Merge results
	merged := &CheckUserCollection{}
	for _, originalUser := range original.Users {
		if retryUser, exists := retryMap[originalUser.Query]; exists && retryUser.IsInWhatsapp && !originalUser.IsInWhatsapp {
			// Use retry result if it found the user and original didn't
			merged.Users = append(merged.Users, retryUser)
		} else {
			// Use original result
			merged.Users = append(merged.Users, originalUser)
		}
	}

	return merged
}

// fetchProfilePicture requests a profile picture URL for jid.
// Never pass ExistingID here: when the picture is unchanged whatsmeow returns
// nil with no error and no URL.
func (u *userService) fetchProfilePicture(parent context.Context, client *whatsmeow.Client, jid types.JID, preview bool, timeout time.Duration) (*types.ProfilePictureInfo, error) {
	jid = utils.CanonicalJID(jid).ToNonAD()
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	pic, err := client.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{
		Preview: preview,
	})
	if err != nil {
		return nil, fmt.Errorf("get profile picture for %s: %w", jid, err)
	}
	return pic, nil
}

// ResolveLid resolves the phone number mapped to a LID (Linked Identity, "xxxx@lid").
// This only reads whatsmeow's local LID store: the WhatsApp protocol has no
// server query for LID->PN (only the inverse, PN->LID, is supported). The
// mapping is only known locally after it has been received passively (e.g.
// a message from that LID, or a group with LID-based participants). As a
// best-effort fallback, when a groupJid is provided and the mapping is
// missing, a fresh GetGroupInfo on that group can populate it, since group
// participant lists include the phone number for LID participants.
func (u *userService) ResolveLid(data *ResolveLidStruct, instance *instance_model.Instance) (*ResolveLidResult, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	lidJID, ok := utils.ParseJID(data.Lid)
	if !ok || lidJID.Server != types.HiddenUserServer {
		return nil, errors.New("invalid lid")
	}

	if client.Store.LIDs == nil {
		return nil, errors.New("lid store unavailable")
	}

	ctx := context.Background()

	pn, err := client.Store.LIDs.GetPNForLID(ctx, lidJID)
	if err != nil {
		return nil, err
	}

	if pn.IsEmpty() && data.GroupJid != "" {
		groupJID, ok := utils.ParseJID(data.GroupJid)
		if !ok || groupJID.Server != types.GroupServer {
			return nil, errors.New("invalid groupJid")
		}

		u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] No cached phone number for lid %s, refreshing group %s as fallback", instance.Id, lidJID, groupJID)

		if _, groupErr := client.GetGroupInfo(ctx, groupJID); groupErr != nil {
			u.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Failed to refresh group %s for lid fallback: %v", instance.Id, groupJID, groupErr)
		} else if pn, err = client.Store.LIDs.GetPNForLID(ctx, lidJID); err != nil {
			return nil, err
		}
	}

	if pn.IsEmpty() {
		return nil, errors.New("no phone number mapping found for this lid")
	}

	return &ResolveLidResult{
		Lid:         lidJID.String(),
		PhoneNumber: pn.User,
		JID:         pn.String(),
	}, nil
}

// connectedAvatarClient returns the connected client or the same errors
// the single-avatar endpoint has always produced.
func (u *userService) connectedAvatarClient(ctx context.Context, instanceID string) (*whatsmeow.Client, error) {
	client, err := u.ensureClientConnectedCtx(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	if !client.IsConnected() {
		return nil, errors.New("client is not connected to WhatsApp")
	}
	if !client.IsLoggedIn() {
		return nil, errors.New("client is not logged in to WhatsApp")
	}
	return client, nil
}

// resolveAvatarJID parses, canonicalizes and (for @lid) PN-resolves one raw
// input. The profile-picture IQ is a raw node (Target=jid): a "+" prefix
// from CreateJID is not accepted there, hence CanonicalJID (same class of
// bug as typing/receipts).
func (u *userService) resolveAvatarJID(ctx context.Context, client *whatsmeow.Client, instanceID, raw string) (types.JID, bool) {
	jid, ok := utils.ParseJID(raw)
	if !ok {
		return types.JID{}, false
	}
	jid = utils.CanonicalJID(jid).ToNonAD()
	if jid.Server == types.HiddenUserServer && client.Store.LIDs != nil {
		if pn, lidErr := client.Store.LIDs.GetPNForLID(ctx, jid); lidErr == nil && !pn.IsEmpty() {
			u.loggerWrapper.GetLogger(instanceID).LogInfo("[%s] Resolved LID %s to PN %s for avatar", instanceID, jid, pn)
			jid = utils.CanonicalJID(pn).ToNonAD()
		}
	}
	return jid, true
}

// avatarJIDHasNoPicture reports JIDs whose profile-picture IQ is known to hang
// or time out (status@broadcast, newsletters) or that can never be a real chat
// contact (0@s.whatsapp.net). They settle immediately as no picture, matching
// the batch endpoint's behavior.
func avatarJIDHasNoPicture(jid types.JID) bool {
	switch jid.Server {
	case types.BroadcastServer, types.NewsletterServer:
		return true
	case types.DefaultUserServer:
		return jid.User == "0"
	default:
		return false
	}
}

// fetchAvatar resolves one canonical JID through cache, limiter and
// singleflight. code is "" when the answer is definitive (pic set, or pic
// nil meaning no picture); otherwise code is a stable batch error tag and
// cause carries the underlying error for the single endpoint's mapping.
func (u *userService) fetchAvatar(ctx context.Context, client *whatsmeow.Client, instance *instance_model.Instance, jid types.JID, preview bool) (pic *types.ProfilePictureInfo, code string, cause error) {
	if avatarJIDHasNoPicture(jid) {
		avatarcache.SetMiss(instance.Id, jid, preview)
		return nil, "", nil
	}
	if cached, hit, missing := avatarcache.Get(instance.Id, jid, preview); hit {
		if missing {
			// No picture is a normal outcome, not an error: the API
			// returns data:null and clients render their fallback glyph.
			return nil, "", nil
		}
		u.loggerWrapper.GetLogger(instance.Id).LogDebug("[%s] avatar cache hit for %s", instance.Id, jid.String())
		return cached, "", nil
	}
	if !avatarcache.Allow(instance.Id, time.Now()) {
		return nil, avatarErrRateLimited, ErrAvatarRateLimited
	}

	// Singleflight has no eviction; this key is only held for the duration of
	// one WhatsApp query.
	cacheKey := fmt.Sprintf("%s|%s|%t", instance.Id, jid.String(), preview)
	value, err, _ := u.avatarFetch.Do(cacheKey, func() (any, error) {
		u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Requesting avatar for JID: %s, Preview: %v", instance.Id, jid, preview)
		fetched, err := u.fetchProfilePicture(ctx, client, jid, preview, avatarRequestTimeout)
		if err != nil {
			// Not-set and hidden pictures are stable outcomes, not
			// transient failures: cache the miss like a nil picture.
			if errors.Is(err, whatsmeow.ErrProfilePictureNotSet) || errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized) {
				avatarcache.SetMiss(instance.Id, jid, preview)
				return nil, nil
			}
			// Do not cache a transient failure as "no picture".
			return nil, err
		}
		if fetched == nil {
			avatarcache.SetMiss(instance.Id, jid, preview)
			return nil, nil
		}
		avatarcache.Set(instance.Id, jid, preview, fetched)
		return fetched, nil
	})
	if err != nil {
		u.loggerWrapper.GetLogger(instance.Id).LogError("[%s] GetProfilePictureInfo failed: %v", instance.Id, err)
		switch {
		case errors.Is(err, whatsmeow.ErrIQRateOverLimit):
			return nil, avatarErrRateLimited, err
		case errors.Is(err, whatsmeow.ErrIQTimedOut), errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			return nil, avatarErrTimeout, err
		default:
			return nil, avatarErrError, err
		}
	}
	fetched, ok := value.(*types.ProfilePictureInfo)
	if !ok || fetched == nil {
		return nil, "", nil
	}
	u.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Got avatar %s", instance.Id, fetched.URL)
	return fetched, "", nil
}

func (u *userService) GetAvatar(ctx context.Context, data *GetAvatarStruct, instance *instance_model.Instance) (*types.ProfilePictureInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	client, err := u.connectedAvatarClient(ctx, instance.Id)
	if err != nil {
		return nil, err
	}
	jid, ok := u.resolveAvatarJID(ctx, client, instance.Id, data.Number)
	if !ok {
		return nil, errors.New("invalid phone number")
	}
	pic, _, cause := u.fetchAvatar(ctx, client, instance, jid, data.Preview)
	if cause != nil {
		return nil, cause
	}
	return pic, nil
}

// GetAvatars resolves many avatars in one request: cache hits answer
// without spending limiter tokens, duplicates (including PN/LID forms of
// the same chat) collapse into one fetch, and the limiter is charged once
// per unique uncached JID. Newsletters/broadcasts settle immediately as
// "no picture" — the profile-picture IQ times out on them. When every
// fetched entry was rate-limited the call returns ErrAvatarRateLimited so
// the handler keeps the single endpoint's 429 + code contract; otherwise
// per-item errors ride in AvatarResult.Error.
func (u *userService) GetAvatars(ctx context.Context, data *GetAvatarsStruct, instance *instance_model.Instance) ([]AvatarResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if data == nil || len(data.Number) == 0 {
		return []AvatarResult{}, nil
	}
	client, err := u.connectedAvatarClient(ctx, instance.Id)
	if err != nil {
		return nil, err
	}
	batchCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	results := make([]AvatarResult, len(data.Number))
	groups := map[string][]int{}
	order := []types.JID{}
	for i, raw := range data.Number {
		results[i].JID = raw
		jid, ok := u.resolveAvatarJID(batchCtx, client, instance.Id, raw)
		if !ok {
			results[i].Error = avatarErrInvalidJID
			continue
		}
		if jid.Server == types.NewsletterServer || jid.Server == types.BroadcastServer {
			continue
		}
		key := jid.String()
		if _, seen := groups[key]; !seen {
			order = append(order, jid)
		}
		groups[key] = append(groups[key], i)
	}

	sem := make(chan struct{}, avatarBatchWorkers)
	var wg sync.WaitGroup
	for _, jid := range order {
		idxs := groups[jid.String()]
		wg.Add(1)
		safego.Go("avatar-batch", func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			pic, code, _ := u.fetchAvatar(batchCtx, client, instance, jid, data.Preview)
			for _, idx := range idxs {
				if pic != nil {
					results[idx].URL = pic.URL
					results[idx].ID = pic.ID
					results[idx].Type = pic.Type
				}
				results[idx].Error = code
			}
		})
	}
	wg.Wait()

	if len(order) > 0 {
		allLimited := true
		for _, r := range results {
			if r.Error != avatarErrRateLimited {
				allLimited = false
				break
			}
		}
		if allLimited {
			return nil, ErrAvatarRateLimited
		}
	}
	return results, nil
}

func (u *userService) GetContacts(instance *instance_model.Instance) ([]ContactInfo, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	contacts, err := client.Store.Contacts.GetAllContacts(context.Background())
	if err != nil {
		return nil, err
	}

	var contactsArray []ContactInfo

	for jid, contact := range contacts {
		contactsArray = append(contactsArray, ContactInfo{
			Jid:          jid.String(),
			Found:        contact.Found,
			FirstName:    contact.FirstName,
			FullName:     contact.FullName,
			PushName:     contact.PushName,
			BusinessName: contact.BusinessName,
		})
	}

	return contactsArray, nil

}

func (u *userService) GetPrivacy(instance *instance_model.Instance) (types.PrivacySettings, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return types.PrivacySettings{}, err
	}

	privacy := client.GetPrivacySettings(context.Background())

	return privacy, nil
}

func (u *userService) SetPrivacy(data *PrivacyStruct, instance *instance_model.Instance) (*types.PrivacySettings, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	privacySettings := []struct {
		name  types.PrivacySettingType
		value types.PrivacySetting
	}{
		{types.PrivacySettingTypeGroupAdd, data.GroupAdd},
		{types.PrivacySettingTypeLastSeen, data.LastSeen},
		{types.PrivacySettingTypeStatus, data.Status},
		{types.PrivacySettingTypeProfile, data.Profile},
		{types.PrivacySettingTypeReadReceipts, data.ReadReceipts},
		{types.PrivacySettingTypeCallAdd, data.CallAdd},
		{types.PrivacySettingTypeOnline, data.Online},
	}

	for _, setting := range privacySettings {
		_, err := client.SetPrivacySetting(context.Background(), setting.name, setting.value)
		if err != nil {
			return nil, err
		}
	}

	privacy := client.GetPrivacySettings(context.Background())

	return &privacy, nil
}

// blockTarget resolves the blocklist target to its (LID, PN) pair. The
// JID middleware leaves a "+" on the user part; LID-addressed contacts
// must be blocked by LID with pn_jid attached (see updateBlocklist);
// sending jid="+<pn>@s.whatsapp.net" made the server never answer
// (IQ timeout, reproduced live).
func (u *userService) blockTarget(client *whatsmeow.Client, number string) (lid, pn types.JID, err error) {
	jid, ok := utils.ParseJID(number)
	if !ok {
		return types.EmptyJID, types.EmptyJID, errors.New("invalid phone number")
	}
	jid.User = strings.TrimPrefix(jid.User, "+")
	jid = jid.ToNonAD()
	if jid.Server == types.HiddenUserServer {
		lid = jid
		if client != nil && client.Store != nil && client.Store.LIDs != nil {
			if p, err := client.Store.LIDs.GetPNForLID(context.Background(), jid); err == nil && !p.IsEmpty() {
				pn = p.ToNonAD()
			}
		}
		return lid, pn, nil
	}
	pn = jid
	if client != nil {
		// Store lookups first (both "+" spellings occur in stored
		// mappings), then a bounded usync resolve. The timeout must be
		// generous: a cold usync for this contact took longer than 10s
		// once (observed live).
		if client.Store != nil && client.Store.LIDs != nil {
			for _, user := range []string{jid.User, "+" + jid.User} {
				probe := jid
				probe.User = user
				if l, err := client.Store.LIDs.GetLIDForPN(context.Background(), probe); err == nil && !l.IsEmpty() {
					return l.ToNonAD(), pn, nil
				}
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if l, err := client.ResolveLID(ctx, jid); err == nil && !l.IsEmpty() {
			return l.ToNonAD(), pn, nil
		}
	}
	return pn, pn, nil
}

// updateBlocklist performs the block/unblock IQ. Hypermeow's typed
// UpdateBlocklist (Sep revision) sends only jid=<lid>, which the server
// rejects 400 for blocks in LID mode; newer engines attach pn_jid for
// blocks. Send the raw IQ with both attrs, then read the list back with
// the typed getter.
func (u *userService) updateBlocklist(client *whatsmeow.Client, lid, pn types.JID, action events.BlocklistChangeAction) (*BlocklistResponse, error) {
	attrs := waBinary.Attrs{"jid": lid, "action": string(action)}
	if action == events.BlocklistChangeActionBlock && !pn.IsEmpty() {
		attrs["pn_jid"] = pn
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := client.DangerousInternals().SendIQ(ctx, whatsmeow.DangerousInfoQuery{
		Namespace: "blocklist",
		Type:      whatsmeow.DangerousInfoQueryType("set"),
		To:        types.ServerJID,
		Content:   []waBinary.Node{{Tag: "item", Attrs: attrs}},
		Timeout:   30 * time.Second,
	})
	if err != nil {
		return nil, err
	}
	return fetchBlocklist(client)
}

func (u *userService) BlockContact(data *BlockStruct, instance *instance_model.Instance) (*BlocklistResponse, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	lid, pn, err := u.blockTarget(client, data.Number)
	if err != nil {
		return nil, err
	}

	return u.updateBlocklist(client, lid, pn, events.BlocklistChangeActionBlock)
}

func (u *userService) UnlockContact(data *BlockStruct, instance *instance_model.Instance) (*BlocklistResponse, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	lid, pn, err := u.blockTarget(client, data.Number)
	if err != nil {
		return nil, err
	}

	return u.updateBlocklist(client, lid, pn, events.BlocklistChangeActionUnblock)
}

func (u *userService) GetBlockList(instance *instance_model.Instance) (*BlocklistResponse, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	return fetchBlocklist(client)
}

// maxProfilePictureBytes caps a profile picture download. The bytes are held in
// memory, and the URL comes from the caller.
const maxProfilePictureBytes = 16 << 20

func fetchProfilePicture(url string) ([]byte, error) {
	resp, err := profilePictureHTTPClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch image from URL: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch image from URL: status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxProfilePictureBytes+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read image data: %v", err)
	}
	if len(data) > maxProfilePictureBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxProfilePictureBytes)
	}
	return data, nil
}

func (u *userService) SetProfilePicture(data *SetProfilePictureStruct, instance *instance_model.Instance) (bool, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return false, err
	}

	filedata, err := fetchProfilePicture(data.Image)
	if err != nil {
		return false, err
	}

	_, err = client.SetGroupPhoto(context.Background(), types.EmptyJID, filedata)
	if err != nil {
		return false, err
	}

	return true, nil
}

func (u *userService) SetProfileName(data *SetProfileNameStruct, instance *instance_model.Instance) (bool, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return false, err
	}

	// Changing the account's own profile name is an account-level IQ
	// (xmlns urn:xmpp:whatsapp:account), NOT a group rename. The previous
	// implementation called SetGroupName with types.EmptyJID, so the IQ was
	// addressed to a non-existent group and the handler hung waiting for a
	// reply that never came (issue #176).
	//
	// whatsmeow has no public SetProfileName, so send the same IQ the official
	// clients use. It is bound by a timeout so a missing reply can never block
	// the HTTP request indefinitely.
	ctx, cancel := context.WithTimeout(context.Background(), profileNameTimeout)
	defer cancel()

	node := waBinary.Node{
		Tag: "iq",
		Attrs: waBinary.Attrs{
			"id":    client.GenerateMessageID(),
			"type":  "set",
			"to":    types.ServerJID.String(),
			"xmlns": "urn:xmpp:whatsapp:account",
		},
		Content: []waBinary.Node{{
			Tag: "profile",
			Content: []waBinary.Node{{
				Tag:     "name",
				Content: []byte(data.Name),
			}},
		}},
	}

	if err := client.DangerousInternals().SendNode(ctx, node); err != nil {
		return false, err
	}

	return true, nil
}

func (u *userService) SetProfileStatus(data *SetProfileStatusStruct, instance *instance_model.Instance) (bool, error) {
	client, err := u.ensureClientConnected(instance.Id)
	if err != nil {
		return false, err
	}

	// whatsmeow now takes a structured SetStatusInput (optional text, emoji and
	// duration) instead of a bare string.
	err = client.SetStatusMessage(context.Background(), types.SetStatusInput{Text: &data.Status})
	if err != nil {
		return false, err
	}

	return true, nil
}

func NewUserService(
	clientPointer *safemap.Map[*whatsmeow.Client],
	whatsmeowService whatsmeow_service.WhatsmeowService,
	loggerWrapper *logger_wrapper.LoggerManager,
) UserService {
	return &userService{
		clientPointer:    clientPointer,
		whatsmeowService: whatsmeowService,
		loggerWrapper:    loggerWrapper,
	}
}

// FetchProfilePicture downloads a profile picture from a URL through the same
// guarded client and size limit the WhatsApp Web path uses. The Cloud path
// (pkg/user/router) reuses it.
func FetchProfilePicture(url string) ([]byte, error) { return fetchProfilePicture(url) }
