package derive_test

import (
	"reflect"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func refsEngine(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "refs" {
			return e
		}
	}
	t.Fatal("the refs engine is not registered")
	return nil
}

func TestRefsSpecValidates(t *testing.T) {
	spec := refsEngine(t).Spec()
	if _, err := engine.Validate([]engine.Spec{spec}, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if spec.Layer != engine.L1 || len(spec.Rules) != 1 || spec.Rules[0] != refs.RuleLinks {
		t.Errorf("spec = %+v", spec)
	}
}

// refsFixture seeds three documents, the files of the tree and their resolutions:
//
//	docs/a.md -> b.md (ok), ../src/main.go (ok_not_checked_out), missing.md (missing_file), ../src (directory),
//	             `util.go` (suffix path mention), `Run` (symbol mention)
//	docs/b.md -> a.md, docs/c.md -> b.md
type refsFixture struct {
	h       *derivetest.Harness
	a, b, c derivetest.SeededDoc
}

func newRefsFixture(t *testing.T) *refsFixture {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(
		derivetest.DocSpec{Path: "docs/a.md", Links: []derivetest.LinkSpec{
			{Target: "b.md"},
			{Target: "../src/main.go"},
			{Target: "missing.md"},
			{Target: "../src"},
			{Target: "util.go", Kind: "path_mention"},
			{Target: "Run", Kind: "symbol_mention"},
		}},
		derivetest.DocSpec{Path: "docs/b.md", Links: []derivetest.LinkSpec{{Target: "a.md"}}},
		derivetest.DocSpec{Path: "docs/c.md", Links: []derivetest.LinkSpec{{Target: "b.md"}}},
	)
	f := &refsFixture{h: h, a: docs[0], b: docs[1], c: docs[2]}
	var files []store.SnapshotFile
	for _, d := range docs {
		files = append(files, store.SnapshotFile{Path: d.Path, Content: d.Content, Status: store.FileClean, Kind: store.FileKnowledge, Availability: repo.Present})
	}
	for _, p := range []string{"src/main.go", "src/util.go"} {
		rp, err := core.ParseRepoPath(p)
		storetest.NoErr(t, err, "RepoPath")
		files = append(files, store.SnapshotFile{Path: rp, Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present})
	}
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.PutSnapshotFiles(h.Key, slices.Values(files))
	}), "PutSnapshotFiles")
	f.resolve(t)
	return f
}

func (f *refsFixture) resolve(t *testing.T) {
	t.Helper()
	res := func(i int, status store.LinkStatus) store.LinkResolution {
		return store.LinkResolution{Link: store.LinkKey{Ordinal: i}, Status: status}
	}
	path := func(p string) core.RepoPath {
		rp, err := core.ParseRepoPath(p)
		storetest.NoErr(t, err, "RepoPath")
		return rp
	}
	r0 := res(0, store.LinkOK)
	r0.TargetDoc, r0.TargetFile = f.b.UID, f.b.Path
	r1 := res(1, store.LinkOKNotCheckedOut)
	r1.TargetFile = path("src/main.go")
	r2 := res(2, store.LinkMissingFile)
	r3 := res(3, store.LinkOK)
	r3.TargetFile = path("src")
	r4 := res(4, store.LinkOK)
	r4.TargetFile = path("src/util.go")
	r5 := res(5, store.LinkOK)
	r5.TargetSymbolKey = "src/main.go::Run"
	f.h.SeedResolutions(f.a.Content, r0, r1, r2, r3, r4, r5)
	ba := res(0, store.LinkOK)
	ba.TargetDoc, ba.TargetFile = f.a.UID, f.a.Path
	f.h.SeedResolutions(f.b.Content, ba)
	cb := res(0, store.LinkOK)
	cb.TargetDoc, cb.TargetFile = f.b.UID, f.b.Path
	f.h.SeedResolutions(f.c.Content, cb)
}

func (f *refsFixture) run(t *testing.T, dirty *derive.DirtySet) {
	t.Helper()
	spec := refsEngine(t).Spec()
	env := f.h.EnvFor(&spec)
	env.Dirty = dirty
	storetest.NoErr(t, refsEngine(t).Run(t.Context(), env), "Run")
}

func (f *refsFixture) edges(t *testing.T) []store.EdgeRecord {
	t.Helper()
	es, _, err := f.h.Graph.Edges(t.Context(), f.h.Key, store.EdgeFilter{Rules: []string{"links@1"}}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Edges")
	return es
}

type edgeKey struct {
	src  string
	typ  engine.EdgeType
	dst  engine.Node
	tier engine.Tier
}

func keys(es []store.EdgeRecord) []edgeKey {
	var out []edgeKey
	for i := range es {
		out = append(out, edgeKey{es[i].Edge.Src.ID, es[i].Edge.Type, es[i].Edge.Dst, es[i].Edge.Tier})
	}
	return out
}

func TestRefsFullRun(t *testing.T) {
	f := newRefsFixture(t)
	f.run(t, nil)
	es := f.edges(t)
	a, b, c := f.a.UID.String(), f.b.UID.String(), f.c.UID.String()
	want := []edgeKey{
		{a, engine.EdgeMentions, engine.Node{Kind: engine.NodeSymbol, ID: "src/main.go::Run"}, engine.Direct},
		{a, engine.EdgeReferences, engine.Node{Kind: engine.NodeDoc, ID: b}, engine.Direct},
		{a, engine.EdgeReferences, engine.Node{Kind: engine.NodeFile, ID: "src"}, engine.Structural},
		{a, engine.EdgeReferences, engine.Node{Kind: engine.NodeFile, ID: "src/main.go"}, engine.Direct},
		{a, engine.EdgeReferences, engine.Node{Kind: engine.NodeFile, ID: "src/util.go"}, engine.Structural},
		{b, engine.EdgeReferences, engine.Node{Kind: engine.NodeDoc, ID: a}, engine.Direct},
		{c, engine.EdgeReferences, engine.Node{Kind: engine.NodeDoc, ID: b}, engine.Direct},
	}
	got := keys(es)
	slices.SortFunc(want, compareKeys)
	slices.SortFunc(got, compareKeys)
	if !slices.Equal(got, want) {
		t.Fatalf("edges\n got %v\nwant %v", got, want)
	}
	for i := range es {
		r := &es[i]
		if r.Rule != "links@1" || r.Layer != engine.L1 || r.Edge.Evidence == nil || r.Edge.Evidence.Path == "" || r.Edge.Evidence.StartLine == 0 {
			t.Errorf("edge %d = %+v", i, r)
		}
	}
}

func compareKeys(a, b edgeKey) int {
	if c := slices.Compare([]string{a.src, string(a.typ), string(a.dst.Kind), a.dst.ID}, []string{b.src, string(b.typ), string(b.dst.Kind), b.dst.ID}); c != 0 {
		return c
	}
	return int(a.tier) - int(b.tier)
}

func TestRefsDeterministic(t *testing.T) {
	f := newRefsFixture(t)
	f.run(t, nil)
	first := f.edges(t)
	f.run(t, nil)
	second := f.edges(t)
	if len(first) == 0 || len(first) != len(second) {
		t.Fatalf("edges %d then %d", len(first), len(second))
	}
	for i := range first {
		if !reflect.DeepEqual(first[i].Edge, second[i].Edge) {
			t.Fatalf("edge %d differs between runs", i)
		}
	}
}

// TestRefsDirtyReplacesOnlyDirtyDocs: a doc that lost its links and the doc that changed lose and gain rows, and
// the rows of every other doc stay.
func TestRefsDirtyReplacesOnlyDirtyDocs(t *testing.T) {
	f := newRefsFixture(t)
	f.run(t, nil)
	before := len(f.edges(t))

	// b's link resolution goes away (the link now dangles) and a's link to b is also gone from the resolutions, but
	// only b is dirty: a's old edge to b stays, b's edge to a is removed.
	f.h.SeedResolutions(f.b.Content)
	f.h.SeedResolutions(f.a.Content, store.LinkResolution{Link: store.LinkKey{Ordinal: 2}, Status: store.LinkMissingFile})
	f.run(t, derive.NewDirtySet([]core.DocUID{f.b.UID}, nil))
	es := f.edges(t)
	if len(es) != before-1 {
		t.Fatalf("edges = %d, want %d: %v", len(es), before-1, keys(es))
	}
	for _, k := range keys(es) {
		if k.src == f.b.UID.String() {
			t.Errorf("b still has an outbound edge: %v", k)
		}
	}

	// Now a is dirty too: its edges follow its (now almost empty) resolutions.
	f.run(t, derive.NewDirtySet([]core.DocUID{f.a.UID}, nil))
	for _, k := range keys(f.edges(t)) {
		if k.src == f.a.UID.String() {
			t.Errorf("a still has an outbound edge: %v", k)
		}
	}
	if got := keys(f.edges(t)); len(got) != 1 || got[0].src != f.c.UID.String() {
		t.Errorf("remaining edges = %v, want only c's", got)
	}
}

func TestRefsNeedsStores(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	spec := refsEngine(t).Spec()
	env := h.EnvFor(&spec)
	env.Graph = nil
	if err := refsEngine(t).Run(t.Context(), env); err == nil {
		t.Error("Run without a Graph store succeeded")
	}
}
