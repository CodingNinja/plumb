package hook

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/http"

	"github.com/coder/websocket"
)

// The plumb.v1 door. The hook does not import internal/protocol/gen (it would link the whole catalogue into a
// process spawned on every tool call: TestImportGraphStaysSmall); hello_test.go pins these frames against gen.
const (
	wsPath      = "/v1/ws"
	subprotocol = "plumb.v1+json"
	// maxSocketPath is the macOS sun_path limit; a longer path is refused, never truncated (APP_DESIGN §8.9).
	maxSocketPath = 104
)

// ErrRejected is returned when plumbd answers a request with an error.
var ErrRejected = errors.New("hook: plumbd rejected the request")

// RequestOverSocket opens the local door, says hello, and makes one request. ctx carries the 250 ms budget.
// The one request today is system.ping carrying the session id; the duplicate guard's own operation arrives with
// the CLI and MCP milestone (M8), and replaces only the method and params below.
func RequestOverSocket(ctx context.Context, socket, session string) error {
	if len(socket) >= maxSocketPath {
		return fmt.Errorf("hook: socket path is %d bytes, limit %d", len(socket), maxSocketPath-1)
	}
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}}}
	c, resp, err := websocket.Dial(ctx, "ws://plumbd"+wsPath, &websocket.DialOptions{
		HTTPClient:      hc,
		Subprotocols:    []string{subprotocol},
		CompressionMode: websocket.CompressionDisabled,
	})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return err
	}
	// The process exits right after; skip the close handshake so a slow peer cannot hold it.
	defer func() { _ = c.CloseNow() }()
	if err := exchange(ctx, c, helloRequest()); err != nil {
		return err
	}
	return exchange(ctx, c, rpcRequest("2", methodPing, map[string]string{"nonce": session}))
}

// exchange sends one request and reads its one reply; an "error" member in the reply is ErrRejected.
func exchange(ctx context.Context, c *websocket.Conn, req string) error {
	_, err := call(ctx, c, req)
	return err
}

// call sends one request and returns the reply's bytes.
func call(ctx context.Context, c *websocket.Conn, req string) ([]byte, error) {
	if err := c.Write(ctx, websocket.MessageText, []byte(req)); err != nil {
		return nil, err
	}
	_, data, err := c.Read(ctx)
	if err != nil {
		return nil, err
	}
	if hasMember(data, "error") {
		return nil, ErrRejected
	}
	return data, nil
}

// CheckOverSocket opens the local door, says hello, and asks agents.sessions for this one session. It returns the
// documents the session's written code affects that it has not updated; none when the daemon could not work them out.
func CheckOverSocket(ctx context.Context, socket, session, cwd string) ([]string, error) {
	if len(socket) >= maxSocketPath {
		return nil, fmt.Errorf("hook: socket path is %d bytes, limit %d", len(socket), maxSocketPath-1)
	}
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}}}
	c, resp, err := websocket.Dial(ctx, "ws://plumbd"+wsPath, &websocket.DialOptions{
		HTTPClient:      hc,
		Subprotocols:    []string{subprotocol},
		CompressionMode: websocket.CompressionDisabled,
	})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = c.CloseNow() }()
	if err := exchange(ctx, c, helloRequest()); err != nil {
		return nil, err
	}
	data, err := call(ctx, c, rpcRequest("2", methodSessions, map[string]any{"session_id": session, "repo_path": cwd, "limit": 1}))
	if err != nil {
		return nil, err
	}
	var reply struct {
		Result struct {
			Sessions []struct {
				DocsToUpdate  []string `json:"docs_to_update"`
				ImpactChecked bool     `json:"impact_checked"`
			} `json:"sessions"`
		} `json:"result"`
	}
	if json.Unmarshal(data, &reply) != nil || len(reply.Result.Sessions) == 0 || !reply.Result.Sessions[0].ImpactChecked {
		return nil, nil
	}
	return reply.Result.Sessions[0].DocsToUpdate, nil
}

const (
	methodHello    = "session.hello"
	methodPing     = "system.ping"
	methodSessions = "agents.sessions"
	opsVersion     = "plumb.v1.0"
)

// helloParams is the hook's session.hello: a peer-authenticated client that asks for no features.
func helloParams() map[string]any {
	return map[string]any{
		"client":       map[string]string{"name": "plumb-hook", "version": "0", "platform": "hook", "build": "0"},
		"auth":         map[string]string{"kind": "peer"},
		"want":         map[string]any{"ops_version": opsVersion, "features": []string{}},
		"capabilities": []string{},
	}
}

func helloRequest() string { return rpcRequest("1", methodHello, helloParams()) }

// rpcRequest frames one JSON-RPC request around params.
func rpcRequest(id, method string, params any) string {
	b, err := json.Marshal(struct {
		JSONRPC string `json:"jsonrpc"`
		ID      string `json:"id"`
		Method  string `json:"method"`
		Params  any    `json:"params"`
	}{"2.0", id, method, params})
	if err != nil {
		return ""
	}
	return string(b)
}
