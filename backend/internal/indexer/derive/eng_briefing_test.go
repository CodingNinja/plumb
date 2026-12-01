package derive_test

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
)

func TestBriefingSpecValidatesWithTheCatalogue(t *testing.T) {
	var specs []engine.Spec
	found := false
	for _, e := range derive.Catalogue() {
		specs = append(specs, e.Spec())
		found = found || e.Spec().Name == "briefing"
	}
	if !found {
		t.Fatal("briefing engine not registered")
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}
