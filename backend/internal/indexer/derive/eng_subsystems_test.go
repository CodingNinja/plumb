package derive_test

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
)

func TestSubsystemSpecsValidateWithTheCatalogue(t *testing.T) {
	var specs []engine.Spec
	names := map[string]bool{}
	for _, e := range derive.Catalogue() {
		specs = append(specs, e.Spec())
		names[e.Spec().Name] = true
	}
	if !names["subsystems"] || !names["subsystem_coverage"] {
		t.Fatalf("engines missing: %v", names)
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}
