package query

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// capsuleArea is what one capsule is about: the subsystem's root folders, the paths the caller asked about, and the
// distinctive words of the subsystem's name. A line belongs in the capsule only when it is about this area.
type capsuleArea struct {
	roots []string
	focus []string
	words []string
}

// capAreaFiles bounds the files of a subsystem whose mentioning documents one capsule looks up.
const capAreaFiles = 60

// genericNames are folder and subsystem names too common to tell one area from another by the word alone.
var genericNames = map[string]bool{
	"core": true, "main": true, "docs": true, "test": true, "tests": true, "util": true, "utils": true, "common": true,
	"internal": true, "scripts": true, "tools": true, "source": true, "sources": true, "shared": true, "misc": true,
	"other": true, "root": true, "this": true, "repository": true,
}

func newCapsuleArea(sub *store.SubsystemRecord, focus []string) *capsuleArea {
	a := &capsuleArea{}
	for _, r := range sub.RootPaths {
		if r = cleanAreaPath(r); r != "" {
			a.roots = append(a.roots, r)
		}
	}
	for _, f := range focus {
		if f = cleanAreaPath(f); f != "" && !slices.Contains(a.focus, f) {
			a.focus = append(a.focus, f)
		}
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(sub.Key+" "+sub.Title), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if len(w) >= 4 && !genericNames[w] && !slices.Contains(a.words, w) {
			a.words = append(a.words, w)
		}
	}
	return a
}

func cleanAreaPath(p string) string {
	p = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(p), "…"))
	p = strings.TrimPrefix(strings.TrimPrefix(p, "./"), "/")
	p = strings.TrimSuffix(strings.TrimSuffix(p, "**"), "/")
	if p == "." || p == "*" {
		return ""
	}
	return p
}

// holds says whether repository path p lies in the area: inside a root folder, or one of the paths asked about (or
// inside one, when that path is a folder).
func (a *capsuleArea) holds(p string) bool {
	p = cleanAreaPath(p)
	if p == "" {
		return false
	}
	return inRoots(a.roots, p) || slices.ContainsFunc(a.focus, func(f string) bool { return under(f, p) })
}

// namesPath says whether a path written in a document names the area: it lies in the area, or it is the folder
// that holds a path asked about ("core/" names core/units.py), or it is the file name of one.
func (a *capsuleArea) namesPath(p string) bool {
	p = cleanAreaPath(p)
	if p == "" {
		return false
	}
	if a.holds(p) {
		return true
	}
	for _, f := range a.focus {
		if under(p, f) || !strings.Contains(p, "/") && path.Ext(p) != "" && path.Base(f) == p {
			return true
		}
	}
	return false
}

// pathInText finds the paths written in prose: a word with a slash ("core/units.py", "data/") or a file name with
// an extension.
var pathInText = regexp.MustCompile(`[A-Za-z0-9_.*-]+(?:/[A-Za-z0-9_.*-]+)*/|[A-Za-z0-9_.*-]+(?:/[A-Za-z0-9_.*-]+)+|[A-Za-z0-9_-]+\.[A-Za-z][A-Za-z0-9]{0,5}\b`)

// names says whether a statement or rule is about the area: it names one of the area's paths (in its text or in the
// tokens the extractor found), or a distinctive word of the subsystem's name ("ingest" for the ingest subsystem).
func (a *capsuleArea) names(text string, tokens []string) bool {
	for _, t := range tokens {
		if a.namesPath(t) {
			return true
		}
	}
	for _, p := range pathInText.FindAllString(text, -1) {
		if a.namesPath(p) {
			return true
		}
	}
	if len(a.words) == 0 {
		return false
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		for _, n := range a.words {
			if strings.HasPrefix(w, n) {
				return true
			}
		}
	}
	return false
}

// namedByPath says whether a document's own path says it is about the area: it lies in the area, or a word of its
// path starts with a distinctive word of the subsystem's name (docs/specs/ingest-pipeline.md for "ingest").
func (a *capsuleArea) namedByPath(p string) bool {
	if a.holds(p) {
		return true
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(p), func(r rune) bool { return !unicode.IsLetter(r) }) {
		for _, n := range a.words {
			if strings.HasPrefix(w, n) {
				return true
			}
		}
	}
	return false
}

// exampleDirs are folder names that hold example inputs, fixtures, test vectors and other test data. Their files
// share the vocabulary of every specification, so a word they contain supports nothing, and a statement written in
// them (a fixture's README) is not a rule of the code.
var exampleDirs = map[string]bool{
	"example": true, "examples": true, "fixture": true, "fixtures": true, "__fixtures__": true, "testdata": true,
	"test-data": true, "test_data": true, "vector": true, "vectors": true, "sample": true, "samples": true,
	"mock": true, "mocks": true, "__mocks__": true, "golden": true, "goldens": true, "invalid": true, "fail": true,
	"failing": true, "bad": true,
}

// isExampleData says whether p lies in a folder of examples, fixtures, test vectors or test data.
func isExampleData(p string) bool {
	dir := path.Dir(cleanAreaPath(p))
	for _, seg := range strings.Split(strings.ToLower(dir), "/") {
		if exampleDirs[seg] {
			return true
		}
	}
	return false
}

// glueWords join names in a list; they do not make it a statement.
var glueWords = map[string]bool{"and": true, "or": true, "nor": true, "the": true, "a": true, "an": true, "of": true, "to": true, "vs": true}

// backticked is inline code in prose.
var backticked = regexp.MustCompile("`[^`]*`")

// statesSomething says whether a claim is a statement rather than a name or a list of names. Specifications hold
// tables and lists of field names, and sentence extraction turns each cell into a claim; "order_id, shelf_id" or
// "berley" states nothing. A statement has at least three plain words (letters only, not code names, not list glue)
// and at least one comma-separated part of three or more words.
func statesSomething(text string) bool {
	prose := backticked.ReplaceAllString(text, " x_code ")
	plain := 0
	for _, w := range strings.Fields(prose) {
		w = strings.Trim(w, ".,;:!?()[]{}\"'|*—–-")
		if w == "" || glueWords[strings.ToLower(w)] {
			continue
		}
		if strings.IndexFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' && r != '’' }) < 0 {
			plain++
		}
	}
	if plain < 3 {
		return false
	}
	for _, part := range strings.FieldsFunc(prose, func(r rune) bool { return r == ',' || r == ';' || r == '|' }) {
		if len(strings.Fields(part)) >= 3 {
			return true
		}
	}
	return false
}

// supportIn returns the location of the first evidence row that really supports a claim about the area: it
// supports (not merely mentions), it points at a real line (line 0 is a whole file, not a location), it lies in the
// area, and it is not an example, fixture or test-data file. "" when none qualifies.
func (a *capsuleArea) supportIn(ev []store.ClaimEvidenceRecord) string {
	for i := range ev {
		e := &ev[i].Evidence
		if ev[i].Stance != "supports" || e.Path == "" || e.StartLine <= 0 || isExampleData(e.Path) || !a.holds(e.Path) {
			continue
		}
		return fmt.Sprintf("%s:%d", e.Path, e.StartLine)
	}
	return ""
}

// mentioners returns the documents that link to or name the area's files directly (the documents docs_for_paths
// lists for them), by document uid: the paths asked about (level mentionFocus), the root folders and the first
// capAreaFiles files under the roots (level mentionArea).
func (c *CapsuleCorpus) mentioners(ctx context.Context, a *capsuleArea) (map[string]int, error) {
	targets := slices.Clone(a.focus)
	targets = append(targets, a.roots...)
	n := 0
	for i := range c.filePaths {
		if n >= capAreaFiles {
			break
		}
		f := &c.filePaths[i]
		if p := f.Path.String(); f.Kind != store.FileKnowledge && inRoots(a.roots, p) && !slices.Contains(targets, p) {
			targets = append(targets, p)
			n++
		}
	}
	out := map[string]int{}
	for ti, t := range targets {
		level := mentionArea
		if ti < len(a.focus) {
			level = mentionFocus
		}
		edges, _, err := c.r.Graph.Inbound(ctx, c.key, engine.Node{Kind: engine.NodeFile, ID: t}, store.Page{Limit: capInbound})
		if err != nil {
			return nil, fmt.Errorf("query: capsule mentions of %s: %w", t, err)
		}
		for i := range edges {
			if e := &edges[i].Edge; e.Src.Kind == engine.NodeDoc && e.Tier == engine.Direct {
				out[e.Src.ID] = max(out[e.Src.ID], level)
			}
		}
	}
	return out, nil
}

// The mention levels of mentioners: a document names a file of the area, or one of the paths asked about.
const (
	mentionArea  = 1
	mentionFocus = 2
)

// namesFocus says whether a statement names one of the paths asked about (or the folder or file name of one).
func (a *capsuleArea) namesFocus(text string, tokens []string) bool {
	if len(a.focus) == 0 {
		return false
	}
	f := &capsuleArea{focus: a.focus}
	return f.names(text, tokens)
}

// hubFolders is the number of distinct folders a document must link into to be an index page: one that links
// everything is not the source of truth of any one part.
const hubFolders = 4

// isHub says whether a document links into hubFolders or more distinct folders (its outbound links, one page).
func (c *CapsuleCorpus) isHub(ctx context.Context, d *store.SnapshotDocumentRecord) bool {
	edges, _, err := c.r.Graph.Outbound(ctx, c.key, engine.Node{Kind: engine.NodeDoc, ID: d.Doc.String()}, store.Page{Limit: capInbound})
	if err != nil {
		return false
	}
	dirs := map[string]bool{}
	for i := range edges {
		dst := edges[i].Edge.Dst
		p := ""
		switch dst.Kind {
		case engine.NodeFile:
			p = dst.ID
		case engine.NodeDoc:
			if o := c.docByUID[dst.ID]; o != nil {
				p = o.Path.String()
			}
		}
		if p != "" {
			dirs[path.Dir(p)] = true
		}
	}
	return len(dirs) >= hubFolders
}

// DirectiveApplies says whether a directive of the instruction file at docPath, scoped to glob, applies in the
// area's roots: an unscoped or everywhere ("**") directive applies where its file sits at or above a root; a scoped
// one applies when its scope and a root overlap.
func DirectiveApplies(glob, docPath string, roots []string) bool {
	g := cleanAreaPath(strings.TrimSuffix(strings.Trim(glob, "/"), "/**"))
	if strings.ContainsAny(g, "*?[") {
		g = cleanAreaPath(strings.SplitN(g, "*", 2)[0])
	}
	dir := path.Dir(docPath)
	for _, r := range roots {
		switch {
		case g != "":
			if under(g, r) || under(r, g) {
				return true
			}
		case dir == "." || under(dir, r):
			return true
		}
	}
	return false
}
