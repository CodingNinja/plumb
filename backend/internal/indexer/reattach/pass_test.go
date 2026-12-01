package reattach

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/indexer/docs"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	recledger "plumb.app/backend/internal/store/records/ledger"
	schema "plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
)

// env is one repository with a real git history (v1/v2 of docs/a.md, a tie pair docs/b.md and docs/c.md), the
// documents pass's output, hand-written contents, and a ledger.
type env struct {
	t       *testing.T
	repo    *m2env.Repo
	docs    *recindex.Documents
	content *recindex.Contents
	ledger  *recledger.Ledger
	feed    store.ChangeFeed
	pass    *Pass
	now     time.Time
	uid     map[string]core.DocUID // live path -> id
}

func sha(n int) string { return fmt.Sprintf("%064x", n) }

// minhash is a 128-value signature that differs from every other seed in every position.
func minhash(seed uint32) []uint32 {
	v := make([]uint32, store.MinHashValues)
	for i := range v {
		v[i] = (seed*1000 + uint32(i) + 1) * 2654435761
	}
	return v
}

func newEnv(t *testing.T) *env {
	t.Helper()
	g := m2env.NewGit(t)
	db := m2env.NewIndexDB(t)
	id := m2env.NewID()
	dir := t.TempDir()
	git := func(args ...string) string {
		return strings.TrimSpace(testsupport.ScratchGit(t, dir,
			append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...))
	}
	write := func(p, text string) {
		storetest.NoErr(t, os.WriteFile(filepath.Join(dir, p), []byte(text), 0o600), "WriteFile")
	}
	git("init", "-q", "-b", "main")
	storetest.NoErr(t, os.MkdirAll(filepath.Join(dir, "docs"), 0o750), "MkdirAll")
	write("docs/a.md", "# A\n\nversion one\n")
	write("docs/b.md", "# Tie\n\nsame\n")
	git("add", "-A")
	git("commit", "-q", "-m", "one")
	v1 := git("rev-parse", "HEAD:docs/a.md")
	write("docs/a.md", "# A\n\nversion two\n")
	write("docs/c.md", "# Tie\n\nsame\n")
	git("add", "-A")
	git("commit", "-q", "-m", "two")
	v2, tie := git("rev-parse", "HEAD:docs/a.md"), git("rev-parse", "HEAD:docs/b.md")

	e := &env{t: t, now: storetest.Epoch.Add(time.Hour), uid: map[string]core.DocUID{}}
	e.repo = g.Open(t, dir, db, id)
	var err error
	e.content, err = recindex.NewContents(db, id.String())
	storetest.NoErr(t, err, "NewContents")
	e.docs, err = recindex.NewDocuments(db, id.String())
	storetest.NoErr(t, err, "NewDocuments")
	overlays, err := recindex.NewOverlays(db, id.String())
	storetest.NoErr(t, err, "NewOverlays")
	storetest.NoErr(t, e.repo.Ingester.Ingest(t.Context()), "Ingest")
	for i, oid := range []string{v1, v2, tie} {
		o, err := core.ParseContentOID(oid)
		storetest.NoErr(t, err, "ParseContentOID")
		rec := store.ContentRecord{
			OID: o, AdapterID: "markdown", AdapterVersion: 1, NormalizedSHA256: sha(i + 1),
			MinHash: minhash(uint32(i + 1)), ParsedAt: storetest.Epoch,
		}
		storetest.NoErr(t, e.content.Update(t.Context(), func(tx store.ContentTx) error { return tx.PutContent(&rec) }), "PutContent")
	}
	dp, err := docs.New(&docs.Deps{
		RepoID: id, Index: e.repo.Reader, Content: e.content, Overlays: overlays, Docs: e.docs,
		AdapterFor: func(core.RepoPath) string { return "markdown" }, Clock: storetest.NewClock(storetest.Epoch),
	})
	storetest.NoErr(t, err, "docs.New")
	storetest.NoErr(t, dp.Run(t.Context()), "docs pass")
	e.openLedger(id)
	snaps, _, err := e.repo.Reader.Snapshots(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Snapshots")
	for i := range snaps {
		if !snaps[i].Default {
			continue
		}
		rows, _, err := e.docs.SnapshotDocuments(t.Context(), snaps[i].Key, store.Page{Limit: store.MaxLimit})
		storetest.NoErr(t, err, "SnapshotDocuments")
		for j := range rows {
			e.uid[rows[j].Path.String()] = rows[j].Doc
		}
	}
	if len(e.uid) != 3 {
		t.Fatalf("live documents: %v, want 3", e.uid)
	}
	e.pass, err = New(&Deps{
		RepoID: id, Org: actor.LocalOwner().Org, Index: e.repo.Reader, Docs: e.docs, Content: e.content, Ledger: e.ledger,
		Now: func() time.Time { return e.now },
	})
	storetest.NoErr(t, err, "New")
	return e
}

func (e *env) openLedger(id repo.RepoID) {
	e.t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(e.t.Context(), filepath.Join(e.t.TempDir(), "ledger.sqlite"), infra.KindLedger,
		infra.OpenOptions{Clock: clk, Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(e.t, err, "OpenDB")
	e.t.Cleanup(func() { storetest.NoErr(e.t, db.Close(), "Close") })
	e.ledger, err = recledger.New(db)
	storetest.NoErr(e.t, err, "recledger.New")
	e.feed, err = infra.NewChangeFeed(e.t.Context(), db, ids.NewV7(clk, rand.Reader))
	storetest.NoErr(e.t, err, "NewChangeFeed")
	added := storetest.Epoch
	r := store.Repository{
		ID: id, DisplayName: "r", RootPath: "/work/r", OrgID: actor.LocalOwner().Org,
		Locator: repo.Locator{Kind: repo.LocatorFileID, Data: []byte(`{"v":1}`)}, AddedAt: added, QuietStartUntil: added.Add(time.Hour),
	}
	storetest.NoErr(e.t, e.ledger.Update(e.t.Context(), actor.LocalOwner(), func(tx store.LedgerTx) error { return tx.InsertRepository(&r) }), "insert repo")
}

// old makes the id of a document that no longer exists.
func old(n int) core.DocUID {
	p, _ := core.ParseRepoPath(fmt.Sprintf("old/d%d.md", n))
	return core.CommittedDocUID(fmt.Sprintf("%040x", n), p)
}

// anchor captures an anchor of old(n) with the given facts straight into the ledger.
func (e *env) anchor(n int, path, oid, sum string, sig []uint32) {
	e.t.Helper()
	p, err := core.ParseRepoPath(path)
	storetest.NoErr(e.t, err, "ParseRepoPath")
	o, err := core.ParseContentOID(oid)
	storetest.NoErr(e.t, err, "ParseContentOID")
	a := store.Anchor{Doc: old(n), Path: p, ContentOID: o, NormalizedSHA256: sum, MinHash: sig[:store.AnchorMinHashValues], CapturedAt: storetest.Epoch}
	storetest.NoErr(e.t, e.ledger.CaptureAnchor(e.t.Context(), e.repo.ID, &a), "CaptureAnchor")
}

const unknownOID = "0123456789abcdef0123456789abcdef01234567"

func (e *env) run() Result {
	e.t.Helper()
	res, err := e.pass.Run(e.t.Context(), e.now)
	storetest.NoErr(e.t, err, "Run")
	return res
}

func (e *env) aliases() []store.Alias {
	e.t.Helper()
	rows, _, err := e.ledger.Aliases(e.t.Context(), e.repo.ID, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(e.t, err, "Aliases")
	return rows
}

func (e *env) aliasFeedRows() int {
	e.t.Helper()
	got, _, err := e.feed.Since(e.t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(e.t, err, "Since")
	n := 0
	for i := range got {
		if got[i].EntityKind == store.EntityDocAlias {
			n++
		}
	}
	return n
}

func TestExactAttachWritesOneAlias(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.anchor(1, "old/d1.md", unknownOID, sha(2), minhash(9))
	res := e.run()
	if len(res.Attached) != 1 || len(res.Ties) != 0 || len(res.Orphans) != 0 {
		t.Fatalf("result %+v, want one attached", res)
	}
	got := e.aliases()
	if len(got) != 1 || got[0].Doc != old(1) || got[0].Canonical != e.uid["docs/a.md"] ||
		got[0].Method != store.MethodExact || got[0].Reason != store.ReasonHistoryRewrite || !got[0].At.Equal(e.now) {
		t.Fatalf("alias rows %+v, want old(1) -> docs/a.md by exact, history_rewrite at %v", got, e.now)
	}
	if n := e.aliasFeedRows(); n != 1 {
		t.Fatalf("ledger feed has %d doc_alias rows, want 1", n)
	}
	if r, err := e.ledger.Resolve(t.Context(), e.repo.ID, old(1)); err != nil || r != e.uid["docs/a.md"] {
		t.Fatalf("Resolve = %v, %v", r, err)
	}
}

func TestTieWritesNothingAndIsReturned(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.anchor(2, "old/d2.md", unknownOID, sha(3), minhash(9))
	res := e.run()
	if len(res.Ties) != 1 || res.Ties[0].Alias != old(2).String() || len(res.Ties[0].Candidates) != 2 ||
		len(res.Attached) != 0 || len(res.Orphans) != 0 {
		t.Fatalf("result %+v, want one tie of two candidates", res)
	}
	want := []string{e.uid["docs/b.md"].String(), e.uid["docs/c.md"].String()}
	slices.Sort(want)
	if !slices.Equal(res.Ties[0].Candidates, want) {
		t.Fatalf("candidates %v, want %v", res.Ties[0].Candidates, want)
	}
	if n := len(e.aliases()); n != 0 {
		t.Fatalf("a tie wrote %d aliases", n)
	}
	if n := e.aliasFeedRows(); n != 0 {
		t.Fatalf("a tie left %d feed rows", n)
	}
}

func TestOrphanStays(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.anchor(3, "old/d3.md", unknownOID, sha(99), minhash(9))
	res := e.run()
	if len(res.Orphans) != 1 || res.Orphans[0].DocID != old(3).String() || len(res.Attached) != 0 {
		t.Fatalf("result %+v, want one orphan", res)
	}
	if n := len(e.aliases()); n != 0 {
		t.Fatalf("an orphan wrote %d aliases", n)
	}
	if again := e.run(); len(again.Orphans) != 1 {
		t.Fatalf("second run %+v, want the orphan again", again)
	}
}

func TestPathAndLineageMethods(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// Same path, same signature as the live version, no matching hash: path.
	e.anchor(4, "docs/a.md", unknownOID, sha(77), minhash(2))
	// An old blob of docs/a.md that the live document went through: lineage.
	v1 := strings.TrimSpace(testsupport.ScratchGit(t, e.repo.Root, "rev-parse", "HEAD~1:docs/a.md"))
	e.anchor(5, "old/d5.md", v1, sha(78), minhash(9))
	res := e.run()
	if len(res.Attached) != 2 || len(res.Ties) != 0 || len(res.Orphans) != 0 {
		t.Fatalf("result %+v, want two attached", res)
	}
	methods := map[core.DocUID]store.AliasMethod{}
	for _, a := range e.aliases() {
		if a.Canonical != e.uid["docs/a.md"] {
			t.Fatalf("alias %+v does not point at docs/a.md", a)
		}
		methods[a.Doc] = a.Method
	}
	if methods[old(4)] != store.MethodPath || methods[old(5)] != store.MethodLineage {
		t.Fatalf("methods %v, want old(4) path and old(5) lineage", methods)
	}
	if n := e.aliasFeedRows(); n != 2 {
		t.Fatalf("ledger feed has %d doc_alias rows, want 2", n)
	}
}

func TestSecondRunWritesNothingNew(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.anchor(1, "old/d1.md", unknownOID, sha(2), minhash(9))
	e.anchor(3, "old/d3.md", unknownOID, sha(99), minhash(9))
	if first := e.run(); len(first.Attached) != 1 {
		t.Fatalf("first run %+v", first)
	}
	before, rows := e.aliases(), e.aliasFeedRows()
	second := e.run()
	if len(second.Attached) != 0 || len(second.Orphans) != 1 {
		t.Fatalf("second run %+v, want no attachment and the orphan", second)
	}
	if after := e.aliases(); !slices.Equal(before, after) || e.aliasFeedRows() != rows {
		t.Fatalf("second run changed the ledger: %v -> %v, feed %d -> %d", before, after, rows, e.aliasFeedRows())
	}
}

func TestLiveDocumentsAreNeverUnmatched(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	live := e.uid["docs/a.md"]
	a := store.Anchor{
		Doc: live, Path: repoPath(t, "docs/a.md"), ContentOID: unknownContent(t), NormalizedSHA256: sha(2),
		MinHash: minhash(2)[:store.AnchorMinHashValues], CapturedAt: storetest.Epoch,
	}
	storetest.NoErr(t, e.ledger.CaptureAnchor(t.Context(), e.repo.ID, &a), "CaptureAnchor")
	if res := e.run(); len(res.Attached)+len(res.Ties)+len(res.Orphans) != 0 {
		t.Fatalf("result %+v, want nothing for a live document", res)
	}
}

func repoPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	storetest.NoErr(t, err, "ParseRepoPath")
	return p
}

func unknownContent(t *testing.T) core.ContentOID {
	t.Helper()
	o, err := core.ParseContentOID(unknownOID)
	storetest.NoErr(t, err, "ParseContentOID")
	return o
}

func TestCaptureAnchorsRoundTrip(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, b := e.uid["docs/a.md"], e.uid["docs/b.md"]
	storetest.NoErr(t, e.pass.CaptureAnchors(t.Context(), a, b), "CaptureAnchors")
	got := map[core.DocUID]store.Anchor{}
	for x, err := range e.ledger.LatestAnchors(t.Context(), e.repo.ID) {
		storetest.NoErr(t, err, "LatestAnchors")
		got[x.Doc] = x
	}
	if len(got) != 2 {
		t.Fatalf("%d anchors, want 2", len(got))
	}
	wantA := got[a]
	blobA := strings.TrimSpace(testsupport.ScratchGit(t, e.repo.Root, "rev-parse", "HEAD:docs/a.md"))
	if wantA.Path.String() != "docs/a.md" || wantA.ContentOID.String() != blobA || wantA.NormalizedSHA256 != sha(2) ||
		!slices.Equal(wantA.MinHash, minhash(2)[:store.AnchorMinHashValues]) || !wantA.CapturedAt.Equal(e.now) {
		t.Fatalf("anchor %+v does not match the live content", wantA)
	}
	if got[b].NormalizedSHA256 != sha(3) {
		t.Fatalf("anchor of b %+v", got[b])
	}
	// The same values again are a no-op; a document the snapshot does not show is refused.
	storetest.NoErr(t, e.pass.CaptureAnchors(t.Context(), a), "repeat")
	rows, _, err := e.ledger.Anchors(t.Context(), e.repo.ID, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Anchors")
	if len(rows) != 2 {
		t.Fatalf("%d anchor rows after a repeat, want 2", len(rows))
	}
	storetest.IsErr(t, e.pass.CaptureAnchors(t.Context(), old(1)), store.ErrNotFound, "unknown document")
}

func TestCapturedAnchorsFeedTheNextRun(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// CaptureAnchors writes the live document's anchor; a second id whose anchor has the same facts (a document
	// that was re-keyed by a history rewrite) then attaches to it.
	storetest.NoErr(t, e.pass.CaptureAnchors(t.Context(), e.uid["docs/a.md"]), "CaptureAnchors")
	a := store.Anchor{
		Doc: old(7), Path: repoPath(t, "old/d7.md"), ContentOID: unknownContent(t), NormalizedSHA256: sha(2),
		MinHash: minhash(2)[:store.AnchorMinHashValues], CapturedAt: storetest.Epoch,
	}
	storetest.NoErr(t, e.ledger.CaptureAnchor(t.Context(), e.repo.ID, &a), "CaptureAnchor")
	res := e.run()
	if len(res.Attached) != 1 || res.Attached[0].Doc != old(7) {
		t.Fatalf("result %+v, want old(7) attached", res)
	}
}

func TestNewRejectsMissingDeps(t *testing.T) {
	t.Parallel()
	if _, err := New(&Deps{}); err == nil {
		t.Fatal("New accepted empty deps")
	}
}
