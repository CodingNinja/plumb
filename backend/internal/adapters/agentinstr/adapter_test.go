package agentinstr_test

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

	"plumb.app/backend/internal/adapters/agentinstr"
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/markdown"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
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
	out, err := (agentinstr.Adapter{}).Extract(context.Background(), contract.Input{
		Path: repoPath(tb, path), Bytes: src, Sniff: contract.SniffOf(src),
	})
	if err != nil {
		tb.Fatalf("%s: %v", path, err)
	}
	return out
}

// TestConventionsData pins AgentConventions.json: every entry is flagged
// verify, every tool of APP_DESIGN 4.5.10 is present and the file's hash is
// recorded, so a change to the data cannot skip a Version bump.
func TestConventionsData(t *testing.T) {
	c, err := agentinstr.Load()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, tool := range c.Tools {
		ids = append(ids, tool.ID)
		if len(tool.Stack) == 0 || len(tool.Files) == 0 {
			t.Errorf("%s: empty stack or files", tool.ID)
		}
		for _, e := range tool.Files {
			if !e.Verify {
				t.Errorf("%s %s: verify must be true", tool.ID, e.Glob)
			}
		}
	}
	want := []string{"claude-code", "codex", "cursor", "copilot", "gemini", "windsurf", "cline"}
	if !slices.Equal(ids, want) {
		t.Errorf("tools %v, want %v", ids, want)
	}
	raw, err := os.ReadFile("AgentConventions.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	const pinned = "459b05b28dff0244a198e47a2f44b0246526ed27af238109a39b5bc03260b225"
	if got := hex.EncodeToString(sum[:]); got != pinned {
		t.Errorf("AgentConventions.json changed (sha256 %s): bump agentinstr.Version and update this pin", got)
	}
	if n := len(c.Contract().InstructionFiles); n != 12 {
		t.Errorf("contract rows %d, want 12", n)
	}
}

func TestMatch(t *testing.T) {
	cases := map[string]bool{
		"CLAUDE.md": true, "a/b/CLAUDE.md": true, "CLAUDE.local.md": true, "a/CLAUDE.local.md": false,
		".claude/commands/fix.md": true, ".claude/agents/r.md": true, ".claude/commands/a/b.md": false,
		"AGENTS.md": true, "pkg/AGENTS.md": true, ".cursor/rules/a.mdc": true, ".cursor/rules/x/y/a.mdc": true,
		".cursor/rules/a.md": false, ".cursorrules": true, ".github/copilot-instructions.md": true,
		".github/instructions/a.instructions.md": true, ".github/instructions/x/a.instructions.md": true,
		".github/instructions/a.md": false, "GEMINI.md": true, "docs/GEMINI.md": false,
		".windsurfrules": true, ".clinerules": true, "README.md": false, "docs/CLAUDE.txt": false,
	}
	for p, want := range cases {
		score, ok := (agentinstr.Adapter{}).Match(repoPath(t, p), nil)
		if ok != want || (ok && score <= markdown.MatchScore) {
			t.Errorf("Match(%q) = %d, %v; want ok=%v and a score above markdown's", p, score, ok, want)
		}
	}
	if (agentinstr.Adapter{}).ID() != contract.AgentInstructions || (agentinstr.Adapter{}).Version() != 2 {
		t.Error("id or version")
	}
}

func TestEmbedded(t *testing.T) {
	var got []string
	for _, r := range (agentinstr.Adapter{}).Embedded() {
		got = append(got, r.String())
	}
	want := []string{"markdown@2", "instructions.directive@2"}
	if !slices.Equal(got, want) {
		t.Errorf("embedded %v, want %v; bump agentinstr.Version if an embedded extractor changed", got, want)
	}
}

var goldens = map[string]string{
	"CLAUDE.md":               "CLAUDE.md",
	"AGENTS.md":               "services/api/AGENTS.md",
	"swift.mdc":               ".cursor/rules/swift.mdc",
	"always.mdc":              ".cursor/rules/always.mdc",
	"copilot-instructions.md": ".github/copilot-instructions.md",
}

type goldenOf struct {
	Output        contract.Output `json:"output"`
	MinHashSHA256 string          `json:"minhash_sha256"`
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
			again, err := json.Marshal(extract(t, path, src), json.Deterministic(true))
			first, _ := json.Marshal(out, json.Deterministic(true))
			if err != nil || !bytes.Equal(first, again) {
				t.Error("two extractions differ")
			}
		})
	}
}

func TestImports(t *testing.T) {
	src, err := os.ReadFile("testdata/CLAUDE.md")
	if err != nil {
		t.Fatal(err)
	}
	out := extract(t, "CLAUDE.md", src)
	var got []string
	for _, l := range out.Links {
		if l.Kind == doc.LinkImport {
			got = append(got, l.Destination)
			if string(src[l.Range.StartByte:l.Range.EndByte]) != l.Raw {
				t.Errorf("range of %q covers %q", l.Raw, src[l.Range.StartByte:l.Range.EndByte])
			}
		}
	}
	want := []string{"docs/architecture.md", "README.md", "CONTRIBUTING"}
	if !slices.Equal(got, want) {
		t.Errorf("imports %v, want %v", got, want)
	}
	// Codex does not resolve imports: AGENTS.md with the same text has none.
	for _, l := range extract(t, "AGENTS.md", src).Links {
		if l.Kind == doc.LinkImport {
			t.Errorf("AGENTS.md import %q", l.Raw)
		}
	}
}

func TestScopeAndAgents(t *testing.T) {
	cases := []struct {
		path, file, scope string
		agents            []string
	}{
		{"CLAUDE.md", "CLAUDE.md", "**", []string{"claude-code"}},
		{"a/b/AGENTS.md", "AGENTS.md", "a/b/**", []string{"codex"}},
		{".cursor/rules/s.mdc", "swift.mdc", "Sources/**/*.swift,Tests/**/*.swift", []string{"cursor"}},
		{".cursor/rules/a.mdc", "always.mdc", "**", []string{"cursor"}},
		{".github/copilot-instructions.md", "copilot-instructions.md", "**", []string{"copilot"}},
	}
	for _, c := range cases {
		src, err := os.ReadFile(filepath.Join("testdata", c.file))
		if err != nil {
			t.Fatal(err)
		}
		out := extract(t, c.path, src)
		if len(out.Directives) == 0 {
			t.Errorf("%s: no directives", c.path)
		}
		for _, d := range out.Directives {
			if d.ScopeGlob != c.scope || !slices.Equal(d.Agents, c.agents) {
				t.Errorf("%s: directive %q scope %q agents %v", c.path, d.Text, d.ScopeGlob, d.Agents)
			}
		}
		if len(out.Edges) != len(strings.Split(c.scope, ",")) || out.Edges[0].Type != contract.EdgeInstructs || out.Edges[0].Dst.ID != strings.Split(c.scope, ",")[0] {
			t.Errorf("%s: edges %+v", c.path, out.Edges)
		}
	}
}

func TestMDCWithoutScope(t *testing.T) {
	src := []byte("---\ndescription: manual\n---\n\n- Never use globals.\n")
	out := extract(t, ".cursor/rules/m.mdc", src)
	if len(out.Directives) != 1 || out.Directives[0].ScopeGlob != "" || len(out.Edges) != 0 {
		t.Errorf("directives %+v edges %+v", out.Directives, out.Edges)
	}
}

// TestMDCUnquotedStarGlob: Cursor writes "globs: **/*.ts" unquoted, which
// YAML rejects as an alias; the scope is still read.
func TestMDCUnquotedStarGlob(t *testing.T) {
	src := []byte("---\nglobs: **/*.ts\nalwaysApply: false\n---\n\n- Always lint.\n")
	out := extract(t, ".cursor/rules/m.mdc", src)
	if len(out.Directives) != 1 || out.Directives[0].ScopeGlob != "**/*.ts" {
		t.Errorf("%+v (frontmatter error %q)", out.Directives, out.Content.FrontmatterError)
	}
}

func TestMDCQuotedAndListGlobs(t *testing.T) {
	for _, fm := range []string{"globs: \"src/**/*.ts\"", "globs:\n  - src/**/*.ts"} {
		src := []byte("---\n" + fm + "\n---\n\n- Always lint.\n")
		out := extract(t, ".cursor/rules/m.mdc", src)
		if len(out.Directives) != 1 || out.Directives[0].ScopeGlob != "src/**/*.ts" {
			t.Errorf("%q: %+v", fm, out.Directives)
		}
	}
}

func TestOpaqueContent(t *testing.T) {
	src := []byte("version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat("a", 64) + "\nsize 12\n")
	out := extract(t, "CLAUDE.md", src)
	if len(out.Directives) != 0 || !out.Content.IsLFSPointer {
		t.Errorf("LFS pointer: %+v", out.Content)
	}
}

// TestTelltaleFixtures extracts the agent files of the telltale fixture repo.
func TestTelltaleFixtures(t *testing.T) {
	root := testsupport.Fixture(t, "small", "telltale")
	found := map[string]contract.Output{}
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
		if _, ok := (agentinstr.Adapter{}).Match(repoPath(t, p), nil); !ok {
			return nil
		}
		src, err := os.ReadFile(filepath.Join(root, p)) //nolint:gosec // fixture walk
		if err != nil {
			return err
		}
		found[p] = extract(t, p, src)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"CLAUDE.md", "AGENTS.md", ".cursor/rules/architecture.mdc"} {
		out, ok := found[p]
		if !ok {
			t.Fatalf("%s not found in the fixture", p)
		}
		if len(out.Directives) == 0 || len(out.Edges) == 0 {
			t.Errorf("%s: %d directives, %d edges", p, len(out.Directives), len(out.Edges))
		}
		for _, d := range out.Directives {
			if d.Range.EndByte <= d.Range.StartByte || len(d.Agents) == 0 {
				t.Errorf("%s: directive %+v", p, d)
			}
		}
	}
	if got := found[".cursor/rules/architecture.mdc"].Directives[0].ScopeGlob; got != "Sources/**/*.swift" {
		t.Errorf("architecture.mdc scope %q", got)
	}
}
