package storetest

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/store"
)

// DocumentFixture is one backend's document store over one repository's index.
type DocumentFixture struct {
	Writer store.DocumentWriter
	Reader store.DocumentReader
	// Contents writes the contents that snapshot documents point at.
	Contents store.ContentWriter
	// Index is the index store of the same repository and database: the suite creates commits and snapshots
	// through it, and reads the shared change feed.
	Index IndexFixture
}

// RunDocumentStore runs the store.DocumentWriter and store.DocumentReader contract against fresh fixtures from open.
func RunDocumentStore(t *testing.T, open func(t *testing.T) DocumentFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *DocumentFixture)
	}{
		{"RoundTrip", dcRoundTrip},
		{"ReplaceDeletesVanishedDocuments", dcReplaceDeletes},
		{"BurstsSetRevisionBurstIDs", dcBursts},
		{"ScaffoldDefaults", dcScaffold},
		{"SnapshotDocumentsReplace", dcSnapshotDocuments},
		{"FirstSeenPersists", dcFirstSeen},
		{"PagingWithTies", dcPaging},
		{"RevisionsWithContent", dcRevisionsWithContent},
		{"DivergenceCounts", dcDivergence},
		{"RenameSuccessor", dcRenameSuccessor},
		{"LineageEdges", dcLineage},
		{"FeedRows", dcFeedKinds},
		{"RolledBackUnitLeavesNoFeedRow", dcRollback},
		{"InvalidInput", dcInvalid},
		{"NoRowIDsInExportedTypes", dcNoRowIDs},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			c.run(t, &fx)
		})
	}
}

// dcSetup creates the repository, commits 0..commits-1 (committed one second apart), the default snapshot (the
// branch main) and the non-default snapshots feature and wt.
func dcSetup(t *testing.T, f *DocumentFixture, commits int) (def, feature, wt store.Snapshot) {
	t.Helper()
	def, feature, wt, _ = idxSnapshotSetup(t, f.Index)
	idxUpdate(t, f.Index, "more commits", func(tx store.IndexTx) error {
		for n := 3; n < commits; n++ {
			if err := tx.PutCommits(idxSeq(IdxCommit(t, n, 0))); err != nil {
				return err
			}
		}
		return errors.Join(tx.UpsertSnapshot(def), tx.UpsertSnapshot(feature), tx.UpsertSnapshot(wt))
	})
	return def, feature, wt
}

func dcContent(t *testing.T, f *DocumentFixture, ns ...int) {
	t.Helper()
	NoErr(t, f.Contents.Update(t.Context(), func(tx store.ContentTx) error {
		for _, n := range ns {
			c := store.ContentRecord{
				OID: ctOID(t, n), AdapterID: "markdown", AdapterVersion: 1, NormalizedSHA256: fmt.Sprintf("%064x", n),
				ParsedAt: Epoch,
			}
			if err := tx.PutContent(&c); err != nil {
				return err
			}
		}
		return nil
	}), "PutContent")
}

func dcUpdate(t *testing.T, f *DocumentFixture, what string, fn func(store.DocumentTx) error) {
	t.Helper()
	NoErr(t, f.Writer.Update(t.Context(), fn), what)
}

func dcPath(t *testing.T, s string) core.RepoPath { return idxPath(t, s) }

// dcDoc returns document n: committed by commit 1 at docs/n<n>.md, with a first path from commit 1.
func dcDoc(t *testing.T, n int) store.DocumentRecord {
	t.Helper()
	p := dcPath(t, fmt.Sprintf("docs/n%04d.md", n))
	return store.DocumentRecord{
		UID: core.CommittedDocUID(IdxOID(t, 1).String(), p), Origin: IdxOID(t, 1), OriginPath: p, AdapterID: "markdown",
		Basis: store.LineageGit, Created: Epoch.Add(time.Second), CreatedByAgent: agentkind.ClaudeCode,
		Paths: []store.DocumentPath{{Path: p, From: IdxOID(t, 1), Via: store.ViaAdd}},
	}
}

func dcPutDocs(t *testing.T, f *DocumentFixture, docs ...store.DocumentRecord) {
	t.Helper()
	dcUpdate(t, f, "ReplaceDocuments", func(tx store.DocumentTx) error { return tx.ReplaceDocuments(idxSeq(docs...)) })
}

func dcRevision(t *testing.T, d *store.DocumentRecord, commit int, change store.RevisionChange, content int) store.RevisionRecord {
	t.Helper()
	added, deleted := 3, 1
	return store.RevisionRecord{
		Doc: d.UID, Commit: IdxOID(t, commit), Path: d.OriginPath, Change: change, Content: ctOID(t, content),
		LinesAdded: &added, LinesDeleted: &deleted,
	}
}

func dcPutRevisions(t *testing.T, f *DocumentFixture, revs ...store.RevisionRecord) {
	t.Helper()
	dcUpdate(t, f, "PutRevisions", func(tx store.DocumentTx) error { return tx.PutRevisions(idxSeq(revs...)) })
}

func dcSnapDoc(t *testing.T, d *store.DocumentRecord, content int, status store.FileStatus) store.SnapshotDocumentRecord {
	t.Helper()
	return store.SnapshotDocumentRecord{
		Doc: d.UID, Path: d.OriginPath, Content: ctOID(t, content), Status: status, LastChanged: IdxOID(t, 1),
		Intent: "decision", IntentConfidence: 0.75, IntentBasis: "path", Stance: "future", LifecycleBase: "completed",
		LifecycleBaseBasis: "checkbox", Diverges: store.DivergeSame,
	}
}

func dcPutSnap(t *testing.T, f *DocumentFixture, key store.SnapshotKey, recs ...store.SnapshotDocumentRecord) {
	t.Helper()
	dcUpdate(t, f, "ReplaceSnapshotDocuments", func(tx store.DocumentTx) error {
		return tx.ReplaceSnapshotDocuments(key, idxSeq(recs...))
	})
}

func dcMark(t *testing.T, f *DocumentFixture) func() []store.Change { return idxFeed(t, f.Index) }

func dcRoundTrip(t *testing.T, f *DocumentFixture) {
	dcSetup(t, f, 4)
	a := dcDoc(t, 1)
	sim := 0.9
	a.Basis, a.Created = store.LineageHeuristic, Epoch.Add(5*time.Second)
	a.Paths = []store.DocumentPath{
		{Path: a.OriginPath, From: IdxOID(t, 1), To: IdxOID(t, 2), Via: store.ViaAdd},
		{Path: dcPath(t, "docs/moved.md"), From: IdxOID(t, 2), Via: store.ViaGitRename, Similarity: &sim},
	}
	prov := store.DocumentRecord{
		UID:        core.ProvisionalDocUID(f.Index.RepoID.String(), dcPath(t, "notes/p.md"), Epoch),
		OriginPath: dcPath(t, "notes/p.md"), AdapterID: "markdown",
	}
	dcPutDocs(t, f, a, prov)
	got, err := f.Reader.Document(t.Context(), a.UID)
	NoErr(t, err, "Document")
	if !reflect.DeepEqual(got, a) {
		t.Fatalf("Document = %+v\nwant     %+v", got, a)
	}
	got, err = f.Reader.Document(t.Context(), prov.UID)
	NoErr(t, err, "Document provisional")
	prov.Basis = store.LineageGit
	if !reflect.DeepEqual(got, prov) {
		t.Fatalf("provisional Document = %+v\nwant %+v", got, prov)
	}
	paths, err := f.Reader.Paths(t.Context(), a.UID)
	NoErr(t, err, "Paths")
	if !reflect.DeepEqual(paths, a.Paths) {
		t.Fatalf("Paths = %+v, want %+v", paths, a.Paths)
	}
	all := idxAll(t, 1, func(p store.Page) ([]store.DocumentRecord, store.Cursor, error) {
		return f.Reader.Documents(t.Context(), p)
	})
	if len(all) != 2 || all[0].UID.Compare(all[1].UID) >= 0 || len(all[0].Paths)+len(all[1].Paths) != 2 {
		t.Fatalf("Documents = %+v", all)
	}
	// A rerun changes nothing; an update replaces the paths.
	dcPutDocs(t, f, a, prov)
	a.Paths = a.Paths[:1]
	a.CreatedByAgent = ""
	dcPutDocs(t, f, a, prov)
	if got, _ = f.Reader.Document(t.Context(), a.UID); !reflect.DeepEqual(got, a) {
		t.Fatalf("updated Document = %+v\nwant %+v", got, a)
	}
	_, err = f.Reader.Document(t.Context(), core.CommittedDocUID("ff", dcPath(t, "x.md")))
	IsErr(t, err, store.ErrNotFound, "unknown Document")
	_, err = f.Reader.Paths(t.Context(), core.CommittedDocUID("ff", dcPath(t, "x.md")))
	IsErr(t, err, store.ErrNotFound, "unknown Paths")
}

func dcReplaceDeletes(t *testing.T, f *DocumentFixture) {
	def, _, _ := dcSetup(t, f, 4)
	dcContent(t, f, 1, 2, 3)
	a, b, c := dcDoc(t, 1), dcDoc(t, 2), dcDoc(t, 3)
	dcPutDocs(t, f, a, b, c)
	dcPutRevisions(t, f, dcRevision(t, &a, 1, store.RevisionAdded, 1), dcRevision(t, &b, 1, store.RevisionAdded, 2),
		dcRevision(t, &b, 2, store.RevisionModified, 3), dcRevision(t, &c, 1, store.RevisionAdded, 3))
	dcUpdate(t, f, "bursts", func(tx store.DocumentTx) error {
		return tx.ReplaceBursts([]store.BurstRecord{
			{
				Started: Epoch, Ended: Epoch.Add(time.Minute), AgentKind: agentkind.ClaudeCode, Branch: "main",
				Members: []store.BurstMember{{Doc: a.UID, Commit: IdxOID(t, 1)}, {Doc: b.UID, Commit: IdxOID(t, 1)}},
			},
			{Started: Epoch, Ended: Epoch, Members: []store.BurstMember{{Doc: c.UID, Commit: IdxOID(t, 1)}}},
		})
	})
	dcPutSnap(t, f, def.Key, dcSnapDoc(t, &a, 1, store.FileClean), dcSnapDoc(t, &b, 2, store.FileClean),
		dcSnapDoc(t, &c, 3, store.FileClean))
	mark := dcMark(t, f)
	// The new set keeps only a, plus a document d the store has not seen.
	d := dcDoc(t, 4)
	dcPutDocs(t, f, a, d)
	for _, gone := range []*store.DocumentRecord{&b, &c} {
		_, err := f.Reader.Document(t.Context(), gone.UID)
		IsErr(t, err, store.ErrNotFound, "vanished Document")
		_, _, err = f.Reader.Revisions(t.Context(), gone.UID, store.Page{})
		IsErr(t, err, store.ErrNotFound, "vanished Revisions")
		_, err = f.Reader.DocumentAt(t.Context(), def.Key, gone.OriginPath)
		IsErr(t, err, store.ErrNotFound, "vanished DocumentAt")
	}
	snap := idxAll(t, 10, func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return f.Reader.SnapshotDocuments(t.Context(), def.Key, p)
	})
	if len(snap) != 1 || snap[0].Doc != a.UID {
		t.Fatalf("snapshot documents after the replace = %+v", snap)
	}
	// Burst 1 lost b and keeps a; burst 2 lost its only member and is gone.
	bursts := idxAll(t, 10, func(p store.Page) ([]store.BurstRecord, store.Cursor, error) {
		return f.Reader.Bursts(t.Context(), p)
	})
	if len(bursts) != 1 || !reflect.DeepEqual(bursts[0].Members, []store.BurstMember{{Doc: a.UID, Commit: IdxOID(t, 1)}}) {
		t.Fatalf("bursts after the replace = %+v", bursts)
	}
	if bursts[0].ID != store.BurstID(a.UID.String()+"@"+IdxOID(t, 1).String()) {
		t.Fatalf("burst id = %q", bursts[0].ID)
	}
	rows := mark()
	for _, g := range []*store.DocumentRecord{&b, &c} {
		if !idxHas(rows, "document", g.UID.String(), "primary", store.OpDelete) ||
			!idxHas(rows, "snapshot_document", g.UID.String(), "primary", store.OpDelete) {
			t.Errorf("no delete feed rows for %s", g.UID)
		}
	}
	if !idxHas(rows, "document", d.UID.String(), "primary", store.OpUpsert) {
		t.Error("no upsert feed row for the new document")
	}
	revs := idxAll(t, 10, func(p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
		return f.Reader.Revisions(t.Context(), a.UID, p)
	})
	if len(revs) != 1 {
		t.Fatalf("revisions of the kept document = %d", len(revs))
	}
	// An empty set deletes everything.
	dcPutDocs(t, f)
	if all := idxAll(t, 10, func(p store.Page) ([]store.DocumentRecord, store.Cursor, error) {
		return f.Reader.Documents(t.Context(), p)
	}); len(all) != 0 {
		t.Fatalf("documents after an empty replace = %d", len(all))
	}
}

func dcBursts(t *testing.T, f *DocumentFixture) {
	dcSetup(t, f, 5)
	dcContent(t, f, 1, 2, 3)
	a, b := dcDoc(t, 1), dcDoc(t, 2)
	dcPutDocs(t, f, a, b)
	dcPutRevisions(t, f, dcRevision(t, &a, 1, store.RevisionAdded, 1), dcRevision(t, &a, 2, store.RevisionModified, 2),
		dcRevision(t, &b, 3, store.RevisionAdded, 3))
	burst := func(started time.Duration, ms ...store.BurstMember) store.BurstRecord {
		return store.BurstRecord{
			Started: Epoch.Add(started), Ended: Epoch.Add(started + time.Minute), AgentKind: agentkind.Codex,
			Branch: "feature", Members: ms,
		}
	}
	m := func(d *store.DocumentRecord, c int) store.BurstMember {
		return store.BurstMember{Doc: d.UID, Commit: IdxOID(t, c)}
	}
	dcUpdate(t, f, "ReplaceBursts", func(tx store.DocumentTx) error {
		return tx.ReplaceBursts([]store.BurstRecord{burst(0, m(&a, 1), m(&a, 2)), burst(time.Hour, m(&b, 3))})
	})
	burstOf := func(d *store.DocumentRecord) map[core.ObjectID]store.BurstID {
		out := map[core.ObjectID]store.BurstID{}
		revs := idxAll(t, 10, func(p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
			return f.Reader.Revisions(t.Context(), d.UID, p)
		})
		for i := range revs {
			out[revs[i].Commit] = revs[i].Burst
		}
		return out
	}
	want := map[core.ObjectID]store.BurstID{IdxOID(t, 1): "", IdxOID(t, 2): ""}
	got := burstOf(&a)
	idA := store.BurstID(a.UID.String() + "@" + IdxOID(t, 1).String())
	want[IdxOID(t, 1)], want[IdxOID(t, 2)] = idA, idA
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("burst ids of a = %v, want %v", got, want)
	}
	bursts := idxAll(t, 1, func(p store.Page) ([]store.BurstRecord, store.Cursor, error) { return f.Reader.Bursts(t.Context(), p) })
	if len(bursts) != 2 || bursts[0].Branch != "feature" || !bursts[0].Started.Equal(Epoch.Add(time.Hour)) ||
		bursts[0].AgentKind != agentkind.Codex || len(bursts[1].Members) != 2 || bursts[1].ID != idA {
		t.Fatalf("Bursts = %+v", bursts)
	}
	// A new set replaces the old: b's revision is no longer in any burst.
	dcUpdate(t, f, "ReplaceBursts again", func(tx store.DocumentTx) error {
		return tx.ReplaceBursts([]store.BurstRecord{burst(0, m(&a, 1), m(&a, 2))})
	})
	if got := burstOf(&b); got[IdxOID(t, 3)] != "" {
		t.Fatalf("b's revision still has burst %q", got[IdxOID(t, 3)])
	}
	if got := burstOf(&a); got[IdxOID(t, 2)] != idA {
		t.Fatalf("a's revision lost its burst: %v", got)
	}
	// A revision put again keeps its burst.
	dcPutRevisions(t, f, dcRevision(t, &a, 2, store.RevisionRenamed, 2))
	if got := burstOf(&a); got[IdxOID(t, 2)] != idA {
		t.Fatalf("PutRevisions dropped the burst: %v", got)
	}
	// A member with no revision is rejected and nothing changes.
	err := f.Writer.Update(t.Context(), func(tx store.DocumentTx) error {
		return tx.ReplaceBursts([]store.BurstRecord{burst(0, m(&b, 4))})
	})
	IsErr(t, err, store.ErrNotFound, "burst of a missing revision")
	if got := idxAll(t, 10, func(p store.Page) ([]store.BurstRecord, store.Cursor, error) { return f.Reader.Bursts(t.Context(), p) }); len(got) != 1 {
		t.Fatalf("a rejected ReplaceBursts left %d bursts, want the 1 before", len(got))
	}
}

func dcScaffold(t *testing.T, f *DocumentFixture) {
	def, _, _ := dcSetup(t, f, 3)
	dcContent(t, f, 1, 2)
	a, b := dcDoc(t, 1), dcDoc(t, 2)
	dcPutDocs(t, f, a, b)
	bare := func(d *store.DocumentRecord, content int) store.SnapshotDocumentRecord {
		return store.SnapshotDocumentRecord{Doc: d.UID, Path: d.OriginPath, Content: ctOID(t, content), Status: store.FileClean}
	}
	dcPutSnap(t, f, def.Key, bare(&a, 1))
	got, err := f.Reader.DocumentAt(t.Context(), def.Key, a.OriginPath)
	NoErr(t, err, "DocumentAt")
	want := store.SnapshotDocumentRecord{
		Doc: a.UID, Path: a.OriginPath, Content: ctOID(t, 1), Status: store.FileClean, Intent: "other", IntentConfidence: 0,
		IntentBasis: "structure", Stance: "current", LifecycleBase: "active", LifecycleBaseBasis: "unclassified",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("scaffold defaults = %+v\nwant %+v", got, want)
	}
	// The intent engine (M4) overwrites them; a later bare write keeps what it set.
	set := dcSnapDoc(t, &a, 1, store.FileClean)
	dcPutSnap(t, f, def.Key, set)
	dcPutSnap(t, f, def.Key, bare(&a, 2))
	got, err = f.Reader.DocumentAt(t.Context(), def.Key, a.OriginPath)
	NoErr(t, err, "DocumentAt after a bare write")
	set.Content, set.LastChanged, set.Diverges = ctOID(t, 2), core.ObjectID{}, store.DivergeNone
	if !reflect.DeepEqual(got, set) {
		t.Fatalf("a bare write changed the intent columns: %+v\nwant %+v", got, set)
	}
}

func dcSnapshotDocuments(t *testing.T, f *DocumentFixture) {
	def, feature, _ := dcSetup(t, f, 3)
	dcContent(t, f, 1, 2, 3)
	a, b := dcDoc(t, 1), dcDoc(t, 2)
	dcPutDocs(t, f, a, b)
	dcPutSnap(t, f, def.Key, dcSnapDoc(t, &a, 1, store.FileClean), dcSnapDoc(t, &b, 2, store.FileModified))
	dcPutSnap(t, f, feature.Key, dcSnapDoc(t, &a, 3, store.FileUntracked))
	got := idxAll(t, 1, func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return f.Reader.SnapshotDocuments(t.Context(), def.Key, p)
	})
	want := []store.SnapshotDocumentRecord{dcSnapDoc(t, &a, 1, store.FileClean), dcSnapDoc(t, &b, 2, store.FileModified)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SnapshotDocuments = %+v\nwant %+v", got, want)
	}
	g, err := f.Reader.DocumentAt(t.Context(), feature.Key, a.OriginPath)
	NoErr(t, err, "DocumentAt feature")
	if g.Content != ctOID(t, 3) || g.Status != store.FileUntracked {
		t.Fatalf("feature's document = %+v", g)
	}
	// Replacing the feature's set removes what it no longer has and leaves the default alone.
	dcPutSnap(t, f, feature.Key)
	_, err = f.Reader.DocumentAt(t.Context(), feature.Key, a.OriginPath)
	IsErr(t, err, store.ErrNotFound, "DocumentAt after an empty replace")
	if g, err = f.Reader.DocumentAt(t.Context(), def.Key, a.OriginPath); err != nil || g.Content != ctOID(t, 1) {
		t.Fatalf("default's document = %+v, %v", g, err)
	}
	unknown := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/nope"}
	_, _, err = f.Reader.SnapshotDocuments(t.Context(), unknown, store.Page{})
	IsErr(t, err, store.ErrNotFound, "SnapshotDocuments of an unknown snapshot")
	IsErr(t, f.Writer.Update(t.Context(), func(tx store.DocumentTx) error {
		return tx.ReplaceSnapshotDocuments(unknown, idxSeq[store.SnapshotDocumentRecord]())
	}), store.ErrNotFound, "ReplaceSnapshotDocuments of an unknown snapshot")
	missing := dcSnapDoc(t, &a, 9, store.FileClean) // content 9 is not stored
	IsErr(t, f.Writer.Update(t.Context(), func(tx store.DocumentTx) error {
		return tx.ReplaceSnapshotDocuments(def.Key, idxSeq(missing))
	}), store.ErrNotFound, "snapshot document of an unknown content")
}

func dcFirstSeen(t *testing.T, f *DocumentFixture) {
	dcSetup(t, f, 1)
	p, q := dcPath(t, "notes/p.md"), dcPath(t, "notes/q.md")
	if _, ok, err := f.Reader.FirstSeen(t.Context(), p); err != nil || ok {
		t.Fatalf("FirstSeen before any record = %v, %v", ok, err)
	}
	first := Epoch.Add(1234 * time.Millisecond)
	dcUpdate(t, f, "RecordFirstSeen", func(tx store.DocumentTx) error {
		return errors.Join(tx.RecordFirstSeen(p, first), tx.RecordFirstSeen(q, first.Add(time.Hour)))
	})
	// A later run sees the same path again: the first moment stays.
	dcUpdate(t, f, "RecordFirstSeen again", func(tx store.DocumentTx) error { return tx.RecordFirstSeen(p, first.Add(time.Minute)) })
	got, ok, err := f.Reader.FirstSeen(t.Context(), p)
	NoErr(t, err, "FirstSeen")
	if !ok || !got.Equal(first) {
		t.Fatalf("FirstSeen = %v, %v; want %v", got, ok, first)
	}
	// The provisional uid depends on it down to the millisecond.
	if core.ProvisionalDocUID("r", p, got) != core.ProvisionalDocUID("r", p, first) {
		t.Fatal("the stored first-seen time does not reproduce the provisional uid")
	}
	dcUpdate(t, f, "ForgetFirstSeen", func(tx store.DocumentTx) error { return tx.ForgetFirstSeen(p) })
	if _, ok, _ = f.Reader.FirstSeen(t.Context(), p); ok {
		t.Fatal("FirstSeen after ForgetFirstSeen")
	}
	if got, ok, _ = f.Reader.FirstSeen(t.Context(), q); !ok || !got.Equal(first.Add(time.Hour)) {
		t.Fatalf("another path's first seen = %v, %v", got, ok)
	}
	// Forgotten, a path can be seen for the first time again.
	dcUpdate(t, f, "RecordFirstSeen after forget", func(tx store.DocumentTx) error { return tx.RecordFirstSeen(p, first.Add(time.Hour)) })
	if got, _, _ = f.Reader.FirstSeen(t.Context(), p); !got.Equal(first.Add(time.Hour)) {
		t.Fatalf("FirstSeen after forget and record = %v", got)
	}
}

// dcPaging pages 2,500 documents (uids) and 2,500 snapshot documents that share a content and a commit.
func dcPaging(t *testing.T, f *DocumentFixture) {
	def, _, _ := dcSetup(t, f, 3)
	dcContent(t, f, 1)
	const n = 2500
	docs := make([]store.DocumentRecord, n)
	snaps := make([]store.SnapshotDocumentRecord, n)
	revs := make([]store.RevisionRecord, 0, n+30)
	for i := range docs {
		docs[i] = dcDoc(t, i)
		snaps[i] = dcSnapDoc(t, &docs[i], 1, store.FileClean) // same content, same commit
		revs = append(revs, dcRevision(t, &docs[i], 1, store.RevisionAdded, 1))
	}
	dcPutDocs(t, f, docs...)
	dcUpdate(t, f, "snapshot documents and revisions", func(tx store.DocumentTx) error {
		return errors.Join(tx.ReplaceSnapshotDocuments(def.Key, idxSeq(snaps...)), tx.PutRevisions(idxSeq(revs...)))
	})
	for _, limit := range []int{1000, 333} {
		got := idxAll(t, limit, func(p store.Page) ([]store.DocumentRecord, store.Cursor, error) {
			return f.Reader.Documents(t.Context(), p)
		})
		if len(got) != n || !slices.IsSortedFunc(got, func(a, b store.DocumentRecord) int { return a.UID.Compare(b.UID) }) {
			t.Fatalf("Documents with limit %d returned %d rows (sorted: %v)", limit, len(got), len(got) == n)
		}
		seen := map[core.DocUID]bool{}
		for i := range got {
			if seen[got[i].UID] || len(got[i].Paths) != 1 {
				t.Fatalf("document %s repeated or without its path", got[i].UID)
			}
			seen[got[i].UID] = true
		}
		gs := idxAll(t, limit, func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
			return f.Reader.SnapshotDocuments(t.Context(), def.Key, p)
		})
		if len(gs) != n || !slices.IsSortedFunc(gs, func(a, b store.SnapshotDocumentRecord) int { return a.Path.Compare(b.Path) }) {
			t.Fatalf("SnapshotDocuments with limit %d returned %d rows", limit, len(gs))
		}
		gr := idxAll(t, limit, func(p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
			return f.Reader.RevisionsWithContent(t.Context(), ctOID(t, 1), p)
		})
		seenRev := map[core.DocUID]bool{}
		for i := range gr {
			seenRev[gr[i].Doc] = true
		}
		if len(gr) != n || len(seenRev) != n {
			t.Fatalf("RevisionsWithContent with limit %d returned %d rows over %d documents", limit, len(gr), len(seenRev))
		}
	}
	// One document with 600 revisions, all committed in the same second, pages without repeats.
	idxUpdate(t, f.Index, "tied commits", func(tx store.IndexTx) error {
		for c := 10; c < 610; c++ {
			rec := IdxCommit(t, c, 0)
			rec.Commit.CommittedAt = Epoch.Add(time.Hour)
			if err := tx.PutCommits(idxSeq(rec)); err != nil {
				return err
			}
		}
		return nil
	})
	one := docs[0]
	tied := make([]store.RevisionRecord, 0, 600)
	for c := 10; c < 610; c++ {
		tied = append(tied, dcRevision(t, &one, c, store.RevisionModified, 1))
	}
	dcPutRevisions(t, f, tied...)
	got := idxAll(t, 77, func(p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
		return f.Reader.Revisions(t.Context(), one.UID, p)
	})
	seen := map[core.ObjectID]bool{}
	for i := range got {
		seen[got[i].Commit] = true
	}
	if len(got) != 601 || len(seen) != 601 {
		t.Fatalf("Revisions returned %d rows over %d commits, want 601", len(got), len(seen))
	}
	for i := 1; i < len(got); i++ {
		if got[i].CommitTime.After(got[i-1].CommitTime) {
			t.Fatalf("revisions are not newest first at %d", i)
		}
	}
	_, _, err := f.Reader.Documents(t.Context(), store.Page{Cursor: "junk"})
	IsErr(t, err, store.ErrInvalidCursor, "Documents with a junk cursor")
	_, cur, err := f.Reader.Documents(t.Context(), store.Page{Limit: 1})
	NoErr(t, err, "Documents")
	_, _, err = f.Reader.SnapshotDocuments(t.Context(), def.Key, store.Page{Cursor: cur})
	IsErr(t, err, store.ErrInvalidCursor, "a documents cursor on another list")
}

func dcRevisionsWithContent(t *testing.T, f *DocumentFixture) {
	dcSetup(t, f, 4)
	dcContent(t, f, 1, 2)
	a, b := dcDoc(t, 1), dcDoc(t, 2)
	dcPutDocs(t, f, a, b)
	old := dcPath(t, "docs/old.md")
	r := dcRevision(t, &b, 3, store.RevisionRenamed, 1)
	r.OldPath, r.PrevContent = old, ctOID(t, 2)
	dcPutRevisions(t, f, dcRevision(t, &a, 1, store.RevisionAdded, 1), dcRevision(t, &a, 2, store.RevisionModified, 2), r)
	got := idxAll(t, 10, func(p store.Page) ([]store.RevisionRecord, store.Cursor, error) {
		return f.Reader.RevisionsWithContent(t.Context(), ctOID(t, 1), p)
	})
	if len(got) != 2 || got[0].Doc != b.UID || got[0].Commit != IdxOID(t, 3) || got[1].Doc != a.UID {
		t.Fatalf("RevisionsWithContent = %+v", got)
	}
	g := got[0]
	if g.OldPath != old || g.PrevContent != ctOID(t, 2) || g.Change != store.RevisionRenamed || g.Content != ctOID(t, 1) ||
		g.LinesAdded == nil || *g.LinesAdded != 3 || g.LinesDeleted == nil || *g.LinesDeleted != 1 ||
		g.SectionsAdded != nil || g.ClaimsChanged != nil || !g.CommitTime.Equal(Epoch.Add(3*time.Second)) || g.Burst != "" {
		t.Fatalf("revision round trip = %+v", g)
	}
	if got, _, _ = f.Reader.RevisionsWithContent(t.Context(), ctOID(t, 7), store.Page{}); len(got) != 0 {
		t.Fatalf("RevisionsWithContent of an unused content = %+v", got)
	}
	IsErr(t, f.Writer.Update(t.Context(), func(tx store.DocumentTx) error {
		x := dcRevision(t, &a, 9, store.RevisionAdded, 1) // commit 9 is not stored
		return tx.PutRevisions(idxSeq(x))
	}), store.ErrNotFound, "revision of an unknown commit")
}

func dcDivergence(t *testing.T, f *DocumentFixture) {
	def, feature, wt := dcSetup(t, f, 3)
	dcContent(t, f, 1, 2)
	docs := []store.DocumentRecord{dcDoc(t, 1), dcDoc(t, 2), dcDoc(t, 3), dcDoc(t, 4)}
	dcPutDocs(t, f, docs...)
	in := func(d *store.DocumentRecord, div store.Divergence) store.SnapshotDocumentRecord {
		r := dcSnapDoc(t, d, 1, store.FileClean)
		r.Diverges = div
		return r
	}
	dcPutSnap(t, f, def.Key, in(&docs[0], store.DivergeNone), in(&docs[1], store.DivergeNone))
	if got, err := f.Reader.DivergenceCounts(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("DivergenceCounts with no other snapshot documents = %+v, %v", got, err)
	}
	dcPutSnap(t, f, feature.Key, in(&docs[0], store.DivergeSame), in(&docs[1], store.DivergeModified),
		in(&docs[2], store.DivergeAdded), in(&docs[3], store.DivergeAdded))
	dcPutSnap(t, f, wt.Key, in(&docs[0], store.DivergeSame), in(&docs[1], store.DivergeMissing))
	got, err := f.Reader.DivergenceCounts(t.Context())
	NoErr(t, err, "DivergenceCounts")
	want := []store.SnapshotDivergence{
		{Key: feature.Key, Added: 2, Modified: 1},
		{Key: wt.Key, Missing: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DivergenceCounts = %+v, want %+v", got, want)
	}
	// A snapshot whose documents all match drops out.
	dcPutSnap(t, f, wt.Key, in(&docs[0], store.DivergeSame))
	if got, _ = f.Reader.DivergenceCounts(t.Context()); len(got) != 1 || got[0].Key != feature.Key {
		t.Fatalf("DivergenceCounts after wt matches = %+v", got)
	}
}

func dcRenameSuccessor(t *testing.T, f *DocumentFixture) {
	dcSetup(t, f, 4)
	a := dcDoc(t, 1)
	b, c := dcPath(t, "docs/b.md"), dcPath(t, "docs/c.md")
	// a.md moved to b.md at commit 2, b.md moved to c.md at commit 3.
	a.Paths = []store.DocumentPath{
		{Path: a.OriginPath, From: IdxOID(t, 1), To: IdxOID(t, 2), Via: store.ViaAdd},
		{Path: b, From: IdxOID(t, 2), To: IdxOID(t, 3), Via: store.ViaGitRename},
		{Path: c, From: IdxOID(t, 3), Via: store.ViaLineageHeuristic},
	}
	gone := dcDoc(t, 2) // deleted at commit 2: no successor
	gone.Paths[0].To = IdxOID(t, 2)
	dcPutDocs(t, f, a, gone)
	for _, tc := range []struct {
		from core.RepoPath
		want core.RepoPath
		ok   bool
	}{
		{a.OriginPath, c, true},
		{b, c, true},
		{c, core.RepoPath{}, false},
		{gone.OriginPath, core.RepoPath{}, false},
		{dcPath(t, "never/was.md"), core.RepoPath{}, false},
	} {
		got, ok, err := f.Reader.RenameSuccessor(t.Context(), tc.from)
		NoErr(t, err, "RenameSuccessor")
		if got != tc.want || ok != tc.ok {
			t.Errorf("RenameSuccessor(%s) = %s, %v; want %s, %v", tc.from, got, ok, tc.want, tc.ok)
		}
	}
	// Once another document takes the old path, it is not a rename any more.
	other := dcDoc(t, 1)
	other.UID = core.CommittedDocUID(IdxOID(t, 2).String(), other.OriginPath)
	other.Origin = IdxOID(t, 2)
	other.Paths = []store.DocumentPath{{Path: other.OriginPath, From: IdxOID(t, 2), Via: store.ViaAdd}}
	dcPutDocs(t, f, a, gone, other)
	if _, ok, _ := f.Reader.RenameSuccessor(t.Context(), a.OriginPath); ok {
		t.Error("RenameSuccessor of a path another document now has")
	}
}

func dcLineage(t *testing.T, f *DocumentFixture) {
	dcSetup(t, f, 3)
	a, b, c := dcDoc(t, 1), dcDoc(t, 2), dcDoc(t, 3)
	dcPutDocs(t, f, a, b, c)
	// Listed by type, so DERIVED_FROM comes first.
	edges := []store.LineageEdge{
		{Type: store.EdgeDerivedFrom, Src: c.UID, Dst: a.UID, Tier: store.TierStructural, Confidence: 0.62},
		{Type: store.EdgeRenamedFrom, Src: b.UID, Dst: a.UID, Tier: store.TierDirect, Confidence: 1},
	}
	put := func(es ...store.LineageEdge) {
		dcUpdate(t, f, "ReplaceLineageEdges", func(tx store.DocumentTx) error { return tx.ReplaceLineageEdges(idxSeq(es...)) })
	}
	read := func() []store.LineageEdge {
		return idxAll(t, 1, func(p store.Page) ([]store.LineageEdge, store.Cursor, error) {
			return f.Reader.LineageEdges(t.Context(), p)
		})
	}
	put(edges...)
	put(edges...)
	if got := read(); !reflect.DeepEqual(got, edges) {
		t.Fatalf("LineageEdges = %+v, want %+v", got, edges)
	}
	// The edges of the new set replace the old ones, including a changed tier and confidence.
	edges[0].Confidence, edges[0].Tier = 0.8, store.TierDirect
	put(edges[0])
	if got := read(); !reflect.DeepEqual(got, edges[:1]) {
		t.Fatalf("LineageEdges after a replace = %+v, want %+v", got, edges[:1])
	}
	// A document that vanishes takes its edges with it, without another ReplaceLineageEdges call.
	put(edges[0], edges[1])
	dcPutDocs(t, f, a, b)
	if got := read(); len(got) != 1 || got[0].Src != b.UID {
		t.Fatalf("LineageEdges after a document vanished = %+v, want only the edge of %s", got, b.UID)
	}
	put()
	if got := read(); len(got) != 0 {
		t.Fatalf("LineageEdges after an empty replace = %+v", got)
	}
	for name, bad := range map[string]store.LineageEdge{
		"type":       {Type: "SUPERSEDES", Src: a.UID, Dst: b.UID, Tier: store.TierDirect, Confidence: 1},
		"same doc":   {Type: store.EdgeRenamedFrom, Src: a.UID, Dst: a.UID, Tier: store.TierDirect, Confidence: 1},
		"tier":       {Type: store.EdgeRenamedFrom, Src: a.UID, Dst: b.UID, Tier: "semantic", Confidence: 1},
		"confidence": {Type: store.EdgeRenamedFrom, Src: a.UID, Dst: b.UID, Tier: store.TierDirect, Confidence: 1.5},
	} {
		if err := f.Writer.Update(t.Context(), func(tx store.DocumentTx) error { return tx.ReplaceLineageEdges(idxSeq(bad)) }); err == nil {
			t.Errorf("lineage edge with a bad %s was accepted", name)
		}
	}
}

func dcFeedKinds(t *testing.T, f *DocumentFixture) {
	def, feature, _ := dcSetup(t, f, 3)
	dcContent(t, f, 1)
	a := dcDoc(t, 1)
	mark := dcMark(t, f)
	dcPutDocs(t, f, a)
	rows := mark()
	if len(rows) != 1 || !idxHas(rows, "document", a.UID.String(), "primary", store.OpUpsert) || rows[0].ContentHash == "" ||
		rows[0].RepoID != f.Index.RepoID.String() {
		t.Fatalf("ReplaceDocuments wrote %+v, want one document upsert", rows)
	}
	before := rows[0].ContentHash
	mark = dcMark(t, f)
	dcPutRevisions(t, f, dcRevision(t, &a, 1, store.RevisionAdded, 1))
	if rows = mark(); len(rows) != 1 || rows[0].EntityKind != "document" || rows[0].ContentHash == before {
		t.Fatalf("PutRevisions wrote %+v, want one document upsert with a new hash", rows)
	}
	mark = dcMark(t, f)
	dcPutSnap(t, f, def.Key, dcSnapDoc(t, &a, 1, store.FileClean))
	dcPutSnap(t, f, feature.Key, dcSnapDoc(t, &a, 1, store.FileClean))
	rows = mark()
	if len(rows) != 2 || !idxHas(rows, "snapshot_document", a.UID.String(), "primary", store.OpUpsert) ||
		!idxHas(rows, "snapshot_document", a.UID.String(), feature.Key.ViewID(), store.OpUpsert) {
		t.Fatalf("ReplaceSnapshotDocuments wrote %+v", rows)
	}
	mark = dcMark(t, f)
	dcUpdate(t, f, "bursts", func(tx store.DocumentTx) error {
		return tx.ReplaceBursts([]store.BurstRecord{{
			Started: Epoch, Ended: Epoch, Members: []store.BurstMember{{Doc: a.UID, Commit: IdxOID(t, 1)}},
		}})
	})
	id := a.UID.String() + "@" + IdxOID(t, 1).String()
	if rows = mark(); len(rows) != 1 || !idxHas(rows, "burst", id, "primary", store.OpUpsert) {
		t.Fatalf("ReplaceBursts wrote %+v", rows)
	}
	mark = dcMark(t, f)
	dcUpdate(t, f, "no bursts", func(tx store.DocumentTx) error { return tx.ReplaceBursts(nil) })
	if rows = mark(); len(rows) != 1 || !idxHas(rows, "burst", id, "primary", store.OpDelete) {
		t.Fatalf("ReplaceBursts(nil) wrote %+v", rows)
	}
	// First-seen times and lineage edges are not feed entities.
	mark = dcMark(t, f)
	dcUpdate(t, f, "first seen", func(tx store.DocumentTx) error {
		return errors.Join(tx.RecordFirstSeen(dcPath(t, "p.md"), Epoch), tx.ForgetFirstSeen(dcPath(t, "p.md")),
			tx.ReplaceLineageEdges(idxSeq[store.LineageEdge]()))
	})
	if rows = mark(); len(rows) != 0 {
		t.Fatalf("first-seen and lineage writes wrote %d feed rows", len(rows))
	}
}

func dcRollback(t *testing.T, f *DocumentFixture) {
	dcSetup(t, f, 3)
	a, b := dcDoc(t, 1), dcDoc(t, 2)
	mark := dcMark(t, f)
	// The second step fails when applied, in the same unit as the first.
	err := f.Writer.Update(t.Context(), func(tx store.DocumentTx) error {
		return errors.Join(tx.ReplaceDocuments(idxSeq(a)),
			tx.PutRevisions(idxSeq(dcRevision(t, &b, 1, store.RevisionAdded, 1)))) // b was never stored
	})
	IsErr(t, err, store.ErrNotFound, "Update")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a rolled-back unit left %d feed rows", len(rows))
	}
	_, err = f.Reader.Document(t.Context(), a.UID)
	IsErr(t, err, store.ErrNotFound, "document of a rolled-back unit")
	boom := errors.New("boom")
	err = f.Writer.Update(t.Context(), func(tx store.DocumentTx) error {
		NoErr(t, tx.ReplaceDocuments(idxSeq(a)), "ReplaceDocuments")
		return boom
	})
	IsErr(t, err, boom, "Update")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a failed function left %d feed rows", len(rows))
	}
}

func dcInvalid(t *testing.T, f *DocumentFixture) {
	dcSetup(t, f, 3)
	good := dcDoc(t, 1)
	bad := map[string]func(*store.DocumentRecord){
		"no uid":         func(d *store.DocumentRecord) { d.UID = core.DocUID{} },
		"no origin path": func(d *store.DocumentRecord) { d.OriginPath = core.RepoPath{} },
		"no adapter":     func(d *store.DocumentRecord) { d.AdapterID = "" },
		"basis":          func(d *store.DocumentRecord) { d.Basis = "guess" },
		"via":            func(d *store.DocumentRecord) { d.Paths[0].Via = "teleport" },
		"path":           func(d *store.DocumentRecord) { d.Paths[0].Path = core.RepoPath{} },
		"path no commit": func(d *store.DocumentRecord) { d.Paths[0].From = core.ObjectID{} },
		"same path twice": func(d *store.DocumentRecord) {
			d.Paths = append(d.Paths, d.Paths[0])
		},
		"too many paths": func(d *store.DocumentRecord) {
			for i := range store.MaxDocumentPaths {
				d.Paths = append(d.Paths, store.DocumentPath{Path: dcPath(t, fmt.Sprintf("p/%d.md", i)), From: IdxOID(t, 1), Via: store.ViaAdd})
			}
		},
	}
	for _, name := range slices.Sorted(maps.Keys(bad)) {
		mutate := bad[name]
		d := good
		d.Paths = slices.Clone(good.Paths)
		mutate(&d)
		if err := f.Writer.Update(t.Context(), func(tx store.DocumentTx) error { return tx.ReplaceDocuments(idxSeq(d)) }); err == nil {
			t.Errorf("document with %s was accepted", name)
		}
	}
	unknownCommit := good
	unknownCommit.Origin = IdxOID(t, 99)
	IsErr(t, f.Writer.Update(t.Context(), func(tx store.DocumentTx) error { return tx.ReplaceDocuments(idxSeq(unknownCommit)) }),
		store.ErrNotFound, "document of an unknown commit")
	if err := f.Writer.Update(t.Context(), func(tx store.DocumentTx) error { return tx.ReplaceDocuments(idxSeq(good, good)) }); err == nil {
		t.Error("a document twice in one set was accepted")
	}
}

func dcNoRowIDs(t *testing.T, _ *DocumentFixture) {
	for _, v := range []any{
		store.DocumentRecord{},
		store.DocumentPath{},
		store.RevisionRecord{},
		store.BurstRecord{},
		store.BurstMember{},
		store.SnapshotDocumentRecord{},
		store.SnapshotDivergence{},
		store.LineageEdge{},
	} {
		ty := reflect.TypeOf(v)
		for fld := range ty.Fields() {
			switch fld.Name {
			case "ID", "RowID", "Rowid", "DocID", "BurstID", "RevisionID", "SnapshotID", "CommitID", "ContentID":
				if fld.Type != reflect.TypeFor[store.BurstID]() {
					t.Errorf("%s has the row id field %s of type %s", ty.Name(), fld.Name, fld.Type)
				}
			}
			kind := fld.Type.Kind()
			isInt := kind == reflect.Int || kind == reflect.Int32 || kind == reflect.Int64 || kind == reflect.Uint ||
				kind == reflect.Uint32 || kind == reflect.Uint64
			if isInt && fld.Name != "Added" && fld.Name != "Modified" && fld.Name != "Missing" { // the counts
				t.Errorf("%s.%s is a bare integer: no row ids, no counters but the divergence counts", ty.Name(), fld.Name)
			}
			if kind == reflect.Pointer && fld.Type.Elem().Kind() == reflect.Struct {
				t.Errorf("%s.%s points to a struct", ty.Name(), fld.Name)
			}
		}
	}
}
