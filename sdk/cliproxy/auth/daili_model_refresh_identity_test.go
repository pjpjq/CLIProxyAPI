package auth

import (
	"reflect"
	"testing"
)

func TestDailiModelRefreshProjectionPreservesUpstreamIdentity(t *testing.T) {
	current := &Auth{
		ID: "antigravity-current", Provider: "antigravity",
		RegistrationEpoch: 3, Generation: 7,
		Status: StatusError, StatusMessage: "tos_violation",
		antigravityEnumRegistration:   "registration",
		antigravityEnumRegistrationID: 11,
		antigravitySuppressionOwner:   13,
	}
	manager := &Manager{auths: map[string]*Auth{current.ID: current}}
	candidates := manager.ListModelRefreshCandidates("antigravity")
	if len(candidates) != 1 {
		t.Fatalf("candidates = %d, want 1", len(candidates))
	}
	if !reflect.DeepEqual(candidates[0], current) {
		t.Fatal("projection lost upstream model-refresh identity")
	}
	if !HasAntigravityTOSViolation(candidates[0]) {
		t.Fatal("projection lost upstream TOS probe suppression")
	}
}
