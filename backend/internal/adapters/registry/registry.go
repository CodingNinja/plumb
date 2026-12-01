// Package registry holds the compiled-in adapters and chooses one per content
// (APP_DESIGN §10.4, AM1 §12 S33): the adapter whose Match score is highest
// wins, and equal scores go to the smaller adapter id, so the choice never
// depends on registration order. The built-in list is in builtins.go (m3a-24).
package registry

import (
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// Embedder is implemented by an adapter that folds sub-extractors into its
// version (decisions/m3a-01-adapter-contract.md). The refs feed Manifest.
type Embedder interface {
	Embedded() []contract.Ref
}

// Registry is an immutable set of adapters with distinct ids.
type Registry struct {
	adapters []contract.Adapter // sorted by id
}

// New builds a registry. It fails on a nil adapter, an invalid id, a version
// below 1 or two adapters with the same id.
func New(adapters ...contract.Adapter) (*Registry, error) {
	sorted := make([]contract.Adapter, 0, len(adapters))
	for _, a := range adapters {
		if a == nil {
			return nil, fmt.Errorf("registry: nil adapter: %w", doc.ErrInvalid)
		}
		if err := a.ID().Validate(); err != nil {
			return nil, err
		}
		if a.Version() < 1 {
			return nil, fmt.Errorf("registry: adapter %q has version %d: %w", a.ID(), a.Version(), doc.ErrInvalid)
		}
		sorted = append(sorted, a)
	}
	slices.SortStableFunc(sorted, func(a, b contract.Adapter) int { return strings.Compare(string(a.ID()), string(b.ID())) })
	for i := 1; i < len(sorted); i++ {
		if sorted[i].ID() == sorted[i-1].ID() {
			return nil, fmt.Errorf("registry: adapter id %q registered twice: %w", sorted[i].ID(), doc.ErrInvalid)
		}
	}
	return &Registry{adapters: sorted}, nil
}

// Adapters returns the adapters sorted by id.
func (r *Registry) Adapters() []contract.Adapter { return slices.Clone(r.adapters) }

// Get returns the adapter with the given id.
func (r *Registry) Get(id contract.ID) (contract.Adapter, bool) {
	i, found := slices.BinarySearchFunc(r.adapters, id, func(a contract.Adapter, id contract.ID) int {
		return strings.Compare(string(a.ID()), string(id))
	})
	if !found {
		return nil, false
	}
	return r.adapters[i], true
}

// Select returns the adapter for path: the highest Match score wins; equal
// scores go to the smaller id. sniff is the content's first bytes (it is cut
// to contract.SniffLen). ok is false when no adapter matches.
func (r *Registry) Select(path core.RepoPath, sniff contract.Sniff) (contract.Adapter, bool) {
	if len(sniff) > contract.SniffLen {
		sniff = sniff[:contract.SniffLen]
	}
	var best contract.Adapter
	bestScore := 0
	for _, a := range r.adapters { // sorted by id: the first of equal scores keeps the lead
		score, ok := a.Match(path, sniff)
		if ok && (best == nil || score > bestScore) {
			best, bestScore = a, score
		}
	}
	return best, best != nil
}

// Manifest lists "id@version" for every adapter, sorted by id, followed by
// its embedded sub-extractors in brackets, sorted: "markdown@1 [mermaid@1,
// rule:checkable-sentence@1]". A golden of it makes a change to an embedded
// extractor without an adapter version bump a test failure.
func (r *Registry) Manifest() []string {
	out := make([]string, 0, len(r.adapters))
	for _, a := range r.adapters {
		line := contract.Ref{Name: string(a.ID()), Version: a.Version()}.String()
		if e, ok := a.(Embedder); ok {
			refs := e.Embedded()
			slices.SortFunc(refs, contract.Ref.Compare)
			names := make([]string, len(refs))
			for i, ref := range refs {
				names[i] = ref.String()
			}
			if len(names) > 0 {
				line += " [" + strings.Join(names, ", ") + "]"
			}
		}
		out = append(out, line)
	}
	return out
}
