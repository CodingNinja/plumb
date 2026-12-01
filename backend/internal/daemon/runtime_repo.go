package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/reposource"
	"plumb.app/backend/internal/git/reposource/plain"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/locator"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/intelligence/judge"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
)

// Phases a RepoRuntime reports in Status.Phase while indexing. The pipeline runs its passes inside one call, so the
// phase names the job: PhaseCold for a cold index, else the job's kind (change.JobKind).
const (
	PhaseOpen = "open"
	PhaseCold = "cold"
	PhaseL2   = "l2" // an L2 refresh (l2hook.go)
	// PhaseSymbols is one lazy source-symbol tier of a progressive cold index (progressive.go).
	PhaseSymbols = "symbols"
)

// ReasonRepoMissing is Status.LastError of an offline repository: its folder or volume is missing.
const ReasonRepoMissing = "repo_missing"

// errOffline is returned by ensureOpen for a repository whose folder cannot be found.
var errOffline = errors.New("daemon: repository offline")

// RepoRuntime is one registered repository as the daemon runs it: its read-only source, index file and pipeline,
// and one goroutine that runs its jobs one at a time.
type RepoRuntime struct {
	d   *Daemon
	id  repo.RepoID
	log *slog.Logger
	x   *files.IndexFile

	ctx    context.Context
	cancel context.CancelFunc
	queue  chan *queued
	done   chan struct{}

	mu            sync.Mutex
	closing       bool
	rec           store.Repository
	src           repo.Full // nil until the source is open
	offline       string    // why src is nil
	pipe          *pipeline.Pipeline
	verdict       files.Verdict // the index-version check; not current while the saved results can't be written (runtime_upgrade.go)
	upgrading     bool          // a rebuild of the saved results is queued or running
	readers       kit.Readers
	status        kit.Status
	watcher       Watcher
	pending       int           // jobs queued or running
	l2mu          sync.Mutex    // guards l2Queued (l2hook.go)
	gate          progressGate  // which index.progress events are published (progress.go)
	agate         progressGate  // the same for the publishes a stage's count causes (activity.go)
	act           activity      // what the run is doing, for index.activity (activity.go)
	symbolsQueued bool          // a symbol tier job waits in the queue (progressive.go; guarded by mu)
	bgQueued      bool          // a background derive job waits in the queue (background.go; guarded by mu)
	bgSaved       string        // the background list last written to the meta table (job goroutine only)
	l2Queued      string        // the id of the L2 refresh waiting in the queue, if any
	l2Start       time.Time     // when the last L2 refresh began reading the ledger (guarded by l2mu; l2feed.go)
	l2Done        chan struct{} // closed when the ledger-feed listener has stopped
	changed       chan struct{} // closed and replaced on every status change
	// reindexWait holds the settings keys whose re-index is waiting for room in a full queue (settings.go); a
	// goroutine is waiting while it is non-nil. Guarded by mu.
	reindexWait map[string]bool

	setMu     sync.Mutex          // guards setValues and picks (settings.go)
	setValues map[string]any      // the resolved repository settings; nil until loaded
	picks     []store.SnapshotKey // snapshots picked with "Index now" in this run of the daemon

	settled     settledBatch // findings.settled events waiting to go out (settled.go)
	aif         aiFeed       // the index-time AI listener (ai_feed.go)
	bgFullWaits int          // times a background derive found the queue full and waited (background.go; guarded by mu)
	bgTimer     *time.Timer  // a held-back background derive waits for its retry (background.go; guarded by mu)
	// historyQueued says a history read waits in the queue; historyTried is the set of unread working-copy HEADs the
	// last one was queued for, so a HEAD the history read cannot reach does not queue one after every job
	// (jobs_history.go; both guarded by mu).
	historyQueued bool
	historyTried  string
}

var _ kit.Repo = (*RepoRuntime)(nil)

// queued is one job in the queue.
type queued struct {
	id   string
	job  change.Job
	open bool // the start job: open the source and cold-index when needed
	l2   bool // an L2 refresh (l2hook.go)
	// upgrade is the rebuild of the saved results the user agreed to (runtime_upgrade.go); it runs even while the
	// repository is blocked.
	upgrade bool
	// symbols is the next lazy source-symbol tier of a progressive cold index (progressive.go).
	symbols bool
	// background is one background snapshot derive (background.go).
	background bool
	// history is the history read queued after a run left a working copy waiting for its HEAD commit (jobs_history.go).
	history bool
	done       func(error)
}

// newRepoRuntime opens the repository's index file and starts its job loop with the start job queued. The index-version
// check (indexVerdict) decides first: saved results of another version, or made by a newer Plumb, are NOT replaced.
// They stay readable, the start job is not queued, and the repository waits in "needs rebuilding" (or "made by a newer
// version") until the user asks for repos.upgradeIndex.
func newRepoRuntime(ctx context.Context, d *Daemon, row *store.Repository) (*RepoRuntime, error) {
	x, err := d.files.Index(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("daemon: open index of %s: %w", row.ID, err)
	}
	log := d.log.With("repo", row.ID.String())
	verdict := d.indexVerdict(ctx, x)
	if !verdict.Current() {
		log.InfoContext(ctx, "daemon: the saved results are not ones this version can write; waiting for the user", "kind", string(verdict.Kind), "reason", string(verdict.Reason))
	}
	readers, err := buildReaders(ctx, x.DB(), row.ID, d.ids)
	if err != nil && !verdict.Current() {
		// The old file cannot serve this build's readers: show an empty repository until it is rebuilt.
		log.WarnContext(ctx, "daemon: the old saved results cannot be read; showing none until they are rebuilt", "err", err)
		if err = x.ServeEmpty(ctx); err == nil {
			readers, err = buildReaders(ctx, x.DB(), row.ID, d.ids)
		}
	}
	if err != nil {
		return nil, err
	}
	rctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	rt := &RepoRuntime{
		d: d, id: row.ID, log: log, x: x, ctx: rctx, cancel: cancel, queue: make(chan *queued, QueueSize),
		done: make(chan struct{}), rec: *row, readers: readers, offline: "opening", verdict: verdict,
		status: kit.Status{State: kit.StateIndexing, Phase: PhaseOpen}, changed: make(chan struct{}),
		act: activity{now: d.clk.Now},
	}
	x.OnSwap(rt.swapped)
	rt.loadSettings(ctx)
	go rt.loop()
	rt.startL2Feed()
	if !verdict.Current() {
		rt.status = kit.Status{State: stateOf(verdict), LastError: string(verdict.Reason)}
		return rt, nil
	}
	rt.startAIFeed()
	if _, err := rt.enqueue(&queued{open: true}); err != nil {
		return nil, errors.Join(err, rt.close())
	}
	return rt, nil
}

// buildReaders builds the index's reader interfaces over db.
func buildReaders(ctx context.Context, db *infra.DB, id repo.RepoID, src ids.Source) (kit.Readers, error) {
	var r kit.Readers
	ix, err := recindex.New(db, id)
	if err != nil {
		return r, fmt.Errorf("daemon: index store: %w", err)
	}
	docs, err := recindex.NewDocuments(db, id.String())
	if err != nil {
		return r, fmt.Errorf("daemon: document store: %w", err)
	}
	contents, err := recindex.NewContents(db, id.String())
	if err != nil {
		return r, fmt.Errorf("daemon: content store: %w", err)
	}
	overlays, err := recindex.NewOverlays(db, id.String())
	if err != nil {
		return r, fmt.Errorf("daemon: overlay store: %w", err)
	}
	links, err := recindex.NewLinkResolutions(db, id.String())
	if err != nil {
		return r, fmt.Errorf("daemon: link store: %w", err)
	}
	feed, err := infra.NewChangeFeed(ctx, db, src)
	if err != nil {
		return r, fmt.Errorf("daemon: change feed: %w", err)
	}
	fnd, err := recindex.NewFindings(db, id.String())
	if err != nil {
		return r, fmt.Errorf("daemon: findings store: %w", err)
	}
	cl, err := recindex.NewClaims(db, id.String())
	if err != nil {
		return r, fmt.Errorf("daemon: claims store: %w", err)
	}
	subs, err := recindex.NewSubsystems(db, id.String())
	if err != nil {
		return r, fmt.Errorf("daemon: subsystems store: %w", err)
	}
	decs, err := recindex.NewDecisions(db, id.String())
	if err != nil {
		return r, fmt.Errorf("daemon: decisions store: %w", err)
	}
	dirs, err := recindex.NewDirectives(db, id.String())
	if err != nil {
		return r, fmt.Errorf("daemon: directives store: %w", err)
	}
	return kit.Readers{Index: indexWithFindings{Index: ix, FindingReader: fnd, ClaimReader: cl, SubsystemReader: subs, DecisionReader: decs, DirectiveReader: dirs}, Documents: withProvisionalPaths(docs), Contents: contents, Overlays: overlays, Resolutions: links.Effective(), Feed: feed}, nil
}

// swapped rebuilds the readers over the database a rebuild swapped in (decisions/m2-09-index-swap-order.md).
func (rt *RepoRuntime) swapped(db *infra.DB) {
	r, err := buildReaders(rt.ctx, db, rt.id, rt.d.ids)
	if err != nil {
		rt.log.ErrorContext(rt.ctx, "daemon: readers over the swapped index", "err", err)
		return
	}
	rt.mu.Lock()
	rt.readers = r
	rt.mu.Unlock()
}

// notifyLocked wakes every Wait; the caller holds rt.mu.
func (rt *RepoRuntime) notifyLocked() {
	close(rt.changed)
	rt.changed = make(chan struct{})
}

// Enqueue queues job (its Repo is set to this repository) and returns its id. done, when set, is called on the job
// goroutine with the job's outcome; a job dropped at shutdown gets ErrClosed. A full queue fails with ErrQueueFull.
func (rt *RepoRuntime) Enqueue(_ context.Context, job change.Job, done func(error)) (string, error) { //nolint:gocritic // hugeParam: jobs are values.
	job.Repo = rt.id
	return rt.enqueue(&queued{job: job, done: done})
}

func (rt *RepoRuntime) enqueue(q *queued) (string, error) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.closing {
		return "", ErrClosed
	}
	if err := blockedErrOf(rt.verdict); err != nil && !q.upgrade {
		return "", err
	}
	if !q.internal() && len(rt.queue) >= QueueSize-internalReserve {
		return "", ErrQueueFull // the last slots are kept for the runtime's own follow-up jobs (jobs_history.go)
	}
	q.id = rt.d.ids.New().String()
	select {
	case rt.queue <- q:
		rt.pending++
		rt.notifyLocked()
		return q.id, nil
	default:
		return "", ErrQueueFull
	}
}

// loop runs the queued jobs one at a time until the runtime closes.
func (rt *RepoRuntime) loop() {
	defer close(rt.done)
	for {
		select {
		case <-rt.ctx.Done():
			return
		case q := <-rt.queue:
			if rt.ctx.Err() != nil { // closing: the queued jobs are dropped by close
				rt.fail(q)
				return
			}
			atIndexPriority(rt.ctx, rt.log, func() { rt.run(q) })
		}
	}
}

// run runs one job and records its outcome in the status.
func (rt *RepoRuntime) run(q *queued) {
	var err error
	if !q.upgrade { // the upgrade job opens the source itself, after the fresh results are in place
		err = rt.ensureOpen()
	}
	if err == nil {
		err = rt.runJob(q)
	}
	closing := rt.ctx.Err() != nil
	if err == nil && !closing {
		rt.queueHistoryRead()
	}
	// A job that leaves source tiers pending is not the end of the index: the next tier is queued now and the
	// status stays Indexing (phase symbols) until the last tier, so the app never sees idle between tiers.
	tiersLeft := err == nil && !closing && rt.queueSymbols()
	// After the source tiers, the snapshots a full run left for the background are derived one job each; the
	// repository's first index is done (the default branch and the active worktree are), but it stays indexing.
	bgLeft := err == nil && !closing && !tiersLeft && rt.queueBackground()
	if p := rt.pipeline(); p != nil && !closing {
		rt.saveBackground(p)
	}
	if !closing && !tiersLeft && !bgLeft {
		rt.act.end(err != nil)
	}
	rt.mu.Lock()
	rt.status.JobID, rt.status.Phase, rt.status.Done, rt.status.Total = "", "", 0, 0
	switch {
	case closing:
		// Shutting down: the job was cancelled (jobs are idempotent, S28); the next start runs it again.
	case tiersLeft:
		rt.status.State, rt.status.Phase, rt.status.LastError = kit.StateIndexing, PhaseSymbols, ""
	case bgLeft:
		rt.status.State, rt.status.Phase, rt.status.LastError = kit.StateIndexing, PhaseDerive, ""
		rt.status.IndexedAt = rt.d.clk.Now()
	case errors.Is(err, errOffline):
		rt.status.State, rt.status.LastError = kit.StateOffline, ReasonRepoMissing
	case isUpgradeError(err):
		// A rebuild that did not finish: the old results are back, so the repository is waiting for the user again.
		rt.status.State, rt.status.LastError = stateOf(rt.verdict), string(rt.verdict.Reason)
	case err != nil:
		rt.status.State, rt.status.LastError = kit.StateFailed, err.Error()
	default:
		rt.status.State, rt.status.LastError = kit.StateIdle, ""
		rt.status.IndexedAt = rt.d.clk.Now()
	}
	state := rt.status.State
	if q.upgrade {
		rt.upgrading = false
	}
	rt.mu.Unlock()
	switch {
	case closing:
	case err != nil:
		rt.log.WarnContext(rt.ctx, "daemon: job did not complete", "job", q.id, "state", string(state), "err", err)
	case tiersLeft, bgLeft:
		rt.log.DebugContext(rt.ctx, "daemon: source tiers or background derive pending, index not idle yet", "job", q.id)
		if q.open {
			rt.startWatcher()
		}
	default:
		rt.d.events.Publish(rt.ctx, kit.Event{
			Topic: gen.TopicIndexProgress, Key: rt.id.String(), Kind: gen.EventKindIndexIdleV1,
			Data: &gen.IndexIdle{RepoID: rt.id.String()},
		})
		if q.open {
			rt.startWatcher()
		}
	}
	if q.done != nil {
		if closing {
			err = cancelled(err)
		}
		q.done(err)
	}
	rt.mu.Lock()
	rt.pending--
	rt.notifyLocked()
	rt.mu.Unlock()
}

// runJob runs q on the open pipeline.
func (rt *RepoRuntime) runJob(q *queued) error {
	phase := string(q.job.Kind)
	switch {
	case q.upgrade:
		phase = PhaseCold
	case q.open:
		phase = PhaseOpen
	case q.l2:
		phase = PhaseL2
	case q.symbols:
		phase = PhaseSymbols
	case q.background:
		phase = PhaseDerive
	}
	rt.setRunning(q.id, phase)
	if q.history {
		rt.mu.Lock()
		rt.historyQueued = false // from now on a working copy found waiting queues the next read
		rt.mu.Unlock()
	}
	if q.upgrade {
		return rt.upgradeAndIndex(q.id)
	}
	if q.symbols {
		return rt.indexSymbols()
	}
	if q.background {
		return rt.deriveBackground()
	}
	if q.open {
		return rt.coldIfNeeded(q.id)
	}
	if q.l2 {
		return rt.refreshL2()
	}
	return rt.pipeline().Apply(rt.ctx, q.job)
}

// setRunning marks the job running and publishes its progress.
func (rt *RepoRuntime) setRunning(jobID, phase string) {
	rt.gate.reset()
	rt.agate.reset()
	rt.act.begin(phase == PhaseSymbols || phase == PhaseDerive, phase == PhaseCold || phase == string(change.Deep), runText(phase))
	rt.mu.Lock()
	rt.status.State, rt.status.Phase, rt.status.JobID, rt.status.Done, rt.status.Total = kit.StateIndexing, phase, jobID, 0, 0
	rt.notifyLocked()
	rt.mu.Unlock()
	rt.d.events.Publish(rt.ctx, kit.Event{
		Topic: gen.TopicIndexProgress, Key: rt.id.String(), Kind: gen.EventKindIndexProgressV1,
		Data: &gen.IndexProgress{RepoID: rt.id.String(), Phase: gen.IndexPhaseIdentify},
	})
}

// coldIfNeeded runs a cold index when the index has never completed one, or completed it under other versions than
// the pipeline's current ones, and then records the versions (decisions/mp-03-cold-versions.md).
func (rt *RepoRuntime) coldIfNeeded(jobID string) error {
	p := rt.pipeline()
	stored, ok, err := storedVersions(rt.ctx, rt.x.DB())
	if err != nil {
		return err
	}
	current := p.Versions()
	if ok && stored.Equal(current) {
		return rt.resumeBackground(rt.ctx, p)
	}
	rt.setRunning(jobID, PhaseCold)
	rt.log.InfoContext(rt.ctx, "daemon: cold index", "built_before", ok)
	if err := p.Cold(rt.ctx); err != nil {
		return fmt.Errorf("daemon: cold index: %w", err)
	}
	if p.SymbolsPending() {
		// The symbol tiers follow as queued jobs (progressive.go), which record the versions after the last one: a
		// restart before then cold-indexes again, finding the finished tiers current.
		return nil
	}
	return storeVersions(rt.ctx, rt.x.DB(), current)
}

// ensureOpen opens the source and the pipeline when they are not open: it resolves the repository's folder through
// the registry (which follows a moved folder) and opens it read-only. A missing folder is errOffline.
func (rt *RepoRuntime) ensureOpen() error {
	rt.mu.Lock()
	open := rt.src != nil
	rt.mu.Unlock()
	if open {
		return nil
	}
	res, err := rt.d.reg.Resolve(rt.ctx, actor.LocalOwner(), rt.id)
	if err != nil {
		return fmt.Errorf("daemon: resolve repository: %w", err)
	}
	rt.mu.Lock()
	rt.rec = res.Repository
	rt.mu.Unlock()
	if res.Status == locator.StatusMissing {
		rt.setOffline(ReasonRepoMissing)
		return errOffline
	}
	if res.Status == locator.StatusMoved {
		rt.log.InfoContext(rt.ctx, "daemon: repository moved", "from", res.PreviousPath, "to", res.Repository.RootPath)
	}
	root := res.Repository.RootPath
	src, err := rt.openSource(root)
	if err != nil {
		if _, statErr := os.Stat(root); errors.Is(statErr, os.ErrNotExist) {
			rt.setOffline(ReasonRepoMissing)
			return errOffline
		}
		return fmt.Errorf("daemon: open repository %s: %w", root, err)
	}
	p, err := pipeline.New(pipeline.Deps{
		RepoID: rt.id, Source: src, Files: rt.d.files, Selector: rt.d.cfg.Selector, Clock: rt.d.clk, Logger: rt.log,
		AsOf: pipeline.LocalDayBoundaryAsOf(rt.d.clk), Progressive: true, Background: true, Progress: rt.onProgress, Stage: rt.onStage, Note: rt.onNote, Settled: rt.onSettled,
		Policy: rt.policy, Filter: rt.filter,
		Catalogue: rt.catalogue(),
	})
	if err != nil {
		return errors.Join(fmt.Errorf("daemon: pipeline: %w", err), src.Close())
	}
	rt.mu.Lock()
	rt.src, rt.pipe, rt.offline = src, p, ""
	rt.mu.Unlock()
	return nil
}

// catalogue is the pipeline's engines: every registered engine, with the tripwires engine judged by the on-device
// model through the AI router's contradiction.check task (fq-12, decisions/fq-10-judge-model-wiring.md). A keyword
// decision-watch hit is checked by the model, or shows as waiting to be checked when none is ready (AI off, no
// worker, not ready). Hosted stays off: the router's policy is on-device only. A nil router (AI off at launch)
// makes every hit wait with "AI checking is turned off".
func (rt *RepoRuntime) catalogue() []derive.Engine {
	return derive.CatalogueWith(derive.NewTripwiresEngine(judge.Contradictions{Router: rt.d.AIRouter(), RepoID: rt.id.String()}))
}

// openSource opens root read-only: through git when it is a repository, and through the folder itself (a plain
// folder, decisions/mp-20-plain-folder-daemon.md) when git says it is not one. The git path is unchanged.
func (rt *RepoRuntime) openSource(root string) (repo.Full, error) {
	if _, err := rt.d.facts.Read(rt.ctx, root); errors.Is(err, contract.ErrNotARepository) {
		src, err := plain.Open(rt.ctx, root, plain.Options{FoldCase: caseInsensitive(root)})
		if err != nil {
			return nil, err
		}
		return &folderSource{Full: src, root: root, index: rt.Index}, nil
	}
	return reposource.OpenFull(rt.ctx, reposource.Deps{
		Runner: rt.d.pool.ForRepo(), Executable: rt.d.cfg.Git, Root: root, Clock: rt.d.clk, Logger: rt.log,
	})
}

// caseInsensitive reports whether root's volume folds case, by asking for the folder under its name with the case
// of every letter swapped: git's core.ignorecase for a folder that has no git config to say.
func caseInsensitive(root string) bool {
	base := filepath.Base(root)
	swapped := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsUpper(r):
			return unicode.ToLower(r)
		case unicode.IsLower(r):
			return unicode.ToUpper(r)
		}
		return r
	}, base)
	if swapped == base {
		return false
	}
	a, errA := os.Stat(root)
	b, errB := os.Stat(filepath.Join(filepath.Dir(root), swapped))
	return errA == nil && errB == nil && os.SameFile(a, b)
}

func (rt *RepoRuntime) setOffline(reason string) {
	rt.mu.Lock()
	rt.offline = reason
	rt.mu.Unlock()
}

func (rt *RepoRuntime) pipeline() *pipeline.Pipeline {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.pipe
}

// startWatcher starts live updates once, after the start job succeeded, when Config.Watch is set.
func (rt *RepoRuntime) startWatcher() {
	if rt.d.cfg.Watch == nil {
		return
	}
	rt.mu.Lock()
	started := rt.watcher != nil
	rt.mu.Unlock()
	if started {
		return
	}
	w, err := rt.d.cfg.Watch(rt.ctx, rt)
	if err != nil {
		rt.log.WarnContext(rt.ctx, "daemon: live updates did not start", "err", err)
		return
	}
	rt.mu.Lock()
	if rt.closing {
		rt.mu.Unlock()
		if err := w.Close(); err != nil {
			rt.log.WarnContext(rt.ctx, "daemon: close watcher", "err", err)
		}
		return
	}
	rt.watcher = w
	rt.notifyLocked()
	rt.mu.Unlock()
}

// Wait blocks until the runtime has no job queued or running, or ctx ends, and returns the status then.
func (rt *RepoRuntime) Wait(ctx context.Context) (kit.Status, error) {
	for {
		rt.mu.Lock()
		if rt.pending == 0 || rt.closing {
			st := rt.statusLocked()
			rt.mu.Unlock()
			return st, nil
		}
		ch := rt.changed
		rt.mu.Unlock()
		select {
		case <-ctx.Done():
			return rt.Status(), ctx.Err()
		case <-ch:
		}
	}
}

// Counters are the pipeline's running totals since the source was opened; zero before that.
func (rt *RepoRuntime) Counters() pipeline.Counters {
	if p := rt.pipeline(); p != nil {
		return p.Counters()
	}
	return pipeline.Counters{}
}

// IndexFile is the repository's index file (for composition and tests; handlers use Readers).
func (rt *RepoRuntime) IndexFile() *files.IndexFile { return rt.x }

// ID is the repository id.
func (rt *RepoRuntime) ID() repo.RepoID { return rt.id }

// Record is the repository's ledger row as last resolved.
func (rt *RepoRuntime) Record() store.Repository {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.rec
}

// Index is the repository's index handle; later stores are reached with kit.As on it.
func (rt *RepoRuntime) Index() store.IndexReader {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.readers.Index
}

// Readers are the index's reader interfaces.
func (rt *RepoRuntime) Readers() kit.Readers {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.readers
}

// Source reads the repository; while it is not open every read fails with an error wrapping kit.ErrRepoMissing.
func (rt *RepoRuntime) Source() repo.Full {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.src == nil {
		return offlineSource{id: rt.id, reason: rt.offline}
	}
	return rt.src
}

// Status is the repository's runtime status.
func (rt *RepoRuntime) Status() kit.Status {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.statusLocked()
}

func (rt *RepoRuntime) statusLocked() kit.Status {
	st := rt.status
	if st.State == kit.StateIdle && rt.watcher != nil && rt.watcher.Paused() {
		st.State = kit.StatePaused
	}
	if rt.pipe != nil {
		st.ChecksIncomplete = rt.pipe.ChecksIncomplete()
		st.Settling = rt.pipe.Settling()
	}
	return st
}

// ActiveWorktree is the worktree the user has open; "" is the main checkout (the only one v1's daemon indexes as
// the working tree until a client opens another).
func (rt *RepoRuntime) ActiveWorktree() string { return "" }

// Reconcile queues a deep reconcile job (S28) and returns its id.
func (rt *RepoRuntime) Reconcile(ctx context.Context) (string, error) {
	return rt.Enqueue(ctx, change.Job{Kind: change.Deep, Lane: change.P2}, nil)
}

// SetWatching pauses or resumes live updates through the watcher (Config.Watch), which keeps the state across
// restarts. Without Config.Watch it fails with ErrNoWatcher.
func (rt *RepoRuntime) SetWatching(ctx context.Context, paused bool) error {
	if rt.d.cfg.Watch == nil {
		return ErrNoWatcher
	}
	rt.mu.Lock()
	w := rt.watcher
	rt.mu.Unlock()
	if w == nil {
		return fmt.Errorf("daemon: repository %s is not watched yet (state %s)", rt.id, rt.Status().State)
	}
	if err := w.SetPaused(ctx, paused); err != nil {
		return err
	}
	if paused {
		rt.act.note(textWatchPaused)
	} else {
		rt.act.note(textWatchResumed)
	}
	rt.mu.Lock()
	rt.notifyLocked()
	rt.mu.Unlock()
	return nil
}

// close stops accepting jobs, stops the watcher, cancels the running job, fails the queued ones with ErrClosed and
// closes the source. The index file is closed with the data directory's stores.
func (rt *RepoRuntime) close() error {
	rt.mu.Lock()
	if rt.closing {
		rt.mu.Unlock()
		<-rt.done
		return nil
	}
	rt.closing = true
	w := rt.watcher
	rt.notifyLocked()
	rt.mu.Unlock()
	var errs []error
	if w != nil {
		errs = append(errs, w.Close())
	}
	rt.cancel()
	<-rt.done
	rt.stopSettled()
	rt.stopBackgroundTimer()
	rt.stopL2Feed()
	rt.stopAIFeed()
	rt.dropQueued()
	rt.mu.Lock()
	src := rt.src
	rt.src, rt.pipe, rt.offline = nil, nil, "closed"
	rt.notifyLocked()
	rt.mu.Unlock()
	if src != nil {
		errs = append(errs, src.Close())
	}
	return errors.Join(errs...)
}

// cancelled is the outcome of a job cut short by shutdown: ErrClosed, with the job's own error when it had one.
func cancelled(err error) error {
	if err == nil || errors.Is(err, ErrClosed) {
		return ErrClosed
	}
	return fmt.Errorf("%w: %w", ErrClosed, err)
}

// fail ends a job that did not run with ErrClosed.
func (rt *RepoRuntime) fail(q *queued) {
	if q.done != nil {
		q.done(ErrClosed)
	}
	rt.mu.Lock()
	rt.pending--
	rt.notifyLocked()
	rt.mu.Unlock()
}

// dropQueued fails every job still in the queue with ErrClosed; the loop has stopped.
func (rt *RepoRuntime) dropQueued() {
	for {
		select {
		case q := <-rt.queue:
			rt.fail(q)
		default:
			return
		}
	}
}

func isUpgradeError(err error) bool {
	var ue *upgradeError
	return errors.As(err, &ue)
}
