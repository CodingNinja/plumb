package docs_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/docs"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/links"
	"plumb.app/backend/internal/store"
)

const fixture = "entropy-small/telltale"

type harness struct {
	t   *testing.T
	env *daemontest.Env
	cat *kit.Catalogue
}

// newHarness indexes a sandbox copy of telltale and binds the ops and topics of this package, the links provider
// (the tab counts read it) and extra contributions.
func newHarness(t *testing.T, extra ...kit.Contribution) *harness {
	t.Helper()
	return harnessOn(t, daemontest.Open(t, fixture), extra...)
}

func harnessOn(t *testing.T, env *daemontest.Env, extra ...kit.Contribution) *harness {
	t.Helper()
	var contribs []kit.Contribution
	for _, f := range docs.Contributions() {
		contribs = append(contribs, f())
	}
	for _, f := range links.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, append(contribs, extra...)...)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, env: env, cat: cat}
}

func (h *harness) scope(kind string) map[string]any {
	return map[string]any{"repo_id": h.env.Repo.ID().String(), "kind": kind}
}

// call runs one op with params (a scope of kind "default" is added unless set) and decodes the result into out.
func (h *harness) call(method string, params map[string]any, out any) error {
	h.t.Helper()
	if _, ok := params["scope"]; !ok {
		params["scope"] = h.scope("default")
	}
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[method](h.t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		h.t.Fatalf("%s result: %v", method, err)
	}
	return nil
}

func (h *harness) get(params map[string]any) *gen.DocumentDetail {
	h.t.Helper()
	var d gen.DocumentDetail
	if err := h.call(gen.MethodDocumentsGet, params, &d); err != nil {
		h.t.Fatalf("documents.get %v: %v", params, err)
	}
	if err := d.Validate(); err != nil {
		h.t.Fatalf("documents.get %v does not validate: %v", params, err)
	}
	return &d
}

// snapshotDocs lists the default snapshot's documents straight from the store.
func (h *harness) snapshotDocs() []store.SnapshotDocumentRecord {
	h.t.Helper()
	rd := h.env.Repo.Readers()
	var key store.SnapshotKey
	for page := (store.Page{}).Normalize(); ; {
		snaps, next, err := rd.Index.Snapshots(h.t.Context(), page)
		if err != nil {
			h.t.Fatal(err)
		}
		for i := range snaps {
			if snaps[i].Default {
				key = snaps[i].Key
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	var out []store.SnapshotDocumentRecord
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := rd.Documents.SnapshotDocuments(h.t.Context(), key, page)
		if err != nil {
			h.t.Fatal(err)
		}
		out = append(out, rows...)
		if next == "" {
			return out
		}
		page.Cursor = next
	}
}

// conn is an in-memory session connection.
type conn struct {
	in     chan session.Frame
	out    chan []byte
	closed chan struct{}
	once   sync.Once
}

func newConn() *conn {
	return &conn{in: make(chan session.Frame), out: make(chan []byte, 256), closed: make(chan struct{})}
}

var errClosed = errors.New("closed")

func (c *conn) Read(ctx context.Context) (session.Frame, error) {
	select {
	case f := <-c.in:
		return f, nil
	case <-c.closed:
		return session.Frame{}, errClosed
	case <-ctx.Done():
		return session.Frame{}, ctx.Err()
	}
}

func (c *conn) Write(ctx context.Context, data []byte) error {
	select {
	case c.out <- data:
		return nil
	case <-c.closed:
		return errClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (*conn) Ping(context.Context) error { return nil }

func (c *conn) Close(gen.CloseCode, string) error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *conn) Abort() error { return c.Close(0, "") }

// frame is one server frame, decoded loosely.
type frame struct {
	ID     string         `json:"id"`
	Method string         `json:"method"`
	Result map[string]any `json:"result"`
	Params struct {
		Sub  string         `json:"sub"`
		Kind string         `json:"kind"`
		Data map[string]any `json:"data"`
	} `json:"params"`
	Error map[string]any `json:"error"`
}

const helloMsg = `{"jsonrpc":"2.0","id":"h","method":"session.hello","params":{"client":{"name":"t","version":"1","platform":"t","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":[]},"capabilities":[]}}`

// deadline bounds every wait for a frame; waits return as soon as it arrives (lessons rule 9).
var deadline = daemontest.WaitDeadline

// client is a session over the harness's topics.
type client struct {
	t       *testing.T
	c       *conn
	pending []frame // events received while waiting for another subscription's
}

func (h *harness) serve() *client {
	h.t.Helper()
	cfg := &session.Config{
		Server:     gen.ServerInfo{Version: "t", Build: "t", Protocol: gen.ProtocolVersion},
		AuthKind:   gen.AuthKindPeer,
		Principal:  gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser, Display: "t", OrgID: "local"},
		Account:    gen.Account{SubjectID: "user:local", Display: "t", Org: gen.AccountOrg{ID: "local", Name: "Personal", Plan: "unlimited"}, BillingState: gen.BillingStateNone},
		Authorizer: dispatch.LocalOwner{SubjectID: "user:local", OrgID: "local"},
		Topics:     h.cat.Topics(),
	}
	c := newConn()
	ctx, cancel := context.WithCancel(h.t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		session.Run(ctx, cfg, c)
	}()
	h.t.Cleanup(func() {
		cancel()
		_ = c.Close(0, "")
		<-done
	})
	cl := &client{t: h.t, c: c}
	cl.send(helloMsg)
	if f := cl.recv(); f.Result == nil {
		h.t.Fatalf("hello: %+v", f)
	}
	return cl
}

func (cl *client) send(msg string) {
	cl.t.Helper()
	select {
	case cl.c.in <- session.Frame{Data: []byte(msg)}:
	case <-cl.c.closed:
		cl.t.Fatalf("send %s: connection closed", msg)
	case <-time.After(deadline):
		cl.t.Fatalf("send %s: not read within %s", msg, deadline)
	}
}

func (cl *client) recv() frame {
	cl.t.Helper()
	select {
	case data := <-cl.c.out:
		var f frame
		if err := json.Unmarshal(data, &f); err != nil {
			cl.t.Fatalf("decode %s: %v", data, err)
		}
		return f
	case <-time.After(deadline):
		cl.t.Fatalf("no frame from the server within %s", deadline)
		return frame{}
	}
}

// subscribe subscribes to topic with params (a JSON object) and returns the subscribe result.
func (cl *client) subscribe(id, topic, params string) frame {
	cl.t.Helper()
	cl.send(`{"jsonrpc":"2.0","id":"` + id + `","method":"subscribe","params":{"topic":"` + topic + `","params":` + params + `}}`)
	f := cl.recv()
	if f.ID != id || f.Result == nil {
		cl.t.Fatalf("subscribe %s: %+v", topic, f)
	}
	return f
}

// waitEvent returns the first sub.event of sub with one of kinds; events of other subscriptions or kinds are kept
// (other subscriptions) or skipped (other kinds of this one). It fails when none arrives within the deadline.
func (cl *client) waitEvent(sub string, kinds ...gen.EventKind) frame {
	cl.t.Helper()
	match := func(f *frame) bool {
		return f.Method == gen.MethodSubEvent && f.Params.Sub == sub && slices.Contains(kinds, gen.EventKind(f.Params.Kind))
	}
	for i := range cl.pending {
		if match(&cl.pending[i]) {
			f := cl.pending[i]
			cl.pending = slices.Delete(cl.pending, i, i+1)
			return f
		}
	}
	for {
		f := cl.recv()
		switch {
		case match(&f):
			return f
		case f.Method == gen.MethodSubEvent && f.Params.Sub != sub:
			cl.pending = append(cl.pending, f)
		case f.Method != gen.MethodSubEvent:
			cl.t.Fatalf("unexpected frame %+v while waiting for %v", f, kinds)
		}
	}
}
