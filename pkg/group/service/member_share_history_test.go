package group_service

import (
	"strings"
	"testing"

	waBinary "github.com/polymorfa/hypermeow/binary"
)

func TestMemberShareHistoryModeWire(t *testing.T) {
	if got := memberShareHistoryModeWire(true); got != "ALL_MEMBER_SHARE" {
		t.Fatalf("true wire = %q", got)
	}
	if got := memberShareHistoryModeWire(false); got != "ADMIN_SHARE" {
		t.Fatalf("false wire = %q", got)
	}
	if !parseMemberShareHistoryModeWire("all_member_share") || parseMemberShareHistoryModeWire("ADMIN_SHARE") {
		t.Fatal("wire parse mismatch")
	}
}

func TestMemberShareHistoryModeFromNode(t *testing.T) {
	group := waBinary.Node{Tag: "group", Content: []waBinary.Node{
		{Tag: "member_share_group_history_mode", Content: []byte("all_member_share")},
	}}
	mode, ok := memberShareHistoryModeFromNode(&group)
	if !ok || !parseMemberShareHistoryModeWire(mode) {
		t.Fatalf("mode=%q ok=%v", mode, ok)
	}
	attrGroup := waBinary.Node{Tag: "group", Content: []waBinary.Node{
		{Tag: "member_share_group_history_mode", Attrs: waBinary.Attrs{"value": "admin_share"}},
	}}
	mode, ok = memberShareHistoryModeFromNode(&attrGroup)
	if !ok || parseMemberShareHistoryModeWire(mode) {
		t.Fatalf("attr mode=%q ok=%v", mode, ok)
	}
	if _, ok := memberShareHistoryModeFromNode(&waBinary.Node{Tag: "group"}); ok {
		t.Fatal("missing node must report not found")
	}
}

func TestValidateGroupPropertyUpdate(t *testing.T) {
	if err := validateGroupPropertyUpdate([]byte(`{"xwa2_group_update_property":{"id":"1@g.us","state":"ACTIVE"}}`)); err != nil {
		t.Fatalf("ACTIVE failed: %v", err)
	}
	if err := validateGroupPropertyUpdate([]byte(`{"xwa2_group_update_property":{"id":"1@g.us","state":"SUSPENDED"}}`)); err == nil || !strings.Contains(err.Error(), "SUSPENDED") {
		t.Fatalf("SUSPENDED err = %v", err)
	}
	if err := validateGroupPropertyUpdate(nil); err == nil {
		t.Fatal("empty response must fail")
	}
}
