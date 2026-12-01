package pipeline

import (
	"context"

	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/store"
)

// Phase is the pass of a run that Deps.Progress reports. The values are protocol IndexPhase values (the daemon sends
// them as they are), so a client shows the same phase words the protocol defines.
type Phase string

// The phases a run reports, in the order a run takes them (a progressive run goes through them once per stage).
const (
	// PhaseIdentify is finding the repository's files and documents (git ingest, snapshots, documents pass). No count.
	PhaseIdentify Phase = "identify"
	// PhaseParse is reading and extracting files: Done and Total count the files of the tier being read.
	PhaseParse Phase = "parse"
	// PhaseDerive is links, derived rows, reattach and L2. No count (the derive runner reports none yet).
	PhaseDerive Phase = "derive"
)

// Progress is one report of Deps.Progress: the phase now running and the units done of its total. Total is 0 while it
// is unknown (a phase with no count, or a count that could not be taken); Done never exceeds a non-zero Total.
type Progress struct {
	Phase       Phase
	Done, Total int64
}

// report sends one progress report; a pipeline without Deps.Progress sends nothing. It is called from the run's own
// goroutine at phase boundaries and as batches commit, so the callback must be cheap and must do its own throttling.
func (p *Pipeline) report(ph Phase, done, total int64) {
	if p.d.Progress != nil {
		p.d.Progress(Progress{Phase: ph, Done: done, Total: total})
	}
}

// tierSteps is about how many count reports a tier makes between its batches.
const tierSteps = 100

// tierProgress counts the files one content tier reads, over every target snapshot, and reports them as batches
// commit. A file counts when the content pass has handed it to a batch, so Done is files actually processed.
type tierProgress struct {
	p           *Pipeline
	match       func(*store.SnapshotFile) bool
	total, base int64  // the tier's files in all targets; the files of the targets finished
	seen        int64  // the files of the current target the pass has taken
	stage       string // the activity stage the files count under
	places      int64  // the snapshots the tier reads
	noun        string // what they are, for the stage's subject
	step        int64  // report the count every step files, so a small run's bar moves between batches
}

// trackTier counts the files of the tier (match over targets) and reports parse at 0 of that total. A count that
// fails is reported as unknown (Total 0): progress never fails a run.
func (p *Pipeline) trackTier(ctx context.Context, st *passes, targets []store.Snapshot, match func(*store.SnapshotFile) bool, stage string) *tierProgress {
	t := &tierProgress{p: p, match: match, stage: stage, places: int64(len(targets)), noun: othersNoun(targets)}
	for i := range targets {
		for f, err := range st.overlays.EffectiveFiles(ctx, targets[i].Key) {
			if err != nil {
				t.total = 0
				p.report(PhaseParse, 0, 0)
				p.stage(Stage{ID: stage, Status: StageRunning, Places: t.places, Subject: t.noun})
				return t
			}
			if f.Status != store.FileTombstone && match(&f) {
				t.total++
			}
		}
	}
	t.step = max(t.total/tierSteps, 1)
	p.report(PhaseParse, 0, t.total)
	p.stage(Stage{ID: stage, Status: StageRunning, Total: t.total, Places: t.places, Subject: t.noun})
	return t
}

// scope is the content scope of one target: match counts the files the pass takes, and each batch commit reports the
// count before it runs onBatch (the publisher's, which may be nil).
func (t *tierProgress) scope(onBatch func(context.Context, int) error) content.Scope {
	t.seen = 0
	return content.Scope{
		Match: func(f *store.SnapshotFile) bool {
			ok := t.match(f)
			if ok {
				t.seen++
				// A small run reads a few files, so its one batch commits at the very end: count the files as they
				// are taken too (about tierSteps reports a tier), so the bar and the stage move while it runs.
				if t.seen%t.step == 0 && t.base+t.seen < t.total {
					t.p.report(PhaseParse, t.base+t.seen, t.total)
					t.p.stage(Stage{ID: t.stage, Status: StageRunning, Done: t.base + t.seen, Total: t.total})
				}
			}
			return ok
		},
		OnBatch: func(ctx context.Context, extracted int) error {
			t.p.report(PhaseParse, min(t.base+t.seen, t.total), t.total)
			t.p.stage(Stage{ID: t.stage, Status: StageRunning, Done: min(t.base+t.seen, t.total), Total: t.total})
			if onBatch == nil {
				return nil
			}
			return onBatch(ctx, extracted)
		},
	}
}

// targetDone closes one target: its files are all done.
func (t *tierProgress) targetDone() { t.base += t.seen; t.seen = 0 }

// finish reports the tier complete.
func (t *tierProgress) finish() {
	t.p.report(PhaseParse, t.total, t.total)
	t.p.stage(Stage{ID: t.stage, Status: StageRunning, Done: t.total, Total: t.total})
}
