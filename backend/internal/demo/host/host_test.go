package host

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

var asOf = time.Date(2026, 10, 23, 9, 0, 0, 0, time.UTC)

func testWorld() *world.World {
	return &world.World{
		Manifest: world.Manifest{Kind: "plumb-demo", AsOf: asOf},
		Repos: []world.Repo{
			{ID: "r_aaa", LastSnapshot: asOf.Add(-2 * time.Minute)},
			{ID: "r_bbb", LastSnapshot: asOf.Add(-48 * time.Hour), ResultsStale: true},
			{ID: "r_empty"},
		},
	}
}

// tickArea serves system.ping (echo) and system.ticks from the bus; Step publishes one tick.
type tickArea struct {
	name string
	h    *Host
}

func (a *tickArea) Name() string { return a.name }

func (a *tickArea) Register(r *Registry) error {
	a.h = r.Host()
	r.Handle(gen.MethodSystemPing, func(_ context.Context, _ *gen.Principal, decode func(any) error) (any, error) {
		p := new(gen.SystemPingParams)
		if err := decode(p); err != nil {
			return nil, err
		}
		return &gen.SystemPingResult{Nonce: p.Nonce}, nil
	})
	r.Topic(gen.TopicSystemTicks, r.Host().Bus().Source(gen.TopicSystemTicks, BusTopic{
		Key: func(*session.TopicRequest) (string, error) { return "", nil },
		Snapshot: func(context.Context, *session.TopicRequest) (gen.TopicSnapshot, error) {
			return &gen.SystemTicksSnapshot{Tick: 0}, nil
		},
	}))
	return nil
}

func (a *tickArea) Step(_ context.Context, n int64) {
	a.h.Bus().Publish(gen.TopicSystemTicks, "", gen.EventKindSystemTickV1, &gen.SystemTick{Tick: n, At: a.h.Clock().Now()})
}

func newHost(t *testing.T, cfg *Config, areas ...Area) *Host {
	t.Helper()
	if cfg.World == nil {
		cfg.World = testWorld()
	}
	h, err := New(cfg, areas...)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestNewRejectsBadRegistrations(t *testing.T) {
	bad := []struct {
		name string
		reg  func(r *Registry)
		want string
	}{
		{"unknown method", func(r *Registry) {
			r.Handle("no.such", func(context.Context, *gen.Principal, func(any) error) (any, error) { return nil, nil })
		}, "not a catalogue method"},
		{"notification", func(r *Registry) {
			r.Handle(gen.MethodSubEvent, func(context.Context, *gen.Principal, func(any) error) (any, error) { return nil, nil })
		}, "not a client request"},
		{"nil handler", func(r *Registry) { r.Handle(gen.MethodSystemPing, nil) }, "nil handler"},
		{"unknown topic", func(r *Registry) { r.Topic("no.topic", session.TopicSourceFunc(nil)) }, "not a catalogue topic"},
	}
	for _, tc := range bad {
		_, err := New(&Config{World: testWorld()}, funcArea{"a", tc.reg})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: New = %v, want %q", tc.name, err, tc.want)
		}
	}
	ping := func(r *Registry) {
		r.Handle(gen.MethodSystemPing, func(context.Context, *gen.Principal, func(any) error) (any, error) { return nil, nil })
	}
	if _, err := New(&Config{World: testWorld()}, funcArea{"a", ping}, funcArea{"b", ping}); err == nil || !strings.Contains(err.Error(), "already bound by area a") {
		t.Errorf("two areas binding one method: %v", err)
	}
	if _, err := New(&Config{World: testWorld()}, funcArea{"a", ping}, funcArea{"a", func(*Registry) {}}); err == nil || !strings.Contains(err.Error(), "two areas named") {
		t.Errorf("duplicate area name: %v", err)
	}
	if _, err := New(&Config{World: testWorld()}, funcArea{"a", func(*Registry) {}}, failArea{}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("Register error: %v", err)
	}
	if _, err := New(&Config{World: testWorld(), Fail: map[string]gen.PlumbCode{"no.such": gen.PlumbCodeNotFound}}); err == nil {
		t.Error("-demo-fail with an unknown method was accepted")
	}
	if _, err := New(&Config{World: testWorld(), Fail: map[string]gen.PlumbCode{gen.MethodSystemPing: "nope"}}); err == nil {
		t.Error("-demo-fail with an unknown plumb_code was accepted")
	}
	if _, err := New(&Config{}); err == nil {
		t.Error("New without a world was accepted")
	}
}

type funcArea struct {
	name string
	reg  func(*Registry)
}

func (f funcArea) Name() string { return f.name }

func (f funcArea) Register(r *Registry) error { f.reg(r); return nil }

type failArea struct{}

func (failArea) Name() string             { return "z" }
func (failArea) Register(*Registry) error { return errors.New("boom") }

func TestOffsetClockStartsAtAsOfAndAdvances(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHost(t, &Config{})
		if got := h.Clock().Now(); !got.Equal(asOf) {
			t.Fatalf("demo clock = %v, want as_of %v", got, asOf)
		}
		time.Sleep(90 * time.Second)
		if got := h.Clock().Now(); !got.Equal(asOf.Add(90 * time.Second)) {
			t.Errorf("after 90 s the demo clock = %v", got)
		}
		start := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
		if got := newHost(t, &Config{Start: start}).Clock().Now(); !got.Equal(start) {
			t.Errorf("Start: clock = %v, want %v", got, start)
		}
		if got := newHost(t, &Config{Live: true}).Clock().Now(); !got.Equal(time.Now().UTC()) {
			t.Errorf("Live: clock = %v, want the real clock", got)
		}
	})
}

func TestMeta(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHost(t, &Config{})
		m, ok := h.Meta("r_aaa")
		want := gen.ResultMeta{SnapshotID: "snap_aaa_1", Generation: 1, IndexedAt: asOf.Add(-2 * time.Minute)}
		if !ok || m != want {
			t.Errorf("Meta(r_aaa) = %+v %v, want %+v", m, ok, want)
		}
		if m, _ := h.Meta("r_bbb"); !m.Stale {
			t.Error("r_bbb results should be stale")
		}
		if _, ok := h.Meta("r_empty"); ok {
			t.Error("a never-indexed repo has _meta")
		}
		if _, ok := h.Meta("r_none"); ok {
			t.Error("an unknown repo has _meta")
		}
		time.Sleep(time.Minute)
		h.SetStale("r_aaa", true)
		m, _ = h.Reindexed("r_aaa")
		want = gen.ResultMeta{SnapshotID: "snap_aaa_2", Generation: 2, IndexedAt: asOf.Add(time.Minute)}
		if m != want {
			t.Errorf("Reindexed = %+v, want %+v", m, want)
		}
	})
}

func TestJudgments(t *testing.T) {
	record := func() (*Judgments, Judgment, *atomic.Int32) {
		j := newJudgments(fixedClock(asOf))
		var undone atomic.Int32
		rec := j.Record("finding.dismiss", []string{"f1", "f2"}, func() error { undone.Add(1); return nil })
		return j, rec, &undone
	}
	j1, a, undone := record()
	_, b, _ := record()
	if a.ID != b.ID || !strings.HasPrefix(a.ID, "jdg_") {
		t.Errorf("ids %q and %q: want the same deterministic id", a.ID, b.ID)
	}
	if c := j1.Record("finding.dismiss", []string{"f1", "f2"}, nil); c.ID == a.ID {
		t.Error("a second identical judgment reused the id")
	}
	if !j1.Hidden("f1") || j1.Hidden("f3") {
		t.Error("Hidden: f1 should be hidden, f3 not")
	}
	if _, err := j1.Undo(a.ID); err != nil || undone.Load() != 1 {
		t.Fatalf("Undo = %v (undo ran %d times)", err, undone.Load())
	}
	if !j1.Hidden("f1") {
		t.Error("f1 is still covered by the second judgment")
	}
	if got, _ := j1.Get(a.ID); !got.Undone {
		t.Error("Get after Undo: not marked undone")
	}
	var rpc *gen.RPCError
	if _, err := j1.Undo(a.ID); !errors.As(err, &rpc) || rpc.Data.PlumbCode != gen.PlumbCodeConflict {
		t.Errorf("second Undo = %v, want conflict", err)
	}
	if _, err := j1.Undo("jdg_none"); !errors.As(err, &rpc) || rpc.Data.PlumbCode != gen.PlumbCodeNotFound {
		t.Errorf("Undo unknown = %v, want not_found", err)
	}
	failing := j1.Record("x", []string{"f9"}, func() error { return errors.New("cannot") })
	if _, err := j1.Undo(failing.ID); err == nil || !j1.Hidden("f9") {
		t.Errorf("a failed undo should keep the judgment: err %v, hidden %v", err, j1.Hidden("f9"))
	}
}

type fixedClock time.Time

func (f fixedClock) Now() time.Time { return time.Time(f) }

func TestParseFail(t *testing.T) {
	got, err := ParseFail(" system.ping=unavailable, account.get=not_found ")
	if err != nil || len(got) != 2 || got["system.ping"] != gen.PlumbCodeUnavailable || got["account.get"] != gen.PlumbCodeNotFound {
		t.Errorf("ParseFail = %v, %v", got, err)
	}
	if got, err := ParseFail(""); err != nil || len(got) != 0 {
		t.Errorf("ParseFail(\"\") = %v, %v", got, err)
	}
	for _, bad := range []string{"system.ping", "=x", "a=", "a=b,a=c"} {
		if _, err := ParseFail(bad); err == nil {
			t.Errorf("ParseFail(%q) accepted", bad)
		}
	}
}

func TestCanonicalParams(t *testing.T) {
	a, err := CanonicalParams(jsontext.Value(`{"b": 1, "a": {"y": 2, "x": 1}, "_meta": {"idempotency_key": "k"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != `{"a":{"x":1,"y":2},"b":1}` {
		t.Errorf("canonical = %s", a)
	}
	if e, _ := CanonicalParams(nil); string(e) != `{}` {
		t.Errorf("canonical(nil) = %s", e)
	}
}

// call runs a wrapped handler as the dispatcher would.
func call(h gen.Handler[*gen.Principal], ctx context.Context, p *gen.Principal, params string) (any, error) {
	return h(ctx, p, func(v any) error { return json.Unmarshal([]byte(params), v) })
}

var owner = &gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser, OrgID: "local"}

func TestIdempotentReplay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHost(t, &Config{})
		var runs atomic.Int32
		write := func(_ context.Context, _ *gen.Principal, decode func(any) error) (any, error) {
			var p struct {
				Fail bool `json:"fail"`
			}
			if err := decode(&p); err != nil {
				return nil, err
			}
			n := runs.Add(1)
			if p.Fail && n == 1 {
				return nil, errors.New("first attempt failed")
			}
			return &gen.SystemPingResult{Nonce: "run " + strconv.Itoa(int(n))}, nil
		}
		w := h.wrap(&gen.OpSpec{Method: "test.write", Idempotent: true}, write)
		ctx := t.Context()
		first, err := call(w, ctx, owner, `{"x":1,"_meta":{"idempotency_key":"k1"}}`)
		if err != nil {
			t.Fatal(err)
		}
		again, err := call(w, ctx, owner, `{"_meta":{"idempotency_key":"k1","trace_id":"t2"},"x":1}`)
		if err != nil || again != first || runs.Load() != 1 {
			t.Errorf("repeat = %v %v after %d runs, want the first result and one run", again, err, runs.Load())
		}
		var rpc *gen.RPCError
		if _, err := call(w, ctx, owner, `{"x":2,"_meta":{"idempotency_key":"k1"}}`); !errors.As(err, &rpc) || rpc.Data.PlumbCode != gen.PlumbCodeConflict {
			t.Errorf("same key, other params = %v, want conflict", err)
		}
		other := &gen.Principal{SubjectID: "user:other", Kind: gen.PrincipalKindUser, OrgID: "local"}
		if _, err := call(w, ctx, other, `{"x":1,"_meta":{"idempotency_key":"k1"}}`); err != nil || runs.Load() != 2 {
			t.Errorf("another principal's key ran %d times, err %v; want its own run", runs.Load(), err)
		}
		if _, err := call(w, ctx, owner, `{"x":1}`); err != nil || runs.Load() != 3 {
			t.Errorf("no key: runs %d, err %v; want a plain call", runs.Load(), err)
		}
		time.Sleep(IdempotencyRetention)
		if r, err := call(w, ctx, owner, `{"x":1,"_meta":{"idempotency_key":"k1"}}`); err != nil || r == first {
			t.Errorf("after 24 h the key should be forgotten: %v %v", r, err)
		}
		// A failed first attempt is not kept: the retry runs.
		runs.Store(0)
		if _, err := call(w, ctx, owner, `{"fail":true,"_meta":{"idempotency_key":"k2"}}`); err == nil {
			t.Fatal("first attempt should fail")
		}
		if _, err := call(w, ctx, owner, `{"fail":true,"_meta":{"idempotency_key":"k2"}}`); err != nil || runs.Load() != 2 {
			t.Errorf("retry after failure: %v, runs %d", err, runs.Load())
		}
	})
}

func TestLatencyAndFail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHost(t, &Config{Latency: 250 * time.Millisecond, Fail: map[string]gen.PlumbCode{gen.MethodAccountGet: gen.PlumbCodeUnavailable}},
			funcArea{"u", func(r *Registry) {
				r.Handle(gen.MethodAccountGet, func(context.Context, *gen.Principal, func(any) error) (any, error) { return nil, nil })
			}})
		ok := func(context.Context, *gen.Principal, func(any) error) (any, error) {
			return &gen.SystemPingResult{}, nil
		}
		ping := h.wrap(&gen.OpSpec{Method: gen.MethodSystemPing}, ok)
		begin := time.Now()
		if _, err := call(ping, t.Context(), owner, `{}`); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(begin); d != 250*time.Millisecond {
			t.Errorf("latency = %v, want 250ms", d)
		}
		acct := h.wrap(&gen.OpSpec{Method: gen.MethodAccountGet}, ok)
		var rpc *gen.RPCError
		if _, err := call(acct, t.Context(), owner, `{}`); !errors.As(err, &rpc) || rpc.Data.PlumbCode != gen.PlumbCodeUnavailable || !rpc.Data.Retryable {
			t.Errorf("injected failure = %v", err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		if _, err := call(ping, ctx, owner, `{}`); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("latency past the deadline = %v", err)
		}
	})
}

func TestBusPublishMatchesKeys(t *testing.T) {
	b := newBus()
	src := b.Source(gen.TopicSystemTicks, BusTopic{
		Key: func(req *session.TopicRequest) (string, error) { return req.Cursor, nil }, // the test keys by cursor
		Snapshot: func(context.Context, *session.TopicRequest) (gen.TopicSnapshot, error) {
			return &gen.SystemTicksSnapshot{}, nil
		},
	})
	if b.Publish(gen.TopicSystemTicks, "a", gen.EventKindSystemTickV1, &gen.SystemTick{Tick: 1}) != 0 {
		t.Error("an event without subscribers reached someone")
	}
	sa, err := src.Subscribe(t.Context(), &session.TopicRequest{Cursor: "a"})
	if err != nil {
		t.Fatal(err)
	}
	sb, _ := src.Subscribe(t.Context(), &session.TopicRequest{Cursor: "b"})
	if sa.Cursor != "1" {
		t.Errorf("snapshot cursor = %q, want the bus position 1", sa.Cursor)
	}
	if n := b.Publish(gen.TopicSystemTicks, "a", gen.EventKindSystemTickV1, &gen.SystemTick{Tick: 2}); n != 1 {
		t.Errorf("key a reached %d subscriptions, want 1", n)
	}
	sa.Release()
	sb.Release()
	if n := b.Publish(gen.TopicSystemTicks, "b", gen.EventKindSystemTickV1, &gen.SystemTick{Tick: 3}); n != 0 || b.Cursor(gen.TopicSystemTicks) != "3" {
		t.Errorf("after release: reached %d, cursor %s", n, b.Cursor(gen.TopicSystemTicks))
	}
}

// client drives a session on a memConn.
func runSession(t *testing.T, h *Host) *exportClient {
	t.Helper()
	spec := &ExportSpec{Area: "t", NewHost: func() (*Host, error) { return h, nil }, Session: testSession()}
	c, stop, err := openClient(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return c
}

func testSession() session.Config {
	return session.Config{
		Server:     gen.ServerInfo{Version: "t", Build: "t", Protocol: gen.ProtocolVersion},
		AuthKind:   gen.AuthKindPeer,
		Principal:  *owner,
		Account:    gen.Account{SubjectID: owner.SubjectID, Display: "t", Org: gen.AccountOrg{ID: "local", Name: "Personal", Plan: "unlimited"}, BillingState: gen.BillingStateNone},
		Authorizer: dispatch.LocalOwner{SubjectID: owner.SubjectID, OrgID: "local"},
	}
}

func TestBusDeliversThroughSessionAndOverflowResets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		area := &tickArea{name: "t"}
		h := newHost(t, &Config{Events: 2 * time.Second}, area)
		c := runSession(t, h)
		r, err := c.request(t.Context(), gen.MethodSubscribe, jsontext.Value(`{"topic":"system.ticks","params":{}}`))
		if err != nil || len(r.Error) > 0 {
			t.Fatalf("subscribe: %v %s", err, r.Error)
		}
		begin := time.Now()
		m, err := c.next(t.Context(), time.After(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		var ev gen.SubEventParams
		if err := json.Unmarshal(m.Params, &ev); err != nil {
			t.Fatal(err)
		}
		tick, _ := ev.Data.(*gen.SystemTick)
		if ev.Seq != 1 || ev.Cursor != "1" || tick == nil || tick.Tick != 1 || !tick.At.Equal(asOf.Add(2*time.Second)) || time.Since(begin) != 2*time.Second {
			t.Errorf("first bus event = %s after %v", m.Params, time.Since(begin))
		}
		// Overflow: a listener that lagged past its buffer resets its subscription.
		b := h.Bus()
		b.mu.Lock()
		l := b.topics[gen.TopicSystemTicks].listeners[0]
		b.mu.Unlock()
		l.once.Do(func() { close(l.lost) })
		wait := time.After(time.Minute)
		for {
			m, err := c.next(t.Context(), wait)
			if err != nil {
				t.Fatal(err)
			}
			if m.Method == gen.MethodSubReset {
				if !strings.Contains(string(m.Params), `"overflow"`) {
					t.Errorf("reset = %s, want overflow", m.Params)
				}
				break
			}
		}
	})
}

func TestBusListenerOverflows(t *testing.T) {
	b := newBus()
	src := b.Source(gen.TopicSystemTicks, BusTopic{
		Key: func(*session.TopicRequest) (string, error) { return "", nil },
		Snapshot: func(context.Context, *session.TopicRequest) (gen.TopicSnapshot, error) {
			return &gen.SystemTicksSnapshot{}, nil
		},
	})
	st, err := src.Subscribe(t.Context(), &session.TopicRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Release()
	l := b.topics[gen.TopicSystemTicks].listeners[0]
	for i := range listenerBuffer {
		b.Publish(gen.TopicSystemTicks, "", gen.EventKindSystemTickV1, &gen.SystemTick{Tick: int64(i)})
	}
	select {
	case <-l.lost:
		t.Fatal("lost before the buffer was full")
	default:
	}
	if n := b.Publish(gen.TopicSystemTicks, "", gen.EventKindSystemTickV1, &gen.SystemTick{}); n != 0 {
		t.Errorf("an event past the buffer was delivered")
	}
	select {
	case <-l.lost:
	default:
		t.Error("a full listener was not marked lost")
	}
}

func TestSessionConfig(t *testing.T) {
	h := newHost(t, &Config{}, &tickArea{name: "t"})
	base := testSession()
	base.Features = []string{"x"}
	cfg := h.SessionConfig(&base)
	if cfg.Server.Build != "t+demo" || len(cfg.Features) != 2 || cfg.Features[1] != Feature || base.Features[0] != "x" || len(base.Features) != 1 {
		t.Errorf("SessionConfig: build %q features %v (base %v)", cfg.Server.Build, cfg.Features, base.Features)
	}
	if _, ok := cfg.Ops[gen.MethodSystemPing]; !ok || cfg.Topics[gen.TopicSystemTicks] == nil {
		t.Error("SessionConfig lacks the area's op or topic")
	}
	if got := h.Areas(); len(got) != 1 || got[0] != "t" {
		t.Errorf("Areas = %v", got)
	}
}

func TestExportIsDeterministic(t *testing.T) {
	run := func() map[string][]byte {
		var files map[string][]byte
		synctest.Test(t, func(t *testing.T) {
			spec := &ExportSpec{
				Area: "t",
				Calls: []Call{
					{Method: gen.MethodSystemPing, Params: &gen.SystemPingParams{Nonce: "n1"}},
					{Method: gen.MethodSystemPing, Params: map[string]any{"nonce": "n2", "_meta": map[string]any{"trace_id": "x"}}, Name: "second"},
					{Method: gen.MethodAccountGet, Params: map[string]any{"bogus": true}},
				},
				Events: []EventRun{{Name: "three", Topic: gen.TopicSystemTicks, Params: &gen.SystemTicksParams{}, Events: 3}},
				NewHost: func() (*Host, error) {
					return New(&Config{World: testWorld(), Events: 2 * time.Second, Fail: map[string]gen.PlumbCode{gen.MethodAccountGet: gen.PlumbCodeNotFound}},
						&tickArea{name: "t"}, funcArea{"u", func(r *Registry) {
							r.Handle(gen.MethodAccountGet, func(context.Context, *gen.Principal, func(any) error) (any, error) {
								return nil, errors.New("not reached: -demo-fail answers first")
							})
						}})
				},
				Session: testSession(),
			}
			var err error
			files, err = Export(t.Context(), spec)
			if err != nil {
				t.Fatal(err)
			}
		})
		return files
	}
	a, b := run(), run()
	if len(a) != len(b) {
		t.Fatalf("two runs exported %d and %d files", len(a), len(b))
	}
	for name, data := range a {
		if !bytes.Equal(b[name], data) {
			t.Errorf("%s differs between runs", name)
		}
	}
	var index Index
	if err := json.Unmarshal(a["responses/t/index.json"], &index); err != nil {
		t.Fatal(err)
	}
	p1 := index.Calls[1].Params.Clone()
	_ = p1.Compact()
	if len(index.Calls) != 3 || index.Calls[1].File != "system.ping/second.json" || string(p1) != `{"nonce":"n2"}` ||
		index.Calls[2].Outcome != "error" || index.Format != ExportFormat {
		t.Errorf("index = %+v", index)
	}
	if got := string(a["responses/t/"+index.Calls[0].File]); got != "{\"nonce\":\"n1\"}\n" {
		t.Errorf("first answer = %q", got)
	}
	lines := strings.Split(strings.TrimSpace(string(a["events/t/system.ticks/three.jsonl"])), "\n")
	if len(lines) != 4 || !strings.Contains(lines[0], `"snapshot":{"tick":0}`) || !strings.Contains(lines[3], `"seq":3`) ||
		!strings.Contains(lines[3], `"at":"2026-10-23T09:00:06Z"`) {
		t.Errorf("events = %q", lines)
	}
}

func TestListenerOverflowBeatsBufferedEvents(t *testing.T) {
	l := &listener{events: make(chan busEvent, 4), lost: make(chan struct{})}
	for i := range 3 {
		l.events <- busEvent{cursor: strconv.Itoa(i)}
	}
	l.once.Do(func() { close(l.lost) })
	l.events <- busEvent{cursor: "after the drop"}
	for range 3 {
		if ev, lost, ok := l.next(t.Context()); !lost || !ok || ev.cursor != "" {
			t.Fatalf("next = %+v lost %v ok %v, want lost with no event", ev, lost, ok)
		}
	}
}

func TestNewRejectsFailOnUnboundMethod(t *testing.T) {
	_, err := New(&Config{World: testWorld(), Fail: map[string]gen.PlumbCode{gen.MethodAccountGet: gen.PlumbCodeUnavailable}}, &tickArea{name: "t"})
	if err == nil || !strings.Contains(err.Error(), "which no demo area serves") {
		t.Errorf("New = %v, want the unbound -demo-fail refused", err)
	}
	if _, err := New(&Config{World: testWorld(), Fail: map[string]gen.PlumbCode{gen.MethodSystemPing: gen.PlumbCodeUnavailable}}, &tickArea{name: "t"}); err != nil {
		t.Errorf("a bound method: %v", err)
	}
}

func TestSessionTicksUseTheDemoClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// No area serves system.ticks, so the session's built-in source answers: it must stamp demo time.
		h := newHost(t, &Config{}, funcArea{"u", func(r *Registry) {
			r.Handle(gen.MethodSystemPing, func(context.Context, *gen.Principal, func(any) error) (any, error) { return nil, nil })
		}})
		c := runSession(t, h)
		r, err := c.request(t.Context(), gen.MethodSubscribe, jsontext.Value(`{"topic":"system.ticks","params":{"interval_ms":1000}}`))
		if err != nil || len(r.Error) > 0 {
			t.Fatalf("subscribe: %v %s", err, r.Error)
		}
		m, err := c.next(t.Context(), time.After(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		var ev gen.SubEventParams
		if err := json.Unmarshal(m.Params, &ev); err != nil {
			t.Fatal(err)
		}
		tick, _ := ev.Data.(*gen.SystemTick)
		if tick == nil || !tick.At.Equal(asOf.Add(time.Second)) {
			t.Errorf("built-in tick = %s, want at as_of + 1s", m.Params)
		}
	})
}
