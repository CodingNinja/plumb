package query

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

// TestInboundCountsEqualsInbound (pf-07): the batched count the entry-point pass reads is len(Inbound) for every
// node, across snapshots and node kinds, over more ids than one query names; a missing or empty id is absent.
func TestInboundCountsEqualsInbound(t *testing.T) {
	t.Parallel()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex,
		infra.OpenOptions{Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { _ = db.Close() })
	src := ids.NewV7(clk, rand.Reader)
	rid := src.New()
	x, err := recindex.New(db, rid)
	storetest.NoErr(t, err, "New")
	g, err := recindex.NewGraph(db, rid.String())
	storetest.NoErr(t, err, "NewGraph")
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	fx := storetest.GraphFixture{Writer: g, Reader: g, Index: storetest.IndexFixture{Writer: x, Reader: x, Feed: feed, RepoID: rid}}
	storetest.GraphSetup(t, &fx)
	main := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	feature := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}

	edge := func(from int, dst engine.Node) store.EdgeRecord {
		return store.EdgeRecord{Edge: engine.Edge{Src: engine.Node{Kind: engine.NodeFile, ID: fmt.Sprintf("src/f%04d.go", from)},
			Type: engine.EdgeReferences, Dst: dst, Tier: engine.Direct, Confidence: 0.9}, Rule: "refs@1", Layer: engine.L1}
	}
	sym := func(id string) engine.Node { return engine.Node{Kind: engine.NodeSymbol, ID: id} }
	var onMain, onFeature []store.EdgeRecord
	for i := range 250 { // more than capInbound, so the caller's cap matters
		onMain = append(onMain, edge(i, sym("big")))
	}
	onMain = append(onMain, edge(1, sym("two")), edge(2, sym("two")), edge(3, engine.Node{Kind: engine.NodeFile, ID: "one"}))
	onFeature = append(onFeature, edge(1, sym("one")), edge(2, sym("two")))
	for key, edges := range map[store.SnapshotKey][]store.EdgeRecord{main: onMain, feature: onFeature} {
		storetest.NoErr(t, g.Update(t.Context(), func(tx store.GraphTx) error {
			return tx.ReplaceRuleRows(key, "refs@1", engine.L1, slices.Values(edges))
		}), "ReplaceRuleRows")
	}

	var want []string
	for i := range 700 { // more ids than one InboundCounts query names
		want = append(want, fmt.Sprintf("missing-%d", i))
	}
	want = append(want, "big", "two", "one", "", "two")
	for _, key := range []store.SnapshotKey{main, feature} {
		got, err := g.InboundCounts(t.Context(), key, engine.NodeSymbol, want)
		storetest.NoErr(t, err, "InboundCounts")
		for _, id := range want {
			n := 0
			if id != "" {
				edges, _, err := g.Inbound(t.Context(), key, sym(id), store.Page{Limit: store.MaxLimit})
				storetest.NoErr(t, err, "Inbound")
				n = len(edges)
			}
			if c, ok := got[id]; c != n || ok != (n > 0) {
				t.Errorf("%s %q: InboundCounts = %d (present %v), len(Inbound) = %d", key.Name, id, c, ok, n)
			}
		}
	}
}

// realCorpus opens the index database named by PLUMB_CAPSULE_DB (a COPY of a real index.sqlite, named
// <repo id>.sqlite, never the installed plumbd's) read-only and loads the capsule corpus of its default branch
// (PLUMB_CAPSULE_BRANCH, default refs/heads/master). Without the variable the caller skips: this measures, it is no
// unit test (pf-07, design/perf/pf-07-results.md).
func realCorpus(tb testing.TB) (*CapsuleCorpus, []store.SubsystemRecord) {
	tb.Helper()
	path := os.Getenv("PLUMB_CAPSULE_DB")
	if path == "" {
		tb.Skip("PLUMB_CAPSULE_DB names a copy of a real index.sqlite to measure")
	}
	rid, err := ids.Parse(strings.TrimSuffix(filepath.Base(path), ".sqlite"))
	if err != nil {
		tb.Fatal(err)
	}
	ctx := context.Background()
	db, err := infra.OpenDB(ctx, path, infra.KindIndex, infra.OpenOptions{ReadOnly: true})
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = db.Close() })
	r, err := OpenCapsuleReaders(db, rid)
	if err != nil {
		tb.Fatal(err)
	}
	branch := os.Getenv("PLUMB_CAPSULE_BRANCH")
	if branch == "" {
		branch = "refs/heads/master"
	}
	key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: branch}
	c, err := LoadCapsuleCorpus(ctx, r, key, CapsuleMeta{Snapshot: "bench", AsOf: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		tb.Fatal(err)
	}
	subs, err := c.Subsystems(ctx)
	if err != nil {
		tb.Fatal(err)
	}
	return c, subs
}

// BenchmarkCapsuleEntryPoints times the entry-point pass of every subsystem, the N+1 that pf-07 batches. With
// PLUMB_CAPSULE_OUT set, the first iteration writes every subsystem's entry points as JSON there, so a before and an
// after run can be diffed for identical output.
func BenchmarkCapsuleEntryPoints(b *testing.B) {
	c, subs := realCorpus(b)
	ctx := context.Background()
	out := map[string][]capsule.EntryPoint{}
	for i := 0; i < b.N; i++ {
		for j := range subs {
			eps, err := c.entryPoints(ctx, &subs[j])
			if err != nil {
				b.Fatal(err)
			}
			if i == 0 {
				out[subs[j].Key] = eps
			}
		}
	}
	if p := os.Getenv("PLUMB_CAPSULE_OUT"); p != "" {
		data, err := json.MarshalIndent(out, "", " ")
		if err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkCapsuleInputs times what the derive L2 capsules engine reads per run: the inputs of every subsystem.
// With PLUMB_CAPSULE_MD set, the first iteration writes every subsystem's capsule at the default budget there (the
// Markdown the engine stores), for a before/after diff.
func BenchmarkCapsuleInputs(b *testing.B) {
	c, subs := realCorpus(b)
	ctx := context.Background()
	var md strings.Builder
	for i := 0; i < b.N; i++ {
		for j := range subs {
			in, err := c.Inputs(ctx, &subs[j])
			if err != nil {
				b.Fatal(err)
			}
			if i == 0 {
				built := capsule.Build(&in, capsule.DefaultBudget)
				fmt.Fprintf(&md, "== %s %s\n%s\n", subs[j].Key, built.Hash, built.Markdown)
			}
		}
	}
	if p := os.Getenv("PLUMB_CAPSULE_MD"); p != "" {
		if err := os.WriteFile(p, []byte(md.String()), 0o600); err != nil {
			b.Fatal(err)
		}
	}
}
