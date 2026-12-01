package session

import (
	"context"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/protocol/gen"
)

func TestConfigOpsAreBoundAndListed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := testConfig()
		cfg.Features = []string{"demo"}
		cfg.Ops = map[string]gen.Handler[*gen.Principal]{
			gen.MethodSystemPing: func(context.Context, *gen.Principal, func(any) error) (any, error) {
				return &gen.SystemPingResult{Nonce: "from the mode"}, nil
			},
			"not.in.catalogue": func(context.Context, *gen.Principal, func(any) error) (any, error) {
				return &gen.SystemPingResult{}, nil
			},
		}
		conn := newFakeConn()
		done := make(chan gen.CloseCode, 1)
		ctx, cancel := context.WithCancel(t.Context())
		go func() { done <- Run(ctx, cfg, conn) }()
		conn.send(t, helloMsg)
		welcome := conn.recv(t)["result"].(map[string]any)
		if got := welcome["features"].([]any); len(got) != 1 || got[0] != "demo" {
			t.Errorf("features = %v, want [demo]", got)
		}
		for _, op := range welcome["ops"].([]any) {
			if op == "not.in.catalogue" {
				t.Errorf("welcome ops lists a method outside the catalogue")
			}
		}
		conn.send(t, `{"jsonrpc":"2.0","id":"1","method":"system.ping","params":{"nonce":"n"}}`)
		if r := conn.recv(t)["result"].(map[string]any); r["nonce"] != "from the mode" {
			t.Errorf("system.ping = %v, want the bound handler's result", r)
		}
		conn.send(t, `{"jsonrpc":"2.0","id":"2","method":"not.in.catalogue","params":{}}`)
		if code, _ := errorOf(t, conn.recv(t)); code != float64(gen.ErrorCodeMethodNotFound) {
			t.Errorf("unknown method code = %v, want %d", code, gen.ErrorCodeMethodNotFound)
		}
		cancel()
		<-done
	})
}

func TestWithdrawnTopicIsUnavailable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := testConfig()
		cfg.Topics = map[gen.Topic]TopicSource{gen.TopicSystemTicks: nil}
		conn := newFakeConn()
		ctx, cancel := context.WithCancel(t.Context())
		done := start(t, ctx, cfg, conn)
		conn.send(t, `{"jsonrpc":"2.0","id":"1","method":"subscribe","params":{"topic":"system.ticks","params":{}}}`)
		if code, plumb := errorOf(t, conn.recv(t)); code != float64(gen.ErrorCodeApplicationError) || plumb != string(gen.PlumbCodeUnavailable) {
			t.Errorf("subscribe = %v %q, want application error unavailable", code, plumb)
		}
		cancel()
		<-done
	})
}

// countingSource emits one event per second with cursors "c1", "c2", … and counts releases.
type countingSource struct {
	released atomic.Int32
	running  atomic.Bool // set while Run runs
	early    atomic.Bool // set when Release ran while Run still ran
	cursors  chan string // the cursor of each subscribe request
	noEvents bool
}

func (c *countingSource) Subscribe(_ context.Context, req *TopicRequest) (*TopicStream, error) {
	c.cursors <- req.Cursor
	st := &TopicStream{
		Snapshot: &gen.SystemTicksSnapshot{Tick: 7},
		Cursor:   "c0",
		Release: func() {
			if c.running.Load() {
				c.early.Store(true)
			}
			c.released.Add(1)
		},
	}
	if !c.noEvents {
		st.Run = func(ctx context.Context, sink *Sink) {
			c.running.Store(true)
			defer c.running.Store(false)
			for n := 1; ; n++ {
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
				if !sink.Emit(ctx, gen.EventKindSystemTickV1, "c"+strconv.Itoa(n), &gen.SystemTick{Tick: int64(n), At: time.Now().UTC()}) {
					return
				}
			}
		}
	}
	return st, nil
}

func TestTopicSourceSnapshotEventsAndRelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := &countingSource{cursors: make(chan string, 4)}
		cfg := testConfig()
		cfg.Topics = map[gen.Topic]TopicSource{gen.TopicSystemTicks: src}
		conn := newFakeConn()
		ctx, cancel := context.WithCancel(t.Context())
		done := start(t, ctx, cfg, conn)
		conn.send(t, `{"jsonrpc":"2.0","id":"1","method":"subscribe","params":{"topic":"system.ticks","params":{},"cursor":"c5"}}`)
		r := conn.recv(t)["result"].(map[string]any)
		if r["cursor"] != "c0" || r["sub"] != "sub-1" {
			t.Fatalf("subscribe = %v", r)
		}
		if got := <-src.cursors; got != "c5" {
			t.Errorf("source saw cursor %q, want c5", got)
		}
		for want := 1; want <= 2; want++ {
			ev := conn.recv(t)
			p := ev["params"].(map[string]any)
			if ev["method"] != gen.MethodSubEvent || p["seq"] != float64(want) || p["cursor"] != "c"+strconv.Itoa(want) {
				t.Fatalf("event %d = %v", want, ev)
			}
		}
		conn.send(t, `{"jsonrpc":"2.0","id":"2","method":"unsubscribe","params":{"sub":"sub-1"}}`)
		// An event may already be queued; drain to the unsubscribe result.
		m := conn.recv(t)
		for m["id"] != "2" {
			m = conn.recv(t)
		}
		synctest.Wait()
		if n := src.released.Load(); n != 1 || src.early.Load() {
			t.Errorf("released %d times (early %v), want once after Run returned", n, src.early.Load())
		}
		cancel()
		<-done
		if n := src.released.Load(); n != 1 {
			t.Errorf("released %d times after close, want 1", n)
		}
	})
}

func TestTopicSourceReleasedWhenSessionCloses(t *testing.T) {
	for _, noEvents := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			src := &countingSource{cursors: make(chan string, 4), noEvents: noEvents}
			cfg := testConfig()
			cfg.Topics = map[gen.Topic]TopicSource{gen.TopicSystemTicks: src}
			conn := newFakeConn()
			ctx, cancel := context.WithCancel(t.Context())
			done := start(t, ctx, cfg, conn)
			conn.send(t, `{"jsonrpc":"2.0","id":"1","method":"subscribe","params":{"topic":"system.ticks","params":{}}}`)
			if r := conn.recv(t); r["result"] == nil {
				t.Fatalf("subscribe = %v", r)
			}
			cancel()
			<-done
			if n := src.released.Load(); n != 1 || src.early.Load() {
				t.Errorf("noEvents %v: released %d times (early %v), want once", noEvents, n, src.early.Load())
			}
		})
	}
}

func TestBuiltinTopicsServedByDefault(t *testing.T) {
	cfg := testConfig().withDefaults()
	got := builtinTopics(&cfg, func() gen.Account { return cfg.Account })
	var names []string
	for _, spec := range gen.Topics() {
		if _, ok := got[spec.Name]; ok {
			names = append(names, string(spec.Name))
		}
	}
	if !slices.Equal(names, []string{string(gen.TopicSystemTicks), string(gen.TopicAccountChanges)}) {
		t.Errorf("built-in topics = %v", names)
	}
}
