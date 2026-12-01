package derive_test

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
)

// TestCapsuleSpecValidates checks that the capsule engine's Spec fits the DAG: columns it reads that the engines of
// other M5 tasks write (not yet registered here) get stand-in writers.
func TestCapsuleSpecValidates(t *testing.T) {
	var specs []engine.Spec
	for _, e := range derive.Catalogue() {
		specs = append(specs, e.Spec())
	}
	me := namedEngine(t, "capsules").Spec()
	written := engine.NewColumnSet()
	for i := range specs {
		for _, w := range specs[i].Writes {
			written[w] = struct{}{}
		}
	}
	inputs := engine.InputColumns()
	var missing []engine.Column
	for _, c := range me.Reads {
		if _, ok := written[c]; ok || c.Table() == engine.LedgerTable || inputs.Has(c) {
			continue
		}
		missing = append(missing, c)
	}
	if len(missing) > 0 {
		specs = append(specs, writerOf("capsule_stub", engine.L2, missing...))
	}
	order, err := engine.Validate(specs, inputs)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	pos := map[string]int{}
	for i := range order {
		pos[order[i].Name] = i
	}
	if pos["capsules"] <= pos["findings"] {
		t.Errorf("capsules must run after findings: %v", pos)
	}
}
