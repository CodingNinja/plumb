package derive

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/curation"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/reattach"
	"plumb.app/backend/internal/store"
)

// ErrEvidence is the error of a run whose CheckEvidence hook found a finding without evidence (§15.3 invariant #8).
var ErrEvidence = errors.New("derive: finding without evidence")

// ErrInput is the error of a Run whose Input is malformed (an unknown mode or layer set, a dirty run without a
// batch, an L2 pass without a ledger snapshot, a base Env without a store the run needs).
var ErrInput = errors.New("derive: invalid run input")

// Deps are what New needs.
type Deps struct {
	// Catalogue is the engines to run, in any order (Catalogue() in production).
	Catalogue []Engine
	// Clock times the engines for the Report (S14). It is never used for as_of, which comes in as Input.AsOf.
	Clock clock.Clock
	// Logger receives the per-engine report and a refused catalogue; nil discards.
	Logger *slog.Logger
	// CheckEvidence makes the runner count the snapshot's findings without evidence after every engine and fail the
	// run on any (invariant #8). Tests and the acceptance suite set it.
	CheckEvidence bool
	// Isolate makes an engine's failure local: the runner logs it, skips the engines that read what the failed
	// engine writes, runs the rest and reports both in the Report, so one engine cannot leave a repository with
	// nothing published. A cancelled context and a CheckEvidence failure still stop the run. The spec is silent
	// on engine failures at run time (§8.6 refuses only an invalid DAG, at startup), so this is a pipeline choice.
	Isolate bool
}

// Mode says which documents the L1 pass re-derives.
type Mode int

// The modes. The zero Mode is invalid, so a run never defaults to either by accident.
const (
	// Full re-derives every document of the snapshot.
	Full Mode = iota + 1
	// Dirty re-derives Input.Batch plus its one-hop neighbours (runner_dirty.go).
	Dirty
)

// Layers says which passes a Run makes.
type Layers int

// The layer sets. The zero value is invalid.
const (
	OnlyL1 Layers = 1 << iota
	OnlyL2
	Both = OnlyL1 | OnlyL2
)

// Input is one run's input.
type Input struct {
	// Env is the base environment: repository, snapshot, readers, stores, Extractor, Blamer, Files and IndexDB.
	// The runner sets L2, Dirty, Candidates and Logger itself and ignores what Env holds there.
	Env Env
	// Mode applies to the L1 pass; L2 always runs over the whole snapshot.
	Mode   Mode
	Layers Layers
	// Batch is the docs and files the batch touched, for a Dirty run.
	Batch *DirtySet
	// AsOf is the frozen day-boundary as_of, Unix ms UTC (meta.as_of), and Ledger the snapshot L2 reads; its Hash
	// is meta.ledger_hash. Both are L2 only: no L1 engine sees them.
	AsOf   int64
	Ledger *ledgerview.Snapshot
	// ReattachTies are passed to the L2 engines (L2Env.ReattachTies).
	ReattachTies []reattach.Tie
	// Curation is the corrections file's entries (.plumb/curation.json), passed to the L2 engines (L2Env.Curation).
	Curation []curation.Entry
	// NotComputed are columns an earlier run of the same publish could not compute (Report.NotComputed): the engines
	// that read them are skipped (Deps.Isolate only).
	NotComputed []engine.Column
	// Progress, when set, is called when the run starts (0 of n) and after each engine that was run, skipped or
	// failed: done engines of the n the requested layers hold. It counts steps for a progress display; it never
	// influences the run, and it is called on the run's goroutine, so it must be cheap.
	Progress func(done, total int)
	// Publishing, when set, is called on the run's goroutine just before the L2 pass publishes its staged findings
	// (the snapshot's checks have finished); it must be cheap.
	Publishing func()
}

// EngineReport is what one engine did in a run.
type EngineReport struct {
	Name  string
	Layer engine.Layer
	// Rows counts the rows the engine handed to the Graph, Scores and Findings stores plus the candidates it
	// emitted.
	Rows     int
	Duration time.Duration
}

// Report is what a run did, in run order. It holds the engines that finished, so a failed or cancelled run
// reports how far it got.
type Report struct {
	Engines []EngineReport
	// Dirty is the expanded dirty set of the L1 pass; nil for a full run or a run without L1.
	Dirty *DirtySet
	// DocsDerived is how many documents the L1 pass derived: the dirty set's, or every document of a full run.
	DocsDerived int
	// Failed are the engines that failed and Skipped the ones not run because they read a column a failed engine
	// writes (Deps.Isolate only); their output is not computed for the snapshot. NotComputed are the columns
	// involved, for the next run's Input.NotComputed.
	Failed      []EngineFailure
	Skipped     []string
	NotComputed []engine.Column
	// Findings says what the swap of the staged findings did (L2 passes only; a failed or cancelled pass swaps none).
	Findings FindingsSwap
}

// EngineFailure is one engine that failed in an isolated run.
type EngineFailure struct {
	Name string
	Err  error
}

// Runner runs a validated engine catalogue (§8.6 S6). It is safe to call Run from one goroutine at a time per
// snapshot; engines run one after another, so each engine's store units are committed before the next reads.
type Runner struct {
	order   []Engine
	specs   []engine.Spec
	err     error
	clock   clock.Clock
	log     *slog.Logger
	check   bool
	isolate bool
	// l2Unowned are the L2 score columns no L2 engine of the catalogue writes: the pass resets them when it starts,
	// so a column whose engine left the catalogue does not keep a value nobody computes any more.
	l2Unowned []engine.Column
	// work counts the documents the L1 passes derived (incremental.go).
	work workCounter
}

// New validates the catalogue with engine.Validate against engine.InputColumns and returns a Runner that runs it
// in DAG order. A refused catalogue is logged and returned, and every Run of the returned Runner fails with the
// same error, so the pipeline never publishes a generation derived by an invalid DAG (§8.6: release logs and
// refuses to publish; tests behave the same way).
func New(d Deps) (*Runner, error) {
	r := &Runner{clock: d.Clock, log: d.Logger, check: d.CheckEvidence, isolate: d.Isolate}
	if r.log == nil {
		r.log = slog.New(slog.DiscardHandler)
	}
	r.err = r.validate(d)
	if r.err != nil {
		r.log.Error("derive: engine catalogue refused; nothing will be published", "err", r.err)
		return r, r.err
	}
	return r, nil
}

func (r *Runner) validate(d Deps) error {
	if d.Clock == nil {
		return errors.New("derive: Deps.Clock is nil")
	}
	specs := make([]engine.Spec, 0, len(d.Catalogue))
	byName := make(map[string]Engine, len(d.Catalogue))
	for i, e := range d.Catalogue {
		if e == nil {
			return fmt.Errorf("derive: catalogue entry %d is nil", i)
		}
		s := e.Spec()
		specs = append(specs, s)
		byName[s.Name] = e
	}
	order, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		return fmt.Errorf("derive: engine catalogue: %w", err)
	}
	r.specs = order
	r.order = make([]Engine, len(order))
	for i := range order {
		r.order[i] = byName[order[i].Name]
	}
	owned := map[engine.Column]bool{}
	for i := range order {
		if order[i].Layer == engine.L2 {
			for _, c := range order[i].Writes {
				owned[c] = true
			}
		}
	}
	for _, c := range store.L2ScoreColumns {
		if !owned[c] {
			r.l2Unowned = append(r.l2Unowned, c)
		}
	}
	return nil
}

// Specs returns the validated specs in run order (nil for a refused catalogue).
func (r *Runner) Specs() []engine.Spec { return append([]engine.Spec(nil), r.specs...) }

// Run derives in.Env.Key: the L1 engines over the dirty set (or everything), then PrepareL2 with in.AsOf and the
// ledger hash, then the L2 engines over the whole snapshot. It stops at the first error, at a cancelled context
// (between engines; an engine's own units stop between units) and, with CheckEvidence, at a finding without
// evidence. Every engine write is idempotent, so a stopped run leaves the snapshot fit for a re-run; the caller
// publishes only after a nil error. The L2 findings are staged and swapped into the store in one transaction when
// the pass has finished (stage.go); each L2 engine's scores are staged and swapped in one transaction when that
// engine has finished (score_stage.go), so an engine that fails leaves the previous pass's values of its columns.
func (r *Runner) Run(ctx context.Context, in *Input) (Report, error) {
	var rep Report
	if r.err != nil {
		return rep, r.err
	}
	if err := checkInput(in); err != nil {
		return rep, err
	}
	// One history walk per run, shared by the engines that ask what is gone (gone.go); never kept across runs.
	in.Env.gone = &goneCache{}
	defer func() { in.Env.gone = nil }()
	steps := r.stepCounter(in)
	if in.Layers&OnlyL1 != 0 {
		var dirty *DirtySet
		if in.Mode == Dirty {
			var err error
			if dirty, err = expandDirty(ctx, &in.Env, in.Batch); err != nil {
				return rep, err
			}
			rep.Dirty = dirty
		}
		if err := r.pass(ctx, in, engine.L1, dirty, nil, &rep, steps); err != nil {
			return rep, err
		}
		n, err := docsOfPass(ctx, &in.Env, dirty)
		if err != nil {
			return rep, err
		}
		rep.DocsDerived = n
		r.work.add(in.Env.Key.ViewID(), n)
	}
	if in.Layers&OnlyL2 == 0 {
		return rep, nil
	}
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	asOf, hash := time.UnixMilli(in.AsOf).UTC(), in.Ledger.Hash()
	if err := in.Env.Scores.Update(ctx, func(tx store.ScoreTx) error {
		if err := tx.PrepareL2(in.Env.Key, asOf, hash); err != nil {
			return err
		}
		if len(r.l2Unowned) == 0 {
			return nil
		}
		return tx.ResetL2Columns(in.Env.Key, r.l2Unowned)
	}); err != nil {
		return rep, fmt.Errorf("derive: PrepareL2: %w", err)
	}
	l2 := &L2Env{
		Context:      engine.L2Context{L1: in.Env.L1, AsOf: in.AsOf, LedgerHash: hash},
		Ledger:       in.Ledger,
		ReattachTies: in.ReattachTies,
		Curation:     in.Curation,
	}
	if in.Env.Findings != nil {
		l2.stage = newFindingStage(in.Env.Findings, in.Env.Key)
	}
	if err := r.pass(ctx, in, engine.L2, nil, l2, &rep, steps); err != nil {
		return rep, err
	}
	if l2.stage == nil {
		return rep, nil
	}
	var err error
	if rep.Findings, err = l2.stage.swap(ctx, in.Publishing); err != nil {
		return rep, err
	}
	return rep, nil
}

func checkInput(in *Input) error {
	switch {
	case in == nil:
		return fmt.Errorf("%w: nil input", ErrInput)
	case in.Layers&^Both != 0 || in.Layers == 0:
		return fmt.Errorf("%w: layers %d", ErrInput, in.Layers)
	case in.Layers&OnlyL1 != 0 && in.Mode != Full && in.Mode != Dirty:
		return fmt.Errorf("%w: mode %d", ErrInput, in.Mode)
	case in.Layers&OnlyL1 != 0 && in.Mode == Dirty && in.Batch == nil:
		return fmt.Errorf("%w: a dirty run needs a batch", ErrInput)
	case in.Layers&OnlyL2 != 0 && in.Ledger == nil:
		return fmt.Errorf("%w: an L2 pass needs a ledger snapshot", ErrInput)
	case in.Layers&OnlyL2 != 0 && in.AsOf <= 0:
		return fmt.Errorf("%w: an L2 pass needs as_of", ErrInput)
	case in.Layers&OnlyL2 != 0 && in.Env.Scores == nil:
		return fmt.Errorf("%w: an L2 pass needs the score store (PrepareL2)", ErrInput)
	}
	return nil
}

// pass runs the engines of layer in order. Candidates live for one pass: only L2 engines may emit them.
func (r *Runner) pass(ctx context.Context, in *Input, layer engine.Layer, dirty *DirtySet, l2 *L2Env, rep *Report, steps *stepCounter) error {
	var cands candidates
	lost := map[engine.Column]bool{}
	for _, c := range slices.Concat(in.NotComputed, rep.NotComputed) {
		lost[c] = true
	}
	lost2 := func() []engine.Column { return slices.Sorted(maps.Keys(lost)) }
	for i, e := range r.order {
		spec := &r.specs[i]
		if spec.Layer != layer {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.isolate && slices.ContainsFunc(spec.Reads, func(c engine.Column) bool { return lost[c] }) {
			r.log.WarnContext(ctx, "derive: engine skipped: an input engine failed", "engine", spec.Name)
			rep.Skipped = append(rep.Skipped, spec.Name)
			for _, c := range spec.Writes {
				lost[c] = true
			}
			rep.NotComputed = lost2()
			steps.advance()
			continue
		}
		var rows int
		env := in.Env
		env.L2, env.Dirty = l2, dirty
		var scores *scoreStage
		var marked findingMark
		if l2 != nil {
			if l2.stage != nil {
				env.Findings = l2.stage // staged until the pass ends (stage.go)
				marked = l2.stage.mark()
			}
			scores = newScoreStage(in.Env.Scores, in.Env.Key, spec) // staged until the engine ends (score_stage.go)
			env.Scores = scores
		}
		env.Logger = r.log.With("engine", spec.Name)
		env.Candidates = newEngineSink(spec, &cands, &rows)
		wrapStores(&env, &rows)

		start := r.clock.Now()
		err := e.Run(ctx, &env)
		if err == nil && scores != nil {
			// The engine has finished: its output is swapped even if the run was cancelled meanwhile, as an engine's
			// own writes were committed before staging; the next engine sees the cancel.
			if err = scores.swap(context.WithoutCancel(ctx)); err != nil {
				err = fmt.Errorf("swap scores: %w", err)
			}
		}
		took := r.clock.Now().Sub(start)
		if err != nil && l2 != nil && l2.stage != nil {
			l2.stage.restore(marked) // what the failed engine staged is dropped; the previous rows stay
		}
		if err != nil {
			if !r.isolate || ctx.Err() != nil || errors.Is(err, ErrEvidence) {
				return fmt.Errorf("derive: engine %s: %w", spec, err)
			}
			r.log.ErrorContext(ctx, "derive: engine failed; its previous output stays for this snapshot, the rest is published",
				"engine", spec.Name, "err", err)
			rep.Failed = append(rep.Failed, EngineFailure{Name: spec.Name, Err: fmt.Errorf("derive: engine %s: %w", spec, err)})
			for _, c := range spec.Writes {
				lost[c] = true
			}
			rep.NotComputed = lost2()
			steps.advance()
			continue
		}
		rep.Engines = append(rep.Engines, EngineReport{Name: spec.Name, Layer: layer, Rows: rows, Duration: took})
		steps.advance()
		r.log.DebugContext(ctx, "derive: engine done", "engine", spec.Name, "layer", string(layer), "rows", rows, "duration", took)
		if r.check && in.Env.Findings != nil {
			n, err := in.Env.Findings.WithoutEvidence(ctx, in.Env.Key)
			if err != nil {
				return fmt.Errorf("derive: evidence check after %s: %w", spec, err)
			}
			if n != 0 {
				return fmt.Errorf("%w: %d after engine %s (invariant #8)", ErrEvidence, n, spec)
			}
		}
	}
	return nil
}

// stepCounter reports Input.Progress: engines done of the engines the run's layers hold.
type stepCounter struct {
	fn          func(done, total int)
	done, total int
}

// stepCounter builds the counter of one run and reports its start; nil when the input asks for no progress.
func (r *Runner) stepCounter(in *Input) *stepCounter {
	if in.Progress == nil {
		return nil
	}
	c := &stepCounter{fn: in.Progress}
	for i := range r.specs {
		if (r.specs[i].Layer == engine.L1 && in.Layers&OnlyL1 != 0) || (r.specs[i].Layer == engine.L2 && in.Layers&OnlyL2 != 0) {
			c.total++
		}
	}
	c.fn(0, c.total)
	return c
}

func (c *stepCounter) advance() {
	if c == nil {
		return
	}
	c.done++
	c.fn(c.done, c.total)
}

// Staged L2 scores, one engine at a time (decisions/fp-31b-staged-l2-scores.md). The L2 pass starts with
// ScoreTx.PrepareL2, which keeps every value the previous pass published. While an L2 engine runs, its score writes
// go to a scoreStage in memory: the store, and so every reader, keeps the previous values. When the engine returns
// nil the runner swaps the stage into the store in one transaction (store.AtomicScoreWriter): ResetL2Columns of the
// L2 score columns the engine's spec writes, then its writes in the order it made them. An engine that fails, or is
// cancelled, swaps nothing, so its columns keep the previous pass's values, and its staged findings are dropped
// from the finding stage (findingMark). Only the engine's own output is held, never a copy of a table.

// scoreStage is the ScoreStore an L2 engine sees: reads go to the store, writes are kept until swap.
type scoreStage struct {
	store.ScoreStore
	key   store.SnapshotKey
	reset []engine.Column

	mu  sync.Mutex
	ops []func(store.ScoreTx) error
}

// newScoreStage stages the score writes of the engine of spec; reset are its columns among store.L2ScoreColumns.
func newScoreStage(base store.ScoreStore, key store.SnapshotKey, spec *engine.Spec) *scoreStage {
	s := &scoreStage{ScoreStore: base, key: key}
	for _, c := range spec.Writes {
		if store.IsL2ScoreColumn(c) {
			s.reset = append(s.reset, c)
		}
	}
	return s
}

// errStagedPass is what an L2 engine gets when it calls the runner's own pass operations.
var errStagedPass = errors.New("derive: BeginL2, PrepareL2 and ResetL2Columns belong to the runner, not to an L2 engine")

// Update runs fn against a recorder and keeps its writes when fn returns nil. Nothing reaches the store.
func (s *scoreStage) Update(_ context.Context, fn func(store.ScoreTx) error) error {
	rec := &scoreRecord{}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	s.mu.Lock()
	s.ops = append(s.ops, rec.ops...)
	s.mu.Unlock()
	return nil
}

// swap applies the reset of the engine's columns and its staged writes in one transaction. An engine that owns no
// L2 score column and wrote nothing swaps nothing.
func (s *scoreStage) swap(ctx context.Context) error {
	s.mu.Lock()
	ops := s.ops
	s.ops = nil
	s.mu.Unlock()
	if len(s.reset) == 0 && len(ops) == 0 {
		return nil
	}
	write := func(tx store.ScoreTx) error {
		if len(s.reset) > 0 {
			if err := tx.ResetL2Columns(s.key, s.reset); err != nil {
				return err
			}
		}
		for _, op := range ops {
			if err := op(tx); err != nil {
				return err
			}
		}
		return nil
	}
	if a, ok := s.ScoreStore.(store.AtomicScoreWriter); ok {
		return a.UpdateAtomic(ctx, write)
	}
	return s.ScoreStore.Update(ctx, write)
}

// scoreRecord is the ScoreTx of one staged Update. It reads each iterator once, when called, so the engine's slices
// may change after its Update returns; the store checks the values when the stage is swapped.
type scoreRecord struct {
	ops []func(store.ScoreTx) error
	err error
}

func (r *scoreRecord) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

func stageSeq[T any](r *scoreRecord, docs iter.Seq[T], set func(store.ScoreTx, iter.Seq[T]) error) error {
	items := slices.Collect(docs)
	r.ops = append(r.ops, func(tx store.ScoreTx) error { return set(tx, slices.Values(items)) })
	return nil
}

func (r *scoreRecord) SetL1Classification(key store.SnapshotKey, docs iter.Seq[store.DocClassification]) error {
	return stageSeq(r, docs, func(tx store.ScoreTx, s iter.Seq[store.DocClassification]) error {
		return tx.SetL1Classification(key, s)
	})
}

func (r *scoreRecord) BeginL2(store.SnapshotKey, time.Time, string) error {
	return r.fail(errStagedPass)
}

func (r *scoreRecord) PrepareL2(store.SnapshotKey, time.Time, string) error {
	return r.fail(errStagedPass)
}

func (r *scoreRecord) ResetL2Columns(store.SnapshotKey, []engine.Column) error {
	return r.fail(errStagedPass)
}

func (r *scoreRecord) SetFreshness(key store.SnapshotKey, docs iter.Seq[store.FreshnessScore]) error {
	return stageSeq(r, docs, func(tx store.ScoreTx, s iter.Seq[store.FreshnessScore]) error { return tx.SetFreshness(key, s) })
}

func (r *scoreRecord) SetValidity(key store.SnapshotKey, docs iter.Seq[store.ValidityScore]) error {
	return stageSeq(r, docs, func(tx store.ScoreTx, s iter.Seq[store.ValidityScore]) error { return tx.SetValidity(key, s) })
}

func (r *scoreRecord) SetAuthority(key store.SnapshotKey, docs iter.Seq[store.AuthorityScore]) error {
	return stageSeq(r, docs, func(tx store.ScoreTx, s iter.Seq[store.AuthorityScore]) error { return tx.SetAuthority(key, s) })
}

func (r *scoreRecord) SetRanks(key store.SnapshotKey, docs iter.Seq[store.DocRank]) error {
	return stageSeq(r, docs, func(tx store.ScoreTx, s iter.Seq[store.DocRank]) error { return tx.SetRanks(key, s) })
}

func (r *scoreRecord) SetDecay(key store.SnapshotKey, docs iter.Seq[store.DecayScore]) error {
	return stageSeq(r, docs, func(tx store.ScoreTx, s iter.Seq[store.DecayScore]) error { return tx.SetDecay(key, s) })
}

func (r *scoreRecord) SetCompletion(key store.SnapshotKey, docs iter.Seq[store.CompletionScore]) error {
	return stageSeq(r, docs, func(tx store.ScoreTx, s iter.Seq[store.CompletionScore]) error { return tx.SetCompletion(key, s) })
}

func (r *scoreRecord) SetLifecycleL2(key store.SnapshotKey, docs iter.Seq[store.LifecycleL2]) error {
	return stageSeq(r, docs, func(tx store.ScoreTx, s iter.Seq[store.LifecycleL2]) error { return tx.SetLifecycleL2(key, s) })
}

func (r *scoreRecord) SetAuthorityLabels(key store.SnapshotKey, docs iter.Seq[store.AuthorityLabel]) error {
	return stageSeq(r, docs, func(tx store.ScoreTx, s iter.Seq[store.AuthorityLabel]) error { return tx.SetAuthorityLabels(key, s) })
}

func (r *scoreRecord) ReplaceTopicClusters(key store.SnapshotKey, clusters []store.TopicCluster) error {
	cp := slices.Clone(clusters)
	for i := range cp {
		cp[i].Members = slices.Clone(cp[i].Members)
	}
	r.ops = append(r.ops, func(tx store.ScoreTx) error { return tx.ReplaceTopicClusters(key, cp) })
	return nil
}

func (r *scoreRecord) ReplaceComponents(key store.SnapshotKey, components []store.Component, islands []store.Island) error {
	comps, isl := slices.Clone(components), slices.Clone(islands)
	for i := range comps {
		comps[i].Nodes = slices.Clone(comps[i].Nodes)
	}
	r.ops = append(r.ops, func(tx store.ScoreTx) error { return tx.ReplaceComponents(key, comps, isl) })
	return nil
}

// findingMark is what the finding stage held before an engine ran; restoring it drops what a failed engine staged.
// The stage replaces its slices whole and never edits one in place, so keeping the slices is enough.
type findingMark struct {
	findings []store.FindingRecord
	matches  []store.SuppressionMatch
	aliases  []store.FingerprintAlias
	items    []store.AttentionItem
	has      struct{ findings, matches, aliases, items bool }
}

func (s *findingStage) mark() findingMark {
	s.mu.Lock()
	defer s.mu.Unlock()
	return findingMark{s.findings, s.matches, s.aliases, s.items, s.has}
}

func (s *findingStage) restore(m findingMark) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.findings, s.matches, s.aliases, s.items, s.has = m.findings, m.matches, m.aliases, m.items, m.has
}
