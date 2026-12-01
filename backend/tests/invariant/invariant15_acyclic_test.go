package invariant

import (
	"errors"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
)

// freshnessReadsFinal is the real freshness engine whose spec also reads lifecycle_final, which lifecycle_final's
// engine derives from freshness's band.
type freshnessReadsFinal struct{ derive.Engine }

func (f freshnessReadsFinal) Spec() engine.Spec {
	s := f.Engine.Spec()
	s.Reads = append(append([]engine.Column(nil), s.Reads...), "snapshot_documents.lifecycle_final")
	return s
}

// TestInvariant15AcyclicEngines is APP_DESIGN §15.3 #15: a catalogue in which freshness reads lifecycle_final fails
// the runner's construction, and the error names both engines and the column.
func TestInvariant15AcyclicEngines(t *testing.T) {
	cat := derive.Catalogue()
	if _, err := derive.New(derive.Deps{Catalogue: cat, Clock: clock.System{}}); err != nil {
		t.Fatalf("the registered catalogue is refused: %v", err)
	}
	bad := make([]derive.Engine, len(cat))
	found := false
	for i, e := range cat {
		bad[i] = e
		if e.Spec().Name == "freshness" {
			bad[i], found = freshnessReadsFinal{e}, true
		}
	}
	if !found {
		t.Fatal("no freshness engine registered")
	}
	r, err := derive.New(derive.Deps{Catalogue: bad, Clock: clock.System{}})
	if !errors.Is(err, engine.ErrCycle) {
		t.Fatalf("New = %v; want engine.ErrCycle", err)
	}
	for _, want := range []string{"freshness", "snapshot_documents.lifecycle_final"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
	if len(r.Specs()) != 0 {
		t.Error("a refused catalogue has a run order")
	}
}
