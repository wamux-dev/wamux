package call_service

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wamux-dev/wamux/pkg/safemap"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/types"
	meowcaller "github.com/purpshell/meowcaller"
	applog "github.com/wamux-dev/wamux/pkg/applog"
	"github.com/wamux-dev/wamux/pkg/call/recording"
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
	// ErrRecordingUnavailable: CALL_RECORDING_ENABLED is off (no directory set).
	ErrRecordingUnavailable = errors.New("call recording is not enabled")
	// ErrRecordingActive: a recording is already running for this call.
	ErrRecordingActive = errors.New("call recording already active")
	// ErrNoActiveRecording: stop requested for a call with no recording.
	ErrNoActiveRecording = errors.New("no active recording for this call")
	// ErrRecordingNotFound: no persisted recording with that id for the instance.
	ErrRecordingNotFound = errors.New("recording not found")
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
	// SetObserver wires lifecycle/media metrics (optional, nil disables).
	SetObserver(observer Observer)
	// SetRecordingDir enables call recording under dir (empty disables it).
	SetRecordingDir(dir string)
	// SetRecordingStore persists finalized recording metadata (optional).
	SetRecordingStore(store recording.Store)
	// StartRecording begins recording the call's mixed audio (and peer video)
	// to disk. StopRecording finalizes and returns the files metadata.
	StartRecording(instanceID, callID string) (recording.Info, error)
	StopRecording(instanceID, callID string) (recording.Info, error)
	// ListRecordings returns persisted recording metadata for the instance.
	ListRecordings(instanceID string) ([]recording.Info, error)
	// OpenRecording opens a persisted recording's audio (default) or video file
	// for streaming, scoped to the instance.
	OpenRecording(instanceID, id, kind string) (*os.File, fs.FileInfo, string, error)

	// Group calls (WhatsApp Web only). StartGroupCall places a call to a group
	// roster (GroupID) or ad-hoc Targets; the remaining methods drive a live
	// group call's roster/media.
	StartGroupCall(data *StartGroupCallStruct, instance *instance_model.Instance) (*CallInfo, error)
	GroupCallAddParticipant(data *GroupCallActionStruct, instance *instance_model.Instance) error
	GroupCallRingParticipant(data *GroupCallActionStruct, instance *instance_model.Instance) error
	GroupCallAdmit(data *GroupCallActionStruct, instance *instance_model.Instance) error
	GroupCallDeny(data *GroupCallActionStruct, instance *instance_model.Instance) error
	GroupCallSetHand(data *GroupCallActionStruct, instance *instance_model.Instance) error
	GroupCallState(data *GroupCallActionStruct, instance *instance_model.Instance) (*GroupStateInfo, error)
}

// BridgeReporter is implemented by the call service so the WebSocket handler
// can report upload-side drops/errors without widening the CallService
// interface used by test fakes.
type BridgeReporter interface {
	ReportBridgeDrop(kind string)
	ReportMediaError(stage string)
}

type callService struct {
	clientPointer    *safemap.Map[*whatsmeow.Client]
	whatsmeowService whatsmeow_service.WhatsmeowService
	loggerWrapper    *logger_wrapper.LoggerManager
	observer         Observer
	recordingDir     string
	recordingStore   recording.Store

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
	Group     bool      `json:"group,omitempty"`
	GroupID   string    `json:"groupId,omitempty"`
}

// StartGroupCallStruct places a group call: GroupID dials a WhatsApp group's
// remote roster, while Targets places an ad-hoc group call to 2+ targets.
type StartGroupCallStruct struct {
	GroupID string   `json:"groupId,omitempty" example:"120363000000000000@g.us"`
	Targets []string `json:"targets,omitempty"`
	Video   bool     `json:"video" example:"false"`
}

// GroupCallActionStruct addresses a live group call and one participant.
type GroupCallActionStruct struct {
	CallID string `json:"callId" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Target string `json:"target,omitempty" example:"5511999999999"`
	Raised bool   `json:"raised,omitempty"`
}

// GroupParticipantInfo is one participant in a group call roster.
type GroupParticipantInfo struct {
	JID        string `json:"jid"`
	PN         string `json:"pn,omitempty"`
	State      string `json:"state"`
	HandRaised bool   `json:"handRaised"`
}

// GroupStateInfo is the API view of a group call's roster.
type GroupStateInfo struct {
	CallID         string                 `json:"callId"`
	TransactionID  uint32                 `json:"transactionId"`
	RekeyRequested bool                   `json:"rekeyRequested"`
	Participants   []GroupParticipantInfo `json:"participants"`
}

// groupHandle is the optional group-call surface of a call handle (*meowcaller.Call
// implements it; 1:1-only test handles need not).
type groupHandle interface {
	GroupState() (meowcaller.GroupCallState, bool)
	AddParticipant(context.Context, string) error
	RingParticipant(context.Context, string) error
	AdmitParticipant(context.Context, string) error
	DenyParticipant(context.Context, string) error
	SetHandRaised(bool) error
	OnParticipantVideoFrame(func(meowcaller.ParticipantVideoFrame))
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

	mu            sync.Mutex
	phase         meowcaller.CallPhase
	bridgeW       *io.PipeWriter
	answered      bool
	endedReported bool
	rec           *recording.Recorder
	group         bool
	groupID       string
}

func (ac *activeCall) activeRecorder() *recording.Recorder {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	return ac.rec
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
		if phase == meowcaller.CallPhaseActive {
			c.reportAnswered(ac)
		}
		if phase == meowcaller.CallPhaseEnded {
			if bw != nil {
				_ = bw.Close()
			}
			c.mu.Lock()
			delete(c.registry, registryKey(ac.instanceID, ac.handle.ID()))
			c.mu.Unlock()
			c.reportEnded(ac, "")
		}
	})
}

func (c *callService) reportAnswered(ac *activeCall) {
	ac.mu.Lock()
	if ac.answered {
		ac.mu.Unlock()
		return
	}
	ac.answered = true
	incoming := ac.incoming
	setup := time.Since(ac.startedAt)
	ac.mu.Unlock()
	if c.observer != nil {
		c.observer.ObserveCallAnswered(ac.instanceID, incoming, setup)
	}
}

// reportEnded reports a call's end exactly once. An empty result is derived
// from whether the call was answered (completed vs unanswered/canceled).
func (c *callService) reportEnded(ac *activeCall, result string) {
	ac.mu.Lock()
	if ac.endedReported {
		ac.mu.Unlock()
		return
	}
	ac.endedReported = true
	answered := ac.answered
	incoming := ac.incoming
	duration := time.Since(ac.startedAt)
	ac.mu.Unlock()
	c.closeActiveRecorder(ac)
	if result == "" {
		if answered {
			result = "completed"
		} else {
			result = "unanswered"
		}
	}
	if c.observer != nil {
		c.observer.ObserveCallEnded(ac.instanceID, incoming, duration, result)
	}
}

// SetRecordingDir enables call recording under dir; an empty dir disables it.
func (c *callService) SetRecordingDir(dir string) {
	c.mu.Lock()
	c.recordingDir = dir
	c.mu.Unlock()
}

func (c *callService) getRecordingDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.recordingDir
}

// SetRecordingStore persists finalized recording metadata (optional).
func (c *callService) SetRecordingStore(store recording.Store) {
	c.mu.Lock()
	c.recordingStore = store
	c.mu.Unlock()
}

func (c *callService) saveRecording(info recording.Info) {
	if info.ID == "" {
		return
	}
	c.mu.RLock()
	store := c.recordingStore
	c.mu.RUnlock()
	if store == nil {
		return
	}
	if err := store.Save(info); err != nil {
		applog.Logger.LogWarn("[CALL] could not persist recording metadata for call %s: %v", info.CallID, err)
	}
}

// ListRecordings returns persisted recording metadata for the instance.
func (c *callService) ListRecordings(instanceID string) ([]recording.Info, error) {
	c.mu.RLock()
	store := c.recordingStore
	c.mu.RUnlock()
	if store == nil {
		return []recording.Info{}, nil
	}
	rows, err := store.List(instanceID)
	if rows == nil {
		rows = []recording.Info{}
	}
	return rows, err
}

func safeRecordingComponent(s string) bool {
	if s == "" || s == "." || s == ".." || strings.Contains(s, "..") {
		return false
	}
	return !strings.ContainsAny(s, `/\`)
}

// OpenRecording opens a recording's audio WAV (kind "" or "audio") or raw H.264
// video (kind "video") for the given instance. Only file base names stored in
// the catalog are accepted, so a crafted id cannot escape the recordings dir.
func (c *callService) OpenRecording(instanceID, id, kind string) (*os.File, fs.FileInfo, string, error) {
	c.mu.RLock()
	store := c.recordingStore
	dir := c.recordingDir
	c.mu.RUnlock()
	if store == nil || dir == "" {
		return nil, nil, "", ErrRecordingNotFound
	}
	info, err := store.Get(instanceID, id)
	if err != nil {
		if errors.Is(err, recording.ErrNotFound) {
			return nil, nil, "", ErrRecordingNotFound
		}
		return nil, nil, "", err
	}
	if kind == "video" {
		if info.VideoFile == "" {
			return nil, nil, "", ErrRecordingNotFound
		}
		if !safeRecordingComponent(info.VideoFile) {
			return nil, nil, "", ErrRecordingNotFound
		}
		f, err := os.Open(filepath.Join(dir, instanceID, info.VideoFile))
		if err != nil {
			return nil, nil, "", ErrRecordingNotFound
		}
		st, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, nil, "", err
		}
		return f, st, "video/h264", nil
	}
	if info.AudioFile == "" || !safeRecordingComponent(info.AudioFile) {
		return nil, nil, "", ErrRecordingNotFound
	}
	f, err := os.Open(filepath.Join(dir, instanceID, info.AudioFile))
	if err != nil {
		return nil, nil, "", ErrRecordingNotFound
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, "", err
	}
	return f, st, "audio/wav", nil
}

// StartRecording starts a WAV/H.264 recording for a tracked call.
func (c *callService) StartRecording(instanceID, callID string) (recording.Info, error) {
	dir := c.getRecordingDir()
	if dir == "" {
		return recording.Info{}, ErrRecordingUnavailable
	}
	ac := c.lookup(instanceID, callID)
	if ac == nil {
		return recording.Info{}, ErrCallNotFound
	}
	ac.mu.Lock()
	if ac.rec != nil {
		ac.mu.Unlock()
		return recording.Info{}, ErrRecordingActive
	}
	rec, err := recording.New(dir, instanceID, callID)
	if err != nil {
		ac.mu.Unlock()
		return recording.Info{}, err
	}
	ac.rec = rec
	ac.mu.Unlock()
	if c.observer != nil {
		c.observer.ObserveCallRecording("started")
	}
	return rec.Info(), nil
}

// StopRecording finalizes a call's active recording and returns its metadata.
func (c *callService) StopRecording(instanceID, callID string) (recording.Info, error) {
	ac := c.lookup(instanceID, callID)
	if ac == nil {
		return recording.Info{}, ErrCallNotFound
	}
	info, err := c.takeAndCloseRecorder(ac)
	if err != nil {
		return recording.Info{}, err
	}
	return info, nil
}

func (c *callService) takeAndCloseRecorder(ac *activeCall) (recording.Info, error) {
	ac.mu.Lock()
	rec := ac.rec
	ac.rec = nil
	ac.mu.Unlock()
	if rec == nil {
		return recording.Info{}, ErrNoActiveRecording
	}
	info, err := rec.Close()
	c.saveRecording(info)
	if c.observer != nil {
		if err != nil {
			c.observer.ObserveCallRecording("error")
		} else {
			c.observer.ObserveCallRecording("stopped")
		}
	}
	return info, err
}

func (c *callService) closeActiveRecorder(ac *activeCall) {
	ac.mu.Lock()
	rec := ac.rec
	ac.rec = nil
	ac.mu.Unlock()
	if rec == nil {
		return
	}
	info, err := rec.Close()
	c.saveRecording(info)
	if err != nil {
		if c.observer != nil {
			c.observer.ObserveCallRecording("error")
		}
		return
	}
	if c.observer != nil {
		c.observer.ObserveCallRecording("stopped")
	}
}

// SetObserver wires lifecycle/media metrics.
func (c *callService) SetObserver(observer Observer) {
	c.observer = observer
}

// ReportBridgeDrop implements BridgeReporter.
func (c *callService) ReportBridgeDrop(kind string) {
	if c.observer != nil {
		c.observer.ObserveCallBridgeDrop(kind)
	}
}

// ReportMediaError implements BridgeReporter.
func (c *callService) ReportMediaError(stage string) {
	if c.observer != nil {
		c.observer.ObserveCallMediaError(stage)
	}
}

func (c *callService) observeFrame(kind string) {
	if c.observer != nil {
		c.observer.ObserveCallBridgeFrame(kind)
	}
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
		Group:     ac.group,
		GroupID:   ac.groupID,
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
	if c.observer != nil {
		c.observer.ObserveCallStarted(instance.Id, false)
	}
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
	c.reportAnswered(ac)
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
	c.reportEnded(ac, "")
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
			c.reportEnded(ac, "")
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
	if _, ok := call.GroupState(); ok {
		ac.group = true
	}
	c.register(ac)
	if c.observer != nil {
		c.observer.ObserveCallStarted(instanceID, true)
	}
}

// bridgeVideoSink forwards peer access units (0x02) and display
// orientation changes (0x04, deduplicated: the engine re-reports the
// same value on every frame that carries the extension) to the browser.
type bridgeVideoSink struct {
	sendFrame    func(kind byte, payload []byte) error
	observe      func(kind string)
	observeError func(stage string)
	onVideo      func(accessUnit []byte)

	mu          sync.Mutex
	orientation int
	sent        bool
}

func (s *bridgeVideoSink) WriteVideo(accessUnit []byte) error {
	if s.onVideo != nil {
		s.onVideo(accessUnit)
	}
	if s.observe != nil {
		s.observe("video_out")
	}
	if err := s.sendFrame(0x02, accessUnit); err != nil {
		if s.observeError != nil {
			s.observeError("video_send_to_browser")
		}
		return err
	}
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
	if s.observe != nil {
		s.observe("orientation")
	}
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
		c.reportAnswered(ac)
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
		if rec := ac.activeRecorder(); rec != nil {
			if err := rec.WriteInbound(buf); err != nil {
				if c.observer != nil {
					c.observer.ObserveCallMediaError("recording_audio")
				}
			}
		}
		c.observeFrame("audio_out")
		_ = sendFrame(0x01, buf)
	}))
	if ac.group {
		if gh, ok := ac.handle.(groupHandle); ok {
			gh.OnParticipantVideoFrame(func(frame meowcaller.ParticipantVideoFrame) {
				if rec := ac.activeRecorder(); rec != nil {
					if err := rec.WriteVideo(frame.AccessUnit); err != nil && c.observer != nil {
						c.observer.ObserveCallMediaError("recording_video")
					}
				}
				c.observeFrame("video_out")
				pid := frame.ParticipantID
				if pid == "" {
					pid = frame.Sender.String()
				}
				// 0x05 frame: uint16 BE participant-id length, participant id bytes,
				// 1 orientation byte (0-3, 0xFF unknown), Annex-B access unit.
				payload := make([]byte, 2+len(pid)+1+len(frame.AccessUnit))
				binary.BigEndian.PutUint16(payload[0:2], uint16(len(pid)))
				copy(payload[2:], pid)
				ori := byte(0xFF)
				if frame.Orientation >= 0 && frame.Orientation <= 3 {
					ori = byte(frame.Orientation)
				}
				payload[2+len(pid)] = ori
				copy(payload[2+len(pid)+1:], frame.AccessUnit)
				if err := sendFrame(0x05, payload); err != nil && c.observer != nil {
					c.observer.ObserveCallMediaError("video_send_to_browser")
				}
			})
		}
	} else {
		ac.handle.ReceiveVideo(&bridgeVideoSink{
			sendFrame: sendFrame,
			observe:   c.observeFrame,
			observeError: func(stage string) {
				if c.observer != nil {
					c.observer.ObserveCallMediaError(stage)
				}
			},
			onVideo: func(accessUnit []byte) {
				if rec := ac.activeRecorder(); rec != nil {
					if err := rec.WriteVideo(accessUnit); err != nil {
						if c.observer != nil {
							c.observer.ObserveCallMediaError("recording_video")
						}
					}
				}
			},
		})
	}
	// Peer PLI/FIR: ask the browser encoder for an IDR on the next frame
	// (frame kind 0x03 with no payload is the keyframe-request control).
	ac.handle.OnVideoKeyframeRequest(func() {
		if c.observer != nil {
			c.observer.ObserveCallVideoKeyframeRequest()
		}
		c.observeFrame("keyframe_request")
		_ = sendFrame(0x03, nil)
	})

	pushAudio = func(data []byte) error {
		if rec := ac.activeRecorder(); rec != nil {
			if err := rec.WriteOutbound(data); err != nil {
				if c.observer != nil {
					c.observer.ObserveCallMediaError("recording_audio")
				}
			}
		}
		c.observeFrame("audio_in")
		_, err := pipeW.Write(data)
		return err
	}
	pushVideo = func(au []byte) error {
		c.observeFrame("video_in")
		err := ac.handle.SendVideo(au)
		if err != nil && c.observer != nil {
			c.observer.ObserveCallMediaError("video_send")
		}
		return err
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

// StartGroupCall places an outbound group call to a WhatsApp group's remote
// roster (GroupID) or to 2+ ad-hoc Targets.
func (c *callService) StartGroupCall(data *StartGroupCallStruct, instance *instance_model.Instance) (*CallInfo, error) {
	if data == nil {
		return nil, errors.New("group call data is required")
	}
	mc, err := c.callClient(instance)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var call *meowcaller.Call
	if data.GroupID != "" {
		call, err = mc.GroupCallByIDWithOptions(ctx, data.GroupID, meowcaller.GroupCallOptions{Video: data.Video})
	} else {
		if len(data.Targets) < 2 {
			return nil, errors.New("group call requires groupId or at least two targets")
		}
		call, err = mc.GroupCallWithOptions(ctx, data.Targets, meowcaller.GroupCallOptions{Video: data.Video})
	}
	if err != nil {
		return nil, err
	}
	ac := &activeCall{
		instanceID: instance.Id,
		handle:     call,
		startedAt:  time.Now(),
		group:      true,
		groupID:    data.GroupID,
	}
	c.register(ac)
	if c.observer != nil {
		c.observer.ObserveCallStarted(instance.Id, false)
	}
	return c.info(ac), nil
}

func (c *callService) groupAction(data *GroupCallActionStruct, instance *instance_model.Instance, fn func(groupHandle) error) error {
	if data == nil || data.CallID == "" {
		return errors.New("callId is required")
	}
	ac := c.lookup(instance.Id, data.CallID)
	if ac == nil {
		return ErrCallNotFound
	}
	gh, ok := ac.handle.(groupHandle)
	if !ok {
		return errors.New("call is not a group call")
	}
	return fn(gh)
}

func (c *callService) GroupCallAddParticipant(data *GroupCallActionStruct, instance *instance_model.Instance) error {
	if data == nil || data.Target == "" {
		return errors.New("target is required")
	}
	return c.groupAction(data, instance, func(gh groupHandle) error {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return gh.AddParticipant(ctx, data.Target)
	})
}

func (c *callService) GroupCallRingParticipant(data *GroupCallActionStruct, instance *instance_model.Instance) error {
	if data == nil || data.Target == "" {
		return errors.New("target is required")
	}
	return c.groupAction(data, instance, func(gh groupHandle) error {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return gh.RingParticipant(ctx, data.Target)
	})
}

func (c *callService) GroupCallAdmit(data *GroupCallActionStruct, instance *instance_model.Instance) error {
	if data == nil || data.Target == "" {
		return errors.New("target is required")
	}
	return c.groupAction(data, instance, func(gh groupHandle) error {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return gh.AdmitParticipant(ctx, data.Target)
	})
}

func (c *callService) GroupCallDeny(data *GroupCallActionStruct, instance *instance_model.Instance) error {
	if data == nil || data.Target == "" {
		return errors.New("target is required")
	}
	return c.groupAction(data, instance, func(gh groupHandle) error {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return gh.DenyParticipant(ctx, data.Target)
	})
}

func (c *callService) GroupCallSetHand(data *GroupCallActionStruct, instance *instance_model.Instance) error {
	return c.groupAction(data, instance, func(gh groupHandle) error {
		return gh.SetHandRaised(data.Raised)
	})
}

func (c *callService) GroupCallState(data *GroupCallActionStruct, instance *instance_model.Instance) (*GroupStateInfo, error) {
	if data == nil || data.CallID == "" {
		return nil, errors.New("callId is required")
	}
	ac := c.lookup(instance.Id, data.CallID)
	if ac == nil {
		return nil, ErrCallNotFound
	}
	gh, ok := ac.handle.(groupHandle)
	if !ok {
		return nil, errors.New("call is not a group call")
	}
	state, ok := gh.GroupState()
	if !ok {
		return &GroupStateInfo{CallID: data.CallID, Participants: []GroupParticipantInfo{}}, nil
	}
	out := &GroupStateInfo{
		CallID:         data.CallID,
		TransactionID:  state.TransactionID,
		RekeyRequested: state.RekeyRequested,
		Participants:   make([]GroupParticipantInfo, 0, len(state.Participants)),
	}
	for _, p := range state.Participants {
		out.Participants = append(out.Participants, GroupParticipantInfo{
			JID:        p.JID.String(),
			PN:         p.PN.String(),
			State:      p.State,
			HandRaised: p.HandRaised,
		})
	}
	return out, nil
}

func (c *callService) rejectTracked(ac *activeCall) error {
	err := ac.handle.Reject()
	c.forget(ac.instanceID, ac.handle.ID())
	c.reportEnded(ac, "rejected")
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
