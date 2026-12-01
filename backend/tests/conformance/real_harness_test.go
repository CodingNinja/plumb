package conformance

// The real-mode conformance harness (mp-16): plumbd's real service (service.Build over a daemon on a sandbox copy of
// entropy-small/telltale) behind the real session, the way the demo suites put the demo host behind it. The demo
// scripts' shapes are reused and compared structurally: every result Validate()s, every error is a catalogue
// plumb_code, welcome ops[] equals the bound set, and paging and ordering invariants hold, never values.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/watch"
)

const realFixture = "entropy-small/telltale"

// realDeadline bounds every wait for a frame; waits return as soon as it arrives (lessons rule 9).
var realDeadline = daemontest.WaitDeadline

type realEnv struct {
	t     *testing.T
	env   *daemontest.Env
	cat   *kit.Catalogue
	ops   map[string]gen.Handler[*gen.Principal]
	repo  string
	scope map[string]any
	// live is true when the daemon runs with a watcher (repos.setWatching works only then).
	live bool
}

// openReal indexes a sandbox copy of the fixture (with live updates when live) and builds the catalogue. The
// sandbox's tree hash is taken now and checked again when the test ends (invariant #3): nothing Plumb does in the run
// may change the repository.
func openReal(t *testing.T, live bool) *realEnv {
	t.Helper()
	var env *daemontest.Env
	haveWatch := watch.Default().Available() == nil
	if live && !haveWatch {
		t.Skipf("no watch backend in this build: %v", watch.Default().Available())
	}
	if haveWatch {
		root := daemontest.SandboxCopy(t, realFixture)
		cfg := daemontest.Config(t, testsupport.DataDir(t))
		cfg.Watch = daemon.Live(daemon.LiveOptions{Clock: clock.System{}})
		d := daemontest.OpenDaemon(t, cfg)
		rt, err := d.Register(t.Context(), root)
		if err != nil {
			t.Fatalf("register: %v", err)
		}
		daemontest.WaitIdle(t, rt)
		env = &daemontest.Env{Daemon: d, Repo: rt, Root: root, Config: cfg}
	} else {
		env = daemontest.Open(t, realFixture)
	}
	return newRealEnv(t, env, haveWatch)
}

// openRealPlain indexes a generated plain folder (no git repository) and builds the catalogue over it.
func openRealPlain(t *testing.T) *realEnv {
	t.Helper()
	haveWatch := watch.Default().Available() == nil
	if !haveWatch {
		return newRealEnv(t, daemontest.OpenPlain(t), false)
	}
	root := daemontest.PlainFolder(t)
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	cfg.Watch = daemon.Live(daemon.LiveOptions{Clock: clock.System{}})
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	daemontest.WaitIdle(t, rt)
	return newRealEnv(t, &daemontest.Env{Daemon: d, Repo: rt, Root: root, Config: cfg}, true)
}

func newRealEnv(t *testing.T, env *daemontest.Env, live bool) *realEnv {
	t.Helper()
	cat, err := service.Build(env.Daemon)
	if err != nil {
		t.Fatalf("service.Build: %v", err)
	}
	r := &realEnv{t: t, env: env, cat: cat, ops: cat.Ops(), repo: env.Repo.ID().String(), live: live}
	r.scope = map[string]any{"repo_id": r.repo, "kind": "default"}
	return r
}

// treeGuard is invariant #3 over a sandbox: the tree hash taken when the guard was made equals the hash when the test
// ends. accept moves the baseline to the present, for the user's own edits (made outside Plumb).
type treeGuard struct {
	t      *testing.T
	root   string
	before []string
}

func guardTree(t *testing.T, root string) *treeGuard {
	t.Helper()
	g := &treeGuard{t: t, root: root, before: hashLines(t, root)}
	t.Cleanup(g.check)
	return g
}

func (g *treeGuard) accept() { g.t.Helper(); g.before = hashLines(g.t, g.root) }

func (g *treeGuard) check() {
	after := hashLines(g.t, g.root)
	if slices.Equal(g.before, after) {
		return
	}
	for _, l := range g.before {
		if !slices.Contains(after, l) {
			g.t.Errorf("invariant #3: changed or removed: %s", l)
		}
	}
	for _, l := range after {
		if !slices.Contains(g.before, l) {
			g.t.Errorf("invariant #3: new or changed: %s", l)
		}
	}
}

// hashLines is one digest line per path under root: name, type, mode, mtime in ns and a digest of the content
// (the invariant suite's RepoTreeHasher, which is test code of another package).
func hashLines(t *testing.T, root string) []string {
	t.Helper()
	var lines []string
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		content, kind := "", "dir"
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			if content, err = os.Readlink(path); err != nil {
				return err
			}
			kind = "link"
		case info.Mode().IsRegular():
			if content, err = realFileSum(path); err != nil {
				return err
			}
			kind = "file"
		case !info.IsDir():
			kind = "other"
		}
		lines = append(lines, fmt.Sprintf("%s %s %o %d %s", rel, kind, info.Mode(), info.ModTime().UnixNano(), content))
		return nil
	})
	if err != nil {
		t.Fatalf("hash %s: %v", root, err)
	}
	return lines
}

func realFileSum(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // G304: a sandbox path chosen by the test.
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

var realPrincipal = &gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser, Display: "t", OrgID: "local"}

type validator interface{ Validate() error }

// realPlumbError is err's catalogue code, or an error saying it has none.
func realPlumbError(err error) (gen.PlumbCode, error) {
	var rpc *gen.RPCError
	if !errors.As(err, &rpc) && errors.Is(err, gen.ErrInvalidParams) {
		rpc = dispatch.InvalidParams(err) // the dispatcher's own mapping of a params failure
	}
	if rpc == nil || rpc.Data == nil {
		return "", fmt.Errorf("not a catalogue error: %w", err)
	}
	if !rpc.Data.PlumbCode.Known() {
		return "", fmt.Errorf("plumb_code %q is not in the catalogue", rpc.Data.PlumbCode)
	}
	return rpc.Data.PlumbCode, nil
}

// call runs method through the bound handler. A result must Validate; an error must be a catalogue error, and it is
// returned as its code ("" when the call succeeded).
func (r *realEnv) call(method string, params map[string]any) (map[string]any, gen.PlumbCode) {
	r.t.Helper()
	h, ok := r.ops[method]
	if !ok {
		r.t.Fatalf("%s is not bound", method)
	}
	raw, err := json.Marshal(params)
	if err != nil {
		r.t.Fatal(err)
	}
	res, err := h(r.t.Context(), realPrincipal, func(into any) error { return json.Unmarshal(raw, into) })
	if err != nil {
		code, cerr := realPlumbError(err)
		if cerr != nil {
			r.t.Fatalf("%s: %v", method, cerr)
		}
		return nil, code
	}
	v, ok := res.(validator)
	if !ok {
		r.t.Fatalf("%s: result %T has no Validate", method, res)
	}
	if err := v.Validate(); err != nil {
		r.t.Fatalf("%s: result invalid: %v", method, err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		r.t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		r.t.Fatal(err)
	}
	return out, ""
}

// ok is call that requires a result.
func (r *realEnv) ok(method string, params map[string]any) map[string]any {
	r.t.Helper()
	out, code := r.call(method, params)
	if code != "" {
		r.t.Fatalf("%s %v: answered %s", method, params, code)
	}
	return out
}

// wantCode is call that requires the error code want.
func (r *realEnv) wantCode(method string, params map[string]any, want ...gen.PlumbCode) {
	r.t.Helper()
	if _, code := r.call(method, params); !slices.Contains(want, code) {
		r.t.Errorf("%s %v: code %q, want one of %v", method, params, code, want)
	}
}

func asList(v any) []map[string]any {
	var out []map[string]any
	l, _ := v.([]any)
	for _, e := range l {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func asStr(m map[string]any, k string) string { s, _ := m[k].(string); return s }

// realParams is the params source built from the real fixture, standing in for the demo world: the repository, a
// linked markdown document, its first section and link, and a file to peek at.
type realParams struct {
	repo, doc, path string
	docs            []map[string]any
	linked          bool // the document has connections
	keys            int
}

func (r *realEnv) fixtureParams() *realParams {
	r.t.Helper()
	repos := r.ok(gen.MethodReposList, map[string]any{})
	list := asList(repos["repos"])
	if len(list) == 0 {
		r.t.Fatal("repos.list is empty")
	}
	p := &realParams{repo: asStr(list[0], "repo_id")}
	if p.repo != r.repo {
		r.t.Fatalf("repos.list names %s, the daemon registered %s", p.repo, r.repo)
	}
	cursor := ""
	for {
		params := map[string]any{"scope": r.scope, "limit": 100}
		if cursor != "" {
			params["cursor"] = cursor
		}
		res := r.ok(gen.MethodDocumentsList, params)
		p.docs = append(p.docs, asList(res["items"])...)
		if cursor = asStr(res, "next_cursor"); cursor == "" {
			break
		}
	}
	if len(p.docs) == 0 {
		r.t.Fatal("documents.list is empty")
	}
	// A linked markdown document: the first with connections, else the first document.
	p.doc, p.path = asStr(p.docs[0], "doc_uid"), asStr(p.docs[0], "path")
	for _, d := range p.docs {
		if asStr(d, "kind") != "markdown" {
			continue
		}
		c := r.ok(gen.MethodDocumentsConnections, map[string]any{"scope": r.scope, "doc_uid": asStr(d, "doc_uid"), "direction": "both"})
		if len(asList(c["edges"])) > 0 {
			p.doc, p.path, p.linked = asStr(d, "doc_uid"), asStr(d, "path"), true
			break
		}
	}
	return p
}

func (p *realParams) meta() map[string]any {
	p.keys++
	return map[string]any{"idempotency_key": fmt.Sprintf("real-%d", p.keys)}
}

// realSession is a client on the real session over an in-memory connection.
type realSession struct {
	t       *testing.T
	c       *realConn
	pending []realFrame
	nextID  int
	Welcome map[string]any
}

type realFrame struct {
	ID     string         `json:"id"`
	Method string         `json:"method"`
	Result map[string]any `json:"result"`
	Params struct {
		Sub    string         `json:"sub"`
		Kind   string         `json:"kind"`
		Seq    int64          `json:"seq"`
		Cursor string         `json:"cursor"`
		Reason string         `json:"reason"`
		Data   map[string]any `json:"data"`
	} `json:"params"`
	Error map[string]any `json:"error"`
}

const realHello = `{"jsonrpc":"2.0","id":"h","method":"session.hello","params":{"client":{"name":"t","version":"1","platform":"t","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":[]},"capabilities":[]}}`

// serve opens a session over the catalogue and says hello.
func (r *realEnv) serve() *realSession {
	r.t.Helper()
	base := &session.Config{
		Server:     gen.ServerInfo{Version: "t", Build: "t", Protocol: gen.ProtocolVersion},
		AuthKind:   gen.AuthKindPeer,
		Principal:  *realPrincipal,
		Account:    gen.Account{SubjectID: "user:local", Display: "t", Org: gen.AccountOrg{ID: "local", Name: "Personal", Plan: "unlimited"}, BillingState: gen.BillingStateNone},
		Authorizer: dispatch.LocalOwner{SubjectID: "user:local", OrgID: "local"},
	}
	cfg := service.SessionConfig(base, r.cat)
	c := &realConn{in: make(chan session.Frame), out: make(chan []byte, 1024), closed: make(chan struct{})}
	ctx, cancel := context.WithCancel(r.t.Context())
	done := make(chan struct{})
	go func() { defer close(done); session.Run(ctx, &cfg, c) }()
	r.t.Cleanup(func() { cancel(); _ = c.Close(0, ""); <-done })
	s := &realSession{t: r.t, c: c}
	s.send(realHello)
	f := s.recv()
	if f.Result == nil {
		r.t.Fatalf("hello: %+v", f)
	}
	s.Welcome = f.Result
	return s
}

type realConn struct {
	in     chan session.Frame
	out    chan []byte
	closed chan struct{}
	once   sync.Once
}

func (c *realConn) Read(ctx context.Context) (session.Frame, error) {
	select {
	case f := <-c.in:
		return f, nil
	case <-c.closed:
		return session.Frame{}, errors.New("closed")
	case <-ctx.Done():
		return session.Frame{}, ctx.Err()
	}
}

func (c *realConn) Write(ctx context.Context, data []byte) error {
	select {
	case c.out <- data:
		return nil
	case <-c.closed:
		return errors.New("closed")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (*realConn) Ping(context.Context) error { return nil }
func (c *realConn) Close(gen.CloseCode, string) error {
	c.once.Do(func() { close(c.closed) })
	return nil
}
func (c *realConn) Abort() error { return c.Close(0, "") }

func (s *realSession) send(msg string) {
	s.t.Helper()
	select {
	case s.c.in <- session.Frame{Data: []byte(msg)}:
	case <-s.c.closed:
		s.t.Fatalf("send %s: connection closed", msg)
	case <-time.After(realDeadline):
		s.t.Fatalf("send %s: not read within %s", msg, realDeadline)
	}
}

func (s *realSession) recv() realFrame {
	s.t.Helper()
	select {
	case data := <-s.c.out:
		var f realFrame
		if err := json.Unmarshal(data, &f); err != nil {
			s.t.Fatalf("decode %s: %v", data, err)
		}
		return f
	case <-time.After(realDeadline):
		s.t.Fatalf("no frame from the server within %s", realDeadline)
		return realFrame{}
	}
}

// request sends method with params and returns the frame that answers it (events in between are kept).
func (s *realSession) request(method string, params any) realFrame {
	s.t.Helper()
	s.nextID++
	id := fmt.Sprintf("q%d", s.nextID)
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		s.t.Fatal(err)
	}
	s.send(string(b))
	for {
		f := s.recv()
		if f.ID == id {
			return f
		}
		s.pending = append(s.pending, f)
	}
}

// subscribe subscribes to topic; cursor "" asks for a fresh snapshot.
func (s *realSession) subscribe(topic string, params any, cursor string) realFrame {
	s.t.Helper()
	p := map[string]any{"topic": topic, "params": params}
	if cursor != "" {
		p["cursor"] = cursor
	}
	f := s.request(gen.MethodSubscribe, p)
	if f.Result == nil {
		s.t.Fatalf("subscribe %s: %+v", topic, f.Error)
	}
	return f
}

// waitFor returns the first frame of sub (a sub.event of one of kinds, or a sub.reset when kinds is empty) and fails
// after the deadline. Other frames of the session are kept for later.
func (s *realSession) waitFor(sub, method string, kinds ...string) realFrame {
	s.t.Helper()
	match := func(f *realFrame) bool {
		return f.Method == method && f.Params.Sub == sub && (len(kinds) == 0 || slices.Contains(kinds, f.Params.Kind))
	}
	for i := range s.pending {
		if match(&s.pending[i]) {
			f := s.pending[i]
			s.pending = slices.Delete(s.pending, i, i+1)
			return f
		}
	}
	for {
		f := s.recv()
		if match(&f) {
			return f
		}
		s.pending = append(s.pending, f)
	}
}
