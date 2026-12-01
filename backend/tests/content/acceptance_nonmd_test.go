package content_test

import (
	"bytes"
	"encoding/json/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/mermaid"
	"plumb.app/backend/internal/testsupport/fixtree"
)

// TestAcceptanceNonMarkdown checks scenario nonMarkdown of telltale: the
// api_op, config_key, diagram-mention and tests-edge records the non-Markdown
// adapters give.
func TestAcceptanceNonMarkdown(t *testing.T) {
	r := builtinRegistry(t)
	tree := fixtree.Open(t, "small", "telltale")
	files := tree.Files(t)
	exp := where(loadExpectations(t, "small").Docs, "nonMarkdown", "telltale")
	if len(exp) == 0 {
		t.Fatal("expectations have no nonMarkdown docs")
	}
	cache := map[string]*extracted{}
	read := func(path string) *extracted {
		if x, ok := cache[path]; ok {
			return x
		}
		x, ok := extract(t, r, tree, files, repoPath(t, path))
		if !ok {
			t.Fatalf("%s: no adapter claims it", path)
		}
		cache[path] = x
		return x
	}

	seen := map[string]int{}
	for _, e := range exp {
		d := detail[struct {
			Kind   string `json:"kind"`
			Node   string `json:"node"`
			Symbol string `json:"symbol"`
			Method string `json:"method"`
			Route  string `json:"route"`
		}](t, e)
		x := read(e.Path)
		seen[d.Kind]++
		switch d.Kind {
		case "api_op":
			if x.Adapter != contract.OpenAPI {
				t.Errorf("%s: read by %s, want openapi", e.Path, x.Adapter)
			}
			name := strings.TrimPrefix(e.Key, "api_op:")
			i := slices.IndexFunc(x.Output.Entities, func(en contract.EntityRecord) bool {
				return en.Kind == contract.EntityAPIOp && en.Key == name
			})
			if i < 0 {
				t.Errorf("%s: no api_op %q", e.Path, name)
				continue
			}
			if got, want := x.Output.Entities[i].Value, strings.ToUpper(d.Method)+" "+d.Route; got != want {
				t.Errorf("%s: api_op %s is %q, want %q", e.Path, name, got, want)
			}
			if err := x.Output.Entities[i].Range.Validate(len(x.Bytes)); err != nil {
				t.Errorf("%s: api_op %s range: %v", e.Path, name, err)
			}
		case "config_key":
			key := strings.TrimPrefix(e.Key, "config_key:")
			if !slices.ContainsFunc(x.Output.Entities, func(en contract.EntityRecord) bool {
				return en.Kind == contract.EntityConfigKey && en.Key == key
			}) {
				t.Errorf("%s: no config_key %q", e.Path, key)
			}
		case "diagram_mention":
			if !slices.ContainsFunc(x.Output.Links, func(l doc.Link) bool {
				return l.Kind == doc.LinkSymbolMention && l.Raw == mermaid.OriginPrefix+"node:"+d.Node && l.Destination == d.Node
			}) {
				t.Errorf("%s: no diagram mention of node %q", e.Path, d.Node)
			}
		case "tests_edge":
			if x.Adapter != contract.Tests {
				t.Errorf("%s: read by %s, want tests", e.Path, x.Adapter)
			}
			if !slices.ContainsFunc(x.Output.Edges, func(ed contract.Edge) bool {
				return ed.Type == contract.EdgeTests && ed.Dst == contract.NodeRef{Kind: contract.NodeSymbol, ID: d.Symbol}
			}) {
				t.Errorf("%s: no TESTS edge to %q", e.Path, d.Symbol)
			}
		default:
			t.Errorf("%s: unknown expectation kind %q", e.Path, d.Kind)
		}
	}
	for _, kind := range []string{"api_op", "config_key", "diagram_mention", "tests_edge"} {
		if seen[kind] == 0 {
			t.Errorf("expectations have no %s entry", kind)
		}
	}
	t.Logf("nonMarkdown expectations checked: %v", seen)
}

// TestAcceptanceManifestFacts checks scenario manifestFacts of telltale: the
// package manager comes from pnpm-lock.yaml and the Node version from .nvmrc.
func TestAcceptanceManifestFacts(t *testing.T) {
	r := builtinRegistry(t)
	tree := fixtree.Open(t, "small", "telltale")
	files := tree.Files(t)

	// The findings of the scenario name the manifest evidence.
	var evidence []*expectation
	for _, e := range where(loadExpectations(t, "small").Findings, "manifestFacts", "telltale") {
		if e.Rule == "instructions.command_mismatch@1" || e.Rule == "consistency.toolchain_mismatch@1" {
			evidence = append(evidence, e)
		}
	}
	if len(evidence) == 0 {
		t.Fatal("expectations have no manifestFacts evidence")
	}
	for _, e := range evidence {
		d := detail[struct {
			Evidence      string `json:"evidence"`
			RepoUses      string `json:"repo_uses"`
			Manifest      string `json:"manifest"`
			ManifestValue string `json:"manifest_value"`
		}](t, e)
		path, key, want := d.Evidence, "package_manager", d.RepoUses
		if d.Manifest != "" {
			path, key, want = d.Manifest, "node.version", d.ManifestValue
		}
		x, ok := extract(t, r, tree, files, repoPath(t, path))
		if !ok || x.Adapter != contract.Manifest {
			t.Errorf("%s: read by %q, want the manifest adapter", path, x.Adapter)
			continue
		}
		i := slices.IndexFunc(x.Output.Facts, func(f contract.Fact) bool { return f.Key == key })
		if i < 0 {
			t.Errorf("%s: no %s fact", path, key)
			continue
		}
		if got := x.Output.Facts[i].Value; got != want {
			t.Errorf("%s: %s = %q, want %q", path, key, got, want)
		}
	}
}

// deterministicTrees are the fixture working trees TestAcceptanceDeterministic
// extracts: telltale and every entropy-edge scenario that is a plain tree.
var deterministicTrees = []struct{ profile, name string }{
	{"small", "telltale"},
	{"edge", "caseOnlyRename"},
	{"edge", "dubiousOwnership"},
	{"edge", "encodings"},
	{"edge", "futureCommits"},
	{"edge", "generatedDocs"},
	{"edge", "hugeDoc"},
	{"edge", "lfsPointers"},
	{"edge", "movedRepo"},
	{"edge", "nestedRepo"},
	{"edge", "nonEnglish"},
}

// TestAcceptanceDeterministic extracts every content of the fixtures twice,
// once serially and once on parallel goroutines, and wants byte-identical JSON.
func TestAcceptanceDeterministic(t *testing.T) {
	r := builtinRegistry(t)
	total := 0
	for _, fx := range deterministicTrees {
		tree := fixtree.Open(t, fx.profile, fx.name)
		files := tree.Files(t)
		contents := make([][]byte, len(files))
		for i, p := range files {
			contents[i] = tree.ReadFile(t, p)
		}
		// run extracts file i and returns its JSON, nil when no adapter claims it.
		run := func(i int) ([]byte, error) {
			x, ok, err := dispatch(r, files[i], contents[i], files)
			if err != nil || !ok {
				return nil, err
			}
			return json.Marshal(x.Output, json.Deterministic(true))
		}
		first := make([][]byte, len(files))
		for i := range files {
			b, err := run(i)
			if err != nil {
				t.Fatalf("%s: %v", fx.name, err)
			}
			first[i] = b
		}
		second := make([][]byte, len(files))
		errs := make([]error, len(files))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		for i := range files {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer func() { <-sem; wg.Done() }()
				second[i], errs[i] = run(i)
			}()
		}
		wg.Wait()
		for i, p := range files {
			switch {
			case errs[i] != nil:
				t.Errorf("%s/%s: parallel run: %v", fx.name, p, errs[i])
			case !bytes.Equal(first[i], second[i]):
				t.Errorf("%s/%s: two extractions differ", fx.name, p)
			case first[i] != nil:
				total++
			}
		}
	}
	t.Logf("contents extracted twice with identical JSON: %d", total)
	if total == 0 {
		t.Fatal("nothing was extracted")
	}
}
