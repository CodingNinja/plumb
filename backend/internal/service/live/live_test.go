package live_test

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/live"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

// deadline bounds every wait for a frame; waits return as soon as it arrives (lessons rule 9).
const deadline = 30 * time.Second

const (
	repoA = "repo-a"
	repoB = "repo-b"
)

// feedDB is an index database with its change feed.
type feedDB struct {
	db   *infra.DB
	feed *infra.ChangeFeed
}

func openFeed(t *testing.T) *feedDB {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex,
		infra.OpenOptions{Clock: clk, Migrations: index.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	feed, err := infra.NewChangeFeed(t.Context(), db, ids.NewV7(clk, rand.Reader))
	storetest.NoErr(t, err, "NewChangeFeed")
	return &feedDB{db: db, feed: feed}
}

// emit appends one document change per id to the feed, in one unit.
func (f *feedDB) emit(t *testing.T, repoID, view string, docs ...string) {
	t.Helper()
	err := f.db.Update(t.Context(), func(tx *infra.Tx) error {
		for _, d := range docs {
			c := store.Change{RepoID: repoID, ViewID: view, EntityKind: "document", EntityID: d, Op: store.OpUpsert, ContentHash: "h-" + d}
			if err := tx.Emit(c); err != nil {
				return err
			}
		}
		return nil
	})
	storetest.NoErr(t, err, "emit")
}

// topic serves index.progress from f: the snapshot lists nothing, each document change becomes an index.idle event
// whose repo_id is the document id (enough to see which change arrived), filtered to the params' repository and the
// primary view.
func topic(f *feedDB) *live.FeedTopic {
	return &live.FeedTopic{
		Feed: func(context.Context, *session.TopicRequest) (store.ChangeFeed, error) { return f.feed, nil },
		Key: func(p gen.TopicParams) (live.Filter, error) {
			tp, ok := p.(*gen.IndexProgressTopicParams)
			if !ok {
				return live.Filter{}, fmt.Errorf("params %T", p)
			}
			return live.Filter{RepoID: tp.RepoID, ViewID: "primary"}, nil
		},
		Snapshot: func(context.Context, *session.TopicRequest) (gen.TopicSnapshot, error) {
			return &gen.IndexProgressSnapshot{Running: []gen.IndexProgress{}}, nil
		},
		Map: func(_ context.Context, c *store.Change) (live.Event, bool, error) {
			if c.EntityKind != "document" {
				return live.Event{}, false, nil
			}
			return live.Event{Kind: gen.EventKindIndexIdleV1, Data: &gen.IndexIdle{RepoID: c.EntityID}}, true, nil
		},
		Page: 2, // small pages, so the tests cross page boundaries
	}
}

// conn is an in-memory session connection. While stalled, Write blocks: a client that does not read.
type conn struct {
	in     chan session.Frame
	out    chan []byte
	closed chan struct{}
	once   sync.Once

	mu    sync.Mutex
	stall chan struct{}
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

func (*conn) Ping(context.Context) error { return nil }

func (c *conn) Close(gen.CloseCode, string) error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *conn) Abort() error { return c.Close(0, "") }

func (c *conn) send(t *testing.T, msg string) {
	t.Helper()
	select {
	case c.in <- session.Frame{Data: []byte(msg)}:
	case <-c.closed:
		t.Fatalf("send %s: connection closed", msg)
	case <-time.After(deadline):
		t.Fatalf("send %s: not read within %s", msg, deadline)
	}
}

// frame is one server frame, decoded loosely.
type frame struct {
	ID     string         `json:"id"`
	Method string         `json:"method"`
	Result map[string]any `json:"result"`
	Params struct {
		Sub    string         `json:"sub"`
		Seq    int64          `json:"seq"`
		Cursor string         `json:"cursor"`
		Kind   string         `json:"kind"`
		Reason string         `json:"reason"`
		Data   map[string]any `json:"data"`
	} `json:"params"`
	Error map[string]any `json:"error"`
}

func (c *conn) recv(t *testing.T) frame {
	t.Helper()
	select {
	case data := <-c.out:
		var f frame
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatalf("decode %s: %v", data, err)
		}
		return f
	case <-time.After(deadline):
		t.Fatalf("no frame from the server within %s", deadline)
		return frame{}
	}
}

const helloMsg = `{"jsonrpc":"2.0","id":"h","method":"session.hello","params":{"client":{"name":"t","version":"1","platform":"t","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":[]},"capabilities":[]}}`

// serve runs a session with the topic on index.progress and completes the handshake.
func serve(t *testing.T, src session.TopicSource, queueEvents int) *conn {
	t.Helper()
	cfg := &session.Config{
		Server:          gen.ServerInfo{Version: "t", Build: "t", Protocol: gen.ProtocolVersion},
		AuthKind:        gen.AuthKindPeer,
		Principal:       gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser, Display: "t", OrgID: "local"},
		Account:         gen.Account{SubjectID: "user:local", Display: "t", Org: gen.AccountOrg{ID: "local", Name: "Personal", Plan: "unlimited"}, BillingState: gen.BillingStateNone},
		Authorizer:      dispatch.LocalOwner{SubjectID: "user:local", OrgID: "local"},
		Topics:          map[gen.Topic]session.TopicSource{gen.TopicIndexProgress: src},
		SendQueueEvents: queueEvents,
	}
	c := newConn()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		session.Run(ctx, cfg, c)
	}()
	t.Cleanup(func() {
		cancel()
		storetest.NoErr(t, c.Close(0, ""), "close conn")
		<-done
	})
	c.send(t, helloMsg)
	if f := c.recv(t); f.Result == nil {
		t.Fatalf("hello: %+v", f)
	}
	return c
}

// subscribe subscribes to repoA and returns the subscribe result's sub and cursor.
func subscribe(t *testing.T, c *conn, id, cursor string) (sub, at string) {
	t.Helper()
	cur := ""
	if cursor != "" {
		cur = fmt.Sprintf(`,"cursor":%q`, cursor)
	}
	c.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"method":"subscribe","params":{"topic":"index.progress","params":{"repo_id":%q}%s}}`, id, repoA, cur))
	f := c.recv(t)
	if f.ID != id || f.Result == nil {
		t.Fatalf("subscribe: %+v", f)
	}
	if _, ok := f.Result["snapshot"].(map[string]any); !ok {
		t.Fatalf("subscribe result has no snapshot: %+v", f.Result)
	}
	sub, _ = f.Result["sub"].(string)
	at, _ = f.Result["cursor"].(string)
	return sub, at
}

// events receives n sub.events of sub and returns them, failing on anything else.
func events(t *testing.T, c *conn, sub string, n int) []frame {
	t.Helper()
	out := make([]frame, 0, n)
	for len(out) < n {
		f := c.recv(t)
		if f.Method != gen.MethodSubEvent || f.Params.Sub != sub {
			t.Fatalf("frame %d of %d: %+v, want a sub.event of %s", len(out)+1, n, f, sub)
		}
		out = append(out, f)
	}
	return out
}

// docs returns the document id each event carries.
func docs(evs []frame) []string {
	out := make([]string, len(evs))
	for i := range evs {
		out[i], _ = evs[i].Params.Data["repo_id"].(string)
	}
	return out
}

func checkDocs(t *testing.T, evs []frame, want ...string) {
	t.Helper()
	got := docs(evs)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("events carry %v, want %v", got, want)
	}
}

func TestSnapshotThenFilteredDeltasInFeedOrder(t *testing.T) {
	f := openFeed(t)
	f.emit(t, repoA, "primary", "before") // in the snapshot, never a delta
	c := serve(t, topic(f).Source(), 0)
	sub, cursor := subscribe(t, c, "1", "")
	head, err := f.feed.Head(t.Context())
	storetest.NoErr(t, err, "Head")
	if cursor != string(head) {
		t.Fatalf("snapshot cursor %q, want the feed head %q", cursor, head)
	}
	f.emit(t, repoA, "primary", "a1", "a2")
	f.emit(t, repoB, "primary", "b1")           // another repository
	f.emit(t, repoA, "branch:topic", "branch1") // another view
	f.emit(t, repoA, "primary", "a3", "a4", "a5")
	evs := events(t, c, sub, 5)
	checkDocs(t, evs, "a1", "a2", "a3", "a4", "a5")
	for i := range evs {
		if evs[i].Params.Seq != int64(i+1) || evs[i].Params.Kind != string(gen.EventKindIndexIdleV1) || evs[i].Params.Cursor == "" {
			t.Fatalf("event %d = %+v, want seq %d with a cursor", i, evs[i].Params, i+1)
		}
	}
}

func TestResumeFromCursorReplaysMissedChanges(t *testing.T) {
	f := openFeed(t)
	src := topic(f).Source()
	c := serve(t, src, 0)
	sub, _ := subscribe(t, c, "1", "")
	f.emit(t, repoA, "primary", "a1", "a2")
	evs := events(t, c, sub, 2)
	last := evs[1].Params.Cursor
	c.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":"2","method":"unsubscribe","params":{"sub":%q}}`, sub))
	if r := c.recv(t); r.ID != "2" || r.Result == nil {
		t.Fatalf("unsubscribe: %+v", r)
	}

	// Missed while away; then the client resubscribes with its last cursor.
	f.emit(t, repoA, "primary", "m1", "m2", "m3")
	sub2, at := subscribe(t, c, "3", last)
	if at != last {
		t.Fatalf("resumed subscription cursor %q, want the client's %q", at, last)
	}
	replayed := events(t, c, sub2, 3)
	checkDocs(t, replayed, "m1", "m2", "m3")
	if replayed[0].Params.Seq != 1 {
		t.Fatalf("first replayed event seq %d, want 1 (seq is per subscription)", replayed[0].Params.Seq)
	}
	f.emit(t, repoA, "primary", "live1")
	checkDocs(t, events(t, c, sub2, 1), "live1")
}

func TestCursorOfAnotherEpochResets(t *testing.T) {
	f := openFeed(t)
	other := openFeed(t) // another epoch, as after a rebuild
	other.emit(t, repoA, "primary", "x")
	foreign, err := other.feed.Head(t.Context())
	storetest.NoErr(t, err, "Head")
	c := serve(t, topic(f).Source(), 0)
	for i, cursor := range []string{string(foreign), "not-a-cursor"} {
		sub, _ := subscribe(t, c, strconv.Itoa(i+1), cursor)
		r := c.recv(t)
		if r.Method != gen.MethodSubReset || r.Params.Sub != sub || r.Params.Reason != string(gen.SubResetReasonCursorExpired) {
			t.Fatalf("cursor %q: frame %+v, want sub.reset cursor_expired", cursor, r)
		}
	}
}

func TestCompactionPastTheSubscriberResets(t *testing.T) {
	f := openFeed(t)
	c := serve(t, topic(f).Source(), 0)
	sub, _ := subscribe(t, c, "1", "")
	f.emit(t, repoA, "primary", "a1")
	evs := events(t, c, sub, 1)
	c.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":"2","method":"unsubscribe","params":{"sub":%q}}`, sub))
	if r := c.recv(t); r.ID != "2" {
		t.Fatalf("unsubscribe: %+v", r)
	}
	f.emit(t, repoA, "primary", "a2", "a3")
	storetest.NoErr(t, f.feed.Compact(t.Context(), storetest.Epoch.Add(time.Hour), 1), "Compact")
	sub2, _ := subscribe(t, c, "3", evs[0].Params.Cursor)
	if r := c.recv(t); r.Method != gen.MethodSubReset || r.Params.Sub != sub2 || r.Params.Reason != string(gen.SubResetReasonCursorExpired) {
		t.Fatalf("frame %+v, want sub.reset cursor_expired", r)
	}
}

func TestSlowSubscriberGetsOverflow(t *testing.T) {
	f := openFeed(t)
	ended := make(chan struct{})
	inner := topic(f).Source()
	// Release runs once the producer has returned, which here can only be the overflow reset.
	src := session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		st, err := inner.Subscribe(ctx, req)
		if err == nil {
			st.Release = func() { close(ended) }
		}
		return st, err
	})
	c := serve(t, src, 4)
	sub, _ := subscribe(t, c, "1", "")
	stall := make(chan struct{})
	c.mu.Lock()
	c.stall = stall
	c.mu.Unlock()
	batch := make([]string, 0, 40)
	for i := range 40 {
		batch = append(batch, fmt.Sprintf("d%02d", i))
	}
	f.emit(t, repoA, "primary", batch...)
	select {
	case <-ended:
	case <-time.After(deadline):
		t.Fatalf("the producer of a client that does not read was not stopped within %s", deadline)
	}
	close(stall)
	// The writer may hold one event it took before the queue filled; then comes the reset.
	for n := 0; ; n++ {
		r := c.recv(t)
		if r.Method == gen.MethodSubReset {
			if r.Params.Sub != sub || r.Params.Reason != string(gen.SubResetReasonOverflow) {
				t.Fatalf("reset %+v, want overflow of %s", r.Params, sub)
			}
			return
		}
		if r.Method != gen.MethodSubEvent || n >= 1 {
			t.Fatalf("frame %d before the reset: %+v, want at most the one event in flight", n, r)
		}
	}
}
