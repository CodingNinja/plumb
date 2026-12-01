package derive

import (
	"context"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
)

type fakeEngine struct{ name string }

func (f fakeEngine) Spec() engine.Spec {
	return engine.Spec{Name: f.name, Version: 1, Layer: engine.L1}
}
func (fakeEngine) Run(context.Context, *Env) error { return nil }

func TestRegistryCatalogueSorted(t *testing.T) {
	var r Registry
	for _, n := range []string{"refs", "dups", "intent", "authority"} {
		r.Register(fakeEngine{n})
	}
	var got []string
	for _, e := range r.Catalogue() {
		got = append(got, e.Spec().Name)
	}
	if want := []string{"authority", "dups", "intent", "refs"}; !slices.Equal(got, want) {
		t.Errorf("Catalogue = %v, want %v", got, want)
	}
}

func TestRegistryRejects(t *testing.T) {
	cases := map[string]func(r *Registry){
		"nil":       func(r *Registry) { r.Register(nil) },
		"no name":   func(r *Registry) { r.Register(fakeEngine{""}) },
		"duplicate": func(r *Registry) { r.Register(fakeEngine{"refs"}); r.Register(fakeEngine{"refs"}) },
	}
	for name, register := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("Register did not panic")
				}
			}()
			register(&Registry{})
		})
	}
}

func TestDirtySet(t *testing.T) {
	a, b := mustDoc(t, "d_aaaaaaaaaaaaaaaaaaaa"), mustDoc(t, "d_bbbbbbbbbbbbbbbbbbbb")
	x, y := mustPath(t, "src/x.go"), mustPath(t, "docs/y.md")
	d := NewDirtySet([]core.DocUID{b, a, b}, []core.RepoPath{x, y, x})
	if d.Full() || !d.HasDoc(a) || !d.HasDoc(b) || !d.HasFile(x) || !d.HasFile(y) {
		t.Error("a listed doc or file is not dirty")
	}
	if c := mustDoc(t, "d_cccccccccccccccccccc"); d.HasDoc(c) || d.HasFile(mustPath(t, "z")) {
		t.Error("an unlisted doc or file is dirty")
	}
	if got := d.Docs(); len(got) != 2 || got[0] != a || got[1] != b {
		t.Errorf("Docs = %v", got)
	}
	if got := d.Files(); len(got) != 2 || got[0] != y || got[1] != x {
		t.Errorf("Files = %v", got)
	}
	var full *DirtySet
	if !full.Full() || !full.HasDoc(a) || !full.HasFile(x) || full.Docs() != nil || full.Files() != nil {
		t.Error("a nil dirty set is not a full run")
	}
}

func mustDoc(t *testing.T, s string) core.DocUID {
	t.Helper()
	u, err := core.ParseDocUID(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func mustPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestFullCatalogueValidates is the DAG check of the production catalogue: a column some engine reads and none
// writes would make every real cold run fail (derive.New refuses it), which the per-engine spec tests with stand-in
// writers cannot see.
func TestFullCatalogueValidates(t *testing.T) {
	var specs []engine.Spec
	for _, e := range Catalogue() {
		specs = append(specs, e.Spec())
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate(Catalogue): %v", err)
	}
}
