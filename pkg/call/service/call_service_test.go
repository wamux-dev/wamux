package call_service

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/polymorfa/hypermeow/types"
	meowcaller "github.com/purpshell/meowcaller"
	"github.com/wamux-dev/wamux/pkg/call/recording"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
)

type fakeHandle struct {
	id          string
	peer        types.JID
	phase       meowcaller.CallPhase
	video       bool
	answered    bool
	rejected    bool
	hungup      bool
	onState     func(meowcaller.CallPhase)
	keyframeReq func()
	source      meowcaller.AudioSource
	sink        meowcaller.AudioSink
	videoSnk    meowcaller.VideoSink
}

func (f *fakeHandle) ID() string                  { return f.id }
func (f *fakeHandle) Peer() types.JID             { return f.peer }
func (f *fakeHandle) State() meowcaller.CallPhase { return f.phase }
func (f *fakeHandle) IsVideo() bool               { return f.video }
func (f *fakeHandle) Answer() error               { f.answered = true; return nil }
func (f *fakeHandle) Reject() error               { f.rejected = true; return nil }
func (f *fakeHandle) Hangup() error               { f.hungup = true; return nil }
func (f *fakeHandle) SendVideo([]byte) error      { return nil }
func (f *fakeHandle) OnStateChange(fn func(meowcaller.CallPhase)) {
	f.onState = fn
}
func (f *fakeHandle) Play(src meowcaller.AudioSource) *meowcaller.Player {
	f.source = src
	return nil
}
func (f *fakeHandle) Receive(sink meowcaller.AudioSink)      { f.sink = sink }
func (f *fakeHandle) ReceiveVideo(sink meowcaller.VideoSink) { f.videoSnk = sink }
func (f *fakeHandle) OnVideoKeyframeRequest(fn func())       { f.keyframeReq = fn }
func (f *fakeHandle) setPhase(p meowcaller.CallPhase) {
	f.phase = p
	if f.onState != nil {
		f.onState(p)
	}
}

func newTestService() *callService {
	return &callService{registry: map[string]*activeCall{}}
}

func inst(id string) *instance_model.Instance { return &instance_model.Instance{Id: id} }

func TestRegistryLifecycle(t *testing.T) {
	svc := newTestService()
	h := &fakeHandle{id: "call-1", peer: types.NewJID("5511999999999", types.DefaultUserServer), phase: meowcaller.CallPhaseRinging}
	svc.register(&activeCall{instanceID: "inst-1", handle: h, incoming: true, startedAt: time.Now()})

	info, err := svc.AcceptCall(&CallIDStruct{CallID: "call-1"}, inst("inst-1"))
	if err != nil || !h.answered {
		t.Fatalf("accept: info=%+v err=%v answered=%v", info, err, h.answered)
	}
	if info.State != "ringing" || info.Peer != "5511999999999@s.whatsapp.net" || !info.Incoming {
		t.Fatalf("info = %+v", info)
	}
	if list := svc.ListActiveCalls(inst("inst-1")); len(list) != 1 {
		t.Fatalf("active = %d", len(list))
	}
	if err := svc.EndCall(&CallIDStruct{CallID: "call-1"}, inst("inst-1")); err != nil || !h.hungup {
		t.Fatalf("end: err=%v hungup=%v", err, h.hungup)
	}
	if _, err := svc.AcceptCall(&CallIDStruct{CallID: "missing"}, inst("inst-1")); !errors.Is(err, ErrCallNotFound) {
		t.Fatalf("missing accept err = %v", err)
	}

	h.setPhase(meowcaller.CallPhaseEnded)
	if list := svc.ListActiveCalls(inst("inst-1")); len(list) != 0 {
		t.Fatalf("after ended active = %d", len(list))
	}
}

func TestAttachMediaAnswersAndPumpsPCM(t *testing.T) {
	svc := newTestService()
	h := &fakeHandle{id: "call-2", phase: meowcaller.CallPhaseRinging}
	svc.register(&activeCall{instanceID: "inst-1", handle: h, incoming: true, startedAt: time.Now()})

	type sentFrame struct {
		kind byte
		data []byte
	}
	var sent []sentFrame
	pushAudio, _, detach, err := svc.AttachMedia("inst-1", "call-2", func(kind byte, payload []byte) error {
		sent = append(sent, sentFrame{kind, append([]byte(nil), payload...)})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer detach()
	if !h.answered {
		t.Fatal("attaching media to a ringing call must answer it")
	}
	if h.source == nil || h.sink == nil || h.videoSnk == nil {
		t.Fatal("bridge sinks/source not wired")
	}

	// Outbound: one full PCM frame (960 samples) in → source frame out.
	pcm := make([]byte, meowcaller.FrameSamples*2)
	binary.LittleEndian.PutUint16(pcm[0:], uint16(int16(16384))) // 0.5
	binary.LittleEndian.PutUint16(pcm[2:], uint16(0xC000))       // -0.5
	go func() { _ = pushAudio(pcm) }()
	frame, err := h.source.ReadFrame()
	if err != nil {
		t.Fatal(err)
	}
	if len(frame) != meowcaller.FrameSamples {
		t.Fatalf("frame samples = %d", len(frame))
	}
	if frame[0] != 0.5 || frame[1] != -0.5 {
		t.Fatalf("frame[0..1] = %v, %v", frame[0], frame[1])
	}

	// Inbound: sink floats → PCM bytes out via sendFrame.
	if err := h.sink.WriteFrame([]float32{0.5, -0.5, 0}); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0].kind != 0x01 {
		t.Fatalf("sent = %v", sent)
	}
	if got := int16(binary.LittleEndian.Uint16(sent[0].data[0:])); got != 16384 {
		t.Fatalf("first sample = %d, want 16384", got)
	}
	if got := int16(binary.LittleEndian.Uint16(sent[0].data[2:])); got != -16384 {
		t.Fatalf("second sample = %d, want -16384", got)
	}

	// Peer PLI/FIR surfaces as a payload-less 0x03 control frame so the
	// browser encoder can force an IDR.
	if h.keyframeReq == nil {
		t.Fatal("keyframe request callback not registered")
	}
	h.keyframeReq()
	if len(sent) != 2 || sent[1].kind != 0x03 || len(sent[1].data) != 0 {
		t.Fatalf("sent after keyframe request = %v", sent)
	}
}

func TestAttachMediaForwardsOrientation(t *testing.T) {
	svc := newTestService()
	h := &fakeHandle{id: "call-3", phase: meowcaller.CallPhaseActive}
	svc.register(&activeCall{instanceID: "inst-1", handle: h, startedAt: time.Now()})

	type sentFrame struct {
		kind byte
		data []byte
	}
	var sent []sentFrame
	_, _, detach, err := svc.AttachMedia("inst-1", "call-3", func(kind byte, payload []byte) error {
		sent = append(sent, sentFrame{kind, append([]byte(nil), payload...)})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer detach()

	sink, ok := h.videoSnk.(meowcaller.VideoOrientationSink)
	if !ok {
		t.Fatal("bridge sink does not implement VideoOrientationSink")
	}
	sink.SetOrientation(1)
	if len(sent) != 1 || sent[0].kind != 0x04 || len(sent[0].data) != 1 || sent[0].data[0] != 1 {
		t.Fatalf("orientation frame = %v, want one 0x04 [1]", sent)
	}
	// Re-reporting the same value (the engine does this per frame) is deduped.
	sink.SetOrientation(1)
	if len(sent) != 1 {
		t.Fatalf("duplicate orientation emitted: %v", sent)
	}
	// Rotation changes go out again, normalized into 0..3.
	sink.SetOrientation(6)
	if len(sent) != 2 || sent[1].kind != 0x04 || sent[1].data[0] != 2 {
		t.Fatalf("normalized orientation frame = %v", sent)
	}
	// Access units still flow as 0x02 through the same sink.
	if err := h.videoSnk.WriteVideo([]byte{0, 0, 0, 1, 0x67}); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 3 || sent[2].kind != 0x02 {
		t.Fatalf("video frame after orientation = %v", sent)
	}
}

type fakeRecStore struct {
	saved []recording.Info
}

func (f *fakeRecStore) Save(info recording.Info) error {
	f.saved = append(f.saved, info)
	return nil
}
func (f *fakeRecStore) List(string) ([]recording.Info, error) { return f.saved, nil }
func (f *fakeRecStore) ListByCall(string, string) ([]recording.Info, error) {
	return f.saved, nil
}
func (f *fakeRecStore) Get(instanceID, id string) (recording.Info, error) {
	for _, info := range f.saved {
		if info.InstanceID == instanceID && info.ID == id {
			return info, nil
		}
	}
	return recording.Info{}, recording.ErrNotFound
}

type fakeCallObserver struct {
	started, answered, ended int
	frames, drops, keyframes int
	mediaErrors              int
	recordings               []string
}

func (f *fakeCallObserver) ObserveCallStarted(string, bool) { f.started++ }
func (f *fakeCallObserver) ObserveCallAnswered(string, bool, time.Duration) {
	f.answered++
}
func (f *fakeCallObserver) ObserveCallEnded(string, bool, time.Duration, string) {
	f.ended++
}
func (f *fakeCallObserver) ObserveCallBridgeFrame(string) { f.frames++ }
func (f *fakeCallObserver) ObserveCallBridgeDrop(string)  { f.drops++ }
func (f *fakeCallObserver) ObserveCallVideoKeyframeRequest() {
	f.keyframes++
}
func (f *fakeCallObserver) ObserveCallMediaError(string) { f.mediaErrors++ }
func (f *fakeCallObserver) ObserveCallRecording(result string) {
	f.recordings = append(f.recordings, result)
}

func TestRecordingAndObserverLifecycle(t *testing.T) {
	dir := t.TempDir()
	svc := newTestService()
	obs := &fakeCallObserver{}
	svc.SetObserver(obs)
	svc.SetRecordingDir(dir)
	store := &fakeRecStore{}
	svc.SetRecordingStore(store)

	h := &fakeHandle{id: "call-rec", phase: meowcaller.CallPhaseRinging}
	svc.register(&activeCall{instanceID: "inst-1", handle: h, incoming: true, startedAt: time.Now()})

	if _, err := svc.AcceptCall(&CallIDStruct{CallID: "call-rec"}, inst("inst-1")); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if obs.answered != 1 {
		t.Fatalf("answered observer calls = %d, want 1", obs.answered)
	}

	if _, err := svc.StartRecording("inst-1", "call-rec"); err != nil {
		t.Fatalf("start recording: %v", err)
	}
	if _, err := svc.StartRecording("inst-1", "call-rec"); !errors.Is(err, ErrRecordingActive) {
		t.Fatalf("second start err = %v, want ErrRecordingActive", err)
	}

	_, _, detach, err := svc.AttachMedia("inst-1", "call-rec", func(byte, []byte) error { return nil })
	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	defer detach()

	if err := h.sink.WriteFrame([]float32{0.5, -0.5}); err != nil {
		t.Fatal(err)
	}
	if err := h.videoSnk.WriteVideo([]byte{0, 0, 0, 1, 0x65}); err != nil {
		t.Fatal(err)
	}
	h.keyframeReq()

	info, err := svc.StopRecording("inst-1", "call-rec")
	if err != nil {
		t.Fatalf("stop recording: %v", err)
	}
	if info.AudioBytes != 4 || info.VideoBytes != 5 {
		t.Fatalf("recording bytes audio=%d video=%d", info.AudioBytes, info.VideoBytes)
	}
	if _, err := os.Stat(filepath.Join(dir, "inst-1", info.AudioFile)); err != nil {
		t.Fatalf("audio file missing: %v", err)
	}
	if _, err := svc.StopRecording("inst-1", "call-rec"); !errors.Is(err, ErrNoActiveRecording) {
		t.Fatalf("second stop err = %v, want ErrNoActiveRecording", err)
	}
	if len(store.saved) != 1 || store.saved[0].ID == "" {
		t.Fatalf("recording metadata not persisted: %+v", store.saved)
	}
	list, err := svc.ListRecordings("inst-1")
	if err != nil || len(list) != 1 {
		t.Fatalf("ListRecordings = %+v err=%v", list, err)
	}
	rf, rinfo, mimeType, err := svc.OpenRecording("inst-1", info.ID, "audio")
	if err != nil || rinfo == nil || mimeType != "audio/wav" || rinfo.Size() != info.AudioBytes+44 {
		t.Fatalf("OpenRecording audio = info=%v mime=%q err=%v", rinfo, mimeType, err)
	}
	rf.Close()
	if _, _, vMime, err := svc.OpenRecording("inst-1", info.ID, "video"); err != nil || vMime != "video/h264" {
		t.Fatalf("OpenRecording video mime=%q err=%v", vMime, err)
	}
	if _, _, _, err := svc.OpenRecording("inst-2", info.ID, "audio"); !errors.Is(err, ErrRecordingNotFound) {
		t.Fatalf("cross-instance OpenRecording err = %v", err)
	}
	if obs.keyframes != 1 || obs.frames < 3 {
		t.Fatalf("observer frames=%d keyframes=%d", obs.frames, obs.keyframes)
	}
	if len(obs.recordings) != 2 || obs.recordings[0] != "started" || obs.recordings[1] != "stopped" {
		t.Fatalf("recording observer = %v", obs.recordings)
	}

	if err := svc.EndCall(&CallIDStruct{CallID: "call-rec"}, inst("inst-1")); err != nil {
		t.Fatal(err)
	}
	if obs.ended != 1 {
		t.Fatalf("ended observer calls = %d, want 1", obs.ended)
	}
}

func TestRecordingDisabledReturnsErr(t *testing.T) {
	svc := newTestService()
	h := &fakeHandle{id: "c", phase: meowcaller.CallPhaseActive}
	svc.register(&activeCall{instanceID: "inst-1", handle: h, startedAt: time.Now()})
	if _, err := svc.StartRecording("inst-1", "c"); !errors.Is(err, ErrRecordingUnavailable) {
		t.Fatalf("err = %v, want ErrRecordingUnavailable", err)
	}
}

type fakeGroupHandle struct {
	*fakeHandle
	groupState    meowcaller.GroupCallState
	hasGroupState bool
	added, rung   []string
	admitted      []string
	denied        []string
	hand          bool
	participantFn func(meowcaller.ParticipantVideoFrame)
}

func (f *fakeGroupHandle) GroupState() (meowcaller.GroupCallState, bool) {
	return f.groupState, f.hasGroupState
}
func (f *fakeGroupHandle) AddParticipant(_ context.Context, t string) error {
	f.added = append(f.added, t)
	return nil
}
func (f *fakeGroupHandle) RingParticipant(_ context.Context, t string) error {
	f.rung = append(f.rung, t)
	return nil
}
func (f *fakeGroupHandle) AdmitParticipant(_ context.Context, t string) error {
	f.admitted = append(f.admitted, t)
	return nil
}
func (f *fakeGroupHandle) DenyParticipant(_ context.Context, t string) error {
	f.denied = append(f.denied, t)
	return nil
}
func (f *fakeGroupHandle) SetHandRaised(r bool) error { f.hand = r; return nil }
func (f *fakeGroupHandle) OnParticipantVideoFrame(fn func(meowcaller.ParticipantVideoFrame)) {
	f.participantFn = fn
}

func TestGroupCallControlAndParticipantVideoFrame(t *testing.T) {
	svc := newTestService()
	base := &fakeHandle{id: "grp-1", phase: meowcaller.CallPhaseActive}
	peer := types.NewJID("200", types.HiddenUserServer)
	gh := &fakeGroupHandle{
		fakeHandle:    base,
		hasGroupState: true,
		groupState: meowcaller.GroupCallState{
			TransactionID: 7,
			Participants: []meowcaller.GroupCallParticipant{
				{JID: peer, State: "connected", HandRaised: true},
			},
		},
	}
	svc.register(&activeCall{instanceID: "inst-1", handle: gh, startedAt: time.Now(), group: true})

	state, err := svc.GroupCallState(&GroupCallActionStruct{CallID: "grp-1"}, inst("inst-1"))
	if err != nil {
		t.Fatalf("GroupCallState: %v", err)
	}
	if state.TransactionID != 7 || len(state.Participants) != 1 || !state.Participants[0].HandRaised {
		t.Fatalf("state = %+v", state)
	}

	act := &GroupCallActionStruct{CallID: "grp-1", Target: "5511999999999", Raised: true}
	if err := svc.GroupCallAddParticipant(act, inst("inst-1")); err != nil {
		t.Fatal(err)
	}
	if err := svc.GroupCallRingParticipant(act, inst("inst-1")); err != nil {
		t.Fatal(err)
	}
	if err := svc.GroupCallAdmit(act, inst("inst-1")); err != nil {
		t.Fatal(err)
	}
	if err := svc.GroupCallDeny(act, inst("inst-1")); err != nil {
		t.Fatal(err)
	}
	if err := svc.GroupCallSetHand(act, inst("inst-1")); err != nil {
		t.Fatal(err)
	}
	if len(gh.added) != 1 || len(gh.rung) != 1 || len(gh.admitted) != 1 || len(gh.denied) != 1 || !gh.hand {
		t.Fatalf("group actions: added=%v rung=%v admitted=%v denied=%v hand=%v", gh.added, gh.rung, gh.admitted, gh.denied, gh.hand)
	}

	type sentFrame struct {
		kind byte
		data []byte
	}
	var sent []sentFrame
	_, _, detach, err := svc.AttachMedia("inst-1", "grp-1", func(kind byte, p []byte) error {
		sent = append(sent, sentFrame{kind, append([]byte(nil), p...)})
		return nil
	})
	if err != nil {
		t.Fatalf("AttachMedia: %v", err)
	}
	defer detach()
	if gh.participantFn == nil {
		t.Fatal("participant video callback not registered for group call")
	}
	gh.participantFn(meowcaller.ParticipantVideoFrame{
		ParticipantID: "300:4@lid",
		Orientation:   2,
		AccessUnit:    []byte{0, 0, 0, 1, 0x65},
	})
	if len(sent) != 1 || sent[0].kind != 0x05 {
		t.Fatalf("sent = %+v", sent)
	}
	payload := sent[0].data
	pidLen := int(binary.BigEndian.Uint16(payload[0:2]))
	pid := string(payload[2 : 2+pidLen])
	ori := payload[2+pidLen]
	au := payload[2+pidLen+1:]
	if pid != "300:4@lid" || ori != 2 || len(au) != 5 || au[4] != 0x65 {
		t.Fatalf("0x05 payload: pid=%q ori=%d au=%x", pid, ori, au)
	}
}
