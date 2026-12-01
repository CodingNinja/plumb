package mcp

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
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

	"plumb.app/backend/internal/protocol/gen"
)

const (
	dialTimeout = 5 * time.Second
	// maxSocketPath is the macOS sun_path limit; a longer path is refused, never truncated (APP_DESIGN 8.9).
	maxSocketPath = 104
)

// errUnreachable means plumbd could not be reached over the socket (down, no socket file, dropped mid-call).
var errUnreachable = errors.New("plumbd is not reachable")

// ValidateSocket refuses anything that is not a plain Unix socket path: the bridge dials only unix (#6).
func ValidateSocket(socket string) error {
	switch {
	case socket == "":
		return errors.New("no plumbd socket: pass --socket <path>, or set PLUMB_SOCKET or PLUMB_DATA_DIR")
	case strings.Contains(socket, "://"):
		return fmt.Errorf("socket %q is not a Unix socket path: the bridge dials only unix sockets", socket)
	case strings.ContainsRune(socket, 0):
		return errors.New("socket path contains a NUL byte")
	case len(socket) >= maxSocketPath:
		return fmt.Errorf("socket path is %d bytes, limit %d", len(socket), maxSocketPath-1)
	}
	return nil
}

// DefaultSocket is where plumbd listens when nobody says otherwise, resolved the way plumbd resolves it:
// $PLUMB_SOCKET, else <data>/run/plumb.sock where data is $PLUMB_DATA_DIR, else <user config dir>/Plumb. It is ""
// only when none of those can be known.
func DefaultSocket() string {
	if s := os.Getenv("PLUMB_SOCKET"); s != "" {
		return s
	}
	data := os.Getenv("PLUMB_DATA_DIR")
	if data == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		data = filepath.Join(base, "Plumb")
	}
	return filepath.Join(data, "run", "plumb.sock")
}

// door is one plumb.v1 session to plumbd's local door, as the agent principal. It is reconnected on the next call
// after a drop. Calls are safe for concurrent use; the session carries many in flight.
type door struct {
	socket string

	mu     sync.Mutex // guards the fields below
	cur    *link
	nextID int64
}

// link is one live connection and its reader.
type link struct {
	conn    *websocket.Conn
	ops     map[string]bool
	mu      sync.Mutex
	pending map[string]chan frame
	dead    chan struct{} // closed when the reader ends
	err     error         // why, valid after dead is closed
}

type frame struct {
	Result jsontext.Value `json:"result"`
	Error  *gen.RPCError  `json:"error"`
	ID     string         `json:"id"`
}

func newDoor(socket string) *door { return &door{socket: socket} }

// close drops the connection, if any.
func (d *door) close() {
	d.mu.Lock()
	l := d.cur
	d.cur = nil
	d.mu.Unlock()
	if l != nil {
		_ = l.conn.CloseNow()
	}
}

// link returns the live connection, dialling and saying hello when there is none.
func (d *door) link(ctx context.Context) (*link, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cur != nil {
		select {
		case <-d.cur.dead:
			d.cur = nil
		default:
			return d.cur, nil
		}
	}
	l, err := d.connect(ctx)
	if err != nil {
		return nil, err
	}
	d.cur = l
	return l, nil
}

func (d *door) connect(ctx context.Context) (*link, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var nd net.Dialer
		return nd.DialContext(ctx, "unix", d.socket)
	}}}
	c, resp, err := websocket.Dial(ctx, "ws://plumbd"+gen.Path, &websocket.DialOptions{
		HTTPClient:      hc,
		Subprotocols:    []string{gen.Subprotocol},
		CompressionMode: websocket.CompressionDisabled,
	})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return nil, fmt.Errorf("%w at %s: %w", errUnreachable, d.socket, err)
	}
	c.SetReadLimit(gen.MaxTextFrameBytes + 1024)
	l := &link{conn: c, pending: map[string]chan frame{}, dead: make(chan struct{})}
	go l.read(context.WithoutCancel(ctx))
	d.nextID++
	hello := map[string]any{
		"client":       map[string]string{"name": gen.MCPBridgeClientName, "version": "0", "platform": "mcp-bridge", "build": "0"},
		"auth":         map[string]string{"kind": "peer"},
		"want":         map[string]any{"ops_version": gen.ProtocolVersion, "features": []string{}},
		"capabilities": []string{},
	}
	raw, rpcErr, err := l.call(ctx, strconv.FormatInt(d.nextID, 10), "session.hello", hello)
	if err != nil {
		_ = c.CloseNow()
		return nil, fmt.Errorf("%w at %s: %w", errUnreachable, d.socket, err)
	}
	if rpcErr != nil {
		_ = c.CloseNow()
		return nil, rpcErr
	}
	var w struct {
		Ops []string `json:"ops"`
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		_ = c.CloseNow()
		return nil, fmt.Errorf("plumbd sent a welcome the bridge cannot read: %w", err)
	}
	l.ops = make(map[string]bool, len(w.Ops))
	for _, o := range w.Ops {
		l.ops[o] = true
	}
	return l, nil
}

// read delivers response frames to their callers until the connection ends; notifications are dropped.
func (l *link) read(ctx context.Context) {
	var err error
	defer func() {
		l.mu.Lock()
		l.err = err
		close(l.dead)
		l.mu.Unlock()
		_ = l.conn.CloseNow()
	}()
	for {
		var data []byte
		_, data, err = l.conn.Read(ctx)
		if err != nil {
			return
		}
		var f frame
		if json.Unmarshal(data, &f) != nil || f.ID == "" {
			continue
		}
		l.mu.Lock()
		ch := l.pending[f.ID]
		delete(l.pending, f.ID)
		l.mu.Unlock()
		if ch != nil {
			ch <- f
		}
	}
}

// call sends one request and waits for its response, the connection's end or ctx.
func (l *link) call(ctx context.Context, id, method string, params any) (jsontext.Value, *gen.RPCError, error) {
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return nil, nil, err
	}
	ch := make(chan frame, 1)
	l.mu.Lock()
	l.pending[id] = ch
	l.mu.Unlock()
	forget := func() {
		l.mu.Lock()
		delete(l.pending, id)
		l.mu.Unlock()
	}
	if err := l.conn.Write(ctx, websocket.MessageText, req); err != nil {
		forget()
		return nil, nil, err
	}
	select {
	case f := <-ch:
		return f.Result, f.Error, nil
	case <-l.dead:
		forget()
		select { // a response may have raced the end
		case f := <-ch:
			return f.Result, f.Error, nil
		default:
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		return nil, nil, fmt.Errorf("connection ended: %w", l.err)
	case <-ctx.Done():
		forget()
		return nil, nil, ctx.Err()
	}
}

// call runs one op. An op the session's welcome does not list fails at once with JSON-RPC's method-not-found
// code; a dropped connection is redialled once; an RPC error from plumbd is returned as *gen.RPCError
// and a failure to reach plumbd wraps errUnreachable.
func (d *door) call(ctx context.Context, method string, params any) (jsontext.Value, error) {
	var lastErr error
	for range 2 {
		l, err := d.link(ctx)
		if err != nil {
			return nil, err
		}
		if !l.ops[method] { // the welcome did not offer it: an older plumbd than the catalogue
			return nil, &gen.RPCError{Code: codeMethodNotFound, Message: "Method not found"}
		}
		d.mu.Lock()
		d.nextID++
		id := strconv.FormatInt(d.nextID, 10)
		d.mu.Unlock()
		raw, rpcErr, err := l.call(ctx, id, method, params)
		if err == nil {
			if rpcErr != nil {
				return nil, rpcErr
			}
			return raw, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		lastErr = fmt.Errorf("%w at %s: %w", errUnreachable, d.socket, err)
		_ = l.conn.CloseNow()
	}
	return nil, lastErr
}
