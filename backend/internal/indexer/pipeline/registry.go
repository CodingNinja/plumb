package pipeline

import (
	"fmt"
	"maps"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/registry"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/indexer/content"
)

// builtinSelector is the production content.Selector: the built-in adapter registry (APP_DESIGN §10.4).
type builtinSelector struct {
	reg      *registry.Registry
	versions map[contract.ID]int
}

var (
	_ content.Selector     = (*builtinSelector)(nil)
	_ content.FactSelector = (*builtinSelector)(nil)
)

// DefaultSelector returns the selector over registry.Builtins(), with the version of every adapter (S26). It is
// what Deps.Selector defaults to.
func DefaultSelector() (content.Selector, error) {
	reg, err := registry.NewBuiltin()
	if err != nil {
		return nil, fmt.Errorf("pipeline: built-in registry: %w", err)
	}
	versions := map[contract.ID]int{}
	for _, a := range reg.Adapters() {
		versions[a.ID()] = a.Version()
	}
	return &builtinSelector{reg: reg, versions: versions}, nil
}

// Select returns the best-matching adapter for the path and sniff.
func (s *builtinSelector) Select(p core.RepoPath, sniff []byte) (contract.Adapter, bool) {
	return s.reg.Select(p, contract.Sniff(sniff))
}

// Versions returns the current version of every built-in adapter (a copy).
func (s *builtinSelector) Versions() map[contract.ID]int {
	return maps.Clone(s.versions)
}

// ProducesFacts is true for the adapters that return facts: manifest (toolchains, scripts), agent-instructions
// (scope) and the virtual commit-messages adapter. The others return none, so their contents need no re-extraction
// when a snapshot's facts are rebuilt.
func (*builtinSelector) ProducesFacts(id contract.ID) bool {
	switch id {
	case contract.Manifest, contract.AgentInstructions, contract.CommitMessages:
		return true
	default:
		return false
	}
}
