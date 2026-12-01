package kit_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const repoIDText = "01890a5d-ac96-774b-bcce-b302099a8057"

// fakeIndex serves the two IndexReader methods scope resolution uses; any other call panics on the nil embed.
type fakeIndex struct {
	store.IndexReader
	rec   store.RepositoryRecord
	snaps []store.Snapshot
	pages int
}

func (f *fakeIndex) Repository(context.Context) (store.RepositoryRecord, error) { return f.rec, nil }

// Snapshots pages one snapshot at a time, so resolution has to follow cursors.
func (f *fakeIndex) Snapshots(_ context.Context, page store.Page) ([]store.Snapshot, store.Cursor, error) {
	f.pages++
	i := 0
	if page.Cursor != "" {
		for i < len(f.snaps) && store.Cursor(f.snaps[i].Key.ViewID()) != page.Cursor {
			i++
		}
		i++
	}
	if i >= len(f.snaps) {
		return nil, "", nil
	}
	next := store.Cursor("")
	if i+1 < len(f.snaps) {
		next = store.Cursor(f.snaps[i].Key.ViewID())
	}
	return f.snaps[i : i+1], next, nil
}

type fakeRepo struct {
	kit.Repo
	id     repo.RepoID
	index  *fakeIndex
	status kit.Status
	active string
}

func (r *fakeRepo) ID() repo.RepoID          { return r.id }
func (r *fakeRepo) Index() store.IndexReader { return r.index }
func (r *fakeRepo) Status() kit.Status       { return r.status }
func (r *fakeRepo) ActiveWorktree() string   { return r.active }

func newRepo(t *testing.T, root string, snaps ...store.Snapshot) *fakeRepo {
	t.Helper()
	id, err := ids.Parse(repoIDText)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeRepo{id: id, index: &fakeIndex{
		rec:   store.RepositoryRecord{ID: id, Facts: repo.Facts{WorktreeRoot: root}, Generation: 7},
		snaps: snaps,
	}}
}

func oid(t *testing.T, hex string) core.ObjectID {
	t.Helper()
	o, err := core.ParseObjectID(hex)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestResolveScope(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	tip := oid(t, "1111111111111111111111111111111111111111")
	def := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}, Default: true, Tip: tip, State: store.SnapshotReady}
	feature := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature/x"}, State: store.SnapshotReady}
	evicted := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/old"}, State: store.SnapshotEvicted}
	mainWT := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotWorktree, Name: root}, Base: &def.Key, State: store.SnapshotReady}
	otherWT := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotWorktree, Name: other}, Base: &def.Key, State: store.SnapshotReady}
	r := newRepo(t, root, feature, evicted, otherWT, def, mainWT)

	cases := []struct {
		name  string
		scope gen.Scope
		want  store.SnapshotKey
		err   error
	}{
		{"default", gen.Scope{Kind: gen.ScopeKindDefault}, def.Key, nil},
		{"branch short", gen.Scope{Kind: gen.ScopeKindBranch, Name: "feature/x"}, feature.Key, nil},
		{"branch full", gen.Scope{Kind: gen.ScopeKindBranch, Name: "refs/heads/feature/x"}, feature.Key, nil},
		{"evicted branch", gen.Scope{Kind: gen.ScopeKindBranch, Name: "old"}, store.SnapshotKey{}, store.ErrNotFound},
		{"unknown branch", gen.Scope{Kind: gen.ScopeKindBranch, Name: "nope"}, store.SnapshotKey{}, store.ErrNotFound},
		{"worktree", gen.Scope{Kind: gen.ScopeKindWorktree, Name: other}, otherWT.Key, nil},
		{"working tree", gen.Scope{Kind: gen.ScopeKindWorkingTree}, mainWT.Key, nil},
		{"commit", gen.Scope{Kind: gen.ScopeKindCommit, Commit: tip.String()}, store.SnapshotKey{}, kit.ErrScopeCommitUnsupported},
		{"unknown kind", gen.Scope{Kind: "tag"}, store.SnapshotKey{}, gen.ErrInvalidParams},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.scope.RepoID = repoIDText
			got, err := kit.ResolveScope(t.Context(), r, c.scope)
			if c.err != nil {
				if !errors.Is(err, c.err) {
					t.Fatalf("err = %v, want %v", err, c.err)
				}
				return
			}
			if err != nil || got.Key != c.want {
				t.Fatalf("got %v, %v; want %v", got.Key, err, c.want)
			}
			// ScopeOf names the snapshot so that resolving it finds it again.
			back, err := kit.ResolveScope(t.Context(), r, kit.ScopeOf(repoIDText, &got, root))
			if err != nil || back.Key != got.Key {
				t.Fatalf("ScopeOf round trip: got %v, %v; want %v", back.Key, err, got.Key)
			}
		})
	}
	if s := kit.ScopeOf(repoIDText, &def, root); s.Kind != gen.ScopeKindDefault || s.Commit != tip.String() {
		t.Errorf("ScopeOf(default) = %+v", s)
	}
	if s := kit.ScopeOf(repoIDText, &mainWT, root); s.Kind != gen.ScopeKindWorkingTree || s.Name != "" {
		t.Errorf("ScopeOf(main worktree) = %+v", s)
	}
	if _, err := kit.ResolveScope(t.Context(), r, gen.Scope{RepoID: "01890a5d-ac96-774b-bcce-b302099a8058", Kind: gen.ScopeKindDefault}); !errors.Is(err, gen.ErrInvalidParams) {
		t.Errorf("scope of another repository: err = %v, want invalid params", err)
	}
}

func TestResolveScopeFolder(t *testing.T) {
	folder := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotFolder}, Default: true, State: store.SnapshotReady}
	r := newRepo(t, t.TempDir(), folder)
	got, err := kit.ResolveScope(t.Context(), r, gen.Scope{RepoID: repoIDText, Kind: gen.ScopeKindWorkingTree})
	if err != nil || got.Key != folder.Key {
		t.Fatalf("working_tree of a plain folder: got %v, %v; want the folder snapshot", got.Key, err)
	}
	empty := newRepo(t, t.TempDir())
	if _, err := kit.ResolveScope(t.Context(), empty, gen.Scope{RepoID: repoIDText, Kind: gen.ScopeKindDefault}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("default of an unindexed repository: err = %v, want not found", err)
	}
}

func TestResultMeta(t *testing.T) {
	at := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	snap := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}, Default: true, State: store.SnapshotReady, Generation: 3, IndexedAt: at}
	r := newRepo(t, t.TempDir(), snap)
	r.status = kit.Status{State: kit.StateIdle}
	m, err := kit.MetaOf(t.Context(), r, &snap)
	if err != nil {
		t.Fatal(err)
	}
	want := gen.ResultMeta{SnapshotID: repoIDText + "/branch:refs/heads/main@3", Generation: 7, IndexedAt: at}
	if m != want {
		t.Fatalf("meta = %+v, want %+v", m, want)
	}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	r.status.State = kit.StateIndexing
	if m, _ := kit.MetaOf(t.Context(), r, &snap); !m.Stale {
		t.Error("meta not stale while indexing")
	}
	r.status.State = kit.StateIdle
	snap.State = store.SnapshotStale
	if m, _ := kit.MetaOf(t.Context(), r, &snap); !m.Stale {
		t.Error("meta not stale for a stale snapshot")
	}
}

func TestCursors(t *testing.T) {
	if got := kit.EncodeCursor("documents.list", ""); got != "" {
		t.Fatalf("last page cursor = %q, want empty", got)
	}
	c := kit.EncodeCursor("documents.list", "row:42")
	if c == "" || c == "row:42" {
		t.Fatalf("cursor %q is not opaque", c)
	}
	if got, err := kit.DecodeCursor("documents.list", c); err != nil || got != "row:42" {
		t.Fatalf("round trip = %q, %v", got, err)
	}
	if got, err := kit.DecodeCursor("documents.list", ""); err != nil || got != "" {
		t.Fatalf("start = %q, %v", got, err)
	}
	for _, bad := range []string{"row:42", "c1.!!", kit.EncodeCursor("timeline.list", "row:42")} {
		if _, err := kit.DecodeCursor("documents.list", bad); !errors.Is(err, store.ErrInvalidCursor) {
			t.Errorf("DecodeCursor(%q) err = %v, want invalid cursor", bad, err)
		}
	}
}

func TestCallPage(t *testing.T) {
	call := &kit.Call{Method: "documents.history", Limits: kit.Limits{Default: 50, Max: 200}}
	cases := []struct {
		limit int64
		want  int
	}{{0, 50}, {-1, 50}, {10, 10}, {200, 200}, {5000, 200}}
	for _, c := range cases {
		p, err := call.Page("", c.limit)
		if err != nil || p.Limit != c.want || p.Cursor != "" {
			t.Errorf("Page(limit %d) = %+v, %v; want limit %d", c.limit, p, err, c.want)
		}
	}
	p, err := call.Page(call.Next("k"), 0)
	if err != nil || p.Cursor != "k" {
		t.Fatalf("Page(Next) = %+v, %v", p, err)
	}
	if _, err := call.Page(kit.EncodeCursor("documents.get", "k"), 0); !errors.Is(err, store.ErrInvalidCursor) {
		t.Fatalf("cursor of another op: err = %v", err)
	}
}

func TestMapError(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	cases := []struct {
		err  error
		code int64
		pc   gen.PlumbCode
		key  string
	}{
		{store.ErrNotFound, int64(gen.ErrorCodeApplicationError), gen.PlumbCodeNotFound, "error.not_found"},
		{store.ErrCursorExpired, int64(gen.ErrorCodeApplicationError), gen.PlumbCodeStaleSnapshot, "error.stale_snapshot"},
		{store.ErrInvalidCursor, int64(gen.ErrorCodeInvalidParams), gen.PlumbCodeInvalidParams, "cursor.invalid"},
		{kit.ErrRepoMissing, int64(gen.ErrorCodeApplicationError), gen.PlumbCodeRepoMissing, "error.repo_missing"},
		{kit.ErrBlobUnavailable, int64(gen.ErrorCodeApplicationError), gen.PlumbCodeBlobUnavailable, "error.blob_unavailable"},
		{kit.ErrScopeCommitUnsupported, int64(gen.ErrorCodeInvalidParams), gen.PlumbCodeInvalidParams, "scope.commit_unsupported"},
		{errors.New("disk on fire at /secret/path"), int64(gen.ErrorCodeApplicationError), gen.PlumbCodeUnavailable, "error.unavailable"},
	}
	for _, c := range cases {
		wrapped := errors.Join(errors.New("context"), c.err)
		var rpc *gen.RPCError
		if !errors.As(kit.MapError(t.Context(), log, wrapped), &rpc) {
			t.Fatalf("%v: not an RPC error", c.err)
		}
		if rpc.Code != c.code || rpc.Data == nil || rpc.Data.PlumbCode != c.pc || rpc.Data.MessageKey != c.key {
			t.Errorf("%v -> %+v %+v", c.err, rpc, rpc.Data)
		}
		if c.pc == gen.PlumbCodeUnavailable && rpc.Message != "the service could not answer" {
			t.Errorf("unknown error leaked its cause: %q", rpc.Message)
		}
	}
	for _, pass := range []error{gen.ErrInvalidParams, context.Canceled, context.DeadlineExceeded} {
		if got := kit.MapError(t.Context(), log, pass); !errors.Is(got, pass) {
			t.Errorf("MapError(%v) = %v, want it passed through", pass, got)
		}
	}
	if kit.MapError(t.Context(), log, nil) != nil {
		t.Error("MapError(nil) != nil")
	}
}

type finder interface{ Findings() int }

type indexWithFindings struct {
	store.IndexReader
}

func (indexWithFindings) Findings() int { return 3 }

func TestAs(t *testing.T) {
	var plain store.IndexReader = &fakeIndex{}
	if _, ok := kit.As[finder](plain); ok {
		t.Fatal("As found a store that is not there")
	}
	var later store.IndexReader = indexWithFindings{}
	f, ok := kit.As[finder](later)
	if !ok || f.Findings() != 3 {
		t.Fatal("As missed a store on the same handle")
	}
}

func TestResolveScopeActiveWorktree(t *testing.T) {
	root, linked := t.TempDir(), t.TempDir()
	def := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}, Default: true, State: store.SnapshotReady}
	mainWT := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotWorktree, Name: root}, Base: &def.Key, State: store.SnapshotReady}
	linkedWT := store.Snapshot{Key: store.SnapshotKey{Kind: store.SnapshotWorktree, Name: linked}, Base: &def.Key, State: store.SnapshotReady}
	r := newRepo(t, root, def, mainWT, linkedWT)
	r.active = linked
	ws := gen.Scope{RepoID: repoIDText, Kind: gen.ScopeKindWorkingTree}
	got, err := kit.ResolveScope(t.Context(), r, ws)
	if err != nil || got.Key != linkedWT.Key {
		t.Fatalf("working_tree with active linked worktree = %+v, %v; want %+v", got.Key, err, linkedWT.Key)
	}
	if s := kit.ScopeOf(repoIDText, &linkedWT, linked); s.Kind != gen.ScopeKindWorkingTree {
		t.Errorf("ScopeOf(active) = %+v", s)
	}
	if s := kit.ScopeOf(repoIDText, &mainWT, linked); s.Kind != gen.ScopeKindWorktree || s.Name != root {
		t.Errorf("ScopeOf(main while linked active) = %+v", s)
	}
	r.active = ""
	if got, err = kit.ResolveScope(t.Context(), r, ws); err != nil || got.Key != mainWT.Key {
		t.Fatalf("working_tree with no active worktree = %+v, %v; want main", got.Key, err)
	}
}
