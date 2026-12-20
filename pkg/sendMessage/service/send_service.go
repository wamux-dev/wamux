package send_service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wamux-dev/wamux/pkg/safego"
	"github.com/wamux-dev/wamux/pkg/safemap"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"math/rand/v2"
	"time"

	"github.com/chai2010/webp"
	"github.com/gabriel-vasile/mimetype"
	"github.com/patrickmn/go-cache"
	"github.com/polymorfa/hypermeow"
	waBinary "github.com/polymorfa/hypermeow/binary"
	"github.com/polymorfa/hypermeow/proto/waCommon"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/wamux-dev/wamux/pkg/channel"
	config "github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	localmedia "github.com/wamux-dev/wamux/pkg/media"
	message_content "github.com/wamux-dev/wamux/pkg/message/content"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
	"github.com/wamux-dev/wamux/pkg/ssrf"
	"github.com/wamux-dev/wamux/pkg/utils"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
	"golang.org/x/image/draw"
	"golang.org/x/net/html"
	"google.golang.org/protobuf/proto"
)

type SendService interface {
	SendText(data *TextStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	TranscribeAudio(data *TranscribeStruct) (string, error)
	SendLink(data *LinkStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendMediaUrl(data *MediaStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendMediaStream(data *MediaStruct, file *os.File, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendMediaFile(data *MediaStruct, fileData []byte, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendMediaBase64(data *MediaStruct, encoded string, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendAlbum(data *AlbumStruct, instance *instance_model.Instance) (*AlbumSendResult, error)
	SendPoll(data *PollStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendPollVote(data *PollVoteStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendSticker(data *StickerStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendLocation(data *LocationStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendContact(data *ContactStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendButton(data *ButtonStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendList(data *ListStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendCarousel(data *CarouselStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendEvent(data *EventStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendProduct(data *ProductStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendStatusText(data *StatusTextStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendStatusMediaUrl(data *StatusMediaStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendStatusMediaFile(data *StatusMediaStruct, fileData []byte, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendStatusMediaStream(data *StatusMediaStruct, file *os.File, instance *instance_model.Instance) (*MessageSendStruct, error)
	SendTemplate(data *TemplateStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
}

// TemplateStruct is the body for POST /send/template. The Cloud adapter sends
// the components through to Graph; Baileys reports the operation as
// unsupported_on_channel.
type TemplateStruct struct {
	Number        string `json:"number" example:"5511999999999"`
	Recipient     string `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType string `json:"recipientType,omitempty" example:"individual"`
	Name          string `json:"name" example:"order_update"`
	Language      string `json:"language" example:"en_US"`
	Components    any    `json:"components,omitempty"`
	Id            string `json:"id,omitempty"`
	// Cloud only: send a marketing template through Meta's Marketing Messages
	// API, which optimises delivery. productPolicy is CLOUD_API_FALLBACK
	// (default) or STRICT.
	MarketingMessages bool   `json:"marketingMessages,omitempty" example:"false"`
	ProductPolicy     string `json:"productPolicy,omitempty" example:"CLOUD_API_FALLBACK"`
}

type sendService struct {
	clientPointer     *safemap.Map[*whatsmeow.Client]
	whatsmeowService  whatsmeow_service.WhatsmeowService
	config            *config.Config
	loggerWrapper     *logger_wrapper.LoggerManager
	messageRepository message_repository.MessageRepository

	// The calls that reach WhatsApp, so tests can run the send logic without it.
	deliver      func(context.Context, *whatsmeow.Client, types.JID, *waE2E.Message, whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error)
	upload       func(context.Context, *whatsmeow.Client, []byte, whatsmeow.MediaType) (whatsmeow.UploadResponse, error)
	chatPresence func(context.Context, *whatsmeow.Client, types.JID, types.ChatPresence, types.ChatPresenceMedia) error
	isConnected  func(*whatsmeow.Client) bool

	uploadReader           func(context.Context, *whatsmeow.Client, io.Reader, whatsmeow.MediaType) (whatsmeow.UploadResponse, error)
	uploadNewsletterReader func(context.Context, *whatsmeow.Client, io.ReadSeeker, whatsmeow.MediaType) (whatsmeow.UploadResponse, error)

	uploadNewsletter func(context.Context, *whatsmeow.Client, []byte, whatsmeow.MediaType) (whatsmeow.UploadResponse, error)
	isOnWhatsApp     func(context.Context, *whatsmeow.Client, []string) ([]types.IsOnWhatsAppResponse, error)
	groupInfo        func(context.Context, *whatsmeow.Client, types.JID) (*types.GroupInfo, error)

	// Per-instance send pacing reservations (see paceInstance).
	paceMu     sync.Mutex
	lastSendAt map[string]time.Time

	// userExistsCache memoizes phone -> WhatsApp resolution (remoteJID / not on
	// WhatsApp). Without it every send to a non-group recipient pays a usync
	// round trip, which dominates the latency of a text send. Keyed by the raw
	// phone string; a short TTL bounds how long a newly registered (or banned)
	// number stays stale.
	userExistsCache *cache.Cache

	// groupInfoCache memoizes group metadata per (instance, group). A group
	// MentionAll send fetches it twice (disappearing timer + participants) and
	// every send to the same group paid the round trip again.
	groupInfoCache *cache.Cache

	// observer receives send-outcome events for /metrics. Optional (nil-safe):
	// the service works without it, tests leave it unset.
	observer SendObserver

	// deliverGates holds one buffered channel per instance, acquired
	// context-aware before calling the engine's SendMessage. See
	// deliverWithContext / acquireSendGate.
	deliverGates sync.Map
}

// SendObserver is notified of every send attempt's outcome, for observability.
// Implementations must be cheap and must not block (they run on the send path).
type SendObserver interface {
	ObserveSend(duration time.Duration, err error)
}

// userExistsCacheTTL bounds how long a resolved phone is trusted.
const userExistsCacheTTL = 10 * time.Minute

// groupInfoCacheTTL bounds how long group metadata is reused. Short enough that
// a membership change shows up quickly, long enough to remove the per-send IQ.
const groupInfoCacheTTL = 5 * time.Minute

// maxSendDelay caps the caller-supplied delay before sending a message. The
// field is an unbounded int32: without a ceiling a request with delay=2e9 pins
// the handler goroutine (and the HTTP connection) for weeks.
const maxSendDelay = 10 * time.Second

// userExistsResult is what the existence check resolves to for one phone.
type userExistsResult struct {
	remoteJID string
	found     bool
}

type SendDataStruct struct {
	Id              string
	Number          string
	Delay           int32
	MentionAll      bool
	MentionedJID    []string
	FormatJid       *bool
	Quoted          QuotedStruct
	MediaHandle     string
	AdditionalNodes *[]waBinary.Node
	ForwardingScore *uint32
	// MediaData carries the exact bytes that were uploaded, so the webhook
	// payload does not have to download the media back from WhatsApp. Only set
	// for plain media (not stickers, whose payload is re-encoded to PNG).
	MediaData []byte
	// AudioData/AudioMimetype carry a sticker-with-sound clip's bytes for
	// the local history copy, beside the sticker image in MediaData.
	AudioData     []byte
	AudioMimetype string
	// MediaFile is the path of a file sent from disk, in place of MediaData.
	MediaFile string
	// AlbumParentKey and AlbumIndex tie a media message to the album container
	// that was sent before it. They are internal: only SendAlbum sets them.
	AlbumParentKey *waCommon.MessageKey
	AlbumIndex     *int32
}

type QuotedStruct struct {
	MessageID   string `json:"messageId" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Participant string `json:"participant" example:"5511999999999@s.whatsapp.net"`
	// Message is the optional quoted content. When provided it is placed in the
	// reply's ContextInfo.QuotedMessage so contacts see a real, tappable quote
	// card (issue #189). When omitted the key alone is sent.
	Message string `json:"message,omitempty" example:"Mensagem original"`
}

// quotedMessageContent builds the quoted payload for a reply's ContextInfo.
// Sending an explicitly empty Conversation produced an empty, non-tappable
// quote bubble, so return nil when no content is available and let the client
// fall back to the referenced key.
func quotedMessageContent(text string) *waE2E.Message {
	if text == "" {
		return nil
	}
	return &waE2E.Message{Conversation: proto.String(text)}
}

// mediaHTTPClient is used for every outbound fetch in this package (media URLs,
// link previews, thumbnails). A bounded client stops a slow/hanging remote host
// from pinning a send request or one of its goroutines forever. The transport
// is SSRF-guarded: a caller-supplied URL cannot reach loopback, private,
// link-local (cloud metadata) or multicast addresses. See pkg/ssrf.
var mediaHTTPClient = ssrf.DefaultClient(60 * time.Second)

// outboundUserAgent is sent on every caller-supplied URL fetch. Go's default
// "Go-http-client/1.1" gets a 403 from some hosts (e.g. Wikimedia) that
// require a descriptive agent, which silently broke media-by-URL sends.
const outboundUserAgent = "WaMux/1.0"

// largeMediaHTTPClient downloads media by URL, which can run far past the timeout
// above. Each request carries its own deadline instead.
var largeMediaHTTPClient = ssrf.DefaultClient(0)

// maxRemoteMediaBytes caps a single outbound fetch (URL media, link preview,
// button/carousel headers). A malicious or broken remote host must not be able
// to stream unbounded data into memory and OOM the process that hosts every
// instance.
const maxRemoteMediaBytes = 64 << 20 // 64 MiB

// readAllLimited reads r, rejecting a body larger than maxRemoteMediaBytes.
func readAllLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxRemoteMediaBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxRemoteMediaBytes {
		return nil, fmt.Errorf("remote body exceeds %d bytes", maxRemoteMediaBytes)
	}
	return data, nil
}

// External tool paths are resolved once at startup instead of scanning PATH on
// every media send (which happened for ffmpeg, ffprobe and pdftoppm).
var (
	ffmpegBin   = lookPathOrEmpty("ffmpeg")
	ffprobeBin  = lookPathOrEmpty("ffprobe")
	pdftoppmBin = lookPathOrEmpty("pdftoppm")
)

// acquireMedia takes one slot from the process-wide media gate (configured
// from WAMUX_MEDIA_CONCURRENCY at service construction, default 2). The same
// gate bounds inbound WhatsApp downloads and Cloud media operations, so it is
// the global cap on heavy media work in flight.
func acquireMedia(ctx context.Context) (func(), error) {
	release, err := localmedia.AcquireMedia(ctx)
	if err != nil {
		return nil, fmt.Errorf("media busy: %w", err)
	}
	return release, nil
}

// Limits for the external media tools. A malformed file can leave ffmpeg or
// pdftoppm running forever, which pins the send request and the process with it.
// Variables so a test can shorten them.
var (
	mediaConvertTimeout   = 2 * time.Minute
	mediaThumbnailTimeout = 30 * time.Second
)

// mediaCommand prepares a tool that is killed after timeout. WaitDelay stops Run
// from hanging on pipes the killed process left open. The caller must call cancel.
func mediaCommand(timeout time.Duration, name string, args ...string) (*exec.Cmd, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 2 * time.Second
	return cmd, cancel
}

func lookPathOrEmpty(name string) string {
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return path
}

type TextStruct struct {
	Number          string       `json:"number" example:"5511999999999"`
	Recipient       string       `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType   string       `json:"recipientType,omitempty" example:"individual"`
	Text            string       `json:"text" example:"Ola, tudo bem?"`
	Id              string       `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Delay           int32        `json:"delay" example:"1200"`
	MentionedJID    []string     `json:"mentionedJid" example:"5511999999999@s.whatsapp.net"`
	MentionAll      bool         `json:"mentionAll" example:"false"`
	FormatJid       *bool        `json:"formatJid,omitempty" example:"true"`
	Quoted          QuotedStruct `json:"quoted"`
	ForwardingScore *uint32      `json:"forwardingScore,omitempty" example:"1"`
}

type LinkStruct struct {
	Number        string       `json:"number" example:"5511999999999"`
	Recipient     string       `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType string       `json:"recipientType,omitempty" example:"individual"`
	Text          string       `json:"text" example:"Confira nossa loja: https://example.com"`
	Title         string       `json:"title" example:"Promocao da semana"`
	Url           string       `json:"url" example:"https://example.com/promocao"`
	Description   string       `json:"description" example:"Aproveite os descontos desta semana"`
	ImgUrl        string       `json:"imgUrl" example:"https://example.com/preview.jpg"`
	Id            string       `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Delay         int32        `json:"delay" example:"1200"`
	MentionedJID  []string     `json:"mentionedJid" example:"5511999999999@s.whatsapp.net"`
	MentionAll    bool         `json:"mentionAll" example:"false"`
	FormatJid     *bool        `json:"formatJid,omitempty" example:"true"`
	Quoted        QuotedStruct `json:"quoted"`
}

type MediaStruct struct {
	Number          string       `json:"number" example:"5511999999999"`
	Recipient       string       `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType   string       `json:"recipientType,omitempty" example:"individual"`
	Url             string       `json:"url" example:"https://example.com/imagem.jpg"`
	Type            string       `json:"type" example:"image"`
	Caption         string       `json:"caption" example:"Veja esta foto"`
	Filename        string       `json:"filename" example:"foto.jpg"`
	Id              string       `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Delay           int32        `json:"delay" example:"1200"`
	MentionedJID    []string     `json:"mentionedJid" example:"5511999999999@s.whatsapp.net"`
	MentionAll      bool         `json:"mentionAll" example:"false"`
	FormatJid       *bool        `json:"formatJid,omitempty" example:"true"`
	Quoted          QuotedStruct `json:"quoted"`
	ForwardingScore *uint32      `json:"forwardingScore,omitempty" example:"1"`
	ViewOnce        bool         `json:"viewOnce" example:"false"`
	// GifPlayback sends the media as a looping animation (no sound, no video
	// controls). Set it for GIFs. `type: "gif"` implies it. An animated GIF is
	// transcoded to a silent MP4 first, since WhatsApp does not accept a raw GIF.
	GifPlayback bool `json:"gifPlayback,omitempty" example:"false"`
	// GifAttribution credits the GIF source as WhatsApp displays it
	// (GIPHY, TENOR, KLIPY; case-insensitive). Only meaningful with
	// gifPlayback/type "gif". Empty or NONE sends no attribution.
	GifAttribution string `json:"gifAttribution,omitempty" example:"GIPHY"`
	// Convert controls automatic media conversion for videos/GIFs. Defaults to
	// true. When false, non-MP4 videos and incompatible codecs are rejected
	// instead of being transcoded to H.264/AAC MP4.
	Convert *bool `json:"convert,omitempty" example:"true"`

	// AlbumParentKey/AlbumIndex are set by SendAlbum and are not part of the
	// public wire format.
	AlbumParentKey *waCommon.MessageKey `json:"-"`
	AlbumIndex     *int32               `json:"-"`
}

type PollStruct struct {
	Id           string       `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Number       string       `json:"number" example:"5511999999999"`
	Question     string       `json:"question" example:"Vamos confirmar a reuniao?"`
	MaxAnswer    int          `json:"maxAnswer" example:"1"`
	Options      []string     `json:"options" example:"Sim,Nao,Talvez"`
	Delay        int32        `json:"delay" example:"1200"`
	MentionedJID []string     `json:"mentionedJid" example:"5511999999999@s.whatsapp.net"`
	MentionAll   bool         `json:"mentionAll" example:"false"`
	FormatJid    *bool        `json:"formatJid,omitempty" example:"true"`
	Quoted       QuotedStruct `json:"quoted"`
	// HideVoters hides the names of voters in the poll (WhatsApp's
	// hideParticipantName / "hide voter names" option).
	HideVoters bool `json:"hideVoters,omitempty" example:"false"`
	// EndTime closes the poll at this Unix timestamp in milliseconds.
	EndTime int64 `json:"endTime,omitempty" example:"1767225600000"`
}

// PollVoteStruct is the body of POST /send/poll/vote: it casts a vote on an
// existing poll. By default it targets a poll created by this account in the
// given chat; for a poll authored by someone else set pollFromMe=false and (in
// groups) pollSender to the author's participant JID.
type PollVoteStruct struct {
	Id            string   `json:"id,omitempty" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Number        string   `json:"number" example:"5511999999999"`
	PollMessageID string   `json:"pollMessageId" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Votes         []string `json:"votes" example:"Sim"`
	PollFromMe    *bool    `json:"pollFromMe,omitempty" example:"true"`
	PollSender    string   `json:"pollSender,omitempty" example:"5511999999999@s.whatsapp.net"`
	Delay         int32    `json:"delay,omitempty" example:"0"`
	FormatJid     *bool    `json:"formatJid,omitempty" example:"true"`
}

type StickerStruct struct {
	Number  string `json:"number" example:"5511999999999"`
	Sticker string `json:"sticker" example:"https://example.com/figurinha.webp"`
	// Audio, when set, is a short clip (Ogg/Opus) played with the sticker:
	// a sticker-with-sound. WhatsApp Web instances only; the Cloud API has
	// no equivalent and rejects it.
	Audio        string       `json:"audio,omitempty" example:"https://example.com/som.ogg"`
	Id           string       `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Delay        int32        `json:"delay" example:"1200"`
	MentionedJID []string     `json:"mentionedJid" example:"5511999999999@s.whatsapp.net"`
	MentionAll   bool         `json:"mentionAll" example:"false"`
	FormatJid    *bool        `json:"formatJid,omitempty" example:"true"`
	Quoted       QuotedStruct `json:"quoted"`
}

type LocationStruct struct {
	Number        string       `json:"number" example:"5511999999999"`
	Recipient     string       `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType string       `json:"recipientType,omitempty" example:"individual"`
	Id            string       `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Name          string       `json:"name" example:"Escritorio Central"`
	Latitude      float64      `json:"latitude" example:"-16.6869"`
	Longitude     float64      `json:"longitude" example:"-49.2648"`
	Address       string       `json:"address" example:"Av. Paulista, 1000 - Sao Paulo"`
	Delay         int32        `json:"delay" example:"1200"`
	MentionedJID  []string     `json:"mentionedJid" example:"5511999999999@s.whatsapp.net"`
	MentionAll    bool         `json:"mentionAll" example:"false"`
	FormatJid     *bool        `json:"formatJid,omitempty" example:"true"`
	Quoted        QuotedStruct `json:"quoted"`
}

type ContactStruct struct {
	Number        string            `json:"number" example:"5511999999999"`
	Recipient     string            `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType string            `json:"recipientType,omitempty" example:"individual"`
	Id            string            `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Vcard         utils.VCardStruct `json:"vcard"`
	// Contacts sends several contact cards in one message. Mutually
	// exclusive with Vcard. Two or more entries send a ContactsArrayMessage;
	// a single entry keeps the single-card ContactMessage shape.
	Contacts []utils.VCardStruct `json:"contacts,omitempty"`
	// DisplayName names a multi-contact message (used as its
	// history/preview text; WhatsApp clients may not render it as a bubble
	// title). Empty defaults to the first contact's full name.
	DisplayName  string       `json:"displayName,omitempty" example:"My Contacts"`
	Delay        int32        `json:"delay" example:"1200"`
	MentionedJID []string     `json:"mentionedJid" example:"5511999999999@s.whatsapp.net"`
	MentionAll   bool         `json:"mentionAll" example:"false"`
	FormatJid    *bool        `json:"formatJid,omitempty" example:"true"`
	Quoted       QuotedStruct `json:"quoted"`
}

// Button represents a single interactive button for /send/button.
// The `type` field drives which of the other fields are used:
//   - reply: uses `displayText` + `id`
//   - copy:  uses `displayText` + `copyCode`
//   - url:   uses `displayText` + `url`
//   - call:  uses `displayText` + `phoneNumber`
//   - pix:   uses `currency` + `name` + `keyType` + `key` (must be sent alone)
type Button struct {
	// Button kind. One of: reply, copy, url, call, pix.
	Type string `json:"type" enums:"reply,copy,url,call,pix" example:"reply"`
	// Label rendered inside the button (reply / copy / url / call). Ignored for pix.
	DisplayText string `json:"displayText" example:"Quero saber mais"`
	// Callback payload for `reply` or code-to-copy internal id for `copy`.
	Id string `json:"id" example:"btn_info"`
	// Code placed in the clipboard when type=copy.
	CopyCode string `json:"copyCode,omitempty" example:"PROMO2026"`
	// Target URL when type=url.
	URL string `json:"url,omitempty" example:"https://wamuxapi.com"`
	// Destination phone number (E.164) when type=call.
	PhoneNumber string `json:"phoneNumber,omitempty" example:"+5582900000001"`
	// ISO currency code for type=pix (e.g. BRL).
	Currency string `json:"currency,omitempty" example:"BRL"`
	// Merchant display name shown on the Pix sheet.
	Name string `json:"name,omitempty" example:"Minha Loja"`
	// Pix key type. One of: phone, email, cpf, cnpj, random.
	KeyType string `json:"keyType,omitempty" enums:"phone,email,cpf,cnpj,random" example:"cpf"`
	// Pix key value matching the keyType.
	Key string `json:"key,omitempty" example:"12345678900"`
}

// ButtonStruct is the body for POST /send/button.
//
// Server-side validation:
//   - up to 3 `reply` buttons per message;
//   - `reply` cannot be mixed with any other type;
//   - `pix` must be the only button in the message.
//
// WhatsApp Web rendering quirk (NOT enforced by the server):
//   - mixing `reply` with CTA buttons (copy/url/call) makes the message invisible on WhatsApp Web;
//   - safe combinations: only-reply (up to 3) OR grouped CTAs (copy + url + call).
type ButtonStruct struct {
	// Destination phone number.
	Number        string `json:"number" example:"5582900000001"`
	Recipient     string `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType string `json:"recipientType,omitempty" example:"individual"`
	// Optional WhatsApp message id. Idempotency-Key fills this so a retry is the same message.
	Id string `json:"id,omitempty" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	// Header title (required).
	Title string `json:"title" example:"Oferta especial"`
	// Body description text (required).
	Description string `json:"description" example:"Confira as condicoes abaixo"`
	// Footer text (required).
	Footer string `json:"footer" example:"WaMux"`
	// Buttons array. See combination rules on the parent type description.
	Buttons []Button `json:"buttons"`
	// Typing delay (milliseconds) applied before sending the message.
	Delay int32 `json:"delay,omitempty" example:"1200"`
	// JIDs to mention inside the body text.
	MentionedJID []string `json:"mentionedJid,omitempty" example:"5511999999999@s.whatsapp.net"`
	// Mention every participant (groups only).
	MentionAll bool `json:"mentionAll,omitempty" example:"false"`
	// If false, skips automatic formatting/validation of `number` into a JID.
	FormatJid *bool `json:"formatJid,omitempty" example:"true"`
	// Quoted (reply-to) context.
	Quoted QuotedStruct `json:"quoted,omitempty"`
	// Optional image URL used as header for reply-only buttons.
	ImageUrl string `json:"imageUrl,omitempty" example:"https://example.com/header.jpg"`
	// Optional video URL used as header for reply-only buttons.
	VideoUrl string `json:"videoUrl,omitempty" example:"https://example.com/header.mp4"`
}

// Row is a selectable item inside a list Section.
type Row struct {
	// Row main label.
	Title string `json:"title" example:"Plano Basico"`
	// Optional secondary line below the title.
	Description string `json:"description,omitempty" example:"R$ 29,90/mes"`
	// Callback payload returned when the user taps the row. Auto-generated if empty.
	RowId string `json:"rowId,omitempty" example:"plan_basic"`
}

// Section groups related Rows under an optional title.
type Section struct {
	// Section heading (optional; rendered as a group separator).
	Title string `json:"title,omitempty" example:"Planos"`
	// Rows inside this section.
	Rows []Row `json:"rows"`
}

// ListStruct is the body for POST /send/list.
//
// Renders as a single-select menu (legacy ListMessage format — compatible with iOS, Android and WhatsApp Web).
type ListStruct struct {
	// Destination phone number.
	Number        string `json:"number" example:"5582900000001"`
	Recipient     string `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType string `json:"recipientType,omitempty" example:"individual"`
	// Optional WhatsApp message id. Idempotency-Key fills this so a retry is the same message.
	Id string `json:"id,omitempty" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	// Header title (required).
	Title string `json:"title" example:"Nossos planos"`
	// Body description text (required).
	Description string `json:"description" example:"Escolha o plano ideal para voce"`
	// Label of the button that opens the list. Defaults to "Ver Menu" when empty.
	ButtonText string `json:"buttonText" example:"Abrir cardapio"`
	// Footer text (required).
	FooterText string `json:"footerText" example:"WaMux"`
	// Sections with rows. At least one section with one row is required.
	Sections []Section `json:"sections"`
	// Typing delay (milliseconds) applied before sending the message.
	Delay int32 `json:"delay,omitempty" example:"1200"`
	// JIDs to mention inside the body text.
	MentionedJID []string `json:"mentionedJid,omitempty" example:"5511999999999@s.whatsapp.net"`
	// Mention every participant (groups only).
	MentionAll bool `json:"mentionAll,omitempty" example:"false"`
	// If false, skips automatic formatting/validation of `number` into a JID.
	FormatJid *bool `json:"formatJid,omitempty" example:"true"`
	// Quoted (reply-to) context.
	Quoted QuotedStruct `json:"quoted,omitempty"`
}

// CarouselButtonStruct is a button attached to a single carousel card.
//
// IMPORTANT — this struct is different from `Button` (used in /send/button):
// it has NO dedicated `url` or `phoneNumber` fields. For URL and CALL buttons
// you must put the link / phone number in the `id` field.
//
//   - REPLY (default): uses `displayText` + `id` as callback payload.
//   - URL:   uses `displayText` + `id` (put the URL here).
//   - CALL:  uses `displayText` + `id` (put the phone number here).
//   - COPY:  uses `displayText` + `copyCode`.
//
// PIX buttons are NOT supported inside carousel cards — use /send/button instead.
//
// WhatsApp Web rendering quirk (NOT enforced by the server):
// avoid mixing REPLY with CTA buttons (URL/CALL/COPY) in the same card —
// mixed sets do not render on WhatsApp Web. Prefer only-REPLY or only-CTAs per card.
type CarouselButtonStruct struct {
	// Button kind (case-insensitive). One of: REPLY (default), URL, CALL, COPY.
	Type string `json:"type" enums:"REPLY,URL,CALL,COPY,reply,url,call,copy" example:"REPLY"`
	// Label rendered inside the button.
	DisplayText string `json:"displayText" example:"Quero saber mais"`
	// Context-dependent: REPLY payload, URL target (type=URL) or phone number (type=CALL).
	Id string `json:"id" example:"card1_info"`
	// Code placed in the clipboard when type=COPY.
	CopyCode string `json:"copyCode,omitempty" example:"PROMO2026"`
}

// CarouselCardHeaderStruct is the top area of a carousel card.
// Either `imageUrl` OR `videoUrl` may be provided (image takes precedence when both are set).
type CarouselCardHeaderStruct struct {
	// Optional visible title above the media.
	Title string `json:"title,omitempty" example:"Oferta do dia"`
	// Optional subtitle rendered below the title.
	Subtitle string `json:"subtitle,omitempty" example:"Somente hoje"`
	// Public URL to an image. Downloaded, uploaded to WhatsApp servers and used as card media.
	ImageUrl string `json:"imageUrl,omitempty" example:"https://picsum.photos/seed/card1/600/400"`
	// Public URL to a video. Used only when `imageUrl` is empty.
	VideoUrl string `json:"videoUrl,omitempty" example:"https://example.com/video.mp4"`
}

// CarouselCardBodyStruct is the text area of a carousel card.
type CarouselCardBodyStruct struct {
	// Main text of the card.
	Text string `json:"text" example:"Card 1 - Oferta especial"`
}

// CarouselCardStruct is a single card inside a carousel message.
// Each card requires at least `header` + `body`.
type CarouselCardStruct struct {
	// Card header (media + title/subtitle).
	Header CarouselCardHeaderStruct `json:"header"`
	// Card body text (required).
	Body CarouselCardBodyStruct `json:"body"`
	// Optional footer rendered under the body.
	Footer string `json:"footer,omitempty" example:"Por tempo limitado"`
	// Buttons shown on the card. See CarouselButtonStruct for combination rules.
	Buttons []CarouselButtonStruct `json:"buttons,omitempty"`
}

// CarouselStruct is the body for POST /send/carousel.
//
// Sends an interactive carousel of swipeable cards. At least one card is required.
// Each card must have `header` + `body`; button rules are described on CarouselButtonStruct.
type CarouselStruct struct {
	// Destination phone number.
	Number string `json:"number" example:"5582900000001"`
	// Optional WhatsApp message id. Idempotency-Key fills this so a retry is the same message.
	Id string `json:"id,omitempty" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	// Optional message body shown above the cards.
	Body string `json:"body,omitempty" example:"Confira nossas novidades!"`
	// Optional message footer shown below the cards.
	Footer string `json:"footer,omitempty" example:"WaMux"`
	// Typing delay (milliseconds) applied before sending the message.
	Delay int32 `json:"delay,omitempty" example:"1200"`
	// If false, skips automatic formatting/validation of `number` into a JID.
	FormatJid *bool `json:"formatJid,omitempty" example:"true"`
	// Quoted (reply-to) context.
	Quoted QuotedStruct `json:"quoted,omitempty"`
	// Cards displayed in order. At least one card is required.
	Cards []CarouselCardStruct `json:"cards"`
}

type StatusTextStruct struct {
	Text string `json:"text" example:"Bom dia a todos!"`
	Id   string `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
}

type StatusMediaStruct struct {
	Type    string `json:"type" example:"image"`
	Url     string `json:"url" example:"https://example.com/status.jpg"`
	Caption string `json:"caption" example:"Promocao de hoje"`
	Id      string `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
}

type MessageSendStruct struct {
	Info               types.MessageInfo
	Message            *waE2E.Message
	MessageContextInfo *waE2E.ContextInfo
	// MediaData is the outbound attachment's bytes, used to keep a local copy
	// for the manager's history preview. Never serialized in API responses.
	MediaData []byte `json:"-"`
	// AudioData/AudioMimetype are a sticker-with-sound clip's bytes, kept
	// for the local history copy like MediaData.
	AudioData     []byte `json:"-"`
	AudioMimetype string `json:"-"`
	// MediaFile is the same for a file sent from disk.
	MediaFile string `json:"-"`
	// MediaMimetype is the stored attachment's content type. Not serialized.
	MediaMimetype string `json:"-"`
	// Channel is additive: "baileys" or "cloud".
	Channel string `json:"channel,omitempty"`
	// Cloud carries the Graph message id and BSUID/phone actually used.
	Cloud *CloudSendInfo `json:"cloud,omitempty"`
}

// CloudSendInfo is the non-secret Cloud-specific send result.
type CloudSendInfo struct {
	WAMID     string `json:"wamid,omitempty"`
	Recipient string `json:"recipient,omitempty"`
	WAID      string `json:"waId,omitempty"`
}

func (s *sendService) ensureClientConnected(instanceId string) (*whatsmeow.Client, error) {
	return whatsmeow_service.EnsureClientConnected(context.Background(), s.clientPointer, s.whatsmeowService, s.loggerWrapper, instanceId, s.isConnected)
}

// isBareNumber reports whether phone is only digits, in the length of a phone number.
// CreateJID reads 18 or more digits as a group id.
func isBareNumber(phone string) bool {
	number := strings.TrimPrefix(phone, "+")
	if number == "" || len(number) >= 18 {
		return false
	}
	return strings.IndexFunc(number, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

func validateMessageFields(phone string, formatJid *bool, messageID *string, participant *string) (types.JID, error) {
	// Apply formatting if formatJid is true (default)
	shouldFormat := true // Default value
	if formatJid != nil {
		shouldFormat = *formatJid
	}

	var finalPhone string
	if shouldFormat {
		// Extract raw number if it's already a JID, then apply CreateJID formatting
		rawNumber := phone
		if strings.Contains(phone, "@s.whatsapp.net") {
			rawNumber = strings.Split(phone, "@")[0]
		}

		normalizedJID, err := utils.CreateJID(rawNumber)
		if err != nil {
			// If CreateJID fails, try with ParseJID as fallback
			recipient, ok := utils.ParseJID(phone)
			if !ok {
				return types.NewJID("", types.DefaultUserServer), fmt.Errorf("could not parse phone: %s", phone)
			}
			finalPhone = recipient.String()
		} else {
			finalPhone = normalizedJID
		}
	} else {
		// Use phone as received without formatting. ParseJID below formats anything
		// without a server, so a bare number has to get its server here.
		finalPhone = phone
		if isBareNumber(phone) {
			finalPhone = phone + "@" + types.DefaultUserServer
		}
	}

	recipient, ok := utils.ParseJID(finalPhone)
	if !ok {
		return types.NewJID("", types.DefaultUserServer), errors.New("could not parse formatted phone")
	}

	if messageID != nil {
		if participant == nil {
			return types.NewJID("", types.DefaultUserServer), errors.New("missing Participant in ContextInfo")
		}
	}

	if participant != nil {
		if messageID == nil {
			return types.NewJID("", types.DefaultUserServer), errors.New("missing StanzaId in ContextInfo")
		}
	}

	return recipient, nil
}

// validateAndCheckUserExists validates message fields and checks if the user exists on WhatsApp
// Now uses the new approach: CheckUser with formatJid=false by default, and uses remoteJID for messaging
func (s *sendService) validateAndCheckUserExists(phone string, formatJid *bool, messageID *string, participant *string, instance *instance_model.Instance) (types.JID, error) {
	return s.validateAndCheckUserExistsContext(context.Background(), phone, formatJid, messageID, participant, instance)
}

func (s *sendService) validateAndCheckUserExistsContext(ctx context.Context, phone string, formatJid *bool, messageID *string, participant *string, instance *instance_model.Instance) (types.JID, error) {
	// Skip WhatsApp check if disabled in config
	if !s.config.CheckUserExists {
		s.loggerWrapper.GetLogger(instance.Id).LogDebug("[%s] User existence check disabled by configuration", instance.Id)
		// Use original validation logic when check is disabled
		return validateMessageFields(phone, formatJid, messageID, participant)
	}

	// Skip WhatsApp check for group messages, broadcast, newsletter, and LID
	if strings.Contains(phone, "@g.us") || strings.Contains(phone, "@broadcast") || strings.Contains(phone, "@newsletter") || strings.Contains(phone, "@lid") {
		return validateMessageFields(phone, formatJid, messageID, participant)
	}

	// A resolved phone is reused: the same contact is often messaged repeatedly
	// and a usync round trip per send is pure added latency.
	if s.userExistsCache != nil {
		if v, ok := s.userExistsCache.Get(phone); ok {
			if res, ok := v.(userExistsResult); ok {
				if !res.found {
					return types.NewJID("", types.DefaultUserServer), fmt.Errorf("number %s is not registered on WhatsApp", phone)
				}
				formatJidFalse := false
				return validateMessageFields(res.remoteJID, &formatJidFalse, messageID, participant)
			}
		}
	}

	// Get the client to check if user exists on WhatsApp
	client, err := s.ensureSendClientContext(ctx, instance.Id)
	if err != nil {
		return types.NewJID("", types.DefaultUserServer), fmt.Errorf("failed to connect client: %w", err)
	}

	// Use CheckUser approach: formatJid=false by default
	formatJidForCheck := false

	// First attempt with formatJid=false
	remoteJID, found, err := s.checkSingleUserExistsContext(ctx, client, phone, formatJidForCheck, instance.Id)
	if err != nil {
		s.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Failed to check user existence: %v", instance.Id, err)
		// Continue with sending even if check fails (network issues, etc.)
		return validateMessageFields(phone, formatJid, messageID, participant)
	}

	// If not found with formatJid=false, try with formatJid=true as fallback
	if !found {
		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] User not found with formatJid=false, trying with formatJid=true", instance.Id)
		remoteJIDRetry, foundRetry, errRetry := s.checkSingleUserExistsContext(ctx, client, phone, true, instance.Id)
		if errRetry == nil && foundRetry {
			remoteJID = remoteJIDRetry
			found = foundRetry
		}
	}

	if !found {
		if s.userExistsCache != nil {
			s.userExistsCache.Set(phone, userExistsResult{found: false}, cache.DefaultExpiration)
		}
		return types.NewJID("", types.DefaultUserServer), fmt.Errorf("number %s is not registered on WhatsApp", phone)
	}

	if s.userExistsCache != nil {
		s.userExistsCache.Set(phone, userExistsResult{remoteJID: remoteJID, found: true}, cache.DefaultExpiration)
	}

	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Number %s verified as valid WhatsApp user, using remoteJID: %s", instance.Id, phone, remoteJID)

	// Validate the remoteJID with formatJid=false for message sending
	formatJidFalse := false
	return validateMessageFields(remoteJID, &formatJidFalse, messageID, participant)
}

// checkSingleUserExists checks if a single user exists on WhatsApp with the specified formatJid setting
// Returns: remoteJID, found, error
func (s *sendService) checkSingleUserExistsContext(ctx context.Context, client *whatsmeow.Client, phone string, formatJid bool, instanceId string) (string, bool, error) {
	phoneNumbers, err := utils.PrepareNumbersForWhatsAppCheck([]string{phone}, &formatJid)
	if err != nil {
		return "", false, fmt.Errorf("failed to prepare number for WhatsApp check: %v", err)
	}

	// Check if the number exists on WhatsApp
	resp, err := s.isOnWhatsApp(ctx, client, phoneNumbers)
	if err != nil {
		return "", false, fmt.Errorf("failed to check if number %s exists on WhatsApp: %v", phoneNumbers[0], err)
	}

	// Verify if the number was found
	if len(resp) == 0 {
		return "", false, fmt.Errorf("number %s not found in WhatsApp response", phoneNumbers[0])
	}

	// Check if the first result indicates the number is on WhatsApp
	if !resp[0].IsIn {
		return "", false, nil // Not an error, just not found
	}

	// Return the remoteJID from WhatsApp's response
	remoteJID := fmt.Sprintf("%v", resp[0].JID)
	return remoteJID, true, nil
}

// urlPattern is compiled once: findURL runs on every text send, and compiling
// the pattern per call cost ~7.4 µs and 50 allocations against ~0.75 µs and none.
var urlPattern = regexp.MustCompile(`http[s]?://(?:[a-zA-Z]|[0-9]|[$-_@.&+]|[!*\\(\\),]|(?:%[0-9a-fA-F][0-9a-fA-F]))+`)

func findURL(text string) string {
	return urlPattern.FindString(text)
}

func (s *sendService) SendText(data *TextStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	return s.sendTextWithRetry(data, instance, 3) // 3 tentativas máximas
}

func (s *sendService) sendTextWithRetry(data *TextStruct, instance *instance_model.Instance, maxRetries int) (*MessageSendStruct, error) {
	ctx, cancel := s.newSendContext()
	defer cancel()
	for attempt := 1; attempt <= maxRetries; attempt++ {
		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendText attempt %d/%d", instance.Id, attempt, maxRetries)

		if _, err := s.ensureSendClientContext(ctx, instance.Id); err != nil {
			return nil, err
		}

		msg := &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: &data.Text,
			},
		}

		message, err := s.sendMessageContext(ctx, instance, msg, "ExtendedTextMessage", &SendDataStruct{
			Id:              data.Id,
			Number:          data.Number,
			Quoted:          data.Quoted,
			Delay:           data.Delay,
			MentionAll:      data.MentionAll,
			MentionedJID:    data.MentionedJID,
			FormatJid:       data.FormatJid,
			ForwardingScore: data.ForwardingScore,
		})

		if err != nil {
			if attempt < maxRetries && safeToRetrySend(ctx, err) {
				s.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] SendText safe pre-send failure on attempt %d/%d: %v", instance.Id, attempt, maxRetries, err)
				if werr := sleepWithContext(ctx, sendRetryBackoff); werr != nil {
					return nil, fmt.Errorf("send aborted before retry: %w", werr)
				}
				continue
			}
			return nil, err
		}

		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendText successful on attempt %d", instance.Id, attempt)
		return message, nil
	}

	return nil, fmt.Errorf("failed to send text after %d attempts", maxRetries)
}

func fetchLinkMetadata(url string) (string, string, string, error) {
	return fetchLinkMetadataContext(context.Background(), url)
}

func fetchLinkMetadataContext(ctx context.Context, url string) (string, string, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", "", err
	}
	req.Header.Set("User-Agent", outboundUserAgent)
	resp, err := mediaHTTPClient.Do(req)
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()

	// Cap the HTML read: a link preview only needs the document head, and a
	// misbehaving host must not be able to stream a huge page into the parser.
	doc, err := html.Parse(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", "", "", err
	}

	var pageTitle, ogTitle, description, imgURL string

	var f func(*html.Node)
	f = func(n *html.Node) {
		if n.Type == html.ElementNode {
			// The first one is the page's: inline SVG icons have titles too.
			if n.Data == "title" && n.FirstChild != nil && pageTitle == "" {
				pageTitle = n.FirstChild.Data
			}
			if n.Data == "meta" {
				var property, content string
				for _, attr := range n.Attr {
					if attr.Key == "property" || attr.Key == "name" {
						property = attr.Val
					}
					if attr.Key == "content" {
						content = attr.Val
					}
				}

				if property == "og:title" && content != "" {
					ogTitle = content
				}

				if (property == "description" || property == "og:description") && content != "" {
					description = content
				}

				if property == "og:image" && content != "" {
					imgURL = content
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}

	f(doc)

	if ogTitle != "" {
		return ogTitle, description, imgURL, nil
	}
	return pageTitle, description, imgURL, nil
}

func (s *sendService) SendLink(data *LinkStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	return s.sendLinkWithRetry(data, instance, 3)
}

func (s *sendService) sendLinkWithRetry(data *LinkStruct, instance *instance_model.Instance, maxRetries int) (*MessageSendStruct, error) {
	ctx, cancel := s.newSendContext()
	defer cancel()
	for attempt := 1; attempt <= maxRetries; attempt++ {
		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendLink attempt %d/%d", instance.Id, attempt, maxRetries)

		client, err := s.ensureSendClientContext(ctx, instance.Id)
		if err != nil {
			return nil, err
		}

		matchedText := findURL(data.Text)

		if matchedText != "" {
			title, description, imgUrl, err := fetchLinkMetadataContext(ctx, matchedText)
			if err != nil {
				if attempt == maxRetries || ctx.Err() != nil {
					return nil, err
				}
				if werr := sleepWithContext(ctx, sendRetryBackoff); werr != nil {
					return nil, fmt.Errorf("send aborted before retry: %w", werr)
				}
				continue
			}

			data.Title = title
			data.Description = description
			data.ImgUrl = imgUrl
		}

		// Download the preview image and turn it into the small JPEG thumbnail
		// WhatsApp expects. og:image is commonly PNG or WebP while JPEGThumbnail
		// is a JPEG field, so the raw bytes could not be embedded as-is.
		var thumbJPEG []byte
		var thumbW, thumbH uint32
		if data.ImgUrl != "" {
			thumbJPEG, thumbW, thumbH = fetchLinkThumbnail(data.ImgUrl)
		}

		ext := &waE2E.ExtendedTextMessage{
			Text:        &data.Text,
			Title:       &data.Title,
			MatchedText: &matchedText,
			Description: &data.Description,
		}

		if len(thumbJPEG) > 0 {
			ext.JPEGThumbnail = thumbJPEG
			ext.PreviewType = waE2E.ExtendedTextMessage_IMAGE.Enum()
			if thumbW > 0 && thumbH > 0 {
				ext.ThumbnailWidth = proto.Uint32(thumbW)
				ext.ThumbnailHeight = proto.Uint32(thumbH)
			}
			// Upload the thumbnail so clients can render the larger preview. The
			// inline JPEGThumbnail alone is only a small low-res hint; on failure
			// the link still goes out with the inline preview.
			if uploaded, upErr := s.upload(ctx, client, thumbJPEG, whatsmeow.MediaImage); upErr == nil {
				ext.ThumbnailDirectPath = proto.String(uploaded.DirectPath)
				ext.ThumbnailSHA256 = uploaded.FileSHA256
				ext.ThumbnailEncSHA256 = uploaded.FileEncSHA256
				ext.MediaKey = uploaded.MediaKey
			} else {
				s.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] link thumbnail upload failed (inline preview still sent): %v", instance.Id, upErr)
			}
		} else {
			ext.PreviewType = waE2E.ExtendedTextMessage_NONE.Enum()
		}

		msg := &waE2E.Message{ExtendedTextMessage: ext}

		message, err := s.sendMessageContext(ctx, instance, msg, "ExtendedTextMessage", &SendDataStruct{
			Id:           data.Id,
			Number:       data.Number,
			Quoted:       data.Quoted,
			Delay:        data.Delay,
			MentionAll:   data.MentionAll,
			MentionedJID: data.MentionedJID,
			FormatJid:    data.FormatJid,
		})

		if err != nil {
			if attempt < maxRetries && safeToRetrySend(ctx, err) {
				s.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] SendLink safe pre-send failure on attempt %d/%d: %v", instance.Id, attempt, maxRetries, err)
				if werr := sleepWithContext(ctx, sendRetryBackoff); werr != nil {
					return nil, fmt.Errorf("send aborted before retry: %w", werr)
				}
				continue
			}
			return nil, err
		}

		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendLink successful on attempt %d", instance.Id, attempt)
		return message, nil
	}

	return nil, fmt.Errorf("failed to send link after %d attempts", maxRetries)
}

type ConvertAudio struct {
	Url    string `json:"url,omitempty"`
	Base64 string `json:"base64,omitempty"`
}

type ApiResponse struct {
	Duration int    `json:"duration"`
	Audio    string `json:"audio"`
}

func convertAudioWithApi(apiUrl string, apiKey string, convertData ConvertAudio) ([]byte, int, error) {
	var requestBody bytes.Buffer
	writer := multipart.NewWriter(&requestBody)

	// Adiciona o campo "url" ao form-data se a URL for fornecida
	if convertData.Url != "" {
		err := writer.WriteField("url", convertData.Url)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to add URL to form-data: %v", err)
		}
	}

	// Adiciona o campo "base64" ao form-data se a string base64 for fornecida
	if convertData.Base64 != "" {
		err := writer.WriteField("base64", convertData.Base64)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to add base64 to form-data: %v", err)
		}
	}

	// Fecha o writer multipart
	err := writer.Close()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to finalize form-data: %v", err)
	}

	req, err := http.NewRequest("POST", apiUrl, &requestBody)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to create request: %v", err)
	}

	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("apikey", apiKey)

	client := mediaHTTPClient
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to send request: %v", err)
	}
	defer resp.Body.Close()

	body, err := readAllLimited(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to read response: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("request failed with status: %d, response: %s", resp.StatusCode, string(body))
	}

	var apiResponse ApiResponse
	err = json.Unmarshal(body, &apiResponse)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to unmarshal response: %v", err)
	}

	base64ToBytes, err := base64.StdEncoding.DecodeString(apiResponse.Audio)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to decode audio: %v", err)
	}

	return base64ToBytes, apiResponse.Duration, nil
}

func convertAudioToOpusWithDuration(inputData []byte) ([]byte, int, error) {
	ctx, actxCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer actxCancel()
	release, err := acquireMedia(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer release()
	cmd, cancel := mediaCommand(mediaConvertTimeout, ffmpegBin, "-i", "pipe:0",
		"-f",
		"ogg",
		"-vn",
		"-c:a",
		"libopus",
		"-avoid_negative_ts",
		"make_zero",
		"-b:a",
		"128k",
		"-ar",
		"48000",
		"-ac",
		"1",
		"-write_xing",
		"0",
		"-compression_level",
		"10",
		"-application",
		"voip",
		"-fflags",
		"+bitexact",
		"-flags",
		"+bitexact",
		"-id3v2_version",
		"0",
		"-map_metadata",
		"-1",
		"-map_chapters",
		"-1",
		"-write_bext",
		"0",
		"pipe:1",
	)
	defer cancel()

	var outBuffer bytes.Buffer
	var errBuffer bytes.Buffer

	cmd.Stdin = bytes.NewReader(inputData)
	cmd.Stdout = &outBuffer
	cmd.Stderr = &errBuffer

	err = cmd.Run()
	if err != nil {
		return nil, 0, fmt.Errorf("error during conversion: %v, details: %s", err, errBuffer.String())
	}

	convertedData := outBuffer.Bytes()

	outputText := errBuffer.String()

	splitTime := strings.Split(outputText, "time=")

	if len(splitTime) < 2 {
		return nil, 0, errors.New("duration not found")
	}

	// Use the last occurrence of time= in case there are multiple
	timeString := splitTime[len(splitTime)-1]

	re := regexp.MustCompile(`(\d+):(\d+):(\d+\.\d+)`)
	matches := re.FindStringSubmatch(timeString)
	if len(matches) != 4 {
		return nil, 0, errors.New("duration format not found")
	}

	hours, _ := strconv.ParseFloat(matches[1], 64)
	minutes, _ := strconv.ParseFloat(matches[2], 64)
	seconds, _ := strconv.ParseFloat(matches[3], 64)
	duration := int(hours*3600 + minutes*60 + seconds)

	return convertedData, duration, nil
}

func (s *sendService) SendMediaFile(data *MediaStruct, fileData []byte, instance *instance_model.Instance) (*MessageSendStruct, error) {
	return s.sendMediaFileWithRetry(data, fileData, instance, 3)
}

func (s *sendService) sendMediaFileWithRetry(data *MediaStruct, fileData []byte, instance *instance_model.Instance, maxRetries int) (*MessageSendStruct, error) {
	ctx, cancel := s.newSendContext()
	defer cancel()
	for attempt := 1; attempt <= maxRetries; attempt++ {
		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendMediaFile attempt %d/%d", instance.Id, attempt, maxRetries)

		client, err := s.ensureSendClientContext(ctx, instance.Id)
		if err != nil {
			return nil, err
		}

		mime, _ := mimetype.DetectReader(bytes.NewReader(fileData))
		mimeType := mime.String()

		// deliverMedia uploads with its own request context and sends through
		// SendMessage, which applies a fresh delivery deadline after upload.
		message, err := s.deliverMedia(client, data, fileData, mimeType, instance, false)

		if err != nil {
			if attempt < maxRetries && safeToRetrySend(ctx, err) {
				s.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] SendMediaFile safe pre-send failure on attempt %d/%d: %v", instance.Id, attempt, maxRetries, err)
				if werr := sleepWithContext(ctx, sendRetryBackoff); werr != nil {
					return nil, fmt.Errorf("send aborted before retry: %w", werr)
				}
				continue
			}
			return nil, err
		}

		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendMediaFile successful on attempt %d", instance.Id, attempt)
		return message, nil
	}

	return nil, fmt.Errorf("failed to send media file after %d attempts", maxRetries)
}

func (s *sendService) SendMediaUrl(data *MediaStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	return s.sendMediaUrlWithRetry(data, instance, 3)
}

func (s *sendService) sendMediaUrlWithRetry(data *MediaStruct, instance *instance_model.Instance, maxRetries int) (*MessageSendStruct, error) {
	ctx, cancel := s.newSendContext()
	defer cancel()
	for attempt := 1; attempt <= maxRetries; attempt++ {
		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendMediaUrl attempt %d/%d for URL: %s", instance.Id, attempt, maxRetries, data.Url)
		startTime := time.Now()

		client, err := s.ensureSendClientContext(ctx, instance.Id)
		if err != nil {
			return nil, err
		}

		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Iniciando download da URL: %s", instance.Id, data.Url)

		downloadCtx, cancelDownload := context.WithTimeout(context.Background(), largeDownloadTimeout)
		defer cancelDownload()
		req, err := http.NewRequestWithContext(downloadCtx, http.MethodGet, data.Url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", outboundUserAgent)
		resp, err := largeMediaHTTPClient.Do(req)
		if err != nil {
			return nil, err
		}

		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Download concluído em %v. Lendo dados...", instance.Id, time.Since(startTime))

		// A non-2xx response (403 "Access Denied" pages are common for hotlinked
		// media) is not the media the caller asked for. Without this check the
		// error page was uploaded and delivered as the requested message, which
		// the recipient could not play.
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			resp.Body.Close()
			return nil, fmt.Errorf("failed to download media: HTTP %s", resp.Status)
		}

		downloadStart := time.Now()
		fileData, spooled, err := readOrSpool(resp.Body, s.config.MaxUploadBytes, resp.ContentLength)
		// Close per attempt: this is inside a retry loop, so a deferred close
		// would hold every attempt's connection open until the function returns.
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if spooled != nil {
			defer os.Remove(spooled.Name())
			defer spooled.Close()
			return s.SendMediaStream(data, spooled, instance)
		}
		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Leitura dos dados concluída em %v. Tamanho: %d bytes", instance.Id, time.Since(downloadStart), len(fileData))

		mime, _ := mimetype.DetectReader(bytes.NewReader(fileData))
		mimeType := mime.String()
		// The extension is a hint, not proof: an HTML error page served from a
		// .mp4 URL used to be forced to video/mp4 and delivered as a broken
		// video. Only trust the extension when the detected content agrees it is
		// media of that family.
		if strings.HasSuffix(strings.ToLower(data.Url), ".mp4") && strings.HasPrefix(mimeType, "video/") {
			mimeType = "video/mp4"
		}

		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Tipo MIME detectado: %s", instance.Id, mimeType)

		message, err := s.deliverMedia(client, data, fileData, mimeType, instance, true)

		if err != nil {
			if attempt < maxRetries && safeToRetrySend(ctx, err) {
				s.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] SendMediaUrl safe pre-send failure on attempt %d/%d: %v", instance.Id, attempt, maxRetries, err)
				if werr := sleepWithContext(ctx, sendRetryBackoff); werr != nil {
					return nil, fmt.Errorf("send aborted before retry: %w", werr)
				}
				continue
			}
			return nil, err
		}

		totalTime := time.Since(startTime)
		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendMediaUrl successful on attempt %d, processo completo em %v", instance.Id, attempt, totalTime)

		return message, nil
	}

	return nil, fmt.Errorf("failed to send media url after %d attempts", maxRetries)
}

func (s *sendService) SendPoll(data *PollStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	return s.sendPollWithRetry(data, instance, 3)
}

func (s *sendService) sendPollWithRetry(data *PollStruct, instance *instance_model.Instance, maxRetries int) (*MessageSendStruct, error) {
	// whatsmeow sends channel messages without the poll marker, and the server
	// answers 479. Say so instead of retrying a request that cannot work.
	if strings.Contains(data.Number, "@newsletter") {
		return nil, errors.New("polls are not supported on WhatsApp channels")
	}

	ctx, cancel := s.newSendContext()
	defer cancel()
	for attempt := 1; attempt <= maxRetries; attempt++ {
		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendPoll attempt %d/%d", instance.Id, attempt, maxRetries)

		client, err := s.ensureSendClientContext(ctx, instance.Id)
		if err != nil {
			return nil, err
		}

		msg := client.BuildPollCreation(data.Question, data.Options, data.MaxAnswer)
		if poll := msg.GetPollCreationMessage(); poll != nil {
			if data.HideVoters {
				poll.HideParticipantName = proto.Bool(true)
			}
			if data.EndTime > 0 {
				poll.EndTime = proto.Int64(data.EndTime)
			}
		}

		message, err := s.sendMessageContext(ctx, instance, msg, "PollCreationMessage", &SendDataStruct{
			Id:           data.Id,
			Number:       data.Number,
			Quoted:       data.Quoted,
			Delay:        data.Delay,
			MentionAll:   data.MentionAll,
			MentionedJID: data.MentionedJID,
			FormatJid:    data.FormatJid,
		})

		if err != nil {
			if attempt < maxRetries && safeToRetrySend(ctx, err) {
				s.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] SendPoll safe pre-send failure on attempt %d/%d: %v", instance.Id, attempt, maxRetries, err)
				if werr := sleepWithContext(ctx, sendRetryBackoff); werr != nil {
					return nil, fmt.Errorf("send aborted before retry: %w", werr)
				}
				continue
			}
			return nil, err
		}

		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendPoll successful on attempt %d", instance.Id, attempt)
		return message, nil
	}

	return nil, fmt.Errorf("failed to send poll after %d attempts", maxRetries)
}

// SendPollVote casts one or more votes on an existing poll.
func (s *sendService) SendPollVote(data *PollVoteStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	if data == nil {
		return nil, errors.New("poll vote data is required")
	}
	if strings.Contains(data.Number, "@newsletter") {
		return nil, errors.New("poll votes are not supported on WhatsApp channels")
	}
	ctx, cancel := s.newSendContext()
	defer cancel()
	client, err := s.ensureSendClientContext(ctx, instance.Id)
	if err != nil {
		return nil, err
	}
	if client.Store == nil || client.Store.ID == nil {
		return nil, errors.New("instance is not logged in")
	}
	recipient, err := s.validateAndCheckUserExists(data.Number, data.FormatJid, nil, nil, instance)
	if err != nil {
		return nil, err
	}
	recipient.User = strings.ReplaceAll(recipient.User, "+", "")
	isGroup := recipient.Server == types.GroupServer
	fromMe := true
	if data.PollFromMe != nil {
		fromMe = *data.PollFromMe
	}

	var pollSender types.JID
	switch {
	case strings.TrimSpace(data.PollSender) != "":
		parsed, ok := utils.ParseJID(data.PollSender)
		if !ok {
			return nil, errors.New("invalid pollSender")
		}
		pollSender = utils.CanonicalJID(parsed).ToNonAD()
	case fromMe:
		pollSender = client.Store.ID.ToNonAD()
	case isGroup:
		return nil, errors.New("pollSender is required for a group poll authored by another participant")
	default:
		pollSender = recipient
	}

	pollInfo := &types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     recipient,
			Sender:   pollSender,
			IsFromMe: fromMe,
			IsGroup:  isGroup,
		},
		ID: data.PollMessageID,
	}
	msg, err := client.BuildPollVote(ctx, pollInfo, data.Votes)
	if err != nil {
		return nil, fmt.Errorf("failed to build poll vote: %w", err)
	}
	return s.SendMessage(instance, msg, "PollUpdateMessage", &SendDataStruct{
		Id:        data.Id,
		Number:    data.Number,
		Delay:     data.Delay,
		FormatJid: data.FormatJid,
	})
}

// convertBytesToWebP re-encodes a STATIC image (jpeg/png/...) already in memory
// into WebP. Never call with data that is already WebP: the decoder fails on
// animated WebP ("webpDecodeRGBA: failed") and would flatten a static WebP to a
// single frame anyway.
func convertBytesToWebP(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image header: %v", err)
	}
	if err := localmedia.ValidateImageDimensions(cfg.Width, cfg.Height); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %v", err)
	}
	var webpBuffer bytes.Buffer
	if err := webp.Encode(&webpBuffer, img, &webp.Options{Lossless: false, Quality: 80}); err != nil {
		return nil, fmt.Errorf("failed to encode image to WebP: %v", err)
	}
	return webpBuffer.Bytes(), nil
}

// jpegFromWebP re-encodes a still WebP as JPEG. WhatsApp image messages are
// JPEG or PNG; labeling the original WebP bytes as JPEG delivers a file the
// recipient cannot display.
func jpegFromWebP(data []byte) ([]byte, error) {
	if isAnimatedWebP(data) {
		return nil, errors.New("animated WebP cannot be sent as a still image; send it as a sticker")
	}
	cfg, err := webp.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode WebP header: %w", err)
	}
	if err := localmedia.ValidateImageDimensions(cfg.Width, cfg.Height); err != nil {
		return nil, err
	}
	img, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode WebP: %w", err)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		return nil, fmt.Errorf("failed to encode JPEG: %w", err)
	}
	return buf.Bytes(), nil
}

// fetchRemoteMedia downloads a caller-supplied URL. A non-2xx response is an
// error: the body of an error page must not be uploaded as the attachment.
func fetchRemoteMedia(rawURL string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	release, err := acquireMedia(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to download media: %w", err)
	}
	req.Header.Set("User-Agent", outboundUserAgent)
	resp, err := mediaHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to download media: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("failed to download media: HTTP status %d", resp.StatusCode)
	}
	return readAllLimited(resp.Body)
}

// stillImage accepts a JPEG or PNG as-is and re-encodes a still WebP as JPEG.
// The returned type is the type of the bytes that will be uploaded.
func stillImage(data []byte) ([]byte, string, error) {
	detected, _ := mimetype.DetectReader(bytes.NewReader(data))
	switch detected.String() {
	case "image/jpeg", "image/png":
		return data, detected.String(), nil
	case "image/webp":
		converted, err := jpegFromWebP(data)
		if err != nil {
			return nil, "", err
		}
		return converted, "image/jpeg", nil
	default:
		return nil, "", fmt.Errorf("invalid file format: '%s'. Only 'image/jpeg', 'image/png' and 'image/webp' are accepted", detected.String())
	}
}

// videoMP4 accepts a file only when the bytes are an MP4. Callers used to label
// whatever they downloaded as video/mp4.
func videoMP4(data []byte) ([]byte, string, error) {
	detected, _ := mimetype.DetectReader(bytes.NewReader(data))
	if detected.String() != "video/mp4" {
		return nil, "", fmt.Errorf("invalid file format: '%s'. Only 'video/mp4' is accepted", detected.String())
	}
	return data, "video/mp4", nil
}

// isWebP checks the RIFF/WEBP magic bytes.
func isWebP(data []byte) bool {
	return len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP"))
}

// isAnimatedWebP: an animated WebP carries a VP8X chunk (right after the 12-byte
// RIFF header) with the Animation flag (bit 0x02) set; the ANIM chunk scan is a
// belt-and-suspenders fallback.
func isAnimatedWebP(data []byte) bool {
	if !isWebP(data) {
		return false
	}
	if len(data) >= 21 && bytes.Equal(data[12:16], []byte("VP8X")) && data[20]&0x02 != 0 {
		return true
	}
	return bytes.Contains(data, []byte("ANIM"))
}

const stickerDownloadMaxBytes = 16 << 20 // 16 MiB

// stickerHTTPClient fetches caller-supplied sticker URLs; it is SSRF-guarded
// like mediaHTTPClient.
var stickerHTTPClient = ssrf.DefaultClient(30 * time.Second)

func fetchStickerData(ctx context.Context, rawURL string) ([]byte, error) {
	// Base64 (optionally a data URI) is accepted alongside http(s) URLs,
	// mirroring album media: animated stickers are rarely hostable, so
	// callers embed them. The decoded size keeps the same download cap.
	if !strings.Contains(rawURL, "://") {
		decoded, derr := decodeAlbumMedia(rawURL)
		if derr != nil {
			return nil, fmt.Errorf("invalid sticker URL")
		}
		if len(decoded) > stickerDownloadMaxBytes {
			return nil, fmt.Errorf("sticker exceeds %d byte download limit", stickerDownloadMaxBytes)
		}
		return decoded, nil
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid sticker URL")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create sticker request: %w", err)
	}
	req.Header.Set("User-Agent", outboundUserAgent)
	resp, err := stickerHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch sticker from URL: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("failed to fetch sticker from URL: HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, stickerDownloadMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read sticker data: %w", err)
	}
	if len(data) > stickerDownloadMaxBytes {
		return nil, fmt.Errorf("sticker exceeds %d byte download limit", stickerDownloadMaxBytes)
	}
	return data, nil
}

func (s *sendService) SendSticker(data *StickerStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	client, err := s.ensureSendClient(instance.Id)
	if err != nil {
		return nil, err
	}

	raw, err := fetchStickerData(context.Background(), data.Sticker)
	if err != nil {
		return nil, err
	}

	// Stickers on WhatsApp are already WebP: upload UNTOUCHED (re-encoding both
	// fails on animated WebP and would flatten it to one frame). Only convert
	// when the source is some other format.
	var filedata []byte
	isAnimated := false
	if isWebP(raw) {
		filedata = raw
		isAnimated = isAnimatedWebP(raw)
	} else {
		filedata, err = convertBytesToWebP(raw)
		if err != nil {
			return nil, fmt.Errorf("failed to convert image to WebP: %v", err)
		}
	}

	uploaded, err := s.upload(context.Background(), client, filedata, whatsmeow.MediaImage)
	if err != nil {
		return nil, fmt.Errorf("failed to upload sticker: %v", err)
	}

	stickerMsg := &waE2E.StickerMessage{
		URL:           proto.String(uploaded.URL),
		DirectPath:    proto.String(uploaded.DirectPath),
		MediaKey:      uploaded.MediaKey,
		Mimetype:      proto.String("image/webp"), // output is always webp now
		FileEncSHA256: uploaded.FileEncSHA256,
		FileSHA256:    uploaded.FileSHA256,
		FileLength:    proto.Uint64(uint64(len(filedata))),
	}
	if isAnimated {
		stickerMsg.IsAnimated = proto.Bool(true)
	}
	msg := &waE2E.Message{StickerMessage: stickerMsg}

	// Sticker-with-sound: upload the clip as audio and embed it in the
	// sticker, wrapped in the audioStickerMessage envelope (field 134)
	// real clients send — a bare stickerMessage with an audio field is
	// not played by them.
	var audioData []byte
	var audioMimetype string
	if strings.TrimSpace(data.Audio) != "" {
		var audioMsg *waE2E.AudioMessage
		audioMsg, audioData, audioMimetype, err = s.stickerAudioMessage(context.Background(), client, data.Audio)
		if err != nil {
			return nil, err
		}
		message_content.SetStickerAudioClip(stickerMsg, audioMsg)
		stickerMsg.Premium = proto.Int32(0)
		msg = message_content.WrapAudioSticker(&waE2E.Message{}, &waE2E.Message{StickerMessage: stickerMsg})
	}

	message, err := s.SendMessage(instance, msg, "StickerMessage", &SendDataStruct{
		Id:            data.Id,
		Number:        data.Number,
		Quoted:        data.Quoted,
		Delay:         data.Delay,
		MentionAll:    data.MentionAll,
		MentionedJID:  data.MentionedJID,
		FormatJid:     data.FormatJid,
		MediaData:     filedata,
		AudioData:     audioData,
		AudioMimetype: audioMimetype,
	})
	if err != nil {
		return nil, err
	}

	return message, nil
}

// stickerAudioMessage downloads and uploads a sticker's sound clip and
// builds the embedded AudioMessage. WhatsApp's own clips are Ogg/Opus;
// other audio/* types pass through with their detected MIME type, and the
// bare "audio/ogg" is upgraded to the opus-qualified form clients send.
func (s *sendService) stickerAudioMessage(ctx context.Context, client *whatsmeow.Client, rawURL string) (*waE2E.AudioMessage, []byte, string, error) {
	raw, err := fetchStickerData(ctx, rawURL)
	if err != nil {
		return nil, nil, "", fmt.Errorf("failed to fetch sticker audio: %v", err)
	}
	detected, _ := mimetype.DetectReader(bytes.NewReader(raw))
	mime := detected.String()
	if !strings.HasPrefix(mime, "audio/") {
		return nil, nil, "", fmt.Errorf("sticker audio must be an audio file, got '%s'", mime)
	}
	if mime == "audio/ogg" {
		mime = "audio/ogg; codecs=opus"
	}
	uploaded, err := s.upload(ctx, client, raw, whatsmeow.MediaAudio)
	if err != nil {
		return nil, nil, "", fmt.Errorf("failed to upload sticker audio: %v", err)
	}
	audio := &waE2E.AudioMessage{
		URL:           proto.String(uploaded.URL),
		DirectPath:    proto.String(uploaded.DirectPath),
		MediaKey:      uploaded.MediaKey,
		Mimetype:      proto.String(mime),
		FileEncSHA256: uploaded.FileEncSHA256,
		FileSHA256:    uploaded.FileSHA256,
		FileLength:    proto.Uint64(uint64(len(raw))),
	}
	if seconds := probeAudioSeconds(raw); seconds > 0 {
		audio.Seconds = proto.Uint32(seconds)
	}
	return audio, raw, mime, nil
}

// probeAudioSeconds returns the clip duration in whole seconds via ffprobe,
// or 0 when ffprobe is unavailable or the probe fails (clients still play
// the clip; the value is display metadata).
func probeAudioSeconds(data []byte) uint32 {
	if ffprobeBin == "" {
		return 0
	}
	var seconds float64
	err := withTempBytes("wamux-probe-audio-*", data, func(path string) error {
		cmd, cancel := mediaCommand(mediaThumbnailTimeout, ffprobeBin,
			"-v", "error",
			"-show_entries", "format=duration",
			"-of", "default=noprint_wrappers=1:nokey=1",
			path,
		)
		defer cancel()
		out, err := cmd.Output()
		if err != nil {
			return err
		}
		seconds, _ = strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
		return nil
	})
	if err != nil || seconds <= 0 {
		return 0
	}
	return uint32(seconds + 0.5)
}

func (s *sendService) SendLocation(data *LocationStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	_, err := s.ensureSendClient(instance.Id)
	if err != nil {
		return nil, err
	}

	msg := &waE2E.Message{LocationMessage: &waE2E.LocationMessage{
		DegreesLatitude:  &data.Latitude,
		DegreesLongitude: &data.Longitude,
		Name:             &data.Name,
		Address:          &data.Address,
	}}

	message, err := s.SendMessage(instance, msg, "LocationMessage", &SendDataStruct{
		Id:           data.Id,
		Number:       data.Number,
		Quoted:       data.Quoted,
		Delay:        data.Delay,
		MentionAll:   data.MentionAll,
		MentionedJID: data.MentionedJID,
		FormatJid:    data.FormatJid,
	})
	if err != nil {
		return nil, err
	}

	return message, nil
}

// ContactList resolves the effective contact cards for a send: the contacts
// array when present, else the legacy single vcard as a one-element list,
// else nil.
func ContactList(data *ContactStruct) []utils.VCardStruct {
	if len(data.Contacts) > 0 {
		return data.Contacts
	}
	if data.Vcard.FullName == "" && data.Vcard.Phone == "" && data.Vcard.Organization == "" {
		return nil
	}
	return []utils.VCardStruct{data.Vcard}
}

func (s *sendService) SendContact(data *ContactStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	_, err := s.ensureSendClient(instance.Id)
	if err != nil {
		return nil, err
	}

	list := ContactList(data)
	if len(list) == 0 {
		return nil, errors.New("contact phone number is required")
	}

	var msg *waE2E.Message
	var kind string
	if len(list) == 1 {
		vc := utils.GenerateVC(list[0])
		name := list[0].FullName
		msg = &waE2E.Message{ContactMessage: &waE2E.ContactMessage{
			DisplayName: &name,
			Vcard:       &vc,
		}}
		kind = "ContactMessage"
	} else {
		contacts := make([]*waE2E.ContactMessage, 0, len(list))
		for _, c := range list {
			vc := utils.GenerateVC(c)
			name := c.FullName
			contacts = append(contacts, &waE2E.ContactMessage{
				DisplayName: &name,
				Vcard:       &vc,
			})
		}
		displayName := data.DisplayName
		if displayName == "" {
			displayName = list[0].FullName
		}
		msg = &waE2E.Message{ContactsArrayMessage: &waE2E.ContactsArrayMessage{
			DisplayName: &displayName,
			Contacts:    contacts,
		}}
		kind = "ContactsArrayMessage"
	}

	messaged, err := s.SendMessage(instance, msg, kind, &SendDataStruct{
		Id:           data.Id,
		Number:       data.Number,
		Quoted:       data.Quoted,
		Delay:        data.Delay,
		MentionAll:   data.MentionAll,
		MentionedJID: data.MentionedJID,
		FormatJid:    data.FormatJid,
	})
	if err != nil {
		return nil, err
	}

	return messaged, nil
}

func mapKeyType(keyType string) string {
	switch keyType {
	case "phone":
		return "PHONE"
	case "email":
		return "EMAIL"
	case "cpf":
		return "CPF"
	case "cnpj":
		return "CNPJ"
	case "random":
		return "EVP"
	default:
		return keyType
	}
}

// privacyModeTSOffset is subtracted from the current unix time to build the
// privacy_mode_ts attribute on relay <biz> nodes, matching the value the
// official WhatsApp clients send.
const privacyModeTSOffset = 77980457

func (s *sendService) SendButton(data *ButtonStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	client, err := s.ensureSendClient(instance.Id)
	if err != nil {
		return nil, err
	}

	hasReply := false
	hasPix := false
	hasOtherTypes := false
	replyCount := 0
	ctaCount := 0

	for _, v := range data.Buttons {
		switch v.Type {
		case "reply":
			hasReply = true
			replyCount++
		case "pix":
			hasPix = true
		default:
			hasOtherTypes = true
			// url / copy / call are all CTA (call-to-action) buttons.
			ctaCount++
		}
	}

	if hasReply {
		if replyCount > 3 {
			return nil, errors.New("at most 3 'reply' buttons are allowed")
		}
		if hasOtherTypes {
			return nil, errors.New("'reply' buttons cannot be mixed with other types")
		}
	}

	// The WhatsApp Business contract allows at most 2 call-to-action buttons.
	// More than that is accepted by the API but is not guaranteed to render.
	if ctaCount > 2 {
		return nil, errors.New("at most 2 call-to-action buttons (url/copy/call) are allowed")
	}

	if hasPix {
		if len(data.Buttons) > 1 {
			return nil, errors.New("a 'pix' button cannot be combined with other buttons")
		}
	}

	buttons := []*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{}

	for _, v := range data.Buttons {
		var paramsJSON *string
		var name *string

		switch v.Type {
		case "reply":
			name = proto.String("quick_reply")
			jsonBytes, _ := json.Marshal(map[string]string{"display_text": v.DisplayText, "id": v.Id})
			paramsJSON = proto.String(string(jsonBytes))
		case "copy":
			// Payload shape captured from a real, rendering message (wamux-api v2):
			// {"fix":true,"display_text":...,"copy_code":...} — in this order, with
			// "fix":true and WITHOUT "id".
			name = proto.String("cta_copy")
			copyCode := v.CopyCode
			if copyCode == "" {
				copyCode = v.Id
			}
			jsonBytes, _ := json.Marshal(struct {
				Fix         bool   `json:"fix"`
				DisplayText string `json:"display_text"`
				CopyCode    string `json:"copy_code"`
			}{true, v.DisplayText, copyCode})
			paramsJSON = proto.String(string(jsonBytes))
		case "url":
			name = proto.String("cta_url")
			jsonBytes, _ := json.Marshal(map[string]string{"display_text": v.DisplayText, "url": v.URL, "merchant_url": v.URL})
			paramsJSON = proto.String(string(jsonBytes))
		case "call":
			name = proto.String("cta_call")
			jsonBytes, _ := json.Marshal(map[string]string{"display_text": v.DisplayText, "phone_number": v.PhoneNumber})
			paramsJSON = proto.String(string(jsonBytes))
		case "pix":
			randomId := utils.GenerateRandomString(11)
			name = proto.String("payment_info")
			paymentPayload := map[string]interface{}{
				"currency":     v.Currency,
				"total_amount": map[string]interface{}{"value": 0, "offset": 100},
				"reference_id": randomId,
				"type":         "physical-goods",
				"order": map[string]interface{}{
					"status":     "pending",
					"subtotal":   map[string]interface{}{"value": 0, "offset": 100},
					"order_type": "ORDER",
					"items": []map[string]interface{}{
						{
							"name":        "",
							"amount":      map[string]interface{}{"value": 0, "offset": 100},
							"quantity":    0,
							"sale_amount": map[string]interface{}{"value": 0, "offset": 100},
						},
					},
				},
				"payment_settings": []map[string]interface{}{
					{
						"type": "pix_static_code",
						"pix_static_code": map[string]string{
							"merchant_name": v.Name,
							"key":           v.Key,
							"key_type":      mapKeyType(v.KeyType),
						},
					},
				},
				"share_payment_status": false,
			}
			jsonBytes, _ := json.Marshal(paymentPayload)
			paramsJSON = proto.String(string(jsonBytes))
		}

		buttons = append(buttons, &waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
			Name:             name,
			ButtonParamsJSON: paramsJSON,
		})
	}

	var msg *waE2E.Message
	var msgType string

	if hasPix {
		// PIX (payment_info) goes out as a PLAIN top-level interactiveMessage.
		//
		// It must NOT be wrapped in a viewOnceMessage. That wrapper made clients
		// fail to render it — WhatsApp Web shows "This message couldn't load.
		// Open the message on your phone to view it." and the phone can drop the
		// message entirely. The same wrapper was removed upstream in
		// wamux-api for the same reason.
		var interactiveBody *waE2E.InteractiveMessage_Body
		if data.Title != "" {
			interactiveBody = &waE2E.InteractiveMessage_Body{Text: proto.String(data.Title)}
		}
		var interactiveFooter *waE2E.InteractiveMessage_Footer
		if data.Footer != "" {
			interactiveFooter = &waE2E.InteractiveMessage_Footer{Text: proto.String(data.Footer)}
		}

		// messageParamsJson is sent as an empty object for payment messages, the
		// shape the official clients emit (not the {"from","templateId"} used for
		// reply/CTA).
		emptyParams := "{}"

		msg = &waE2E.Message{
			InteractiveMessage: &waE2E.InteractiveMessage{
				Body:   interactiveBody,
				Footer: interactiveFooter,
				InteractiveMessage: &waE2E.InteractiveMessage_NativeFlowMessage_{
					NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
						Buttons:           buttons,
						MessageParamsJSON: &emptyParams,
						MessageVersion:    proto.Int32(1),
					},
				},
			},
		}
		msgType = "InteractiveMessage"
	} else {
		// Reply (quick_reply) and CTA (url/copy/call) share one minimal shape:
		// top-level Message.interactiveMessage with body.text and
		// nativeFlowMessage.buttons[] and NO messageParamsJson/messageVersion.
		// The old reply path used ButtonsMessage inside DocumentWithCaptionMessage,
		// which the server now rejects with 405.
		body := func() string {
			t := "*" + data.Title + "*"
			if data.Description != "" {
				t += "\n\n" + data.Description + "\n"
			}
			return t
		}()

		interactive := &waE2E.InteractiveMessage{
			Body: &waE2E.InteractiveMessage_Body{
				Text: proto.String(body),
			},
			InteractiveMessage: &waE2E.InteractiveMessage_NativeFlowMessage_{
				NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
					Buttons: buttons,
				},
			},
		}

		if data.Footer != "" {
			interactive.Footer = &waE2E.InteractiveMessage_Footer{
				Text: proto.String(data.Footer),
			}
		}

		// Optional media header. A URL the caller asked for has to come back as
		// that media: a 404 page or a WebP labeled JPEG used to be sent anyway.
		if data.ImageUrl != "" {
			fileData, ferr := fetchRemoteMedia(data.ImageUrl)
			if ferr != nil {
				return nil, ferr
			}
			fileData, mimeType, ferr := stillImage(fileData)
			if ferr != nil {
				return nil, ferr
			}
			uploaded, upErr := s.upload(context.Background(), client, fileData, whatsmeow.MediaImage)
			if upErr != nil {
				return nil, upErr
			}
			interactive.Header = &waE2E.InteractiveMessage_Header{
				HasMediaAttachment: proto.Bool(true),
				Media: func() *waE2E.InteractiveMessage_Header_ImageMessage {
					img := &waE2E.ImageMessage{
						URL:           proto.String(uploaded.URL),
						DirectPath:    proto.String(uploaded.DirectPath),
						MediaKey:      uploaded.MediaKey,
						Mimetype:      proto.String(mimeType),
						FileEncSHA256: uploaded.FileEncSHA256,
						FileSHA256:    uploaded.FileSHA256,
						FileLength:    proto.Uint64(uint64(len(fileData))),
						JPEGThumbnail: makeJPEGThumbnail(fileData, 72),
					}
					applyImageDims(img, fileData)
					return &waE2E.InteractiveMessage_Header_ImageMessage{ImageMessage: img}
				}(),
			}
		} else if data.VideoUrl != "" {
			fileData, ferr := fetchRemoteMedia(data.VideoUrl)
			if ferr != nil {
				return nil, ferr
			}
			fileData, mimeType, ferr := videoMP4(fileData)
			if ferr != nil {
				return nil, ferr
			}
			uploaded, upErr := s.upload(context.Background(), client, fileData, whatsmeow.MediaVideo)
			if upErr != nil {
				return nil, upErr
			}
			interactive.Header = &waE2E.InteractiveMessage_Header{
				HasMediaAttachment: proto.Bool(true),
				Media: &waE2E.InteractiveMessage_Header_VideoMessage{
					VideoMessage: &waE2E.VideoMessage{
						URL:           proto.String(uploaded.URL),
						DirectPath:    proto.String(uploaded.DirectPath),
						MediaKey:      uploaded.MediaKey,
						Mimetype:      proto.String(mimeType),
						FileEncSHA256: uploaded.FileEncSHA256,
						FileSHA256:    uploaded.FileSHA256,
						FileLength:    proto.Uint64(uint64(len(fileData))),
					},
				},
			}
		}

		msg = &waE2E.Message{
			InteractiveMessage: interactive,
		}
		msgType = "InteractiveMessage"
	}

	// Relay <biz>/<bot> nodes in the shape the official clients emit.
	//
	//   interactive buttons: <biz actual_actors="2" host_storage="2" privacy_mode_ts="...">
	//                          <interactive type="native_flow" v="1"><native_flow v="2" name="mixed"/></interactive>
	//                        </biz>
	//   PIX (payment_info):  <biz actual_actors="2" host_storage="2" privacy_mode_ts="..." native_flow_name="payment_info"/>
	//
	// Payment flows use a FLAT native_flow_name attribute on <biz>, not a nested
	// <interactive> child — using the nested form is what made the PIX card fail
	// to load. Private chats also send <bot biz_bot="1"/> BEFORE the biz node.
	var bizNodes []waBinary.Node
	if hasPix {
		bizAttrs := waBinary.Attrs{
			"actual_actors":    "2",
			"host_storage":     "2",
			"privacy_mode_ts":  strconv.FormatInt(time.Now().Unix()-privacyModeTSOffset, 10),
			"native_flow_name": "payment_info",
		}
		if !strings.Contains(data.Number, "@g.us") {
			bizNodes = append(bizNodes, waBinary.Node{
				Tag:   "bot",
				Attrs: waBinary.Attrs{"biz_bot": "1"},
			})
		}
		bizNodes = append(bizNodes, waBinary.Node{Tag: "biz", Attrs: bizAttrs})
	} else {
		// Relay node for reply/CTA buttons, matching the reference that renders:
		//   <biz actual_actors="2" host_storage="2" privacy_mode_ts="...">
		//     <interactive type="native_flow" v="1"><native_flow v="9" name="mixed"/></interactive>
		//     <quality_control source_type="third_party"/>
		//   </biz>
		// The three <biz> attributes and the v="9" flow name were missing before.
		mixedBiz := waBinary.Node{
			Tag: "biz",
			Attrs: waBinary.Attrs{
				"actual_actors":   "2",
				"host_storage":    "2",
				"privacy_mode_ts": strconv.FormatInt(time.Now().Unix()-privacyModeTSOffset, 10),
			},
			Content: []waBinary.Node{
				{
					Tag:     "interactive",
					Attrs:   waBinary.Attrs{"type": "native_flow", "v": "1"},
					Content: []waBinary.Node{{Tag: "native_flow", Attrs: waBinary.Attrs{"v": "9", "name": "mixed"}}},
				},
				{Tag: "quality_control", Attrs: waBinary.Attrs{"source_type": "third_party"}},
			},
		}
		if !strings.Contains(data.Number, "@g.us") {
			bizNodes = append(bizNodes, waBinary.Node{
				Tag:   "bot",
				Attrs: waBinary.Attrs{"biz_bot": "1"},
			})
		}
		bizNodes = append(bizNodes, mixedBiz)
	}

	// Route through centralized SendMessage for ContextInfo, webhooks, quotes, mentions.
	message, err := s.SendMessage(instance, msg, msgType, &SendDataStruct{
		Id:              data.Id,
		Number:          data.Number,
		Delay:           data.Delay,
		MentionAll:      data.MentionAll,
		MentionedJID:    data.MentionedJID,
		FormatJid:       data.FormatJid,
		Quoted:          data.Quoted,
		AdditionalNodes: &bizNodes,
	})
	if err != nil {
		s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error sending button message: %v", instance.Id, err)
		return nil, err
	}

	return message, nil
}

// makeJPEGThumbnail decodes raw image bytes and produces a small JPEG
// thumbnail suitable for the JPEGThumbnail field of WhatsApp media messages.
// The thumbnail keeps the original aspect ratio and is capped at maxWidth
// pixels wide. It returns nil if the image cannot be decoded so callers can
// fall back to sending the message without a preview thumbnail.
func makeJPEGThumbnail(fileData []byte, maxWidth int) []byte {
	if maxWidth < 1 {
		maxWidth = 72
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(fileData))
	if err != nil || localmedia.ValidateImageDimensions(cfg.Width, cfg.Height) != nil {
		return nil
	}

	img, _, err := image.Decode(bytes.NewReader(fileData))
	if err != nil {
		return nil
	}

	bounds := img.Bounds()
	srcWidth := bounds.Dx()
	srcHeight := bounds.Dy()
	if srcWidth < 1 || srcHeight < 1 {
		return nil
	}

	thumbWidth := maxWidth
	if srcWidth < thumbWidth {
		thumbWidth = srcWidth
	}
	thumbHeight := int(float64(srcHeight) * float64(thumbWidth) / float64(srcWidth))
	if thumbHeight < 1 {
		thumbHeight = 1
	}

	thumbImg := image.NewRGBA(image.Rect(0, 0, thumbWidth, thumbHeight))
	// ApproxBiLinear is a resampling scaler from x/image/draw: it is both much
	// faster than At()/Set() per pixel and gives a better-looking thumbnail.
	draw.ApproxBiLinear.Scale(thumbImg, thumbImg.Bounds(), img, bounds, draw.Over, nil)

	var thumbBuf bytes.Buffer
	if err := jpeg.Encode(&thumbBuf, thumbImg, &jpeg.Options{Quality: 50}); err != nil {
		return nil
	}
	return thumbBuf.Bytes()
}

// makePDFThumbnail rasterizes the first page of a PDF into a JPEG thumbnail
// using the external "pdftoppm" tool (poppler-utils). It returns nil when
// pdftoppm is not installed or rasterization fails, so callers can gracefully
// send the document without a preview instead of failing the request.
func makePDFThumbnail(fileData []byte, maxWidth int) []byte {
	if pdftoppmBin == "" {
		return nil
	}

	scaleWidth := maxWidth
	if scaleWidth < 1 {
		scaleWidth = 72
	}

	// Render only the first page to a PNG on stdout, scaled to scaleWidth.
	// "-scale-to-y -1" keeps the original aspect ratio.
	cmd, cancel := mediaCommand(mediaThumbnailTimeout, pdftoppmBin,
		"-png",
		"-f", "1",
		"-l", "1",
		"-singlefile",
		"-scale-to-x", strconv.Itoa(scaleWidth),
		"-scale-to-y", "-1",
	)
	defer cancel()
	cmd.Stdin = bytes.NewReader(fileData)

	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil
	}
	if out.Len() == 0 {
		return nil
	}

	// Re-encode the rendered PNG as a JPEG thumbnail for consistency with images.
	return makeJPEGThumbnail(out.Bytes(), maxWidth)
}

// imageDimensions returns the pixel dimensions of an encoded image.
//
// WhatsApp uses ImageMessage.width/height to size the bubble's placeholder
// before the media is downloaded; leaving them unset makes every image show as
// a square until it loads. DecodeConfig only reads the header, so it is cheap.
func imageDimensions(fileData []byte) (uint32, uint32, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(fileData))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, false
	}
	return uint32(cfg.Width), uint32(cfg.Height), true
}

// isGIF reports whether the bytes start with a GIF87a/GIF89a signature.
func isGIF(data []byte) bool {
	if len(data) < 6 {
		return false
	}
	return string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"
}

// gifRequested reports whether the caller wants the media treated as a GIF
// (`type: "gif"`, the gifPlayback flag, a GIF mime, or GIF magic bytes).
func gifRequested(data *MediaStruct, fileData []byte, mimeType string) bool {
	return data.Type == "gif" || data.GifPlayback || mimeType == "image/gif" || isGIF(fileData)
}

// convertGifToMP4 transcodes an animated GIF into a silent H.264 MP4 so it can
// be sent as a WhatsApp VideoMessage with gifPlayback=true (an autoplaying,
// looping animation without controls). WhatsApp does not accept a raw GIF as
// video. Returns an error when ffmpeg is unavailable or the file is unusable.
// withTempBytes writes data to a temp file matching pattern, runs fn with
// its path, and removes the file afterwards. probeVideo and makeVideoThumbnail
// need a seekable input file (a pipe does not work for MP4/MOV); errors from
// creating or writing the file are returned as-is.
func withTempBytes(pattern string, data []byte, fn func(path string) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	release, err := acquireMedia(ctx)
	if err != nil {
		return err
	}
	defer release()
	tmp, err := localmedia.CreateTempPattern(pattern)
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	return fn(tmp.Name())
}

func convertGifToMP4(fileData []byte) ([]byte, error) {
	if ffmpegBin == "" {
		return nil, fmt.Errorf("ffmpeg is required to convert GIF but was not found")
	}

	// The MP4 muxer needs a seekable output, so write to a temp file rather than
	// piping to stdout ("muxer does not support non seekable output").
	var mp4 []byte
	err := withTempBytes("wamux-gif-in-*", fileData, func(inPath string) error {
		out, err := localmedia.CreateTempPattern("wamux-gif-out-*.mp4")
		if err != nil {
			return err
		}
		defer os.Remove(out.Name())
		outName := out.Name()
		out.Close()

		// yuv420p + even dimensions keep every decoder happy; -an drops audio.
		// -y is required because the output temp file already exists (ffmpeg would
		// otherwise refuse to overwrite it non-interactively and exit without output).
		cmd, cancel := mediaCommand(mediaConvertTimeout, ffmpegBin,
			"-v", "error",
			"-y",
			"-i", inPath,
			"-c:v", "libx264",
			"-preset", "veryfast",
			"-crf", "23",
			"-movflags", "+faststart",
			"-pix_fmt", "yuv420p",
			"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2",
			"-an",
			outName,
		)
		defer cancel()
		if outb, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("failed to transcode GIF to video: %s", strings.TrimSpace(string(outb)))
		}

		data, err := os.ReadFile(outName)
		if err != nil || len(data) == 0 {
			return fmt.Errorf("failed to transcode GIF to video")
		}
		mp4 = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	return mp4, nil
}

// applyImageDims copies decoded pixel dimensions onto an ImageMessage so the
// client can size the placeholder correctly. No-op when the bytes are not a
// decodable image.
func applyImageDims(img *waE2E.ImageMessage, fileData []byte) {
	if w, h, ok := imageDimensions(fileData); ok {
		img.Width, img.Height = proto.Uint32(w), proto.Uint32(h)
	}
}

// videoMetadata describes an encoded video: pixel dimensions, duration and a
// JPEG frame used as the bubble preview. It shells out to ffprobe/ffmpeg (both
// present in the runtime image) and returns ok=false when they are unavailable
// or fail, so the caller still sends the video without dimensions.
type videoMetadata struct {
	Width   uint32
	Height  uint32
	Seconds uint32
}

func probeVideo(fileData []byte) (videoMetadata, bool) {
	if ffprobeBin == "" {
		return videoMetadata{}, false
	}

	// MP4/MOV need a seekable input (the moov atom may be at the end), so a
	// pipe does not work: write to a temp file and probe that.
	var meta videoMetadata
	var ok bool
	if err := withTempBytes("wamux-probe-*", fileData, func(path string) error {
		meta, ok = probeVideoFile(path)
		return nil
	}); err != nil {
		return videoMetadata{}, false
	}
	return meta, ok
}

// probeVideoFile reads a video's size and length from a file on disk.
func probeVideoFile(path string) (videoMetadata, bool) {
	if ffprobeBin == "" {
		return videoMetadata{}, false
	}

	cmd, cancel := mediaCommand(mediaThumbnailTimeout, ffprobeBin,
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=width,height:format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		path,
	)
	defer cancel()
	out, err := cmd.Output()
	if err != nil {
		return videoMetadata{}, false
	}

	// Output is one value per line: width, height, duration (seconds, may be
	// float). Order follows the -show_entries request and is stable in practice,
	// but parse by position defensively.
	lines := strings.Fields(strings.TrimSpace(string(out)))
	if len(lines) < 2 {
		return videoMetadata{}, false
	}

	w, errW := strconv.ParseUint(lines[0], 10, 32)
	h, errH := strconv.ParseUint(lines[1], 10, 32)
	if errW != nil || errH != nil || w == 0 || h == 0 {
		return videoMetadata{}, false
	}

	meta := videoMetadata{Width: uint32(w), Height: uint32(h)}
	if len(lines) >= 3 {
		if secs, err := strconv.ParseFloat(lines[2], 64); err == nil && secs > 0 {
			meta.Seconds = uint32(secs)
		}
	}
	return meta, true
}

// makeVideoThumbnail extracts the first frame of a video as a small JPEG. It
// returns nil when ffmpeg is missing or extraction fails.
func makeVideoThumbnail(fileData []byte, maxWidth int) []byte {
	if ffmpegBin == "" {
		return nil
	}
	if maxWidth < 1 {
		maxWidth = 72
	}

	// Same seekability requirement as probeVideo.
	var thumb []byte
	if err := withTempBytes("wamux-vthumb-*", fileData, func(path string) error {
		thumb = videoThumbnailFromFile(path, maxWidth)
		return nil
	}); err != nil {
		return nil
	}
	return thumb
}

// videoThumbnailFromFile grabs a preview frame from a file on disk.
func videoThumbnailFromFile(path string, maxWidth int) []byte {
	if ffmpegBin == "" {
		return nil
	}

	// -frames:v 1 grabs a single frame; scale keeps the aspect ratio.
	cmd, cancel := mediaCommand(mediaThumbnailTimeout, ffmpegBin,
		"-v", "error",
		"-i", path,
		"-frames:v", "1",
		"-vf", fmt.Sprintf("scale=%d:-1", maxWidth),
		"-f", "mjpeg",
		"pipe:1",
	)
	defer cancel()

	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil || out.Len() == 0 {
		return nil
	}
	return out.Bytes()
}

// contextInfoFor returns the ContextInfo of the message's content type, so
// contextual fields (expiration, etc.) can be set centrally.
func contextInfoFor(msg *waE2E.Message, messageType string) *waE2E.ContextInfo {
	if msg == nil {
		return nil
	}
	if inner := message_content.AudioStickerInner(msg); inner != nil {
		return contextInfoFor(inner, messageType)
	}
	switch messageType {
	case "ExtendedTextMessage":
		return msg.GetExtendedTextMessage().GetContextInfo()
	case "ImageMessage":
		return msg.GetImageMessage().GetContextInfo()
	case "VideoMessage":
		return msg.GetVideoMessage().GetContextInfo()
	case "PtvMessage":
		return msg.GetPtvMessage().GetContextInfo()
	case "AudioMessage":
		return msg.GetAudioMessage().GetContextInfo()
	case "DocumentMessage":
		if ctx := msg.GetDocumentMessage().GetContextInfo(); ctx != nil {
			return ctx
		}
		return msg.GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage().GetContextInfo()
	case "PollCreationMessage":
		return msg.GetPollCreationMessage().GetContextInfo()
	case "StickerMessage":
		return msg.GetStickerMessage().GetContextInfo()
	case "LocationMessage":
		return msg.GetLocationMessage().GetContextInfo()
	case "ContactMessage":
		return msg.GetContactMessage().GetContextInfo()
	case "ContactsArrayMessage":
		return msg.GetContactsArrayMessage().GetContextInfo()
	case "InteractiveMessage":
		if ctx := msg.GetInteractiveMessage().GetContextInfo(); ctx != nil {
			return ctx
		}
		return msg.GetViewOnceMessage().GetMessage().GetInteractiveMessage().GetContextInfo()
	case "ListMessage":
		return msg.GetListMessage().GetContextInfo()
	case "ButtonsMessage":
		if ctx := msg.GetButtonsMessage().GetContextInfo(); ctx != nil {
			return ctx
		}
		return msg.GetDocumentWithCaptionMessage().GetMessage().GetButtonsMessage().GetContextInfo()
	case "ProductMessage":
		return msg.GetProductMessage().GetContextInfo()
	case "EventMessage":
		return msg.GetEventMessage().GetContextInfo()
	}
	return nil
}

// getGroupInfoCached resolves group metadata for a send, reusing a recent
// result. A group MentionAll send used to fetch it twice (once for the
// disappearing timer, once for participants) and every send to the same group
// paid the round trip again.
func (s *sendService) getGroupInfoCached(instanceId string, recipient types.JID) (*types.GroupInfo, error) {
	key := instanceId + "|" + recipient.String()
	if s.groupInfoCache != nil {
		if v, ok := s.groupInfoCache.Get(key); ok {
			if info, ok := v.(*types.GroupInfo); ok {
				return info, nil
			}
		}
	}

	client := s.clientPointer.Get(instanceId)
	if client == nil {
		return nil, fmt.Errorf("client not found for instance %s", instanceId)
	}
	info, err := s.groupInfo(context.Background(), client, recipient)
	if err != nil {
		return nil, err
	}
	if s.groupInfoCache != nil {
		s.groupInfoCache.Set(key, info, cache.DefaultExpiration)
	}
	return info, nil
}

// applyChatEphemeral stamps the chat's disappearing-messages timer onto an
// outgoing message, so the recipient does not warn that it will not disappear.
// The timer is read from the per-chat cache (populated from timer-change
// notifications and received ephemeral messages); for groups it is read once
// from the group metadata when the cache does not know it yet.
func (s *sendService) applyChatEphemeral(instance *instance_model.Instance, recipient types.JID, msg *waE2E.Message, messageType string) {
	client := s.clientPointer.Get(instance.Id)

	seconds, known := whatsmeow_service.GetCachedChatEphemeral(instance.Id, recipient)

	// A chat can be addressed by either its phone-number JID or its LID. The
	// timer may have been recorded under the other form, so try it too.
	if !known && client != nil && client.Store != nil && client.Store.LIDs != nil {
		var alt types.JID
		var err error
		switch recipient.Server {
		case types.HiddenUserServer:
			alt, err = client.Store.LIDs.GetPNForLID(context.Background(), recipient)
		case types.DefaultUserServer:
			alt, err = client.Store.LIDs.GetLIDForPN(context.Background(), recipient)
		}
		if err == nil && !alt.IsEmpty() {
			seconds, known = whatsmeow_service.GetCachedChatEphemeral(instance.Id, alt)
		}
	}

	// Groups carry the timer in their metadata; read it once and cache it.
	if !known && recipient.Server == types.GroupServer && client != nil {
		if info, err := s.getGroupInfoCached(instance.Id, recipient); err == nil && info != nil {
			seconds = info.DisappearingTimer
			whatsmeow_service.SetCachedChatEphemeral(instance.Id, recipient, seconds)
			known = true
		}
	}

	if !known || seconds == 0 {
		return
	}
	ctx := contextInfoFor(msg, messageType)
	if ctx == nil {
		return
	}
	ctx.Expiration = proto.Uint32(seconds)
	ctx.EphemeralSettingTimestamp = proto.Int64(time.Now().Unix())
}

// applyVideoMeta copies probed dimensions/duration and the preview frame onto a
// VideoMessage when they are available.
func applyVideoMeta(vid *waE2E.VideoMessage, meta videoMetadata, ok bool, thumb []byte) {
	if ok {
		if meta.Width > 0 && meta.Height > 0 {
			vid.Width, vid.Height = proto.Uint32(meta.Width), proto.Uint32(meta.Height)
		}
		if meta.Seconds > 0 {
			vid.Seconds = proto.Uint32(meta.Seconds)
		}
	}
	if len(thumb) > 0 {
		vid.JPEGThumbnail = thumb
	}
}

// fetchLinkThumbnail downloads an og:image and returns a small JPEG thumbnail
// plus its pixel dimensions. It returns nil when the download fails, the response
// is not a 2xx, or the payload cannot be decoded as an image — the caller then
// sends the link without a preview rather than failing the request.
func fetchLinkThumbnail(rawURL string) ([]byte, uint32, uint32) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, 0
	}
	req.Header.Set("User-Agent", outboundUserAgent)
	resp, err := mediaHTTPClient.Do(req)
	if err != nil {
		return nil, 0, 0
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, 0, 0
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil || len(raw) == 0 {
		return nil, 0, 0
	}

	jpegThumb := makeJPEGThumbnail(raw, 300)
	if len(jpegThumb) == 0 {
		return nil, 0, 0
	}

	w, h, ok := imageDimensions(jpegThumb)
	if !ok {
		return jpegThumb, 0, 0
	}
	return jpegThumb, w, h
}

func sectionsToString(data *ListStruct) (string, error) {
	type row struct {
		Header      string `json:"header"`
		Title       string `json:"title"`
		Description string `json:"description"`
		ID          string `json:"id"`
	}

	type listSection struct {
		Title          string `json:"title"`
		HighlightLabel string `json:"highlight_label"`
		Rows           []row  `json:"rows"`
	}

	type list struct {
		Title    string        `json:"title"`
		Sections []listSection `json:"sections"`
	}

	sections := []listSection{}

	for _, s := range data.Sections {
		sectionTitle := s.Title
		if sectionTitle == "" {
			sectionTitle = " "
		}
		rows := []row{}

		for _, r := range s.Rows {
			rowTitle := r.Title
			if rowTitle == "" {
				rowTitle = " "
			}
			rowDesc := r.Description
			if rowDesc == "" {
				rowDesc = " "
			}
			rowId := r.RowId
			if rowId == "" {
				rowId = fmt.Sprintf("row_%d", len(rows))
			}
			rows = append(rows, row{
				Header:      rowTitle,
				Title:       rowTitle,
				Description: rowDesc,
				ID:          rowId,
			})
		}

		section := listSection{
			Title:          sectionTitle,
			HighlightLabel: "",
			Rows:           rows,
		}

		sections = append(sections, section)
	}

	buttonText := data.ButtonText
	if buttonText == "" {
		buttonText = "Ver Menu"
	}

	listData := list{
		Title:    buttonText,
		Sections: sections,
	}

	jsonData, err := json.Marshal(listData)
	if err != nil {
		return "", err
	}

	return string(jsonData), nil
}

func (s *sendService) SendList(data *ListStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	// Lists are sent as a modern interactive message carrying a `single_select`
	// native-flow button.
	//
	// The legacy top-level `listMessage` is silently dropped by the current
	// WhatsApp server: /send/list returns success (and a message id) but the
	// message is never delivered — no receipt ever arrives, and nothing shows on
	// Web or mobile. The interactive container is the same one the reply/CTA/PIX
	// messages use, all of which are delivered.
	paramsJSON, err := sectionsToString(data)
	if err != nil {
		return nil, err
	}

	buttons := []*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{{
		Name:             proto.String("single_select"),
		ButtonParamsJSON: proto.String(paramsJSON),
	}}

	interactive := &waE2E.InteractiveMessage{
		Body: &waE2E.InteractiveMessage_Body{Text: proto.String(data.Description)},
		InteractiveMessage: &waE2E.InteractiveMessage_NativeFlowMessage_{
			NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
				Buttons: buttons,
			},
		},
	}
	if data.Title != "" {
		interactive.Header = &waE2E.InteractiveMessage_Header{Title: proto.String(data.Title)}
	}
	if data.FooterText != "" {
		interactive.Footer = &waE2E.InteractiveMessage_Footer{Text: proto.String(data.FooterText)}
	}

	msg := &waE2E.Message{InteractiveMessage: interactive}

	// Relay node: same shape as the delivered reply/CTA buttons.
	nativeFlowNode := waBinary.Node{
		Tag:   "native_flow",
		Attrs: waBinary.Attrs{"v": "2", "name": "mixed"},
	}
	listBizNodes := []waBinary.Node{{
		Tag: "biz",
		Content: []waBinary.Node{{
			Tag:     "interactive",
			Attrs:   waBinary.Attrs{"type": "native_flow", "v": "1"},
			Content: []waBinary.Node{nativeFlowNode},
		}},
	}}
	if !strings.Contains(data.Number, "@g.us") {
		listBizNodes = append(listBizNodes, waBinary.Node{
			Tag:   "bot",
			Attrs: waBinary.Attrs{"biz_bot": "1"},
		})
	}

	message, err := s.SendMessage(instance, msg, "InteractiveMessage", &SendDataStruct{
		Id:              data.Id,
		Number:          data.Number,
		Delay:           data.Delay,
		MentionAll:      data.MentionAll,
		MentionedJID:    data.MentionedJID,
		FormatJid:       data.FormatJid,
		Quoted:          data.Quoted,
		AdditionalNodes: &listBizNodes,
	})
	if err != nil {
		s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error sending list: %v", instance.Id, err)
		return nil, err
	}

	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] List sent to %s", instance.Id, data.Number)
	return message, nil
}

// contextInfoSlot returns a pointer to the ContextInfo field of the message
// part named by messageType, unwrapping the DocumentWithCaption container for
// the types that can live inside it. known reports whether messageType is a
// ContextInfo-carrying type at all; the slot is nil when the concrete part is
// absent from msg. It is the one mapping the quoted, unquoted and forwarding
// paths in SendMessage share; contextInfoFor (ephemeral stamping) keeps its
// own unwrapping, which also handles the ViewOnce container.
func contextInfoSlot(msg *waE2E.Message, messageType string) (slot **waE2E.ContextInfo, known bool) {
	if inner := message_content.AudioStickerInner(msg); inner != nil {
		return contextInfoSlot(inner, messageType)
	}
	switch messageType {
	case "ExtendedTextMessage":
		if m := msg.GetExtendedTextMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "ImageMessage":
		if m := msg.GetImageMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "VideoMessage":
		if m := msg.GetVideoMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "PtvMessage":
		if m := msg.GetPtvMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "AudioMessage":
		if m := msg.GetAudioMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "DocumentMessage":
		if m := msg.GetDocumentMessage(); m != nil {
			return &m.ContextInfo, true
		}
		if m := msg.GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "PollCreationMessage":
		if m := msg.GetPollCreationMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "PollUpdateMessage":
		// Poll votes have no ContextInfo field of their own; the message type
		// is still valid for SendMessage without a quote/mention slot.
		return nil, true
	case "StickerMessage":
		if m := msg.GetStickerMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "LocationMessage":
		if m := msg.GetLocationMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "ContactMessage":
		if m := msg.GetContactMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "ContactsArrayMessage":
		if m := msg.GetContactsArrayMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "InteractiveMessage":
		if m := msg.GetInteractiveMessage(); m != nil {
			return &m.ContextInfo, true
		}
		if m := msg.GetDocumentWithCaptionMessage().GetMessage().GetInteractiveMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "ListMessage":
		if m := msg.GetListMessage(); m != nil {
			return &m.ContextInfo, true
		}
		if m := msg.GetDocumentWithCaptionMessage().GetMessage().GetListMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "ButtonsMessage":
		if m := msg.GetButtonsMessage(); m != nil {
			return &m.ContextInfo, true
		}
		if m := msg.GetDocumentWithCaptionMessage().GetMessage().GetButtonsMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "ProductMessage":
		if m := msg.GetProductMessage(); m != nil {
			return &m.ContextInfo, true
		}
	case "EventMessage":
		if m := msg.GetEventMessage(); m != nil {
			return &m.ContextInfo, true
		}
	default:
		return nil, false
	}
	return nil, true
}

const maxPacingMs = 60_000

// effectivePacing resolves the per-instance send pacing: instance fields win
// when positive, otherwise the deployment defaults apply. Values are clamped
// to [0, maxPacingMs].
func (s *sendService) effectivePacing(instance *instance_model.Instance) (baseMs, jitterMs int) {
	baseMs, jitterMs = instance.SendDelayMs, instance.SendJitterMs
	if s.config != nil {
		if baseMs == 0 {
			baseMs = s.config.SendDelayMs
		}
		if jitterMs == 0 {
			jitterMs = s.config.SendJitterMs
		}
	}
	if baseMs < 0 {
		baseMs = 0
	}
	if jitterMs < 0 {
		jitterMs = 0
	}
	if baseMs > maxPacingMs {
		baseMs = maxPacingMs
	}
	if jitterMs > maxPacingMs {
		jitterMs = maxPacingMs
	}
	return baseMs, jitterMs
}

// pacingSlot reserves the next send slot: previous slot plus base delay and
// a uniform jitter in [0, jitter]. An idle instance (slot in the past) sends
// immediately. now and rand01 are parameters for testing.
func pacingSlot(last time.Time, now time.Time, baseMs, jitterMs int, rand01 func() float64) (wait time.Duration, slot time.Time) {
	slot = last.Add(time.Duration(baseMs) * time.Millisecond)
	if jitterMs > 0 {
		slot = slot.Add(time.Duration(rand01()*float64(jitterMs)) * time.Millisecond)
	}
	if slot.Before(now) {
		return 0, now
	}
	return slot.Sub(now), slot
}

func (s *sendService) paceInstanceContext(ctx context.Context, instance *instance_model.Instance) error {
	baseMs, jitterMs := s.effectivePacing(instance)
	if baseMs == 0 && jitterMs == 0 {
		return nil
	}
	s.paceMu.Lock()
	if s.lastSendAt == nil {
		s.lastSendAt = make(map[string]time.Time)
	}
	wait, slot := pacingSlot(s.lastSendAt[instance.Id], time.Now(), baseMs, jitterMs, rand.Float64)
	s.lastSendAt[instance.Id] = slot
	s.paceMu.Unlock()
	if wait > 0 {
		return sleepWithContext(ctx, wait)
	}
	return nil
}

func (s *sendService) SendMessage(instance *instance_model.Instance, msg *waE2E.Message, messageType string, data *SendDataStruct) (*MessageSendStruct, error) {
	ctx, cancel := s.newSendContext()
	defer cancel()
	return s.sendMessageContext(ctx, instance, msg, messageType, data)
}

func (s *sendService) sendMessageContext(ctx context.Context, instance *instance_model.Instance, msg *waE2E.Message, messageType string, data *SendDataStruct) (result *MessageSendStruct, err error) {
	start := time.Now()
	// Report the outcome once, on every return path, without touching each one.
	defer func() {
		if s.observer != nil {
			s.observer.ObserveSend(time.Since(start), err)
		}
	}()
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("send aborted before starting: %w", err)
	}

	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] SendMessage called for number: %s, type: %s", instance.Id, data.Number, messageType)

	recipient, err := s.validateAndCheckUserExistsContext(ctx, data.Number, data.FormatJid, &data.Quoted.MessageID, &data.Quoted.Participant, instance)
	if err != nil {
		s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields or user check: %v", instance.Id, err)
		return nil, err
	}

	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Recipient validated: %s (Server: %s)", instance.Id, recipient.String(), recipient.Server)

	var message string
	if data.Id == "" {
		if client := s.currentClient(instance.Id); client != nil {
			message = client.GenerateMessageID()
		} else {
			//nolint:staticcheck // fallback when no client is attached yet; deliverWithContext reconnects and preserves this ID
			message = string(whatsmeow.GenerateMessageID())
		}
	} else {
		message = data.Id
	}

	if data.Delay > 0 {
		media := ""
		if messageType == "AudioMessage" {
			media = "audio"
		}

		client := s.currentClient(instance.Id)
		err := s.chatPresence(ctx, client, recipient, types.ChatPresence("composing"), types.ChatPresenceMedia(media))
		if err != nil {
			return nil, err
		}

		delay := time.Duration(data.Delay) * time.Millisecond
		if delay > maxSendDelay {
			delay = maxSendDelay
		}
		if err := sleepWithContext(ctx, delay); err != nil {
			return nil, fmt.Errorf("send aborted during delay: %w", err)
		}

		// The client may have been replaced by a reconnect during the delay.
		if current := s.currentClient(instance.Id); current != nil {
			client = current
		}
		err = s.chatPresence(ctx, client, recipient, types.ChatPresence("paused"), types.ChatPresenceMedia(media))
		if err != nil {
			return nil, err
		}
	}

	if err := s.paceInstanceContext(ctx, instance); err != nil {
		return nil, fmt.Errorf("send aborted during pacing: %w", err)
	}

	isMedia := false

	if data.Quoted.MessageID != "" {
		slot, known := contextInfoSlot(msg, messageType)
		if !known {
			return nil, fmt.Errorf("invalid messageType: %s", messageType)
		}
		if slot != nil {
			*slot = &waE2E.ContextInfo{
				StanzaID:      proto.String(data.Quoted.MessageID),
				Participant:   proto.String(data.Quoted.Participant),
				QuotedMessage: quotedMessageContent(data.Quoted.Message),
			}
		}
		switch messageType {
		case "ImageMessage", "VideoMessage", "PtvMessage", "AudioMessage", "DocumentMessage", "StickerMessage":
			isMedia = true
		}
	} else {
		switch messageType {
		case "InteractiveMessage", "ListMessage", "ButtonsMessage":
			// ContextInfo already set in SendCarousel/SendButton/SendList
		default:
			slot, known := contextInfoSlot(msg, messageType)
			if !known {
				return nil, fmt.Errorf("invalid messageType: %s", messageType)
			}
			if slot != nil {
				*slot = &waE2E.ContextInfo{}
			}
		}
		switch messageType {
		case "ImageMessage", "VideoMessage", "PtvMessage", "AudioMessage", "DocumentMessage":
			isMedia = true
		}
	}

	// Apply ForwardingScore to whichever ContextInfo was set above.
	// WhatsApp renders "Encaminhada" when ContextInfo.ForwardingScore > 0.
	if data.ForwardingScore != nil && *data.ForwardingScore > 0 {
		if slot, known := contextInfoSlot(msg, messageType); known && slot != nil && *slot != nil {
			(*slot).ForwardingScore = data.ForwardingScore
			(*slot).IsForwarded = proto.Bool(true)
		}
	}

	// A media message that belongs to an album carries the album container's
	// key and its position. WhatsApp clients use this association to render the
	// items as one album instead of separate bubbles.
	if data.AlbumParentKey != nil {
		if msg.MessageContextInfo == nil {
			msg.MessageContextInfo = &waE2E.MessageContextInfo{}
		}
		association := &waE2E.MessageAssociation{
			AssociationType:  waE2E.MessageAssociation_MEDIA_ALBUM.Enum(),
			ParentMessageKey: data.AlbumParentKey,
		}
		if data.AlbumIndex != nil {
			association.MessageIndex = data.AlbumIndex
		}
		msg.MessageContextInfo.MessageAssociation = association
	}

	isGroup := strings.Contains(data.Number, "@g.us")
	isNewsletter := strings.Contains(data.Number, "@newsletter")

	// Only try to get participants for actual groups, not newsletters
	if isGroup && !isNewsletter {
		var mentionedJIDs []string
		ownUser := ""
		if own := s.clientPointer.Get(instance.Id); own != nil && own.Store != nil && own.Store.ID != nil {
			ownUser = own.Store.ID.User
		}

		// Auto-mentions: "@<number>" tokens already typed in the text or
		// caption tag that participant without an explicit mentionedJid.
		autoNumbers := autoMentionNumbers(mentionText(msg, messageType))

		var groupInfo *types.GroupInfo
		loadGroup := func() error {
			if groupInfo != nil {
				return nil
			}
			info, err := s.getGroupInfoCached(instance.Id, recipient)
			if err != nil {
				return err
			}
			groupInfo = info
			return nil
		}

		if data.MentionAll {
			if err := loadGroup(); err != nil {
				return nil, err
			}
			for _, participant := range groupInfo.Participants {
				// "Everyone" is everyone else: the text would tag the sender too.
				if ownUser != "" && participant.PhoneNumber.User == ownUser {
					continue
				}
				mentionedJIDs = append(mentionedJIDs, participantMentionJID(participant))
			}
		}

		mentionedJIDs = append(mentionedJIDs, data.MentionedJID...)

		if len(autoNumbers) > 0 {
			// Best effort: a failed roster lookup must not fail the send,
			// it only loses the automatic tags.
			if err := loadGroup(); err != nil {
				s.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] auto-mentions skipped, group info: %v", instance.Id, err)
			} else {
				mentionedJIDs = append(mentionedJIDs, autoMentionJIDs(groupInfo.Participants, autoNumbers, ownUser)...)
			}
		}

		if len(mentionedJIDs) > 0 {
			// One call with the merged list: the previous two-step form
			// overwrote ContextInfo with the explicit list while the
			// tokens from both accumulated in the text.
			setMessageMentionedJIDs(msg, messageType, dedupeStrings(mentionedJIDs))
		}
	}

	recipient.User = strings.ReplaceAll(recipient.User, "+", "")

	// Carry the chat's disappearing-messages timer on the outgoing message (after
	// its ContextInfo has been built) so the recipient does not warn that the
	// message will not disappear.
	s.applyChatEphemeral(instance, recipient, msg, messageType)

	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Sending message to %s with ID %s", instance.Id, recipient.String(), message)

	// Preparar extra parameters para o envio
	sendExtra := whatsmeow.SendRequestExtra{ID: message}

	// Para newsletters/canais, adicionar o MediaHandle se houver mídia
	if recipient.Server == "newsletter" && data.MediaHandle != "" {
		sendExtra.MediaHandle = data.MediaHandle
		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Newsletter detected, using MediaHandle: %s", instance.Id, data.MediaHandle)
	}

	// Injetar nodes biz/bot customizados (PIX, botões interativos, etc.) no stanza XMPP.
	if data.AdditionalNodes != nil {
		sendExtra.AdditionalNodes = data.AdditionalNodes
	}

	response, err := s.deliverWithContext(ctx, instance.Id, s.clientPointer.Get(instance.Id), recipient, msg, sendExtra)
	if err != nil {
		s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error sending message: %v", instance.Id, err)
		return nil, err
	}

	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Message sent successfully! ServerID: %d", instance.Id, response.ServerID)

	var sender types.JID
	if current := s.currentClient(instance.Id); current != nil && current.Store != nil && current.Store.ID != nil {
		sender = *current.Store.ID
	}
	messageInfo := types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     recipient,
			Sender:   sender,
			IsFromMe: true,
			IsGroup:  isGroup,
		},
		ID:        message,
		Timestamp: time.Now(),
		ServerID:  response.ServerID,
		Type:      messageType,
	}

	messageSent := &MessageSendStruct{
		Info:    messageInfo,
		Message: msg,
		MessageContextInfo: &waE2E.ContextInfo{
			StanzaID:      proto.String(data.Quoted.MessageID),
			Participant:   proto.String(data.Quoted.Participant),
			QuotedMessage: quotedMessageContent(data.Quoted.Message),
		},
		// Keep the attachment bytes (when present) so a local copy can be
		// stored for the manager's history preview.
		MediaData:     data.MediaData,
		AudioData:     data.AudioData,
		AudioMimetype: data.AudioMimetype,
		MediaFile:     data.MediaFile,
		MediaMimetype: detectMessageMimetype(msg),
	}

	postMap := make(map[string]interface{})
	postMap["event"] = "SendMessage"

	// Convertendo o MessageSendStruct para map antes de atribuir
	messageData := make(map[string]interface{})
	messageData["Info"] = messageSent.Info
	// The typed message marshals to exactly the same JSON as a map round trip,
	// so it is assigned directly and only converted to a map when the media
	// base64 has to be injected below. This removes a marshal+unmarshal of the
	// whole message from every non-media send.
	messageData["Message"] = messageSent.Message
	messageData["MessageContextInfo"] = messageSent.MessageContextInfo

	postMap["data"] = messageData
	// streamBase64Source holds outbound media bytes whose base64 is streamed
	// into a spooled JSON payload at dispatch time (instead of an in-memory string).
	var streamBase64Source []byte

	if isMedia && instance.WebhookBase64Enabled(s.config.WebhookFiles) {
		// The media keys go next to the message's own fields, so the message is
		// wrapped rather than converted to a map and back (see sentMediaMessage).
		body := &sentMediaMessage{Message: messageSent.Message}
		messageData["Message"] = body

		img := msg.GetImageMessage()
		audio := msg.GetAudioMessage()
		document := msg.GetDocumentMessage()
		video := msg.GetVideoMessage()
		sticker := msg.GetStickerMessage()

		// Above the limit the event stays small, like an inbound file.
		size := int64(whatsmeow_service.MediaFileLength(msg))
		if data.MediaData != nil {
			size = int64(len(data.MediaData))
		}
		if size > s.config.WebhookBase64MaxBytes {
			body.Base64Omitted = true
		} else {
			// Reuse the bytes the caller already uploaded instead of downloading the
			// media back from WhatsApp (a full round trip plus a second in-memory
			// copy). Stickers are excluded: the payload re-encodes them to PNG below.
			var mediaBytes []byte
			if data.MediaData != nil && sticker == nil {
				mediaBytes = data.MediaData
			} else if img != nil {
				mediaBytes, err = s.clientPointer.Get(instance.Id).Download(context.Background(), img)
			} else if audio != nil {
				mediaBytes, err = s.clientPointer.Get(instance.Id).Download(context.Background(), audio)
			} else if document != nil {
				mediaBytes, err = s.clientPointer.Get(instance.Id).Download(context.Background(), document)
			} else if video != nil {
				mediaBytes, err = s.clientPointer.Get(instance.Id).Download(context.Background(), video)
			} else if sticker != nil {
				mediaBytes, err = s.clientPointer.Get(instance.Id).Download(context.Background(), sticker)

				// Static stickers ride the payload as PNG (the historical
				// shape); animated ones keep their WebP bytes so the
				// animation survives, matching stored history media.
				if err == nil && !sticker.GetIsAnimated() && !isAnimatedWebP(mediaBytes) {
					if cfg, cfgErr := webp.DecodeConfig(bytes.NewReader(mediaBytes)); cfgErr == nil &&
						localmedia.ValidateImageDimensions(cfg.Width, cfg.Height) == nil {
						webpReader := bytes.NewReader(mediaBytes)
						decoded, decErr := webp.Decode(webpReader)
						if decErr == nil {
							var pngBuffer bytes.Buffer
							if encErr := png.Encode(&pngBuffer, decoded); encErr == nil {
								mediaBytes = pngBuffer.Bytes()
							}
						}
					}
				}
			}

			if err == nil {
				placeholder := localmedia.Base64Placeholder
				body.Base64 = &placeholder
				streamBase64Source = mediaBytes
			}
		}
	}

	s.addInstanceIdentity(postMap, instance)

	var queueName string

	if _, ok := postMap["event"]; ok {
		queueName = strings.ToLower(fmt.Sprintf("%s.%s", instance.Id, postMap["event"]))
	}

	values, err := json.Marshal(postMap)
	if err != nil {
		s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to marshal JSON for queue", instance.Id)
		return nil, err
	}

	if streamBase64Source != nil {
		spoolPath, spoolSize, serr := localmedia.SpoolBase64JSON(values, localmedia.Base64Placeholder, bytes.NewReader(streamBase64Source))
		if serr != nil {
			s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to spool streamed webhook payload: %v", instance.Id, serr)
			return nil, serr
		}
		if streamer, ok := s.whatsmeowService.(whatsmeow_service.StreamWebhookService); ok {
			safego.Go("webhook-stream-dispatch", func() { streamer.CallWebhookStream(instance, queueName, spoolPath, spoolSize, values) })
		} else {
			raw, rerr := os.ReadFile(spoolPath)
			_ = os.Remove(spoolPath)
			if rerr != nil {
				return nil, rerr
			}
			safego.Go("webhook-dispatch", func() { s.whatsmeowService.CallWebhook(instance, queueName, raw) })
			if s.config.AmqpGlobalEnabled || s.config.NatsGlobalEnabled {
				safego.Go("global-queue-dispatch", func() { s.whatsmeowService.SendToGlobalQueues(postMap["event"].(string), raw, instance.Id) })
			}
		}
	} else {
		safego.Go("webhook-dispatch", func() { s.whatsmeowService.CallWebhook(instance, queueName, values) })

		if s.config.AmqpGlobalEnabled || s.config.NatsGlobalEnabled {
			safego.Go("global-queue-dispatch", func() { s.whatsmeowService.SendToGlobalQueues(postMap["event"].(string), values, instance.Id) })
		}
	}

	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Message sent to %s", instance.Id, data.Number)
	s.persistSentMessage(instance.Id, messageSent)
	return messageSent, nil
}

// fetchCardMedia downloads a carousel card's image or video. A card still goes out
// without it, so a failure only drops the media. An error page is a failure too:
// uploaded as the file, it would deliver a broken card.
func (s *sendService) SendCarousel(data *CarouselStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	client, err := s.ensureSendClient(instance.Id)
	if err != nil {
		return nil, err
	}

	formatJid := true
	if data.FormatJid != nil {
		formatJid = *data.FormatJid
	}

	var recipient types.JID
	var ok bool
	recipient, ok = utils.ParseJID(data.Number)
	if !ok && formatJid {
		s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return nil, errors.New("invalid phone number")
	} else if !ok && !formatJid {
		recipient = types.JID{
			User:   data.Number,
			Server: types.DefaultUserServer,
		}
	}

	// Build carousel cards
	cards := make([]*waE2E.InteractiveMessage, len(data.Cards))
	messageVersion := int32(1)

	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Building carousel for %s with %d cards", instance.Id, recipient.String(), len(data.Cards))

	for i, card := range data.Cards {
		// Each card MUST have both header and body for carousel to work
		interactiveCard := &waE2E.InteractiveMessage{
			Body: &waE2E.InteractiveMessage_Body{
				Text: proto.String(card.Body.Text),
			},
			Header: &waE2E.InteractiveMessage_Header{
				Title:              proto.String(card.Header.Title),
				Subtitle:           proto.String(card.Header.Subtitle),
				HasMediaAttachment: proto.Bool(false),
			},
		}

		// A card that names media has to carry that media. Skipping a failed
		// download used to send the card with an empty header.
		if card.Header.ImageUrl != "" || card.Header.VideoUrl != "" {
			header := interactiveCard.Header
			var fileData []byte
			var mimeType string
			var uploadType whatsmeow.MediaType
			var ferr error
			if card.Header.ImageUrl != "" {
				fileData, ferr = fetchRemoteMedia(card.Header.ImageUrl)
				if ferr == nil {
					fileData, mimeType, ferr = stillImage(fileData)
				}
				uploadType = whatsmeow.MediaImage
			} else {
				fileData, ferr = fetchRemoteMedia(card.Header.VideoUrl)
				if ferr == nil {
					fileData, mimeType, ferr = videoMP4(fileData)
				}
				uploadType = whatsmeow.MediaVideo
			}
			if ferr != nil {
				return nil, fmt.Errorf("carousel card %d: %w", i, ferr)
			}
			uploaded, err := s.upload(context.Background(), client, fileData, uploadType)
			if err != nil {
				return nil, fmt.Errorf("carousel card %d: %w", i, err)
			}
			header.HasMediaAttachment = proto.Bool(true)
			if uploadType == whatsmeow.MediaImage {
				img := &waE2E.ImageMessage{
					URL:           proto.String(uploaded.URL),
					DirectPath:    proto.String(uploaded.DirectPath),
					MediaKey:      uploaded.MediaKey,
					Mimetype:      proto.String(mimeType),
					FileEncSHA256: uploaded.FileEncSHA256,
					FileSHA256:    uploaded.FileSHA256,
					FileLength:    proto.Uint64(uint64(len(fileData))),
					JPEGThumbnail: makeJPEGThumbnail(fileData, 72),
				}
				applyImageDims(img, fileData)
				header.Media = &waE2E.InteractiveMessage_Header_ImageMessage{ImageMessage: img}
			} else {
				header.Media = &waE2E.InteractiveMessage_Header_VideoMessage{
					VideoMessage: &waE2E.VideoMessage{
						URL:           proto.String(uploaded.URL),
						DirectPath:    proto.String(uploaded.DirectPath),
						MediaKey:      uploaded.MediaKey,
						Mimetype:      proto.String(mimeType),
						FileEncSHA256: uploaded.FileEncSHA256,
						FileSHA256:    uploaded.FileSHA256,
						FileLength:    proto.Uint64(uint64(len(fileData))),
					},
				}
			}
		}

		// Add footer if exists
		if card.Footer != "" {
			interactiveCard.Footer = &waE2E.InteractiveMessage_Footer{
				Text: proto.String(card.Footer),
			}
		}

		// Add buttons if exist
		if len(card.Buttons) > 0 {
			buttons := make([]*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton, len(card.Buttons))
			for j, btn := range card.Buttons {
				buttonType := strings.ToUpper(btn.Type)
				if buttonType == "" {
					buttonType = "REPLY" // Default type
				}

				var buttonName string
				var buttonParams string

				// Build the params as JSON with json.Marshal rather than
				// Sprintf: DisplayText/Id/CopyCode come straight from the
				// request body, and an unescaped quote used to produce malformed
				// JSON (or inject extra fields into the native-flow payload).
				marshalParams := func(v interface{}) {
					b, err := json.Marshal(v)
					if err != nil {
						s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] failed to marshal carousel button params: %v", instance.Id, err)
						buttonParams = "{}"
						return
					}
					buttonParams = string(b)
				}
				switch buttonType {
				case "URL":
					// URL button - opens a link
					buttonName = "cta_url"
					marshalParams(struct {
						DisplayText string `json:"display_text"`
						URL         string `json:"url"`
					}{btn.DisplayText, btn.Id})
				case "CALL":
					// Call button - initiates a phone call
					buttonName = "cta_call"
					marshalParams(struct {
						DisplayText string `json:"display_text"`
						PhoneNumber string `json:"phone_number"`
					}{btn.DisplayText, btn.Id})
				case "COPY":
					// Copy button - copies text to clipboard
					buttonName = "cta_copy"
					marshalParams(struct {
						DisplayText string `json:"display_text"`
						CopyCode    string `json:"copy_code"`
					}{btn.DisplayText, btn.CopyCode})
				case "REPLY":
					fallthrough
				default:
					// Quick reply button (default)
					buttonName = "quick_reply"
					marshalParams(struct {
						DisplayText string `json:"display_text"`
						ID          string `json:"id"`
					}{btn.DisplayText, btn.Id})
				}

				buttons[j] = &waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
					Name:             proto.String(buttonName),
					ButtonParamsJSON: proto.String(buttonParams),
				}
			}

			// Cards in carousel: do NOT set MessageParamsJSON or MessageVersion
			// (matching PAPI Node.js behavior for iOS compatibility)
			interactiveCard.InteractiveMessage = &waE2E.InteractiveMessage_NativeFlowMessage_{
				NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
					Buttons: buttons,
				},
			}
		}

		cards[i] = interactiveCard
	}

	// A single card WITHOUT a media header does not render as a carousel on some
	// clients (notably iOS). wamux-api falls back to a plain interactive
	// message in that case, so do the same: send the card itself (body, header,
	// buttons) as a normal interactiveMessage instead of a one-card carousel.
	if len(cards) == 1 && !cards[0].GetHeader().GetHasMediaAttachment() {
		fallbackNodes := []waBinary.Node{{
			Tag: "biz",
			Content: []waBinary.Node{{
				Tag:     "interactive",
				Attrs:   waBinary.Attrs{"type": "native_flow", "v": "1"},
				Content: []waBinary.Node{{Tag: "native_flow", Attrs: waBinary.Attrs{"v": "2", "name": "mixed"}}},
			}},
		}}
		if !strings.Contains(data.Number, "@g.us") {
			fallbackNodes = append(fallbackNodes, waBinary.Node{
				Tag:   "bot",
				Attrs: waBinary.Attrs{"biz_bot": "1"},
			})
		}

		s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Single card without media: sending as an interactive message instead of a carousel", instance.Id)
		message, err := s.SendMessage(instance, &waE2E.Message{InteractiveMessage: cards[0]}, "InteractiveMessage", &SendDataStruct{
			Id:              data.Id,
			Number:          data.Number,
			Delay:           data.Delay,
			FormatJid:       data.FormatJid,
			Quoted:          data.Quoted,
			AdditionalNodes: &fallbackNodes,
		})
		if err != nil {
			s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error sending single-card carousel fallback: %v", instance.Id, err)
			return nil, err
		}
		return message, nil
	}

	// Build carousel message (do NOT set CarouselCardType - matching PAPI Node.js for iOS)
	interactiveMsg := &waE2E.InteractiveMessage{
		InteractiveMessage: &waE2E.InteractiveMessage_CarouselMessage_{
			CarouselMessage: &waE2E.InteractiveMessage_CarouselMessage{
				Cards:          cards,
				MessageVersion: &messageVersion,
			},
		},
	}

	// Add body if provided (main message above carousel)
	if data.Body != "" {
		interactiveMsg.Body = &waE2E.InteractiveMessage_Body{
			Text: proto.String(data.Body),
		}
	}

	// Add footer if provided (text below carousel)
	if data.Footer != "" {
		interactiveMsg.Footer = &waE2E.InteractiveMessage_Footer{
			Text: proto.String(data.Footer),
		}
	}

	// ContextInfo is REQUIRED for iOS compatibility
	// Even if empty, iOS requires this field to display carousel
	contextInfo := &waE2E.ContextInfo{}

	// Add quoted message if exists
	if data.Quoted.MessageID != "" {
		contextInfo.StanzaID = proto.String(data.Quoted.MessageID)
		if data.Quoted.Participant != "" {
			participantJID, ok := utils.ParseJID(data.Quoted.Participant)
			if ok {
				contextInfo.Participant = proto.String(participantJID.String())
			}
		}
	}

	// Always set ContextInfo (required for iOS)
	interactiveMsg.ContextInfo = contextInfo

	// Build final message with MessageContextInfo for proper notification delivery
	msg := &waE2E.Message{
		InteractiveMessage: interactiveMsg,
		MessageContextInfo: &waE2E.MessageContextInfo{
			DeviceListMetadata: &waE2E.DeviceListMetadata{},
		},
	}

	message, err := s.SendMessage(instance, msg, "InteractiveMessage", &SendDataStruct{
		Id:        data.Id,
		Number:    data.Number,
		Delay:     data.Delay,
		FormatJid: data.FormatJid,
	})

	if err != nil {
		s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error sending carousel: %v", instance.Id, err)
		return nil, err
	}

	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Carousel sent to %s with %d cards", instance.Id, data.Number, len(data.Cards))
	return message, nil
}

func (s *sendService) SendStatusText(data *StatusTextStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	client, err := s.ensureSendClient(instance.Id)
	if err != nil {
		return nil, err
	}

	if data.Text == "" {
		return nil, errors.New("text is required")
	}

	msg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: &data.Text,
		},
	}

	messageID := data.Id
	if messageID == "" {
		messageID = client.GenerateMessageID()
	}

	recipient := types.NewJID("status", "broadcast")

	response, err := s.deliverWithContext(context.Background(), instance.Id, client, recipient, msg, whatsmeow.SendRequestExtra{ID: messageID})
	if err != nil {
		return nil, err
	}

	messageInfo := types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     recipient,
			Sender:   *client.Store.ID,
			IsFromMe: true,
			IsGroup:  false,
		},
		ID:        messageID,
		Timestamp: time.Now(),
		ServerID:  response.ServerID,
		Type:      "StatusTextMessage",
	}

	messageSent := &MessageSendStruct{
		Info:    messageInfo,
		Message: msg,
		MessageContextInfo: &waE2E.ContextInfo{
			StanzaID:      proto.String(""),
			Participant:   proto.String(""),
			QuotedMessage: &waE2E.Message{Conversation: proto.String("")},
		},
	}

	s.sendStatusWebhook(messageSent, instance, "text")
	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Status text sent successfully", instance.Id)
	return messageSent, nil
}

func (s *sendService) SendStatusMediaUrl(data *StatusMediaStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	client, err := s.ensureSendClient(instance.Id)
	if err != nil {
		return nil, err
	}

	if data.Url == "" {
		return nil, errors.New("url is required")
	}
	if data.Type != "image" && data.Type != "video" {
		return nil, errors.New("type must be 'image' or 'video'")
	}

	req, err := http.NewRequest("GET", data.Url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", outboundUserAgent)

	httpClient := mediaHTTPClient
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to download file from URL: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("failed to download file: HTTP status %d", resp.StatusCode)
	}

	fileData, spooled, err := readOrSpool(resp.Body, s.config.MaxUploadBytes, resp.ContentLength)
	if err != nil {
		return nil, err
	}
	if spooled != nil {
		defer os.Remove(spooled.Name())
		defer spooled.Close()
		return s.SendStatusMediaStream(data, spooled, instance)
	}

	return s.sendStatusMedia(client, data, fileData, instance)
}

func (s *sendService) SendStatusMediaFile(data *StatusMediaStruct, fileData []byte, instance *instance_model.Instance) (*MessageSendStruct, error) {
	client, err := s.ensureSendClient(instance.Id)
	if err != nil {
		return nil, err
	}

	if data.Type != "image" && data.Type != "video" {
		return nil, errors.New("type must be 'image' or 'video'")
	}

	return s.sendStatusMedia(client, data, fileData, instance)
}

func (s *sendService) sendStatusMedia(client *whatsmeow.Client, data *StatusMediaStruct, fileData []byte, instance *instance_model.Instance) (*MessageSendStruct, error) {
	mime, _ := mimetype.DetectReader(bytes.NewReader(fileData))
	mimeType := mime.String()

	var uploadType whatsmeow.MediaType
	switch data.Type {
	case "image":
		if mimeType != "image/jpeg" && mimeType != "image/png" && mimeType != "image/webp" {
			return nil, fmt.Errorf("invalid file format: '%s'. Only 'image/jpeg', 'image/png' and 'image/webp' are accepted", mimeType)
		}
		if mimeType == "image/webp" {
			converted, cerr := jpegFromWebP(fileData)
			if cerr != nil {
				return nil, cerr
			}
			fileData = converted
			mimeType = "image/jpeg"
		}
		uploadType = whatsmeow.MediaImage
	case "video":
		if mimeType != "video/mp4" {
			return nil, fmt.Errorf("invalid file format: '%s'. Only 'video/mp4' is accepted", mimeType)
		}
		uploadType = whatsmeow.MediaVideo
	default:
		return nil, errors.New("invalid media type")
	}

	uploaded, err := s.upload(context.Background(), client, fileData, uploadType)
	if err != nil {
		return nil, err
	}

	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Status media uploaded, size: %d", instance.Id, uploaded.FileLength)

	var media *waE2E.Message
	var mediaType string

	switch data.Type {
	case "image":
		// Generate a JPEG preview thumbnail so status/story images render an
		// inline preview instead of the gray camera placeholder. On failure
		// jpegThumb is nil and the status is posted without a preview.
		jpegThumb := makeJPEGThumbnail(fileData, 72)
		img := &waE2E.ImageMessage{
			Caption:       proto.String(data.Caption),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			Mimetype:      proto.String(mimeType),
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(fileData))),
			JPEGThumbnail: jpegThumb,
		}
		if w, h, ok := imageDimensions(fileData); ok {
			img.Width, img.Height = proto.Uint32(w), proto.Uint32(h)
		}
		media = &waE2E.Message{ImageMessage: img}
		mediaType = "ImageMessage"
	case "video":
		meta, hasMeta := probeVideo(fileData)
		vid := &waE2E.VideoMessage{
			Caption:       proto.String(data.Caption),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			Mimetype:      proto.String(mimeType),
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(fileData))),
		}
		applyVideoMeta(vid, meta, hasMeta, makeVideoThumbnail(fileData, 72))
		media = &waE2E.Message{VideoMessage: vid}
		mediaType = "VideoMessage"
	}

	return s.deliverStatusMedia(client, data, media, mediaType, instance)
}

// sentMediaMessage is a sent media message with the keys the SendMessage webhook
// adds next to its fields. It replaces encoding the message, decoding it into a
// map to add them and encoding it again; integers above 2^53 also stay exact
// instead of passing through float64.
type sentMediaMessage struct {
	*waE2E.Message
	// A pointer, because the map path sent "base64": "" for empty media.
	Base64        *string `json:"base64,omitempty"`
	Base64Omitted bool    `json:"base64Omitted,omitempty"`
}

// addInstanceIdentity attaches the routing fields every event carries. The token
// is omitted when WEBHOOK_INCLUDE_TOKEN=false; the id and name are not secrets
// and are always present.
func (s *sendService) addInstanceIdentity(postMap map[string]interface{}, instance *instance_model.Instance) {
	if s.config == nil || s.config.WebhookIncludeToken {
		postMap["instanceToken"] = instance.Token
	}
	postMap["instanceId"] = instance.Id
	postMap["instanceName"] = instance.Name
}

func (s *sendService) sendStatusWebhook(messageSent *MessageSendStruct, instance *instance_model.Instance, messageType string) {
	postMap := make(map[string]interface{})
	postMap["event"] = "SendStatus"
	messageData := make(map[string]interface{})
	messageData["Info"] = messageSent.Info
	// The typed message encodes to the same object a map round trip produced.
	messageData["Message"] = messageSent.Message
	messageData["MessageContextInfo"] = messageSent.MessageContextInfo
	postMap["data"] = messageData
	s.addInstanceIdentity(postMap, instance)

	values, err := json.Marshal(postMap)
	if err != nil {
		s.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to marshal webhook payload: %v", instance.Id, err)
		return
	}
	safego.Go("webhook-dispatch", func() { s.whatsmeowService.CallWebhook(instance, "sendstatus", values) })
	if s.config.AmqpGlobalEnabled || s.config.NatsGlobalEnabled {
		safego.Go("global-queue-dispatch", func() { s.whatsmeowService.SendToGlobalQueues("SendStatus", values, instance.Id) })
	}
	s.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Status %s sent successfully", instance.Id, messageType)
}

func NewSendService(
	clientPointer *safemap.Map[*whatsmeow.Client],
	whatsmeowService whatsmeow_service.WhatsmeowService,
	config *config.Config,
	loggerWrapper *logger_wrapper.LoggerManager,
	messageRepository message_repository.MessageRepository,
	observer SendObserver,
) SendService {
	if config != nil {
		if config.MediaConcurrency > 0 {
			localmedia.ConfigureConcurrency(config.MediaConcurrency)
		}
	}
	return &sendService{
		clientPointer:     clientPointer,
		whatsmeowService:  whatsmeowService,
		config:            config,
		loggerWrapper:     loggerWrapper,
		messageRepository: messageRepository,
		lastSendAt:        make(map[string]time.Time),
		userExistsCache:   cache.New(userExistsCacheTTL, 2*userExistsCacheTTL),
		groupInfoCache:    cache.New(groupInfoCacheTTL, 2*groupInfoCacheTTL),
		observer:          observer,
		deliver: func(ctx context.Context, client *whatsmeow.Client, to types.JID, msg *waE2E.Message, extra whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
			return client.SendMessage(ctx, to, msg, extra)
		},
		upload: func(ctx context.Context, client *whatsmeow.Client, data []byte, mediaType whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
			release, err := acquireMedia(ctx)
			if err != nil {
				return whatsmeow.UploadResponse{}, err
			}
			defer release()
			return client.Upload(ctx, data, mediaType)
		},
		chatPresence: func(ctx context.Context, client *whatsmeow.Client, to types.JID, state types.ChatPresence, media types.ChatPresenceMedia) error {
			return client.SendChatPresence(ctx, to, state, media)
		},
		isConnected: func(client *whatsmeow.Client) bool { return client.IsConnected() },
		// nil: whatsmeow creates the temporary file the encryption needs, and removes it.
		uploadReader: func(ctx context.Context, client *whatsmeow.Client, data io.Reader, mediaType whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
			release, err := acquireMedia(ctx)
			if err != nil {
				return whatsmeow.UploadResponse{}, err
			}
			defer release()
			return client.UploadReader(ctx, data, nil, mediaType)
		},
		uploadNewsletterReader: func(ctx context.Context, client *whatsmeow.Client, data io.ReadSeeker, mediaType whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
			release, err := acquireMedia(ctx)
			if err != nil {
				return whatsmeow.UploadResponse{}, err
			}
			defer release()
			return client.UploadNewsletterReader(ctx, data, mediaType)
		},
		uploadNewsletter: func(ctx context.Context, client *whatsmeow.Client, data []byte, mediaType whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
			release, err := acquireMedia(ctx)
			if err != nil {
				return whatsmeow.UploadResponse{}, err
			}
			defer release()
			return client.UploadNewsletter(ctx, data, mediaType)
		},
		isOnWhatsApp: func(ctx context.Context, client *whatsmeow.Client, phones []string) ([]types.IsOnWhatsAppResponse, error) {
			return client.IsOnWhatsApp(ctx, phones)
		},
		groupInfo: func(ctx context.Context, client *whatsmeow.Client, group types.JID) (*types.GroupInfo, error) {
			return client.GetGroupInfo(ctx, group)
		},
	}
}

func saveLocalCopy(instanceId string, sent *MessageSendStruct) error {
	if sent.MediaFile == "" {
		return localmedia.Save(instanceId, sent.Info.ID, sent.MediaData)
	}
	file, err := os.Open(sent.MediaFile)
	if err != nil {
		return err
	}
	defer file.Close()
	return localmedia.SaveFrom(instanceId, sent.Info.ID, file)
}

// persistSentMessage records an outgoing message so counts and /server/stats
// include sent traffic (previously only received messages were stored). It is
// best-effort and asynchronous; the (instance_id, message_id) unique key makes it idempotent
// if the server also echoes the message back as an event.
func (s *sendService) persistSentMessage(instanceId string, sent *MessageSendStruct) {
	if s.messageRepository == nil || !s.config.DatabaseSaveMessages || sent == nil {
		return
	}
	summary := message_content.Summarize(sent.Message)
	// Canonicalize the chat to the phone-number JID when it went out addressed
	// as a LID, so the conversation is not split across two rows (LID + PN).
	chatJID := sent.Info.Chat.ToNonAD()
	if client := s.clientPointer.Get(instanceId); client != nil {
		chatJID = whatsmeow_service.CanonicalChatJID(context.Background(), client, sent.Info.Chat)
	}
	msg := message_model.Message{
		MessageID:       sent.Info.ID,
		InstanceId:      instanceId,
		Timestamp:       sent.Info.Timestamp.Format("2006-01-02 15:04:05"),
		Status:          "Sent",
		Source:          chatJID.User,
		ChatJid:         chatJID.String(),
		SenderJid:       sent.Info.Sender.ToNonAD().String(),
		MessageType:     summary.Type,
		TextContent:     summary.Text,
		QuotedMessageID: summary.QuotedID,
		IsFromMe:        true,
		FileName:        summary.FileName,
		FileSize:        summary.FileSize,
		IsForwarded:     summary.Forwarded,
		PageCount:       summary.PageCount,
		FileThumbnail:   summary.Thumbnail,
		AlbumID:         summary.AlbumID,
		AlbumIndex:      summary.AlbumIndex,
	}
	// Store a local copy of an outbound attachment so it can be previewed from
	// history without an object store (MinIO/S3), when local storage is on.
	if (len(sent.MediaData) > 0 || sent.MediaFile != "") && s.config.MediaLocalStore {
		if err := saveLocalCopy(instanceId, sent); err == nil {
			msg.MediaUrl = localmedia.URLPath(sent.Info.ID)
			msg.MediaMimetype = sent.MediaMimetype
		} else if err != localmedia.ErrNotConfigured {
			s.loggerWrapper.GetLogger(instanceId).LogWarn("[%s] Failed to store sent media locally for %s: %v", instanceId, sent.Info.ID, err)
		}
	}
	if len(sent.AudioData) > 0 && s.config.MediaLocalStore {
		if err := localmedia.SaveAudio(instanceId, sent.Info.ID, sent.AudioData); err == nil {
			msg.AudioMediaUrl = localmedia.AudioURLPath(sent.Info.ID)
			msg.AudioMimetype = sent.AudioMimetype
		} else if err != localmedia.ErrNotConfigured {
			s.loggerWrapper.GetLogger(instanceId).LogWarn("[%s] Failed to store sent sticker audio locally for %s: %v", instanceId, sent.Info.ID, err)
		}
	}
	safego.Go("send-persist-sent", func() {
		if err := s.messageRepository.InsertMessage(msg); err != nil {
			s.loggerWrapper.GetLogger(instanceId).LogWarn("[%s] Failed to persist sent message %s: %v", instanceId, msg.MessageID, err)
		}
	})
}

// detectMessageMimetype returns the content type of the media carried by an
// outbound message, or "" for non-media messages.
func detectMessageMimetype(msg *waE2E.Message) string {
	if msg == nil {
		return ""
	}
	// A document with a caption is sent wrapped.
	if inner := msg.GetDocumentWithCaptionMessage().GetMessage(); inner != nil {
		msg = inner
	}
	if inner := message_content.AudioStickerInner(msg); inner != nil {
		msg = inner
	}
	switch {
	case msg.GetImageMessage() != nil:
		return msg.GetImageMessage().GetMimetype()
	case msg.GetVideoMessage() != nil:
		return msg.GetVideoMessage().GetMimetype()
	case msg.GetAudioMessage() != nil:
		return msg.GetAudioMessage().GetMimetype()
	case msg.GetDocumentMessage() != nil:
		return msg.GetDocumentMessage().GetMimetype()
	case msg.GetStickerMessage() != nil:
		return msg.GetStickerMessage().GetMimetype()
	}
	return ""
}

// SendTemplate is only implemented by the Cloud channel. The Baileys adapter
// returns a typed unsupported error so handlers can map it consistently.
func (s *sendService) SendTemplate(_ *TemplateStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	kind := channel.KindWhatsAppWeb
	if instance != nil && instance.Integration == string(channel.KindCloud) {
		kind = channel.KindCloud
	}
	return nil, &channel.UnsupportedError{Channel: kind, Op: "send/template"}
}

// CatalogStruct is the body for POST /send/catalog.
type CatalogStruct struct {
	Number                     string       `json:"number" example:"5511999999999"`
	Recipient                  string       `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType              string       `json:"recipientType,omitempty" example:"individual"`
	Id                         string       `json:"id,omitempty" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Body                       string       `json:"body,omitempty" example:"Confira nosso catalogo"`
	Footer                     string       `json:"footer,omitempty" example:"WaMux"`
	ThumbnailProductRetailerId string       `json:"thumbnailProductRetailerId,omitempty" example:"SKU-001"`
	Quoted                     QuotedStruct `json:"quoted,omitempty"`
}

// ContactRequestStruct is the body for POST /send/contact-request.
type ContactRequestStruct struct {
	Number        string       `json:"number" example:"5511999999999"`
	Recipient     string       `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType string       `json:"recipientType,omitempty" example:"individual"`
	Id            string       `json:"id,omitempty" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Body          string       `json:"body,omitempty" example:"Compartilhe um contato"`
	Quoted        QuotedStruct `json:"quoted,omitempty"`
}

// ProductListSection groups retailer ids under a heading.
type ProductListSection struct {
	Title              string   `json:"title" example:"Featured"`
	ProductRetailerIds []string `json:"productRetailerIds" example:"SKU-1,SKU-2"`
}

// ProductListStruct is the body for POST /send/product-list.
type ProductListStruct struct {
	Number        string               `json:"number" example:"5511999999999"`
	Recipient     string               `json:"recipient,omitempty"`
	RecipientType string               `json:"recipientType,omitempty"`
	Id            string               `json:"id,omitempty"`
	CatalogId     string               `json:"catalogId,omitempty" example:"9876543210"`
	Header        string               `json:"header,omitempty"`
	Body          string               `json:"body,omitempty"`
	Footer        string               `json:"footer,omitempty"`
	Sections      []ProductListSection `json:"sections"`
	Quoted        QuotedStruct         `json:"quoted,omitempty"`
}

// LocationRequestStruct is the body for POST /send/location-request (Cloud).
type LocationRequestStruct struct {
	Number        string       `json:"number" example:"5511999999999"`
	Recipient     string       `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType string       `json:"recipientType,omitempty" example:"individual"`
	Id            string       `json:"id,omitempty"`
	Body          string       `json:"body" example:"Where should we deliver?"`
	Quoted        QuotedStruct `json:"quoted,omitempty"`
}

// CallButtonStruct is the body for POST /send/call-button (Cloud).
type CallButtonStruct struct {
	Number        string `json:"number" example:"5511999999999"`
	Recipient     string `json:"recipient,omitempty" example:"US.13491208655302741918"`
	RecipientType string `json:"recipientType,omitempty" example:"individual"`
	Id            string `json:"id,omitempty"`
	Body          string `json:"body" example:"Talk to our team"`
	// Button label, at most 20 characters. Meta's default is "Call Now".
	DisplayText string `json:"displayText,omitempty" example:"Call us"`
	// How long the button works, 1 to 43200 minutes. Meta's default is 7 days.
	TTLMinutes int `json:"ttlMinutes,omitempty" example:"1440"`
	// Returned as cta_payload on the calls webhook when the call starts.
	Payload string       `json:"payload,omitempty" example:"order-123"`
	Quoted  QuotedStruct `json:"quoted,omitempty"`
}

// AddressMessageStruct is the body for POST /send/address (Cloud, India only).
type AddressMessageStruct struct {
	Number        string `json:"number" example:"919999999999"`
	Recipient     string `json:"recipient,omitempty"`
	RecipientType string `json:"recipientType,omitempty" example:"individual"`
	Id            string `json:"id,omitempty"`
	Body          string `json:"body" example:"Please confirm your delivery address"`
	// Country code; Meta supports only IN.
	Country          string            `json:"country,omitempty" example:"IN"`
	Values           map[string]any    `json:"values,omitempty"`
	SavedAddresses   []map[string]any  `json:"savedAddresses,omitempty"`
	ValidationErrors map[string]string `json:"validationErrors,omitempty"`
	Quoted           QuotedStruct      `json:"quoted,omitempty"`
}
