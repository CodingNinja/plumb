package derive_test

import (
	"testing"

	"plumb.app/backend/internal/engines/refutation"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
)

func refutationEngineOf(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "refutation" {
			return e
		}
	}
	t.Fatal("the refutation engine is not registered")
	return nil
}

func TestRefutationSpec(t *testing.T) {
	spec := refutationEngineOf(t).Spec()
	if len(spec.Rules) != 2 || spec.Rules[0] != refutation.RuleMatch || spec.Rules[1] != refutation.RuleRestated {
		t.Errorf("rules %v", spec.Rules)
	}
}

func TestRefutationNeedsL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	spec := refutationEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	env.L2 = nil
	if err := refutationEngineOf(t).Run(t.Context(), env); err == nil {
		t.Error("an L1 env must be refused")
	}
}
