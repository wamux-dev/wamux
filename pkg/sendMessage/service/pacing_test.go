package send_service

import (
	"testing"
	"time"

	config "github.com/felipeestevanatto/wamux/pkg/config"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
)

func TestEffectivePacingInstanceWinsOverConfig(t *testing.T) {
	s := &sendService{config: &config.Config{SendDelayMs: 100, SendJitterMs: 50}}
	inst := &instance_model.Instance{SendDelayMs: 10, SendJitterMs: 5}
	base, jitter := s.effectivePacing(inst)
	if base != 10 || jitter != 5 {
		t.Fatalf("instance pacing = (%d, %d), want (10, 5)", base, jitter)
	}
}

func TestEffectivePacingFallsBackToConfig(t *testing.T) {
	s := &sendService{config: &config.Config{SendDelayMs: 100, SendJitterMs: 50}}
	base, jitter := s.effectivePacing(&instance_model.Instance{})
	if base != 100 || jitter != 50 {
		t.Fatalf("fallback pacing = (%d, %d), want (100, 50)", base, jitter)
	}
}

func TestEffectivePacingClamps(t *testing.T) {
	s := &sendService{}
	base, jitter := s.effectivePacing(&instance_model.Instance{SendDelayMs: -5, SendJitterMs: 999_999})
	if base != 0 || jitter != maxPacingMs {
		t.Fatalf("clamped = (%d, %d), want (0, %d)", base, jitter, maxPacingMs)
	}
}

func TestPacingSlotSpacesReservations(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	half := func() float64 { return 0.5 }

	// Idle instance: slot in the past, send immediately.
	wait, slot := pacingSlot(now.Add(-time.Hour), now, 100, 100, half)
	if wait != 0 || !slot.Equal(now) {
		t.Fatalf("idle slot = (wait %v, slot %v), want immediate", wait, slot)
	}

	// First send reserves now+base+jitter/2 = now+150ms; it waits for it
	// only when the reservation itself is in the future relative to an
	// earlier last slot — simulate a send 50ms after the previous one.
	last := now
	wait, slot = pacingSlot(last, now.Add(50*time.Millisecond), 100, 100, half)
	if wait != 100*time.Millisecond {
		t.Fatalf("queued wait = %v, want 100ms", wait)
	}
	if want := last.Add(150 * time.Millisecond); !slot.Equal(want) {
		t.Fatalf("slot = %v, want %v", slot, want)
	}

	// Next reservation queues behind the previous slot.
	wait2, slot2 := pacingSlot(slot, now.Add(60*time.Millisecond), 100, 100, half)
	if want := slot.Add(150 * time.Millisecond); !slot2.Equal(want) {
		t.Fatalf("second slot = %v, want %v (wait %v)", slot2, want, wait2)
	}
}

func TestSendPacingDelaysSubsequentSends(t *testing.T) {
	h := newSendHarness(t)
	h.instance.SendDelayMs = 40

	start := time.Now()
	if _, err := h.SendText(&TextStruct{Number: testNumber, Text: "one", FormatJid: raw()}, h.instance); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SendText(&TextStruct{Number: testNumber, Text: "two", FormatJid: raw()}, h.instance); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 35*time.Millisecond {
		t.Fatalf("two paced sends took %v, want >= 35ms of pacing", elapsed)
	}
}
