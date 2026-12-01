// Package session runs one plumb.v1 connection after its door accepted it (AM1 §5.3-§5.5): the handshake with its
// timeout, the heartbeat, concurrent requests with max_inflight and $/cancel, subscriptions with a bounded send
// queue and sub.reset, and the close codes. It knows nothing about WebSocket or sockets: a door adapts its transport
// to Conn, authenticates the peer and hands over the Principal.
package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
)

// ErrFrameTooLarge is what Conn.Read returns for a text frame over gen.MaxTextFrameBytes (close 4413).
var ErrFrameTooLarge = errors.New("frame too large")

// Frame is one WebSocket data frame.
type Frame struct {
	Binary bool
	Data   []byte
}

// Conn is one transport connection. Read is only called from one goroutine and Write from another; Ping may run
// while both are active. Close sends a close frame with code after what was written; Abort drops the connection.
type Conn interface {
	Read(ctx context.Context) (Frame, error)
	Write(ctx context.Context, data []byte) error
	Ping(ctx context.Context) error
	Close(code gen.CloseCode, reason string) error
	Abort() error
}

// Defaults from AM1 §5.3-§5.5.
const (
	DefaultMaxInflight      = 32
	DefaultMaxSubscriptions = 64
	DefaultSendQueueEvents  = 1000
	DefaultSendQueueBytes   = 8 << 20
	// closeDrainTimeout bounds how long queued frames may take to drain before the close frame.
	closeDrainTimeout = 5 * time.Second
)

// Config is what a door gives every session it accepts.
type Config struct {
	Server gen.ServerInfo
	// AuthKind is the only hello auth.kind this door accepts (AM1 §5.1: "peer" on the local socket).
	AuthKind gen.AuthKind
	// Principal is who the door authenticated; Account is that principal's Account (AM1 §6.1).
	Principal  gen.Principal
	Account    gen.Account
	Authorizer dispatch.Authorizer
	Clock      clock.Clock
	Logger     *slog.Logger
	// NewSessionID returns a fresh session id; the default is 16 random bytes in hex.
	NewSessionID func() string
	// Zero values below mean the AM1 default.
	HandshakeTimeout  time.Duration
	HeartbeatInterval time.Duration
	MaxInflight       int
	MaxSubscriptions  int
	SendQueueEvents   int
	SendQueueBytes    int

	// Ops binds extra catalogue methods (method -> handler) through the dispatcher, after the session's own; a
	// mode uses it to serve its op set. A method that is not in the catalogue stays unreachable (method not
	// found). session.welcome ops[] lists only bound methods.
	Ops map[string]gen.Handler[*gen.Principal]
	// Topics adds or replaces topic sources; system.ticks and account.changes are built in, and a nil source
	// withdraws one. Subscribing to a catalogue topic without a source answers plumb_code unavailable.
	Topics map[gen.Topic]TopicSource
	// Features is session.welcome features[] (for example "demo").
	Features []string

	// Access, when set, makes the dispatcher enforce the person's per-repository agent access (agents.access).
	Access dispatch.AccessSource

	// wrap lets this package's tests replace handlers; nil everywhere else.
	wrap func(*dispatch.Dispatcher)
}

func (c *Config) withDefaults() Config {
	d := *c
	c = &d
	if c.Clock == nil {
		c.Clock = clock.System{}
	}
	if c.Logger == nil {
		c.Logger = slog.New(slog.DiscardHandler)
	}
	if c.NewSessionID == nil {
		c.NewSessionID = randomID
	}
	if c.HandshakeTimeout <= 0 {
		c.HandshakeTimeout = gen.HandshakeTimeout
	}
	if c.HeartbeatInterval <= 0 {
		c.HeartbeatInterval = gen.HeartbeatInterval
	}
	c.MaxInflight = orDefault(c.MaxInflight, DefaultMaxInflight)
	c.MaxSubscriptions = orDefault(c.MaxSubscriptions, DefaultMaxSubscriptions)
	c.SendQueueEvents = orDefault(c.SendQueueEvents, DefaultSendQueueEvents)
	c.SendQueueBytes = orDefault(c.SendQueueBytes, DefaultSendQueueBytes)
	if c.Principal.Scopes == nil {
		c.Principal.Scopes = []string{}
	}
	return d
}

func orDefault(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}

func randomID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never returns an error (Go 1.24+)
	return "ses_" + hex.EncodeToString(b[:])
}

type session struct {
	cfg     Config
	conn    Conn
	q       *sendQueue
	disp    *dispatch.Dispatcher
	sources map[gen.Topic]TopicSource

	dead     chan struct{} // closed when the transport failed (write error, missed pongs)
	deadOnce sync.Once

	// The heartbeat's view of the peer (pf-06). activity counts frames read from the peer and frames it took from
	// us (each completed Write); lastIn and lastOut are when the latest of each happened (unix ns, for logs).
	activity atomic.Uint64
	lastIn   atomic.Int64
	lastOut  atomic.Int64
	client   atomic.Pointer[gen.ClientInfo] // set by the hello, for logs

	mu       sync.Mutex
	inflight map[string]context.CancelFunc
	subs     map[string]*subscription
	nextSub  int
	stopped  bool           // set by stopWork: no new subscription or producer may start
	work     sync.WaitGroup // request goroutines and subscription producers
}

// Run serves conn until it ends and returns the close code it sent, or 0 when the connection was dropped (the
// peer went away, or the heartbeat failed). Cancelling ctx closes the session with 4503 (daemon restarting).
func Run(ctx context.Context, config *Config, conn Conn) gen.CloseCode {
	cfg := config.withDefaults()
	inner, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	s := &session{
		cfg:      cfg,
		conn:     conn,
		q:        newSendQueue(cfg.SendQueueEvents, cfg.SendQueueBytes),
		dead:     make(chan struct{}),
		inflight: map[string]context.CancelFunc{},
		subs:     map[string]*subscription{},
	}
	s.disp = dispatch.New(handlers{s}, cfg.Authorizer, cfg.Logger)
	if cfg.Access != nil {
		s.disp.SetAccess(cfg.Access)
	}
	for _, method := range slices.Sorted(maps.Keys(cfg.Ops)) {
		s.disp.Override(method, cfg.Ops[method])
	}
	s.sources = builtinTopics(&s.cfg, handlers{s}.account)
	for _, topic := range slices.Sorted(maps.Keys(cfg.Topics)) {
		if src := cfg.Topics[topic]; src != nil {
			s.sources[topic] = src
		} else {
			delete(s.sources, topic)
		}
	}
	if cfg.wrap != nil {
		cfg.wrap(s.disp)
	}

	frames := make(chan Frame)
	readErr := make(chan error, 1)
	var bg sync.WaitGroup
	bg.Go(func() { s.readLoop(inner, frames, readErr) })
	bg.Go(func() { s.heartbeat(inner) })
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		s.writeLoop(inner)
	}()

	code, reason := s.serve(inner, ctx.Done(), frames, readErr)
	s.q.close()
	s.stopWork()
	if code != 0 {
		drain := time.NewTimer(closeDrainTimeout)
		select {
		case <-writerDone:
		case <-s.dead:
		case <-drain.C:
		}
		drain.Stop()
		// Close before cancelling: a read whose context is cancelled drops the connection without a close frame.
		if err := conn.Close(code, reason); err != nil {
			cfg.Logger.DebugContext(ctx, "close", slog.Any("error", err))
		}
		cancel()
		<-writerDone
	} else {
		cancel()
		<-writerDone
		_ = conn.Abort()
	}
	bg.Wait()
	cfg.Logger.DebugContext(ctx, "session ended", slog.Int("close_code", int(code)), slog.String("reason", reason))
	return code
}

// serve runs the handshake and then the message loop; it returns the close code to send (0: drop) and its reason.
// ctx is the session's own lifetime; stop is closed when the daemon shuts down.
func (s *session) serve(ctx context.Context, stop <-chan struct{}, frames <-chan Frame, readErr <-chan error) (gen.CloseCode, string) {
	timer := time.NewTimer(s.cfg.HandshakeTimeout)
	select {
	case <-stop:
		timer.Stop()
		return gen.CloseDaemonRestarting, "daemon restarting"
	case <-s.dead:
		timer.Stop()
		return 0, "transport failed"
	case err := <-readErr:
		timer.Stop()
		return readFailure(err)
	case <-timer.C:
		return gen.CloseHandshakeTimeout, "no session.hello within the handshake timeout"
	case f := <-frames:
		timer.Stop()
		if code, reason := s.hello(ctx, f); code != 0 {
			return code, reason
		}
	}
	for {
		// While max_inflight responses wait unsent, take no more requests: the client is not reading, and the
		// transport's own flow control pushes back on it (AM1 §5.5). Ping and pong are the transport's, not ours.
		in := frames
		if s.q.unsent() >= s.cfg.MaxInflight {
			in = nil
		}
		select {
		case <-stop:
			return gen.CloseDaemonRestarting, "daemon restarting"
		case <-s.dead:
			return 0, "transport failed"
		case err := <-readErr:
			return readFailure(err)
		case <-s.q.drained:
		case f := <-in:
			if code, reason := s.handle(ctx, f); code != 0 {
				return code, reason
			}
		}
	}
}

func readFailure(err error) (gen.CloseCode, string) {
	if errors.Is(err, ErrFrameTooLarge) {
		return gen.CloseFrameTooLarge, "text frame larger than max_frame"
	}
	return 0, "connection closed"
}

func (s *session) readLoop(ctx context.Context, frames chan<- Frame, readErr chan<- error) {
	for {
		f, err := s.conn.Read(ctx)
		if err != nil {
			readErr <- err
			return
		}
		s.lastIn.Store(time.Now().UnixNano())
		s.activity.Add(1)
		select {
		case frames <- f:
		case <-ctx.Done():
			return
		}
	}
}

func (s *session) writeLoop(ctx context.Context) {
	for {
		data, ok := s.q.pop(ctx)
		if !ok {
			return
		}
		if err := s.conn.Write(ctx, data); err != nil {
			s.die()
			return
		}
		s.lastOut.Store(time.Now().UnixNano())
		s.activity.Add(1)
	}
}

// heartbeat pings every HeartbeatInterval; two missed pongs in a row drop the connection (AM1 §5.3). A ping only
// counts as missed when the peer was silent for its whole wait: it sent no frame and took none of ours. A pong is
// late, or the ping never reaches the wire, while this side is busy (a large answer still being written, a request
// burst ahead of it, a loaded machine), and the peer that is reading that answer or sending requests is alive, so
// the app never loses plumbd because plumbd was busy (pf-06). A peer that has stopped reading and sending still
// misses two pongs and is dropped, as before.
func (s *session) heartbeat(ctx context.Context) {
	t := time.NewTicker(s.cfg.HeartbeatInterval)
	defer t.Stop()
	missed := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		before := s.activity.Load()
		sent := time.Now()
		pctx, cancel := context.WithTimeout(ctx, s.cfg.HeartbeatInterval)
		err := s.conn.Ping(pctx)
		cancel()
		if ctx.Err() != nil {
			return
		}
		rtt := time.Since(sent)
		if err == nil {
			missed = 0
			if rtt >= slowPong {
				s.cfg.Logger.InfoContext(ctx, "heartbeat pong was slow", s.peerState(rtt)...)
			}
			continue
		}
		if s.activity.Load() != before {
			missed = 0
			s.cfg.Logger.InfoContext(ctx, "heartbeat pong missed while the peer was active; keeping the connection",
				append(s.peerState(rtt), slog.Any("error", err))...)
			continue
		}
		missed++
		if missed >= 2 {
			s.cfg.Logger.InfoContext(ctx, "two heartbeat pongs missed; dropping the connection",
				append(s.peerState(rtt), slog.Any("error", err))...)
			s.die()
			return
		}
	}
}

// slowPong is the round trip from which the heartbeat logs a pong as slow, so a late one can be explained.
const slowPong = 5 * time.Second

// peerState describes the connection for a heartbeat log line: who the peer is, how long the ping took, when the
// peer last sent a frame and last took one, and how much work is waiting on this connection.
func (s *session) peerState(rtt time.Duration) []any {
	since := func(ns int64) string {
		if ns == 0 {
			return "never"
		}
		return time.Since(time.Unix(0, ns)).Round(time.Millisecond).String()
	}
	client := "before hello"
	if c := s.client.Load(); c != nil {
		client = c.Name + " " + c.Version + " (" + c.Platform + ")"
	}
	s.mu.Lock()
	inflight := len(s.inflight)
	s.mu.Unlock()
	return []any{
		slog.String("client", client), slog.Duration("ping_wait", rtt.Round(time.Millisecond)),
		slog.String("last_frame_in", since(s.lastIn.Load())), slog.String("last_frame_out", since(s.lastOut.Load())),
		slog.Int("inflight", inflight), slog.Int("unsent_responses", s.q.unsent()),
	}
}

func (s *session) die() { s.deadOnce.Do(func() { close(s.dead) }) }

// stopWork cancels every request and subscription and waits for their goroutines.
func (s *session) stopWork() {
	s.mu.Lock()
	s.stopped = true
	for _, id := range slices.Sorted(maps.Keys(s.inflight)) {
		s.inflight[id]()
	}
	for _, id := range slices.Sorted(maps.Keys(s.subs)) {
		s.subs[id].end()
		delete(s.subs, id)
	}
	s.mu.Unlock()
	s.work.Wait()
}

// ClientPrincipals is implemented by a door's Authorizer when the principal of a session depends on which client
// says hello on that door (AM1 §6.1: the local door's peer is the local owner, or an agent principal acting for
// them, APP_DESIGN 15.3 #10). PrincipalFor returns the principal for client, or a copy of door.
type ClientPrincipals interface {
	PrincipalFor(door *gen.Principal, client gen.ClientInfo) gen.Principal
}

// helloPrincipal is the session's principal after the hello: the door's, narrowed by the Authorizer when it
// implements ClientPrincipals. A client can only lower its rights this way: anything other than the door's
// principal itself must be an agent or device principal acting for it, in its org. It fails closed: any other
// principal makes ok false and the hello is refused, so a faulty Authorizer can never raise a client to the door's.
func (s *session) helloPrincipal(ctx context.Context, client gen.ClientInfo) (p gen.Principal, ok bool) {
	door := s.cfg.Principal
	cp, isCP := s.cfg.Authorizer.(ClientPrincipals)
	if !isCP {
		return door, true
	}
	p = cp.PrincipalFor(&door, client)
	if p.SubjectID == door.SubjectID && p.Kind == door.Kind {
		return door, true
	}
	if (p.Kind != gen.PrincipalKindAgent && p.Kind != gen.PrincipalKindDevice) || p.ActingFor != door.SubjectID || p.OrgID != door.OrgID {
		s.cfg.Logger.WarnContext(ctx, "refused a hello principal that does not act for the door's",
			slog.String("subject", p.SubjectID), slog.String("kind", string(p.Kind)))
		return door, false
	}
	if p.Scopes == nil {
		p.Scopes = []string{}
	}
	return p, true
}

// hello handles the first frame (AM1 §5.3 step 1-2).
func (s *session) hello(ctx context.Context, f Frame) (gen.CloseCode, string) {
	if f.Binary {
		return gen.CloseMalformedMessage, "binary frame before session.hello"
	}
	m, err := parse(f.Data)
	if err != nil {
		return gen.CloseMalformedMessage, err.Error()
	}
	if m.Method != gen.MethodSessionHello || m.ID == "" {
		return gen.CloseNotAuthenticated, "the first message must be the session.hello request"
	}
	params := new(gen.SessionHelloParams)
	if err := decodeParams(m.Params, params); err != nil {
		s.reply(ctx, m.ID, nil, dispatch.InvalidParams(err))
		return gen.CloseMalformedMessage, "invalid session.hello params"
	}
	if !strings.HasPrefix(params.Want.OpsVersion, protocolMajor) {
		return gen.CloseUnsupportedProtocol, "unsupported protocol version " + params.Want.OpsVersion
	}
	if params.Auth.Kind != s.cfg.AuthKind {
		return gen.CloseNotAuthenticated, "this door accepts auth.kind " + string(s.cfg.AuthKind)
	}
	principal, ok := s.helloPrincipal(ctx, params.Client)
	if !ok {
		return gen.CloseForbidden, "this client may not act as that principal here"
	}
	s.cfg.Principal = principal
	client := params.Client
	s.client.Store(&client)
	welcome, err := handlers{s}.SessionHello(ctx, &s.cfg.Principal, params)
	if err != nil {
		return gen.CloseInternalError, "internal error"
	}
	s.reply(ctx, m.ID, welcome, nil)
	if params.Resume != nil {
		// A resume entry names only sub, topic and cursor, not the topic params, so no source can rebuild the
		// subscription: each gets sub.reset and the client subscribes again, with its cursor, which lets a source
		// that retains history replay (TopicRequest.Cursor; AM1 §5.5).
		for _, rs := range params.Resume.Subscriptions {
			s.notify(ctx, gen.MethodSubReset, &gen.SubResetParams{Sub: rs.Sub, Reason: gen.SubResetReasonCursorExpired})
		}
	}
	return 0, ""
}

// protocolMajor prefixes every ops_version this server speaks: any plumb.v1 minor (AM1 §5.3, §5.8).
var protocolMajor = gen.ProtocolVersion[:strings.LastIndexByte(gen.ProtocolVersion, '.')+1]

// handle handles one frame after the handshake.
func (s *session) handle(ctx context.Context, f Frame) (gen.CloseCode, string) {
	if f.Binary {
		return gen.CloseMalformedMessage, "binary frames are not accepted from clients"
	}
	m, err := parse(f.Data)
	if err != nil {
		return gen.CloseMalformedMessage, err.Error()
	}
	if m.ID == "" {
		s.notification(ctx, m)
		return 0, ""
	}
	if m.Method == gen.MethodSessionHello {
		s.reply(ctx, m.ID, nil, &gen.RPCError{Code: int64(gen.ErrorCodeInvalidRequest), Message: "the session is already open"})
		return 0, ""
	}
	s.mu.Lock()
	if _, dup := s.inflight[m.ID]; dup {
		s.mu.Unlock()
		s.reply(ctx, m.ID, nil, &gen.RPCError{Code: int64(gen.ErrorCodeInvalidRequest), Message: "request id " + m.ID + " is already in flight"})
		return 0, ""
	}
	if len(s.inflight) >= s.cfg.MaxInflight {
		s.mu.Unlock()
		s.reply(ctx, m.ID, nil, gen.NewApplicationError(gen.PlumbCodeRateLimited, "error.max_inflight",
			"too many requests in flight on this connection", true, nil))
		return 0, ""
	}
	rctx, cancel := context.WithCancel(ctx)
	s.inflight[m.ID] = cancel
	s.work.Go(func() {
		defer cancel()
		result, rpcErr := s.disp.Call(rctx, &s.cfg.Principal, m.Method, m.Params)
		s.mu.Lock()
		delete(s.inflight, m.ID)
		s.mu.Unlock()
		s.reply(ctx, m.ID, result, rpcErr)
		if r, ok := result.(*gen.SubscribeResult); ok {
			s.startSub(ctx, r.Sub)
		}
	})
	s.mu.Unlock()
	return 0, ""
}

// notification handles a client notification; unknown ones are ignored, as JSON-RPC allows.
func (s *session) notification(ctx context.Context, m message) {
	if m.Method != gen.MethodCancel {
		s.cfg.Logger.DebugContext(ctx, "ignored notification", slog.String("method", m.Method))
		return
	}
	params := new(gen.CancelParams)
	if err := decodeParams(m.Params, params); err != nil {
		s.cfg.Logger.DebugContext(ctx, "ignored $/cancel", slog.Any("error", err))
		return
	}
	s.mu.Lock()
	cancel := s.inflight[params.ID]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *session) reply(ctx context.Context, id string, result any, rpcErr *gen.RPCError) {
	var (
		data []byte
		err  error
	)
	if rpcErr != nil {
		data, err = encodeError(id, rpcErr)
	} else {
		data, err = encodeResult(id, result)
	}
	if err != nil {
		s.cfg.Logger.ErrorContext(ctx, "encode response", slog.String("id", id), slog.Any("error", err))
		data, err = encodeError(id, &gen.RPCError{Code: int64(gen.ErrorCodeInternalError), Message: "internal error"})
		if err != nil {
			return
		}
	}
	s.q.pushResponse(data)
}

func (s *session) notify(ctx context.Context, method string, params any) {
	data, err := encodeNotification(method, params)
	if err != nil {
		s.cfg.Logger.ErrorContext(ctx, "encode notification", slog.String("method", method), slog.Any("error", err))
		return
	}
	s.q.push(data)
}
