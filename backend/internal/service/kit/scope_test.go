package kit_test

import (
	"context"
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// checkoutSource answers the one git question the open scope asks: which branch each worktree is on.
type checkoutSource struct {
	repo.Full
	wts []repo.Worktree
}

func (s checkoutSource) Worktrees(context.Context) ([]repo.Worktree, error) { return s.wts, nil }

type checkoutRepo struct {
	*fakeRepo
	src checkoutSource
}

func (r checkoutRepo) Source() repo.Full { return r.src }

// A repository whose working copy is on a feature branch opens on the working copy and names the branch; on the
// default branch, or with a detached HEAD, it opens on the default branch as before.
func TestOpenScopeCheckedOutBranch(t *testing.T) {
	root := t.TempDir()
	def := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}, Default: true, State: store.SnapshotReady}
	wt := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotWorktree, Name: root}, Base: &def.Key, State: store.SnapshotReady}
	cases := []struct {
		name     string
		branch   string
		detached bool
		snaps    []store.Snapshot
		want     gen.ScopeKind
		wantName string
	}{
		{"feature branch", "refs/heads/feature/x", false, []store.Snapshot{def, wt}, gen.ScopeKindWorkingTree, "feature/x"},
		{"default branch", "refs/heads/main", false, []store.Snapshot{def, wt}, gen.ScopeKindDefault, "main"},
		{"detached head", "", true, []store.Snapshot{def, wt}, gen.ScopeKindDefault, "main"},
		{"working copy not indexed yet", "refs/heads/feature/x", false, []store.Snapshot{def}, gen.ScopeKindDefault, "main"},
	}
	for _, c := range cases {
		r := checkoutRepo{newRepo(t, root, c.snaps...), checkoutSource{wts: []repo.Worktree{{Path: root, Branch: c.branch, Detached: c.detached, Main: true}}}}
		sc, snap, err := kit.OpenScope(t.Context(), r)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if sc.Kind != c.want {
			t.Errorf("%s: scope %+v, want kind %s", c.name, sc, c.want)
		}
		if c.want == gen.ScopeKindWorkingTree && (sc.Name != c.wantName || snap.Key != wt.Key) {
			t.Errorf("%s: scope %+v on %+v, want the working copy named %q", c.name, sc, snap.Key, c.wantName)
		}
		if c.want == gen.ScopeKindDefault && snap.Key != def.Key {
			t.Errorf("%s: snapshot %+v, want the default", c.name, snap.Key)
		}
	}
}
