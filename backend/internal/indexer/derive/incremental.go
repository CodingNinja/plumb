package derive

import (
	"context"
	"fmt"
	"maps"
	"sync"

	"plumb.app/backend/internal/store"
)

// EngineScope says how much of a snapshot an L1 engine derives in a Dirty run.
type EngineScope string

const (
	// ScopeDocuments engines derive only the dirty documents and files (Env.Dirty); what they wrote for the others
	// stays. An overlay seeded from its base (records/index.SeedOverlayL1) derives only its difference with them.
	ScopeDocuments EngineScope = "documents"
	// ScopeSnapshot engines derive the whole snapshot on every run: their rows depend on every document at once.
	ScopeSnapshot EngineScope = "snapshot"
	// ScopeRepository engines derive repository-wide rows on the default snapshot only and nothing on the others.
	ScopeRepository EngineScope = "repository"
)

// EngineScopes is the dependency table of the core pack's L1 engines (fp-40b, decisions/fp-40b-incremental-overlay-
// derive.md): what each derives in a Dirty run, so what an incremental overlay costs. An engine of another pack not
// listed here counts as ScopeSnapshot, the safe reading. L2 engines all derive the whole snapshot today.
//
//	engine        scope        why
//	refs          documents    link edges of each dirty doc (relationships, seeded from the base)
//	imports       documents    import edges of each dirty source file (relationships, seeded)
//	claims        documents    claims are keyed by content and shared by every snapshot
//	claimev       documents    claim evidence of dirty docs and of claims citing dirty files (inherited from the base)
//	decisions     documents    keyed by content; repository-level decisions are recomputed every run
//	ideas         documents    keyed by content
//	instructions  documents    directives keyed by content; the stacks are cheap and recomputed every run
//	intent        documents    the L1 classification of dirty docs (snapshot_documents, seeded)
//	dups          snapshot     pairs across every document
//	families      snapshot     groups across every document
//	lifecycle     snapshot     supersedes edges between any two documents
//	subsystems    snapshot     subsystems over every path of the snapshot
//	decay         repository   co-change statistics of the default snapshot's history
var EngineScopes = map[string]EngineScope{
	"refs": ScopeDocuments, "imports": ScopeDocuments, "claims": ScopeDocuments, "claimev": ScopeDocuments,
	"decisions": ScopeDocuments, "ideas": ScopeDocuments, "instructions": ScopeDocuments, "intent": ScopeDocuments,
	"dups": ScopeSnapshot, "families": ScopeSnapshot, "lifecycle": ScopeSnapshot, "subsystems": ScopeSnapshot,
	"decay": ScopeRepository,
}

// ScopeOf is name's row of EngineScopes, ScopeSnapshot when it has none.
func ScopeOf(name string) EngineScope {
	if s, ok := EngineScopes[name]; ok {
		return s
	}
	return ScopeSnapshot
}

// workCounter counts the documents the L1 passes derived, per snapshot view: the dirty documents of a Dirty run,
// every document of a full one. It is the benchmark's measure of derive work (indexing-scale.md: the cost of a
// snapshot is proportional to its difference from its base), not a time.
type workCounter struct {
	mu   sync.Mutex
	docs map[string]int64
}

func (w *workCounter) add(view string, n int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.docs == nil {
		w.docs = map[string]int64{}
	}
	w.docs[view] += int64(n)
}

// DocsDerived is how many documents the runner's L1 passes have derived, by snapshot view id, since it was made.
func (r *Runner) DocsDerived() map[string]int64 {
	r.work.mu.Lock()
	defer r.work.mu.Unlock()
	return maps.Clone(r.work.docs)
}

// docsOfPass is the L1 pass's document count: the dirty set's documents, or every document of the snapshot.
func docsOfPass(ctx context.Context, env *Env, dirty *DirtySet) (int, error) {
	if dirty != nil {
		return len(dirty.Docs()), nil
	}
	if env.Documents == nil {
		return 0, nil
	}
	all, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return 0, fmt.Errorf("derive: documents of %s: %w", env.Key.ViewID(), err)
	}
	return len(all), nil
}
