package derive_test

import (
	"testing"

	"plumb.app/backend/internal/engines/claimrules"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
)

func claimRulesEngineOf(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "claimrules" {
			return e
		}
	}
	t.Fatal("the claimrules engine is not registered")
	return nil
}

func TestClaimRulesSpec(t *testing.T) {
	spec := claimRulesEngineOf(t).Spec()
	if len(spec.Rules) != 3 || spec.Rules[0] != claimrules.RuleLostEvidence {
		t.Errorf("rules %v", spec.Rules)
	}
}

func TestClaimRulesNeedsL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	spec := claimRulesEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	env.L2 = nil
	if err := claimRulesEngineOf(t).Run(t.Context(), env); err == nil {
		t.Error("an L1 env must be refused")
	}
}
