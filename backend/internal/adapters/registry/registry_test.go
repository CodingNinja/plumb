package registry_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/markdown"
	adaptermermaid "plumb.app/backend/internal/adapters/mermaid"
	"plumb.app/backend/internal/adapters/registry"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// fake matches paths with a suffix at a fixed score.
type fake struct {
	id      contract.ID
	version int
	suffix  string
	score   int
}

func (f fake) ID() contract.ID { return f.id }
func (f fake) Version() int    { return f.version }
func (f fake) Match(p core.RepoPath, _ contract.Sniff) (int, bool) {
	return f.score, strings.HasSuffix(p.String(), f.suffix)
}

func (f fake) Extract(context.Context, contract.Input) (contract.Output, error) {
	return contract.Output{}, nil
}

func rp(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSelectHighestScoreWins(t *testing.T) {
	r, err := registry.New(
		markdown.Adapter{},
		fake{id: "agent-instructions", version: 1, suffix: "CLAUDE.md", score: 90},
		adaptermermaid.Adapter{},
	)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]contract.ID{
		"docs/a.md":       contract.Markdown,
		"CLAUDE.md":       contract.AgentInstructions,
		"flows/x.mmd":     contract.Mermaid,
		"docs/a.mdx":      contract.Markdown,
		"a/CLAUDE.md":     contract.AgentInstructions,
		"README.MARKDOWN": contract.Markdown,
	} {
		a, ok := r.Select(rp(t, path), nil)
		if !ok || a.ID() != want {
			t.Errorf("Select(%q) = %v, %v; want %s", path, a, ok, want)
		}
	}
	if a, ok := r.Select(rp(t, "main.go"), nil); ok || a != nil {
		t.Errorf("Select(main.go) = %v, %v; want none", a, ok)
	}
}

func TestTieBreakIsIndependentOfRegistrationOrder(t *testing.T) {
	adapters := []contract.Adapter{
		fake{id: "zeta", version: 1, suffix: ".md", score: 50},
		fake{id: "alpha", version: 1, suffix: ".md", score: 50},
		fake{id: "mid", version: 1, suffix: ".md", score: 50},
		fake{id: "low", version: 1, suffix: ".md", score: 5},
	}
	perms := [][]int{{0, 1, 2, 3}, {3, 2, 1, 0}, {1, 3, 0, 2}, {2, 0, 3, 1}}
	for _, perm := range perms {
		var in []contract.Adapter
		for _, i := range perm {
			in = append(in, adapters[i])
		}
		r, err := registry.New(in...)
		if err != nil {
			t.Fatal(err)
		}
		a, ok := r.Select(rp(t, "a.md"), nil)
		if !ok || a.ID() != "alpha" {
			t.Errorf("order %v: Select = %v, %v; want alpha (smallest id among equal scores)", perm, a, ok)
		}
	}
}

func TestNewRejectsBadAdapters(t *testing.T) {
	cases := map[string][]contract.Adapter{
		"duplicate id": {fake{id: "a", version: 1}, fake{id: "a", version: 2}},
		"bad id":       {fake{id: "Bad_ID", version: 1}},
		"zero version": {fake{id: "a", version: 0}},
		"nil":          {nil},
	}
	for name, in := range cases {
		if _, err := registry.New(in...); !errors.Is(err, doc.ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
	if r, err := registry.New(); err != nil {
		t.Error(err)
	} else if _, ok := r.Select(rp(t, "a.md"), nil); ok {
		t.Error("an empty registry matches nothing")
	}
}

func TestSniffIsCapped(t *testing.T) {
	var seen int
	r, _ := registry.New(sniffProbe{seen: &seen})
	r.Select(rp(t, "a.md"), make(contract.Sniff, 3*contract.SniffLen))
	if seen != contract.SniffLen {
		t.Errorf("Match saw %d bytes, want %d", seen, contract.SniffLen)
	}
}

type sniffProbe struct{ seen *int }

func (sniffProbe) ID() contract.ID { return "probe" }
func (sniffProbe) Version() int    { return 1 }
func (s sniffProbe) Match(_ core.RepoPath, sn contract.Sniff) (int, bool) {
	*s.seen = len(sn)
	return 1, true
}

func (sniffProbe) Extract(context.Context, contract.Input) (contract.Output, error) {
	return contract.Output{}, nil
}

func TestGetAndAdaptersAreSorted(t *testing.T) {
	r, _ := registry.New(fake{id: "b", version: 1}, fake{id: "a", version: 1})
	var ids []contract.ID
	for _, a := range r.Adapters() {
		ids = append(ids, a.ID())
	}
	if !slices.Equal(ids, []contract.ID{"a", "b"}) {
		t.Errorf("ids %v", ids)
	}
	if a, ok := r.Get("b"); !ok || a.ID() != "b" {
		t.Error("Get(b)")
	}
	if _, ok := r.Get("zzz"); ok {
		t.Error("Get(zzz)")
	}
}

// TestManifestGolden pins "id@version [embedded refs]". A change to an
// embedded extractor must come with an adapter version bump and a new line here.
func TestManifestGolden(t *testing.T) {
	r, err := registry.New(adaptermermaid.Adapter{}, markdown.Adapter{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"markdown@2 [mermaid@1, rule:checkable-sentence@1]",
		"mermaid@1",
	}
	if got := r.Manifest(); !slices.Equal(got, want) {
		t.Errorf("manifest = %q\nwant %q", got, want)
	}
}
