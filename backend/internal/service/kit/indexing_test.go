package kit_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// oneRepoRuntime serves one repository (and Clock, Logger): enough for the wrappers and Call.Scope.
type oneRepoRuntime struct {
	kit.Runtime
	repo *fakeRepo
}

func (r *oneRepoRuntime) Repo(_ context.Context, id string) (kit.Repo, error) {
	if id != r.repo.id.String() {
		return nil, kit.ErrRepoMissing
	}
	return r.repo, nil
}
func (r *oneRepoRuntime) Clock() clock.Clock   { return clock.Fixed(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)) }
func (r *oneRepoRuntime) Logger() *slog.Logger { return slog.New(slog.DiscardHandler) }

// connectionsNotFound is a documents.connections handler that resolves the scope, then fails as a document the
// snapshot does not hold does (store.ErrNotFound).
func connectionsNotFound(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsConnectionsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if _, _, err := call.Scope(ctx, p.Scope); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("%w: document is not in the snapshot", store.ErrNotFound)
}

func callConnections(t *testing.T, r *fakeRepo) error {
	t.Helper()
	cat, err := kit.NewCatalogue(&oneRepoRuntime{repo: r}, kit.Op{
		Pack: kit.CorePack, Version: "1", Method: gen.MethodDocumentsConnections, Handler: connectionsNotFound,
		Limits: kit.Limits{Default: 10, Max: 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]any{
		"scope":   map[string]any{"repo_id": repoIDText, "kind": "default"},
		"doc_uid": "d_01890a5dac96774bbccdb302099a8057", "direction": "both",
	})
	if err != nil {
		t.Fatal(err)
	}
	h := cat.Ops()[gen.MethodDocumentsConnections]
	_, err = h(t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(params, v) })
	return err
}

func plumbCode(t *testing.T, err error) (gen.PlumbCode, *gen.ErrorData) {
	t.Helper()
	var rpcErr *gen.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Data == nil {
		t.Fatalf("error %v is not an application error", err)
	}
	return rpcErr.Data.PlumbCode, rpcErr.Data
}

// TestNotFoundWhileFirstIndexRunsIsIndexing: an op on a repository mid-index (its first index running, or the scope's
// snapshot not built yet) answers plumb_code indexing with the run's progress, not not_found; the same op on an idle
// repository, or during a later index of one the daemon has finished, answers not_found.
func TestNotFoundWhileFirstIndexRunsIsIndexing(t *testing.T) {
	snap := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}, Default: true, State: store.SnapshotReady}
	indexedAt := time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		snaps  []store.Snapshot
		status kit.Status
		want   gen.PlumbCode
	}{
		{"first index running", []store.Snapshot{snap}, kit.Status{State: kit.StateIndexing, Phase: "parse", Done: 412, Total: 2300}, gen.PlumbCodeIndexing},
		{"no snapshot yet", nil, kit.Status{State: kit.StateIndexing, Phase: "cold", IndexedAt: indexedAt}, gen.PlumbCodeIndexing},
		{"idle", []store.Snapshot{snap}, kit.Status{State: kit.StateIdle, IndexedAt: indexedAt}, gen.PlumbCodeNotFound},
		{"idle, no snapshot", nil, kit.Status{State: kit.StateIdle}, gen.PlumbCodeNotFound},
		{"later index of an indexed repository", []store.Snapshot{snap}, kit.Status{State: kit.StateIndexing, Phase: "parse", IndexedAt: indexedAt}, gen.PlumbCodeNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepo(t, t.TempDir(), tc.snaps...)
			r.status = tc.status
			code, data := plumbCode(t, callConnections(t, r))
			if code != tc.want {
				t.Fatalf("plumb_code = %s, want %s", code, tc.want)
			}
			if code != gen.PlumbCodeIndexing {
				return
			}
			if !data.Retryable || data.MessageKey != "error.indexing" {
				t.Errorf("data = %+v, want retryable error.indexing", data)
			}
			if tc.status.Total > 0 && (data.Details["done"] != "412" || data.Details["total"] != "2300" || data.Details["phase"] != "parse") {
				t.Errorf("details = %v, want phase parse, done 412, total 2300", data.Details)
			}
			if tc.status.Phase == "cold" && data.Details["phase"] != "identify" {
				t.Errorf("phase = %q, want identify for a daemon job phase", data.Details["phase"])
			}
		})
	}
}

// TestResultMetaCarriesIndexingWhileFirstIndexRuns: an answer read during the first index carries _meta.indexing, so
// a client can tell an empty list that is not indexed yet from a real empty one.
func TestResultMetaCarriesIndexingWhileFirstIndexRuns(t *testing.T) {
	snap := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}, Default: true, State: store.SnapshotReady}
	r := newRepo(t, t.TempDir(), snap)
	r.status = kit.Status{State: kit.StateIndexing, Phase: "derive", Done: 3, Total: 9}
	m, err := kit.MetaOf(t.Context(), r, &snap)
	if err != nil {
		t.Fatal(err)
	}
	if m.Indexing == nil || m.Indexing.Phase != gen.IndexPhaseDerive || m.Indexing.Done != 3 || m.Indexing.Total != 9 {
		t.Fatalf("meta.indexing = %+v, want derive 3 of 9", m.Indexing)
	}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	r.status = kit.Status{State: kit.StateIdle, IndexedAt: time.Now()}
	if m, _ := kit.MetaOf(t.Context(), r, &snap); m.Indexing != nil {
		t.Errorf("meta.indexing = %+v on an idle repository", m.Indexing)
	}
}

// derivingRepo is a repository whose snapshots in waiting are still to be derived in the background (ix-02).
type derivingRepo struct {
	*fakeRepo
	waiting     map[store.SnapshotKey]bool
	prioritised []store.SnapshotKey
}

func (r *derivingRepo) SnapshotDeriving(key store.SnapshotKey) bool { return r.waiting[key] }
func (r *derivingRepo) PrioritiseSnapshot(key store.SnapshotKey) {
	r.prioritised = append(r.prioritised, key)
}

type derivingRuntime struct {
	oneRepoRuntime
	r *derivingRepo
}

func (rt *derivingRuntime) Repo(_ context.Context, id string) (kit.Repo, error) {
	if id != rt.r.id.String() {
		return nil, kit.ErrRepoMissing
	}
	return rt.r, nil
}

// TestSnapshotDerivingInTheBackgroundIsIndexing: after the first index (IndexedAt set) a read of a snapshot that
// still waits for its background derive answers indexing, not not_found, carries _meta.indexing, and asks for that
// snapshot to be derived next; once derived its not_found is real again.
func TestSnapshotDerivingInTheBackgroundIsIndexing(t *testing.T) {
	snap := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}, Default: true, State: store.SnapshotReady}
	r := &derivingRepo{fakeRepo: newRepo(t, t.TempDir(), snap), waiting: map[store.SnapshotKey]bool{snap.Key: true}}
	r.status = kit.Status{State: kit.StateIndexing, Phase: "derive", IndexedAt: time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC)}
	call := func() error {
		t.Helper()
		rt := &derivingRuntime{oneRepoRuntime: oneRepoRuntime{repo: r.fakeRepo}, r: r}
		cat, err := kit.NewCatalogue(rt, kit.Op{
			Pack: kit.CorePack, Version: "1", Method: gen.MethodDocumentsConnections, Handler: connectionsNotFound,
			Limits: kit.Limits{Default: 10, Max: 100},
		})
		if err != nil {
			t.Fatal(err)
		}
		params, _ := json.Marshal(map[string]any{
			"scope":   map[string]any{"repo_id": repoIDText, "kind": "default"},
			"doc_uid": "d_01890a5dac96774bbccdb302099a8057", "direction": "both",
		})
		_, err = cat.Ops()[gen.MethodDocumentsConnections](t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(params, v) })
		return err
	}
	if code, _ := plumbCode(t, call()); code != gen.PlumbCodeIndexing {
		t.Fatalf("plumb_code = %s, want indexing for a snapshot still deriving", code)
	}
	if len(r.prioritised) != 1 || r.prioritised[0] != snap.Key {
		t.Fatalf("prioritised %v, want the snapshot read", r.prioritised)
	}
	m, err := kit.MetaOf(t.Context(), r, &snap)
	if err != nil {
		t.Fatal(err)
	}
	if m.Indexing == nil || m.Indexing.Phase != gen.IndexPhaseDerive {
		t.Fatalf("meta.indexing = %+v, want the derive phase", m.Indexing)
	}
	r.waiting = nil
	if code, _ := plumbCode(t, call()); code != gen.PlumbCodeNotFound {
		t.Fatalf("plumb_code = %s, want not_found once derived", code)
	}
	if m, _ := kit.MetaOf(t.Context(), r, &snap); m.Indexing != nil {
		t.Errorf("meta.indexing = %+v once derived", m.Indexing)
	}
}
