package knowledge

import (
	"context"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

// indexFiler is what a repository offers to build stores over its index database (the daemon's RepoRuntime).
type indexFiler interface{ IndexFile() *files.IndexFile }

// storeOf finds a store of the repository the way service/scores does: the index handle or the repository when it
// is one (kit.As), else one built over its index database. ok is false when the repository has none.
func storeOf[T any](r kit.Repo, build func(f *files.IndexFile, repoID string) (T, error)) (T, bool) {
	if s, ok := kit.As[T](r.Index()); ok {
		return s, true
	}
	if s, ok := kit.As[T](r); ok {
		return s, true
	}
	if f, ok := kit.As[indexFiler](r); ok {
		if s, err := build(f.IndexFile(), r.ID().String()); err == nil {
			return s, true
		}
	}
	var zero T
	return zero, false
}

func graphOf(r kit.Repo) (store.GraphReader, bool) {
	return storeOf(r, func(f *files.IndexFile, id string) (store.GraphReader, error) { return recindex.NewGraph(f.DB(), id) })
}

func scoresOf(r kit.Repo) (store.ScoreReader, bool) {
	return storeOf(r, func(f *files.IndexFile, id string) (store.ScoreReader, error) { return recindex.NewScores(f.DB(), id) })
}

func decisionsOf(r kit.Repo) (store.DecisionReader, bool) {
	return storeOf(r, func(f *files.IndexFile, id string) (store.DecisionReader, error) {
		return recindex.NewDecisions(f.DB(), id)
	})
}

// defaultSnapshotOf is the default branch's snapshot when t answers from another copy (the main checkout's working
// tree or a linked worktree with edits of its own): the snapshot the derived tables (subsystems, scores) are built
// for. ok is false when t already answers from a branch snapshot or the default one does not resolve.
func defaultSnapshotOf(ctx context.Context, t *Target) (store.Snapshot, bool) {
	if t.Snapshot.Key.Kind == store.SnapshotBranch {
		return store.Snapshot{}, false
	}
	def, err := kit.ResolveScope(ctx, t.Repo, gen.Scope{RepoID: t.Repo.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil || def.Key == t.Snapshot.Key {
		return store.Snapshot{}, false
	}
	return def, true
}

// derivedKey is the snapshot to read a derived table from: t's own when it has rows there (has), else the default
// branch's, because the working copy only differs from it by its edits and the table is derived for the default
// branch. t's own key when neither applies, so the caller's "not found" stays honest.
func derivedKey(ctx context.Context, t *Target, has func(store.SnapshotKey) (bool, error)) (store.SnapshotKey, error) {
	own, err := has(t.Snapshot.Key)
	if err != nil || own {
		return t.Snapshot.Key, err
	}
	if def, ok := defaultSnapshotOf(ctx, t); ok {
		return def.Key, nil
	}
	return t.Snapshot.Key, nil
}

// subsystemKey is the snapshot whose subsystem table answers for t (derivedKey over the subsystems).
func subsystemKey(ctx context.Context, t *Target, sr store.SubsystemReader) (store.SnapshotKey, error) {
	return derivedKey(ctx, t, func(key store.SnapshotKey) (bool, error) {
		subs, _, err := sr.Subsystems(ctx, key, store.Page{Limit: 1})
		return len(subs) > 0, err
	})
}
