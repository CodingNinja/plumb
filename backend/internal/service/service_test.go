package service

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/server"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// testClock is a clock the test moves.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fakeRuntime serves only Clock and Logger: the handlers under test never reach a repository.
type fakeRuntime struct {
	kit.Runtime
	clock *testClock
}

func (r *fakeRuntime) Clock() clock.Clock   { return r.clock }
func (r *fakeRuntime) Logger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func newRuntime() *fakeRuntime {
	return &fakeRuntime{clock: &testClock{now: time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)}}
}

func op(method string, h kit.Handler) func() kit.Contribution {
	return func() kit.Contribution { return kit.Op{Pack: kit.CorePack, Version: "1", Method: method, Handler: h} }
}

func ok(context.Context, *kit.Call, func(any) error) (any, error) {
	return map[string]bool{"ok": true}, nil
}

type overlays struct{ kit.Provider }

func (overlays) Overlays(context.Context, kit.Repo, store.Snapshot, core.DocUID, core.ContentOID, store.Page) ([]gen.ReaderOverlay, store.Cursor, error) {
	return nil, "", nil
}

func provider(pack, id string) func() kit.Contribution {
	return func() kit.Contribution {
		return overlays{kit.Provider{Pack: pack, Version: "1", Kind: kit.KindOverlayProvider, ID: id}}
	}
}

func topic(t gen.Topic) func() kit.Contribution {
	return func() kit.Contribution {
		return kit.Topic{Pack: kit.CorePack, Version: "1", Topic: t, Source: func(kit.Runtime) session.TopicSource {
			return session.TopicSourceFunc(func(context.Context, *session.TopicRequest) (*session.TopicStream, error) {
				return nil, errors.New("not used")
			})
		}}
	}
}

func TestBuildRefusesDuplicates(t *testing.T) {
	cases := []struct {
		name string
		fns  []func() kit.Contribution
		want string
	}{
		{"method", []func() kit.Contribution{op(gen.MethodReposList, ok), op(gen.MethodReposList, ok)}, "op repos.list contributed twice"},
		{"topic", []func() kit.Contribution{topic(gen.TopicRepos), topic(gen.TopicRepos)}, "topic repos contributed twice"},
		{"provider id", []func() kit.Contribution{provider("core", "pins"), provider("ruby", "pins")}, "overlay-provider pins contributed twice (packs core and ruby)"},
		{"no pack", []func() kit.Contribution{provider("", "pins")}, "does not name its pack and version"},
		{"not a catalogue method", []func() kit.Contribution{op("documents.nope", ok)}, `"documents.nope" is not a catalogue method`},
		{"not a request", []func() kit.Contribution{op(gen.MethodSessionHello, ok)}, "is not a client request"},
		{"nil handler", []func() kit.Contribution{op(gen.MethodReposList, nil)}, "nil handler"},
		{"unknown topic", []func() kit.Contribution{topic("nope")}, "is not a catalogue topic"},
		{"nil", []func() kit.Contribution{func() kit.Contribution { return nil }}, "nil contribution"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := build(newRuntime(), c.fns)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to mention %q", err, c.want)
			}
		})
	}
	// The same kind of provider with different ids, and the same id under different kinds, are fine.
	cat, err := build(newRuntime(), []func() kit.Contribution{provider("core", "pins"), provider("core", "claims"), op(gen.MethodReposList, ok)})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(kit.All[kit.OverlayProvider](cat)); got != 2 {
		t.Fatalf("All[OverlayProvider] = %d, want 2", got)
	}
	if got := len(kit.All[kit.DetailEnricher](cat)); got != 0 {
		t.Fatalf("All[DetailEnricher] = %d, want 0", got)
	}
}

func TestRegisterAndBuild(t *testing.T) {
	mu.Lock()
	saved := makes
	makes = nil
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		makes = saved
		mu.Unlock()
	})
	calls := 0
	Register(func() kit.Contribution {
		calls++
		return kit.Op{Pack: kit.CorePack, Version: "1", Method: gen.MethodReposList, Handler: ok}
	})
	for range 2 {
		cat, err := Build(newRuntime())
		if err != nil {
			t.Fatal(err)
		}
		if _, bound := cat.Ops()[gen.MethodReposList]; !bound {
			t.Fatal("registered op not bound")
		}
	}
	if calls != 2 {
		t.Fatalf("constructor called %d times for 2 builds", calls)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Register(nil) did not panic")
		}
	}()
	Register(nil)
}

// dispatcher binds like a session does: the generated table (whose session-layer ops a session serves itself;
// they are never called here), then config.Ops overrides.
func dispatcher(t *testing.T, cfg *session.Config) (*dispatch.Dispatcher, *gen.Principal) {
	t.Helper()
	d := dispatch.New(nil, server.LocalAuthorizer(), slog.New(slog.DiscardHandler))
	for method, h := range cfg.Ops {
		d.Override(method, h)
	}
	p, _ := server.LocalOwner("tester")
	return d, &p
}

func TestOpsBoundOnlyWhenRegistered(t *testing.T) {
	cat, err := build(newRuntime(), []func() kit.Contribution{
		op(gen.MethodReposList, ok),
		op(gen.MethodDocumentsGet, func(context.Context, *kit.Call, func(any) error) (any, error) {
			return nil, store.ErrNotFound
		}),
		topic(gen.TopicDocumentsDetail),
	})
	if err != nil {
		t.Fatal(err)
	}
	base := session.Config{Ops: map[string]gen.Handler[*gen.Principal]{gen.MethodSystemPing: func(context.Context, *gen.Principal, func(any) error) (any, error) {
		return "pong", nil
	}}}
	cfg := SessionConfig(&base, cat)
	if len(base.Ops) != 1 {
		t.Fatal("SessionConfig changed the base config's ops")
	}
	if _, ok := cfg.Topics[gen.TopicDocumentsDetail]; !ok || len(cfg.Topics) != 1 {
		t.Fatalf("topics = %v, want documents.detail only", cfg.Topics)
	}
	d0, p := dispatcher(t, &session.Config{})
	want := append(d0.Allowed(t.Context(), p), gen.MethodReposList, gen.MethodDocumentsGet)
	d, _ := dispatcher(t, &cfg)
	got := d.Allowed(t.Context(), p)
	slices.Sort(got)
	slices.Sort(want)
	want = slices.Compact(want)
	if !slices.Equal(got, want) {
		t.Fatalf("welcome ops = %v, want %v", got, want)
	}
	if _, rpcErr := d.Call(t.Context(), p, gen.MethodReposList, nil); rpcErr != nil {
		t.Fatalf("repos.list: %+v", rpcErr)
	}
	for _, unbound := range []string{gen.MethodReposSummary, gen.MethodFindingsList, gen.MethodDocumentsOverlays} {
		_, rpcErr := d.Call(t.Context(), p, unbound, nil)
		if rpcErr == nil || rpcErr.Code != int64(gen.ErrorCodeMethodNotFound) {
			t.Errorf("%s: %+v, want method not found", unbound, rpcErr)
		}
	}
	_, rpcErr := d.Call(t.Context(), p, gen.MethodDocumentsGet, nil)
	if rpcErr == nil || rpcErr.Data == nil || rpcErr.Data.PlumbCode != gen.PlumbCodeNotFound {
		t.Fatalf("documents.get with a store ErrNotFound: %+v, want plumb_code not_found", rpcErr)
	}
}

func TestIdempotentReplay(t *testing.T) {
	rt := newRuntime()
	var runs atomic.Int64
	var fail atomic.Bool
	write := func(_ context.Context, call *kit.Call, decode func(any) error) (any, error) {
		var params gen.ReposSetWatchingParams
		if err := kit.DecodeParams(decode, &params); err != nil {
			return nil, err
		}
		if fail.Load() {
			return nil, errors.New("writer lane closed")
		}
		n := runs.Add(1)
		return map[string]any{"run": n, "paused": params.Paused, "trace": call.Meta.TraceID}, nil
	}
	cat, err := build(rt, []func() kit.Contribution{op(gen.MethodReposSetWatching, write)})
	if err != nil {
		t.Fatal(err)
	}
	cfg := SessionConfig(&session.Config{}, cat)
	d, p := dispatcher(t, &cfg)
	call := func(params string) (any, *gen.RPCError) {
		return d.Call(t.Context(), p, gen.MethodReposSetWatching, jsontext.Value(params))
	}
	first, rpcErr := call(`{"paused":true,"_meta":{"idempotency_key":"k1","trace_id":"t1"}}`)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	// The same key and params (members reordered, other _meta) gets the first result without running again.
	again, rpcErr := call(`{"_meta":{"trace_id":"t2","idempotency_key":"k1"},"paused":true}`)
	if rpcErr != nil || runs.Load() != 1 || again.(map[string]any)["run"] != first.(map[string]any)["run"] {
		t.Fatalf("repeat: %v %+v, runs %d", again, rpcErr, runs.Load())
	}
	// The same key with other params is a conflict.
	if _, rpcErr := call(`{"paused":false,"_meta":{"idempotency_key":"k1"}}`); rpcErr == nil || rpcErr.Data.PlumbCode != gen.PlumbCodeConflict {
		t.Fatalf("reused key: %+v, want conflict", rpcErr)
	}
	// Another key runs.
	if _, rpcErr := call(`{"paused":false,"_meta":{"idempotency_key":"k2"}}`); rpcErr != nil || runs.Load() != 2 {
		t.Fatalf("second key: %+v, runs %d", rpcErr, runs.Load())
	}
	// A failed first attempt is forgotten: the retry runs. The failure reaches the client as unavailable.
	fail.Store(true)
	if _, rpcErr := call(`{"paused":true,"_meta":{"idempotency_key":"k3"}}`); rpcErr == nil || rpcErr.Data.PlumbCode != gen.PlumbCodeUnavailable {
		t.Fatalf("failed write: %+v, want unavailable", rpcErr)
	}
	fail.Store(false)
	if _, rpcErr := call(`{"paused":true,"_meta":{"idempotency_key":"k3"}}`); rpcErr != nil || runs.Load() != 3 {
		t.Fatalf("retry after failure: %+v, runs %d", rpcErr, runs.Load())
	}
	// Params that break the schema are invalid_params, and the key stays unused.
	if _, rpcErr := call(`{"paused":"yes","_meta":{"idempotency_key":"k4"}}`); rpcErr == nil || rpcErr.Data.PlumbCode != gen.PlumbCodeInvalidParams {
		t.Fatalf("bad params: %+v, want invalid_params", rpcErr)
	}
	// After 24 h the key is forgotten and runs again.
	rt.clock.Advance(kit.IdempotencyRetention)
	if _, rpcErr := call(`{"paused":true,"_meta":{"idempotency_key":"k1"}}`); rpcErr != nil || runs.Load() != 4 {
		t.Fatalf("key after retention: %+v, runs %d", rpcErr, runs.Load())
	}
}
