package kit_test

import (
	"context"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// swapDocs is a document store just before and just after the first scan's swap (lead-86): a real document at
// docs/plan.md; the provisional one is stored (half-done swap) or gone with its path remembered.
type swapDocs struct {
	store.DocumentReader
	real, prov core.DocUID
	path       core.RepoPath
	stored     bool // the provisional document is still stored
	remembered bool // the store remembers where it stood
}

func (s *swapDocs) Document(_ context.Context, uid core.DocUID) (store.DocumentRecord, error) {
	if uid == s.real || uid == s.prov && s.stored {
		return store.DocumentRecord{UID: uid, OriginPath: s.path}, nil
	}
	return store.DocumentRecord{}, store.ErrNotFound
}

func (s *swapDocs) DocumentAt(_ context.Context, _ store.SnapshotKey, p core.RepoPath) (store.SnapshotDocumentRecord, error) {
	if p != s.path {
		return store.SnapshotDocumentRecord{}, store.ErrNotFound
	}
	return store.SnapshotDocumentRecord{Doc: s.real, Path: p}, nil
}

func (s *swapDocs) MovedProvisional(_ context.Context, uid core.DocUID) (core.RepoPath, bool, error) {
	return s.path, s.remembered && uid == s.prov, nil
}

// TestDocumentInFollowsAProvisionalSwap: a p_ uid a client kept finds the real document now at its path, whether the
// swap is half done (the p_ document still stored) or finished (the store remembers the path); a real uid is
// answered as itself; a p_ uid nobody remembers is not found.
func TestDocumentInFollowsAProvisionalSwap(t *testing.T) {
	path, err := core.ParseRepoPath("docs/plan.md")
	if err != nil {
		t.Fatal(err)
	}
	prov := core.ProvisionalDocUID("repo", path, time.UnixMilli(1_700_000_000_000))
	real := core.CommittedDocUID("0123456789abcdef0123456789abcdef01234567", path)
	key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	for _, tc := range []struct {
		name            string
		d               swapDocs
		ask             core.DocUID
		wantFound, move bool
	}{
		{"real uid", swapDocs{}, real, true, false},
		{"swap half done", swapDocs{stored: true}, prov, true, true},
		{"swap finished", swapDocs{remembered: true}, prov, true, true},
		{"nobody remembers", swapDocs{}, prov, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.d
			d.real, d.prov, d.path = real, prov, path
			got, err := kit.DocumentIn(t.Context(), &d, key, tc.ask)
			if (err == nil) != tc.wantFound {
				t.Fatalf("DocumentIn error = %v, want found = %v", err, tc.wantFound)
			}
			if !tc.wantFound {
				return
			}
			if got.Doc != real || got.Path != path {
				t.Errorf("DocumentIn = %v at %v, want %v at %v", got.Doc, got.Path, real, path)
			}
			if kit.Moved(tc.ask, &got) != tc.move {
				t.Errorf("Moved = %v, want %v", !tc.move, tc.move)
			}
		})
	}
}
