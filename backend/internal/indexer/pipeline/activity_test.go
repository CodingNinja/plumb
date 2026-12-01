package pipeline_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m3env"
)

// A progressive cold run reports its stages in the order a user follows them (the history last, as the backfill): each stage waits, runs, then is done,
// the counts are honest (commits, documents, files), the default snapshot's findings are announced, and the lazy
// source tiers report under their own stage. The words are the daemon's; the pipeline reports ids and numbers.
func TestProgressiveColdReportsStagesAndNotes(t *testing.T) {
	t.Parallel()
	clk := clock.Fixed(storetest.Epoch)
	e := telltale(t, m3env.Options{Clock: clk})
	asOf := &atomic.Int64{}
	asOf.Store(pipeline.DayBoundaryAsOf(clk, time.UTC)())
	var (
		mu     sync.Mutex
		stages []pipeline.Stage
		notes  []pipeline.Note
	)
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clk,
		AsOf: asOf.Load, Progressive: true, SymbolBatch: 70, FailFast: true,
		Stage: func(s pipeline.Stage) { mu.Lock(); stages = append(stages, s); mu.Unlock() },
		Note:  func(n pipeline.Note) { mu.Lock(); notes = append(notes, n); mu.Unlock() },
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, p.Cold(t.Context()), "Cold")
	for more := p.SymbolsPending(); more; {
		more, err = p.IndexSymbols(t.Context())
		storetest.NoErr(t, err, "IndexSymbols")
	}
	mu.Lock()
	defer mu.Unlock()

	last := map[string]pipeline.Stage{}
	var order []string
	for _, s := range stages {
		if _, ok := last[s.ID]; !ok {
			order = append(order, s.ID)
		}
		last[s.ID] = s
	}
	// The history walk is the backfill after the first findings (ix-04, decisions/fp-40c-tip-tree-documents.md).
	want := []string{pipeline.StageFiles, pipeline.StageDocuments, pipeline.StageChecking, pipeline.StageHistory}
	for i, id := range want {
		if i >= len(order) || order[i] != id {
			t.Fatalf("stages first reported in order %v, want %v first", order, want)
		}
	}
	for _, id := range want {
		if s := last[id]; s.Status != pipeline.StageDone {
			t.Errorf("stage %s ended %+v, want done", id, s)
		}
	}
	if last[pipeline.StageHistory].Count == 0 || last[pipeline.StageDocuments].Count == 0 {
		t.Errorf("history %+v and documents %+v must report what they read", last[pipeline.StageHistory], last[pipeline.StageDocuments])
	}
	if s, ok := last[pipeline.StageSymbols]; !ok || s.Status != pipeline.StageDone {
		t.Errorf("the source tiers ended %+v (reported %v), want a done symbols stage", s, ok)
	}
	for _, s := range stages {
		if s.Total > 0 && s.Done > s.Total {
			t.Fatalf("stage %+v: done passes total", s)
		}
	}
	checks := false
	for _, s := range stages {
		checks = checks || (s.ID == pipeline.StageChecking && s.Status == pipeline.StageRunning && s.Total > 0 && s.Done > 0 && s.Done <= s.Total)
	}
	if !checks {
		t.Error("the checking stage never reported checks done of checks")
	}
	published := false
	for _, n := range notes {
		published = published || (n.Kind == pipeline.NotePublished && n.Subject != "")
	}
	if !published {
		t.Errorf("notes %+v: want the default snapshot's findings announced by name", notes)
	}
}
