package session

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
)

// fakeConn is an in-memory Conn: the test plays the client through in and out.
type fakeConn struct {
	in   chan Frame
	out  chan []byte
	ping func(ctx context.Context, n int) error

	mu      sync.Mutex
	stall   chan struct{} // when set, Write waits until it is closed: a client that does not read
	pings   int
	code    gen.CloseCode
	aborted bool
	closed  chan struct{}
	once    sync.Once
}

func newFakeConn() *fakeConn {
	return &fakeConn{
		in:     make(chan Frame),
		out:    make(chan []byte, 64),
		ping:   func(context.Context, int) error { return nil },
		closed: make(chan struct{}),
	}
}

var errClosed = errors.New("closed")

func (c *fakeConn) Read(ctx context.Context) (Frame, error) {
	select {
	case f := <-c.in:
		return f, nil
	case <-c.closed:
		return Frame{}, errClosed
	case <-ctx.Done():
		return Frame{}, ctx.Err()
	}
}

func (c *fakeConn) Write(ctx context.Context, data []byte) error {
	c.mu.Lock()
	stall := c.stall
	c.mu.Unlock()
	if stall != nil {
		select {
		case <-stall:
		case <-c.closed:
			return errClosed
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	select {
	case c.out <- data:
		return nil
	case <-c.closed:
		return errClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *fakeConn) Ping(ctx context.Context) error {
	c.mu.Lock()
	c.pings++
	n := c.pings
	c.mu.Unlock()
	return c.ping(ctx, n)
}

func (c *fakeConn) Close(code gen.CloseCode, _ string) error {
	c.mu.Lock()
	c.code = code
	c.mu.Unlock()
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *fakeConn) Abort() error {
	c.mu.Lock()
	c.aborted = true
	c.mu.Unlock()
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *fakeConn) send(t *testing.T, msg string) {
	t.Helper()
	select {
	case c.in <- Frame{Data: []byte(msg)}:
	case <-c.closed:
		t.Fatalf("send %s: connection closed", msg)
	}
}

func (c *fakeConn) recv(t *testing.T) map[string]any {
	t.Helper()
	select {
	case data := <-c.out:
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		return m
	case <-time.After(time.Hour):
		t.Fatal("no frame from the server")
		return nil
	}
}

const helloMsg = `{"jsonrpc":"2.0","id":"h","method":"session.hello","params":{"client":{"name":"t","version":"1","platform":"t","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":[]},"capabilities":[]}}`

func testConfig() *Config {
	return &Config{
		Server:     gen.ServerInfo{Version: "t", Build: "t", Protocol: gen.ProtocolVersion},
		AuthKind:   gen.AuthKindPeer,
		Principal:  gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser, Display: "t", OrgID: "local"},
		Account:    gen.Account{SubjectID: "user:local", Display: "t", Org: gen.AccountOrg{ID: "local", Name: "Personal", Plan: "unlimited"}, BillingState: gen.BillingStateNone},
		Authorizer: dispatch.LocalOwner{SubjectID: "user:local", OrgID: "local"},
	}
}

// start runs a session on conn and completes the handshake; the returned channel yields Run's close code.
func start(t *testing.T, ctx context.Context, cfg *Config, conn *fakeConn) <-chan gen.CloseCode {
	t.Helper()
	done := make(chan gen.CloseCode, 1)
	go func() { done <- Run(ctx, cfg, conn) }()
	conn.send(t, helloMsg)
	if m := conn.recv(t); m["result"] == nil {
		t.Fatalf("hello: %v", m)
	}
	return done
}

// blockingPing replaces system.ping with a handler that waits for its context.
func blockingPing(d *dispatch.Dispatcher) {
	d.Override(gen.MethodSystemPing, func(ctx context.Context, _ *gen.Principal, _ func(any) error) (any, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
}

func errorOf(t *testing.T, m map[string]any) (code float64, plumbCode string) {
	t.Helper()
	e, ok := m["error"].(map[string]any)
	if !ok {
		t.Fatalf("want an error, got %v", m)
	}
	code, _ = e["code"].(float64)
	if data, ok := e["data"].(map[string]any); ok {
		plumbCode, _ = data["plumb_code"].(string)
	}
	return code, plumbCode
}

func TestHeartbeatDropsAfterTwoMissedPongs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := newFakeConn()
		conn.ping = func(ctx context.Context, _ int) error { <-ctx.Done(); return ctx.Err() }
		begin := time.Now()
		done := start(t, t.Context(), testConfig(), conn)
		code := <-done
		// Pings at 20 s and 40 s; each waits one interval for its pong; the second miss is at 60 s.
		if elapsed := time.Since(begin); elapsed != 60*time.Second {
			t.Errorf("dropped after %v, want 60s", elapsed)
		}
		if code != 0 || !conn.aborted {
			t.Errorf("Run = %d, aborted %v; want 0 and an abort (no close frame)", code, conn.aborted)
		}
	})
}

// pf-06: a pong that is late while the peer keeps talking (plumbd busy, the client still sending and reading) is no
// reason to drop it; once the peer falls silent, two missed pongs still do.
func TestHeartbeatKeepsAnActivePeerWhosePongsAreLate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := newFakeConn()
		conn.ping = func(ctx context.Context, _ int) error { <-ctx.Done(); return ctx.Err() }
		done := start(t, t.Context(), testConfig(), conn)
		for range 30 { // five minutes of a request every 10 s, every pong missing
			conn.send(t, `{"jsonrpc":"2.0","id":"k","method":"system.ping"}`)
			conn.recv(t)
			time.Sleep(10 * time.Second)
			select {
			case code := <-done:
				t.Fatalf("an active peer was dropped (Run = %d)", code)
			default:
			}
		}
		silent := time.Now()
		<-done
		if !conn.aborted {
			t.Error("the silent peer was not dropped")
		}
		if elapsed := time.Since(silent); elapsed > 80*time.Second {
			t.Errorf("silent peer dropped after %v, want within two heartbeats and their waits", elapsed)
		}
	})
}

func TestHeartbeatToleratesOneMissedPong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := newFakeConn()
		conn.ping = func(ctx context.Context, n int) error {
			if n%2 == 1 { // every other pong is missing, never two in a row
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := start(t, ctx, testConfig(), conn)
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		select {
		case code := <-done:
			t.Fatalf("session ended with %d", code)
		default:
		}
		cancel()
		if code := <-done; code != gen.CloseDaemonRestarting {
			t.Errorf("Run = %d, want 4503", code)
		}
	})
}

func TestCancelEndsTheRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := newFakeConn()
		cfg := testConfig()
		cfg.wrap = blockingPing
		start(t, t.Context(), cfg, conn)
		conn.send(t, `{"jsonrpc":"2.0","id":"a","method":"system.ping"}`)
		time.Sleep(time.Second)
		conn.send(t, `{"jsonrpc":"2.0","method":"$/cancel","params":{"id":"a"}}`)
		m := conn.recv(t)
		if code, pc := errorOf(t, m); code != float64(gen.ErrorCodeApplicationError) || pc != string(gen.PlumbCodeDeadlineExceeded) || m["id"] != "a" {
			t.Errorf("cancelled request answered %v", m)
		}
		if !strings.Contains(stringOf(m), `"reason":"cancelled"`) {
			t.Errorf("no cancelled reason in %v", m)
		}
		_ = conn.Abort()
	})
}

func stringOf(m map[string]any) string {
	b, _ := json.Marshal(m, json.Deterministic(true))
	return string(b)
}

func TestDeadlineFromMeta(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := newFakeConn()
		cfg := testConfig()
		cfg.wrap = blockingPing
		start(t, t.Context(), cfg, conn)
		begin := time.Now()
		conn.send(t, `{"jsonrpc":"2.0","id":"d","method":"system.ping","params":{"_meta":{"deadline_ms":1500}}}`)
		m := conn.recv(t)
		if _, pc := errorOf(t, m); pc != string(gen.PlumbCodeDeadlineExceeded) {
			t.Errorf("answer %v", m)
		}
		if elapsed := time.Since(begin); elapsed != 1500*time.Millisecond {
			t.Errorf("answered after %v, want 1.5s", elapsed)
		}
		_ = conn.Abort()
	})
}

func TestMaxInflightAndDuplicateIDs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := newFakeConn()
		cfg := testConfig()
		cfg.wrap = blockingPing
		cfg.MaxInflight = 2
		start(t, t.Context(), cfg, conn)
		conn.send(t, `{"jsonrpc":"2.0","id":"1","method":"system.ping"}`)
		conn.send(t, `{"jsonrpc":"2.0","id":"1","method":"system.ping"}`)
		if code, _ := errorOf(t, conn.recv(t)); code != float64(gen.ErrorCodeInvalidRequest) {
			t.Errorf("duplicate id: code %v", code)
		}
		conn.send(t, `{"jsonrpc":"2.0","id":"2","method":"system.ping"}`)
		conn.send(t, `{"jsonrpc":"2.0","id":"3","method":"system.ping"}`)
		m := conn.recv(t)
		if _, pc := errorOf(t, m); pc != string(gen.PlumbCodeRateLimited) || m["id"] != "3" {
			t.Errorf("third request: %v", m)
		}
		conn.send(t, `{"jsonrpc":"2.0","method":"$/cancel","params":{"id":"1"}}`)
		if m := conn.recv(t); m["id"] != "1" {
			t.Errorf("cancelled: %v", m)
		}
		synctest.Wait()
		conn.send(t, `{"jsonrpc":"2.0","id":"4","method":"account.get"}`)
		if m := conn.recv(t); m["id"] != "4" || m["result"] == nil {
			t.Errorf("after a slot freed: %v", m)
		}
		_ = conn.Abort()
	})
}

func TestUnreadResponsesBoundTheQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := newFakeConn()
		cfg := testConfig()
		cfg.MaxInflight = 4
		start(t, t.Context(), cfg, conn)
		stall := make(chan struct{})
		conn.mu.Lock()
		conn.stall = stall
		conn.mu.Unlock()
		accepted := 0
		for i := range 100 {
			select {
			case conn.in <- Frame{Data: []byte(`{"jsonrpc":"2.0","id":"p` + strings.Repeat("x", i) + `","method":"system.ping"}`)}:
				accepted++
			case <-time.After(time.Second):
			}
			synctest.Wait()
		}
		// One frame sits in the writer, MaxInflight wait in the queue, one is held by the read loop and one by
		// the session: nothing beyond that is taken while the client does not read.
		if accepted == 0 || accepted > cfg.MaxInflight+4 {
			t.Fatalf("accepted %d requests while Write was blocked; want the queue bounded near max_inflight %d", accepted, cfg.MaxInflight)
		}
		close(stall)
		for range accepted {
			if m := conn.recv(t); m["result"] == nil {
				t.Fatalf("response: %v", m)
			}
		}
		_ = conn.Abort()
	})
}

func TestShutdownCancelsRequestsAndCloses4503(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := newFakeConn()
		cfg := testConfig()
		cfg.wrap = blockingPing
		ctx, cancel := context.WithCancel(t.Context())
		done := start(t, ctx, cfg, conn)
		conn.send(t, `{"jsonrpc":"2.0","id":"1","method":"system.ping"}`)
		synctest.Wait()
		cancel()
		if code := <-done; code != gen.CloseDaemonRestarting || conn.code != gen.CloseDaemonRestarting {
			t.Errorf("Run = %d, close %d; want 4503", code, conn.code)
		}
	})
}

func TestReadErrorFrameTooLarge(t *testing.T) {
	if code, _ := readFailure(ErrFrameTooLarge); code != gen.CloseFrameTooLarge {
		t.Errorf("too large: %d", code)
	}
	if code, _ := readFailure(errClosed); code != 0 {
		t.Errorf("closed: %d", code)
	}
}

// clientPrincipals is a door Authorizer that hands a principal per client name (session.ClientPrincipals).
type clientPrincipals struct {
	owner dispatch.LocalOwner
	by    map[string]gen.Principal
}

func (c clientPrincipals) Authorize(ctx context.Context, p *gen.Principal, perm gen.Permission, t dispatch.Target) error {
	return c.owner.Authorize(ctx, p, perm, t)
}

func (c clientPrincipals) PrincipalFor(door *gen.Principal, client gen.ClientInfo) gen.Principal {
	if p, ok := c.by[client.Name]; ok {
		return p
	}
	return *door
}

// TestHelloPrincipalOnlyLowers: the door's Authorizer may swap in an agent acting for the door's principal before
// the welcome, so welcome.principal and ops[] are the agent's. It fails closed: anything that does not act for the
// door's principal (another user, an agent for someone else, another org) ends the hello with 4403 and no welcome.
func TestHelloPrincipalOnlyLowers(t *testing.T) {
	agent := gen.Principal{SubjectID: "agent:a", Kind: gen.PrincipalKindAgent, Display: "a", OrgID: "local", ActingFor: "user:local"}
	cases := []struct {
		name string
		p    gen.Principal
		ok   bool
	}{
		{"agent for the owner", agent, true},
		{"another user", gen.Principal{SubjectID: "user:root", Kind: gen.PrincipalKindUser, OrgID: "local"}, false},
		{"agent for someone else", gen.Principal{SubjectID: "agent:b", Kind: gen.PrincipalKindAgent, OrgID: "local", ActingFor: "user:root"}, false},
		{"agent in another org", gen.Principal{SubjectID: "agent:c", Kind: gen.PrincipalKindAgent, OrgID: "other", ActingFor: "user:local"}, false},
	}
	for _, c := range cases {
		synctest.Test(t, func(t *testing.T) {
			conn := newFakeConn()
			cfg := testConfig()
			cfg.Authorizer = clientPrincipals{owner: dispatch.LocalOwner{SubjectID: "user:local", OrgID: "local"}, by: map[string]gen.Principal{"t": c.p}}
			done := make(chan gen.CloseCode, 1)
			go func() { done <- Run(t.Context(), cfg, conn) }()
			conn.send(t, helloMsg)
			if !c.ok {
				if code := <-done; code != gen.CloseForbidden || conn.code != gen.CloseForbidden {
					t.Errorf("%s: Run = %d, close %d; want 4403", c.name, code, conn.code)
				}
				select {
				case m := <-conn.out:
					t.Errorf("%s: a welcome was sent: %s", c.name, m)
				default:
				}
				return
			}
			m := conn.recv(t)
			res, _ := m["result"].(map[string]any)
			principal, _ := res["principal"].(map[string]any)
			ops, _ := res["ops"].([]any)
			// The agent has no scopes here: only the principal-level ops, which the owner also has.
			if principal["subject_id"] != "agent:a" || principal["kind"] != "agent" || principal["acting_for"] != "user:local" || len(ops) == 0 {
				t.Errorf("%s: %v ops %v", c.name, principal, ops)
			}
			if s, ok := principal["scopes"].([]any); !ok || len(s) != 0 {
				t.Errorf("%s: scopes %v, want []", c.name, principal["scopes"])
			}
			conn.send(t, `{"jsonrpc":"2.0","id":"p","method":"system.ping","params":{"nonce":"n"}}`)
			if r := conn.recv(t); r["result"] == nil {
				t.Errorf("%s: ping %v", c.name, r)
			}
			_ = conn.Abort()
		})
	}
}

// TestHelloRequiresCapabilities (lead-148): `capabilities` is a required member of session.hello. A client that leaves
// it out (plumb-hook once did) is refused with invalid_params naming the member and the socket closes 4400, so it
// never gets a welcome; an empty list is a valid answer and is welcomed.
func TestHelloRequiresCapabilities(t *testing.T) {
	const withoutCapabilities = `{"jsonrpc":"2.0","id":"h","method":"session.hello","params":{"client":{"name":"plumb-hook","version":"0","platform":"hook","build":"0"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":[]}}}`
	synctest.Test(t, func(t *testing.T) {
		conn := newFakeConn()
		done := make(chan gen.CloseCode, 1)
		go func() { done <- Run(t.Context(), testConfig(), conn) }()
		conn.send(t, withoutCapabilities)
		m := conn.recv(t)
		if code, plumb := errorOf(t, m); code != -32602 || plumb != string(gen.PlumbCodeInvalidParams) {
			t.Fatalf("hello without capabilities answered %v, want invalid_params", m)
		}
		if msg, _ := m["error"].(map[string]any)["message"].(string); !strings.Contains(msg, "capabilities") {
			t.Errorf("the refusal says %q, want it to name the missing member", msg)
		}
		if closeCode := <-done; closeCode != gen.CloseMalformedMessage || conn.code != gen.CloseMalformedMessage {
			t.Errorf("Run = %d, close %d; want 4400", closeCode, conn.code)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		conn := newFakeConn()
		start(t, t.Context(), testConfig(), conn) // helloMsg carries "capabilities":[]
		_ = conn.Abort()
	})
}
