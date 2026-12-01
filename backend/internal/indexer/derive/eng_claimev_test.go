package derive_test

import (
	"testing"

	"plumb.app/backend/internal/engines/claimev"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
)

func TestClaimevEnginesRegistered(t *testing.T) {
	got := map[string]engine.Spec{}
	for _, e := range derive.Catalogue() {
		got[e.Spec().Name] = e.Spec()
	}
	ev, ok := got["claimev"]
	if !ok || ev.Layer != engine.L1 || len(ev.Rules) != 1 || ev.Rules[0] != claimev.RuleEvidence {
		t.Errorf("claimev spec %+v", ev)
	}
	st, ok := got["claimstates"]
	if !ok || st.Layer != engine.L2 || len(st.Rules) != 1 || st.Rules[0] != claimev.RuleVerification {
		t.Errorf("claimstates spec %+v", st)
	}
}

func TestClaimStatesNeedsL2(t *testing.T) {
	for _, e := range derive.Catalogue() {
		if e.Spec().Name != "claimstates" {
			continue
		}
		if err := e.Run(t.Context(), &derive.Env{}); err == nil {
			t.Error("an env without the L2 context must be refused")
		}
	}
}
