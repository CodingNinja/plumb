package adr_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/adapters/adr"
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/markdown"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/testsupport"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

func repoPath(tb testing.TB, p string) core.RepoPath {
	tb.Helper()
	rp, err := core.ParseRepoPath(p)
	if err != nil {
		tb.Fatal(err)
	}
	return rp
}

func extract(tb testing.TB, path string, src []byte) contract.Output {
	tb.Helper()
	out, err := (adr.Adapter{}).Extract(context.Background(), contract.Input{
		Path: repoPath(tb, path), Bytes: src, Sniff: contract.SniffOf(src),
	})
	if err != nil {
		tb.Fatalf("%s: %v", path, err)
	}
	return out
}

func TestIdentity(t *testing.T) {
	a := adr.Adapter{}
	if a.ID() != contract.ADR || a.Version() != adr.Version {
		t.Errorf("id %q version %d", a.ID(), a.Version())
	}
	if e := a.Embedded(); len(e) != 1 || e[0].Version != markdown.Version {
		t.Errorf("embedded %v: must track markdown.Version", e)
	}
}

func TestMatch(t *testing.T) {
	adrHead := []byte("# ADR-0001: Title\n\nStatus: Accepted\n")
	cases := []struct {
		path  string
		sniff []byte
		score int
		ok    bool
	}{
		{"docs/adr/0001-x.md", nil, adr.DirScore, true},
		{"docs/decisions/anything.md", nil, adr.DirScore, true},
		{"architecture/decisions/README.md", nil, adr.DirScore, true},
		{"adr/0001-x.md", nil, adr.DirScore, true},
		{"packages/api/docs/adr/0002-y.markdown", nil, adr.DirScore, true},
		{"docs/adr/diagram.png", nil, 0, false},
		{"docs/adr/page.mdx", nil, 0, false},
		{"notes/ADR-12-use-x.md", adrHead, adr.NameScore, true},
		{"notes/0004-use-x.md", []byte("# 4. Use X\n"), adr.NameScore, true},
		{"notes/0004-use-x.md", []byte("# Weekly notes\n"), 0, false},
		{"notes/ADR-12-use-x.md", []byte("# Plain\n"), 0, false},
		{"README.md", adrHead, 0, false},
		{"docs/guide.md", adrHead, 0, false},
	}
	for _, c := range cases {
		score, ok := (adr.Adapter{}).Match(repoPath(t, c.path), c.sniff)
		if score != c.score || ok != c.ok {
			t.Errorf("Match(%s) = %d, %v; want %d, %v", c.path, score, ok, c.score, c.ok)
		}
	}
	if s, _ := (adr.Adapter{}).Match(repoPath(t, "docs/adr/0001-x.md"), nil); s <= markdown.MatchScore {
		t.Errorf("score %d must outbid markdown %d", s, markdown.MatchScore)
	}
}

type goldenOf struct {
	MinHashSHA256 string          `json:"minhash_sha256"`
	Output        contract.Output `json:"output"`
}

var goldens = map[string]string{
	"0005-use-event-sourcing.md": "docs/adr/0005-use-event-sourcing.md",
	"0012-use-postgresql.md":     "docs/decisions/0012-use-postgresql.md",
	"ADR-0003-use-rest.md":       "docs/adr/ADR-0003-use-rest.md",
}

func TestGolden(t *testing.T) {
	for name, path := range goldens {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // testdata
			if err != nil {
				t.Fatal(err)
			}
			out := extract(t, path, src)
			g := goldenOf{Output: out}
			if len(out.Content.MinHash) > 0 {
				h := sha256.New()
				for _, v := range out.Content.MinHash {
					h.Write(binary.LittleEndian.AppendUint32(nil, v))
				}
				g.MinHashSHA256 = hex.EncodeToString(h.Sum(nil))
				g.Output.Content.MinHash = nil
			}
			data, err := json.Marshal(g, json.Deterministic(true), jsontext.WithIndent("  "))
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, '\n')
			gp := filepath.Join("testdata", name+".golden.json")
			if *update {
				if err := os.WriteFile(gp, data, 0o600); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(gp) //nolint:gosec // testdata
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(want, data) {
				t.Errorf("%s differs from the golden; run go test -update and review the diff", gp)
			}
			again, err1 := json.Marshal(extract(t, path, src), json.Deterministic(true))
			first, err2 := json.Marshal(out, json.Deterministic(true))
			if err1 != nil || err2 != nil || !bytes.Equal(first, again) {
				t.Error("two extractions differ")
			}
		})
	}
}

// TestDecisions checks the extracted fields of the three layouts directly.
func TestDecisions(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // testdata
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	n := extract(t, goldens["0005-use-event-sourcing.md"], read("0005-use-event-sourcing.md"))
	if len(n.Decisions) != 1 {
		t.Fatalf("nygard: %d decisions", len(n.Decisions))
	}
	d := n.Decisions[0]
	if d.Key != "adr:0005" || d.Title != "Use event sourcing for the order service" || d.Status != contract.DecisionAccepted ||
		!d.DecidedAt.Equal(time.Date(2024, 3, 14, 0, 0, 0, 0, time.UTC)) || d.SourceKind != contract.DecisionFromADR ||
		d.Basis != "observed" || d.Context == "" || d.DecisionText == "" || d.Consequences == "" {
		t.Errorf("nygard decision: %+v", d)
	}

	m := extract(t, goldens["0012-use-postgresql.md"], read("0012-use-postgresql.md"))
	d = m.Decisions[0]
	if d.Key != "adr:0012" || d.Status != contract.DecisionAccepted || d.Question == "" || d.RationaleQuote == "" {
		t.Errorf("madr decision: %+v", d)
	}
	got := map[string]contract.DecisionOption{}
	for _, o := range d.Options {
		got[o.Title] = o
	}
	if len(d.Options) != 3 || got["PostgreSQL"].Outcome != contract.OptionChosen || got["MySQL"].Outcome != contract.OptionRejected ||
		got["MongoDB"].Outcome != contract.OptionRejected {
		t.Errorf("madr options: %+v", d.Options)
	}
	if p := got["PostgreSQL"]; p.Pros != "mature transactions\nJSONB columns" || p.Cons != "tuning needs expertise" || p.Reason == "" {
		t.Errorf("madr pros and cons: %+v", p)
	}

	s := extract(t, goldens["ADR-0003-use-rest.md"], read("ADR-0003-use-rest.md"))
	d = s.Decisions[0]
	if d.Key != "adr:0003" || d.Status != contract.DecisionSuperseded || d.SupersededByKey != "adr:0009" ||
		!d.DecidedAt.Equal(time.Date(2022, 1, 5, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("superseded decision: %+v", d)
	}
	var edges []string
	for _, e := range s.Edges {
		if e.Type != contract.EdgeSupersedes || e.Src.Kind != contract.NodeDecision {
			t.Errorf("unexpected edge %+v", e)
		}
		edges = append(edges, e.Src.ID+">"+e.Dst.ID)
	}
	want := []string{"adr:0003>adr:0001", "adr:0003>adr:0002", "adr:0009>adr:0003"}
	if !slices.Equal(edges, want) {
		t.Errorf("edges %v, want %v", edges, want)
	}
}

// TestNoDecisionWithoutNumber: since fp-20 a file without a number is a
// decision keyed by its file stem, unless it is a README, index or template
// (numbered or not), which gets the markdown Output only.
func TestNoDecisionWithoutNumber(t *testing.T) {
	src := []byte("# Architecture decisions\n\n## Status\n\nAccepted\n")
	for _, p := range []string{"docs/adr/README.md", "docs/adr/template.md", "docs/adr/index.md", "docs/adr/0000-adr-template.md", "decisions/README.md"} {
		out := extract(t, p, src)
		if len(out.Decisions) != 0 || len(out.Edges) != 0 {
			t.Errorf("%s: %+v", p, out.Decisions)
		}
	}
	out := extract(t, "docs/adr/use-x.md", src)
	if len(out.Decisions) != 1 || out.Decisions[0].Key != "decision:use-x" || out.Decisions[0].Status != contract.DecisionAccepted {
		t.Errorf("unnumbered ADR: %+v", out.Decisions)
	}
}

func TestStatusWords(t *testing.T) {
	cases := map[string]contract.DecisionStatus{
		"Accepted": contract.DecisionAccepted, "**Proposed**": contract.DecisionProposed, "Rejected": contract.DecisionRejected,
		"Deprecated": contract.DecisionUnknown, "Deferred": contract.DecisionDeferred, "Reverted": contract.DecisionReverted,
		"Superseded by [ADR-0004](0004-x.md)": contract.DecisionSuperseded, "Draft": contract.DecisionProposed, "": contract.DecisionUnknown,
	}
	for word, want := range cases {
		out := extract(t, "docs/adr/0001-x.md", []byte("# ADR-0001: X\n\nStatus: "+word+"\n"))
		if got := out.Decisions[0].Status; got != want {
			t.Errorf("status %q = %s, want %s", word, got, want)
		}
	}
}

func TestOpaqueContent(t *testing.T) {
	src := []byte("version https://git-lfs.github.com/spec/v1\noid sha256:" + string(bytes.Repeat([]byte("a"), 64)) + "\nsize 12\n")
	out := extract(t, "docs/adr/0001-x.md", src)
	if len(out.Decisions) != 0 || !out.Content.IsLFSPointer {
		t.Errorf("LFS pointer: %+v", out.Content)
	}
}

// TestTelltaleADRChain extracts the ADR chain of the telltale fixture repo
// (expectations.json scenario adrChain).
func TestTelltaleADRChain(t *testing.T) {
	root := testsupport.Fixture(t, "small", "telltale")
	byKey := map[string]contract.DecisionRecord{}
	var edges []string
	err := fs.WalkDir(os.DirFS(root), "docs/decisions", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		src, err := os.ReadFile(filepath.Join(root, p)) //nolint:gosec // fixture walk
		if err != nil {
			return err
		}
		if _, ok := (adr.Adapter{}).Match(repoPath(t, p), contract.SniffOf(src)); !ok {
			t.Errorf("%s not matched", p)
		}
		out := extract(t, p, src)
		for _, d := range out.Decisions {
			byKey[d.Key] = d
		}
		for _, e := range out.Edges {
			edges = append(edges, e.Src.ID+">"+e.Dst.ID)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]contract.DecisionStatus{
		"adr:0001": contract.DecisionSuperseded, "adr:0004": contract.DecisionAccepted,
		"adr:0007": contract.DecisionRejected, "adr:0012": contract.DecisionAccepted,
	}
	for k, want := range status {
		if byKey[k].Status != want {
			t.Errorf("%s status %q, want %q", k, byKey[k].Status, want)
		}
	}
	if byKey["adr:0001"].SupersededByKey != "adr:0004" {
		t.Errorf("adr:0001 superseded by %q", byKey["adr:0001"].SupersededByKey)
	}
	slices.Sort(edges)
	if want := []string{"adr:0004>adr:0001", "adr:0004>adr:0001"}; !slices.Equal(edges, want) {
		t.Errorf("edges %v, want %v", edges, want)
	}
	var outcomes []contract.OptionOutcome
	for _, o := range byKey["adr:0007"].Options {
		outcomes = append(outcomes, o.Outcome)
	}
	if want := []contract.OptionOutcome{contract.OptionRejected, contract.OptionRejected, contract.OptionChosen}; !slices.Equal(outcomes, want) {
		t.Errorf("adr:0007 options %+v", byKey["adr:0007"].Options)
	}
	if o := byKey["adr:0007"].Options[0]; o.Reason != "single-box deploy, no ops budget." {
		t.Errorf("adr:0007 first option %+v", o)
	}
	if len(byKey["adr:0012"].Options) != 2 {
		t.Errorf("adr:0012 options %+v", byKey["adr:0012"].Options)
	}
}
