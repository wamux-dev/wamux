package call_handler

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	call_recording "github.com/wamux-dev/wamux/pkg/call/recording"
	call_service "github.com/wamux-dev/wamux/pkg/call/service"
	"github.com/wamux-dev/wamux/pkg/channel"
	docmodels "github.com/wamux-dev/wamux/pkg/docmodels"
	websocket_producer "github.com/wamux-dev/wamux/pkg/events/websocket"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	auth_middleware "github.com/wamux-dev/wamux/pkg/middleware"
	"github.com/wamux-dev/wamux/pkg/safego"
)

// Keep docmodels and recording referenced so the imports are not dropped: swag
// reads the Go source directly and needs the aliases in scope on this file.
var (
	_ = docmodels.Envelope{}
	_ = call_recording.Info{}
)

type CallHandler interface {
	RejectCall(ctx *gin.Context)
	StartCall(ctx *gin.Context)
	AcceptCall(ctx *gin.Context)
	EndCall(ctx *gin.Context)
	ActiveCalls(ctx *gin.Context)
	MediaBridge(ctx *gin.Context)
	StartRecording(ctx *gin.Context)
	StopRecording(ctx *gin.Context)
	ListRecordings(ctx *gin.Context)
	DownloadRecording(ctx *gin.Context)
	StartGroupCall(ctx *gin.Context)
	GroupCallAddParticipant(ctx *gin.Context)
	GroupCallRingParticipant(ctx *gin.Context)
	GroupCallAdmit(ctx *gin.Context)
	GroupCallDeny(ctx *gin.Context)
	GroupCallSetHand(ctx *gin.Context)
	GroupCallState(ctx *gin.Context)
}

// instanceByToken resolves an instance token (header auth fallback) and
// loads instances (cloud-channel check on the media bridge).
type instanceByToken interface {
	GetInstanceByToken(token string) (*instance_model.Instance, error)
	GetInstanceByID(id string) (*instance_model.Instance, error)
}

type callHandler struct {
	callService call_service.CallService
	globalKey   string
	byToken     instanceByToken
}

// Reject call
// @Summary Reject call
// @Description Reject call
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.RejectCallStruct true "Call data"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /call/reject [post]
func (g *callHandler) RejectCall(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &call_service.RejectCallStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err = g.callService.RejectCall(data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

// Start call
// @Summary Start a call
// @Description Place an outbound 1:1 WhatsApp voice (or video) call. Attach the media bridge (WS /call/media/{callId}) to speak.
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.StartCallStruct true "Call data"
// @Success 200 {object} docmodels.Envelope{data=call_service.CallInfo} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /call/start [post]
func (g *callHandler) StartCall(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	data := &call_service.StartCallStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.Number == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "number is required"})
		return
	}
	info, err := g.callService.StartCall(data, instance)
	if err != nil {
		writeCallError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": info})
}

// Accept call
// @Summary Accept a ringing call
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.CallIDStruct true "Call data"
// @Success 200 {object} docmodels.Envelope{data=call_service.CallInfo} "success"
// @Failure 404 {object} docmodels.ErrorResponse "Call not found"
// @Router /call/accept [post]
func (g *callHandler) AcceptCall(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	data := &call_service.CallIDStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.CallID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "callId is required"})
		return
	}
	info, err := g.callService.AcceptCall(data, instance)
	if err != nil {
		writeCallError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": info})
}

// End call
// @Summary End an active call
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.CallIDStruct true "Call data"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 404 {object} docmodels.ErrorResponse "Call not found"
// @Router /call/end [post]
func (g *callHandler) EndCall(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	data := &call_service.CallIDStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.CallID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "callId is required"})
		return
	}
	if err := g.callService.EndCall(data, instance); err != nil {
		writeCallError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

// Active calls
// @Summary List active calls
// @Tags Call
// @Produce json
// @Success 200 {array} call_service.CallInfo "success"
// @Router /call/active [get]
func (g *callHandler) ActiveCalls(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": g.callService.ListActiveCalls(instance)})
}

// Start recording
// @Summary Start recording a call
// @Description Start recording the call's mixed audio (mono 16 kHz WAV) and peer video (Annex-B H.264) to disk. Requires CALL_RECORDING_ENABLED=true.
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.CallIDStruct true "Call data"
// @Success 200 {object} docmodels.Envelope{data=call_recording.Info} "success"
// @Failure 404 {object} docmodels.ErrorResponse "Call not found"
// @Failure 409 {object} docmodels.ErrorResponse "Recording already active"
// @Failure 503 {object} docmodels.ErrorResponse "Recording disabled"
// @Router /call/recording/start [post]
func (g *callHandler) StartRecording(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	data := &call_service.CallIDStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.CallID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "callId is required"})
		return
	}
	info, err := g.callService.StartRecording(instance.Id, data.CallID)
	if err != nil {
		if errors.Is(err, call_service.ErrRecordingActive) {
			ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		writeCallError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": info})
}

// Stop recording
// @Summary Stop recording a call
// @Description Finalize the active recording and return its metadata (file base names live under the recordings directory).
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.CallIDStruct true "Call data"
// @Success 200 {object} docmodels.Envelope{data=call_recording.Info} "success"
// @Failure 404 {object} docmodels.ErrorResponse "Call or recording not found"
// @Router /call/recording/stop [post]
func (g *callHandler) StopRecording(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	data := &call_service.CallIDStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.CallID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "callId is required"})
		return
	}
	info, err := g.callService.StopRecording(instance.Id, data.CallID)
	if err != nil {
		if errors.Is(err, call_service.ErrRecordingUnavailable) {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
			return
		}
		writeCallError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": info})
}

// List recordings
// @Summary List call recordings
// @Description Persisted metadata for the instance's call recordings (newest first). Bytes live under the recordings directory.
// @Tags Call
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=[]call_recording.Info} "success"
// @Router /call/recordings [get]
func (g *callHandler) ListRecordings(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	items, err := g.callService.ListRecordings(instance.Id)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if items == nil {
		items = []call_recording.Info{}
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": items})
}

// Download recording
// @Summary Download a call recording
// @Description Stream a persisted recording file: the mixed WAV audio by default, or the raw H.264 video with ?kind=video.
// @Tags Call
// @Produce octet-stream
// @Param id path string true "Recording ID"
// @Param kind query string false "audio (default) or video"
// @Success 200 {file} file "recording file"
// @Failure 404 {object} docmodels.ErrorResponse "Recording not found"
// @Router /call/recordings/{id}/download [get]
func (g *callHandler) DownloadRecording(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	kind := ctx.Query("kind")
	if kind == "" {
		kind = "audio"
	}
	f, info, mimeType, err := g.callService.OpenRecording(instance.Id, ctx.Param("id"), kind)
	if err != nil {
		writeCallError(ctx, err)
		return
	}
	defer f.Close()
	filename := ctx.Param("id") + ".wav"
	if kind == "video" {
		filename = ctx.Param("id") + ".h264"
	}
	ctx.Header("Content-Type", mimeType)
	ctx.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	http.ServeContent(ctx.Writer, ctx.Request, filename, info.ModTime(), f)
}

// Start group call
// @Summary Start a group call
// @Description Place an outbound WhatsApp group call to a group roster (groupId) or 2+ ad-hoc targets. Attach the media bridge to hear the server-mixed audio; group video frames arrive as 0x05 with participant identity.
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.StartGroupCallStruct true "Group call data"
// @Success 200 {object} docmodels.Envelope{data=call_service.CallInfo} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /call/group/start [post]
func (g *callHandler) StartGroupCall(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	data := &call_service.StartGroupCallStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.GroupID == "" && len(data.Targets) < 2 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "groupId or at least two targets is required"})
		return
	}
	info, err := g.callService.StartGroupCall(data, instance)
	if err != nil {
		writeCallError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": info})
}

func (g *callHandler) groupAction(ctx *gin.Context, fn func(*call_service.GroupCallActionStruct, *instance_model.Instance) error) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	data := &call_service.GroupCallActionStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.CallID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "callId is required"})
		return
	}
	if err := fn(data, instance); err != nil {
		writeCallError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

// Add group participant
// @Summary Add a participant to a group call
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.GroupCallActionStruct true "Call and target"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 404 {object} docmodels.ErrorResponse "Call not found"
// @Router /call/group/add [post]
func (g *callHandler) GroupCallAddParticipant(ctx *gin.Context) {
	g.groupAction(ctx, g.callService.GroupCallAddParticipant)
}

// Ring group participant
// @Summary Ring a participant already in a group call roster
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.GroupCallActionStruct true "Call and target"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 404 {object} docmodels.ErrorResponse "Call not found"
// @Router /call/group/ring [post]
func (g *callHandler) GroupCallRingParticipant(ctx *gin.Context) {
	g.groupAction(ctx, g.callService.GroupCallRingParticipant)
}

// Admit group participant
// @Summary Admit a waiting-room participant to a group call
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.GroupCallActionStruct true "Call and target"
// @Success 200 {object} docmodels.Envelope "success"
// @Router /call/group/admit [post]
func (g *callHandler) GroupCallAdmit(ctx *gin.Context) {
	g.groupAction(ctx, g.callService.GroupCallAdmit)
}

// Deny group participant
// @Summary Deny a waiting-room participant in a group call
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.GroupCallActionStruct true "Call and target"
// @Success 200 {object} docmodels.Envelope "success"
// @Router /call/group/deny [post]
func (g *callHandler) GroupCallDeny(ctx *gin.Context) {
	g.groupAction(ctx, g.callService.GroupCallDeny)
}

// Group call hand
// @Summary Raise or lower this client's hand in a group call
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.GroupCallActionStruct true "Call and raised flag"
// @Success 200 {object} docmodels.Envelope "success"
// @Router /call/group/hand [post]
func (g *callHandler) GroupCallSetHand(ctx *gin.Context) {
	g.groupAction(ctx, g.callService.GroupCallSetHand)
}

// Group call state
// @Summary Group call roster state
// @Description Current group-call participants and states.
// @Tags Call
// @Produce json
// @Param callId query string true "Call ID"
// @Success 200 {object} docmodels.Envelope{data=call_service.GroupStateInfo} "success"
// @Failure 404 {object} docmodels.ErrorResponse "Call not found"
// @Router /call/group/state [get]
func (g *callHandler) GroupCallState(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	callID := ctx.Query("callId")
	if callID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "callId is required"})
		return
	}
	state, err := g.callService.GroupCallState(&call_service.GroupCallActionStruct{CallID: callID}, instance)
	if err != nil {
		writeCallError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": state})
}

func writeCallError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, call_service.ErrCallNotFound), errors.Is(err, call_service.ErrNoActiveRecording), errors.Is(err, call_service.ErrRecordingNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, call_service.ErrCallsUnavailable), errors.Is(err, call_service.ErrRecordingUnavailable):
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	case errors.Is(err, call_service.ErrRecordingActive):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// mediaInstanceID authenticates a media-bridge connection: an instance
// ticket (?ticket=, scope pins the instance), or the apikey header
// (instance token, or the global key with ?instanceId=).
func (g *callHandler) mediaInstanceID(ctx *gin.Context) (string, bool) {
	// Primary path: the auth middleware already resolved the instance
	// from the apikey header (the /call group runs behind it).
	if inst, ok := auth_middleware.Instance(ctx); ok && inst != nil && inst.Id != "" {
		return inst.Id, true
	}
	if scope, ok := websocket_producer.ParseTicket(g.globalKey, ctx.Query("ticket"), time.Now()); ok {
		if !scope.Global {
			return scope.InstanceID, true
		}
		if id := ctx.Query("instanceId"); id != "" {
			return id, true
		}
		return "", false
	}
	token := ctx.GetHeader("apikey")
	if token == "" {
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(g.globalKey)) == 1 {
		id := ctx.Query("instanceId")
		return id, id != ""
	}
	if g.byToken != nil {
		if inst, err := g.byToken.GetInstanceByToken(token); err == nil && inst != nil && inst.Id != "" {
			return inst.Id, true
		}
	}
	return "", false
}

// Media bridge
// @Summary Call media bridge (WebSocket)
// @Description Binary frames: first byte 0x01 = audio (s16le mono 16kHz PCM), 0x02 = video (Annex-B H.264 access unit). Auth: apikey header, or ?ticket= instance ticket from POST /ws/ticket.
// @Tags Call
// @Param callId path string true "Call ID"
// @Success 101 "Switching Protocols"
// @Router /call/media/{callId} [get]
func (g *callHandler) MediaBridge(ctx *gin.Context) {
	instanceID, ok := g.mediaInstanceID(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
		return
	}
	callID := ctx.Param("callId")

	// Cloud instances have no WhatsApp Web call transport: same 422 the
	// channel guard gives the other /call routes.
	if g.byToken != nil {
		if inst, err := g.byToken.GetInstanceByID(instanceID); err == nil && inst != nil &&
			channel.Normalize(inst.Integration) == channel.KindCloud {
			ctx.JSON(http.StatusUnprocessableEntity, gin.H{
				"error":   "unsupported_on_channel",
				"message": "calls are not supported on the Cloud API channel",
			})
			return
		}
	}

	conn, err := websocket.Accept(ctx.Writer, ctx.Request, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()

	var writeMu sync.Mutex
	sendFrame := func(kind byte, payload []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		wctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		frame := make([]byte, 1+len(payload))
		frame[0] = kind
		copy(frame[1:], payload)
		return conn.Write(wctx, websocket.MessageBinary, frame)
	}

	pushAudio, pushVideo, detach, err := g.callService.AttachMedia(instanceID, callID, sendFrame)
	if err != nil {
		writeMu.Lock()
		reason := err.Error()
		if len(reason) > 120 {
			reason = reason[:120]
		}
		_ = conn.Close(websocket.StatusNormalClosure, reason)
		writeMu.Unlock()
		return
	}
	defer detach()

	// Audio writes block on the codec's pull cadence; pump them from a
	// bounded queue so one slow stretch cannot stall video frames or
	// socket reads (backpressure drops to a disconnect past the bound).
	audioQueue := make(chan []byte, 256)
	pumpDone := make(chan struct{})
	safego.Go("call-audio-pump", func() {
		defer close(pumpDone)
		for chunk := range audioQueue {
			if err := pushAudio(chunk); err != nil {
				return
			}
		}
	})
	defer func() {
		close(audioQueue)
		<-pumpDone
	}()

	conn.SetReadLimit(1 << 20)
	readCtx, cancelRead := context.WithCancel(context.Background())
	defer cancelRead()
	for {
		_, msg, err := conn.Read(readCtx)
		if err != nil {
			return
		}
		if len(msg) == 0 {
			continue
		}
		switch msg[0] {
		case 0x01: // audio PCM16LE → peer
			select {
			case audioQueue <- msg[1:]:
			default:
				if r, ok := g.callService.(call_service.BridgeReporter); ok {
					r.ReportBridgeDrop("audio_upload")
				}
				return // consumer fell too far behind; disconnect
			}
		case 0x02: // video Annex-B AU → peer
			if err := pushVideo(msg[1:]); err != nil {
				if r, ok := g.callService.(call_service.BridgeReporter); ok {
					r.ReportMediaError("video_upload")
				}
			}
		}
	}
}

func NewCallHandler(
	callService call_service.CallService,
	globalKey string,
	byToken instanceByToken,
) CallHandler {
	return &callHandler{callService: callService, globalKey: globalKey, byToken: byToken}
}
