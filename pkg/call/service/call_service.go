package call_service

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/wamux-dev/wamux/pkg/safemap"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/types"
	meowcaller "github.com/purpshell/meowcaller"
	applog "github.com/wamux-dev/wamux/pkg/applog"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

var (
	// ErrCallNotFound: no active call with that id on this instance.
	ErrCallNotFound = errors.New("call not found")
	// ErrCallsUnavailable: the instance has no VoIP client (not started,
	// or the raw call hook failed to install).
	ErrCallsUnavailable = errors.New("calls unavailable: instance VoIP client not ready")
)

type CallService interface {
	RejectCall(data *RejectCallStruct, instance *instance_model.Instance) error
	StartCall(data *StartCallStruct, instance *instance_model.Instance) (*CallInfo, error)
	AcceptCall(data *CallIDStruct, instance *instance_model.Instance) (*CallInfo, error)
	EndCall(data *CallIDStruct, instance *instance_model.Instance) error
	ListActiveCalls(instance *instance_model.Instance) []*CallInfo
	// OnIncomingCall is the meowcaller inbound-offer hook (registered via
	// whatsmeowService.SetIncomingCallHandler at boot).
	OnIncomingCall(instanceID string, call *meowcaller.Call)
	// AttachMedia wires a live media bridge (PCM16LE 16 kHz audio in/out,
	// Annex-B video in/out) to an active call. sendFrame is invoked from
	// call callbacks — it must be goroutine-safe and non-blocking-ish
	// (a slow consumer backpressures the decoder). The returned pushAudio
	// feeds the peer; detach tears the bridge down.
	AttachMedia(instanceID, callID string, sendFrame func(kind byte, payload []byte) error) (pushAudio func(data []byte) error, pushVideo func(au []byte) error, detach func(), err error)
}

type callService struct {
	clientPointer    *safemap.Map[*whatsmeow.Client]
	whatsmeowService whatsmeow_service.WhatsmeowService
	loggerWrapper    *logger_wrapper.LoggerManager

	mu       sync.RWMutex
	registry map[string]*activeCall // instanceId\x00callId
}

type RejectCallStruct struct {
	CallCreator types.JID `json:"callCreator"`
	CallID      string    `json:"callId" example:"3EB0A1B2C3D4E5F6A7B8C9"`
}

type StartCallStruct struct {
	Number string `json:"number" example:"5511999999999"`
	Video  bool   `json:"video" example:"false"`
}

type CallIDStruct struct {
	CallID string `json:"callId" example:"3EB0A1B2C3D4E5F6A7B8C9"`
}

// CallInfo is the API view of one active call.
type CallInfo struct {
	CallID    string    `json:"callId"`
	Peer      string    `json:"peer"`
	State     string    `json:"state"`
	Video     bool      `json:"video"`
	Incoming  bool      `json:"incoming"`
	StartedAt time.Time `json:"startedAt"`
}

// callHandle is the slice of *meowcaller.Call this service drives (an
// interface so the registry logic is testable without a live call).
type callHandle interface {
	ID() string
	Peer() types.JID
	State() meowcaller.CallPhase
	IsVideo() bool
	Answer() error
	Reject() error
	Hangup() error
	Play(src meowcaller.AudioSource) *meowcaller.Player
	Receive(sink meowcaller.AudioSink)
	ReceiveVideo(sink meowcaller.VideoSink)
	SendVideo(accessUnit []byte) error
	OnVideoKeyframeRequest(fn func())
	OnStateChange(fn func(meowcaller.CallPhase))
}

type activeCall struct {
	instanceID string
	handle     callHandle
	incoming   bool
	startedAt  time.Time

	mu      sync.Mutex
	phase   meowcaller.CallPhase
	bridgeW *io.PipeWriter
}

func stateName(p meowcaller.CallPhase) string {
	switch p {
	case meowcaller.CallPhaseCalling:
		return "calling"
	case meowcaller.CallPhaseRinging:
		return "ringing"
	case meowcaller.CallPhaseConnecting:
		return "connecting"
	case meowcaller.CallPhaseActive:
		return "active"
	case meowcaller.CallPhaseEnded:
		return "ended"
	case meowcaller.CallPhaseWaitingRoom:
		return "waiting_room"
	default:
		return "idle"
	}
}

func registryKey(instanceID, callID string) string { return instanceID + "\x00" + callID }

func (c *callService) register(ac *activeCall) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.registry == nil {
		c.registry = map[string]*activeCall{}
	}
	c.registry[registryKey(ac.instanceID, ac.handle.ID())] = ac
	ac.handle.OnStateChange(func(phase meowcaller.CallPhase) {
		ac.mu.Lock()
		ac.phase = phase
		bw := ac.bridgeW
		ac.mu.Unlock()
		if phase == meowcaller.CallPhaseEnded {
			if bw != nil {
				_ = bw.Close()
			}
			c.mu.Lock()
			delete(c.registry, registryKey(ac.instanceID, ac.handle.ID()))
			c.mu.Unlock()
		}
	})
}

func (c *callService) lookup(instanceID, callID string) *activeCall {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.registry[registryKey(instanceID, callID)]
}

func (c *callService) info(ac *activeCall) *CallInfo {
	ac.mu.Lock()
	phase := ac.phase
	ac.mu.Unlock()
	if ac.handle != nil {
		phase = ac.handle.State()
	}
	peer := ""
	if ac.handle != nil && !ac.handle.Peer().IsEmpty() {
		peer = ac.handle.Peer().String()
	}
	return &CallInfo{
		CallID:    ac.handle.ID(),
		Peer:      peer,
		State:     stateName(phase),
		Video:     ac.handle != nil && ac.handle.IsVideo(),
		Incoming:  ac.incoming,
		StartedAt: ac.startedAt,
	}
}

func (c *callService) ensureClientConnected(instanceId string) (*whatsmeow.Client, error) {
	return whatsmeow_service.EnsureClientConnected(context.Background(), c.clientPointer, c.whatsmeowService, c.loggerWrapper, instanceId, nil)
}

func (c *callService) callClient(instance *instance_model.Instance) (*meowcaller.Client, error) {
	if _, err := c.ensureClientConnected(instance.Id); err != nil {
		return nil, err
	}
	mc := c.whatsmeowService.CallClientFor(instance.Id)
	if mc == nil {
		return nil, ErrCallsUnavailable
	}
	if err := mc.HookError(); err != nil {
		return nil, ErrCallsUnavailable
	}
	return mc, nil
}

// StartCall places an outbound 1:1 voice (or video) call.
func (c *callService) StartCall(data *StartCallStruct, instance *instance_model.Instance) (*CallInfo, error) {
	mc, err := c.callClient(instance)
	if err != nil {
		return nil, err
	}
	call, err := mc.CallWithOptions(context.Background(), data.Number, meowcaller.CallOptions{Video: data.Video})
	if err != nil {
		return nil, err
	}
	ac := &activeCall{instanceID: instance.Id, handle: call, startedAt: time.Now()}
	c.register(ac)
	return c.info(ac), nil
}

// AcceptCall answers an incoming ringing call.
func (c *callService) AcceptCall(data *CallIDStruct, instance *instance_model.Instance) (*CallInfo, error) {
	ac := c.lookup(instance.Id, data.CallID)
	if ac == nil {
		return nil, ErrCallNotFound
	}
	if err := ac.handle.Answer(); err != nil {
		return nil, err
	}
	return c.info(ac), nil
}

// EndCall hangs up an active call.
func (c *callService) EndCall(data *CallIDStruct, instance *instance_model.Instance) error {
	ac := c.lookup(instance.Id, data.CallID)
	if ac == nil {
		return ErrCallNotFound
	}
	err := ac.handle.Hangup()
	c.forget(instance.Id, data.CallID)
	return err
}

// forget removes a registry entry explicitly. The state-change callback
// is the primary cleanup, but engine-side finishes do not always surface
// it (observed live: entries lingered in ringing after Reject), so
// terminus operations clean up regardless.
func (c *callService) forget(instanceID, callID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.registry, registryKey(instanceID, callID))
}

func (c *callService) ListActiveCalls(instance *instance_model.Instance) []*CallInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []*CallInfo{}
	prefix := instance.Id + "\x00"
	for key, ac := range c.registry {
		if len(key) < len(prefix) || key[:len(prefix)] != prefix {
			continue
		}
		// Lazy sweep: drop entries the engine already ended (callback
		// cleanup is best-effort across engine versions).
		if ac.handle != nil && ac.handle.State() == meowcaller.CallPhaseEnded {
			delete(c.registry, key)
			continue
		}
		out = append(out, c.info(ac))
	}
	return out
}

// OnIncomingCall registers an inbound offer. Answering is deliberate
// (API /call/accept or a media-bridge attach): merely ringing must not
// pick up — and the instance's RejectCall setting is still applied by
// the whatsmeow event path, which sends the reject stanza directly.
func (c *callService) OnIncomingCall(instanceID string, call *meowcaller.Call) {
	ac := &activeCall{instanceID: instanceID, handle: call, incoming: true, startedAt: time.Now()}
	c.register(ac)
}

// bridgeVideoSink forwards peer access units (0x02) and display
// orientation changes (0x04, deduplicated: the engine re-reports the
// same value on every frame that carries the extension) to the browser.
type bridgeVideoSink struct {
	sendFrame func(kind byte, payload []byte) error

	mu          sync.Mutex
	orientation int
	sent        bool
}

func (s *bridgeVideoSink) WriteVideo(accessUnit []byte) error {
	_ = s.sendFrame(0x02, accessUnit)
	return nil
}

func (s *bridgeVideoSink) Close() error { return nil }

// SetOrientation implements meowcaller.VideoOrientationSink. Orientation
// arrives from the RTP display-orientation extension (clockwise quarter
// turns); the initial <video> stanza value converges on the first frame,
// so no separate stanza registration is needed.
func (s *bridgeVideoSink) SetOrientation(orientation int) {
	normalized := ((orientation % 4) + 4) % 4
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sent && s.orientation == normalized {
		return
	}
	s.orientation = normalized
	s.sent = true
	_ = s.sendFrame(0x04, []byte{byte(normalized)})
}

var (
	_ meowcaller.VideoSink            = (*bridgeVideoSink)(nil)
	_ meowcaller.VideoOrientationSink = (*bridgeVideoSink)(nil)
)

// AttachMedia wires the live PCM/H.264 bridge. Frame kinds: 0x01 audio
// (s16le mono 16 kHz both ways), 0x02 video (Annex-B access units both
// ways), 0x03 keyframe request (peer PLI/FIR, no payload), 0x04 display
// orientation (one payload byte: clockwise quarter turns to rotate to
// upright). Attaching to a ringing incoming call answers it.
func (c *callService) AttachMedia(instanceID, callID string, sendFrame func(kind byte, payload []byte) error) (pushAudio func(data []byte) error, pushVideo func(au []byte) error, detach func(), err error) {
	ac := c.lookup(instanceID, callID)
	if ac == nil {
		return nil, nil, nil, ErrCallNotFound
	}
	if ac.incoming && ac.handle.State() != meowcaller.CallPhaseActive {
		if err := ac.handle.Answer(); err != nil {
			return nil, nil, nil, err
		}
	}

	pipeR, pipeW := io.Pipe()
	ac.mu.Lock()
	if ac.bridgeW != nil {
		_ = ac.bridgeW.Close() // replace previous bridge
	}
	ac.bridgeW = pipeW
	ac.mu.Unlock()

	ac.handle.Play(meowcaller.PCMStream(pipeR))
	ac.handle.Receive(meowcaller.SinkFunc(func(frame []float32) {
		buf := make([]byte, len(frame)*2)
		for i, s := range frame {
			v := s * 32768
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			binary.LittleEndian.PutUint16(buf[2*i:], uint16(int16(v)))
		}
		_ = sendFrame(0x01, buf)
	}))
	ac.handle.ReceiveVideo(&bridgeVideoSink{sendFrame: sendFrame})
	// Peer PLI/FIR: ask the browser encoder for an IDR on the next frame
	// (frame kind 0x03 with no payload is the keyframe-request control).
	ac.handle.OnVideoKeyframeRequest(func() {
		_ = sendFrame(0x03, nil)
	})

	pushAudio = func(data []byte) error {
		_, err := pipeW.Write(data)
		return err
	}
	pushVideo = func(au []byte) error {
		return ac.handle.SendVideo(au)
	}
	detach = func() {
		_ = pipeW.Close()
		ac.mu.Lock()
		if ac.bridgeW == pipeW {
			ac.bridgeW = nil
		}
		ac.mu.Unlock()
	}
	return pushAudio, pushVideo, detach, nil
}

func (c *callService) rejectTracked(ac *activeCall) error {
	err := ac.handle.Reject()
	c.forget(ac.instanceID, ac.handle.ID())
	return err
}

func (c *callService) RejectCall(data *RejectCallStruct, instance *instance_model.Instance) error {
	// Registry-aware: a call meowcaller is tracking should be rejected
	// through it so its state machine and media engine clean up. Calls
	// the engine never registered (e.g. client started before this
	// feature, or auto-reject races) fall back to the raw stanza.
	if ac := c.lookup(instance.Id, data.CallID); ac != nil {
		return c.rejectTracked(ac)
	}
	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	err = client.RejectCall(context.Background(), data.CallCreator, data.CallID)
	if err != nil {
		applog.Logger.LogError("[%s] error reject call: %v", instance.Id, err)
		return err
	}

	return nil
}

func NewCallService(
	clientPointer *safemap.Map[*whatsmeow.Client],
	whatsmeowService whatsmeow_service.WhatsmeowService,
	loggerWrapper *logger_wrapper.LoggerManager,
) CallService {
	return &callService{
		clientPointer:    clientPointer,
		whatsmeowService: whatsmeowService,
		loggerWrapper:    loggerWrapper,
		registry:         map[string]*activeCall{},
	}
}
