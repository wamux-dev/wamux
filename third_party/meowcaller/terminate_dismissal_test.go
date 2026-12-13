package meowcaller

import "testing"

// WaMux patch regression tests: an accepted/rejected_elsewhere dismissal is
// addressed to the callee account's other devices, but WhatsApp fans call
// stanzas out to every device. A device that already accepted must ignore
// it; a device that is still ringing must end as before.

func TestDismissalTerminateIgnoredAfterAccept(t *testing.T) {
	for _, reason := range []string{terminateReasonAcceptedElsewhere, terminateReasonRejectedElsewhere} {
		for _, phase := range []CallPhase{CallPhaseConnecting, CallPhaseActive} {
			eng, call := testEngineWithOutgoingCall()
			eng.calls["CID"].direction = CallDirectionIncoming
			call.phase = phase
			eng.onTerminate("CID", reason)
			if call.State() == CallPhaseEnded {
				t.Fatalf("dismissal (%s) at phase %v ended a call this device accepted", reason, phase)
			}
			if _, ok := eng.calls["CID"]; !ok {
				t.Fatalf("dismissal (%s) at phase %v removed the live call", reason, phase)
			}
		}
	}
}

func TestDismissalTerminateStillEndsRingingCall(t *testing.T) {
	eng, call := testEngineWithOutgoingCall()
	eng.calls["CID"].direction = CallDirectionIncoming
	call.phase = CallPhaseRinging
	eng.onTerminate("CID", terminateReasonAcceptedElsewhere)
	if call.State() != CallPhaseEnded {
		t.Fatal("dismissal did not end a call that is still ringing here")
	}
}

// Both sides receive the same endpoint list. The caller must allocate the
// FNA-marked relay too, or the two sides land on different relays and no
// media bridges (found live instance-to-instance).
func TestGetMediaRelayEndpointPrefersFNAForBothDirections(t *testing.T) {
	rd := &relayData{endpoints: []relayEndpoint{
		{relayName: "near-nonfna", authTokenID: 1, tokenID: 2},
		{relayName: "assigned-fna", isFNA: true, tokenID: 0},
		{relayName: "far-nonfna", authTokenID: 1, tokenID: 1},
	}}
	for _, inbound := range []bool{false, true} {
		if ep := getMediaRelayEndpoint(rd, inbound); ep == nil || ep.relayName != "assigned-fna" {
			t.Fatalf("inbound=%v: got %+v, want the FNA endpoint", inbound, ep)
		}
	}

	rd.endpoints[1].isFNA = false
	if ep := getMediaRelayEndpoint(rd, false); ep == nil || ep.relayName != "near-nonfna" {
		t.Fatalf("no FNA: got %+v, want first non-FNA with auth token", ep)
	}
}

// Outgoing calls stay in Calling until first RTP (no Calling->Connecting
// transition), so the guard must also honor peer acceptance — the echo of
// our own sibling dismissal otherwise tears the call down right after the
// peer answers (found live instance->phone).
func TestOutgoingDismissalIgnoredAfterPeerAccepts(t *testing.T) {
	eng, call := testEngineWithOutgoingCall()
	call.phase = CallPhaseCalling
	call.markPeerAccepted()
	eng.onTerminate("CID", terminateReasonAcceptedElsewhere)
	if call.State() == CallPhaseEnded {
		t.Fatal("dismissal ended an outgoing call the peer already accepted")
	}
	if _, ok := eng.calls["CID"]; !ok {
		t.Fatal("dismissal removed the live outgoing call")
	}

	eng, call = testEngineWithOutgoingCall()
	call.phase = CallPhaseCalling
	eng.onTerminate("CID", terminateReasonAcceptedElsewhere)
	if call.State() != CallPhaseEnded {
		t.Fatal("dismissal did not end an outgoing call with no acceptance yet")
	}
}

func TestGenuineTerminateStillEndsAcceptedCall(t *testing.T) {
	for _, reason := range []string{"ended", ""} {
		eng, call := testEngineWithOutgoingCall()
		eng.calls["CID"].direction = CallDirectionIncoming
		call.phase = CallPhaseActive
		eng.onTerminate("CID", reason)
		if call.State() != CallPhaseEnded {
			t.Fatalf("terminate %q did not end an accepted call", reason)
		}
	}
}
