package kit

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

const branchPrefix = "refs/heads/"

// ResolveScope finds the stored snapshot a scope names in r's index:
//
//   - default: the default snapshot;
//   - branch: the branch snapshot of Name, given short ("main") or full ("refs/heads/main");
//   - worktree: the worktree snapshot of Name, the worktree's path (as ScopeOf reports it);
//   - working_tree: the active worktree's snapshot (r.ActiveWorktree(), else the main checkout), with its
//     uncommitted changes; in a plain folder,
//     whose only snapshot is the default folder snapshot, that one;
//   - commit: not served yet (ErrScopeCommitUnsupported, answered invalid_params scope.commit_unsupported).
//
// Evicted snapshots do not count. A scope with no snapshot fails with store.ErrNotFound; a scope of another
// repository with gen.ErrInvalidParams.
func ResolveScope(ctx context.Context, r Repo, s gen.Scope) (store.Snapshot, error) {
	if s.RepoID != r.ID().String() {
		return store.Snapshot{}, fmt.Errorf("%w: scope.repo_id %q is not repository %s", gen.ErrInvalidParams, s.RepoID, r.ID())
	}
	var match func(*store.Snapshot) bool
	var mainRoot string
	switch s.Kind {
	case gen.ScopeKindDefault:
		match = func(sn *store.Snapshot) bool { return sn.Default }
	case gen.ScopeKindBranch:
		full := s.Name
		if !strings.HasPrefix(full, branchPrefix) {
			full = branchPrefix + full
		}
		match = func(sn *store.Snapshot) bool { return sn.Key.Kind == store.SnapshotBranch && sn.Key.Name == full }
	case gen.ScopeKindWorktree:
		want := resolvedPath(s.Name)
		match = func(sn *store.Snapshot) bool {
			return sn.Key.Kind == store.SnapshotWorktree && resolvedPath(sn.Key.Name) == want
		}
	case gen.ScopeKindWorkingTree:
		rec, err := r.Index().Repository(ctx)
		if err != nil {
			return store.Snapshot{}, err
		}
		mainRoot = ActiveRoot(r, &rec)
		root := resolvedPath(mainRoot)
		match = func(sn *store.Snapshot) bool {
			return sn.Key.Kind == store.SnapshotWorktree && resolvedPath(sn.Key.Name) == root
		}
	case gen.ScopeKindCommit:
		return store.Snapshot{}, ErrScopeCommitUnsupported
	default:
		return store.Snapshot{}, fmt.Errorf("%w: unknown scope kind %q", gen.ErrInvalidParams, s.Kind)
	}
	var def *store.Snapshot
	page := store.Page{}.Normalize()
	for {
		snaps, next, err := r.Index().Snapshots(ctx, page)
		if err != nil {
			return store.Snapshot{}, err
		}
		for i := range snaps {
			sn := &snaps[i]
			if sn.State == store.SnapshotEvicted {
				continue
			}
			if match(sn) {
				return *sn, nil
			}
			if sn.Default {
				d := *sn
				def = &d
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if s.Kind == gen.ScopeKindWorkingTree && def != nil && def.Key.Kind == store.SnapshotFolder {
		return *def, nil
	}
	return store.Snapshot{}, fmt.Errorf("%w: no snapshot for scope %s %q", store.ErrNotFound, s.Kind, s.Name)
}

// CheckedOutBranch is the short name of the branch the working copy is on, when that branch is not the default
// branch; "" when it is the default branch, when HEAD is detached, or when git cannot say. The working copy is the
// active worktree (ActiveRoot): the one the working_tree scope reads. Plumb opens on it, as Xcode, GitHub Desktop
// and Tower do, so a repository whose real work sits on a feature branch does not open on a stub default branch.
func CheckedOutBranch(ctx context.Context, r Repo) string {
	rec, err := r.Index().Repository(ctx)
	if err != nil {
		return ""
	}
	root := resolvedPath(ActiveRoot(r, &rec))
	wts, err := r.Source().Worktrees(ctx)
	if err != nil {
		return ""
	}
	var branch string
	for i := range wts {
		if wt := &wts[i]; !wt.Bare && !wt.Detached && resolvedPath(wt.Path) == root {
			branch = strings.TrimPrefix(wt.Branch, branchPrefix)
		}
	}
	if branch == "" {
		return ""
	}
	def := strings.TrimPrefix(rec.Facts.DefaultRef, branchPrefix)
	def = strings.TrimPrefix(def, "origin/")
	if ds, err := ResolveScope(ctx, r, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault}); err == nil && ds.Key.Kind == store.SnapshotBranch {
		def = strings.TrimPrefix(ds.Key.Name, branchPrefix)
	}
	if branch == def {
		return ""
	}
	return branch
}

// OpenScope is the scope a repository opens on, resolved once here so the Mac app, the iPhone reader, MCP and
// Today agree: the working copy (kind working_tree, Name the branch it is on) when it is on a branch other than the
// default one and has been indexed, else the default branch. The snapshot is the one the scope names.
func OpenScope(ctx context.Context, r Repo) (gen.Scope, store.Snapshot, error) {
	id := r.ID().String()
	if branch := CheckedOutBranch(ctx, r); branch != "" {
		snap, err := ResolveScope(ctx, r, gen.Scope{RepoID: id, Kind: gen.ScopeKindWorkingTree})
		if err == nil {
			sc := ScopeOf(id, &snap, "")
			sc = gen.Scope{RepoID: id, Kind: gen.ScopeKindWorkingTree, Name: branch, Commit: sc.Commit}
			return sc, snap, nil
		}
		if !errors.Is(err, store.ErrNotFound) {
			return gen.Scope{}, store.Snapshot{}, err
		}
	}
	snap, err := ResolveScope(ctx, r, gen.Scope{RepoID: id, Kind: gen.ScopeKindDefault})
	if err != nil {
		return gen.Scope{}, store.Snapshot{}, err
	}
	return ScopeOf(id, &snap, ""), snap, nil
}

// ActiveRoot is the root of r's active worktree: r.ActiveWorktree(), falling back to the main checkout
// (rec.Facts.WorktreeRoot) when that is "".
func ActiveRoot(r Repo, rec *store.RepositoryRecord) string {
	if a := r.ActiveWorktree(); a != "" {
		return a
	}
	return rec.Facts.WorktreeRoot
}

// ScopeOf is the scope a client uses for snap of repository repoID; activeRoot is the active worktree's path
// (ActiveRoot), whose worktree snapshot is the working_tree scope. Commit carries the snapshot's tip.
// ResolveScope(ScopeOf(snap)) finds snap again.
func ScopeOf(repoID string, snap *store.Snapshot, activeRoot string) gen.Scope {
	s := gen.Scope{RepoID: repoID}
	if !snap.Tip.IsZero() {
		s.Commit = snap.Tip.String()
	}
	switch {
	case snap.Default:
		s.Kind = gen.ScopeKindDefault
	case snap.Key.Kind == store.SnapshotBranch:
		s.Kind, s.Name = gen.ScopeKindBranch, strings.TrimPrefix(snap.Key.Name, branchPrefix)
	case snap.Key.Kind == store.SnapshotWorktree && activeRoot != "" && resolvedPath(snap.Key.Name) == resolvedPath(activeRoot):
		s.Kind = gen.ScopeKindWorkingTree
	case snap.Key.Kind == store.SnapshotWorktree:
		s.Kind, s.Name = gen.ScopeKindWorktree, snap.Key.Name
	default:
		s.Kind = gen.ScopeKindCommit
	}
	return s
}

// resolvedPath compares paths the way the indexer does (pipeline.activeWorktree): symlinks resolved when the path
// exists, else cleaned.
func resolvedPath(p string) string {
	if p == "" {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// ResultMeta is a result's _meta (AM1 §5.4) for data read from snap: snapshot_id names the snapshot at its
// generation, generation is the index's publish count, indexed_at the snapshot's, and stale is true while a job
// runs on the repository or the snapshot itself is not ready. indexing carries the run's progress while the first
// index is pending (IndexPending): an empty answer may only be not indexed yet.
func ResultMeta(rec *store.RepositoryRecord, snap *store.Snapshot, st *Status) gen.ResultMeta {
	stale := st.State == StateIndexing || snap.State != store.SnapshotReady
	meta := gen.ResultMeta{
		SnapshotID: fmt.Sprintf("%s/%s@%d", rec.ID, snap.Key.ViewID(), snap.Generation),
		Generation: rec.Generation,
		IndexedAt:  snap.IndexedAt.UTC(),
		Stale:      stale,
	}
	if IndexPending(st, true) {
		p := ProgressOf(rec.ID.String(), st)
		meta.Indexing = &p
	}
	return meta
}

// MetaOf reads r's repository record and status and returns ResultMeta for snap.
func MetaOf(ctx context.Context, r Repo, snap *store.Snapshot) (gen.ResultMeta, error) {
	rec, err := r.Index().Repository(ctx)
	if err != nil {
		return gen.ResultMeta{}, err
	}
	st := r.Status()
	meta := ResultMeta(&rec, snap, &st)
	if meta.Indexing == nil && st.State == StateIndexing && SnapshotDeriving(r, snap.Key) {
		p := ProgressOf(rec.ID.String(), &st)
		meta.Indexing = &p
	}
	return meta, nil
}
