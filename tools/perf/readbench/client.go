package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// The wire constants of plumb.v1 (backend/internal/protocol/gen/ops.go). This tool is its own module so it cannot
// import the backend's internal packages; the protocol is plain JSON-RPC over a WebSocket on plumbd's Unix socket.
const (
	wsPath        = "/v1/ws"
	subprotocol   = "plumb.v1+json"
	maxFrameBytes = 1048576
)

// rpcError is a JSON-RPC error answer.
type rpcError struct {
	Code    int            `json:"code"`
	Message string         `json:"message"`
	Data    jsontext.Value `json:"data,omitzero"`
}

func (e *rpcError) Error() string {
	return fmt.Sprintf("rpc %d: %s %s", e.Code, e.Message, string(e.Data))
}

type frame struct {
	ID     string         `json:"id"`
	Result jsontext.Value `json:"result"`
	Error  *rpcError      `json:"error"`
}

// client is one connection to plumbd, as the app has one: requests are answered by id, notifications are dropped.
type client struct {
	ws      *websocket.Conn
	mu      sync.Mutex
	next    int
	pending map[string]chan frame
	timeout time.Duration
}

// dial connects to plumbd's socket, retrying until ctx ends (plumbd may not have opened it yet), and says hello as
// a local client (peer auth), as the app does.
func dial(ctx context.Context, socket, opsVersion string, timeout time.Duration) (*client, error) {
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}}}
	var ws *websocket.Conn
	for {
		var err error
		var resp *http.Response
		ws, resp, err = websocket.Dial(ctx, "ws://plumbd"+wsPath, &websocket.DialOptions{
			HTTPClient: hc, Subprotocols: []string{subprotocol}, CompressionMode: websocket.CompressionDisabled,
		})
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("plumbd's socket %s did not open: %w", socket, err)
		case <-time.After(200 * time.Millisecond):
		}
	}
	ws.SetReadLimit(maxFrameBytes + 1024)
	c := &client{ws: ws, pending: map[string]chan frame{}, timeout: timeout}
	go c.read(context.WithoutCancel(ctx))
	_, err := c.call(ctx, "session.hello", map[string]any{
		"client":       map[string]string{"name": "plumb-readbench", "version": "0", "platform": "macos", "build": "0"},
		"auth":         map[string]string{"kind": "peer"},
		"want":         map[string]any{"ops_version": opsVersion, "features": []string{}},
		"capabilities": []string{},
	})
	if err != nil {
		_ = ws.CloseNow()
		return nil, fmt.Errorf("session.hello: %w", err)
	}
	return c, nil
}

func (c *client) close() { _ = c.ws.CloseNow() }

func (c *client) read(ctx context.Context) {
	for {
		_, data, err := c.ws.Read(ctx)
		if err != nil {
			c.mu.Lock()
			for id, ch := range c.pending {
				close(ch)
				delete(c.pending, id)
			}
			c.mu.Unlock()
			return
		}
		var f frame
		if json.Unmarshal(data, &f) != nil || f.ID == "" {
			continue // a notification
		}
		c.mu.Lock()
		ch := c.pending[f.ID]
		delete(c.pending, f.ID)
		c.mu.Unlock()
		if ch != nil {
			ch <- f
		}
	}
}

// call sends one request and waits for its answer (at most c.timeout: a hang is a failure, not a slow sample).
func (c *client) call(ctx context.Context, method string, params any) (jsontext.Value, error) {
	c.mu.Lock()
	c.next++
	id := strconv.Itoa(c.next)
	ch := make(chan frame, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	if err := c.ws.Write(ctx, websocket.MessageText, req); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	select {
	case f, ok := <-ch:
		if !ok {
			return nil, fmt.Errorf("%s: plumbd closed the connection", method)
		}
		if f.Error != nil {
			return nil, f.Error
		}
		return f.Result, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("%s: no answer in %s: %w", method, c.timeout, ctx.Err())
	}
}
