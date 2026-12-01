package derive

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

// dg-01: attention reads the stored system graph and briefing, so the engine order puts both before it (a graph or
// briefing written after attention would leave the new reach terms one pass behind).
func TestAttentionRunsAfterSystemGraphAndBriefing(t *testing.T) {
	var specs []engine.Spec
	for _, e := range Catalogue() {
		specs = append(specs, e.Spec())
	}
	order, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	at := map[string]int{}
	for i := range order {
		at[order[i].Name] = i
	}
	for _, dep := range []string{"system_graph", "briefing"} {
		if at[dep] >= at["attention"] {
			t.Errorf("%s runs at %d, attention at %d: attention must come after it", dep, at[dep], at["attention"])
		}
	}
}
