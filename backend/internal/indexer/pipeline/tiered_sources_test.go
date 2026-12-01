package pipeline_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/m4env"
)

// lateSource is a source file no document links to and that sorts last, so it lands in the last source tier.
const lateSource = "zz_late/caps_tx.c"

// tinyRepo writes and commits a small repository: two documents that link each other and nine C source files, the
// last of which (lateSource) holds a DECISION comment and is linked by nothing, so it sits in the last source tier
// when tiers are three files wide. The real adapters over telltale take 20 minutes, which is why it is not that fixture.
func tinyRepo(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "tiny")
	files := map[string]string{
		"README.md":      "# Tiny\n\nSee [the design](docs/design.md) and `src/f1.c`.\n",
		"docs/design.md": "# Design\n\nThe sniffer polls the bus. Back to the [readme](../README.md).\n",
		lateSource:       "/* caps */\n// DECISION: poll the sniffer at 50 Hz because the bus saturates above that\nint caps_tx(void) { return 0; }\n",
	}
	for i := 1; i <= 8; i++ {
		files[fmt.Sprintf("src/f%d.c", i)] = fmt.Sprintf("int f%d(void) { return %d; }\n", i, i)
	}
	storetest.NoErr(t, os.MkdirAll(root, 0o750), "mkdir")
	testsupport.ScratchGit(t, root, "init", "-q", "-b", "main")
	for p, body := range files {
		storetest.NoErr(t, os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o750), "mkdir")
		storetest.NoErr(t, os.WriteFile(filepath.Join(root, p), []byte(body), 0o600), "write")
	}
	testsupport.ScratchGit(t, root, "add", "-A")
	testsupport.ScratchGit(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "init")
	return root
}

func tieredRepo(t *testing.T, cat []derive.Engine, failFast bool) (*m3env.Env, *pipeline.Pipeline) {
	t.Helper()
	clk := clock.Fixed(storetest.Epoch)
	e := m3env.Open(t, tinyRepo(t), m3env.Options{Clock: clk})
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Clock: clk, AsOf: pipeline.DayBoundaryAsOf(clk, time.UTC),
		Catalogue: cat, Progressive: true, SymbolBatch: 3, FailFast: failFast,
	})
	storetest.NoErr(t, err, "pipeline.New")
	return e, p
}

// decisionsOf counts the decisions rows whose source is the file at path (the decisions_visible view shows the
// decisions of documents only, so the table itself is what holds a source comment's decision).
func decisionsOf(t *testing.T, e *m3env.Env, path string) int {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	var n int
	storetest.NoErr(t, x.DB().Readers().QueryRowContext(t.Context(),
		`SELECT count(*) FROM decisions WHERE source_kind = 'code_comment' AND source_path = ?`, path).Scan(&n), "count decisions")
	return n
}

// A DECISION: comment in a source file of a later tier does not fail the cold run (the decisions engine used to
// write it before the file's content row existed); the findings publish, and the decision appears once its tier lands.
func TestColdIndexWithADecisionCommentInALaterSourceTier(t *testing.T) {
	t.Parallel()
	e, p := tieredRepo(t, nil, true) // fail fast: any engine error fails the test, nothing is isolated away
	storetest.NoErr(t, p.Cold(t.Context()), "progressive Cold")
	if !p.SymbolsPending() {
		t.Fatal("no source tier is pending after the cold run")
	}
	if g, err := p.Generation(t.Context()); err != nil || g < 3 {
		t.Fatalf("generation %d (%v) after the cold run: the stages did not publish", g, err)
	}
	if n := decisionsOf(t, e, lateSource); n != 0 {
		t.Fatalf("%d decisions of %s before its tier was indexed", n, lateSource)
	}
	for more := true; more; {
		var err error
		more, err = p.IndexSymbols(t.Context())
		storetest.NoErr(t, err, "IndexSymbols")
	}
	if n := decisionsOf(t, e, lateSource); n != 1 {
		t.Fatalf("%d decisions of %s after the last tier, want 1", n, lateSource)
	}
	if c := p.Counters(); c.EngineFailures != 0 || c.Failed != 0 {
		t.Fatalf("counters %+v: an engine failed", c)
	}
}

// An engine that fails does not fail the cold index: the run publishes the rest, skips the engines that read the
// failed engine's output and reports both; the engines of other columns ran.
func TestAFailingEngineDoesNotFailTheColdIndex(t *testing.T) {
	t.Parallel()
	boom := errors.New("engine failed")
	var readerRan atomic.Bool
	flaky := &m4env.FakeEngine{
		EngineSpec: engine.Spec{
			Name: "flaky", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
			Reads: []engine.Column{"doc_scores.freshness"}, Writes: []engine.Column{"doc_scores.validity"},
		},
		RunFunc: func(context.Context, *derive.Env) error { return boom },
	}
	reader := &m4env.FakeEngine{
		EngineSpec: engine.Spec{
			Name: "reader", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
			Reads: []engine.Column{"doc_scores.validity"}, Writes: []engine.Column{"doc_scores.authority"},
		},
		RunFunc: func(context.Context, *derive.Env) error { readerRan.Store(true); return nil },
	}
	fakes := m4env.NewFakes()
	cat := append(fakes.Catalogue(), flaky, reader)
	clk := clock.Fixed(storetest.Epoch)
	e := m3env.Open(t, tinyRepo(t), m3env.Options{Clock: clk, Selector: m3env.NewFakeSelector()})
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clk,
		AsOf: pipeline.DayBoundaryAsOf(clk, time.UTC), Catalogue: cat,
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, p.Cold(t.Context()), "Cold with a failing engine")
	c := p.Counters()
	if c.Publishes < 1 || c.Failed != 0 || c.EngineFailures < 2 {
		t.Fatalf("counters %+v: want a publish, no failed run, the flaky engine and its reader reported", c)
	}
	if readerRan.Load() {
		t.Fatal("an engine that reads the failed engine's output ran on it")
	}
	if len(fakes.L1Runs()) == 0 {
		t.Fatal("the L1 engines did not run")
	}
}
