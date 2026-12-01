// Package server is plumbd's endpoints (AM1 §3, §5.1). Today that is the local door: a Unix socket in a 0700
// directory, the socket itself 0600, serving WebSocket at /v1/ws with the plumb.v1+json subprotocol. The door
// authenticates the peer by its uid and hands the connection to package session.
package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// Peer check failures (AM1 §5.1). An unknown peer is closed with 4401, a peer that is another user with 4403.
var (
	ErrPeerUnknown   = errors.New("peer credentials unavailable")
	ErrPeerForbidden = errors.New("peer is not the daemon's user")
	// ErrPeerUnsigned (peersig.go) is a same-user peer not signed by plumbd's developer, closed with 4403 in strict
	// mode.
)

// Config configures a Server.
type Config struct {
	// Session is the template every accepted session gets: server info, auth kind, principal, account.
	Session session.Config
	Logger  *slog.Logger
	// PeerCheck authenticates the peer of an accepted connection. Nil means the local door's check: CheckPeerUID,
	// then the code signature check of PeerMode with Verifier.
	PeerCheck func(net.Conn) error
	// PeerMode is the server.peer_check setting; empty reads PLUMB_SETTING_SERVER_PEER_CHECK, else warn.
	PeerMode PeerCheckMode
	// Verifier reads code signatures; nil is the platform's (the Security framework on macOS with cgo, else none).
	Verifier CodeVerifier
}

// Server serves plumb.v1 on the listeners given to Serve.
type Server struct {
	cfg      Config
	http     *http.Server
	stopping chan struct{} // closed by Shutdown: every session closes with 4503
	stopOnce sync.Once
	mu       sync.Mutex // guards closing and sessions.Add against Shutdown's Wait
	closing  bool
	sessions sync.WaitGroup
	active   atomic.Int64
}

type connKey struct{}

// New returns a Server; call Serve, then Shutdown.
func New(cfg *Config) *Server {
	s := &Server{cfg: *cfg, stopping: make(chan struct{})}
	if s.cfg.Logger == nil {
		s.cfg.Logger = slog.New(slog.DiscardHandler)
	}
	if s.cfg.Session.Logger == nil {
		s.cfg.Session.Logger = s.cfg.Logger
	}
	if s.cfg.PeerCheck == nil {
		mode := s.cfg.PeerMode
		if mode == "" {
			mode = PeerCheckModeFromEnv(s.cfg.Logger)
		}
		v := s.cfg.Verifier
		if v == nil {
			v = defaultVerifier()
		}
		s.cfg.PeerCheck = newPeerCheck(newSignatureCheck(mode, v, s.cfg.Logger))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+gen.Path, s.serveWS)
	s.http = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: gen.HandshakeTimeout,
		ErrorLog:          slog.NewLogLogger(s.cfg.Logger.Handler(), slog.LevelDebug),
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, connKey{}, c)
		},
	}
	return s
}

// Serve accepts connections on l until Shutdown; it then returns nil.
func (s *Server) Serve(l net.Listener) error {
	if err := s.http.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Shutdown stops accepting, closes every session with 4503 (daemon restarting) and waits for them, or for ctx.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	s.stopOnce.Do(func() { close(s.stopping) })
	err := s.http.Shutdown(ctx)
	done := make(chan struct{})
	go func() {
		s.sessions.Wait()
		close(done)
	}()
	select {
	case <-done:
		return err
	case <-ctx.Done():
		return errors.Join(err, ctx.Err())
	}
}

// Active returns the number of open sessions.
func (s *Server) Active() int { return int(s.active.Load()) }

func (s *Server) serveWS(w http.ResponseWriter, r *http.Request) {
	nc, _ := r.Context().Value(connKey{}).(net.Conn)
	peerErr := ErrPeerUnknown
	if nc != nil {
		peerErr = s.cfg.PeerCheck(nc)
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols:    []string{gen.Subprotocol},
		CompressionMode: websocket.CompressionDisabled, // never on the Unix socket (AM1 §5.2)
	})
	if err != nil {
		s.cfg.Logger.DebugContext(r.Context(), "websocket upgrade refused", slog.Any("error", err))
		return
	}
	c.SetReadLimit(-1) // wsConn.Read enforces max_frame itself, so it can close with 4413
	switch {
	case errors.Is(peerErr, ErrPeerUnsigned):
		s.refuse(r.Context(), c, gen.CloseForbidden, ErrPeerUnsigned.Error(), peerErr)
		return
	case errors.Is(peerErr, ErrPeerForbidden):
		s.refuse(r.Context(), c, gen.CloseForbidden, "peer is not the daemon's user", peerErr)
		return
	case peerErr != nil:
		s.refuse(r.Context(), c, gen.CloseNotAuthenticated, "peer credentials unavailable", peerErr)
		return
	case c.Subprotocol() != gen.Subprotocol:
		s.refuse(r.Context(), c, gen.CloseUnsupportedProtocol, "subprotocol "+gen.Subprotocol+" is required", nil)
		return
	}
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		s.refuse(r.Context(), c, gen.CloseDaemonRestarting, "daemon restarting", nil)
		return
	}
	s.sessions.Add(1)
	s.mu.Unlock()
	s.active.Add(1)
	defer func() {
		s.active.Add(-1)
		s.sessions.Done()
	}()
	// The session ends with the request (the handler owns the hijacked connection) or with Shutdown.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		select {
		case <-s.stopping:
			cancel()
		case <-ctx.Done():
		}
	}()
	session.Run(ctx, &s.cfg.Session, &wsConn{c: c, log: s.cfg.Logger})
}

func (s *Server) refuse(ctx context.Context, c *websocket.Conn, code gen.CloseCode, reason string, cause error) {
	s.cfg.Logger.InfoContext(ctx, "connection refused", slog.String("close", code.String()), slog.Any("cause", cause))
	_ = c.Close(websocket.StatusCode(code), reason)
}

// wsConn adapts a coder/websocket connection to session.Conn.
type wsConn struct {
	c   *websocket.Conn
	log *slog.Logger
}

func (w *wsConn) Read(ctx context.Context) (session.Frame, error) {
	typ, r, err := w.c.Reader(ctx)
	for err != nil && pongMissedItsWindow(ctx, err) {
		w.log.InfoContext(ctx, "pong to the client's ping not sent: plumbd was still writing to a client that reads "+
			"slowly; keeping the connection", slog.Any("error", err))
		typ, r, err = w.c.Reader(ctx)
	}
	if err != nil {
		return session.Frame{}, err
	}
	data, err := io.ReadAll(io.LimitReader(r, gen.MaxTextFrameBytes+1))
	if err != nil {
		return session.Frame{}, err
	}
	if len(data) > gen.MaxTextFrameBytes {
		return session.Frame{}, session.ErrFrameTooLarge
	}
	return session.Frame{Binary: typ == websocket.MessageBinary, Data: data}, nil
}

// writeFragment is the largest frame plumbd writes; a longer answer goes out as one message in fragments of this
// size (RFC 6455 §5.4). coder/websocket gives a pong 5 s to get the write lock and onto the wire, and fails the read
// side when it cannot. A frame holds the write lock until the peer has taken all of it, so a whole large answer in
// one frame kept the pong to a slow-reading client's ping waiting longer than that, and plumbd dropped a client that
// was still reading (pf-06b). Between fragments a pong (and plumbd's own heartbeat ping) gets its turn, after at
// most one fragment's worth of the peer's reading.
const writeFragment = 32 << 10

// pongMissedItsWindow reports whether a read failed only because coder/websocket could not get the pong to the
// peer's ping onto the wire within its fixed 5 s: the write lock stayed busy with an answer to a client that is
// reading slowly, or that client was itself waiting to write to us. The ping frame was read in full and nothing was
// written, so the connection is intact and reading can go on; the client gets no pong for that one ping, which its
// heartbeat tolerates, instead of losing plumbd (pf-06b). Our read context has no deadline, so a deadline error
// with ctx still live is the library's own. If the pong did start and its write timed out, the library has closed
// the connection, and the next read fails with that instead.
func pongMissedItsWindow(ctx context.Context, err error) bool {
	return errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil
}

func (w *wsConn) Write(ctx context.Context, data []byte) error {
	if len(data) <= writeFragment {
		return w.c.Write(ctx, websocket.MessageText, data)
	}
	mw, err := w.c.Writer(ctx, websocket.MessageText)
	if err != nil {
		return err
	}
	for len(data) > 0 {
		n := min(len(data), writeFragment)
		if _, err := mw.Write(data[:n]); err != nil {
			return err // the session drops the connection on a failed write; the message stays unfinished
		}
		data = data[n:]
	}
	return mw.Close()
}

func (w *wsConn) Ping(ctx context.Context) error { return w.c.Ping(ctx) }

func (w *wsConn) Close(code gen.CloseCode, reason string) error {
	return w.c.Close(websocket.StatusCode(code), reason)
}

func (w *wsConn) Abort() error { return w.c.CloseNow() }

// DefaultShutdownTimeout is how long plumbd waits for sessions to close on shutdown.
const DefaultShutdownTimeout = 10 * time.Second
