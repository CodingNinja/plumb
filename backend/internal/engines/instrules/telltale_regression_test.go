package instrules_test

import (
	"context"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/instrules"
	"plumb.app/backend/internal/engines/linkres"
	"plumb.app/backend/internal/markdown/directives"
	"plumb.app/backend/internal/markdown/parse"
)

// treeOracle is a repository tree of a few file names, for resolving the mentions of a real file.
type treeOracle struct {
	files map[string]bool
	dirs  map[string]bool
}

func newTree(files ...string) *treeOracle {
	o := &treeOracle{files: map[string]bool{}, dirs: map[string]bool{}}
	for _, f := range files {
		o.files[f] = true
		for d := path.Dir(f); d != "."; d = path.Dir(d) {
			o.dirs[d] = true
		}
	}
	return o
}

func (o *treeOracle) InTree(p string) (linkres.Availability, bool) { return linkres.OnDisk, o.files[p] }
func (o *treeOracle) IsDir(p string) bool                          { return o.dirs[strings.TrimRight(p, "/")] }
func (o *treeOracle) CaseFold(string) []string                     { return nil }
func (o *treeOracle) DefaultTreeHasExact(string) bool              { return false }
func (o *treeOracle) IgnoredOnDisk(string) bool                    { return false }
func (o *treeOracle) Anchors(string) (map[string]struct{}, bool)   { return nil, false }
func (o *treeOracle) DocAt(string) string                          { return "" }
func (o *treeOracle) Stems(string) []string                        { return nil }
func (o *treeOracle) RenameSuccessor(string) (string, bool)        { return "", false }
func (o *treeOracle) SymbolsNamed(string) []string                 { return nil }
func (o *treeOracle) Commands() linkres.Commands                   { return linkres.Commands{} }
func (o *treeOracle) PathsEndingWith(s string) []string {
	var out []string
	for f := range o.files {
		if f == s || strings.HasSuffix(f, "/"+s) {
			out = append(out, f)
		}
	}
	return out
}
func (o *treeOracle) DirEndingWith(s string) bool {
	for d := range o.dirs {
		if d == strings.Trim(s, "/") || strings.HasSuffix(d, "/"+strings.Trim(s, "/")) {
			return true
		}
	}
	return false
}

// runFile parses src as a CLAUDE.md, resolves its mentions against tree and evaluates the rules, the way the
// indexer does for one file.
func runFile(t *testing.T, src string, tree *treeOracle) instrules.Input {
	t.Helper()
	res, err := parse.Parse(context.Background(), []byte(src), parse.Options{Path: "CLAUDE.md"})
	if err != nil {
		t.Fatal(err)
	}
	in := instrules.Input{Files: []instrules.File{{Doc: "d", Path: "CLAUDE.md", Lines: strings.Split(src, "\n")}}}
	for _, l := range res.Doc.Links {
		ll := &linkres.Link{Kind: l.Kind, Raw: l.Raw, Destination: l.Destination, TargetPath: l.TargetPath, External: l.IsExternal, FromDocPath: "CLAUDE.md"}
		r := linkres.Resolve(ll, tree)
		if r.Status != linkres.MissingFile {
			continue
		}
		target := l.TargetPath
		if target == "" {
			target = l.Raw
		}
		in.Refs = append(in.Refs, instrules.Ref{Kind: instrules.RefMissing, Doc: "d", Path: "CLAUDE.md", Line: l.Range.StartLine,
			Target: strings.TrimPrefix(target, "/"), Excerpt: l.Raw, RenamedTo: r.RenamedTo})
	}
	for _, d := range directives.Extract(res.Doc.TextBlocks) {
		var toks []instrules.Token
		for _, tk := range d.SubjectTokens {
			toks = append(toks, instrules.Token{Kind: string(tk.Kind), Value: tk.Value, Category: directives.Category(tk)})
		}
		in.Directives = append(in.Directives, instrules.Directive{Doc: "d", Path: "CLAUDE.md", Line: d.Range.StartLine,
			Key: d.NormalisedText, Text: d.Text, Modality: string(d.Modality), Subject: d.Subject, Tokens: toks,
			IsAbsolute: d.IsAbsolute, ScopeGlob: "src/", Origin: instrules.OriginHuman})
	}
	return in
}

// TestTelltaleClaudeMd feeds real paragraphs of a CLAUDE.md that Plumb used to flag 34 times through the parser,
// the link resolver and the rules. Of its references only the two to the deleted examples/ folder are real: the
// others are a project of someone else (canboat), a folder of the owner outside the repository, a stock tool of
// ESP-IDF, a folder that exists below the root, and a file the text says was deleted.
func TestTelltaleClaudeMd(t *testing.T) {
	src, err := os.ReadFile("testdata/telltale_claude_excerpt.md")
	if err != nil {
		t.Fatal(err)
	}
	tree := newTree(
		"CLAUDE.md", "capture/README.md", "capture/c6-sniffer/README.md", "spec/messages/engine.yaml",
		"workbench/telltale_workbench/codegen/py_encode.py", "workbench/telltale_workbench/codegen/py_runtime/runtime.py",
	)
	in := runFile(t, string(src), tree)
	if len(in.Refs) < 8 {
		t.Fatalf("the resolver found only %d unresolved mentions; the fixture no longer exercises the filter: %+v", len(in.Refs), in.Refs)
	}
	// History: the examples/ folder was deleted (the adapter sets Gone from integrity.Deleted). What history never
	// saw is not built yet, never "no longer exists".
	for i := range in.Refs {
		in.Refs[i].Gone = strings.HasPrefix(in.Refs[i].Target, "examples/")
	}
	cs := eval(t, in)
	// Nothing else in it is a plain path of this repository that history never saw.
	if got := byRule(cs, instrules.RuleNotBuiltYet); len(got) != 0 {
		t.Errorf("not built = %+v, want none", got)
	}

	var dead []string
	for _, c := range byRule(cs, instrules.RuleDeadReference) {
		dead = append(dead, c.EvidenceKey)
	}
	slices.Sort(dead)
	want := []string{"examples/canp/engine-report", "examples/n2k/display-gateway/bridge.py"}
	if !slices.Equal(dead, want) {
		t.Errorf("dead references = %v, want %v", dead, want)
	}
	if got := byRule(cs, instrules.RuleConflict); len(got) != 0 {
		t.Errorf("conflicts = %+v, want none", got)
	}
}

// TestMissingFileClaims checks, one mention at a time, when "no longer exists" may be said. Each text is a line of
// an instruction file; the target is what the resolver could not find.
func TestMissingFileClaims(t *testing.T) {
	cases := []struct {
		name, text, target string
		raw                string // the mention as written; "`" + target + "`" when empty
		renamed            string
		claim              bool
	}{
		{"plain path", "Read `docs/guide/setup.md` before you start.", "docs/guide/setup.md", "", "", true},
		{"moved file", "Read `src/legacy/auth.ts` first.", "src/legacy/auth.ts", "", "src/auth.ts", true},
		{"deleted folder named plainly", "`examples/n2k/bridge.py` shows how to open the bridge.", "examples/n2k/bridge.py", "", "", true},
		{"markdown link", "See [the guide](docs/guide/setup.md).", "docs/guide/setup.md", "[the guide](docs/guide/setup.md)", "", true},
		{"wikilink", "See [[setup guide]].", "setup guide", "[[setup guide]]", "", true},
		{"glob", "Use `/dev/cu.*`, never `/dev/tty.*`.", "dev/cu.*", "/dev/cu.*", "", false},
		{"device path", "Open `/dev/cu.usbmodem1101` for the adapter.", "dev/cu.usbmodem1101", "/dev/cu.usbmodem1101", "", false},
		{"tmp path", "Logs go to `/tmp/run/out.log`.", "tmp/run/out.log", "/tmp/run/out.log", "", false},
		{"placeholder angle", "Write the report to `reports/<name>.md`.", "reports/<name>.md", "", "", false},
		{"placeholder dollar", "Run `$HOME/bin/tool.sh`.", "$HOME/bin/tool.sh", "", "", false},
		{"home folder", "Keep keys in `~/keys/dev.pem`.", "~/keys/dev.pem", "", "", false},
		{"url", "Docs at `https://example.com/docs/a.md`.", "https://example.com/docs/a.md", "", "", false},
		{"virtualenv", "Run `workbench/.venv/bin/telltale gen py`.", "workbench/.venv/bin/telltale", "", "", false},
		{"node modules", "The binary is `node_modules/.bin/eslint`.", "node_modules/.bin/eslint", "", "", false},
		{"build output", "Open `build/app/index.html` after the build.", "build/app/index.html", "", "", false},
		{"created at run time", "The run creates `scratch/out/report.json` for you.", "scratch/out/report.json", "", "", false},
		{"written to", "Output is written to `results/summary.md`.", "results/summary.md", "", "", false},
		{"said to be deleted", "The old `tools/capture.sh` was deleted on 2026-11-10 (git history).", "tools/capture.sh", "", "", false},
		{"another project", "The canboat project (github.com/canboat/canboat, `docs/canboat.json`) is the PGN database.", "docs/canboat.json", "", "", false},
		{"owner's own folder", "The decompile is in the owner's analysis directory (`recovery/vvl/NOTES.md`).", "recovery/vvl/NOTES.md", "", "", false},
		{"example only", "Name it like `notes/2026-01-01-topic.md`, e.g. one file per topic.", "notes/2026-01-01-topic.md", "", "", false},
		{"bare tool file", "The stock `export.sh` does not work on this machine.", "export.sh", "", "", false},
		{"bare guide", "Read `STYLE.md` first.", "STYLE.md", "", "", true},
		{"relative from the file", "Run `./scripts/check.sh` first.", "scripts/check.sh", "./scripts/check.sh", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := c.raw
			if raw == "" {
				raw = "`" + c.target + "`"
			}
			// History shows every target here was deleted (Gone), so only the sentence decides.
			in := instrules.Input{
				Files: []instrules.File{{Doc: "d", Path: "CLAUDE.md", Lines: []string{"# Rules", "", c.text}}},
				Refs: []instrules.Ref{{Kind: instrules.RefMissing, Doc: "d", Path: "CLAUDE.md", Line: 3, Target: c.target,
					Excerpt: raw, RenamedTo: c.renamed, Gone: true}},
			}
			got := len(byRule(eval(t, in), instrules.RuleDeadReference)) == 1
			if got != c.claim {
				t.Errorf("claimed = %v, want %v for %q", got, c.claim, c.text)
			}
			// Without history of a deletion or a rename, "no longer exists" is never said (greenfield D2).
			if c.renamed == "" {
				in.Refs[0].Gone = false
				if got := byRule(eval(t, in), instrules.RuleDeadReference); len(got) != 0 {
					t.Errorf("a target history never saw was claimed missing for %q", c.text)
				}
			}
		})
	}
}

// TestConditionIsNotAsked: "Before committing a change under spec/messages/, run X" says when to run X; it does
// not ask for spec/messages/, so another line that rules that folder out is no contradiction.
func TestConditionIsNotAsked(t *testing.T) {
	path := func(v string) instrules.Token { return instrules.Token{Kind: "path", Value: v, Category: "path"} }
	cmd := func(v string) instrules.Token { return instrules.Token{Kind: "command", Value: v, Category: "command"} }
	before := dir("CLAUDE.md", 37, "Before committing a change under spec/messages/, run workbench/.venv/bin/telltale gen py --out scratch; it must exit 0.",
		instrules.ModalityMust, path("spec/messages/"), cmd("workbench/.venv/bin/telltale gen py --out scratch"))
	ban := dir("CLAUDE.md", 274, "Never edit spec/messages/ by hand.", instrules.ModalityMustNot, path("spec/messages/"))
	if got := byRule(eval(t, instrules.Input{Directives: []instrules.Directive{before, ban}}), instrules.RuleConflict); len(got) != 0 {
		t.Errorf("a condition was read as an instruction: %+v", got)
	}
	// The same folder asked for outright still conflicts with the ban.
	asks := dir("CLAUDE.md", 40, "Put the specs in spec/messages/.", instrules.ModalityMust, path("spec/messages/"))
	if got := byRule(eval(t, instrules.Input{Directives: []instrules.Directive{asks, ban}}), instrules.RuleConflict); len(got) != 1 {
		t.Errorf("asking for the folder outright should still conflict, got %+v", got)
	}
	// "When" and "if" clauses are conditions too.
	when := dir("AGENTS.md", 2, "When you touch Combine code, run the reactive tests.", instrules.ModalityMust, tok("reactive", "Combine"))
	banCombine := dir("CLAUDE.md", 5, "Combine is banned.", instrules.ModalityMustNot, tok("reactive", "Combine"))
	if got := byRule(eval(t, instrules.Input{Directives: []instrules.Directive{when, banCombine}}), instrules.RuleConflict); len(got) != 0 {
		t.Errorf("a when-clause was read as an instruction: %+v", got)
	}
}
