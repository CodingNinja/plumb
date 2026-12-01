package server

import (
	"context"
	"encoding/json/v2"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// pipeConn is a session.Conn over channels: the test writes client frames to in and reads server frames from out.
type pipeConn struct {
	in, out chan []byte
	done    chan struct{}
}

func newPipeConn() *pipeConn {
	return &pipeConn{in: make(chan []byte, 8), out: make(chan []byte, 64), done: make(chan struct{})}
}

func (c *pipeConn) Read(ctx context.Context) (session.Frame, error) {
	select {
	case b := <-c.in:
		return session.Frame{Data: b}, nil
	case <-c.done:
		return session.Frame{}, context.Canceled
	case <-ctx.Done():
		return session.Frame{}, ctx.Err()
	}
}

func (c *pipeConn) Write(ctx context.Context, data []byte) error {
	select {
	case c.out <- append([]byte(nil), data...):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *pipeConn) Ping(context.Context) error { return nil }

func (c *pipeConn) Close(gen.CloseCode, string) error { return c.Abort() }

func (c *pipeConn) Abort() error {
	select {
	case <-c.done:
	default:
		close(c.done)
	}
	return nil
}

// roundTrip sends one request and returns the decoded response; the 30 s deadline only catches a hang.
func (c *pipeConn) roundTrip(t *testing.T, msg string) map[string]any {
	t.Helper()
	c.in <- []byte(msg)
	select {
	case data := <-c.out:
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		return m
	case <-time.After(30 * time.Second):
		t.Fatalf("no answer to %s", msg)
		return nil
	}
}

// annotateHandler stands in for documents.annotate (repo:triage, human-only); an agent must never reach it.
func annotateHandler(t *testing.T, owner *bool) gen.Handler[*gen.Principal] {
	return func(_ context.Context, p *gen.Principal, _ func(any) error) (any, error) {
		if p.Kind != gen.PrincipalKindUser {
			t.Errorf("documents.annotate ran for %s", p.SubjectID)
		}
		*owner = true
		return &gen.JudgmentResult{}, nil
	}
}

func hello(client string) string {
	return `{"jsonrpc":"2.0","id":"h","method":"session.hello","params":{"client":{"name":"` + client +
		`","version":"1","platform":"t","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.2","features":[]},"capabilities":[]}}`
}

const annotate = `{"jsonrpc":"2.0","id":"a","method":"documents.annotate","params":{"doc_uid":"d1","action":"mark_superseded_by","superseded_by":"d2","_meta":{"idempotency_key":"k"}}}`

// runLocalDoor runs one session with the local door's principal and authorizer, as plumbd configures them, with
// documents.annotate bound.
func runLocalDoor(t *testing.T, annotated *bool) *pipeConn {
	t.Helper()
	principal, account := LocalOwner("tester")
	cfg := &session.Config{
		Server:     gen.ServerInfo{Version: "t", Build: "t", Protocol: gen.ProtocolVersion},
		AuthKind:   gen.AuthKindPeer,
		Principal:  principal,
		Account:    account,
		Authorizer: LocalAuthorizer(),
		Ops:        map[string]gen.Handler[*gen.Principal]{gen.MethodDocumentsAnnotate: annotateHandler(t, annotated)},
	}
	conn := newPipeConn()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		session.Run(t.Context(), cfg, conn)
	}()
	t.Cleanup(func() {
		_ = conn.Abort()
		<-ended
	})
	return conn
}

func welcomeOf(t *testing.T, m map[string]any) (gen.Principal, []string) {
	t.Helper()
	var w struct {
		Result struct {
			Principal gen.Principal `json:"principal"`
			Ops       []string      `json:"ops"`
		} `json:"result"`
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &w); err != nil {
		t.Fatal(err)
	}
	return w.Result.Principal, w.Result.Ops
}

// TestBridgeHelloGetsTheAgentPrincipal: at the local door a hello from the MCP bridge gets an agent acting for the
// local owner with only repo:read (APP_DESIGN 15.3 #10, AM1 §6.1); its welcome offers no human-only op and
// documents.annotate answers forbidden.
func TestBridgeHelloGetsTheAgentPrincipal(t *testing.T) {
	annotated := false
	conn := runLocalDoor(t, &annotated)
	p, ops := welcomeOf(t, conn.roundTrip(t, hello(gen.MCPBridgeClientName)))
	want := gen.Principal{
		SubjectID: "agent:plumb-mcp", Kind: gen.PrincipalKindAgent, Display: "plumb-mcp", OrgID: LocalOrgID,
		ActingFor: LocalSubjectID, Scopes: []string{"repo:read"},
	}
	if p.SubjectID != want.SubjectID || p.Kind != want.Kind || p.OrgID != want.OrgID || p.ActingFor != want.ActingFor ||
		!slices.Equal(p.Scopes, want.Scopes) || p.Display != want.Display {
		t.Errorf("welcome principal %+v, want %+v", p, want)
	}
	for _, op := range ops {
		if spec, _ := gen.LookupOp(op); spec.HumanOnly {
			t.Errorf("welcome ops[] offers the human-only %s to an agent", op)
		}
	}
	if !slices.Contains(ops, gen.MethodSystemPing) {
		t.Errorf("ops %v lack system.ping", ops)
	}
	m := conn.roundTrip(t, annotate)
	e, _ := m["error"].(map[string]any)
	data, _ := e["data"].(map[string]any)
	if data["plumb_code"] != string(gen.PlumbCodeForbidden) || annotated {
		t.Errorf("agent documents.annotate answered %v", m)
	}
}

// TestAppHelloKeepsTheOwner: any other client on the local door (the Mac app) stays the local owner.
func TestAppHelloKeepsTheOwner(t *testing.T) {
	annotated := false
	conn := runLocalDoor(t, &annotated)
	p, ops := welcomeOf(t, conn.roundTrip(t, hello("plumb-mac")))
	if p.SubjectID != LocalSubjectID || p.Kind != gen.PrincipalKindUser || p.ActingFor != "" {
		t.Errorf("welcome principal %+v, want the local owner", p)
	}
	if !slices.Contains(ops, gen.MethodDocumentsAnnotate) {
		t.Errorf("owner ops %v lack documents.annotate", ops)
	}
	if m := conn.roundTrip(t, annotate); m["result"] == nil || !annotated {
		t.Errorf("owner documents.annotate answered %v", m)
	}
}

// TestLocalAuthorizerPrincipalFor: only the bridge's client name, and only for the local owner, gives the agent.
func TestLocalAuthorizerPrincipalFor(t *testing.T) {
	cp, ok := LocalAuthorizer().(session.ClientPrincipals)
	if !ok {
		t.Fatal("LocalAuthorizer does not implement session.ClientPrincipals")
	}
	owner, _ := LocalOwner("tester")
	if p := cp.PrincipalFor(&owner, gen.ClientInfo{Name: gen.MCPBridgeClientName}); p.Kind != gen.PrincipalKindAgent || p.ActingFor != LocalSubjectID {
		t.Errorf("bridge: %+v", p)
	}
	if p := cp.PrincipalFor(&owner, gen.ClientInfo{Name: "plumb-cli"}); p.SubjectID != LocalSubjectID || p.Kind != gen.PrincipalKindUser {
		t.Errorf("cli: %+v", p)
	}
	other := gen.Principal{SubjectID: "user:other", Kind: gen.PrincipalKindUser, OrgID: LocalOrgID}
	if p := cp.PrincipalFor(&other, gen.ClientInfo{Name: gen.MCPBridgeClientName}); p.SubjectID != "user:other" {
		t.Errorf("bridge for another user: %+v", p)
	}
}
