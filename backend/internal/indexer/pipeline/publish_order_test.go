package pipeline_test

import (
	"context"
	"sync"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// seen is what a probe engine saw when the L2 pass of one snapshot started.
type seen struct {
	key         store.SnapshotKey
	generation  int64
	defFindings int
}

// The default snapshot's findings are published (generation bumped, rows readable) before the second snapshot's
// derive runs: a reader does not wait for every worktree.
func TestDefaultSnapshotPublishesBeforeTheOthersDerive(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	var mu sync.Mutex
	var l1 []store.SnapshotKey
	var l2 []seen
	cat := fakes.Catalogue()
	links, _ := cat[0].(*m4env.FakeEngine)
	inner := links.RunFunc
	links.RunFunc = func(ctx context.Context, env *derive.Env) error {
		mu.Lock()
		l1 = append(l1, env.Key)
		mu.Unlock()
		return inner(ctx, env)
	}
	probe := &m4env.FakeEngine{
		EngineSpec: engine.Spec{
			Name: "probe", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
			Reads: []engine.Column{"findings.fingerprint"}, Writes: []engine.Column{"doc_scores.validity"},
		},
		RunFunc: func(ctx context.Context, env *derive.Env) error {
			rec, err := env.Index.Repository(ctx)
			storetest.NoErr(t, err, "probe: repository row")
			rows, _, err := env.Findings.Findings(ctx, env.Default, store.FindingFilter{}, store.Page{Limit: store.MaxLimit})
			storetest.NoErr(t, err, "probe: default findings")
			mu.Lock()
			l2 = append(l2, seen{key: env.Key, generation: rec.Generation, defFindings: len(rows)})
			mu.Unlock()
			return nil
		},
	}
	d := newDerived(t, append(cat, probe))
	storetest.NoErr(t, d.p.Cold(t.Context()), "Cold")

	mu.Lock()
	defer mu.Unlock()
	if len(l2) < 2 {
		t.Fatalf("L2 ran over %d snapshots, want at least 2 (telltale has a worktree)", len(l2))
	}
	if l1[0] != l2[0].key {
		t.Fatalf("L1 started with %s but the first L2 was %s: the default snapshot must go first", l1[0].ViewID(), l2[0].key.ViewID())
	}
	if l2[0].generation != 0 {
		t.Fatalf("first snapshot's L2 saw generation %d, want 0 (nothing published yet)", l2[0].generation)
	}
	for _, s := range l2[1:] {
		if s.generation < 1 {
			t.Fatalf("L2 of %s started at generation %d: the default snapshot was not published first", s.key.ViewID(), s.generation)
		}
		if s.defFindings == 0 {
			t.Fatalf("L2 of %s started with no findings readable for the default snapshot", s.key.ViewID())
		}
	}
	// The default snapshot's L1 and L2 are done before any other snapshot's L1 starts.
	if len(l1) < 2 || l1[1] == l1[0] {
		t.Fatalf("L1 order %v", l1)
	}
	if c := d.p.Counters(); c.Publishes < 2 || c.Publishes != d.generation(t) {
		t.Fatalf("publishes %d, generation %d: want one per priority snapshot plus the last, and the two equal", c.Publishes, d.generation(t))
	}
}
