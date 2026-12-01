// Package cli is the plumb command line (APP_DESIGN 12.5): small commands that ask plumbd, over its local Unix
// socket, and print plain text or --json. Nothing here reads the index itself.
package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/hook"
	"plumb.app/backend/internal/protocol/gen"
)

// clientName is the session.hello client.name of the CLI. It is not the MCP bridge's name, so the local door keeps
// the owner's own rights (adding a repository needs them) instead of lowering the session to a read-only agent.
const clientName = "plumb-cli"

const (
	dialTimeout = 5 * time.Second
	maxSocket   = 104 // the macOS sun_path limit
)

// errUnreachable means plumbd could not be reached (not running, no socket file, dropped mid-call).
var errUnreachable = errors.New("plumbd is not reachable")

// DefaultSocket is where plumbd listens when nothing says otherwise: <data dir>/run/plumb.sock.
func DefaultSocket(getenv func(string) string) string {
	if s := getenv("PLUMB_SOCKET"); s != "" {
		return s
	}
	dir := getenv("PLUMB_DATA_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(base, "Plumb")
	}
	return hook.SocketPath(dir)
}

// Daemon is one plumb.v1 session to plumbd. Tests supply a fake.
type Daemon interface {
	// Call runs one op and returns its raw result. An RPC error comes back as *gen.RPCError; a failure to reach
	// plumbd wraps errUnreachable.
	Call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error)
	// Ops lists the ops plumbd said it serves in its welcome.
	Ops() map[string]bool
	Close()
}

type frame struct {
	Result json.RawMessage `json:"result"`
	Error  *gen.RPCError   `json:"error"`
	ID     string          `json:"id"`
}

type conn struct {
	socket string
	c      *websocket.Conn
	ops    map[string]bool

	mu      sync.Mutex
	pending map[string]chan frame
	dead    chan struct{}
	err     error
	next    int
}

// Dial connects to plumbd's socket and says hello.
func Dial(ctx context.Context, socket string) (Daemon, error) {
	switch {
	case socket == "":
		return nil, errors.New("no plumbd socket: pass --socket <path> or set PLUMB_SOCKET")
	case strings.Contains(socket, "://") || strings.ContainsRune(socket, 0):
		return nil, fmt.Errorf("%q is not a Unix socket path", socket)
	case len(socket) >= maxSocket:
		return nil, fmt.Errorf("socket path is %d bytes, the limit is %d", len(socket), maxSocket-1)
	}
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}}}
	c, resp, err := websocket.Dial(ctx, "ws://plumbd"+gen.Path, &websocket.DialOptions{
		HTTPClient: hc, Subprotocols: []string{gen.Subprotocol}, CompressionMode: websocket.CompressionDisabled,
	})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return nil, fmt.Errorf("%w at %s: %w", errUnreachable, socket, err)
	}
	c.SetReadLimit(gen.MaxTextFrameBytes + 1024)
	d := &conn{socket: socket, c: c, pending: map[string]chan frame{}, dead: make(chan struct{})}
	go d.read(context.WithoutCancel(ctx))
	raw, err := d.Call(ctx, "session.hello", map[string]any{
		"client":       map[string]string{"name": clientName, "version": "0", "platform": "cli", "build": "0"},
		"auth":         map[string]string{"kind": "peer"},
		"want":         map[string]any{"ops_version": gen.ProtocolVersion, "features": []string{}},
		"capabilities": []string{},
	})
	if err != nil {
		_ = c.CloseNow()
		return nil, err
	}
	var w struct {
		Ops []string `json:"ops"`
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		_ = c.CloseNow()
		return nil, fmt.Errorf("plumbd sent a welcome the CLI cannot read: %w", err)
	}
	d.ops = map[string]bool{}
	for _, o := range w.Ops {
		d.ops[o] = true
	}
	return d, nil
}

func (d *conn) Ops() map[string]bool { return d.ops }
func (d *conn) Close()               { _ = d.c.CloseNow() }

func (d *conn) read(ctx context.Context) {
	var err error
	defer func() {
		d.mu.Lock()
		d.err = err
		close(d.dead)
		d.mu.Unlock()
		_ = d.c.CloseNow()
	}()
	for {
		var data []byte
		if _, data, err = d.c.Read(ctx); err != nil {
			return
		}
		var f frame
		if json.Unmarshal(data, &f) != nil || f.ID == "" {
			continue
		}
		d.mu.Lock()
		ch := d.pending[f.ID]
		delete(d.pending, f.ID)
		d.mu.Unlock()
		if ch != nil {
			ch <- f
		}
	}
}

func (d *conn) Call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	req := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	ch := make(chan frame, 1)
	d.mu.Lock()
	d.next++
	id := strconv.Itoa(d.next)
	d.pending[id] = ch
	d.mu.Unlock()
	req["id"] = id
	forget := func() { d.mu.Lock(); delete(d.pending, id); d.mu.Unlock() }
	b, err := json.Marshal(req)
	if err != nil {
		forget()
		return nil, err
	}
	if err := d.c.Write(ctx, websocket.MessageText, b); err != nil {
		forget()
		return nil, fmt.Errorf("%w at %s: %w", errUnreachable, d.socket, err)
	}
	select {
	case f := <-ch:
		if f.Error != nil {
			return nil, f.Error
		}
		return f.Result, nil
	case <-d.dead:
		forget()
		return nil, fmt.Errorf("%w at %s: connection ended", errUnreachable, d.socket)
	case <-ctx.Done():
		forget()
		return nil, ctx.Err()
	}
}

// writeMeta is the _meta every write needs: a fresh idempotency key.
func writeMeta() map[string]any {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return map[string]any{"idempotency_key": "cli-" + hex.EncodeToString(b[:])}
}
