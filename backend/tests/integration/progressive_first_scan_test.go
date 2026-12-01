package integration

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

// stageProbe is a slog handler that watches the pipeline announce a stage ("pipeline: stage published"): at that
// moment it reads what a client could read from the index, so the test sees each stage as the app would.
type stageProbe struct {
	mu     sync.Mutex
	stages []stageSeen
	read   func(ctx context.Context) stageSeen
}

type stageSeen struct {
	name       string
	ms         int64
	generation int64
	documents  int
	// commits and refs are the index's counts: the history walk writes the refs last.
	commits, refs int64
}

func (h *stageProbe) Enabled(context.Context, slog.Level) bool { return true }
func (h *stageProbe) WithAttrs([]slog.Attr) slog.Handler       { return h }
func (h *stageProbe) WithGroup(string) slog.Handler            { return h }
func (h *stageProbe) Handle(ctx context.Context, r slog.Record) error { //nolint:gocritic // hugeParam: slog.Handler's signature
	if r.Message != "pipeline: stage published" {
		return nil
	}
	s := h.read(ctx)
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "stage":
			s.name = a.Value.String()
		case "ms":
			s.ms = a.Value.Int64()
		}
		return true
	})
	h.mu.Lock()
	h.stages = append(h.stages, s)
	h.mu.Unlock()
	return nil
}

// TestProgressiveFirstScan runs the telltale fixture through a progressive cold run with the built-in adapters and
// the registered engines: the documents are readable at the first published stage, every later stage only adds,
// the symbol tiers arrive one publish each, and after the last tier the index is the one a single-publish cold run
// builds. Stage times are reported as PERF-WARN lines against the section 16 budgets, never asserted.
func TestProgressiveFirstScan(t *testing.T) {
	t.Parallel()
	sb := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	root := filepath.Join(sb, "telltale")
	clk := clock.Fixed(storetest.Epoch)
	e := m3env.Open(t, root, m3env.Options{Clock: clk, ParseTimeout: parseTimeout})

	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	docs, err := recindex.NewDocuments(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewDocuments")
	probe := &stageProbe{}
	ix := e.Index(t)
	probe.read = func(ctx context.Context) stageSeen {
		var s stageSeen
		rec, err := ix.Repository(ctx)
		if err != nil {
			return s
		}
		s.generation = rec.Generation
		if c, err := ix.Counts(ctx); err == nil {
			s.commits, s.refs = c.Commits, c.Refs
		}
		snaps, _, err := ix.Snapshots(ctx, store.Page{Limit: store.MaxLimit})
		if err != nil {
			return s
		}
		for i := range snaps {
			if snaps[i].Default {
				rows, _, err := docs.SnapshotDocuments(ctx, snaps[i].Key, store.Page{Limit: store.MaxLimit})
				if err == nil {
					s.documents = len(rows)
				}
			}
		}
		return s
	}
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Clock: clk, AsOf: pipeline.DayBoundaryAsOf(clk, time.UTC),
		ParseTimeout: parseTimeout, Logger: slog.New(probe), Progressive: true, SymbolBatch: 400,
	})
	storetest.NoErr(t, err, "pipeline.New")

	start := time.Now()
	storetest.NoErr(t, p.Cold(t.Context()), "progressive Cold")
	perfwarn.Check(t, "progressive.cold_documents_wall", time.Since(start), 20*time.Second)
	if !p.SymbolsPending() {
		t.Fatal("the telltale fixture has source files, but no symbol tier is pending after the cold run")
	}
	for {
		more, err := p.IndexSymbols(t.Context())
		storetest.NoErr(t, err, "IndexSymbols")
		if !more {
			break
		}
	}

	probe.mu.Lock()
	stages := slices.Clone(probe.stages)
	probe.mu.Unlock()
	if len(stages) < 4 || stages[0].name != "first_useful" || stages[1].name != "documents" || stages[2].name != "cold_documents" {
		t.Fatalf("stages = %+v, want first_useful (provisional documents), documents (the real ones), cold_documents, then symbol tiers", stages)
	}
	if stages[0].documents != telltaleDocs+1 {
		t.Fatalf("first stage: %d documents readable, want all %d (the list is complete at the first publish, as provisional documents)", stages[0].documents, telltaleDocs+1)
	}
	// The scale rule (b2-08): the first publish carries the default tip's commit and nothing of the history.
	if stages[0].commits != 1 || stages[0].refs != 0 {
		t.Fatalf("first stage: %d commits and %d refs stored, want the tip commit only (the history walk comes after the first publish)",
			stages[0].commits, stages[0].refs)
	}
	for i := 1; i < len(stages); i++ {
		if stages[i].generation <= stages[i-1].generation {
			t.Fatalf("stage %s did not bump the generation (%d after %d)", stages[i].name, stages[i].generation, stages[i-1].generation)
		}
		if stages[i].documents != stages[0].documents {
			t.Fatalf("stage %s: %d documents, the first stage had %d: later stages add, never contradict",
				stages[i].name, stages[i].documents, stages[0].documents)
		}
	}
	for _, s := range stages {
		switch {
		case s.name == "first_useful":
			perfwarn.Check(t, "progressive.first_useful", time.Duration(s.ms)*time.Millisecond, 3*time.Second)
		case s.name == "cold_documents":
			perfwarn.Check(t, "progressive.cold_documents", time.Duration(s.ms)*time.Millisecond, 20*time.Second)
		case strings.HasPrefix(s.name, "symbols_"):
			t.Logf("symbol tier %s: %d ms", s.name, s.ms)
		}
	}

	twin := m3env.Open(t, e.Root, m3env.Options{Clock: clk, RepoID: e.ID, ParseTimeout: parseTimeout})
	storetest.NoErr(t, twin.Pipeline.Cold(t.Context()), "single-publish cold twin")
	var got, want bytes.Buffer
	if g, w := e.DumpTo(t, &got), twin.DumpTo(t, &want); g != w {
		t.Fatalf("the progressive index dumps differently from a single-publish cold index (%d vs %d bytes)", got.Len(), want.Len())
	}
}
