package content_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/registry"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/testsupport/fixtree"
)

// extractTimeout is a safety net, not a parse budget: the Markdown parse stops
// on a deterministic work budget (markdown/parse.DefaultBudget), so a slow or
// loaded machine (the race detector, a cold tree-sitter grammar) never changes
// what the suite sees. The hugeDoc fixture's partial_timeout comes from that budget.
const extractTimeout = 2 * time.Minute

// extracted is one file dispatched through the registry.
type extracted struct {
	Path    core.RepoPath
	Bytes   []byte
	Adapter contract.ID
	Output  contract.Output
}

// builtinRegistry is the registry of every built-in adapter.
func builtinRegistry(t testing.TB) *registry.Registry {
	t.Helper()
	r, err := registry.NewBuiltin()
	if err != nil {
		t.Fatalf("built-in registry: %v", err)
	}
	return r
}

// repoPath parses s or fails the test.
func repoPath(t testing.TB, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatalf("repo path %q: %v", s, err)
	}
	return p
}

// dispatch runs the adapter with the highest Match score for p on the original
// bytes b. ok is false when no adapter claims the file. files is the tree's
// file list (the adapters' Context). It does not touch the testing.T, so
// goroutines may call it.
func dispatch(r *registry.Registry, p core.RepoPath, b []byte, files []core.RepoPath) (x *extracted, ok bool, err error) {
	x = &extracted{Path: p, Bytes: b}
	sniff := contract.SniffOf(b)
	a, ok := r.Select(p, sniff)
	if !ok {
		return x, false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), extractTimeout)
	defer cancel()
	out, err := a.Extract(ctx, contract.Input{
		Path:       p,
		ContentOID: core.HashBlob(core.HashSHA1, b),
		Bytes:      b,
		Sniff:      sniff,
		Context:    &contract.Context{Files: files},
	})
	if err != nil {
		return x, true, fmt.Errorf("%s: adapter %s: %w", p, a.ID(), err)
	}
	x.Adapter, x.Output = a.ID(), out
	return x, true, nil
}

// extract reads the file at p of tree and dispatches it through r.
func extract(t testing.TB, r *registry.Registry, tree *fixtree.Tree, files []core.RepoPath, p core.RepoPath) (*extracted, bool) {
	t.Helper()
	x, ok, err := dispatch(r, p, tree.ReadFile(t, p), files)
	if err != nil {
		t.Fatal(err)
	}
	return x, ok
}

// extractTree dispatches every file of the tree, in path order.
func extractTree(t testing.TB, r *registry.Registry, tree *fixtree.Tree) []*extracted {
	t.Helper()
	files := tree.Files(t)
	var out []*extracted
	for _, p := range files {
		if e, ok := extract(t, r, tree, files, p); ok {
			out = append(out, e)
		}
	}
	return out
}

// isMarkdownPath reports whether p is a Markdown file by extension.
func isMarkdownPath(p core.RepoPath) bool {
	s := strings.ToLower(p.String())
	return strings.HasSuffix(s, ".md") || strings.HasSuffix(s, ".markdown") || strings.HasSuffix(s, ".mdx")
}

// expectation is one entry of an expectations.json list.
type expectation struct {
	Scenario string `json:"scenario"`
	Repo     string `json:"repo"`
	Path     string `json:"path"`
	Key      string `json:"key"`
	Rule     string `json:"rule"`
	Metric   string `json:"metric"`
	Value    int64  `json:"value"`
	// Needle and ByteOffset quote the text of a finding and where it starts in the original bytes.
	Needle     string         `json:"needle"`
	ByteOffset int            `json:"byte_offset"`
	Details    jsontext.Value `json:"details"`
}

type expectationFile struct {
	Counts   []*expectation `json:"expected_counts"`
	Docs     []*expectation `json:"expected_docs"`
	Findings []*expectation `json:"expected_findings"`
}

// loadExpectations reads fixtures/entropy-<profile>/expectations.json.
func loadExpectations(t testing.TB, profile string) expectationFile {
	t.Helper()
	var f expectationFile
	if err := json.Unmarshal(fixtree.Expectations(t, profile), &f); err != nil {
		t.Fatalf("expectations.json of %s: %v", profile, err)
	}
	return f
}

// where returns the entries of list for the scenario (and repo, when not "").
func where(list []*expectation, scenario, repo string) []*expectation {
	var out []*expectation
	for _, e := range list {
		if e.Scenario == scenario && (repo == "" || e.Repo == repo) {
			out = append(out, e)
		}
	}
	return out
}

// detail decodes the details object of e.
func detail[T any](t testing.TB, e *expectation) T {
	t.Helper()
	var d T
	if err := json.Unmarshal(e.Details, &d); err != nil {
		t.Fatalf("details of %s %s: %v", e.Scenario, e.Path+e.Key, err)
	}
	return d
}

// sortedKeys returns the keys of m, sorted.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
