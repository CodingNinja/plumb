package registry_test

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/registry"
	"plumb.app/backend/internal/core"
)

func TestBuiltinsSortedUniqueVersioned(t *testing.T) {
	list := registry.Builtins()
	var ids []string
	for _, a := range list {
		ids = append(ids, string(a.ID()))
		if a.Version() < 1 {
			t.Errorf("%s: version %d", a.ID(), a.Version())
		}
	}
	if !slices.IsSorted(ids) {
		t.Errorf("ids not sorted: %v", ids)
	}
	if len(slices.Compact(slices.Clone(ids))) != len(ids) {
		t.Errorf("ids not unique: %v", ids)
	}
	want := []string{"adr", "agent-instructions", "commit-messages", "config", "manifest", "markdown", "mermaid", "openapi", "source", "tests"}
	if !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v", ids, want)
	}
}

func TestBuiltinRegistryManifest(t *testing.T) {
	r, err := registry.NewBuiltin()
	if err != nil {
		t.Fatal(err)
	}
	m := r.Manifest()
	if len(m) != len(registry.Builtins()) {
		t.Fatalf("manifest has %d lines for %d adapters", len(m), len(registry.Builtins()))
	}
	for i, a := range r.Adapters() {
		if !strings.HasPrefix(m[i], string(a.ID())+"@") {
			t.Errorf("manifest line %d = %q, adapter %s", i, m[i], a.ID())
		}
	}
}

func TestBuiltinSelect(t *testing.T) {
	r, err := registry.NewBuiltin()
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]contract.ID{
		"README.md":                         contract.Markdown,
		"docs/guide.md":                     contract.Markdown,
		"CLAUDE.md":                         contract.AgentInstructions,
		"package.json":                      contract.Manifest,
		"go.mod":                            contract.Manifest,
		"config/app.yaml":                   contract.Config,
		"design/flow.mmd":                   contract.Mermaid,
		"Sources/Engine/Trim.swift":         contract.Source,
		"Tests/EngineTests/TrimTests.swift": contract.Tests,
		".plumb/commits/0123456789abcdef0123456789abcdef01234567": contract.CommitMessages,
	}
	for path, want := range cases {
		p, err := core.ParseRepoPath(path)
		if err != nil {
			t.Fatal(err)
		}
		a, ok := r.Select(p, nil)
		if !ok || a.ID() != want {
			got := contract.ID("")
			if ok {
				got = a.ID()
			}
			t.Errorf("Select(%s) = %q, want %q", path, got, want)
		}
	}
	p, _ := core.ParseRepoPath("image.png")
	if a, ok := r.Select(p, nil); ok {
		t.Errorf("Select(image.png) = %s, want none", a.ID())
	}
}
