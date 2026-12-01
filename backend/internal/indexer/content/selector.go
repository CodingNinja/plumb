package content

import (
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
)

// Selector chooses the adapter that reads a file. The adapter registry of M3a is plugged in behind it.
type Selector interface {
	// Select returns the adapter with the highest match score for path and the first bytes of the file (at most
	// contract.SniffLen), or false when no adapter handles it.
	Select(path core.RepoPath, sniff []byte) (contract.Adapter, bool)
	// Versions returns the current version of every adapter. The pass uses it to skip a file whose stored content
	// is already extracted by the adapter the index classified it with, without reading the file.
	Versions() map[contract.ID]int
}

// FactSelector is an optional extension of a Selector. Facts are stored per snapshot, not per content, so a file
// of an adapter that produces facts is extracted again (without writing its content) whenever its snapshot's
// facts are rebuilt. A Selector that does not implement it is treated as if every adapter produced facts, which is
// correct but extracts more.
type FactSelector interface {
	// ProducesFacts reports whether the adapter can return facts (manifests, configuration, build files).
	ProducesFacts(id contract.ID) bool
}

func producesFacts(s Selector, id contract.ID) bool {
	if fs, ok := s.(FactSelector); ok {
		return fs.ProducesFacts(id)
	}
	return true
}
