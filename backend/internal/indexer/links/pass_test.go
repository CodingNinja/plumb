package links

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/indexer/docs"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
)

// env is one repository with its index, the stores the pass uses and a pass.
type env struct {
	t        *testing.T
	repo     *m2env.Repo
	db       *infra.DB
	contents *recindex.Contents
	docs     *recindex.Documents
	overlays *recindex.Overlays
	res      *recindex.LinkResolutions
	ignore   *fakeIgnore
	pass     *Pass
	def      store.SnapshotKey
}

// fakeIgnore is the IgnoreOracle test double: it answers from a set and records the calls.
type fakeIgnore struct {
	ignored map[string]bool
	calls   [][]string
	trees   []string
}

func (f *fakeIgnore) Ignored(_ context.Context, worktree string, paths []core.RepoPath) ([]bool, error) {
	f.trees = append(f.trees, worktree)
	out := make([]bool, len(paths))
	call := make([]string, len(paths))
	for i, p := range paths {
		out[i], call[i] = f.ignored[p.String()], p.String()
	}
	f.calls = append(f.calls, call)
	return out, nil
}

func newEnv(t *testing.T, root string) *env {
	t.Helper()
	g := m2env.NewGit(t)
	db := m2env.NewIndexDB(t)
	id := m2env.NewID()
	e := &env{t: t, db: db, ignore: &fakeIgnore{ignored: map[string]bool{}}}
	e.repo = g.Open(t, root, db, id)
	var err error
	e.contents, err = recindex.NewContents(db, id.String())
	storetest.NoErr(t, err, "NewContents")
	e.docs, err = recindex.NewDocuments(db, id.String())
	storetest.NoErr(t, err, "NewDocuments")
	e.overlays, err = recindex.NewOverlays(db, id.String())
	storetest.NoErr(t, err, "NewOverlays")
	e.res, err = recindex.NewLinkResolutions(db, id.String())
	storetest.NoErr(t, err, "NewLinkResolutions")
	storetest.NoErr(t, e.repo.Ingester.Ingest(t.Context()), "Ingest")
	e.def = e.defaultKey()
	return e
}

func (e *env) defaultKey() store.SnapshotKey {
	e.t.Helper()
	snaps := all2(e.t, func(p store.Page) ([]store.Snapshot, store.Cursor, error) {
		return e.repo.Reader.Snapshots(e.t.Context(), p)
	})
	for i := range snaps {
		if snaps[i].Default {
			return snaps[i].Key
		}
	}
	e.t.Fatal("no default snapshot")
	return store.SnapshotKey{}
}

func all2[T any](t *testing.T, list func(store.Page) ([]T, store.Cursor, error)) []T {
	t.Helper()
	out, err := all(list)
	storetest.NoErr(t, err, "list")
	return out
}

func rp(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	storetest.NoErr(t, err, "ParseRepoPath")
	return p
}

func blob(t *testing.T, s string) core.ContentOID {
	t.Helper()
	o, err := core.ParseContentOID(s)
	storetest.NoErr(t, err, "ParseContentOID")
	return o
}

func oid(t *testing.T, s string) core.ObjectID {
	t.Helper()
	o, err := core.ParseObjectID(s)
	storetest.NoErr(t, err, "ParseObjectID")
	return o
}

func (e *env) git(args ...string) string {
	e.t.Helper()
	return strings.TrimSpace(testsupport.ScratchGit(e.t, e.repo.Root,
		append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...))
}

func (e *env) write(path, text string) {
	e.t.Helper()
	full := filepath.Join(e.repo.Root, filepath.FromSlash(path))
	storetest.NoErr(e.t, os.MkdirAll(filepath.Dir(full), 0o750), "MkdirAll")
	storetest.NoErr(e.t, os.WriteFile(full, []byte(text), 0o600), "WriteFile")
}

// lk builds a link record; target is the target as written (relative to the content's directory, "/" first when
// root-relative), as the content pass stores it. Links are hand-built: the adapter is not the subject here.
func lk(kind, raw, target, anchor string) store.LinkRecord {
	return store.LinkRecord{
		SectionOrdinal: 0, Kind: kind, Raw: raw, TargetPath: target, TargetAnchor: anchor,
		IsExternal: kind == "inline" && strings.HasPrefix(raw, "[x](http"), Line: 1, Col: 1, StartByte: 0, EndByte: len(raw),
	}
}

// put stores a content row for the blob at path (HEAD) with the given links, headings and symbols.
func (e *env) put(blobOID core.ContentOID, adapter string, headings []string, links []store.LinkRecord, syms ...store.SymbolRecord) {
	e.t.Helper()
	secs := []store.SectionRecord{{Ordinal: 0, ParentOrdinal: store.NoParent, StartLine: 1, EndLine: 9, EndByte: 99}}
	for i, h := range headings {
		secs = append(secs, store.SectionRecord{
			Ordinal: i + 1, ParentOrdinal: store.NoParent, Level: 1, Heading: h, Anchor: strings.ToLower(h), Path: h,
			StartLine: i + 2, EndLine: i + 3, StartByte: 100 * (i + 1), EndByte: 100*(i+1) + 50,
		})
	}
	rec := store.ContentRecord{
		OID: blobOID, AdapterID: adapter, AdapterVersion: 1, NormalizedSHA256: strings.Repeat("0", 64),
		ParsedAt: storetest.Epoch, Sections: secs, Links: links, Symbols: syms,
	}
	if len(syms) > 0 {
		rec.SourceParse = &store.SourceParseRecord{Language: "go", Extractor: "ts:go@3", SymbolCount: len(syms), ParsedAt: storetest.Epoch}
	}
	storetest.NoErr(e.t, e.contents.Update(e.t.Context(), func(tx store.ContentTx) error { return tx.PutContent(&rec) }), "PutContent")
}

func (e *env) newPass(withIgnore bool) {
	e.t.Helper()
	d := &Deps{Overlays: e.overlays, Content: e.contents, Docs: e.docs, Resolutions: e.res, Default: e.def}
	if withIgnore {
		d.Ignore = e.ignore
	}
	var err error
	e.pass, err = New(d)
	storetest.NoErr(e.t, err, "New")
}

func (e *env) run(key store.SnapshotKey, scope Scope) {
	e.t.Helper()
	storetest.NoErr(e.t, e.pass.Run(e.t.Context(), key, scope), "Run")
}

// resolutions returns the stored resolutions of key by content then ordinal.
func (e *env) resolutions(key store.SnapshotKey) []store.LinkResolution {
	e.t.Helper()
	return all2(e.t, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return e.res.Resolutions(e.t.Context(), key, p)
	})
}

func (e *env) forContent(key store.SnapshotKey, o core.ContentOID) []store.LinkResolution {
	e.t.Helper()
	return all2(e.t, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return e.res.ResolutionsFor(e.t.Context(), key, o, p)
	})
}

// effective returns the resolutions of content o that readers see in key: the overlay's own, else the base's.
func (e *env) effective(key store.SnapshotKey, o core.ContentOID) []store.LinkResolution {
	e.t.Helper()
	return all2(e.t, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return e.res.Effective().ResolutionsFor(e.t.Context(), key, o, p)
	})
}

func statuses(rs []store.LinkResolution) []store.LinkStatus {
	out := make([]store.LinkStatus, len(rs))
	for i := range rs {
		out[i] = rs[i].Status
	}
	return out
}

func (e *env) feedHead() store.Cursor {
	e.t.Helper()
	feed, err := infra.NewChangeFeed(e.t.Context(), e.db, ids.NewV7(storetest.NewClock(storetest.Epoch), rand.Reader))
	storetest.NoErr(e.t, err, "NewChangeFeed")
	head, err := feed.Head(e.t.Context())
	storetest.NoErr(e.t, err, "Head")
	return head
}

func wantStatuses(t *testing.T, what string, got []store.LinkResolution, want ...store.LinkStatus) {
	t.Helper()
	if g := statuses(got); !slices.Equal(g, want) {
		t.Fatalf("%s: statuses %v, want %v", what, g, want)
	}
}

// scratchRepo makes a git repository holding files (path to text) on branch main in one commit.
func scratchRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		testsupport.ScratchGit(t, dir, append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...)
	}
	run("init", "-q", "-b", "main")
	for p, text := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		storetest.NoErr(t, os.MkdirAll(filepath.Dir(full), 0o750), "MkdirAll")
		storetest.NoErr(t, os.WriteFile(full, []byte(text), 0o600), "WriteFile")
	}
	run("add", "-A")
	run("commit", "-q", "-m", "Initial")
	return dir
}

func (e *env) docsPass() {
	e.t.Helper()
	p, err := docs.New(&docs.Deps{
		RepoID: e.repo.ID, Index: e.repo.Reader, Content: e.contents, Overlays: e.overlays, Docs: e.docs,
		AdapterFor: func(core.RepoPath) string { return "markdown" }, Clock: storetest.NewClock(storetest.Epoch),
	})
	storetest.NoErr(e.t, err, "docs.New")
	storetest.NoErr(e.t, p.Run(e.t.Context()), "docs pass")
}

var mainFiles = map[string]string{
	"README.md":     "# Readme\n",
	"docs/a.md":     "# Intro\n\nA.\n",
	"docs/b.md":     "# B\n\nB.\n",
	"docs/c.md":     "# C one\n",
	"docs/sub/c.md": "# C two\n",
	"docs/other.md": "# Other\n",
	"src/main.go":   "package main\n\nfunc Run() {}\n",
}

func (e *env) blobAt(path string) core.ContentOID {
	e.t.Helper()
	return blob(e.t, e.git("rev-parse", "HEAD:"+path))
}

// putMain stores the contents of mainFiles: README with every kind of link, the rest without.
func (e *env) putMain() {
	e.t.Helper()
	e.put(e.blobAt("README.md"), "markdown", nil, []store.LinkRecord{
		lk("inline", "[a](docs/a.md)", "docs/a.md", ""),            // 0 ok
		lk("inline", "[a](docs/a.md#intro)", "docs/a.md", "intro"), // 1 ok
		lk("inline", "[a](docs/a.md#nope)", "docs/a.md", "nope"),   // 2 missing_anchor
		lk("inline", "[g](docs/gone.md)", "docs/gone.md", ""),      // 3 missing_file
		lk("inline", "[x](https://example.com)", "", ""),           // 4 external_unchecked
		lk("inline", "[o](../x.md)", "../x.md", ""),                // 5 outside_repo
		lk("inline", "[c](docs/A.md)", "docs/A.md", ""),            // 6 case_mismatch
		lk("wikilink", "[[b|the b]]", "", ""),                      // 7 ok
		lk("wikilink", "[[nothing]]", "", ""),                      // 8 missing_file
		lk("wikilink", "[[c]]", "", ""),                            // 9 ambiguous
		lk("path_mention", "sub/c.md", "sub/c.md", ""),             // 10 ok
		lk("path_mention", "c.md", "c.md", ""),                     // 11 ambiguous
		lk("symbol_mention", "Run", "", ""),                        // 12 ok
		lk("symbol_mention", "Nope", "", ""),                       // 13 missing_symbol
		lk("command_mention", "npm run test", "", ""),              // 14 ok
		lk("command_mention", "npm run nope", "", ""),              // 15 missing_command
		lk("inline", "[d](docs)", "docs", ""),                      // 16 ok (directory)
		lk("inline", "[b](docs/b.md)", "docs/b.md", ""),            // 17 ok
		lk("inline", "[o](dist/out.txt)", "dist/out.txt", ""),      // 18 missing_file here, ignored in a worktree
	})
	e.put(e.blobAt("docs/a.md"), "markdown", []string{"Intro"}, nil)
	e.put(e.blobAt("docs/b.md"), "markdown", nil, []store.LinkRecord{lk("inline", "[c](c.md)", "c.md", "")})
	e.put(e.blobAt("docs/other.md"), "markdown", nil, []store.LinkRecord{lk("inline", "[a](a.md)", "a.md", "")})
	for _, p := range []string{"docs/c.md", "docs/sub/c.md"} {
		e.put(e.blobAt(p), "markdown", nil, nil)
	}
	yes := true
	e.put(e.blobAt("src/main.go"), "source-go", nil, nil, store.SymbolRecord{
		Name: "Run", QualifiedName: "Run", Kind: "function", StartLine: 3, EndLine: 3, Exported: &yes,
	})
	storetest.NoErr(e.t, e.contents.Update(e.t.Context(), func(tx store.ContentTx) error {
		return tx.ReplaceFacts(e.def, []store.FactRecord{
			{Key: "package_manager", Value: "npm", SourcePath: "package.json", RuleID: "r@1"},
			{Key: "script:test", Value: "jest", SourcePath: "package.json", SourceLine: 3, RuleID: "r@1"},
		})
	}), "ReplaceFacts")
}

func TestEveryStatusLands(t *testing.T) {
	t.Parallel()
	e := newEnv(t, scratchRepo(t, mainFiles))
	e.putMain()
	e.docsPass()
	e.newPass(false)
	e.run(e.def, Full())

	readme := e.forContent(e.def, e.blobAt("README.md"))
	wantStatuses(t, "README", readme,
		store.LinkOK, store.LinkOK, store.LinkMissingAnchor, store.LinkMissingFile, store.LinkExternalUnchecked,
		store.LinkOutsideRepo, store.LinkCaseMismatch, store.LinkOK, store.LinkMissingFile, store.LinkAmbiguous,
		store.LinkOK, store.LinkAmbiguous, store.LinkOK, store.LinkMissingSymbol, store.LinkOK, store.LinkMissingCommand,
		store.LinkOK, store.LinkOK, store.LinkMissingFile)
	aDoc, err := e.docs.DocumentAt(t.Context(), e.def, rp(t, "docs/a.md"))
	storetest.NoErr(t, err, "DocumentAt")
	if readme[0].TargetFile != rp(t, "docs/a.md") || readme[0].TargetDoc != aDoc.Doc || aDoc.Doc.IsZero() {
		t.Fatalf("link 0 target %+v, want docs/a.md and %s", readme[0], aDoc.Doc)
	}
	if readme[3].TargetFile != rp(t, "docs/gone.md") {
		t.Fatalf("missing file keeps its target: %+v", readme[3])
	}
	if got := readme[6]; got.TargetFile != rp(t, "docs/a.md") || !slices.Equal(got.Candidates, []string{"docs/a.md"}) {
		t.Fatalf("case mismatch %+v", got)
	}
	if !slices.Equal(readme[9].Candidates, []string{"docs/c.md", "docs/sub/c.md"}) || !slices.Equal(readme[11].Candidates, readme[9].Candidates) {
		t.Fatalf("ambiguous candidates %v / %v", readme[9].Candidates, readme[11].Candidates)
	}
	if readme[12].TargetSymbolKey != "src/main.go::Run" {
		t.Fatalf("symbol key %q", readme[12].TargetSymbolKey)
	}
	if all := e.resolutions(e.def); len(all) != len(readme)+2 { // the README's rows, and b.md's and other.md's one each
		t.Fatalf("%d rows stored, want %d", len(all), len(readme)+2)
	}

	t.Run("a rerun writes nothing", func(t *testing.T) {
		head := e.feedHead()
		e.run(e.def, Full())
		e.run(e.def, Paths(rp(t, "docs/a.md")))
		if got := e.feedHead(); got != head {
			t.Fatalf("feed moved from %v to %v on an unchanged rerun", head, got)
		}
	})
	t.Run("a fresh pass computes the same rows", func(t *testing.T) {
		before := e.resolutions(e.def)
		e.newPass(false)
		head := e.feedHead()
		e.run(e.def, Full())
		if !sameResolutions(before, e.resolutions(e.def)) || e.feedHead() != head {
			t.Fatal("a fresh pass changed the stored rows")
		}
	})
}

func TestSparseCheckout(t *testing.T) {
	t.Parallel()
	root := filepath.Join(testsupport.Sandbox(t, "edge", "sparseCheckout"), "sparseCheckout")
	e := newEnv(t, root)
	readme := e.blobAt("README.md")
	guide := e.blobAt("docs/guide.md")
	e.put(readme, "markdown", nil, []store.LinkRecord{
		lk("inline", "[g](docs/guide.md)", "docs/guide.md", ""),
		lk("inline", "[a](services/api/README.md)", "services/api/README.md", ""),
	})
	e.put(guide, "markdown", nil, []store.LinkRecord{
		lk("inline", "[a](../services/api/README.md)", "../services/api/README.md", ""),
		lk("inline", "[s](../services/api/openapi.md)", "../services/api/openapi.md", ""),
		lk("inline", "[w](../services/worker/README.md)", "../services/worker/README.md", ""),
		lk("inline", "[r](../services/api/gone.md)", "../services/api/gone.md", ""),
	})
	e.newPass(false)
	e.run(e.def, Full())
	wantStatuses(t, "README", e.forContent(e.def, readme), store.LinkOK, store.LinkOKNotCheckedOut)
	wantStatuses(t, "guide", e.forContent(e.def, guide),
		store.LinkOKNotCheckedOut, store.LinkOKNotCheckedOut, store.LinkOKNotCheckedOut, store.LinkMissingFile)
}

func (e *env) contentsWithRows(key store.SnapshotKey) []core.ContentOID {
	e.t.Helper()
	var out []core.ContentOID
	for _, r := range e.resolutions(key) {
		if len(out) == 0 || out[len(out)-1] != r.Link.ContentOID {
			out = append(out, r.Link.ContentOID)
		}
	}
	return out
}

func sameOIDs(a, b []core.ContentOID) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.SortFunc(a, core.ContentOID.Compare)
	slices.SortFunc(b, core.ContentOID.Compare)
	return slices.Equal(a, b)
}

func TestOverlayRenameReresolvesOnlyInboundSources(t *testing.T) {
	t.Parallel()
	e := newEnv(t, scratchRepo(t, mainFiles))
	e.putMain()
	e.docsPass()
	e.newPass(false)
	e.run(e.def, Full())
	readme, other, bDoc := e.blobAt("README.md"), e.blobAt("docs/other.md"), e.blobAt("docs/b.md")

	// The branch renames docs/b.md to docs/b2.md and rewrites docs/a.md without its heading.
	e.git("checkout", "-q", "-b", "feature")
	e.git("mv", "docs/b.md", "docs/b2.md")
	e.write("docs/a.md", "# Renamed heading\n")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "Rename b and retitle a")
	tip := oid(t, e.git("rev-parse", "HEAD"))
	aNew := blob(t, e.git("rev-parse", "HEAD:docs/a.md"))
	e.git("checkout", "-q", "main")
	e.put(aNew, "markdown", []string{"Renamed heading"}, nil)
	storetest.NoErr(t, e.repo.Ingester.Ingest(t.Context()), "Ingest")
	key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}
	file := func(p string, o core.ContentOID, st store.FileStatus) store.SnapshotFile {
		return store.SnapshotFile{Path: rp(t, p), Content: o, Status: st, Kind: store.FileKnowledge, Availability: repo.Present}
	}
	storetest.NoErr(t, e.repo.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		if err := tx.UpsertSnapshot(store.Snapshot{Key: key, Tip: tip, Base: &e.def, State: store.SnapshotReady}); err != nil {
			return err
		}
		return tx.PutSnapshotFiles(key, slices.Values([]store.SnapshotFile{
			file("docs/a.md", aNew, store.FileModified), file("docs/b.md", core.ContentOID{}, store.FileTombstone),
			file("docs/b2.md", bDoc, store.FileClean),
		}))
	}), "overlay rows")
	e.docsPass()
	e.newPass(false)

	t.Run("an anchor change re-resolves the documents that link to the path and stores those that differ", func(t *testing.T) {
		e.run(key, Paths(rp(t, "docs/a.md")))
		if got := e.contentsWithRows(key); !sameOIDs(got, []core.ContentOID{readme}) {
			t.Fatalf("overlay holds rows for %v, want README only (other.md resolves as in the base)", got)
		}
		r := e.forContent(key, readme)
		if r[1].Status != store.LinkMissingAnchor || r[2].Status != store.LinkMissingAnchor || r[0].Status != store.LinkOK {
			t.Fatalf("README in the overlay: %v", statuses(r))
		}
		if def := e.forContent(e.def, readme); def[1].Status != store.LinkOK {
			t.Fatalf("the default snapshot's rows changed: %v", statuses(def))
		}
		aDef, err := e.docs.DocumentAt(t.Context(), e.def, rp(t, "docs/a.md"))
		storetest.NoErr(t, err, "DocumentAt default")
		if r[0].TargetDoc != aDef.Doc {
			t.Fatalf("overlay target doc %s, want the default's %s", r[0].TargetDoc, aDef.Doc)
		}
		wantStatuses(t, "other.md", e.effective(key, other), store.LinkOK) // no anchor asked for: inherited
	})
	t.Run("the overlay scope stores the documents a rename changes and inherits the rest", func(t *testing.T) {
		e.run(key, Overlay())
		if got := e.contentsWithRows(key); !sameOIDs(got, []core.ContentOID{readme}) {
			t.Fatalf("overlay holds rows for %v, want README only (b2.md and other.md resolve as in the base)", got)
		}
		r := e.forContent(key, readme)
		if r[7].Status != store.LinkMissingFile || r[17].Status != store.LinkMissingFile || r[17].TargetFile != rp(t, "docs/b.md") {
			t.Fatalf("README after the rename: %v", statuses(r))
		}
		wantStatuses(t, "b2.md", e.effective(key, bDoc), store.LinkOK)
		for _, o := range []core.ContentOID{e.blobAt("docs/c.md"), e.blobAt("docs/sub/c.md"), bDoc, other} {
			if len(e.forContent(key, o)) != 0 {
				t.Fatal("an unaffected document was written in the overlay")
			}
		}
	})
	t.Run("reverting an own row refreshes the inbound rows it put in scope", func(t *testing.T) {
		storetest.NoErr(t, e.repo.Writer.Update(t.Context(), func(tx store.IndexTx) error {
			return tx.DeleteSnapshotFiles(key, slices.Values([]core.RepoPath{rp(t, "docs/a.md"), rp(t, "docs/b.md"), rp(t, "docs/b2.md")}))
		}), "revert rows")
		e.run(key, Overlay())
		got, def := statuses(e.forContent(key, readme)), statuses(e.forContent(e.def, readme))
		if len(got) != 0 && !slices.Equal(got, def) {
			t.Fatalf("stale overlay row kept for README: %v, want the default's %v", got, def)
		}
	})
	t.Run("a rerun writes nothing", func(t *testing.T) {
		head := e.feedHead()
		e.run(key, Overlay())
		e.run(key, Paths(rp(t, "docs/b.md"), rp(t, "docs/b2.md")))
		if got := e.feedHead(); got != head {
			t.Fatalf("feed moved from %v to %v", head, got)
		}
	})
}

func TestWorktreeIgnoredTarget(t *testing.T) {
	t.Parallel()
	e := newEnv(t, scratchRepo(t, mainFiles))
	e.putMain()
	e.docsPass()
	e.newPass(true)
	e.run(e.def, Full())
	readme := e.blobAt("README.md")
	if got := e.forContent(e.def, readme)[18].Status; got != store.LinkMissingFile {
		t.Fatalf("default: dist/out.txt is %s, want missing_file", got)
	}
	tip := oid(t, e.git("rev-parse", "HEAD"))
	wtDir := filepath.Join(filepath.Dir(e.repo.Root), "links-wt")
	e.git("worktree", "add", "-q", "--detach", wtDir)
	storetest.NoErr(t, e.repo.Ingester.Ingest(t.Context()), "Ingest")
	var wt string
	for _, w := range all2(t, func(p store.Page) ([]repo.Worktree, store.Cursor, error) {
		return e.repo.Reader.Worktrees(t.Context(), p)
	}) {
		if !w.Main {
			wt = w.Path
		}
	}
	key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wt}
	storetest.NoErr(t, e.repo.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		if err := tx.UpsertSnapshot(store.Snapshot{Key: key, Tip: tip, Base: &e.def, IncludesUncommitted: true, State: store.SnapshotReady}); err != nil {
			return err
		}
		return tx.PutSnapshotFiles(key, slices.Values([]store.SnapshotFile{{
			Path: rp(t, "dist/out.txt"), Status: store.FileUntracked, Kind: store.FileOther, IgnoredUntracked: true,
			Availability: repo.Present,
		}}))
	}), "worktree rows")
	e.ignore.ignored["dist/out.txt"] = true
	e.run(key, Full())
	if got := e.forContent(key, readme)[18].Status; got != store.LinkIgnoredTarget {
		t.Fatalf("worktree: dist/out.txt is %s, want ignored_target", got)
	}
	if !slices.Equal(e.ignore.trees, []string{wt}) || !slices.Equal(e.ignore.calls[0], []string{"dist/out.txt"}) {
		t.Fatalf("ignore oracle asked %v about %v", e.ignore.trees, e.ignore.calls)
	}
	// The ignore rules changed since the index: the file is now an ordinary untracked file on disk.
	e.ignore.ignored["dist/out.txt"] = false
	e.run(key, Full())
	if got := e.forContent(key, readme)[18].Status; got != store.LinkOK {
		t.Fatalf("worktree after the rules changed: %s, want ok", got)
	}
}

func TestFullRunDropsResolutionsOfContentsNoLongerShown(t *testing.T) {
	t.Parallel()
	e := newEnv(t, scratchRepo(t, mainFiles))
	e.putMain()
	e.newPass(false)
	stray := blob(t, strings.Repeat("ab", 20))
	e.put(stray, "markdown", nil, []store.LinkRecord{lk("inline", "[a](docs/a.md)", "docs/a.md", "")})
	storetest.NoErr(t, e.res.Update(t.Context(), func(tx store.LinkResolutionTx) error {
		return tx.ReplaceResolutions(e.def, stray, []store.LinkResolution{{Link: store.LinkKey{ContentOID: stray, Ordinal: 0}, Status: store.LinkOK}})
	}), "ReplaceResolutions")
	e.run(e.def, Paths(rp(t, "docs/a.md")))
	if len(e.forContent(e.def, stray)) != 1 {
		t.Fatal("a Paths run must not sweep")
	}
	e.run(e.def, Full())
	if got := e.forContent(e.def, stray); len(got) != 0 {
		t.Fatalf("stale resolutions survived a full run: %v", got)
	}
}

// While source symbols are still being indexed (a progressive first scan), a symbol mention that matches no symbol is
// not broken yet: it is stored as external_unchecked, and everything else resolves as always. The run that follows
// the last tier (SymbolsPending off) resolves it for real, and a mention that already matches keeps its symbol.
func TestSymbolMentionsAreUncheckedWhileSymbolsArePending(t *testing.T) {
	t.Parallel()
	e := newEnv(t, scratchRepo(t, mainFiles))
	e.putMain()
	e.docsPass()
	readme := e.blobAt("README.md")

	d := &Deps{Overlays: e.overlays, Content: e.contents, Docs: e.docs, Resolutions: e.res, Default: e.def, SymbolsPending: true}
	var err error
	e.pass, err = New(d)
	storetest.NoErr(t, err, "New")
	e.run(e.def, Full())
	got := e.forContent(e.def, readme)
	if got[12].Status != store.LinkOK || got[12].TargetSymbolKey == "" {
		t.Fatalf("a mention that matches a symbol is %+v, want ok with its symbol", got[12])
	}
	if got[13].Status != store.LinkExternalUnchecked || got[13].TargetSymbolKey != "" {
		t.Fatalf("an unmatched mention while symbols are pending is %+v, want external_unchecked", got[13])
	}
	if got[3].Status != store.LinkMissingFile {
		t.Fatalf("a missing file while symbols are pending is %s, want missing_file (only symbols wait)", got[3].Status)
	}

	e.newPass(false)
	e.run(e.def, Full())
	if s := e.forContent(e.def, readme)[13].Status; s != store.LinkMissingSymbol {
		t.Fatalf("an unmatched mention after the last tier is %s, want missing_symbol", s)
	}
}
