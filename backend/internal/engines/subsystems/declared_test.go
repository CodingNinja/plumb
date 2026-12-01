package subsystems

import (
	"slices"
	"strings"
	"testing"
)

func byKey(r Result) map[string]Subsystem {
	m := map[string]Subsystem{}
	for _, s := range r.Subsystems {
		m[s.Key] = s
	}
	return m
}

func layoutOfFolders(doc string, fs ...string) []LayoutEntry {
	var out []LayoutEntry
	for i, f := range fs {
		out = append(out, LayoutEntry{Folder: f, Description: "the " + f + " part", Doc: doc, Line: 10 + i})
	}
	return out
}

// A new project: one small tools folder, a layout naming parts that do not exist yet. The layout parts are planned;
// tools stays the directory system it already was; the skip list keeps data and tests out (steps 1, 3, 5).
func TestPlannedFromALayout(t *testing.T) {
	in := &Input{
		Files:  []File{{Path: "tools/check.py", Lines: 40}},
		Paths:  []string{"README.md", "docs/architecture.md", "tools/check.py"},
		Docs:   []Doc{{ID: "d1", Path: "docs/architecture.md"}, {ID: "d2", Path: "README.md"}},
		Layout: layoutOfFolders("docs/architecture.md", "core", "api", "tools", "data", "tests", ".github", "docs"),
	}
	res := Derive(in)
	got := byKey(res)
	if want := []string{"api", "core", "tools"}; !slices.Equal(keys(res), want) {
		t.Fatalf("keys = %v, want %v", keys(res), want)
	}
	for _, k := range []string{"api", "core"} {
		s := got[k]
		if s.Status != StatusPlanned || s.Rule != RuleDeclared || s.Kind != "directory" || s.TitleBasis != "path" ||
			s.Files != 0 || !slices.Equal(s.Roots, []string{k}) {
			t.Errorf("%s = %+v", k, s)
		}
		want := []string{`Listed in the layout in docs/architecture.md: "the ` + k + ` part"`, "No files yet"}
		if !slices.Equal(s.Reasons, want) {
			t.Errorf("%s reasons = %q, want %q", k, s.Reasons, want)
		}
	}
	if got["core"].Title != "Core" {
		t.Errorf("title = %q", got["core"].Title)
	}
	if s := got["tools"]; s.Status == StatusPlanned || s.Rule != RuleDirectory || s.Files != 1 {
		t.Errorf("tools = %+v", s)
	}
}

// Step 2: a folder that is a system root, lies inside one or contains one is left to the existing rules.
func TestDeclaredSkipsExistingSystems(t *testing.T) {
	var fs []File
	fs = append(fs, files("backend/store", 10)...)
	fs = append(fs, files("backend/derive", 10)...)
	fs = append(fs, files("kit", 10)...)
	in := &Input{
		Files:   fs,
		Modules: []ModuleRoot{{Name: "Kit", Dir: "kit", Manifest: "kit/Package.swift"}},
		Layout:  layoutOfFolders("README.md", "backend", "kit", "web"),
		Missing: []Ref{{Doc: "a", Target: "kit/Sources/New/x.swift"}, {Doc: "b", Target: "kit/Sources/New/y.swift"}},
	}
	res := Derive(in)
	if want := []string{"backend-derive", "backend-store", "kit", "web"}; !slices.Equal(keys(res), want) {
		t.Fatalf("keys = %v, want %v", keys(res), want)
	}
	if byKey(res)["web"].Status != StatusPlanned {
		t.Errorf("web = %+v", byKey(res)["web"])
	}
}

// Step 3 and 5 from mentions alone: two documents naming files under a folder declare it; one is not enough; a
// Containers folder counts two segments; a mention that does not look like a path does not count.
func TestPlannedFromMentions(t *testing.T) {
	in := &Input{
		Files: []File{{Path: "main.go", Lines: 5}},
		Docs:  []Doc{{ID: "a", Path: "a.md"}, {ID: "b", Path: "b.md"}},
		Missing: []Ref{
			{Doc: "a", Target: "ingest/noaa.py"}, {Doc: "b", Target: "ingest/bom.py"}, {Doc: "b", Target: "ingest/x.py"},
			{Doc: "a", Target: "web/app.ts"},
			{Doc: "a", Target: "src/engine/run.rs"}, {Doc: "b", Target: "/src/engine/"},
			{Doc: "a", Target: "HTTP/2"}, {Doc: "b", Target: "HTTP/2"},
			{Doc: "a", Target: "data/raw/"}, {Doc: "b", Target: "data/raw/x.csv"},
		},
	}
	res := Derive(in)
	got := byKey(res)
	if want := []string{"ingest", "src-engine"}; !slices.Equal(keys(res), want) {
		t.Fatalf("keys = %v, want %v", keys(res), want)
	}
	if s := got["ingest"]; s.Status != StatusPlanned || !slices.Equal(s.Reasons, []string{"2 documents name files under ingest/", "No files yet"}) {
		t.Errorf("ingest = %+v", s)
	}
	if s := got["src-engine"]; s.Title != "Engine" || !slices.Equal(s.Roots, []string{"src/engine"}) {
		t.Errorf("src/engine = %+v", s)
	}
	// The mentions attach their documents (8b): both documents are direct members of ingest.
	var ingest []string
	for _, m := range res.Members {
		if m.Subsystem == "ingest" {
			ingest = append(ingest, m.Doc)
			if m.Tier != TierDirect {
				t.Errorf("member %+v", m)
			}
		}
	}
	if !slices.Equal(ingest, []string{"a", "b"}) {
		t.Errorf("ingest members = %v", ingest)
	}
}

// Step 4: a layout folder with files is an implemented system even below the size rule, and takes its files out of
// "Other"; a folder only mentions name, with files, is left to the size rules.
func TestDeclaredWithFilesIsImplemented(t *testing.T) {
	var fs []File
	fs = append(fs, files("big", 30)...)
	fs = append(fs, files("ingest", 2)...)
	fs = append(fs, files("misc", 2)...)
	fs = append(fs, files("named", 2)...)
	in := &Input{
		Files:   fs,
		Paths:   []string{"config/settings.yaml"},
		Layout:  layoutOfFolders("docs/architecture.md", "ingest", "config"),
		Missing: []Ref{{Doc: "a", Target: "named/gone.go"}, {Doc: "b", Target: "named/also.go"}},
	}
	before := Derive(&Input{Files: fs})
	if want := []string{"big", "other"}; !slices.Equal(keys(before), want) {
		t.Fatalf("before: keys = %v, want %v", keys(before), want)
	}
	res := Derive(in)
	got := byKey(res)
	if want := []string{"big", "config", "ingest", "other"}; !slices.Equal(keys(res), want) {
		t.Fatalf("keys = %v, want %v", keys(res), want)
	}
	if s := got["ingest"]; s.Status != StatusImplemented || s.Files != 2 || s.Rule != RuleDeclared ||
		len(s.Reasons) != 1 || !strings.HasPrefix(s.Reasons[0], "Listed in the layout in docs/architecture.md") {
		t.Errorf("ingest = %+v", s)
	}
	if s := got["config"]; s.Status != StatusImplemented || s.Files != 0 {
		t.Errorf("config (only a settings file) = %+v", s)
	}
	o := got["other"]
	if !slices.Equal(o.Roots, []string{"misc", "named"}) || o.Files != 4 || o.Reasons[0] != "4 source files outside every subsystem" {
		t.Errorf("other = %+v", o)
	}
}

// Across documents the first by (document path, line) gives a folder its description.
func TestLayoutFirstDocumentWins(t *testing.T) {
	in := &Input{Layout: []LayoutEntry{
		{Folder: "api", Description: "later", Doc: "z.md", Line: 1},
		{Folder: "api", Description: "second", Doc: "a.md", Line: 9},
		{Folder: "api", Description: "first", Doc: "a.md", Line: 3},
	}}
	s := byKey(Derive(in))["api"]
	if len(s.Reasons) == 0 || s.Reasons[0] != `Listed in the layout in a.md: "first"` {
		t.Errorf("api = %+v", s)
	}
}

func TestMentionFolder(t *testing.T) {
	for target, want := range map[string]string{
		"core/units.py": "core", "web/src/tokens.ts": "web", "./api/routes.py": "api", "src/a/b.go": "src/a",
		"src/main.go": "src", "packages/ui/": "packages/ui", "data/raw/": "data",
		"HTTP/2": "", "units.py": "", "../x/y.go": "", "a b/c.go": "", "api/routes": "",
	} {
		got, ok := MentionFolder(target)
		if got != want || ok != (want != "") {
			t.Errorf("MentionFolder(%q) = %q, %v; want %q", target, got, ok, want)
		}
	}
}
