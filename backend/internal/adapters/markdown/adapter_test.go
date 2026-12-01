package markdown_test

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
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/markdown"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/text"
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
	out, err := (markdown.Adapter{}).Extract(context.Background(), contract.Input{
		Path: repoPath(tb, path), Bytes: src, Sniff: contract.SniffOf(src),
	})
	if err != nil {
		tb.Fatalf("%s: %v", path, err)
	}
	return out
}

func TestMatch(t *testing.T) {
	for p, want := range map[string]bool{
		"README.md": true, "a/b.markdown": true, "docs/x.MDX": true, "a.Md": true,
		"a.txt": false, "md": false, "a.md.bak": false, "a.mmd": false,
	} {
		score, ok := (markdown.Adapter{}).Match(repoPath(t, p), nil)
		if ok != want || (ok && score != markdown.MatchScore) {
			t.Errorf("Match(%q) = %d, %v; want ok=%v", p, score, ok, want)
		}
	}
	if (markdown.Adapter{}).ID() != contract.Markdown || (markdown.Adapter{}).Version() != 2 {
		t.Error("id or version")
	}
}

// goldenOf is the golden form of an Output: the 128-value MinHash is replaced
// by its digest to keep the files readable.
type goldenOf struct {
	Output        contract.Output `json:"output"`
	MinHashSHA256 string          `json:"minhash_sha256"`
}

func TestGolden(t *testing.T) {
	files, err := filepath.Glob("testdata/*.md*")
	if err != nil || len(files) == 0 {
		t.Fatalf("corpus: %v, %d files", err, len(files))
	}
	for _, f := range files {
		if strings.HasSuffix(f, ".json") {
			continue
		}
		t.Run(filepath.Base(f), func(t *testing.T) {
			src, err := os.ReadFile(f) //nolint:gosec // testdata
			if err != nil {
				t.Fatal(err)
			}
			out := extract(t, "docs/"+filepath.Base(f), src)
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
			gp := f + ".golden.json"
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
			again := extract(t, "docs/"+filepath.Base(f), src)
			if !equalJSON(t, out, again) {
				t.Error("two extractions differ")
			}
		})
	}
}

func equalJSON(t *testing.T, a, b any) bool {
	t.Helper()
	x, err1 := json.Marshal(a, json.Deterministic(true))
	y, err2 := json.Marshal(b, json.Deterministic(true))
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	return bytes.Equal(x, y)
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // testdata
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSemantics(t *testing.T) {
	plan := extract(t, "docs/plan.md", read(t, "plan.md"))
	c := plan.Content
	if c.Title != "Gateway plan" || c.TitleSource != doc.TitleFromFrontmatter || c.Frontmatter == nil {
		t.Errorf("plan title/frontmatter: %q %q", c.Title, c.TitleSource)
	}
	if c.TasksTotal != 3 || c.TasksChecked != 1 {
		t.Errorf("tasks %d/%d, want 1/3", c.TasksChecked, c.TasksTotal)
	}
	if c.Language != "" && c.Language != "en" {
		t.Errorf("language %q", c.Language)
	}
	if len(plan.Claims) == 0 || c.HedgeDensity <= 0 {
		t.Errorf("claims %d, hedge density %v", len(plan.Claims), c.HedgeDensity)
	}
	if len(plan.Extractors) != 1 || plan.Extractors[0].Name != "rule:checkable-sentence" {
		t.Errorf("extractors %v", plan.Extractors)
	}
	if feat(&c, "task_density") != 1 || len(c.MinHash) != 128 || c.NormalizedSHA256 == "" {
		t.Errorf("features/fingerprints: density %v, minhash %d", feat(&c, "task_density"), len(c.MinHash))
	}
	if !slices.IsSortedFunc(c.StructureFeatures, func(a, b contract.Feature) int { return strings.Compare(a.Name, b.Name) }) {
		t.Error("features not sorted")
	}

	adr := extract(t, "docs/adr.md", read(t, "adr.md"))
	if feat(&adr.Content, "adr_headings") != 4 {
		t.Errorf("adr_headings = %v", feat(&adr.Content, "adr_headings"))
	}

	dia := extract(t, "docs/diagram.md", read(t, "diagram.md"))
	if !dia.Content.HasMermaid || feat(&dia.Content, "shell_blocks") != 1 || feat(&dia.Content, "http_endpoints") != 1 {
		t.Errorf("diagram content %+v", dia.Content)
	}
	src := read(t, "diagram.md")
	var nodes []string
	for _, l := range dia.Links {
		if strings.HasPrefix(l.Raw, "diagram:node:") {
			nodes = append(nodes, l.Destination)
			if got := string(src[l.Range.StartByte:l.Range.EndByte]); got != l.Destination {
				t.Errorf("node range covers %q, want %q", got, l.Destination)
			}
		}
	}
	if !slices.Equal(nodes, []string{"A", "B", "C"}) {
		t.Errorf("diagram nodes %v", nodes)
	}
	if !slices.ContainsFunc(dia.Extractors, func(r contract.Ref) bool { return r.Name == "mermaid" }) {
		t.Errorf("extractors %v", dia.Extractors)
	}

	cl := extract(t, "docs/changelog.md", read(t, "changelog.md"))
	if feat(&cl.Content, "version_headings") != 2 || feat(&cl.Content, "offset_table_rows") != 1 || feat(&cl.Content, "hex_literals") != 2 {
		t.Errorf("changelog features %v", cl.Content.StructureFeatures)
	}
	if feat(&cl.Content, "dated_headings") != 2 {
		t.Errorf("dated headings %v", feat(&cl.Content, "dated_headings"))
	}
}

func feat(c *contract.Content, name string) float64 {
	for _, f := range c.StructureFeatures {
		if f.Name == name {
			return f.Value
		}
	}
	return -1
}

func TestGeneratedMarker(t *testing.T) {
	out := extract(t, "docs/api.md", read(t, "generated.md"))
	if out.Content.Generated != doc.GeneratedMarker {
		t.Errorf("generated = %q", out.Content.Generated)
	}
	if len(out.IntentHints) != 1 || out.IntentHints[0].Intent != "generated_reference" {
		t.Errorf("hints %+v", out.IntentHints)
	}
}

func TestLFSPointer(t *testing.T) {
	out := extract(t, "docs/big.md", read(t, "lfs.md"))
	c := out.Content
	if !c.IsLFSPointer || c.ParseStatus != doc.ParseSourceOnly || c.Title != "big" {
		t.Errorf("content %+v", c)
	}
	if len(out.Sections)+len(out.Links)+len(out.Claims) != 0 || c.WordCount != 0 {
		t.Error("an LFS pointer must not be parsed")
	}
	if len(out.IntentHints) != 1 || out.IntentHints[0].Intent != "lfs_pointer" {
		t.Errorf("hints %+v", out.IntentHints)
	}
	// Only the first line decides, and only as a whole line.
	nope := extract(t, "docs/x.md", []byte("version https://git-lfs.github.com/spec/v1x\n# T\n"))
	if nope.Content.IsLFSPointer {
		t.Error("prefix match must not count")
	}
}

func TestSourceOnly(t *testing.T) {
	big := bytes.Repeat([]byte("# Heading\n\nWord word word.\n\n"), text.SourceOnlyThreshold/20)
	if len(big) <= text.SourceOnlyThreshold {
		t.Fatal("test input too small")
	}
	out := extract(t, "docs/huge.md", big)
	c := out.Content
	if c.ParseStatus != doc.ParseSourceOnly || c.IsLFSPointer || c.ByteSize != len(big) || c.NormalizedSHA256 == "" {
		t.Errorf("content %+v", c)
	}
	if len(out.Sections) != 0 || len(out.Claims) != 0 || len(out.IntentHints) != 0 {
		t.Error("a source-only file gets no records")
	}
	exact := bytes.Repeat([]byte("a"), text.SourceOnlyThreshold)
	if got := extract(t, "docs/edge.md", exact).Content.ParseStatus; got == doc.ParseSourceOnly {
		t.Error("a file of exactly 2 MiB is still parsed")
	}
}

func TestNonEnglishGetsStructureOnly(t *testing.T) {
	out := extract(t, "docs/de.md", read(t, "german.md"))
	if out.Content.Language != "de" {
		t.Fatalf("language %q", out.Content.Language)
	}
	if len(out.Claims) != 0 || out.Content.HedgeDensity != 0 || feat(&out.Content, "future_modal_ratio") != 0 {
		t.Error("text rules ran on a German document")
	}
	if len(out.Sections) == 0 || out.Content.Title != "Gateway" {
		t.Error("structural records missing")
	}
}

func TestMDXKeepsJSXOpaque(t *testing.T) {
	out := extract(t, "docs/page.mdx", read(t, "page.mdx"))
	if out.Content.Title != "Dashboard" || out.Content.ParseStatus != doc.ParseComplete {
		t.Errorf("content %+v", out.Content)
	}
	for _, c := range out.Claims {
		if strings.Contains(c.Text, "Chart") || strings.Contains(c.Text, "rows") {
			t.Errorf("JSX leaked into a claim: %q", c.Text)
		}
	}
}

func TestEncodingsKeepOriginalRanges(t *testing.T) {
	src := read(t, "crlf-bom.md")
	out := extract(t, "docs/w.md", src)
	if out.Content.Encoding != doc.EncodingUTF8BOM || out.Content.LineEndings != doc.LineEndingsCRLF {
		t.Errorf("encoding %q, endings %q", out.Content.Encoding, out.Content.LineEndings)
	}
	for _, c := range out.Claims {
		if c.Range.EndByte > len(src) || c.Range.StartByte < 3 {
			t.Errorf("claim range %+v outside the original bytes", c.Range)
		}
	}
}

func TestCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (markdown.Adapter{}).Extract(ctx, contract.Input{Path: repoPath(t, "a.md"), Bytes: []byte("# A\n")}); err == nil {
		t.Error("a cancelled context must fail")
	}
	// An expired deadline during the parse gives a partial result, not an error.
	ctx2, cancel2 := context.WithDeadline(context.Background(), time.Now().Add(time.Hour))
	defer cancel2()
	if _, err := (markdown.Adapter{}).Extract(ctx2, contract.Input{Path: repoPath(t, "a.md"), Bytes: []byte("# A\n")}); err != nil {
		t.Error(err)
	}
}

func TestEmbeddedRefs(t *testing.T) {
	var got []string
	for _, r := range (markdown.Adapter{}).Embedded() {
		got = append(got, r.String())
		if err := r.Validate(); err != nil {
			t.Error(err)
		}
	}
	want := []string{"rule:checkable-sentence@1", "mermaid@1"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("embedded refs %v; bump markdown.Version if an embedded extractor changed, then update this list", got)
	}
}

// TestTelltaleFixtures extracts every Markdown file of the telltale fixture
// repo without an error and checks the invariants of the output.
func TestTelltaleFixtures(t *testing.T) {
	root := testsupport.Fixture(t, "small", "telltale")
	n := 0
	err := fs.WalkDir(os.DirFS(root), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if e.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".md") {
			return nil
		}
		src, err := os.ReadFile(filepath.Join(root, p)) //nolint:gosec // fixture walk
		if err != nil {
			return err
		}
		out := extract(t, p, src)
		n++
		c := out.Content
		if c.Title == "" || c.ByteSize != len(src) || c.NormalizedSHA256 == "" || len(c.MinHash) != 128 {
			t.Errorf("%s: content %+v", p, c)
		}
		for _, cl := range out.Claims {
			if cl.Range.EndByte > len(src) {
				t.Errorf("%s: claim range %+v", p, cl.Range)
			}
		}
		for _, l := range out.Links {
			if l.Range.EndByte > len(src) {
				t.Errorf("%s: link range %+v", p, l.Range)
			}
			if err := l.Kind.Validate(); err != nil {
				t.Errorf("%s: %v", p, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no Markdown files in the telltale fixture")
	}
}
