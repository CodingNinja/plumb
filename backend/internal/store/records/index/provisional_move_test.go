package index_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// TestProvisionalMoveSurvivesTheSwap: the documents pass replaces a first scan's provisional documents with real ones
// by deleting them; the store keeps where each stood, so a client's p_ uid finds the document at that path (b2-19).
func TestProvisionalMoveSurvivesTheSwap(t *testing.T) {
	t.Parallel()
	f := openDocuments(t)
	storetest.NoErr(t, f.Index.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.UpsertRepository(repo.Facts{
			WorktreeRoot: "/work/plumb", CommonDir: "/work/plumb/.git", ObjectFormat: repo.SHA1, DefaultRef: "refs/heads/main",
			RootCommit: storetest.IdxOID(t, 0),
		}, repo.VolumeExternal, repo.WatchPolling)
	}), "UpsertRepository")
	path, err := core.ParseRepoPath("docs/plan.md")
	storetest.NoErr(t, err, "ParseRepoPath")
	uid := core.ProvisionalDocUID(f.Index.RepoID.String(), path, time.UnixMilli(1_700_000_000_000))
	p := store.DocumentRecord{UID: uid, OriginPath: path, AdapterID: "markdown", Basis: store.LineageGit}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.DocumentTx) error {
		return tx.ReplaceDocuments(seq(p))
	}), "put provisional")

	mv := f.Reader.(interface {
		MovedProvisional(ctx context.Context, uid core.DocUID) (core.RepoPath, bool, error)
	})
	if _, ok, err := mv.MovedProvisional(t.Context(), uid); err != nil || ok {
		t.Fatalf("before the swap: moved = %v, err = %v", ok, err)
	}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.DocumentTx) error {
		return tx.ReplaceDocuments(seq[store.DocumentRecord]())
	}), "swap")
	got, ok, err := mv.MovedProvisional(t.Context(), uid)
	storetest.NoErr(t, err, "MovedProvisional")
	if !ok || got != path {
		t.Errorf("after the swap: moved = %v, path = %v; want %v", ok, got, path)
	}
	if _, err := f.Reader.Document(t.Context(), uid); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the provisional document is still stored: %v", err)
	}
}
