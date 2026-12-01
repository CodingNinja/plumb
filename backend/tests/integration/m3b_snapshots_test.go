package integration

import (
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/engines/snapshots"
	isnaps "plumb.app/backend/internal/indexer/snapshots"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/m3env"
)

// snapshotDocs maps path to document row for one snapshot of a cold-indexed environment.
func snapshotDocs(t *testing.T, e *m3env.Env, key store.SnapshotKey) map[string]store.SnapshotDocumentRecord {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	d, err := recindex.NewDocuments(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewDocuments")
	rows := pageAll(t, "SnapshotDocuments", func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return d.SnapshotDocuments(t.Context(), key, p)
	})
	out := map[string]store.SnapshotDocumentRecord{}
	for i := range rows {
		out[rows[i].Path.String()] = rows[i]
	}
	return out
}

// snapshotByView finds the snapshot whose view id is view.
func snapshotByView(t *testing.T, e *m3env.Env, view string) (store.Snapshot, bool) {
	t.Helper()
	snaps := pageAll(t, "Snapshots", func(p store.Page) ([]store.Snapshot, store.Cursor, error) {
		return e.Index(t).Snapshots(t.Context(), p)
	})
	for i := range snaps {
		if snaps[i].Key.ViewID() == view {
			return snaps[i], true
		}
	}
	return store.Snapshot{}, false
}

// TestM3bNotYetInMain: the "Not yet in main" list of the telltale fixture (§4.5.14, §10.2): the unmerged branch and
// the dirty linked worktree are listed with their added and modified documents; the merged branch and the branch
// without a snapshot are not; the default snapshot shows none of their paths or changes.
func TestM3bNotYetInMain(t *testing.T) {
	t.Parallel() // minutes under -race: overlap the package's other tests (go test's 10 min limit)
	sb := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	ex := expect.Load(t, "small")
	asOf := parseTime(t, ex.AsOf)
	e := m3env.Open(t, filepath.Join(sb, "telltale"), m3env.Options{ParseTimeout: parseTimeout, Clock: clock.Fixed(asOf)})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "Cold")

	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	idx, err := recindex.New(x.DB(), e.ID)
	storetest.NoErr(t, err, "recindex.New")
	ov, err := recindex.NewOverlays(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewOverlays")
	b := isnaps.New(isnaps.Deps{Source: e.Source, Index: idx, Overlays: ov, Clock: clock.Fixed(asOf)})
	rows, err := b.NotYetInMain(t.Context())
	storetest.NoErr(t, err, "NotYetInMain")

	// The scenario's documents, from the expectations: per snapshot, the paths that are not in head.
	wantNew := map[string][]string{}
	for _, d := range ex.Docs(expect.Match{Scenario: "branches", Repo: "telltale"}) {
		var det struct {
			Snapshot string `json:"snapshot"`
			InHead   *bool  `json:"in_head"`
		}
		storetest.NoErr(t, json.Unmarshal(d.Details, &det), "details")
		if det.InHead != nil && !*det.InHead {
			wantNew[det.Snapshot] = append(wantNew[det.Snapshot], d.Path)
		}
	}
	if len(wantNew["branch:feature/can-decoder"]) != 2 || len(wantNew["worktree:telltale-wt-can"]) != 1 {
		t.Fatalf("expectations: new documents per snapshot = %v", wantNew)
	}

	// Two rows: the unmerged branch and the dirty worktree. ci-notes is merged (and retired) and trim-rate has no snapshot.
	if len(rows) != 2 {
		t.Fatalf("NotYetInMain has %d rows, want 2: %+v", len(rows), rows)
	}
	var branch, wt *snapshots.NotYetInMain
	for i := range rows {
		switch rows[i].Kind {
		case snapshots.KindBranch:
			branch = &rows[i]
		case snapshots.KindWorktree:
			wt = &rows[i]
		}
	}
	if branch == nil || wt == nil {
		t.Fatalf("want one branch and one worktree row: %+v", rows)
	}
	if branch.Ref != "refs/heads/feature/can-decoder" || branch.Ahead != 3 || branch.Added != 2 || branch.Modified != 1 || branch.Missing != 0 || branch.RecentlyMerged {
		t.Errorf("branch row = %+v", *branch)
	}
	if filepath.Base(wt.WorktreePath) != "telltale-wt-can" || wt.Ref != "refs/heads/feature/can-decoder" || wt.Ahead != 3 || wt.Added != 3 || wt.Modified != 1 || wt.Missing != 0 {
		t.Errorf("worktree row = %+v", *wt)
	}
	for _, r := range rows {
		if strings.Contains(r.SnapshotKey, "ci-notes") || strings.Contains(r.SnapshotKey, "trim-rate") {
			t.Errorf("row %s must not be listed", r.SnapshotKey)
		}
	}
	if _, ok := snapshotByView(t, e, "branch:refs/heads/fix/trim-rate-restore"); ok {
		t.Error("fix/trim-rate-restore has a snapshot")
	}

	bs, ok := snapshotByView(t, e, branch.SnapshotKey)
	if !ok {
		t.Fatalf("no snapshot %s", branch.SnapshotKey)
	}
	ws, ok := snapshotByView(t, e, wt.SnapshotKey)
	if !ok {
		t.Fatalf("no snapshot %s", wt.SnapshotKey)
	}
	bdocs, wdocs := snapshotDocs(t, e, bs.Key), snapshotDocs(t, e, ws.Key)
	def := snapshotDocs(t, e, defaultKey(t, e))

	for _, path := range wantNew["branch:feature/can-decoder"] {
		r, ok := bdocs[path]
		if !ok || r.Diverges != store.DivergeAdded || !strings.HasPrefix(r.Doc.String(), "b_") {
			t.Errorf("branch %s = %+v (present %v), want added with a b_ uid", path, r, ok)
		}
		if w, ok := wdocs[path]; !ok || w.Doc != r.Doc || w.Diverges != store.DivergeAdded {
			t.Errorf("worktree %s = %+v, want the branch's uid %s, added", path, w, r.Doc)
		}
	}
	if r := bdocs["docs/can-decoder-timeouts.md"]; r.Diverges != store.DivergeModified {
		t.Errorf("branch docs/can-decoder-timeouts.md diverges %q, want modified", r.Diverges)
	}
	for _, path := range wantNew["worktree:telltale-wt-can"] {
		r, ok := wdocs[path]
		if !ok || r.Diverges != store.DivergeAdded || r.Status != store.FileUntracked || !strings.HasPrefix(r.Doc.String(), "p_") {
			t.Errorf("worktree %s = %+v (present %v), want an untracked added p_ document", path, r, ok)
		}
		if _, ok := bdocs[path]; ok {
			t.Errorf("branch has %s, which is only uncommitted", path)
		}
	}
	for _, path := range []string{"docs/can/error-handling.md", "docs/can/frame-layout.md"} {
		if wdocs[path].Status != store.FileModified {
			t.Errorf("worktree %s status %q, want modified (uncommitted edit)", path, wdocs[path].Status)
		}
	}

	// The default snapshot shows none of it.
	for _, paths := range wantNew {
		for _, path := range paths {
			if _, ok := def[path]; ok {
				t.Errorf("default snapshot has %s", path)
			}
		}
	}
	for path, r := range def {
		if r.Diverges != store.DivergeNone || strings.HasPrefix(r.Doc.String(), "b_") || strings.HasPrefix(r.Doc.String(), "p_") {
			t.Errorf("default document %s = %+v", path, r)
		}
	}
	if def["docs/can-decoder-timeouts.md"].Content == bdocs["docs/can-decoder-timeouts.md"].Content {
		t.Error("default snapshot shows the branch's content of docs/can-decoder-timeouts.md")
	}
}

func defaultKey(t *testing.T, e *m3env.Env) store.SnapshotKey {
	t.Helper()
	snaps := pageAll(t, "Snapshots", func(p store.Page) ([]store.Snapshot, store.Cursor, error) {
		return e.Index(t).Snapshots(t.Context(), p)
	})
	for i := range snaps {
		if snaps[i].Default {
			return snaps[i].Key
		}
	}
	t.Fatal("no default snapshot")
	return store.SnapshotKey{}
}
