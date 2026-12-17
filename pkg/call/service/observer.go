package call_service

import "time"

// Observer receives call lifecycle and media bridge events for metrics and
// recording bookkeeping. All methods must be safe to call on a nil receiver;
// implementations should be cheap because they run on media callbacks.
type Observer interface {
	ObserveCallStarted(instanceID string, incoming bool)
	ObserveCallAnswered(instanceID string, incoming bool, setup time.Duration)
	ObserveCallEnded(instanceID string, incoming bool, duration time.Duration, result string)
	ObserveCallBridgeFrame(kind string)
	ObserveCallBridgeDrop(kind string)
	ObserveCallVideoKeyframeRequest()
	ObserveCallMediaError(stage string)
	ObserveCallRecording(result string)
}
