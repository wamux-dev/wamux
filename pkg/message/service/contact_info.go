package message_service

import (
	"errors"
	"strings"

	"github.com/polymorfa/hypermeow/types"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	"github.com/wamux-dev/wamux/pkg/utils"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

// ContactInfoResult is the identity shown by the manager's contact sidebar for
// a message author or quoted-reply sender.
type ContactInfoResult struct {
	Jid     string `json:"jid"`
	ChatJid string `json:"chat_jid"`
	Name    string `json:"name"`
	Phone   string `json:"phone,omitempty"`
	Number  string `json:"number"`
}

// ContactInfo resolves a sender JID to a display name, phone/number and the
// canonical direct-chat JID used by the "open conversation" action.
func (m *messageService) ContactInfo(instance *instance_model.Instance, jid string) (*ContactInfoResult, error) {
	if instance == nil || strings.TrimSpace(jid) == "" {
		return nil, errors.New("invalid jid")
	}
	parsed, ok := utils.ParseJID(strings.TrimSpace(jid))
	if !ok {
		return nil, errors.New("invalid jid")
	}
	parsed = utils.CanonicalJID(parsed).ToNonAD()
	source := parsed.String()

	var identity whatsmeow_service.ChatIdentity
	if m.whatsmeowService != nil {
		if ids := m.whatsmeowService.ResolveSenders(instance.Id, "", []string{source}); ids != nil {
			identity = ids[source]
		}
	}
	phone := identity.Phone
	if phone == "" && parsed.Server == types.DefaultUserServer {
		phone = parsed.User
	}
	name := identity.Name
	if m.clientPointer != nil {
		if client, ok := m.clientPointer.Lookup(instance.Id); ok && client != nil && client.Store != nil && client.Store.ID != nil {
			own := client.Store.ID.ToNonAD()
			if own.String() == source || (phone != "" && own.User == phone) {
				if phone == "" {
					phone = own.User
				}
				if name == "" {
					name = client.Store.PushName
				}
			}
		}
	}
	number := phone
	if number == "" {
		number = parsed.User
	}
	if name == "" {
		name = number
	}
	chatJid := parsed.String()
	if phone != "" && (parsed.Server == types.DefaultUserServer || parsed.Server == types.HiddenUserServer) {
		chatJid = types.NewJID(phone, types.DefaultUserServer).String()
	}
	return &ContactInfoResult{
		Jid:     source,
		ChatJid: chatJid,
		Name:    name,
		Phone:   phone,
		Number:  number,
	}, nil
}
