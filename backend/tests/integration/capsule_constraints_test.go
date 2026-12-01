package integration

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// unitsRepoFiles is a small invented repository for the rule: what get_context tells an agent about a path is the
// instruction file's "When X: do Y" rules that name it, and the documents that are about it, never table cells of
// field names, never words an example or a test vector happens to share with a spec.
//
//   - core/units.py: the code the questions are about.
//   - CLAUDE.md: a rule that names core/units.py, and an unrelated one.
//   - docs/contracts/units/README.md: the units contract, names core/units.py.
//   - docs/specs/telemetry.md: an unrelated spec whose table lists field names.
//   - examples/invalid/ and tests/vectors/: files whose words overlap that table.
//   - README.md: an index page that links to every document.
func unitsRepoFiles() map[string]string {
	return map[string]string{
		"core/units.py": "def to_metres(feet):\n    return feet * 0.3048\n",
		"core/clock.py": "def now():\n    return 0\n",
		"CLAUDE.md": "# Rules for agents\n\n" +
			"- **When converting units:** only through `core/units.py`.\n" +
			"- **When writing a migration:** run `scripts/migrate.sh` first and read its output.\n",
		"docs/contracts/units/README.md": "# Units contract\n\nEvery reading is converted to metres. The conversion lives in `core/units.py` and nowhere else.\n",
		"docs/specs/telemetry.md": "# Telemetry record\n\nEach record carries these fields.\n\n" +
			"| field | meaning |\n| --- | --- |\n| station_id | the gauge |\n| depth_reading | the depth |\n| sampled_at | the time |\n| quality_flag | the check result |\n\n" +
			"Fields: station_id, depth_reading, sampled_at, quality_flag.\n",
		"examples/invalid/FAIL-depth-reading.md": "# INVALID example: depth_reading without station_id\n\n" +
			"This record must FAIL: station_id, depth_reading, sampled_at and quality_flag are missing or out of order.\n",
		"tests/vectors/depth_reading.md": "# Test vector\n\nstation_id depth_reading sampled_at quality_flag in the wrong order is rejected.\n",
		"README.md": "# Harbourlog\n\nIndex of everything.\n\n- [Units contract](docs/contracts/units/README.md)\n" +
			"- [Telemetry record](docs/specs/telemetry.md)\n- [Invalid example](examples/invalid/FAIL-depth-reading.md)\n" +
			"- [Test vector](tests/vectors/depth_reading.md)\n- [Rules for agents](CLAUDE.md)\n- the clock lives in `core/clock.py`\n",
	}
}

// unitsOrigin commits unitsRepoFiles to a new repository with master as its default branch.
func unitsOrigin(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	storetest.NoErr(t, err, "EvalSymlinks")
	root := filepath.Join(dir, "harbourlog")
	storetest.NoErr(t, os.MkdirAll(root, 0o750), "MkdirAll")
	gfGit(t, root, "", "init", "-q", "-b", "master")
	gfWriteAll(t, root, unitsRepoFiles())
	gfGit(t, root, "", "add", "-A")
	gfGit(t, root, "2026-10-01T09:00:00Z", "commit", "-q", "-m", "Harbour log")
	return root
}

// knowledgeEnv is a real daemon with the knowledge tools, registered on one folder.
type knowledgeEnv struct {
	d    *daemon.Daemon
	cat  *kit.Catalogue
	root string
}

func openKnowledgeAt(t *testing.T, root string) *knowledgeEnv {
	t.Helper()
	d := daemontest.OpenDaemon(t, daemontest.Config(t, testsupport.DataDir(t)))
	rt, err := d.Register(t.Context(), root)
	storetest.NoErr(t, err, "Register")
	daemontest.WaitIdle(t, rt)
	var contribs []kit.Contribution
	for _, f := range knowledge.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(d, contribs...)
	storetest.NoErr(t, err, "NewCatalogue")
	return &knowledgeEnv{d: d, cat: cat, root: root}
}

func (e *knowledgeEnv) call(t *testing.T, method string, params map[string]any, out any) {
	t.Helper()
	owner, _ := server.LocalOwner("tester")
	raw, err := json.Marshal(params)
	storetest.NoErr(t, err, "marshal")
	res, err := e.cat.Ops()[method](t.Context(), &owner, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	b, err := json.Marshal(res)
	storetest.NoErr(t, err, "marshal result")
	storetest.NoErr(t, json.Unmarshal(b, out), "unmarshal result")
}

func (e *knowledgeEnv) context(t *testing.T, path string) gen.KnowledgeContextResult {
	t.Helper()
	var out gen.KnowledgeContextResult
	e.call(t, gen.MethodKnowledgeGetContext, map[string]any{"repo_path": e.root, "paths": []string{path}, "budget_tokens": 3000}, &out)
	return out
}

func (e *knowledgeEnv) docsFor(t *testing.T, path string) gen.KnowledgeDocsForPathsResult {
	t.Helper()
	var out gen.KnowledgeDocsForPathsResult
	e.call(t, gen.MethodKnowledgeDocsForPaths, map[string]any{"repo_path": e.root, "paths": []string{path}}, &out)
	return out
}

// unitsWantDocs is what docs_for_paths gives for core/units.py in every copy state, in its own order: the
// instruction file that names it and the units README that names it. get_context must not change it.
var unitsWantDocs = []string{"CLAUDE.md", "docs/contracts/units/README.md"}

// unitsStates are the states a person's copy is in, each opened as a folder.
var unitsStates = []struct {
	name string
	open func(t *testing.T) (registered, asked string)
}{
	{"default branch", func(t *testing.T) (string, string) { r := unitsOrigin(t); return r, r }},
	{"one commit ahead of the remote", func(t *testing.T) (string, string) {
		origin := unitsOrigin(t)
		dir, err := filepath.EvalSymlinks(t.TempDir())
		storetest.NoErr(t, err, "EvalSymlinks")
		clone := filepath.Join(dir, "harbourlog")
		gfGit(t, dir, "", "clone", "-q", origin, clone)
		gfWriteAll(t, clone, map[string]string{"docs/notes/local.md": "# Local\n\nA note written on this machine.\n"})
		gfGit(t, clone, "", "add", "-A")
		gfGit(t, clone, "2026-10-03T09:00:00Z", "commit", "-q", "-m", "A local commit")
		return clone, clone
	}},
	{"uncommitted files", func(t *testing.T) (string, string) {
		root := unitsOrigin(t)
		gfWriteAll(t, root, map[string]string{
			"docs/notes/draft.md": "# Draft\n\nA note in progress.\n",
			"core/units.py":       "def to_metres(feet):\n    return feet * 0.3048  # edited, not committed\n",
		})
		return root, root
	}},
	{"linked worktree", func(t *testing.T) (string, string) {
		root := unitsOrigin(t)
		wt := filepath.Join(root, ".worktrees", "work")
		gfGit(t, root, "", "worktree", "add", "-q", "-b", "work", wt)
		return root, wt
	}},
}

// TestCapsuleConstraintsAreTheRulesThatNameThePath holds the rules about what get_context says about a path:
//
//  1. a claim that is only a name or a list of names is not a constraint (nothing of the telemetry table);
//  2. words shared with an example or a test vector are not support, and "line 0" is not a place;
//  3. the constraints that lead are the instruction file's "When X: do Y" rules that name the path, with file and
//     line, and the documents about the path are among the sources;
//  4. a rule of an index page that links to everything is not a constraint of all of it.
//
// It holds in each state a person's copy is in: the default branch itself, one local commit ahead of the remote,
// with uncommitted files, and a linked worktree. docs_for_paths for the same path stays what it was.
func TestCapsuleConstraintsAreTheRulesThatNameThePath(t *testing.T) {
	for _, st := range unitsStates {
		t.Run(st.name, func(t *testing.T) {
			registered, asked := st.open(t)
			e := openKnowledgeAt(t, registered)
			e.root = asked
			md := e.context(t, "core/units.py").Content

			constraints := constraintLines(md)
			if len(constraints) == 0 {
				t.Fatalf("the capsule has no constraints:\n%s", md)
			}
			if first := constraints[0]; !strings.Contains(first, "When converting units") || !strings.Contains(first, "core/units.py") ||
				!strings.Contains(first, "CLAUDE.md:3") {
				t.Errorf("the first constraint should be the CLAUDE.md rule with file and line, got %q in:\n%s", first, md)
			}
			if !strings.Contains(md, "docs/contracts/units/README.md") {
				t.Errorf("the units README is not among the capsule's sources:\n%s", md)
			}
			for _, word := range []string{"station_id", "depth_reading", "sampled_at", "quality_flag", "telemetry.md"} {
				if strings.Contains(md, word) {
					t.Errorf("the capsule carries %q from the unrelated spec:\n%s", word, md)
				}
			}
			for _, dir := range []string{"examples/", "tests/vectors", "FAIL", "INVALID"} {
				if strings.Contains(md, dir) {
					t.Errorf("the capsule points into %q, which is an example or test data:\n%s", dir, md)
				}
			}
			for _, bad := range []string{"line 0", "Line 0", ":0 ", ":0\n", ":0]", ":0)"} {
				if strings.Contains(md, bad) {
					t.Errorf("the capsule has a location at line 0 (%q):\n%s", bad, md)
				}
			}

			var asJSON gen.KnowledgeContextResult
			e.call(t, gen.MethodKnowledgeGetContext, map[string]any{
				"repo_path": e.root, "paths": []string{"core/units.py"}, "budget_tokens": 3000, "format": "json",
			}, &asJSON)
			for _, bad := range []string{`"line":0`, `"line": 0`, "examples/", "tests/vectors", "station_id"} {
				if strings.Contains(asJSON.Content, bad) {
					t.Errorf("the capsule's JSON has %q:\n%s", bad, asJSON.Content)
				}
			}

			var got []string
			docs := e.docsFor(t, "core/units.py")
			for _, it := range docs.Items {
				for _, d := range it.Docs {
					got = append(got, d.Doc.Path)
				}
			}
			if !slices.Equal(got, unitsWantDocs) {
				t.Errorf("docs_for_paths core/units.py = %v, want %v", got, unitsWantDocs)
			}
			if len(docs.Undocumented) != 0 {
				t.Errorf("docs_for_paths calls %v undocumented", docs.Undocumented)
			}
		})
	}
}

// constraintLines are the lines of the capsule's Constraints section, in order.
func constraintLines(md string) []string {
	var out []string
	in := false
	for l := range strings.SplitSeq(md, "\n") {
		switch {
		case strings.HasPrefix(l, "Constraints:"):
			in = true
		case in && strings.HasPrefix(l, "- "):
			out = append(out, l)
		case in:
			return out
		}
	}
	return out
}
