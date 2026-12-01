package derive

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/curation"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/reattach"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/infra"
)

// Engine is one engine as the runner drives it. Spec is static: it returns the same value on every call. Run
// derives the engine's outputs for env's snapshot and writes them through the stores named in its Spec.Writes;
// the runner commits each engine's unit before the next engine runs, so engines exchange data only through store
// columns (and finding candidates through Env.Candidates).
type Engine interface {
	Spec() engine.Spec
	Run(ctx context.Context, env *Env) error
}

// Env is everything an engine's Run may use. In the L1 pass L2 is nil, so an L1 engine has no as_of and no ledger.
type Env struct {
	RepoID repo.RepoID
	// Key is the snapshot being derived; Default is the repository's default snapshot.
	Key     store.SnapshotKey
	Default store.SnapshotKey
	L1      engine.L1Context
	// L2 is nil in the L1 pass.
	L2 *L2Env

	// The M3b readers of the repository's index.
	Index     store.IndexReader
	Contents  store.ContentReader
	Documents store.DocumentReader
	Overlays  store.OverlayReader
	Links     store.LinkResolutionReader

	// The M4 stores (interfaces in store/graph.go, scores.go, findings.go; each engine writes only the rows and
	// column groups its Spec.Writes names).
	Graph    store.GraphStore
	Scores   store.ScoreStore
	Findings store.FindingStore

	// Extractor re-derives what M3b does not persist (adapter outputs and bytes), through RepoSource only.
	Extractor Extractor
	// Blamer is nil when the repository source cannot blame.
	Blamer repo.Blamer
	// SymbolHistory remembers integrity's symbol history answers across runs (nil: every run searches again).
	SymbolHistory *SymbolHistory
	// WatchHistory remembers the tripwires engine's "added after the decision" answers (nil: checked every run).
	WatchHistory *WatchHistory
	// Dirty is nil for a full run.
	Dirty *DirtySet
	// Candidates collects the finding candidates of the pass.
	Candidates CandidateSink
	Logger     *slog.Logger

	// Files is the data directory's open stores and IndexDB the repository's index database, so an engine opens the
	// record stores of its own tables with the records/index (and records/ledger) constructors, as the pipeline does
	// for the M3b passes, without this contract changing.
	Files   *files.Files
	IndexDB *infra.DB
	// FullOverlays makes the engines that store an overlay's rows as a difference from its base store them in full
	// instead (a test reference: pipeline.StoreOverlaysInFull). Readers show the same either way.
	FullOverlays bool

	// gone is the history of what is gone, shared by the engines of one Runner.Run (gone.go); nil outside a run.
	gone *goneCache
}

// L2Env is what only the L2 pass has.
type L2Env struct {
	Context engine.L2Context
	Ledger  *ledgerview.Snapshot
	// ReattachTies are the ledger doc ids reattach@1 found two or more candidates for in this pass.
	ReattachTies []reattach.Tie
	// Curation is what a person corrected in .plumb/curation.json: the matching engines apply it over their own
	// guess (a Person attribution wins outright). Nil when there is no file.
	Curation []curation.Entry

	// stage holds the findings family of this pass until the runner swaps it in (stage.go); nil without a Findings
	// store.
	stage *findingStage
}

// Extractor gives engines the adapter output and the bytes of a content that the index does not hold (S27, S33): it
// reads through the repository source only and reports why a content is not readable instead of fetching it.
type Extractor interface {
	// Output returns the adapter output of oid, extracted as it would be at path.
	Output(ctx context.Context, oid core.ContentOID, path core.RepoPath) (adapter.Output, repo.Availability, error)
	// Bytes returns the content of oid; path names the file it was found at.
	Bytes(ctx context.Context, oid core.ContentOID, path core.RepoPath) ([]byte, repo.Availability, error)
}

// CandidateSink collects the finding candidates rule engines emit in one L2 pass.
type CandidateSink interface {
	// Emit adds one candidate; it fails for a candidate of a rule the emitting engine's Spec does not own.
	Emit(c engine.Candidate) error
	// All returns every candidate emitted so far, for the findings engine.
	All() []engine.Candidate
}

// DirtySet is what an incremental run re-derives: the docs and files touched by the batch plus their one-hop
// neighbours. A nil *DirtySet means a full run, in which everything is dirty.
type DirtySet struct {
	docs  []core.DocUID
	files []core.RepoPath
}

// NewDirtySet returns the dirty set of docs and files, sorted and without duplicates.
func NewDirtySet(docs []core.DocUID, files []core.RepoPath) *DirtySet {
	d := &DirtySet{docs: slices.Clone(docs), files: slices.Clone(files)}
	slices.SortFunc(d.docs, core.DocUID.Compare)
	d.docs = slices.CompactFunc(d.docs, func(a, b core.DocUID) bool { return a.Compare(b) == 0 })
	slices.SortFunc(d.files, core.RepoPath.Compare)
	d.files = slices.CompactFunc(d.files, func(a, b core.RepoPath) bool { return a.Compare(b) == 0 })
	return d
}

// Full reports whether d stands for a full run (d is nil).
func (d *DirtySet) Full() bool { return d == nil }

// HasDoc reports whether doc is dirty; every doc is dirty in a full run.
func (d *DirtySet) HasDoc(doc core.DocUID) bool {
	if d == nil {
		return true
	}
	_, ok := slices.BinarySearchFunc(d.docs, doc, core.DocUID.Compare)
	return ok
}

// HasFile reports whether path is dirty; every file is dirty in a full run.
func (d *DirtySet) HasFile(path core.RepoPath) bool {
	if d == nil {
		return true
	}
	_, ok := slices.BinarySearchFunc(d.files, path, core.RepoPath.Compare)
	return ok
}

// Docs returns the dirty docs, sorted (nil in a full run).
func (d *DirtySet) Docs() []core.DocUID {
	if d == nil {
		return nil
	}
	return slices.Clone(d.docs)
}

// Files returns the dirty files, sorted (nil in a full run).
func (d *DirtySet) Files() []core.RepoPath {
	if d == nil {
		return nil
	}
	return slices.Clone(d.files)
}

// Registry is a set of engines by name. The package registry, filled by Register from each eng_<name>.go init,
// is what the runner derives with; tests build their own.
type Registry struct {
	mu      sync.Mutex
	engines map[string]Engine
}

// Register adds e. It panics on a nil engine, an empty name or a name already registered: these are programming
// errors found at start-up.
func (r *Registry) Register(e Engine) {
	if e == nil {
		panic("derive: Register(nil)")
	}
	name := e.Spec().Name
	if name == "" {
		panic(fmt.Sprintf("derive: engine %T has no name", e))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.engines == nil {
		r.engines = map[string]Engine{}
	}
	if _, dup := r.engines[name]; dup {
		panic(fmt.Sprintf("derive: engine %q registered twice", name))
	}
	r.engines[name] = e
}

// Catalogue returns the registered engines sorted by name.
func (r *Registry) Catalogue() []Engine {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Engine, 0, len(r.engines))
	for _, e := range r.engines {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b Engine) int { return cmp.Compare(a.Spec().Name, b.Spec().Name) })
	return out
}

var registry Registry

// Register adds e to the package registry; each eng_<name>.go calls it from func init().
func Register(e Engine) { registry.Register(e) }

// Catalogue returns the engines of the package registry sorted by name.
func Catalogue() []Engine { return registry.Catalogue() }

// CatalogueWith is Catalogue with each engine of the same Spec name replaced by one of with: how the daemon hands
// derive what the registered engines cannot hold, such as the tripwires engine with the judge for keyword watch hits
// (pipeline.Deps.Catalogue: derive.CatalogueWith(derive.NewTripwiresEngine(judge.Contradictions{Router: r,
// RepoID: id}))).
func CatalogueWith(with ...Engine) []Engine {
	cat := Catalogue()
	for _, w := range with {
		name := w.Spec().Name
		for i := range cat {
			if cat[i].Spec().Name == name {
				cat[i] = w
			}
		}
	}
	return cat
}
