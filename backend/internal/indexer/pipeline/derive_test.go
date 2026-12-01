package pipeline_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/m4env"
)

// derived is a telltale sandbox with a pipeline that derives with cat at the as_of in asOf.
type derived struct {
	*m3env.Env
	p    *pipeline.Pipeline
	asOf *atomic.Int64
}

func newDerived(t *testing.T, cat []derive.Engine) *derived {
	t.Helper()
	asOf := m4env.DefaultAsOf
	e := telltale(t, m3env.Options{Clock: clock.Fixed(asOf)})
	d := &derived{Env: e, asOf: &atomic.Int64{}}
	d.asOf.Store(asOf.UnixMilli())
	var err error
	d.p, err = pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clock.Fixed(asOf),
		AsOf: d.asOf.Load, Catalogue: cat, CheckEvidence: true, FailFast: true,
	})
	storetest.NoErr(t, err, "pipeline.New")
	return d
}

// fullOrSeeded fails unless runs, the L1 runs of one cold, after-failure or new-versions run, derive the default
// snapshot (first: deriveOrder) in full and every other snapshot either in full or from a dirty set after it. Such an
// overlay was seeded from the default's rows just derived and derives only its difference (fp-40b), which equals a
// full derive of it (decisions/fx-01-seed-on-full-runs.md; TestOverlayDerivesOnlyItsDifference compares the dumps).
func fullOrSeeded(t *testing.T, runs []m4env.L1Run, what string) {
	t.Helper()
	if len(runs) == 0 || !runs[0].Dirty.Full() || runs[0].Key.Kind == store.SnapshotWorktree {
		t.Fatalf("%s: first L1 run %+v, want the default snapshot derived in full", what, runs)
	}
	for _, r := range runs[1:] {
		if r.Key == runs[0].Key && !r.Dirty.Full() {
			t.Fatalf("%s derived the default snapshot %s from a dirty set", what, r.Key.ViewID())
		}
	}
}

func (d *derived) generation(t *testing.T) int64 {
	t.Helper()
	g, err := d.p.Generation(t.Context())
	storetest.NoErr(t, err, "Generation")
	return g
}

func TestNewNeedsAnAsOfSource(t *testing.T) {
	t.Parallel()
	e := telltale(t, m3env.Options{})
	if _, err := pipeline.New(pipeline.Deps{RepoID: e.ID, Source: e.Source, Files: e.Files, Clock: clock.Fixed(m4env.DefaultAsOf)}); err == nil {
		t.Fatal("New without AsOf succeeded")
	}
}

func TestDayBoundaryAsOfIsTheLastMidnight(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.November, 26, 17, 42, 5, 0, time.UTC)
	if got, want := pipeline.DayBoundaryAsOf(clock.Fixed(at), time.UTC)(), time.Date(2026, time.November, 26, 0, 0, 0, 0, time.UTC).UnixMilli(); got != want {
		t.Fatalf("as_of = %d, want %d", got, want)
	}
	east := time.FixedZone("UTC+11", 11*3600) // 04:42 on the 27th there
	if got, want := pipeline.DayBoundaryAsOf(clock.Fixed(at), east)(), time.Date(2026, time.November, 27, 0, 0, 0, 0, east).UnixMilli(); got != want {
		t.Fatalf("as_of in UTC+11 = %d, want %d", got, want)
	}
}

func TestColdDerivesL1ThenL2AndPublishesPerSnapshot(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	d := newDerived(t, fakes.Catalogue())
	if g := d.generation(t); g != 0 {
		t.Fatalf("generation before any run = %d", g)
	}
	storetest.NoErr(t, d.p.Cold(t.Context()), "Cold")
	c := d.p.Counters()
	// Telltale has several snapshots: the default and the active worktree publish as they finish, then the last.
	if c.Publishes < 2 || int64(c.Publishes) != d.generation(t) {
		t.Fatalf("one cold run: %d publishes, generation %d; want at least 2 and the two equal", c.Publishes, d.generation(t))
	}
	if c.DeriveL1 == 0 || c.DeriveL1 != c.DeriveL2 {
		t.Fatalf("derive passes: L1 %d, L2 %d; want one of each per snapshot", c.DeriveL1, c.DeriveL2)
	}
	fullOrSeeded(t, fakes.L1Runs(), "a cold run")
	v := d.p.Versions()
	if v.Engines["fake_links"] != 1 || v.Engines["fake_findings"] != 1 || len(v.Engines) != 4 {
		t.Fatalf("job versions carry engines %v", v.Engines)
	}
}

func TestASpecErrorRefusesToPublish(t *testing.T) {
	t.Parallel()
	twin := func(name string) derive.Engine {
		return &m4env.FakeEngine{EngineSpec: engine.Spec{
			Name: name, Pack: engine.PackCore, Version: 1, Layer: engine.L2,
			Reads: []engine.Column{"snapshot_documents.path"}, Writes: []engine.Column{"doc_scores.freshness"},
		}}
	}
	d := newDerived(t, []derive.Engine{twin("one"), twin("two")}) // two writers of one column
	err := d.p.Cold(t.Context())
	if err == nil {
		t.Fatal("a cold run with an invalid catalogue succeeded")
	}
	if c := d.p.Counters(); c.Publishes != 0 || c.Failed != 1 || d.generation(t) != 0 {
		t.Fatalf("after the refused run: %d publishes, %d failed, generation %d (err %v)", c.Publishes, c.Failed, d.generation(t), err)
	}
}

func TestADeriveErrorLeavesThePreviousGenerationAndTheNextRunIsFull(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	var fail atomic.Bool
	boom := errors.New("engine failed")
	cat := append(fakes.Catalogue(), &m4env.FakeEngine{
		EngineSpec: engine.Spec{
			Name: "flaky", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
			Reads: []engine.Column{"doc_scores.freshness"}, Writes: []engine.Column{"doc_scores.validity"},
		},
		RunFunc: func(context.Context, *derive.Env) error {
			if fail.Load() {
				return boom
			}
			return nil
		},
	})
	d := newDerived(t, cat)
	storetest.NoErr(t, d.p.Cold(t.Context()), "Cold")
	cold := d.generation(t)
	fail.Store(true)
	if err := d.p.Apply(t.Context(), change.Job{Kind: change.GitMetadata, Lane: change.P1}); !errors.Is(err, boom) {
		t.Fatalf("Apply with a failing engine = %v, want %v", err, boom)
	}
	if err := d.p.DeriveL2(t.Context()); !errors.Is(err, boom) {
		t.Fatalf("DeriveL2 with a failing engine = %v, want %v", err, boom)
	}
	if g := d.generation(t); g != cold {
		t.Fatalf("generation after failed runs = %d, want %d (the cold run's)", g, cold)
	}
	fail.Store(false)
	runs := len(fakes.L1Runs())
	job := change.Job{Kind: change.Fast, Worktree: d.Root, Lane: change.P1, Paths: []core.RepoPath{repoPath(t, "README.md")}}
	storetest.NoErr(t, d.p.Apply(t.Context(), job), "Apply fast after the failures")
	fullOrSeeded(t, fakes.L1Runs()[runs:], "the run after a failure")
	if g := d.generation(t); g <= cold {
		t.Fatalf("generation after the recovering run = %d, want more than %d", g, cold)
	}
}

func TestAFastJobDerivesWhatItChanged(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	d := newDerived(t, fakes.Catalogue())
	storetest.NoErr(t, d.p.Cold(t.Context()), "Cold")
	cold := d.generation(t)
	runs := len(fakes.L1Runs())
	write(t, d.Root, "README.md", "# Telltale\n\nEdited by the derive test.\n")
	job := change.Job{Kind: change.Fast, Worktree: d.Root, Lane: change.P1, Paths: []core.RepoPath{repoPath(t, "README.md")}}
	storetest.NoErr(t, d.p.Apply(t.Context(), job), "Apply fast")
	got := fakes.L1Runs()[runs:]
	if len(got) != 1 || got[0].Key.Kind != store.SnapshotWorktree {
		t.Fatalf("fast job L1 runs = %+v, want one over the worktree snapshot", got)
	}
	dirty := got[0].Dirty
	if dirty.Full() || !dirty.HasFile(repoPath(t, "README.md")) {
		t.Fatalf("fast job dirty files %v, want README.md in a dirty set", dirty.Files())
	}
	if d.generation(t) != cold+1 { // one snapshot: one publish
		t.Fatalf("generation after cold + fast = %d, want %d", d.generation(t), cold+1)
	}

	// A job planned under other engine versions runs as a deep job: everything is derived again.
	runs = len(fakes.L1Runs())
	j := d.p.NewJob(change.Job{Kind: change.Fast, Worktree: d.Root, Lane: change.P1})
	j.Versions.Engines = map[string]int{"fake_links": 0}
	storetest.NoErr(t, d.p.Run(t.Context(), &j), "Run stale job")
	fullOrSeeded(t, fakes.L1Runs()[runs:], "a job of other engine versions")
}

func TestDeriveL2(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	d := newDerived(t, fakes.Catalogue())
	// Before any run the L1 state is unknown: the trigger runs a cold job.
	storetest.NoErr(t, d.p.DeriveL2(t.Context()), "DeriveL2 first")
	c := d.p.Counters()
	if c.Ingests != 1 || c.Publishes < 1 {
		t.Fatalf("first DeriveL2: %d ingests, %d publishes; want a cold run", c.Ingests, c.Publishes)
	}
	l1 := d.Dump(t)
	d.asOf.Add(int64(24 * time.Hour / time.Millisecond))
	storetest.NoErr(t, d.p.DeriveL2(t.Context()), "DeriveL2 next day")
	c2 := d.p.Counters()
	if c2.Ingests != 1 || c2.DeriveL1 != c.DeriveL1 || c2.DeriveL2 <= c.DeriveL2 || c2.Publishes <= c.Publishes {
		t.Fatalf("day tick: counters %+v after %+v; want L2 only and more publishes", c2, c)
	}
	if d.Dump(t) != l1 {
		t.Fatal("an as_of one day later changed the L1 dump")
	}
}

func TestAScopedJobAfterAFailedRunRederivesTheDefaultSnapshotInFull(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	cat := fakes.Catalogue()
	links, _ := cat[0].(*m4env.FakeEngine)
	inner := links.RunFunc
	var fail atomic.Bool
	boom := errors.New("l1 failed on the default snapshot")
	links.RunFunc = func(ctx context.Context, env *derive.Env) error {
		if fail.Load() && env.Key.Kind != store.SnapshotWorktree {
			return boom
		}
		return inner(ctx, env)
	}
	d := newDerived(t, cat)
	storetest.NoErr(t, d.p.Cold(t.Context()), "Cold")
	fail.Store(true)
	if err := d.p.Apply(t.Context(), change.Job{Kind: change.GitMetadata, Lane: change.P1}); !errors.Is(err, boom) {
		t.Fatalf("Apply with a failing L1 engine = %v, want %v", err, boom)
	}
	fail.Store(false)
	runs := len(fakes.L1Runs())
	job := change.Job{Kind: change.Fast, Worktree: d.Root, Lane: change.P1, Paths: []core.RepoPath{repoPath(t, "README.md")}}
	storetest.NoErr(t, d.p.Apply(t.Context(), job), "Apply fast after the failure")
	// fullOrSeeded also proves the default snapshot was derived again, in full, first.
	fullOrSeeded(t, fakes.L1Runs()[runs:], "a scoped job after a failed run")
}

// A background derive after a failed run must not seed an overlay from the default's rows: the failure may have
// left them behind the default's files, and no pass has derived them again since. It derives the overlay in full.
func TestABackgroundDeriveAfterAFailedRunDerivesInFull(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	cat := fakes.Catalogue()
	links, _ := cat[0].(*m4env.FakeEngine)
	inner := links.RunFunc
	var fail atomic.Bool
	boom := errors.New("l1 failed on the default snapshot")
	links.RunFunc = func(ctx context.Context, env *derive.Env) error {
		if fail.Load() {
			return boom
		}
		return inner(ctx, env)
	}
	asOf := m4env.DefaultAsOf
	e := telltale(t, m3env.Options{Clock: clock.Fixed(asOf)})
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clock.Fixed(asOf),
		AsOf: func() int64 { return asOf.UnixMilli() }, Catalogue: cat, CheckEvidence: true, FailFast: true,
		Background: true, ActiveWorktree: t.TempDir(), // only the default is a priority snapshot
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, p.Cold(t.Context()), "Cold")
	if len(p.BackgroundKeys()) == 0 {
		t.Fatal("Cold left no snapshot for the background")
	}
	fail.Store(true)
	if err := p.Apply(t.Context(), change.Job{Kind: change.GitMetadata, Lane: change.P1}); !errors.Is(err, boom) {
		t.Fatalf("Apply with a failing L1 engine = %v, want %v", err, boom)
	}
	fail.Store(false)
	runs := len(fakes.L1Runs())
	if _, err := p.DeriveBackground(t.Context()); err != nil {
		t.Fatalf("DeriveBackground: %v", err)
	}
	got := fakes.L1Runs()[runs:]
	if len(got) != 1 || !got[0].Dirty.Full() {
		t.Fatalf("background derive after a failed run: L1 runs %+v, want one in full", got)
	}
}

func TestAScopedJobRunsReattachLikeACold(t *testing.T) {
	t.Parallel()
	d := newDerived(t, m4env.NewFakes().Catalogue())
	storetest.NoErr(t, d.p.Cold(t.Context()), "Cold")
	before := d.p.Counters().ReattachSkipped
	job := change.Job{Kind: change.Fast, Worktree: d.Root, Lane: change.P1, Paths: []core.RepoPath{repoPath(t, "README.md")}}
	storetest.NoErr(t, d.p.Apply(t.Context(), job), "Apply fast")
	if got := d.p.Counters().ReattachSkipped; got != before+1 {
		t.Fatalf("reattach passes (skipped) after a fast job = %d, want %d", got, before+1)
	}
}

func TestAmbiguousVersionNamesRefuseToPublishWithoutFailingNew(t *testing.T) {
	t.Parallel()
	one := &m4env.FakeEngine{EngineSpec: engine.Spec{
		Name: "one", Pack: engine.PackCore, Version: 1, Layer: engine.L2, Rules: []engine.RuleID{engine.MustRuleID("shared@1")},
		Reads: []engine.Column{"snapshot_documents.path"}, Writes: []engine.Column{"doc_scores.freshness"},
	}}
	two := &m4env.FakeEngine{EngineSpec: engine.Spec{
		Name: "two", Pack: engine.PackCore, Version: 1, Layer: engine.L2, Rules: []engine.RuleID{engine.MustRuleID("shared@2")},
		Reads: []engine.Column{"snapshot_documents.path"}, Writes: []engine.Column{"doc_scores.validity"},
	}}
	d := newDerived(t, []derive.Engine{one, two}) // newDerived fails the test if pipeline.New errors
	if err := d.p.Cold(t.Context()); err == nil {
		t.Fatal("a cold run with ambiguous version names succeeded")
	}
	if d.p.Counters().Publishes != 0 || d.generation(t) != 0 {
		t.Fatalf("a refused catalogue published (generation %d)", d.generation(t))
	}
}
