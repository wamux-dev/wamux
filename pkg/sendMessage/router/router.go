// Package router selects the transport for the existing sendMessage API.
// Baileys keeps its implementation; Cloud gets neutral DTOs. This keeps the
// public route/response shape stable without scattering integration checks
// through every send implementation.
package router

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/polymorfa/hypermeow/types"
	"github.com/wamux-dev/wamux/pkg/channel"
	cloud_service "github.com/wamux-dev/wamux/pkg/cloud"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	send_service "github.com/wamux-dev/wamux/pkg/sendMessage/service"
)

// Router implements send_service.SendService.
type Router struct {
	baileys send_service.SendService
	cloud   *cloud_service.Service
}

func New(baileys send_service.SendService, cloud *cloud_service.Service) *Router {
	return &Router{baileys: baileys, cloud: cloud}
}

var _ send_service.SendService = (*Router)(nil)

func isCloud(inst *instance_model.Instance) bool {
	return inst != nil && channel.Normalize(inst.Integration) == channel.KindCloud
}

func unsupported(op string) error {
	return &channel.UnsupportedError{Channel: channel.KindCloud, Op: op}
}

// TranscribeAudio is channel-agnostic (it transcribes supplied audio, it
// does not send), so both channels delegate to the baileys implementation.
func (r *Router) TranscribeAudio(data *send_service.TranscribeStruct) (string, error) {
	return r.baileys.TranscribeAudio(data)
}

func (r *Router) SendText(data *send_service.TextStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendText(data, inst)
	}
	res, err := r.cloud.SendText(context.Background(), inst, channel.TextMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Body: data.Text, PreviewURL: true, ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

func (r *Router) SendLink(data *send_service.LinkStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendLink(data, inst)
	}
	body := data.Text
	if strings.TrimSpace(body) == "" {
		body = data.Url
	}
	res, err := r.cloud.SendText(context.Background(), inst, channel.TextMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Body: body, PreviewURL: true, ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

func (r *Router) SendMediaUrl(data *send_service.MediaStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendMediaUrl(data, inst)
	}
	res, err := r.cloud.SendMedia(context.Background(), inst, channel.MediaMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Kind: data.Type, URL: data.Url, Filename: data.Filename, Caption: data.Caption,
		ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

func (r *Router) SendMediaStream(data *send_service.MediaStruct, file *os.File, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendMediaStream(data, file, inst)
	}
	if file == nil {
		return nil, &cloud_service.APIError{Status: 400, Code: "invalid_request", Message: "media file is required"}
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	// Stream the spool file to Meta's upload endpoint; the Cloud caps
	// (global + per-kind) are enforced against the declared size inside.
	res, err := r.cloud.SendMediaReader(context.Background(), inst, channel.MediaMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Kind: data.Type, Filename: data.Filename, Caption: data.Caption,
		ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	}, file, info.Size())
	return toMessageSend(res, err), err
}

// SendMediaBase64 delegates the streamed decode to the Baileys service;
// the Cloud channel needs bytes for its upload, bounded by Meta's cap.
func (r *Router) SendMediaBase64(data *send_service.MediaStruct, encoded string, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendMediaBase64(data, encoded, inst)
	}
	var buf bytes.Buffer
	written, err := io.Copy(&buf, io.LimitReader(
		base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded)), (100<<20)+1))
	if err != nil {
		return nil, send_service.ErrInvalidBase64
	}
	if written > 100<<20 {
		return nil, &cloud_service.APIError{Status: http.StatusRequestEntityTooLarge, Code: "media_too_large", Message: "media exceeds the Cloud API limit"}
	}
	return r.SendMediaFile(data, buf.Bytes(), inst)
}

func (r *Router) SendMediaFile(data *send_service.MediaStruct, fileData []byte, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendMediaFile(data, fileData, inst)
	}
	res, err := r.cloud.SendMedia(context.Background(), inst, channel.MediaMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Kind: data.Type, Data: fileData, Filename: data.Filename, Caption: data.Caption,
		ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

func (r *Router) SendAlbum(data *send_service.AlbumStruct, inst *instance_model.Instance) (*send_service.AlbumSendResult, error) {
	if !isCloud(inst) {
		return r.baileys.SendAlbum(data, inst)
	}
	return nil, unsupported("send/album")
}

func (r *Router) SendPoll(data *send_service.PollStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendPoll(data, inst)
	}
	return nil, unsupported("send/poll")
}

func (r *Router) SendPollVote(data *send_service.PollVoteStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendPollVote(data, inst)
	}
	return nil, unsupported("send/poll/vote")
}

func (r *Router) SendSticker(data *send_service.StickerStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendSticker(data, inst)
	}
	// Meta stickers are a bare WebP media id/link; there is no audio clip
	// to embed, so a sound sticker is WhatsApp Web only.
	if data.Audio != "" {
		return nil, unsupported("send/sticker with audio")
	}
	res, err := r.cloud.SendMedia(context.Background(), inst, channel.MediaMessage{
		To: data.Number, Kind: "sticker", URL: data.Sticker, ReplyTo: data.Quoted.MessageID,
		OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

func (r *Router) SendLocation(data *send_service.LocationStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendLocation(data, inst)
	}
	res, err := r.cloud.SendLocation(context.Background(), inst, channel.LocationMessage{
		To: data.Number, Recipient: data.Recipient, Name: data.Name,
		Latitude: data.Latitude, Longitude: data.Longitude,
		Address: data.Address, ReplyTo: data.Quoted.MessageID,
	})
	return toMessageSend(res, err), err
}

func (r *Router) SendContact(data *send_service.ContactStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendContact(data, inst)
	}
	list := send_service.ContactList(data)
	contacts := make([]channel.Contact, 0, len(list))
	for _, c := range list {
		contacts = append(contacts, channel.Contact{
			Name: c.FullName, Phones: []string{c.Phone},
		})
	}
	res, err := r.cloud.SendContact(context.Background(), inst, channel.ContactMessage{
		To: data.Number, Recipient: data.Recipient, ReplyTo: data.Quoted.MessageID,
		Contacts: contacts,
	})
	return toMessageSend(res, err), err
}

func (r *Router) SendButton(data *send_service.ButtonStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendButton(data, inst)
	}
	buttons := make([]channel.InteractiveButton, 0, len(data.Buttons))
	for _, b := range data.Buttons {
		buttons = append(buttons, channel.InteractiveButton{
			Type: b.Type, Text: b.DisplayText, ID: b.Id, URL: b.URL,
			Phone: b.PhoneNumber, CopyCode: b.CopyCode,
		})
	}
	res, err := r.cloud.SendInteractive(context.Background(), inst, channel.InteractiveMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Header: data.Title, Body: data.Description, Footer: data.Footer,
		Buttons: buttons, ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

func (r *Router) SendList(data *send_service.ListStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendList(data, inst)
	}
	sections := make([]channel.InteractiveSection, 0, len(data.Sections))
	for _, sec := range data.Sections {
		rows := make([]channel.InteractiveListRow, 0, len(sec.Rows))
		for _, row := range sec.Rows {
			rows = append(rows, channel.InteractiveListRow{Title: row.Title, Description: row.Description, ID: row.RowId})
		}
		sections = append(sections, channel.InteractiveSection{Title: sec.Title, Rows: rows})
	}
	res, err := r.cloud.SendInteractive(context.Background(), inst, channel.InteractiveMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Header: data.Title, Body: data.Description, Footer: data.FooterText,
		ButtonText: data.ButtonText, Sections: sections, ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

func (r *Router) SendCarousel(data *send_service.CarouselStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendCarousel(data, inst)
	}
	msg, err := cloudCarousel(data)
	if err != nil {
		return nil, err
	}
	res, err := r.cloud.SendCarousel(context.Background(), inst, msg)
	return toMessageSend(res, err), err
}

// cloudCarousel maps the WhatsApp Web carousel body onto Cloud's. Cloud cards
// have no title, subtitle or footer, and only URL and reply buttons; those
// are refused rather than dropped, so a message never goes out with less than
// was asked for.
func cloudCarousel(data *send_service.CarouselStruct) (channel.CarouselMessage, error) {
	if data.Footer != "" {
		return channel.CarouselMessage{}, unsupported("send/carousel footer")
	}
	msg := channel.CarouselMessage{
		To: data.Number, Body: data.Body, ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	}
	for _, card := range data.Cards {
		if card.Footer != "" || card.Header.Title != "" || card.Header.Subtitle != "" {
			return channel.CarouselMessage{}, unsupported("send/carousel card title, subtitle or footer")
		}
		out := channel.CarouselCard{ImageURL: card.Header.ImageUrl, VideoURL: card.Header.VideoUrl, Body: card.Body.Text}
		for _, b := range card.Buttons {
			switch strings.ToUpper(strings.TrimSpace(b.Type)) {
			case "URL":
				out.URLButton = &channel.InteractiveButton{Type: "url", Text: b.DisplayText, URL: b.Id}
			case "", "REPLY":
				out.QuickReplies = append(out.QuickReplies, channel.InteractiveButton{Type: "reply", Text: b.DisplayText, ID: b.Id})
			default:
				return channel.CarouselMessage{}, unsupported("send/carousel " + strings.ToLower(b.Type) + " button")
			}
		}
		msg.Cards = append(msg.Cards, out)
	}
	return msg, nil
}

// SendLocationRequest is a Cloud-only request for the recipient's location.
func (r *Router) SendLocationRequest(data *send_service.LocationRequestStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return nil, unsupported("send/location-request")
	}
	res, err := r.cloud.SendLocationRequest(context.Background(), inst, channel.LocationRequestMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Body: data.Body, ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

// SendCallButton is a Cloud-only button that calls the business.
func (r *Router) SendCallButton(data *send_service.CallButtonStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return nil, unsupported("send/call-button")
	}
	res, err := r.cloud.SendCallButton(context.Background(), inst, channel.CallButtonMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Body: data.Body, DisplayText: data.DisplayText, TTLMinutes: data.TTLMinutes, Payload: data.Payload,
		ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

// SendAddress is a Cloud-only address request (India only).
func (r *Router) SendAddress(data *send_service.AddressMessageStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return nil, unsupported("send/address")
	}
	res, err := r.cloud.SendAddress(context.Background(), inst, channel.AddressMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Body: data.Body, Country: data.Country, Values: data.Values,
		SavedAddresses: data.SavedAddresses, ValidationErrors: data.ValidationErrors,
		ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

func (r *Router) SendEvent(data *send_service.EventStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendEvent(data, inst)
	}
	return nil, unsupported("send/event")
}

func (r *Router) SendProduct(data *send_service.ProductStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendProduct(data, inst)
	}
	res, err := r.cloud.SendProduct(context.Background(), inst, channel.ProductMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		CatalogID: data.CatalogId, ProductRetailerID: firstNonEmpty(data.ProductRetailerId, data.RetailerId, data.ProductId),
		Body: data.Body, Footer: data.Footer, ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

// SendProductList is a Cloud-only multi-product message.
func (r *Router) SendProductList(data *send_service.ProductListStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return nil, unsupported("send/product-list")
	}
	sections := make([]channel.ProductSection, 0, len(data.Sections))
	for _, sec := range data.Sections {
		sections = append(sections, channel.ProductSection{Title: sec.Title, Products: sec.ProductRetailerIds})
	}
	res, err := r.cloud.SendProductList(context.Background(), inst, channel.ProductListMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		CatalogID: data.CatalogId, Header: data.Header, Body: data.Body, Footer: data.Footer,
		Sections: sections, ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

// SendCatalog is a Cloud-only catalog message.
func (r *Router) SendCatalog(data *send_service.CatalogStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return nil, unsupported("send/catalog")
	}
	res, err := r.cloud.SendCatalog(context.Background(), inst, channel.CatalogMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Body: data.Body, Footer: data.Footer, ThumbnailProductRetailerID: data.ThumbnailProductRetailerId,
		ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

// SendContactRequest is a Cloud-only contact request message.
func (r *Router) SendContactRequest(data *send_service.ContactRequestStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return nil, unsupported("send/contact-request")
	}
	res, err := r.cloud.SendContactRequest(context.Background(), inst, channel.ContactRequestMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Body: data.Body, ReplyTo: data.Quoted.MessageID, OperationID: data.Id,
	})
	return toMessageSend(res, err), err
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func (r *Router) SendStatusText(data *send_service.StatusTextStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendStatusText(data, inst)
	}
	return nil, unsupported("send/status/text")
}

func (r *Router) SendStatusMediaUrl(data *send_service.StatusMediaStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendStatusMediaUrl(data, inst)
	}
	return nil, unsupported("send/status/media")
}

func (r *Router) SendStatusMediaFile(data *send_service.StatusMediaStruct, fileData []byte, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendStatusMediaFile(data, fileData, inst)
	}
	return nil, unsupported("send/status/media")
}

func (r *Router) SendStatusMediaStream(data *send_service.StatusMediaStruct, file *os.File, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		return r.baileys.SendStatusMediaStream(data, file, inst)
	}
	return nil, unsupported("send/status/media")
}

func (r *Router) SendTemplate(data *send_service.TemplateStruct, inst *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	if !isCloud(inst) {
		if r.baileys != nil {
			return r.baileys.SendTemplate(data, inst)
		}
		return nil, unsupported("send/template")
	}
	res, err := r.cloud.SendTemplate(context.Background(), inst, channel.TemplateMessage{
		To: data.Number, Recipient: data.Recipient, RecipientType: data.RecipientType,
		Name: data.Name, Language: data.Language, Components: data.Components, OperationID: data.Id,
		MarketingMessages: data.MarketingMessages, ProductPolicy: data.ProductPolicy,
	})
	return toMessageSend(res, err), err
}

func toMessageSend(res channel.Result, err error) *send_service.MessageSendStruct {
	if err != nil {
		return nil
	}
	out := &send_service.MessageSendStruct{
		Info: types.MessageInfo{
			ID:        types.MessageID(res.ID),
			Timestamp: res.Timestamp,
		},
		Channel: "cloud",
		Cloud: &send_service.CloudSendInfo{
			WAMID: res.ID, Recipient: res.Recipient, WAID: res.WAID,
		},
	}
	if res.WAID != "" {
		out.Info.Chat = types.NewJID(res.WAID, types.DefaultUserServer)
		out.Info.Sender = out.Info.Chat
	}
	return out
}

// Compile-time check that errors.As on the typed API error remains possible.
var _ = errors.As
