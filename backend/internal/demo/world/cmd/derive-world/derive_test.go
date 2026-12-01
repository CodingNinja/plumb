package main

import (
	"bytes"
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/demo/world"
)

const committedDemo = "../../../../../../fixtures-demo"

// findFixtures locates fixtures/entropy-small: PLUMB_FIXTURES, the repository root, or the main checkout when
// running in a linked worktree. A missing fixture skips the test with the reason, or fails it when
// PLUMB_REQUIRE_FIXTURES=1.
func findFixtures(t *testing.T) string {
	t.Helper()
	candidates := []string{}
	if p := os.Getenv("PLUMB_FIXTURES"); p != "" {
		candidates = append(candidates, p)
	}
	candidates = append(candidates, filepath.Join(committedDemo, "..", "fixtures", "entropy-small"))
	if gitFile, err := os.ReadFile(filepath.Join(committedDemo, "..", ".git")); err == nil {
		// A linked worktree: ".git" is a file "gitdir: <main>/.git/worktrees/<name>".
		if dir, ok := strings.CutPrefix(strings.TrimSpace(string(gitFile)), "gitdir: "); ok {
			if i := strings.Index(dir, "/.git/worktrees/"); i > 0 {
				candidates = append(candidates, filepath.Join(dir[:i], "fixtures", "entropy-small"))
			}
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "expectations.json")); err == nil { //nolint:gosec // G703: the candidates are a developer-set env path and fixed repository paths
			return c
		}
	}
	msg := "fixtures/entropy-small is missing: run `make fixtures` (or set PLUMB_FIXTURES)"
	if os.Getenv("PLUMB_REQUIRE_FIXTURES") == "1" {
		t.Fatal(msg)
	}
	t.Skip(msg)
	return ""
}

var (
	deriveOnce  sync.Once
	derivedData map[string][]byte
	derivedErr  error
)

// derivedFiles derives once per test process; the derivation takes a couple of seconds.
func derivedFiles(t *testing.T) (string, map[string][]byte) {
	t.Helper()
	fixtures := findFixtures(t)
	deriveOnce.Do(func() { derivedData, derivedErr = derive(context.Background(), fixtures) })
	if derivedErr != nil {
		t.Fatal(derivedErr)
	}
	return fixtures, derivedData
}

func TestDeriveMatchesCommittedFiles(t *testing.T) {
	fixtures, files := derivedFiles(t)
	// Derive into a temp dir and compare byte for byte with the committed files, both ways.
	tmp := t.TempDir()
	if err := writeTree(tmp, files); err != nil {
		t.Fatal(err)
	}
	if diff, err := firstDifference(committedDemo, files); err != nil || diff != "" {
		t.Fatalf("committed fixtures-demo differs from a fresh derivation: %q, %v (run make demo-data)", diff, err)
	}
	var out bytes.Buffer
	if err := run(context.Background(), fixtures, tmp, true, &out); err != nil || !strings.Contains(out.String(), "fixtures-demo is current") {
		t.Fatalf("-check on the fresh tree: %q, %v", out.String(), err)
	}
	// -check names the first differing file.
	if err := os.WriteFile(filepath.Join(tmp, "world", "claims.json"), []byte("[]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	err := run(context.Background(), fixtures, tmp, true, &out)
	if err == nil || !strings.Contains(err.Error(), "world/claims.json") {
		t.Errorf("-check after editing claims.json = %v, want it to name world/claims.json", err)
	}
}

func TestDeriveNeverUsesTheWallClock(t *testing.T) {
	_, files := derivedFiles(t)
	if !bytes.Contains(files["manifest.json"], []byte(`"as_of": "2026-10-23T09:00:00Z"`)) {
		t.Errorf("manifest as_of is not 09:00 UTC on the day after the fixture HEAD commit:\n%s", files["manifest.json"])
	}
	for name, data := range files {
		if strings.HasSuffix(name, ".json") && bytes.Contains(data, []byte(time.Now().UTC().Format("2006-01-02"))) && !bytes.Contains(files["manifest.json"], []byte(time.Now().UTC().Format("2006-01-02"))) {
			t.Errorf("%s mentions today's wall-clock date", name)
		}
	}
}

func TestGitIsReadOnly(t *testing.T) {
	g := gitRepo{dir: t.TempDir()}
	for _, args := range [][]string{{"commit", "-m", "x"}, {"fetch"}, {"worktree", "add", "x"}, {"config", "a.b", "c"}, {"gc"}, {}} {
		if _, err := g.run(context.Background(), args...); err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("git %v: err = %v, want it refused", args, err)
		}
	}
}

func TestFreshnessArithmetic(t *testing.T) {
	asOf := time.Date(2026, 10, 23, 9, 0, 0, 0, time.UTC)
	in := freshnessInput{
		intent: "architecture", baseline: asOf.AddDate(0, 0, -21), baselineKind: "last_change", asOf: asOf,
		directChurn: []float64{1, 1, 0}, missingDirect: 2, brokenLinks: 1, related: 1, hasLinks: true,
	}
	f := computeFreshness(&in)
	var sum float64
	for _, c := range f.Contributions {
		sum += c.Points
	}
	if want := int(math.Round(100 - sum)); f.Score != want {
		t.Errorf("score %d, contributions give %d", f.Score, want)
	}
	if f.Band != world.BandStale {
		t.Errorf("band = %s, want stale for score %d", f.Band, f.Score)
	}
	if got := computeFreshness(&freshnessInput{asOf: asOf, baseline: asOf}).Band; got != world.BandUnknown {
		t.Errorf("no dependencies and no links: band = %s, want unknown", got)
	}
	if got := computeFreshness(&freshnessInput{asOf: asOf, baseline: asOf, exempt: "x"}).Band; got != world.BandExempt {
		t.Errorf("exempt: band = %s", got)
	}
}

func TestMarkdownHelpers(t *testing.T) {
	d := parseDoc("---\ntitle: T\ntags: [a, b]\n---\n# H\n\n## Same\n## Same\n- [x] done\n- [ ] open\nSee [x](a.md#same) and `src/a.swift` and `tick()`.\n")
	if d.Title != "T" || d.Tasks.Done != 1 || d.Tasks.Total != 2 || !d.Anchors["same-1"] || len(d.Links) != 1 || len(d.Mentions) != 2 {
		t.Errorf("parseDoc = title %q tasks %+v anchors %v links %d mentions %d", d.Title, d.Tasks, d.Anchors, len(d.Links), len(d.Mentions))
	}
	if got := slug("Calibrating the sensor offsets (v2)!"); got != "calibrating-the-sensor-offsets-v2" {
		t.Errorf("slug = %q", got)
	}
	if p, ok := resolveRelative("docs/a/b.md", "../c.md"); !ok || p != "docs/c.md" {
		t.Errorf("resolveRelative = %q, %v", p, ok)
	}
	if _, ok := resolveRelative("a.md", "../../x.md"); ok {
		t.Error("a path that escapes the root must not resolve")
	}
	first, again, other := docID("r_1", "a.md"), docID("r_1", "a.md"), docID("r_2", "a.md")
	if first != again || first == other || len(first) != 14 || !strings.HasPrefix(first, "d_") {
		t.Errorf("doc ids must be d_ + 12 hex, stable per (repo, first path) and different across repos: %s %s %s", first, again, other)
	}
}

func TestCardTextHasNoCodes(t *testing.T) {
	if got := intentPhrase("other"); got != "a general note" {
		t.Fatalf("intentPhrase(other) = %q", got)
	}
	for _, s := range []string{"missing_file", "missing_anchor", "missing_symbol", "missing_command"} {
		if p := linkProblem(s); strings.Contains(p, "_") {
			t.Fatalf("linkProblem(%s) = %q shows a code", s, p)
		}
	}
}
