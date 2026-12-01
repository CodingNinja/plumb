package pipeline_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/m4env"
)

// A progressive cold run reports the phases it goes through, and the file counts of the parse phase are honest:
// Done never passes Total, Done only climbs inside one tier (a run of consecutive parse reports with one Total), and a
// tier ends complete.
func TestProgressiveColdReportsFileCounts(t *testing.T) {
	t.Parallel()
	clk := clock.Fixed(storetest.Epoch)
	e := telltale(t, m3env.Options{Clock: clk})
	asOf := &atomic.Int64{}
	asOf.Store(pipeline.DayBoundaryAsOf(clk, time.UTC)())
	var (
		mu  sync.Mutex
		got []pipeline.Progress
	)
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clk,
		AsOf: asOf.Load, Progressive: true, SymbolBatch: 70, FailFast: true,
		Progress: func(pr pipeline.Progress) {
			mu.Lock()
			got = append(got, pr)
			mu.Unlock()
		},
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, p.Cold(t.Context()), "Cold")
	for more := p.SymbolsPending(); more; {
		more, err = p.IndexSymbols(t.Context())
		storetest.NoErr(t, err, "IndexSymbols")
	}
	mu.Lock()
	defer mu.Unlock()
	seen := map[pipeline.Phase]bool{}
	var tiers, filesCounted int64
	for i, pr := range got {
		seen[pr.Phase] = true
		if pr.Total > 0 && pr.Done > pr.Total {
			t.Fatalf("report %d = %+v: done passes total", i, pr)
		}
		if pr.Phase == pipeline.PhaseIdentify && (pr.Done != 0 || pr.Total != 0) {
			t.Fatalf("report %d = %+v: a cold run's identify phase carries no counts", i, pr)
		}
		if i > 0 && pr.Phase == pipeline.PhaseParse && got[i-1].Phase == pipeline.PhaseParse && got[i-1].Total == pr.Total && pr.Done < got[i-1].Done {
			t.Fatalf("report %d = %+v after %+v: done went back inside a tier", i, pr, got[i-1])
		}
		// A tier's last parse report is complete.
		if pr.Phase == pipeline.PhaseParse && (i+1 == len(got) || got[i+1].Phase != pipeline.PhaseParse) {
			if pr.Done != pr.Total {
				t.Fatalf("report %d = %+v: a tier ended before it was complete", i, pr)
			}
			tiers++
			filesCounted += pr.Total
		}
	}
	for _, ph := range []pipeline.Phase{pipeline.PhaseIdentify, pipeline.PhaseParse, pipeline.PhaseDerive} {
		if !seen[ph] {
			t.Errorf("phase %q never reported; got %d reports", ph, len(got))
		}
	}
	if tiers < 3 || filesCounted == 0 {
		t.Errorf("%d parse tiers over %d files, want the knowledge, other and source tiers counted", tiers, filesCounted)
	}
}

// A small run (one edited file on an indexed repository) counts every stage and the bar's phases, not just the text
// lines: files, documents and checks each report done of total, the last report of each is complete, and the parse
// count moves between its first and last report.
func TestSmallRunReportsDoneOfTotalOnEveryStage(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	var (
		mu     sync.Mutex
		stages []pipeline.Stage
		prog   []pipeline.Progress
	)
	asOf := m4env.DefaultAsOf
	e := telltale(t, m3env.Options{Clock: clock.Fixed(asOf)})
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clock.Fixed(asOf),
		AsOf: func() int64 { return asOf.UnixMilli() }, Catalogue: fakes.Catalogue(), CheckEvidence: true, FailFast: true,
		Stage:    func(s pipeline.Stage) { mu.Lock(); stages = append(stages, s); mu.Unlock() },
		Progress: func(pr pipeline.Progress) { mu.Lock(); prog = append(prog, pr); mu.Unlock() },
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, p.Cold(t.Context()), "Cold")
	mu.Lock()
	stages, prog = nil, nil // only the small run counts
	mu.Unlock()
	write(t, e.Root, "README.md", "# Telltale\n\nEdited by the progress test.\n")
	job := change.Job{Kind: change.Fast, Worktree: e.Root, Lane: change.P1, Paths: []core.RepoPath{repoPath(t, "README.md")}}
	storetest.NoErr(t, p.Apply(t.Context(), job), "Apply fast")

	mu.Lock()
	defer mu.Unlock()
	for _, id := range []string{pipeline.StageFiles, pipeline.StageDocuments, pipeline.StageChecking} {
		var last *pipeline.Stage
		for i := range stages {
			if s := &stages[i]; s.ID == id && s.Total > 0 {
				if s.Done > s.Total {
					t.Fatalf("stage %s report %+v: done passes total", id, *s)
				}
				last = s
			}
		}
		if last == nil {
			t.Errorf("stage %s never reported a total in a small run; reports: %+v", id, stages)
		} else if last.Done != last.Total {
			t.Errorf("stage %s ended at %d of %d, want complete", id, last.Done, last.Total)
		}
	}
	dones := map[int64]bool{}
	var lastDerive pipeline.Progress
	for _, pr := range prog {
		if pr.Total > 0 && pr.Done > pr.Total {
			t.Fatalf("progress %+v: done passes total", pr)
		}
		if pr.Phase == pipeline.PhaseParse && pr.Total > 0 {
			dones[pr.Done] = true
		}
		if pr.Phase == pipeline.PhaseDerive && pr.Total > 0 {
			lastDerive = pr
		}
	}
	if len(dones) < 3 {
		t.Errorf("the parse count took %d distinct values in a small run, want it to move (0, some, all): %+v", len(dones), prog)
	}
	if lastDerive.Total == 0 || lastDerive.Done != lastDerive.Total {
		t.Errorf("the derive phase ended %+v, want snapshots done of total", lastDerive)
	}
}
