package group_service

import (
	"strings"
	"testing"

	waBinary "github.com/polymorfa/hypermeow/binary"
	"github.com/polymorfa/hypermeow/types"
)

func TestNormalizeMemberTag(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr string
	}{
		{"  Manager  ", "Manager", ""},
		{"", "", ""},
		{"   ", "", ""},
		{"A", "", "between 2 and 30"},
		{strings.Repeat("x", 31), "", "between 2 and 30"},
		{"bad@tag", "", "must not contain"},
		{"bad/tag", "", "must not contain"},
		{"bad\\tag", "", "must not contain"},
		{"line\nbreak", "", "control"},
	}
	for _, tc := range cases {
		got, err := normalizeMemberTag(tc.in)
		if tc.wantErr == "" {
			if err != nil || got != tc.want {
				t.Errorf("normalizeMemberTag(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("normalizeMemberTag(%q) err = %v, want %q", tc.in, err, tc.wantErr)
		}
	}
}

func TestParseGroupParticipantTags(t *testing.T) {
	lid := types.NewJID("1234567890", types.HiddenUserServer)
	pn := types.NewJID("5511999999999", types.DefaultUserServer)
	group := waBinary.Node{Tag: "group", Content: []waBinary.Node{
		{Tag: "participant", Attrs: waBinary.Attrs{
			"jid":                     lid,
			"phone_number":            pn,
			"participant_label":       "Manager",
			"participant_label_mtime": "1767225600",
		}},
		{Tag: "participant", Attrs: waBinary.Attrs{"jid": pn}},
	}}
	tags := parseGroupParticipantTags(&group)
	if len(tags) != 1 {
		t.Fatalf("tags = %+v, want 1", tags)
	}
	got := tags[0]
	if got.ID != lid.String() || got.PhoneNumber != pn.String() || got.Tag != "Manager" || got.Timestamp != 1767225600 {
		t.Fatalf("tag = %+v", got)
	}
	if got := parseGroupParticipantTags(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil group tags = %v, want empty non-nil", got)
	}
}
