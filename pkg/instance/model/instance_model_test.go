package instance_model

import "testing"

func TestBeforeCreateGeneratesIDWhenEmpty(t *testing.T) {
	m := &Instance{}
	if err := m.BeforeCreate(nil); err != nil {
		t.Fatal(err)
	}
	if m.Id == "" {
		t.Fatal("expected a generated id")
	}
}

// An existing id must survive insert (e.g. an imported/preselected id), unlike
// the label/message hooks which always overwrite.
func TestBeforeCreatePreservesExistingID(t *testing.T) {
	m := &Instance{Id: "keep-me"}
	if err := m.BeforeCreate(nil); err != nil {
		t.Fatal(err)
	}
	if m.Id != "keep-me" {
		t.Fatalf("id = %q, want keep-me", m.Id)
	}
}

func TestBoolPtr(t *testing.T) {
	p := BoolPtr(true)
	if p == nil || !*p {
		t.Fatalf("BoolPtr(true) = %v", p)
	}
	if q := BoolPtr(false); q == nil || *q {
		t.Fatalf("BoolPtr(false) = %v", q)
	}
}

func TestBehaviorAndWebhookSettingsHelpers(t *testing.T) {
	if !(&Instance{}).SyncFullHistoryEnabled() {
		t.Fatal("default SyncFullHistory must be enabled")
	}
	off, on := false, true
	if (&Instance{SyncFullHistory: &off}).SyncFullHistoryEnabled() {
		t.Fatal("SyncFullHistory false ignored")
	}
	if !(&Instance{SyncFullHistory: &on}).SyncFullHistoryEnabled() {
		t.Fatal("SyncFullHistory true ignored")
	}
	if !(&Instance{}).WebhookBase64Enabled(true) || (&Instance{}).WebhookBase64Enabled(false) {
		t.Fatal("nil WebhookBase64 must inherit the fallback")
	}
	if (&Instance{WebhookBase64: &off}).WebhookBase64Enabled(true) {
		t.Fatal("WebhookBase64 false override ignored")
	}
	if !(&Instance{WebhookBase64: &on}).WebhookBase64Enabled(false) {
		t.Fatal("WebhookBase64 true override ignored")
	}
}

func TestIsPaired(t *testing.T) {
	tests := []struct {
		name     string
		instance *Instance
		want     bool
	}{
		{name: "nil receiver", instance: nil, want: false},
		{name: "no jid", instance: &Instance{}, want: false},
		{name: "logged out clears jid", instance: &Instance{Jid: ""}, want: false},
		{name: "paired", instance: &Instance{Jid: "5511999999999@s.whatsapp.net"}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.instance.IsPaired(); got != tt.want {
				t.Fatalf("IsPaired() = %v, want %v", got, tt.want)
			}
		})
	}
}
