package whatsmeow_service

import (
	"testing"
	"time"

	"golang.org/x/sync/singleflight"
)

func TestNeedsGroupLookup(t *testing.T) {
	cases := map[string]bool{
		"120363000000000000@g.us":      true,
		"120363000000000000":           true,
		"5511999999999@s.whatsapp.net": false,
		"123456@lid":                   false,
		"status":                       false,
		"0":                            false,
		"123@broadcast":                false,
		"":                             false,
	}
	for source, want := range cases {
		if got := needsGroupLookup(source); got != want {
			t.Errorf("needsGroupLookup(%q) = %v, want %v", source, got, want)
		}
	}
}

func TestWaitForGroupIdentitiesCollectsCompletedAndReturnsAtBudget(t *testing.T) {
	fast := make(chan singleflight.Result, 1)
	fast <- singleflight.Result{Val: ChatIdentity{Name: "Equipe"}}
	slow := make(chan singleflight.Result)

	start := time.Now()
	out := waitForGroupIdentities(
		map[string]<-chan singleflight.Result{
			"fast@g.us": fast,
			"slow@g.us": slow,
		},
		map[string]ChatIdentity{},
		25*time.Millisecond,
	)
	elapsed := time.Since(start)

	if elapsed > 500*time.Millisecond {
		t.Fatalf("waitForGroupIdentities blocked for %s, want near the 25ms budget", elapsed)
	}
	if out["fast@g.us"].Name != "Equipe" {
		t.Fatalf("completed result lost: %+v", out)
	}
	if _, ok := out["slow@g.us"]; !ok {
		t.Fatalf("timed-out result should be filled with an empty identity: %+v", out)
	}
}
