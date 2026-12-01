package pipeline_test

import (
	"context"
	"slices"
	"sync"
	"testing"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/m4env"
)

// b2-46: while a snapshot's checks run it is "settling" (what people see is the previous result), the swap clears
// that just before the findings change, and one report per swapped snapshot says what the checks changed.
func TestSettlingIsSetDuringChecksAndSettledReportsTheSwap(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	var (
		p       *pipeline.Pipeline
		mu      sync.Mutex
		during  [][]string
		settled []pipeline.Settled
		atSwap  [][]string
	)
	probe := &m4env.FakeEngine{
		EngineSpec: engine.Spec{
			Name: "probe", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
			Reads: []engine.Column{"snapshot_documents.path"}, Writes: []engine.Column{"doc_scores.authority"},
		},
		RunFunc: func(context.Context, *derive.Env) error {
			mu.Lock()
			defer mu.Unlock()
			during = append(during, p.Settling())
			return nil
		},
	}
	e := telltale(t, m3env.Options{Clock: clock.Fixed(m4env.DefaultAsOf)})
	var err error
	p, err = pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clock.Fixed(m4env.DefaultAsOf),
		AsOf: func() int64 { return m4env.DefaultAsOf.UnixMilli() }, Catalogue: append(fakes.Catalogue(), probe), CheckEvidence: true, FailFast: true,
		Settled: func(s pipeline.Settled) {
			mu.Lock()
			defer mu.Unlock()
			settled = append(settled, s)
			atSwap = append(atSwap, p.Settling())
		},
	})
	storetest.NoErr(t, err, "pipeline.New")
	if got := p.Settling(); len(got) != 0 {
		t.Fatalf("settling before any run: %v", got)
	}
	storetest.NoErr(t, p.Cold(t.Context()), "Cold")

	mu.Lock()
	defer mu.Unlock()
	if len(during) == 0 {
		t.Fatal("no L2 engine ran")
	}
	for i, got := range during {
		if len(got) != 1 {
			t.Errorf("run %d: Settling() = %v during the checks, want exactly the snapshot being checked", i, got)
		}
	}
	if got := p.Settling(); len(got) != 0 {
		t.Errorf("settling after the run: %v", got)
	}
	if len(settled) == 0 {
		t.Fatal("no Settled report after a cold run that wrote findings")
	}
	seen := map[string]bool{}
	for i, s := range settled {
		view := s.Snapshot.ViewID()
		if seen[view] {
			t.Errorf("two reports for %s in one run", view)
		}
		seen[view] = true
		if s.Added < 0 || s.Removed < 0 || s.Changed < 0 {
			t.Errorf("report %+v", s)
		}
		if slices.Contains(atSwap[i], view) {
			t.Errorf("%s still settling when its report arrived: %v", view, atSwap[i])
		}
	}
	// The first-ever swap has nothing to compare with: whatever it wrote counts as added.
	total := 0
	for _, s := range settled {
		total += s.Added
		if s.Removed != 0 || s.Changed != 0 {
			t.Errorf("first swap of %s reports removed %d changed %d", s.Snapshot.ViewID(), s.Removed, s.Changed)
		}
	}
	if total == 0 {
		t.Error("the fake findings engine writes findings, so the first swap should add some")
	}
}
