package derive_test

import (
	"testing"

	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store/storetest"
)

func divergenceEngineOf(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "divergence" {
			return e
		}
	}
	t.Fatal("the divergence engine is not registered")
	return nil
}

func TestDivergenceDefaultSnapshotIsNoOp(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "docs/a.md", Body: "# A\n\nTimeout is 100 ms.\n"})
	e := divergenceEngineOf(t)
	spec := e.Spec()
	env := h.EnvFor(&spec)
	env.Default = env.Key
	storetest.NoErr(t, e.Run(t.Context(), env), "Run")
	if n := len(h.Candidates()); n != 0 {
		t.Errorf("default snapshot must give no candidates, got %d", n)
	}
}

func TestDivergenceNeedsL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	e := divergenceEngineOf(t)
	spec := e.Spec()
	env := h.EnvFor(&spec)
	env.L2 = nil
	if err := e.Run(t.Context(), env); err == nil {
		t.Error("an L1 env must be refused")
	}
}
