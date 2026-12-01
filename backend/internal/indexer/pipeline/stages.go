package pipeline

import (
	"context"
	"fmt"
	"slices"
	"time"

	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/indexer/docs"
	"plumb.app/backend/internal/store"
)

// The progressive first scan (§16: first useful UI <= 3 s, cold documents <= 20 s, symbols lazy). A cold run of a
// Pipeline with Deps.Progressive publishes in stages instead of once at the end; each publish is an ordinary
// generation bump (§8.6 S7), and a stage publishes only complete rows of that stage:
//
//  1. the knowledge files' contents in batches, a publish per batch, then the documents pass: every document row
//     (the list and title search) with the contents behind it;
//  2. the other non-source files, links, L1, reattach, L2: the stage that makes the index whole except symbols;
//  3. the source files the documents link to (symbols), then
//  4. the rest of the source files in batches of Deps.SymbolBatch files, each run by IndexSymbols so the caller
//     can queue them behind other work. Each tier resolves links again (symbol mentions), derives L1 and L2 in
//     full and publishes, so a later stage adds rows and never contradicts an earlier one.
//
// A failure anywhere publishes nothing more (the stages already published stay: they are complete) and makes the
// next run a full one.

// Stage budgets (§16 table), only ever reported as PERF-WARN lines (PO rule 2026-11-25).
const (
	budgetFirstUseful = 3 * time.Second
	budgetColdDocs    = 20 * time.Second
)

// DefaultSymbolBatch is the number of source files one lazy symbol batch covers.
const DefaultSymbolBatch = 3000

// batchPublishRows and batchPublishEvery pace the publishes inside a stage: after about 500 rows or one second,
// whichever comes first (the card's live rule).
const (
	batchPublishRows  = 500
	batchPublishEvery = time.Second
)

// symbolPlan is the source tiers a progressive run still has to index.
type symbolPlan struct {
	batches []tier
	// next is the number of tiers whose files are indexed (a tier counts as soon as its contents are stored).
	next int
	// unplanned is the plan of a run that has not split its source files into tiers yet (stage 2): none is indexed.
	unplanned bool
}

// tier is one set of source files by path.
type tier struct {
	name  string
	paths map[string]bool // nil with rest set: every source file not in done
	rest  bool
	// history is the backfill a cold run leaves first (backfill): the history walk and what needs it, no symbols.
	history bool
}

func (p *symbolPlan) pending() bool { return p != nil && p.next < len(p.batches) }

// historyPending says the next tier is the history backfill: the documents are the tip tree's (provisional ids) and
// only the default snapshot is indexed, so every run until it lands is a full one.
func (p *symbolPlan) historyPending() bool { return p.pending() && p.batches[p.next].history }

// awaited says that source symbols are not all indexed yet: a symbol mention that matches none is not known to be
// broken (links.Deps.SymbolsPending), and the source files no tier has indexed are not read by derive (srcGate).
func (p *symbolPlan) awaited() bool { return p != nil && (p.unplanned || p.pending()) }

// indexedMatch selects what an ordinary (incremental) job may extract while source tiers are pending: everything but
// the source files no tier has indexed yet, which the tiers themselves take later (so a user's change never runs the
// remaining symbol extraction in one go). Nil (no scope) when no tier is pending.
func (p *symbolPlan) indexedMatch() func(*store.SnapshotFile) bool {
	if p != nil && p.unplanned {
		return func(f *store.SnapshotFile) bool { return classOf(f.Kind) != classSource }
	}
	if !p.pending() {
		return nil
	}
	done := map[string]bool{}
	for _, b := range p.batches[:p.next] {
		for path := range b.paths {
			done[path] = true
		}
	}
	return func(f *store.SnapshotFile) bool {
		return classOf(f.Kind) != classSource || done[f.Path.String()]
	}
}

// kindClass says which tier a file kind belongs to.
type kindClass int

const (
	classKnowledge kindClass = iota
	classOther
	classSource
)

func classOf(k store.FileKind) kindClass {
	switch k {
	case store.FileKnowledge:
		return classKnowledge
	case store.FileSource, store.FileTest:
		return classSource
	case store.FileConfig, store.FileManifest, store.FileAsset, store.FileOther:
		return classOther
	}
	return classOther
}

// publisher publishes the generation as the batches of a stage commit.
type publisher struct {
	p       *Pipeline
	st      *passes
	last    time.Time
	pending int // rows committed since the last publish
}

// due says whether a stage that has committed total rows, pending of them since its last publish, publishes now:
// after batchPublishRows rows or batchPublishEvery, whichever comes first. A stage that rewrites its whole set with
// each publish (the provisional documents: the store replaces a set as a whole) passes growing: the row threshold then
// doubles with the set, and the time threshold stops once the set is big, so the rows written stay linear.
func (b *publisher) due(total, pending int, growing bool) bool {
	if pending <= 0 {
		return false
	}
	if growing && total > batchPublishRows*10 {
		return pending >= total/2
	}
	return pending >= batchPublishRows || time.Since(b.last) >= batchPublishEvery
}

func (p *Pipeline) newPublisher(st *passes) *publisher {
	return &publisher{p: p, st: st, last: time.Now()}
}

// onBatch returns a content.Scope.OnBatch for one Ingest: it publishes once batchPublishRows rows were committed
// since the last publish or batchPublishEvery has passed, whichever comes first.
func (b *publisher) onBatch() func(context.Context, int) error {
	prev := 0
	return func(ctx context.Context, total int) error {
		b.pending += total - prev
		prev = total
		if !b.due(total, b.pending, false) {
			return nil
		}
		return b.flush(ctx)
	}
}

// flush publishes what was committed since the last publish; nothing committed, nothing published.
func (b *publisher) flush(ctx context.Context) error {
	if b.pending == 0 {
		return nil
	}
	if err := b.p.publish(ctx, b.st); err != nil {
		return err
	}
	b.last, b.pending = time.Now(), 0
	return nil
}

// stagePerf reports a finished stage; over its budget it adds a PERF-WARN line (never a failure).
func (p *Pipeline) stagePerf(ctx context.Context, stage string, start time.Time, budget time.Duration) {
	d := time.Since(start)
	p.log.InfoContext(ctx, "pipeline: stage published", "stage", stage, "ms", d.Milliseconds(), "ingest_ms", p.ingestTook.Milliseconds())
	if budget > 0 && d > budget {
		p.log.InfoContext(ctx, fmt.Sprintf("PERF-WARN pipeline.%s: %d ms (budget %d ms)", stage, d.Milliseconds(), budget.Milliseconds()),
			"stage", stage)
	}
}

// ingestTier runs the content pass of every target over the files match selects, publishing as batches commit.
func (p *Pipeline) ingestTier(ctx context.Context, st *passes, targets []store.Snapshot, match func(*store.SnapshotFile) bool, pub *publisher, stage string) error {
	tp := p.trackTier(ctx, st, targets, match, stage)
	for i := range targets {
		var onBatch func(context.Context, int) error
		if pub != nil {
			onBatch = pub.onBatch()
		}
		res, err := st.content.IngestScope(ctx, targets[i].Key, tp.scope(onBatch))
		if err != nil {
			return fmt.Errorf("pipeline: content of %s: %w", targets[i].Key.ViewID(), err)
		}
		tp.targetDone()
		p.count(func(c *Counters) { c.ContentPasses++; c.Extracted += int64(res.Extracted) })
	}
	tp.finish()
	return nil
}

// stagedRun is the progressive cold run after the git ingest (§16). The caller holds p.mu.
//
// On a cold index (no history read yet) the run stops after the tip stage (ix-04, decisions/fp-40c-tip-tree-documents.md):
// the git ingest writes only the default tip's commit and snapshot, the documents come from the tip tree
// (docs.Pass.RunTip), and links, L1 and L2 of the default snapshot are published from them. The history walk and
// everything that needs it (the other snapshots, the documents' real origins, lineage and timeline) is left as the
// first tier of the plan, so the daemon runs it as a background job of its own, like the symbol tiers (backfill).
func (p *Pipeline) stagedRun(ctx context.Context, st *passes, j *Job, pl plan) error {
	start := time.Now() // the stage times count from the start of the run, the git ingest included
	p.deriveStages = true
	p.report(PhaseIdentify, 0, 0)
	p.sym = &symbolPlan{unplanned: true}

	// The scale rule: on a cold index gitingest writes the default tip's commit and snapshot first, without the
	// history, so nothing before the backfill waits for the history walk (millions of commits on some repositories).
	tipFirst := false
	if pl.ingest {
		ok, err := st.ingest.IngestTip(ctx)
		if err != nil {
			return fmt.Errorf("pipeline: git ingest: %w", err)
		}
		tipFirst = ok
		p.ingestTook = time.Since(start)
	}
	if pl.ingest && !tipFirst {
		p.stage(Stage{ID: StageHistory, Status: StageWaiting})
	}
	p.stage(Stage{ID: StageFiles, Status: StageWaiting})
	p.stage(Stage{ID: StageDocuments, Status: StageWaiting})
	p.stage(Stage{ID: StageChecking, Status: StageWaiting})
	if tipFirst {
		p.stage(Stage{ID: StageHistory, Status: StageWaiting}) // after the findings: it is the backfill
	}

	// Stage 1a: provisional documents, a row per committed knowledge file with the title of its first 4 KB, published
	// as batches are read; no history is read. The git ingest has written the default snapshot's files already, so
	// this runs before the snapshots sync (which visits every worktree: hundreds, on some repositories). The real
	// documents replace the provisional ones in place below.
	first, err := listSnapshots(ctx, st.index)
	if err != nil {
		return err
	}
	ran, err := p.provisionalStage(ctx, st, defaultOf(first))
	if err != nil {
		return err
	}
	if ran {
		p.stagePerf(ctx, "first_useful", start, budgetFirstUseful)
	}

	if tipFirst {
		if err := p.tipStage(ctx, st, first, start, ran); err != nil {
			return err
		}
		p.sym = &symbolPlan{unplanned: true, batches: []tier{{name: "history", history: true}}}
		return nil
	}

	// An index that has read history before walks only what is new, inline.
	if pl.ingest {
		if err := p.ingestHistory(ctx, st, start); err != nil {
			return err
		}
	}
	return p.afterHistory(ctx, st, j, pl, start, ran)
}

// tipStage publishes the default snapshot's documents, links and findings from the tip tree (see stagedRun): its
// knowledge contents, the tip-tree documents in place of the provisional ones, the other non-source files, links,
// L1 and L2. No history is read; the documents' d_ ids are provisional until the backfill (docs.Pass.RunTip).
func (p *Pipeline) tipStage(ctx context.Context, st *passes, snaps []store.Snapshot, start time.Time, ran bool) error {
	def := defaultOf(snaps)
	if def == nil {
		return nil
	}
	targets := []store.Snapshot{*def}
	p.planTargets(ctx, snaps, targets, def.Key)
	pub := p.newPublisher(st)
	if err := p.ingestTier(ctx, st, targets, func(f *store.SnapshotFile) bool { return classOf(f.Kind) == classKnowledge }, pub, StageFiles); err != nil {
		return err
	}
	if err := pub.flush(ctx); err != nil {
		return err
	}
	p.report(PhaseIdentify, 0, 0)
	p.stage(Stage{ID: StageDocuments, Status: StageRunning})
	if err := st.docsPass.RunTip(ctx, func(ctx context.Context, rows int) error {
		p.stage(Stage{ID: StageDocuments, Status: StageRunning, Done: int64(rows)})
		return p.publish(ctx, st)
	}); err != nil {
		return fmt.Errorf("pipeline: documents from the tip: %w", err)
	}
	p.count(func(c *Counters) { c.DocsRuns++ })
	if err := p.publish(ctx, st); err != nil {
		return err
	}
	p.stage(Stage{ID: StageDocuments, Status: StageDone, Count: countDocuments(ctx, st, def.Key)})
	if ran {
		p.stagePerf(ctx, "documents", start, 0)
	} else {
		p.stagePerf(ctx, "first_useful", start, budgetFirstUseful)
	}
	if err := p.ingestTier(ctx, st, targets, func(f *store.SnapshotFile) bool { return classOf(f.Kind) == classOther }, pub, StageFiles); err != nil {
		return err
	}
	p.stage(Stage{ID: StageFiles, Status: StageDone})
	// The contents are not swept here: the backfill's documents pass asks for historical blobs the sweep would drop.
	if err := p.completeStage(ctx, st, targets, def, def.Key, false); err != nil {
		return err
	}
	p.stagePerf(ctx, "cold_documents", start, budgetColdDocs)
	return nil
}

// ingestHistory is the history walk, newest first, published as its units of commits commit (about every 500
// commits or second), so the timeline fills while it runs.
func (p *Pipeline) ingestHistory(ctx context.Context, st *passes, start time.Time) error {
	t0 := time.Now()
	pub := p.newPublisher(st)
	published := pub.onBatch()
	var commits int64
	p.stage(Stage{ID: StageHistory, Status: StageRunning})
	counted := func(ctx context.Context, total int) error {
		commits = int64(total)
		p.stage(Stage{ID: StageHistory, Status: StageRunning, Done: commits})
		return published(ctx, total)
	}
	if err := st.ingest.IngestBatched(ctx, counted); err != nil {
		return fmt.Errorf("pipeline: git ingest: %w", err)
	}
	p.stage(Stage{ID: StageHistory, Status: StageDone, Count: commits})
	p.ingestTook += time.Since(t0)
	p.count(func(c *Counters) { c.Ingests++ })
	if err := pub.flush(ctx); err != nil {
		return err
	}
	p.log.InfoContext(ctx, "pipeline: history ingested", "ms", time.Since(t0).Milliseconds(), "since_start_ms", time.Since(start).Milliseconds())
	// The knowledge outline covers all history whatever the window (fp-40e); unchanged when nothing is new.
	return p.outlineStage(ctx, st)
}

// backfill is the history tier a cold progressive run leaves (P3, one background job; IndexSymbols runs it): the
// history walk, then everything that needs it, as a full staged run does: the snapshots sync, the documents of the
// whole history (they replace the tip-tree documents in place: same path, same place in the list; a tip-time d_ id
// the ledger holds is re-attached to the real one), the other snapshots' files, links, L1 and L2, and the plan of the
// symbol tiers. A cancelled or failed backfill makes the next run a full one, which starts it again.
func (p *Pipeline) backfill(ctx context.Context, st *passes) error {
	start := time.Now()
	p.deriveStages = false // the history stage is the one the user sees: the files and checks below are part of it
	p.historyDeepened = true
	defer func() { p.historyDeepened = false }()
	if err := p.ingestHistory(ctx, st, start); err != nil {
		return err
	}
	return p.afterHistory(ctx, st, &Job{}, plan0, start, true)
}

// afterHistory is the part of a staged run that needs the history: the snapshots sync, the knowledge contents of
// every target, the documents pass, the other files, links, L1, L2, and the symbol plan.
func (p *Pipeline) afterHistory(ctx context.Context, st *passes, j *Job, pl plan, start time.Time, ran bool) error {
	if err := p.sync(ctx, st, j, pl); err != nil {
		return err
	}
	snaps, err := listSnapshots(ctx, st.index)
	if err != nil {
		return err
	}
	def := defaultOf(snaps)
	targets := p.targets(snaps, def, j, pl)
	var defKey store.SnapshotKey
	if def != nil {
		defKey = def.Key
	}
	p.planTargets(ctx, snaps, targets, defKey)

	// Stage 1b: the knowledge files' contents, published as batches commit, then the documents they identify. The
	// documents pass reads the contents' lineage signals, so it runs after them (running it first wrote document rows
	// that differ from a cold run's: decisions/mp-23-progressive-first-scan.md). It replaces the provisional rows in
	// place and publishes as its batches of rows commit.
	pub := p.newPublisher(st)
	if err := p.ingestTier(ctx, st, targets, func(f *store.SnapshotFile) bool { return classOf(f.Kind) == classKnowledge }, pub, StageFiles); err != nil {
		return err
	}
	if err := pub.flush(ctx); err != nil {
		return err
	}
	p.report(PhaseIdentify, 0, 0)
	p.stage(Stage{ID: StageDocuments, Status: StageRunning})
	if err := st.docsPass.RunBatched(ctx, func(ctx context.Context, rows int) error {
		p.stage(Stage{ID: StageDocuments, Status: StageRunning, Done: int64(rows)})
		return p.publish(ctx, st)
	}); err != nil {
		return fmt.Errorf("pipeline: documents: %w", err)
	}
	p.count(func(c *Counters) { c.DocsRuns++ })
	if err := p.publish(ctx, st); err != nil {
		return err
	}
	p.stage(Stage{ID: StageDocuments, Status: StageDone, Count: countDocuments(ctx, st, defKey)})
	if ran {
		p.stagePerf(ctx, "documents", start, 0)
	} else {
		p.stagePerf(ctx, "first_useful", start, budgetFirstUseful) // an index that already had documents shows them at once
	}

	// Stage 2: everything but source; links, derive and L2.
	if err := p.ingestTier(ctx, st, targets, func(f *store.SnapshotFile) bool { return classOf(f.Kind) == classOther }, pub, StageFiles); err != nil {
		return err
	}
	p.stage(Stage{ID: StageFiles, Status: StageDone})
	if err := p.completeStage(ctx, st, targets, def, defKey, true); err != nil {
		return err
	}
	p.sym.unplanned = false // planSymbols below replaces the plan
	p.needFull = false
	p.stagePerf(ctx, "cold_documents", start, budgetColdDocs)

	// Stage 3 and 4: source symbols, the referenced files now and the rest lazily.
	if err := p.planSymbols(ctx, st, defKey, def != nil); err != nil {
		return err
	}
	if p.sym.pending() {
		p.stage(Stage{ID: StageSymbols, Status: StageWaiting})
		return p.runNextTier(ctx, st)
	}
	return nil
}

// completeStage resolves links, derives L1 and L2 over targets and publishes: the end of every tier. dropContents
// also drops the contents nothing references (once, with the first complete stage).
func (p *Pipeline) completeStage(ctx context.Context, st *passes, targets []store.Snapshot, def *store.Snapshot, defKey store.SnapshotKey, dropContents bool) error {
	p.report(PhaseDerive, 0, 0)
	if def != nil {
		if _, err := st.content.MarkGenerated(ctx, def.Key); err != nil {
			return fmt.Errorf("pipeline: generated detection: %w", err)
		}
	}
	if err := p.links(ctx, st, targets, def); err != nil {
		return err
	}
	if dropContents {
		if err := p.dropUnreferenced(ctx, st); err != nil {
			return err
		}
	}
	return p.deriveAndPublish(ctx, st, targets, defKey, true, nil, true)
}

// planSymbols splits the default snapshot's source files into the tiers: the files documents link to first, then
// the rest in batches, then a last tier of whatever other snapshots hold that the default does not.
func (p *Pipeline) planSymbols(ctx context.Context, st *passes, defKey store.SnapshotKey, haveDefault bool) error {
	plan := &symbolPlan{}
	p.sym = plan
	if !haveDefault {
		plan.batches = append(plan.batches, tier{name: "rest", rest: true})
		return nil
	}
	referenced := map[string]bool{}
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := st.links.Resolutions(ctx, defKey, page)
		if err != nil {
			return fmt.Errorf("pipeline: link resolutions: %w", err)
		}
		for i := range rows {
			if !rows[i].TargetFile.IsZero() {
				referenced[rows[i].TargetFile.String()] = true
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	var first []string
	var restPaths []string
	for f, err := range st.overlays.EffectiveFiles(ctx, defKey) {
		if err != nil {
			return fmt.Errorf("pipeline: files of %s: %w", defKey.ViewID(), err)
		}
		if f.Status == store.FileTombstone || classOf(f.Kind) != classSource {
			continue
		}
		if referenced[f.Path.String()] {
			first = append(first, f.Path.String())
		} else {
			restPaths = append(restPaths, f.Path.String())
		}
	}
	if len(first) > 0 {
		plan.batches = append(plan.batches, tier{name: "referenced", paths: setOf(first)})
	}
	slices.Sort(restPaths)
	size := p.d.SymbolBatch
	if size <= 0 {
		size = DefaultSymbolBatch
	}
	for chunk := range slices.Chunk(restPaths, size) {
		plan.batches = append(plan.batches, tier{name: "source", paths: setOf(chunk)})
	}
	// Files other snapshots hold that the default does not (and none of the tiers above name).
	plan.batches = append(plan.batches, tier{name: "rest", rest: true})
	return nil
}

func setOf(paths []string) map[string]bool {
	m := make(map[string]bool, len(paths))
	for _, s := range paths {
		m[s] = true
	}
	return m
}

// runNextTier indexes the next source tier of the plan and publishes it. The caller holds p.mu.
func (p *Pipeline) runNextTier(ctx context.Context, st *passes) error {
	plan := p.sym
	t := plan.batches[plan.next]
	if t.history {
		return p.backfill(ctx, st) // it replaces the plan with the symbol tiers
	}
	start := time.Now()
	done := map[string]bool{}
	if t.rest {
		for _, b := range plan.batches[:plan.next] {
			for path := range b.paths {
				done[path] = true
			}
		}
	}
	match := func(f *store.SnapshotFile) bool {
		if classOf(f.Kind) != classSource {
			return false
		}
		if t.rest {
			return !done[f.Path.String()]
		}
		return t.paths[f.Path.String()]
	}
	snaps, err := listSnapshots(ctx, st.index)
	if err != nil {
		return err
	}
	def := defaultOf(snaps)
	targets := p.targets(snaps, def, &Job{}, plan0)
	var defKey store.SnapshotKey
	if def != nil {
		defKey = def.Key
	}
	p.deriveStages = false // the tiers' derive is part of reading source code, not a new check of the repository
	if err := p.ingestTier(ctx, st, targets, match, p.newPublisher(st), StageSymbols); err != nil {
		return err
	}
	plan.next++ // its source files are indexed: derive may read them, and links stop waiting for them
	if err := p.completeStage(ctx, st, targets, def, defKey, false); err != nil {
		return err
	}
	p.stagePerf(ctx, "symbols_"+t.name, start, 0)
	if !plan.pending() {
		p.stage(Stage{ID: StageSymbols, Status: StageDone})
	}
	return nil
}

// plan0 is the plan of a run over every snapshot.
var plan0 = plan{}

// SymbolsPending reports whether a progressive cold run left source tiers to index (IndexSymbols).
func (p *Pipeline) SymbolsPending() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sym.pending()
}

// IndexSymbols indexes the next source tier a progressive cold run left (§16: symbols lazy) and publishes it; more
// says whether tiers remain. With nothing pending it does nothing. A failure drops the plan and makes the next run a
// full one.
func (p *Pipeline) IndexSymbols(ctx context.Context) (more bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.sym.pending() {
		return false, nil
	}
	st, err := p.passes(ctx)
	if err == nil {
		err = p.runNextTier(ctx, st)
	}
	p.count(func(c *Counters) {
		if err != nil {
			c.Failed++
		} else {
			c.SymbolTiers++
		}
	})
	if err != nil {
		p.needFull, p.sym = true, nil
		return false, err
	}
	return p.sym.pending(), nil
}

// provisionalStage is stage 1a (see stagedRun): when the index holds no document yet, a provisional document for every
// committed knowledge file of the default snapshot, published as the file previews are read (about every 500 rows or
// 1 s, then as the set doubles). It reads no history and no file past its first 4 KB.
func (p *Pipeline) provisionalStage(ctx context.Context, st *passes, def *store.Snapshot) (ran bool, err error) {
	if def == nil {
		return false, nil
	}
	key, ok, err := st.docsPass.ProvisionalKey(ctx)
	if err != nil || !ok || key != def.Key {
		return false, err
	}
	pub := p.newPublisher(st)
	var unwritten []docs.ProvisionalFile
	written := 0
	write := func() error {
		if len(unwritten) == 0 {
			return nil
		}
		if err := st.docsPass.WriteProvisional(ctx, key, unwritten); err != nil {
			return err
		}
		written += len(unwritten)
		pub.pending += len(unwritten)
		unwritten = nil
		return pub.flush(ctx)
	}
	_, err = st.content.Preview(ctx, key, func(ctx context.Context, batch []content.Preview) error {
		for i := range batch {
			unwritten = append(unwritten, docs.ProvisionalFile{Path: batch[i].Path, Content: batch[i].Content})
		}
		if !pub.due(written+len(unwritten), len(unwritten), true) {
			return nil
		}
		return write()
	})
	if err != nil {
		return false, fmt.Errorf("pipeline: provisional documents: %w", err)
	}
	return true, write()
}
