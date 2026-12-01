package docs

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
)

// env is one sandboxed repository with its index, the stores the pass uses and a pass.
type env struct {
	t        *testing.T
	repo     *m2env.Repo
	db       *infra.DB
	contents *recindex.Contents
	docs     *recindex.Documents
	overlays *recindex.Overlays
	clock    *storetest.Clock
	pass     *Pass
	index    store.IndexReader // the pass reads this; nil means the repository reader
	sigCalls int
}

func newEnv(t *testing.T, g *m2env.Git, root string, db *infra.DB, id repo.RepoID) *env {
	t.Helper()
	e := &env{t: t, db: db, clock: storetest.NewClock(storetest.Epoch)}
	e.repo = g.Open(t, root, db, id)
	var err error
	e.contents, err = recindex.NewContents(db, id.String())
	storetest.NoErr(t, err, "NewContents")
	e.docs, err = recindex.NewDocuments(db, id.String())
	storetest.NoErr(t, err, "NewDocuments")
	e.overlays, err = recindex.NewOverlays(db, id.String())
	storetest.NoErr(t, err, "NewOverlays")
	e.ingest()
	e.pass = e.newPass()
	return e
}

func (e *env) newPass() *Pass {
	e.t.Helper()
	index := e.index
	if index == nil {
		index = e.repo.Reader
	}
	p, err := New(&Deps{
		RepoID: e.repo.ID, Index: index, Content: e.contents, Overlays: e.overlays, Docs: e.docs,
		Signals:    testSignals(e.t, e.repo.Root, &e.sigCalls),
		AdapterFor: func(core.RepoPath) string { return "markdown" }, Clock: e.clock,
	})
	storetest.NoErr(e.t, err, "New")
	return p
}

// ingest runs gitingest and stores a content row for every knowledge blob of the default snapshot (test stand-in
// for the content pass, which snapshot_documents.content_id needs).
func (e *env) ingest() {
	e.t.Helper()
	storetest.NoErr(e.t, e.repo.Ingester.Ingest(e.t.Context()), "Ingest")
	var oids []core.ContentOID
	page := store.Page{Limit: store.MaxLimit}
	for {
		fs, next, err := e.repo.Reader.SnapshotFiles(e.t.Context(), e.defaultKey(), page)
		storetest.NoErr(e.t, err, "SnapshotFiles")
		for i := range fs {
			if fs[i].Kind == store.FileKnowledge && !fs[i].Content.IsZero() {
				oids = append(oids, fs[i].Content)
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	e.putContents(oids...)
}

func (e *env) putContents(oids ...core.ContentOID) {
	e.t.Helper()
	storetest.NoErr(e.t, e.contents.Update(e.t.Context(), func(tx store.ContentTx) error {
		for _, oid := range oids {
			rec := &store.ContentRecord{
				OID: oid, AdapterID: "markdown", AdapterVersion: 1, NormalizedSHA256: strings.Repeat("0", 64),
				ParsedAt: storetest.Epoch,
			}
			if err := tx.PutContent(rec); err != nil {
				return err
			}
		}
		return nil
	}), "PutContent")
}

func (e *env) defaultKey() store.SnapshotKey {
	e.t.Helper()
	snaps, _, err := e.repo.Reader.Snapshots(e.t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(e.t, err, "Snapshots")
	for i := range snaps {
		if snaps[i].Default {
			return snaps[i].Key
		}
	}
	e.t.Fatal("no default snapshot")
	return store.SnapshotKey{}
}

func (e *env) run() {
	e.t.Helper()
	storetest.NoErr(e.t, e.pass.Run(e.t.Context()), "Run")
}

func (e *env) at(key store.SnapshotKey, path string) store.SnapshotDocumentRecord {
	e.t.Helper()
	rec, err := e.docs.DocumentAt(e.t.Context(), key, rp(e.t, path))
	storetest.NoErr(e.t, err, "DocumentAt "+path)
	return rec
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

func rp(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	storetest.NoErr(t, err, "ParseRepoPath")
	return p
}

func oid(t *testing.T, s string) core.ObjectID {
	t.Helper()
	o, err := core.ParseObjectID(s)
	storetest.NoErr(t, err, "ParseObjectID")
	return o
}

func blob(t *testing.T, s string) core.ContentOID {
	t.Helper()
	o, err := core.ParseContentOID(s)
	storetest.NoErr(t, err, "ParseContentOID")
	return o
}

// dump is every row the pass owns, read back through the store.
type dump struct {
	Docs      []store.DocumentRecord
	Revisions map[string][]store.RevisionRecord
	Bursts    []store.BurstRecord
	Snapshots map[string][]store.SnapshotDocumentRecord
	Edges     []store.LineageEdge
}

func (e *env) dump() *dump {
	e.t.Helper()
	ctx := e.t.Context()
	d := dump{Revisions: map[string][]store.RevisionRecord{}, Snapshots: map[string][]store.SnapshotDocumentRecord{}}
	d.Docs = pages(e.t, func(p store.Page) ([]store.DocumentRecord, store.Cursor, error) { return e.docs.Documents(ctx, p) })
	for i := range d.Docs {
		uid := d.Docs[i].UID
		d.Revisions[uid.String()] = pages(e.t, func(p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
			return e.docs.Revisions(ctx, uid, p)
		})
	}
	d.Bursts = pages(e.t, func(p store.Page) ([]store.BurstRecord, store.Cursor, error) { return e.docs.Bursts(ctx, p) })
	d.Edges = pages(e.t, func(p store.Page) ([]store.LineageEdge, store.Cursor, error) { return e.docs.LineageEdges(ctx, p) })
	snaps := pages(e.t, func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return e.repo.Reader.Snapshots(ctx, p) })
	for i := range snaps {
		key := snaps[i].Key
		d.Snapshots[key.ViewID()] = pages(e.t, func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
			return e.docs.SnapshotDocuments(ctx, key, p)
		})
	}
	return &d
}

func pages[T any](t *testing.T, list func(store.Page) ([]T, store.Cursor, error)) []T {
	t.Helper()
	var out []T
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := list(page)
		storetest.NoErr(t, err, "list")
		out = append(out, rows...)
		if next == "" {
			return out
		}
		page.Cursor = next
	}
}

func sameDump(t *testing.T, what string, got, want *dump) {
	t.Helper()
	if reflect.DeepEqual(*got, *want) {
		return
	}
	switch {
	case !reflect.DeepEqual(got.Docs, want.Docs):
		t.Fatalf("%s: documents differ: %d vs %d", what, len(got.Docs), len(want.Docs))
	case !reflect.DeepEqual(got.Revisions, want.Revisions):
		for uid, r := range want.Revisions {
			if !reflect.DeepEqual(got.Revisions[uid], r) {
				t.Fatalf("%s: revisions of %s differ:\n got %+v\nwant %+v", what, uid, got.Revisions[uid], r)
			}
		}
		t.Fatalf("%s: revisions differ", what)
	case !reflect.DeepEqual(got.Bursts, want.Bursts):
		t.Fatalf("%s: bursts differ:\n got %+v\nwant %+v", what, got.Bursts, want.Bursts)
	case !reflect.DeepEqual(got.Edges, want.Edges):
		t.Fatalf("%s: edges differ:\n got %+v\nwant %+v", what, got.Edges, want.Edges)
	default:
		for k, s := range want.Snapshots {
			if !reflect.DeepEqual(got.Snapshots[k], s) {
				t.Fatalf("%s: snapshot %s differs:\n got %+v\nwant %+v", what, k, got.Snapshots[k], s)
			}
		}
		t.Fatalf("%s: snapshots differ: %v vs %v", what, len(got.Snapshots), len(want.Snapshots))
	}
}

// feedHead is the change feed's head cursor.
func (e *env) feedHead() store.Cursor {
	e.t.Helper()
	feed, err := infra.NewChangeFeed(e.t.Context(), e.db, ids.NewV7(e.clock, rand.Reader))
	storetest.NoErr(e.t, err, "NewChangeFeed")
	head, err := feed.Head(e.t.Context())
	storetest.NoErr(e.t, err, "Head")
	return head
}

func TestTelltale(t *testing.T) {
	t.Parallel()
	g := m2env.NewGit(t)
	root := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	id := m2env.NewID()
	e := newEnv(t, g, root, m2env.NewIndexDB(t), id)
	def := e.defaultKey()
	e.run()
	if e.pass.st == nil || e.sigCalls == 0 {
		t.Fatalf("cold run kept no state or asked no signals (calls %d)", e.sigCalls)
	}

	t.Run("data retention policy uid", func(t *testing.T) {
		if got := e.at(def, "docs/data-retention-policy.md").Doc.String(); got != "d_azgnhs2rxsmjtrmlzxev" {
			t.Fatalf("uid %s, want d_azgnhs2rxsmjtrmlzxev", got)
		}
	})

	t.Run("calibration guide continues sensor calibration", func(t *testing.T) {
		uid := e.at(def, "docs/calibration-guide.md").Doc
		doc, err := e.docs.Document(t.Context(), uid)
		storetest.NoErr(t, err, "Document")
		if doc.OriginPath.String() != "docs/sensor-calibration.md" || doc.Basis != store.LineageHeuristic {
			t.Fatalf("origin %s basis %s, want docs/sensor-calibration.md heuristic", doc.OriginPath, doc.Basis)
		}
		if want := core.CommittedDocUID(doc.Origin.String(), rp(t, "docs/sensor-calibration.md")); uid != want {
			t.Fatalf("uid %s, want the sensor-calibration uid %s", uid, want)
		}
		var via store.PathVia
		for _, p := range doc.Paths {
			if p.Path.String() == "docs/calibration-guide.md" {
				via = p.Via
			}
		}
		if via != store.ViaLineageHeuristic {
			t.Fatalf("calibration-guide path via %q, want lineage_heuristic (paths %+v)", via, doc.Paths)
		}
	})

	t.Run("agent burst", func(t *testing.T) {
		want := map[string]bool{
			"GATEWAY_ANALYSIS.md": true, "LATENCY_ANALYSIS.md": true, "SAMPLING_ANALYSIS.md": true,
			"SESSION_SUMMARY_FLASH_TOOLING.md": true, "SESSION_SUMMARY_PACKET_PARSING.md": true,
		}
		uids := map[core.DocUID]bool{}
		for path := range want {
			uid := e.at(def, path).Doc
			doc, err := e.docs.Document(t.Context(), uid)
			storetest.NoErr(t, err, "Document")
			if doc.CreatedByAgent != agentkind.ClaudeCode {
				t.Fatalf("%s created_by_agent %q, want claude-code", path, doc.CreatedByAgent)
			}
			uids[uid] = true
		}
		bursts := pages(t, func(p store.Page) ([]store.BurstRecord, store.Cursor, error) { return e.docs.Bursts(t.Context(), p) })
		for _, b := range bursts {
			got := map[core.DocUID]bool{}
			for _, m := range b.Members {
				got[m.Doc] = true
			}
			if reflect.DeepEqual(got, uids) {
				if b.AgentKind != agentkind.ClaudeCode || b.Branch != def.Name {
					t.Fatalf("burst agent %q branch %q, want claude-code on %s", b.AgentKind, b.Branch, def.Name)
				}
				return
			}
		}
		t.Fatalf("no burst holds exactly the five agentBurst documents; bursts %+v", bursts)
	})

	cold := e.dump()
	t.Run("rerun is idempotent", func(t *testing.T) {
		head := e.feedHead()
		e.run()
		sameDump(t, "incremental rerun", e.dump(), cold)
		if got := e.feedHead(); got != head {
			t.Fatalf("an unchanged rerun moved the feed head from %q to %q", head, got)
		}
		fresh := e.newPass()
		storetest.NoErr(t, fresh.Run(t.Context()), "fresh Run")
		sameDump(t, "recompute over stored rows", e.dump(), cold)
	})

	t.Run("appended commit is incremental and equals a cold run", func(t *testing.T) {
		e.write("docs/data-retention-policy.md", "# Data retention policy\n\nKeep logs for 30 days.\n")
		e.write("docs/appended-note.md", "# Appended note\n\nA new document on main.\n")
		e.git("add", "-A")
		e.git("commit", "-q", "-m", "Append a note")
		e.ingest()
		e.run()
		if e.pass.lastCold || e.pass.lastAppended != 1 {
			t.Fatalf("run was cold %v with %d appended commits, want incremental with 1", e.pass.lastCold, e.pass.lastAppended)
		}
		inc := e.dump()
		other := newEnv(t, g, root, m2env.NewIndexDB(t), id)
		other.run()
		sameDump(t, "incremental vs cold", inc, other.dump())
		if got := e.at(def, "docs/data-retention-policy.md").Doc.String(); got != "d_azgnhs2rxsmjtrmlzxev" {
			t.Fatalf("modified doc changed uid to %s", got)
		}
	})

	t.Run("overlays give b_ and p_ memberships", func(t *testing.T) {
		mainTip := e.git("rev-parse", "HEAD")
		e.git("checkout", "-q", "-b", "plumb-test")
		e.write("docs/branch-notes.md", "# Branch notes\n\nOnly on the branch.\n")
		e.write("docs/glossary.md", "# Glossary\n\nRewritten on the branch.\n")
		e.git("rm", "-q", "docs/dashboard.md")
		e.git("add", "-A")
		e.git("commit", "-q", "-m", "Branch work")
		branchTip := e.git("rev-parse", "HEAD")
		notes := e.git("rev-parse", "HEAD:docs/branch-notes.md")
		gloss := e.git("rev-parse", "HEAD:docs/glossary.md")
		e.git("checkout", "-q", "main")
		e.git("worktree", "add", "-q", "--detach", filepath.Join(filepath.Dir(e.repo.Root), "plumb-test-wt"))
		e.ingest()
		var wtPath string
		for _, w := range pages(t, func(p store.Page) ([]repo.Worktree, store.Cursor, error) {
			return e.repo.Reader.Worktrees(t.Context(), p)
		}) {
			if !w.Main {
				wtPath = w.Path
			}
		}
		scratch := strings.Repeat("ab", 20) // an uncommitted blob: only its content row is needed
		e.putContents(blob(t, notes), blob(t, gloss), blob(t, scratch))

		bkey := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/plumb-test"}
		wkey := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wtPath}
		storetest.NoErr(t, e.repo.Writer.Update(t.Context(), func(tx store.IndexTx) error {
			if err := tx.UpsertSnapshot(store.Snapshot{Key: bkey, Tip: oid(t, branchTip), Base: &def, State: store.SnapshotReady}); err != nil {
				return err
			}
			if err := tx.PutSnapshotFiles(bkey, func(yield func(store.SnapshotFile) bool) {
				_ = yield(store.SnapshotFile{Path: rp(t, "docs/branch-notes.md"), Content: blob(t, notes), Status: store.FileClean, Kind: store.FileKnowledge, Availability: repo.Present}) &&
					yield(store.SnapshotFile{Path: rp(t, "docs/dashboard.md"), Status: store.FileTombstone, Kind: store.FileKnowledge, Availability: repo.Present}) &&
					yield(store.SnapshotFile{Path: rp(t, "docs/glossary.md"), Content: blob(t, gloss), Status: store.FileClean, Kind: store.FileKnowledge, Availability: repo.Present})
			}); err != nil {
				return err
			}
			if err := tx.UpsertSnapshot(store.Snapshot{
				Key: wkey, Tip: oid(t, mainTip), Base: &def, IncludesUncommitted: true, State: store.SnapshotReady,
			}); err != nil {
				return err
			}
			return tx.PutSnapshotFiles(wkey, func(yield func(store.SnapshotFile) bool) {
				_ = yield(store.SnapshotFile{Path: rp(t, "docs/glossary.md"), Content: blob(t, gloss), Status: store.FileModified, Kind: store.FileKnowledge, Availability: repo.Present}) &&
					yield(store.SnapshotFile{Path: rp(t, "scratch/idea.md"), Content: blob(t, scratch), Status: store.FileUntracked, Kind: store.FileKnowledge, Availability: repo.Present})
			})
		}), "overlay rows")
		e.run()

		ctx := t.Context()
		notesDoc := e.at(bkey, "docs/branch-notes.md")
		if want := core.BranchOnlyDocUID(id.String(), rp(t, "docs/branch-notes.md"), branchTip); notesDoc.Doc != want ||
			notesDoc.Diverges != store.DivergeAdded || notesDoc.LastChanged.String() != branchTip {
			t.Fatalf("branch-only doc %+v, want %s added, last changed %s", notesDoc, want, branchTip)
		}
		defGloss := e.at(def, "docs/glossary.md").Doc
		if g := e.at(bkey, "docs/glossary.md"); g.Doc != defGloss || g.Diverges != store.DivergeModified {
			t.Fatalf("branch glossary %+v, want %s modified", g, defGloss)
		}
		// A default document the branch deleted is not a document of the branch (gf-01).
		if d, err := e.docs.DocumentAt(ctx, bkey, rp(t, "docs/dashboard.md")); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("branch dashboard %+v (err %v), want no document", d, err)
		}
		if g := e.at(wkey, "docs/glossary.md"); g.Doc != defGloss || g.Status != store.FileModified || g.Diverges != store.DivergeModified {
			t.Fatalf("worktree glossary %+v, want modified", g)
		}
		seen := e.clock.Now()
		idea := e.at(wkey, "scratch/idea.md")
		if want := core.ProvisionalDocUID(id.String(), rp(t, "scratch/idea.md"), seen); idea.Doc != want ||
			idea.Status != store.FileUntracked || idea.Diverges != store.DivergeAdded {
			t.Fatalf("provisional doc %+v, want %s untracked added", idea, want)
		}
		at, ok, err := e.docs.FirstSeen(ctx, rp(t, "scratch/idea.md"))
		storetest.NoErr(t, err, "FirstSeen")
		if !ok || !at.Equal(seen) {
			t.Fatalf("first seen %v %v, want %v", at, ok, seen)
		}

		e.clock.Advance(time.Hour)
		e.run()
		if got := e.at(wkey, "scratch/idea.md").Doc; got != idea.Doc {
			t.Fatalf("p_ id changed to %s after an hour", got)
		}
		withOverlays := e.dump()
		fresh := e.newPass()
		storetest.NoErr(t, fresh.Run(ctx), "fresh Run")
		sameDump(t, "recompute with overlays", e.dump(), withOverlays)

		storetest.NoErr(t, e.repo.Writer.Update(ctx, func(tx store.IndexTx) error {
			return tx.DeleteSnapshotFiles(wkey, func(yield func(core.RepoPath) bool) { yield(rp(t, "scratch/idea.md")) })
		}), "DeleteSnapshotFiles")
		e.run()
		if _, ok, err := e.docs.FirstSeen(ctx, rp(t, "scratch/idea.md")); err != nil || ok {
			t.Fatalf("first seen kept after the path went (ok %v, err %v)", ok, err)
		}
		if _, err := e.docs.Document(ctx, idea.Doc); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("provisional document kept: %v", err)
		}
	})
	t.Run("rewrite recomputes from scratch", func(t *testing.T) {
		e.git("reset", "-q", "--hard", "HEAD~1") // drops the appended commit from main (the test branch keeps it)
		e.ingest()
		e.run()
		if !e.pass.lastCold {
			t.Fatal("a rewritten default branch was processed incrementally")
		}
		other := newEnv(t, g, root, m2env.NewIndexDB(t), id)
		other.run()
		got, want := e.dump(), other.dump()
		var committed []store.DocumentRecord
		for _, d := range got.Docs {
			if d.UID.Kind() == core.DocCommitted {
				committed = append(committed, d)
			} else {
				delete(got.Revisions, d.UID.String())
			}
		}
		got.Docs = committed
		got.Snapshots = map[string][]store.SnapshotDocumentRecord{def.ViewID(): got.Snapshots[def.ViewID()]}
		want.Snapshots = map[string][]store.SnapshotDocumentRecord{def.ViewID(): want.Snapshots[def.ViewID()]}
		sameDump(t, "rewrite vs cold", got, want)
		if _, err := e.docs.DocumentAt(t.Context(), def, rp(t, "docs/appended-note.md")); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("the dropped commit's document is still on main: %v", err)
		}
	})

	t.Run("appended merge commit is incremental and equals a cold run", func(t *testing.T) {
		e.git("checkout", "-q", "-b", "side")
		e.write("docs/side-note.md", "# Side note\n\nWritten on a side branch.\n")
		e.git("add", "-A")
		e.git("commit", "-q", "-m", "Side work")
		e.git("checkout", "-q", "main")
		e.write("docs/main-note.md", "# Main note\n\nWritten on main meanwhile.\n")
		e.git("add", "-A")
		e.git("commit", "-q", "-m", "Main work")
		e.git("merge", "-q", "--no-ff", "-m", "Merge side", "side")
		e.ingest()
		e.run()
		if e.pass.lastCold || e.pass.lastAppended != 2 {
			t.Fatalf("run was cold %v with %d appended commits, want incremental with 2", e.pass.lastCold, e.pass.lastAppended)
		}
		inc := e.dump()
		other := newEnv(t, g, root, m2env.NewIndexDB(t), id)
		other.run()
		sameDump(t, "merge: incremental vs cold", committedOnly(inc, def), committedOnly(other.dump(), def))
		if _, err := e.docs.DocumentAt(t.Context(), def, rp(t, "docs/side-note.md")); err != nil {
			t.Fatalf("merged document missing from main: %v", err)
		}
	})

	t.Run("a committed p_ path is forgotten", func(t *testing.T) {
		ctx := t.Context()
		var wtPath string
		for _, w := range pages(t, func(p store.Page) ([]repo.Worktree, store.Cursor, error) {
			return e.repo.Reader.Worktrees(ctx, p)
		}) {
			if !w.Main {
				wtPath = w.Path
			}
		}
		wkey := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wtPath}
		text := "# Idea\n\nStarts untracked, then gets committed.\n"
		e.write("scratch/idea.md", text)
		scratch := e.git("hash-object", "scratch/idea.md")
		e.putContents(blob(t, scratch))
		tip := oid(t, e.git("rev-parse", "HEAD"))
		storetest.NoErr(t, e.repo.Writer.Update(ctx, func(tx store.IndexTx) error {
			if err := tx.UpsertSnapshot(store.Snapshot{Key: wkey, Tip: tip, Base: &def, IncludesUncommitted: true, State: store.SnapshotReady}); err != nil {
				return err
			}
			return tx.PutSnapshotFiles(wkey, func(yield func(store.SnapshotFile) bool) {
				_ = yield(store.SnapshotFile{Path: rp(t, "scratch/idea.md"), Content: blob(t, scratch), Status: store.FileUntracked, Kind: store.FileKnowledge, Availability: repo.Present})
			})
		}), "overlay rows")
		e.run()
		if _, ok, err := e.docs.FirstSeen(ctx, rp(t, "scratch/idea.md")); err != nil || !ok {
			t.Fatalf("first seen not recorded (ok %v, err %v)", ok, err)
		}
		e.git("add", "scratch/idea.md")
		e.git("commit", "-q", "-m", "Commit the idea")
		e.ingest()
		e.run()
		if _, ok, err := e.docs.FirstSeen(ctx, rp(t, "scratch/idea.md")); err != nil || ok {
			t.Fatalf("first seen kept after the path was committed (ok %v, err %v)", ok, err)
		}
		if k := e.at(def, "scratch/idea.md").Doc.Kind(); k != core.DocCommitted {
			t.Fatalf("committed path has a %v id, want d_", k)
		}
	})
}

// phantomParent reports one commit with a parent the index does not hold, as a shallow boundary is described when
// the clone's graft is not applied.
type phantomParent struct {
	store.IndexReader
	at     core.ObjectID
	parent core.ObjectID
}

func (r phantomParent) Commit(ctx context.Context, oid core.ObjectID) (store.StoredCommit, error) {
	c, err := r.IndexReader.Commit(ctx, oid)
	if err == nil && oid == r.at {
		c.Commit.Parents = []core.ObjectID{r.parent}
	}
	return c, err
}

// TestShallowRewriteMissingParent: the default branch of a shallow index is rewritten onto its boundary commit, which
// the index stores with a parent it does not have. The walk back from the new tip meets that parent, and the run
// must recompute from scratch instead of failing.
func TestShallowRewriteMissingParent(t *testing.T) {
	t.Parallel()
	g := m2env.NewGit(t)
	root := filepath.Join(testsupport.Sandbox(t, "small", "telltale", "telltale-shallow"), "telltale-shallow")
	id := m2env.NewID()
	e := newEnv(t, g, root, m2env.NewIndexDB(t), id)
	boundary := e.git("rev-list", "--max-parents=0", "HEAD")
	e.index = phantomParent{IndexReader: e.repo.Reader, at: oid(t, boundary), parent: oid(t, strings.Repeat("cd", 20))}
	e.pass = e.newPass()
	e.run()
	e.git("reset", "-q", "--hard", boundary)
	e.write("docs/after-rewrite.md", "# After rewrite\n\nA new history on the shallow clone.\n")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "New history")
	e.git("update-ref", "refs/remotes/origin/main", "HEAD") // the default snapshot follows the remote branch
	e.ingest()
	e.run()
	if !e.pass.lastCold {
		t.Fatal("a rewritten shallow default branch was processed incrementally")
	}
	other := newEnv(t, g, root, m2env.NewIndexDB(t), id)
	other.run()
	def := e.defaultKey()
	sameDump(t, "shallow rewrite vs cold", committedOnly(e.dump(), def), committedOnly(other.dump(), def))
}

func TestShallowRewrite(t *testing.T) {
	t.Parallel()
	g := m2env.NewGit(t)
	root := filepath.Join(testsupport.Sandbox(t, "small", "telltale", "telltale-shallow"), "telltale-shallow")
	id := m2env.NewID()
	e := newEnv(t, g, root, m2env.NewIndexDB(t), id)
	e.run()
	boundary := e.git("rev-list", "--max-parents=0", "HEAD")
	e.git("reset", "-q", "--hard", boundary)
	e.write("docs/after-rewrite.md", "# After rewrite\n\nA new history on the shallow clone.\n")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "New history")
	e.git("update-ref", "refs/remotes/origin/main", "HEAD") // the default snapshot follows the remote branch
	e.ingest()
	e.run()
	if !e.pass.lastCold {
		t.Fatal("a rewritten shallow default branch was processed incrementally")
	}
	other := newEnv(t, g, root, m2env.NewIndexDB(t), id)
	other.run()
	def := e.defaultKey()
	sameDump(t, "shallow rewrite vs cold", committedOnly(e.dump(), def), committedOnly(other.dump(), def))
}

func TestShallowThenUnshallow(t *testing.T) {
	t.Parallel()
	g := m2env.NewGit(t)
	box := testsupport.Sandbox(t, "small", "telltale", "telltale-shallow")
	root := filepath.Join(box, "telltale-shallow")
	e := newEnv(t, g, root, m2env.NewIndexDB(t), m2env.NewID())
	e.run()
	def := e.defaultKey()
	if got := e.at(def, "docs/field-test-log.md").Doc.String(); got != "d_7cpjo7djecnv7inruynz" {
		t.Fatalf("shallow uid %s, want d_7cpjo7djecnv7inruynz", got)
	}
	e.git("fetch", "-q", "--unshallow")
	// m3b-18 (gitingest over an unshallow) has not landed: re-ingest cold into a new index.
	u := newEnv(t, g, root, m2env.NewIndexDB(t), m2env.NewID())
	u.run()
	if got := u.at(u.defaultKey(), "docs/field-test-log.md").Doc.String(); got != "d_3qpcuqqurk6flfdmc5j3" {
		t.Fatalf("unshallowed uid %s, want d_3qpcuqqurk6flfdmc5j3", got)
	}
}

func TestNewRejectsMissingDeps(t *testing.T) {
	t.Parallel()
	if _, err := New(&Deps{}); err == nil {
		t.Fatal("New accepted empty deps")
	}
}

// committedOnly keeps a dump's committed documents and one snapshot's rows, for comparing with a run that has no
// overlays (so no b_ or p_ documents).
func committedOnly(d *dump, key store.SnapshotKey) *dump {
	var committed []store.DocumentRecord
	for i := range d.Docs {
		if d.Docs[i].UID.Kind() == core.DocCommitted {
			committed = append(committed, d.Docs[i])
		} else {
			delete(d.Revisions, d.Docs[i].UID.String())
		}
	}
	d.Docs = committed
	d.Snapshots = map[string][]store.SnapshotDocumentRecord{key.ViewID(): d.Snapshots[key.ViewID()]}
	return d
}
