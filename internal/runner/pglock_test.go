package runner

import (
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"github.com/Pskuntal1248/korix/internal/scenario"
	"testing"
)

func TestScopedFaultProofCannotBecomeCompleteProof(t *testing.T) {
	s := &scenario.Scenario{Faults: []scenario.Fault{{Type: scenario.FaultPostgresLock}}}
	v := &dataseed.Verification{Reason: "confirmed_postgres_lock_rows_deferred", FaultScope: &dataseed.FaultScope{Verified: true, Passed: true, TablesChecked: 1, TemporarilyUnobserved: 1}}
	if !faultDataAccepted(s, v) || v.Passed || v.Verified {
		t.Fatal("scope lost")
	}
	s.Faults[0].Type = scenario.FaultConfigFailure
	if faultDataAccepted(s, v) {
		t.Fatal("wrong fault accepted")
	}
	s.Faults[0].Type = scenario.FaultPostgresLock
	v.Verified = true
	if faultDataAccepted(s, v) {
		t.Fatal("full proof claimed")
	}
	v.Verified = false
	v.FaultScope.Passed = false
	if faultDataAccepted(s, v) {
		t.Fatal("unaffected data failure accepted")
	}
}
