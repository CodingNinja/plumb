package derive_test

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
)

func TestDecaySpecsValidateInCatalogue(t *testing.T) {
	var specs []engine.Spec
	for _, e := range derive.Catalogue() {
		specs = append(specs, e.Spec())
	}
	order, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	pos := map[string]int{}
	for i, s := range order {
		pos[s.Name] = i
	}
	if pos["decay"] >= pos["decay_scores"] {
		t.Fatalf("decay must run before decay_scores: %v", pos)
	}
	if pos["subsystems"] >= pos["decay"] {
		t.Fatalf("subsystems must run before decay: %v", pos)
	}
}
