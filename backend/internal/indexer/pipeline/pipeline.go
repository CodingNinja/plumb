package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/docs"
	"plumb.app/backend/internal/indexer/gitingest"
	"plumb.app/backend/internal/indexer/pathfilter"
	"plumb.app/backend/internal/indexer/reattach"
	"plumb.app/backend/internal/indexer/snapshots"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	recledger "plumb.app/backend/internal/store/records/ledger"
)

// ErrStaleIndex reports that the repository's index file is of another schema epoch and is served read-only until
// it is rebuilt; the pipeline cannot write to it.
var ErrStaleIndex = errors.New("pipeline: the index is stale (another schema epoch); rebuild it first")

// Deps are what a Pipeline needs. RepoID, Source, Files, Clock and AsOf are required.
type Deps struct {
	RepoID repo.RepoID
	// Source reads the repository (S27).
	Source repo.Full
	// Files is the data directory's open stores; the pipeline writes the repository's index and reads the ledger.
	Files *files.Files
	// Selector chooses the adapter of a file (nil: DefaultSelector, the built-in adapter registry).
	Selector content.Selector
	// Clock stamps snapshots, extractions and first sightings, and is the as-of time of a run's reattach (S14).
	Clock clock.Clock
	// Pins lists the pinned branches; nil means none.
	Pins snapshots.Pins
	// Policy is the repository's snapshot policy, asked at every run (snapshots.Deps.Policy); nil keeps the
	// built-in rules.
	Policy func(ctx context.Context) *snapshots.Policy
	// Filter gives the files the repository's settings leave out, asked at every run (pathfilter); nil leaves out
	// nothing.
	Filter func() *pathfilter.Filter
	// Logger may be nil.
	Logger *slog.Logger
	// Volume and WatchMode are stored on the index's repository row; zero means repo.VolumeLocal and
	// repo.WatchFSEvents.
	Volume    repo.VolumeKind
	WatchMode repo.WatchMode
	// ActiveWorktree is the absolute root of the worktree the user has open, whose links are resolved in full
	// (§10.2); "" means the main worktree.
	ActiveWorktree string
	// ParseTimeout bounds one adapter extraction (content.Deps.ParseTimeout); 0 means content.DefaultParseTimeout.
	ParseTimeout time.Duration

	// AsOf returns the as_of of an L2 pass: the injected clock's value at the most recent day-boundary tick, Unix ms
	// UTC (§10.0). The pipeline never computes as_of itself; the daemon's tick source arrives with MP
	// (DayBoundaryAsOf stands in until then).
	AsOf func() int64
	// FailFast makes any engine failure fail the run (nothing more is published) instead of publishing without that
	// engine's output (derive.Deps.Isolate, the default). Tests of the failure path set it.
	FailFast bool
	// Catalogue is the engines derive runs; nil means derive.Catalogue(), every registered engine.
	Catalogue []derive.Engine
	// CheckEvidence makes the derive runner fail a run on any finding without evidence (invariant #8); tests and
	// the acceptance suite set it.
	CheckEvidence bool
	// LedgerSnapshots reads the ledger snapshot L2 derives from; nil means the data directory's ledger.
	LedgerSnapshots store.LedgerSnapshotReader
	// Progressive makes a cold (full, whole-repository) run publish in stages (§16, stages.go) instead of once at the
	// end; the source symbols then follow lazily through IndexSymbols. Off, a run publishes once.
	Progressive bool
	// Background makes a full run derive only the priority snapshots (the default, the active worktree and the
	// user's recent picks) and leave the others to DeriveBackground, one snapshot per call (background.go). Off, a
	// full run derives every snapshot itself, as before.
	Background bool
	// Progress, when set, receives the run's progress (progress.go): the phase running and the files done of the
	// phase's total. It is called on the run's goroutine as often as batches commit, so it must be cheap and
	// throttle itself.
	Progress func(Progress)
	// Stage and Note, when set, receive what the run is doing in a user's terms (activity.go): the stages of the run
	// with their counts, and notable events. Same rules as Progress: called on the run's goroutine, so cheap.
	Stage func(Stage)
	Note  func(Note)
	// Settled, when set, receives one report per snapshot whose checks finished and swapped their findings in (the
	// staged L2 publish, decisions/b2-46-settled.md). Called on the run's goroutine, so cheap; the daemon coalesces.
	Settled func(Settled)
	// SymbolBatch is the number of source files one lazy symbol tier covers; 0 means DefaultSymbolBatch.
	SymbolBatch int
}

// Counters are the pipeline's running totals since New.
type Counters struct {
	// Runs and Failed count completed and failed runs (Cold, Apply and Run; not Reattach on its own).
	Runs, Failed int64
	// Ingests counts gitingest runs; HistoryWalks and CommitsWritten are the ingester's totals.
	Ingests, HistoryWalks, CommitsWritten int64
	// Syncs counts snapshot syncs.
	Syncs int64
	// ContentPasses counts per-snapshot content passes; Extracted sums the contents they wrote.
	ContentPasses, Extracted int64
	// DocsRuns and LinkRuns count documents passes and per-snapshot links passes.
	DocsRuns, LinkRuns int64
	// Reattached counts reattach runs; ReattachSkipped those skipped (not registered, no anchors).
	Reattached, ReattachSkipped int64
	// DeriveL1 and DeriveL2 count per-snapshot derive passes; Publishes counts generation bumps.
	DeriveL1, DeriveL2, Publishes int64
	// SymbolTiers counts the source tiers IndexSymbols completed (a progressive cold run's lazy part); they are not Runs.
	SymbolTiers int64
	// BackgroundDerives counts the snapshots DeriveBackground derived (ix-02); they are not Runs.
	BackgroundDerives int64
	// EngineFailures counts engines that failed (or were skipped for reading a failed engine's output) in a derive
	// pass: the run published without their output (derive.Deps.Isolate); the next tier or run tries them again.
	EngineFailures int64
}

// Pipeline indexes one repository.
type Pipeline struct {
	d      Deps
	log    *slog.Logger
	ledger *recledger.Ledger

	// notComputed are the columns the L1 pass of the current publish could not compute (a failed engine); the L2
	// pass skips the engines that read them.
	notComputed []engine.Column
	// incomplete are the engines each snapshot's latest derive could not run (failed or skipped), by snapshot view
	// id and layer; incMu guards it, apart from mu, so readers (the daemon's status) never wait on a run.
	incMu        sync.Mutex
	incomplete   map[string]map[engine.Layer][]string
	settling     map[string]bool // snapshots whose L2 checks are running now, by view id (guarded by incMu)
	runner       *derive.Runner
	catalogueErr error          // the refused catalogue's error: every derive step fails with it, so nothing publishes
	versions     map[string]int // L1Context.RuleVersions
	engines      map[string]int // engine name to Spec.Version, for Versions (S26)
	snapshots    store.LedgerSnapshotReader

	mu sync.Mutex // serialises runs of this repository
	st *passes    // built on the first run; rebuilt when the index database is swapped
	// needFull is set until a run publishes and again after a failed run: the next run derives every snapshot in
	// full, because what a failed run left half derived is not in any dirty set.
	needFull bool
	// lastRun is what the last completed run saw, so a periodic check that finds the same ends quietly (quiet.go).
	lastRun *runMark
	// storeAll makes every snapshot store its link resolutions and findings in full (Full scope everywhere, no
	// findings inheritance): the reference tests compare overlays against. Set only by StoreOverlaysInFull in tests.
	storeAll bool
	// sym is the source tiers a progressive cold run has still to index (stages.go); nil when none.
	sym *symbolPlan
	// deriveStages makes deriveAndPublish report the checking and others stages: on for the run that first derives
	// the repository (steps, stagedRun), off for the later source tiers and L2-only refreshes, which re-derive
	// without being a stage of their own (guarded by mu).
	deriveStages bool
	// historyDeepened is true while the history backfill runs: a d_ id the ledger holds that no longer matches was a
	// tip-time id, so its re-attachment reason is history_deepened (the history was read later).
	historyDeepened bool
	// checkCB receives the checks done of the snapshot being derived (derive.Input.Progress); set by deriveAndPublish.
	checkCB func(layer engine.Layer, done, total int)
	// bg is the snapshots a full run left for DeriveBackground and the user's recent picks (background.go).
	bg background
	// ingestTook is how long the git ingest of the current run took (the stage times count from the run's start).
	ingestTook time.Duration

	cmu      sync.Mutex
	c        Counters
	walkBase gitingest.Counters // the totals of ingesters replaced after an index swap
}

// passes are the stores and passes over one index database.
type passes struct {
	db       *infra.DB
	index    *recindex.Index
	overlays *recindex.Overlays
	contents *recindex.Contents
	docs     *recindex.Documents
	links    *recindex.LinkResolutions
	ingest   *gitingest.Ingester
	snaps    *snapshots.Builder
	content  *content.Pass
	docsPass *docs.Pass

	graph      *recindex.Graph
	scores     *recindex.Scores
	findings   *recindex.Findings
	extractors map[string]derive.Extractor // by worktree root ("" for snapshots without uncommitted files)
	symbols    *derive.SymbolHistory       // integrity's deleted-symbol answers by tip, kept across runs
	watches    *derive.WatchHistory        // the tripwires engine's "added after the decision" answers
}

// New returns the pipeline of d.RepoID. It opens nothing yet: the index is opened on the first run.
func New(d Deps) (*Pipeline, error) { //nolint:gocritic // hugeParam: built once per repository.
	switch {
	case d.RepoID.IsZero():
		return nil, errors.New("pipeline: need a repository id")
	case d.Source == nil, d.Files == nil, d.Clock == nil, d.AsOf == nil:
		return nil, errors.New("pipeline: Source, Files, Clock and AsOf are required")
	}
	if d.Selector == nil {
		sel, err := DefaultSelector()
		if err != nil {
			return nil, err
		}
		d.Selector = sel
	}
	if d.Volume == "" {
		d.Volume = repo.VolumeLocal
	}
	if d.WatchMode == "" {
		d.WatchMode = repo.WatchFSEvents
	}
	led, err := recledger.New(d.Files.Ledger())
	if err != nil {
		return nil, fmt.Errorf("pipeline: ledger: %w", err)
	}
	log := d.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	p := &Pipeline{d: d, log: log.With("repo", d.RepoID.String()), ledger: led, snapshots: d.LedgerSnapshots, needFull: true}
	if p.snapshots == nil {
		if p.snapshots, err = recledger.NewSnapshots(d.Files.Ledger()); err != nil {
			return nil, fmt.Errorf("pipeline: ledger snapshots: %w", err)
		}
	}
	p.newRunner()
	return p, nil
}

// newRunner builds the derive runner. A catalogue the runner refuses (a cycle, two writers, an unknown column) does
// not fail New (nor does an ambiguous version name): it is logged, and every run then fails at derive, so the previous generation stays published
// (§8.6: release logs and refuses to publish).
func (p *Pipeline) newRunner() {
	cat := p.d.Catalogue
	if cat == nil {
		cat = derive.Catalogue()
	}
	p.runner, p.catalogueErr = derive.New(derive.Deps{
		Catalogue: cat, Clock: p.d.Clock, Logger: p.log, CheckEvidence: p.d.CheckEvidence,
		Isolate: !p.d.FailFast, // one failing engine must not leave the repository with nothing published (lead-87)
	})
	adapters := map[string]int{}
	for id, v := range p.d.Selector.Versions() {
		adapters[string(id)] = v
	}
	p.engines = map[string]int{}
	var specs []engine.Spec
	for _, e := range cat {
		if e == nil {
			continue // the runner refused the catalogue already
		}
		s := e.Spec()
		specs = append(specs, s)
		p.engines[s.Name] = s.Version
	}
	var err error
	if p.versions, err = ruleVersions(specs, adapters); err != nil {
		// Refused like a runner refusal: logged, and every run fails at derive so nothing publishes.
		p.log.Error("pipeline: the catalogue's versions are ambiguous; refusing to publish", "err", err)
		p.catalogueErr = errors.Join(p.catalogueErr, err)
	}
}

// Versions returns the versions a job planned now carries.
func (p *Pipeline) Versions() Versions {
	return Versions{Engine: EngineVersion, Adapters: p.d.Selector.Versions(), Engines: maps.Clone(p.engines)}
}

// NewJob returns c as a serialisable job stamped with the current versions.
func (p *Pipeline) NewJob(c change.Job) Job { //nolint:gocritic // hugeParam: a value in, a value out.
	repoID := c.Repo
	if repoID.IsZero() {
		repoID = p.d.RepoID
	}
	return Job{Repo: repoID, Kind: c.Kind, Worktree: c.Worktree, Paths: c.Paths, Lane: c.Lane, Periodic: c.Periodic, Versions: p.Versions()}
}

// Cold indexes the whole repository: every step, all snapshots. On an index that is already filled it writes only
// what differs.
func (p *Pipeline) Cold(ctx context.Context) error {
	j := p.NewJob(change.Job{Kind: change.Deep, Lane: change.P2})
	return p.Run(ctx, &j)
}

// Apply runs the steps c's kind calls for.
func (p *Pipeline) Apply(ctx context.Context, c change.Job) error { //nolint:gocritic // hugeParam: jobs are values.
	j := p.NewJob(c)
	return p.Run(ctx, &j)
}

// Run runs j. A job planned under other versions than the current ones runs as a deep job.
func (p *Pipeline) Run(ctx context.Context, j *Job) error {
	if !j.Repo.IsZero() && j.Repo != p.d.RepoID {
		return fmt.Errorf("pipeline: job for repository %s run by the pipeline of %s", j.Repo, p.d.RepoID)
	}
	pl, err := planFor(j.Kind)
	if err != nil {
		return err
	}
	if !j.Versions.Equal(p.Versions()) {
		p.log.InfoContext(ctx, "pipeline: job planned under other versions; running it as a deep job",
			"kind", string(j.Kind), "job_engine", j.Versions.Engine, "engine", EngineVersion)
		pl, _ = planFor(change.Deep)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	err = p.run(ctx, j, pl)
	p.count(func(c *Counters) {
		if err != nil {
			c.Failed++
		} else {
			c.Runs++
		}
	})
	return err
}

// Reattach runs the L2 re-attachment pass alone with the given as-of time. It is skipped, with a logged reason and
// a zero Result, when the repository is not registered in the ledger or has no anchors there.
func (p *Pipeline) Reattach(ctx context.Context, asOf time.Time) (reattach.Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	st, err := p.passes(ctx)
	if err != nil {
		return reattach.Result{}, err
	}
	return p.reattach(ctx, st, asOf)
}

// Counters returns the running totals.
func (p *Pipeline) Counters() Counters {
	p.cmu.Lock()
	defer p.cmu.Unlock()
	c := p.c
	c.HistoryWalks, c.CommitsWritten = p.walkBase.HistoryWalks, p.walkBase.CommitsWritten
	if p.st != nil {
		w := p.st.ingest.Counters()
		c.HistoryWalks += w.HistoryWalks
		c.CommitsWritten += w.CommitsWritten
	}
	return c
}

func (p *Pipeline) count(fn func(*Counters)) {
	p.cmu.Lock()
	fn(&p.c)
	p.cmu.Unlock()
}

// passes returns the passes over the index's current database, building them on the first call and again after a
// rebuild swapped the database (decisions/m2-09-index-swap-order.md). The caller holds p.mu.
func (p *Pipeline) passes(ctx context.Context) (*passes, error) {
	x, err := p.d.Files.Index(ctx, p.d.RepoID)
	if err != nil {
		return nil, fmt.Errorf("pipeline: open index: %w", err)
	}
	if x.Stale() {
		return nil, ErrStaleIndex
	}
	db := x.DB()
	if p.st != nil && p.st.db == db {
		return p.st, nil
	}
	st, err := p.build(db)
	if err != nil {
		return nil, err
	}
	p.cmu.Lock()
	if p.st != nil {
		w := p.st.ingest.Counters()
		p.walkBase.HistoryWalks += w.HistoryWalks
		p.walkBase.CommitsWritten += w.CommitsWritten
	}
	p.st = st
	p.cmu.Unlock()
	return st, nil
}

func (p *Pipeline) build(db *infra.DB) (*passes, error) {
	id := p.d.RepoID
	st := &passes{db: db, extractors: map[string]derive.Extractor{}, symbols: derive.NewSymbolHistory(), watches: derive.NewWatchHistory()}
	var err error
	if st.index, err = recindex.New(db, id); err != nil {
		return nil, fmt.Errorf("pipeline: index store: %w", err)
	}
	if st.overlays, err = recindex.NewOverlays(db, id.String()); err != nil {
		return nil, fmt.Errorf("pipeline: overlay store: %w", err)
	}
	if st.contents, err = recindex.NewContents(db, id.String()); err != nil {
		return nil, fmt.Errorf("pipeline: content store: %w", err)
	}
	if st.docs, err = recindex.NewDocuments(db, id.String()); err != nil {
		return nil, fmt.Errorf("pipeline: document store: %w", err)
	}
	if st.links, err = recindex.NewLinkResolutions(db, id.String()); err != nil {
		return nil, fmt.Errorf("pipeline: link store: %w", err)
	}
	st.ingest = gitingest.New(id, p.d.Source, st.index, gitingest.Deps{
		VolumeKind: p.d.Volume, WatchMode: p.d.WatchMode, Clock: p.d.Clock, Logger: p.log, Reader: st.index,
		Filter: p.d.Filter, Window: p.historyWindow, Edge: historyEdgeStore{db: db},
	})
	st.snaps = snapshots.New(snapshots.Deps{
		Source: p.d.Source, Index: st.index, Overlays: st.overlays, Clock: p.d.Clock, Pins: p.d.Pins, Logger: p.log,
		Policy: p.d.Policy, Filter: p.d.Filter,
	})
	if st.content, err = content.New(&content.Deps{
		Source: p.d.Source, Index: st.index, Overlays: st.overlays, Content: st.contents, Selector: p.d.Selector,
		Clock: p.d.Clock, Logger: p.log, ParseTimeout: p.d.ParseTimeout,
	}); err != nil {
		return nil, fmt.Errorf("pipeline: content pass: %w", err)
	}
	if st.docsPass, err = docs.New(&docs.Deps{
		RepoID: id, Index: st.index, Content: st.contents, Overlays: st.overlays, Docs: st.docs,
		Signals: st.content.Signals, AdapterFor: p.adapterFor, Clock: p.d.Clock, Logger: p.log,
	}); err != nil {
		return nil, fmt.Errorf("pipeline: documents pass: %w", err)
	}
	if st.graph, err = recindex.NewGraph(db, id.String()); err != nil {
		return nil, fmt.Errorf("pipeline: graph store: %w", err)
	}
	if st.scores, err = recindex.NewScores(db, id.String()); err != nil {
		return nil, fmt.Errorf("pipeline: score store: %w", err)
	}
	var fopts []recindex.FindingsOption // the store's own default (on in test binaries) unless CheckEvidence asks
	if p.d.CheckEvidence {
		fopts = append(fopts, recindex.WithCheckEvidence(true))
	}
	if p.storeAll {
		fopts = append(fopts, recindex.WithFullOverlays(true))
	}
	if st.findings, err = recindex.NewFindings(db, id.String(), fopts...); err != nil {
		return nil, fmt.Errorf("pipeline: finding store: %w", err)
	}
	return st, nil
}

// adapterFor names the adapter of a knowledge file for documents.adapter_id: the selector's choice by path, else
// markdown, the adapter every knowledge extension falls back to (decisions/m3b-23-pipeline-runs.md).
func (p *Pipeline) adapterFor(path core.RepoPath) string {
	if a, ok := p.d.Selector.Select(path, nil); ok {
		return string(a.ID())
	}
	return string(contract.Markdown)
}

// Settled is what one snapshot's finished checks changed in its findings: how many were added, removed and changed
// (severity or evidence) by the swap that published them.
type Settled struct {
	Snapshot                store.SnapshotKey
	Added, Removed, Changed int
}

// Settling lists the snapshots whose checks are running now, by snapshot view id (store.SnapshotKey.ViewID): what
// they show is the previous result until the checks finish. Safe to call during a run.
func (p *Pipeline) Settling() []string {
	p.incMu.Lock()
	defer p.incMu.Unlock()
	return slices.Sorted(maps.Keys(p.settling))
}

func (p *Pipeline) setSettling(view string, on bool) {
	p.incMu.Lock()
	defer p.incMu.Unlock()
	if !on {
		delete(p.settling, view)
		return
	}
	if p.settling == nil {
		p.settling = map[string]bool{}
	}
	p.settling[view] = true
}
