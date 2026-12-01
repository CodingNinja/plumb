package kit

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// Not indexed yet is not not found (b2-16, decisions/b2-16-indexing-aware-states.md). While a repository's first
// index runs, a document, its links or its snapshot may simply not be there yet: the answer then says so (plumb_code
// indexing, or _meta.indexing on a result) with the run's progress, and the client shows "still indexing" and asks
// again when index.progress moves on, instead of "Plumb can't find that".

// IndexPending reports whether r's index may not have reached what a request names yet: a job runs on the
// repository and either the scope's snapshot is not there (snapFound false: a cold index before its first publish,
// or a branch or worktree not yet indexed) or the daemon has not finished a first index of it (IndexedAt zero, which
// covers the progressive stages and the source tiers of a cold run). An idle repository is never pending: its
// not_found is real.
func IndexPending(st *Status, snapFound bool) bool {
	if st.State != StateIndexing {
		return false
	}
	return !snapFound || st.IndexedAt.IsZero()
}

// SnapshotDeriver is the optional side of a Repo whose index derives some snapshots in the background (ix-02,
// decisions/ix-02-background-worktrees.md): a branch or worktree snapshot whose rows are there but whose findings,
// Today and other derived rows are not yet. Such a snapshot is answered like a missing one while the repository
// indexes (IndexPending), and reading it moves it to the front of the background queue (the user picked it).
type SnapshotDeriver interface {
	SnapshotDeriving(key store.SnapshotKey) bool
	PrioritiseSnapshot(key store.SnapshotKey)
}

// SnapshotDeriving reports whether r derives snapshot key in the background and has not finished it.
func SnapshotDeriving(r Repo, key store.SnapshotKey) bool {
	d, ok := As[SnapshotDeriver](r)
	return ok && d.SnapshotDeriving(key)
}

// ProgressOf is st as the index.progress row of repository id; a job phase that is not a protocol phase (the
// daemon's open, cold, symbols) reads identify, as the index.progress snapshot does.
func ProgressOf(id string, st *Status) gen.IndexProgress {
	phase := gen.IndexPhase(st.Phase)
	if !phase.Known() {
		phase = gen.IndexPhaseIdentify
	}
	return gen.IndexProgress{RepoID: id, Phase: phase, Done: max(st.Done, 0), Total: max(st.Total, 0)}
}

// IndexingError is the error for a not_found while r's index is pending: plumb_code indexing, message_key
// error.indexing, retryable, details repo_id, phase, done and total.
func IndexingError(id string, st *Status) *gen.RPCError {
	p := ProgressOf(id, st)
	return gen.NewApplicationError(gen.PlumbCodeIndexing, "error.indexing", "the repository is still indexing", true, map[string]string{
		"repo_id": id, "phase": string(p.Phase), "done": strconv.FormatInt(p.Done, 10), "total": strconv.FormatInt(p.Total, 10),
	})
}

// pendingAware turns a not_found answer into an indexing one when the repository the call resolved is pending
// (IndexPending). err is already mapped (MapError).
func (c *Call) pendingAware(err error) error {
	if err == nil || c.repo == nil {
		return err
	}
	var rpcErr *gen.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Data == nil || rpcErr.Data.PlumbCode != gen.PlumbCodeNotFound {
		return err
	}
	st := c.repo.Status()
	if !IndexPending(&st, c.snapFound) {
		return err
	}
	return IndexingError(c.repo.ID().String(), &st)
}

// ProvisionalMoves is the optional side of a document store that remembers where a provisional document stood once
// the documents pass replaced it (the index's Documents implements it).
type ProvisionalMoves interface {
	MovedProvisional(ctx context.Context, uid core.DocUID) (core.RepoPath, bool, error)
}

// DocumentIn finds document uid in the snapshot key: its row at the newest of its paths that still holds it, else
// at its origin path (a provisional p_ document of a first scan, or an untracked file, has no path rows yet: lead-86).
// A provisional uid the first scan's swap replaced (b2-19) finds the document now at its path: the returned row's
// Doc then differs from uid, which is how a caller knows the document moved (see Moved). A document the snapshot does
// not hold fails with store.ErrNotFound.
func DocumentIn(ctx context.Context, docs store.DocumentReader, key store.SnapshotKey, uid core.DocUID) (store.SnapshotDocumentRecord, error) {
	rec, err := docs.Document(ctx, uid)
	if errors.Is(err, store.ErrNotFound) && uid.Kind() == core.DocProvisional {
		if mv, ok := As[ProvisionalMoves](docs); ok {
			if p, found, merr := mv.MovedProvisional(ctx, uid); merr != nil {
				return store.SnapshotDocumentRecord{}, merr
			} else if found {
				return docs.DocumentAt(ctx, key, p)
			}
		}
	}
	if err != nil {
		return store.SnapshotDocumentRecord{}, err
	}
	paths := make([]core.RepoPath, 0, len(rec.Paths)+1)
	for _, p := range slices.Backward(rec.Paths) {
		paths = append(paths, p.Path)
	}
	if !rec.OriginPath.IsZero() {
		paths = append(paths, rec.OriginPath)
	}
	for _, p := range paths {
		at, err := docs.DocumentAt(ctx, key, p)
		switch {
		case errors.Is(err, store.ErrNotFound):
			continue
		case err != nil:
			return store.SnapshotDocumentRecord{}, err
		case at.Doc == uid:
			return at, nil
		}
	}
	// The swap is half done: the provisional document is still stored, but a real one already holds its path.
	if uid.Kind() == core.DocProvisional && !rec.OriginPath.IsZero() {
		if at, err := docs.DocumentAt(ctx, key, rec.OriginPath); err == nil {
			return at, nil
		}
	}
	return store.SnapshotDocumentRecord{}, fmt.Errorf("%w: document %s is not in the snapshot", store.ErrNotFound, uid)
}

// Moved reports whether the document a caller found for the uid it asked about is another one: a provisional
// document the first scan replaced by its real one.
func Moved(asked core.DocUID, found *store.SnapshotDocumentRecord) bool { return found.Doc != asked }
