package label_service

import (
	"testing"
)

func intPtr(v int) *int    { return &v }
func boolPtr(v bool) *bool { return &v }

func TestBuildLabelEditPatchKeepsLegacyFieldsAndOptionalTypeActive(t *testing.T) {
	legacy, err := buildLabelEditPatch(&EditLabelStruct{LabelID: "1", Name: "VIP", Color: 3})
	if err != nil {
		t.Fatal(err)
	}
	act := legacy.Mutations[0].Value.LabelEditAction
	if act.GetName() != "VIP" || act.GetColor() != 3 || act.GetDeleted() {
		t.Fatalf("legacy action = %+v", act)
	}
	if act.Type != nil || act.IsActive != nil {
		t.Fatalf("legacy request must not set type/isActive: %+v", act)
	}

	full, err := buildLabelEditPatch(&EditLabelStruct{
		LabelID: "1", Name: "VIP", Color: 3,
		Type: intPtr(5), IsActive: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	act = full.Mutations[0].Value.LabelEditAction
	if act.GetType().String() != "CUSTOM" || act.GetIsActive() || act.IsActive == nil {
		t.Fatalf("typed action = %+v", act)
	}
}

func TestBuildLabelEditPatchRejectsInvalidType(t *testing.T) {
	for _, bad := range []int{-1, 18, 100} {
		if _, err := buildLabelEditPatch(&EditLabelStruct{LabelID: "1", Name: "VIP", Type: intPtr(bad)}); err == nil {
			t.Errorf("type %d: expected validation error", bad)
		}
	}
}
