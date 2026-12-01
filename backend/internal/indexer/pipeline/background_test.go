package pipeline_test

import (
	"context"
	"slices"
	"sync"
	"testing"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/m4env"
)

// A full run with Background derives and publishes the default snapshot and returns (done for the user) while the
// other snapshots wait; a picked snapshot is derived next; draining the queue derives every snapshot once.
func TestBackgroundDerivesTheRestAfterTheDefaultPublishes(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	var mu sync.Mutex
	var l1 []store.SnapshotKey
	cat := fakes.Catalogue()
	links, _ := cat[0].(*m4env.FakeEngine)
	inner := links.RunFunc
	links.RunFunc = func(ctx context.Context, env *derive.Env) error {
		mu.Lock()
		l1 = append(l1, env.Key)
		mu.Unlock()
		return inner(ctx, env)
	}
	asOf := m4env.DefaultAsOf
	e := telltale(t, m3env.Options{Clock: clock.Fixed(asOf)})
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Selector: m3env.NewFakeSelector(), Clock: clock.Fixed(asOf),
		AsOf: func() int64 { return asOf.UnixMilli() }, Catalogue: cat, CheckEvidence: true, FailFast: true,
		Background: true,
		// No snapshot is the active worktree, so only the default snapshot is a priority one.
		ActiveWorktree: t.TempDir(),
	})
	storetest.NoErr(t, err, "pipeline.New")
	ctx := t.Context()
	storetest.NoErr(t, p.Cold(ctx), "Cold")

	waiting := p.BackgroundKeys()
	if len(waiting) == 0 {
		t.Fatal("Cold left no snapshot for the background: the fixture needs a worktree or branch besides the default")
	}
	mu.Lock()
	first := slices.Clone(l1)
	mu.Unlock()
	if len(first) != 1 {
		t.Fatalf("Cold derived %v, want only the default snapshot", first)
	}
	def := first[0]
	if p.BackgroundPending(def) {
		t.Fatalf("the default snapshot %s waits for the background", def.ViewID())
	}
	gen, err := p.Generation(ctx)
	storetest.NoErr(t, err, "Generation")
	if gen < 1 {
		t.Fatalf("generation %d after Cold: the default snapshot was not published", gen)
	}
	for _, k := range waiting {
		if !p.BackgroundPending(k) {
			t.Fatalf("%s is listed but not pending", k.ViewID())
		}
	}

	// The user picks the last one: it goes next.
	picked := waiting[len(waiting)-1]
	if !p.Prioritise(picked) {
		t.Fatalf("Prioritise(%s) = false, want true (it was waiting)", picked.ViewID())
	}
	if got := p.BackgroundKeys()[0]; got != picked {
		t.Fatalf("next background snapshot %s, want the picked %s", got.ViewID(), picked.ViewID())
	}
	more, err := p.DeriveBackground(ctx)
	storetest.NoErr(t, err, "DeriveBackground")
	mu.Lock()
	last := l1[len(l1)-1]
	mu.Unlock()
	if last != picked {
		t.Fatalf("DeriveBackground derived %s, want the picked %s", last.ViewID(), picked.ViewID())
	}
	if p.BackgroundPending(picked) {
		t.Fatalf("%s still pending after its derive", picked.ViewID())
	}
	if more != (len(waiting) > 1) {
		t.Fatalf("more = %v with %d snapshots waiting before", more, len(waiting))
	}
	for more {
		more, err = p.DeriveBackground(ctx)
		storetest.NoErr(t, err, "DeriveBackground")
	}
	if p.BackgroundLeft() {
		t.Fatal("snapshots left after draining")
	}
	mu.Lock()
	for _, k := range waiting {
		if n := countOf(l1, k); n != 1 {
			mu.Unlock()
			t.Fatalf("%s derived %d times, want once", k.ViewID(), n)
		}
	}
	before := len(l1)
	mu.Unlock()
	// The pick stays a priority snapshot: a new full run derives it at once with the default and queues the rest.
	storetest.NoErr(t, p.Cold(ctx), "second Cold")
	mu.Lock()
	got := slices.Clone(l1[before:])
	mu.Unlock()
	if !slices.Contains(got, picked) || !slices.Contains(got, def) {
		t.Fatalf("second Cold derived %v, want the default and the picked %s", got, picked.ViewID())
	}
	if p.BackgroundPending(picked) || len(p.BackgroundKeys()) != len(waiting)-1 {
		t.Fatalf("after the second Cold %d snapshots wait, want %d (all but the pick)", len(p.BackgroundKeys()), len(waiting)-1)
	}
}

func countOf(keys []store.SnapshotKey, k store.SnapshotKey) int {
	n := 0
	for _, x := range keys {
		if x == k {
			n++
		}
	}
	return n
}
