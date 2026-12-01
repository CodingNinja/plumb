// Package conformance replays golden plumb.v1 transcripts against the real local door: package server's HTTP and
// WebSocket stack and package session, over an in-memory pipe inside a testing/synctest bubble, so every timeout,
// heartbeat and tick runs on the bubble's fake clock and the transcripts are exact (AM1 §4.3 tests/conformance).
//
// A transcript (testdata/*.jsonl) is JSON Lines; each line is one step:
//
//	{"open": {...}}                  first step, optional: subprotocols, peer ("ok", "forbidden", "unknown"), limits
//	{"send": <frame>}                the client sends one text frame (the JSON value, compacted)
//	{"send_raw": "text"}             the client sends a text frame verbatim
//	{"send_binary": n}               the client sends a binary frame of n zero bytes
//	{"send_big": n}                  the client sends a text frame of n bytes
//	{"recv": <frame>, "at_ms": t}    the next server frame equals <frame> as JSON; at_ms, if given, is the fake time
//	{"close": code, "at_ms": t}      the server closes with code (0: drops the connection without a close frame)
//	{"silence_ms": t}                t milliseconds pass and the server sends nothing
//	{"sleep_ms": t}                  t milliseconds pass; frames that arrive meanwhile are checked by later recv
//	{"pause_reading": true}          the client stops reading (and so stops answering pings)
//	{"resume_reading": true}         the client reads again
//	{"shutdown": true}               the daemon shuts down
//
// A "note" member on any line is a comment.
package conformance

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
	"github.com/google/go-cmp/cmp"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/server"
)

type openStep struct {
	Subprotocols     []string `json:"subprotocols"`
	Peer             string   `json:"peer"`
	SendQueueEvents  int      `json:"send_queue_events"`
	MaxSubscriptions int      `json:"max_subscriptions"`
}

type step struct {
	Note          string         `json:"note"`
	Open          *openStep      `json:"open"`
	Send          jsontext.Value `json:"send"`
	SendRaw       *string        `json:"send_raw"`
	SendBinary    int            `json:"send_binary"`
	SendBig       int            `json:"send_big"`
	Recv          jsontext.Value `json:"recv"`
	Close         *int           `json:"close"`
	AtMS          *int64         `json:"at_ms"`
	SilenceMS     int64          `json:"silence_ms"`
	SleepMS       int64          `json:"sleep_ms"`
	PauseReading  bool           `json:"pause_reading"`
	ResumeReading bool           `json:"resume_reading"`
	Shutdown      bool           `json:"shutdown"`
}

func TestTranscripts(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no transcripts in testdata")
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".jsonl"), func(t *testing.T) {
			steps := load(t, file)
			synctest.Test(t, func(t *testing.T) { replay(t, steps) })
		})
	}
}

func load(t *testing.T, file string) []step {
	t.Helper()
	data, err := os.ReadFile(file) //nolint:gosec // G304: a transcript under testdata, from filepath.Glob
	if err != nil {
		t.Fatal(err)
	}
	var steps []step
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var s step
		if err := json.Unmarshal(line, &s, json.RejectUnknownMembers(true)); err != nil {
			t.Fatalf("%s:%d: %v", file, n, err)
		}
		if s.Open != nil && len(steps) > 0 {
			t.Fatalf("%s:%d: open must be the first step", file, n)
		}
		if s.Note != "" && isNoteOnly(&s) {
			continue
		}
		steps = append(steps, s)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return steps
}

func isNoteOnly(s *step) bool {
	c := *s
	c.Note = ""
	raw, err := json.Marshal(&c, json.OmitZeroStructFields(true))
	return err == nil && string(raw) == "{}"
}

// received is one frame the client read, or the end of the connection.
type received struct {
	data []byte
	err  error
}

type client struct {
	c      *websocket.Conn
	frames chan received
	mu     sync.Mutex
	paused bool
	wake   chan struct{} // capacity 1
}

func replay(t *testing.T, steps []step) {
	open := openStep{Subprotocols: []string{gen.Subprotocol}, Peer: "ok"}
	if len(steps) > 0 && steps[0].Open != nil {
		open = *steps[0].Open
		steps = steps[1:]
	}
	start := time.Now()
	srv, l := startServer(t, open)
	cl := dial(t, l, open.Subprotocols)
	t.Cleanup(func() {
		cl.resume()
		_ = cl.c.CloseNow()
		_ = srv.Shutdown(context.Background())
		_ = l.Close()
		synctest.Wait()
	})
	paused := false
	for i := range steps {
		s := &steps[i]
		where := fmt.Sprintf("step %d (%s)", i+1, describe(s))
		switch {
		case s.Send != nil:
			v := s.Send.Clone()
			if err := v.Compact(); err != nil {
				t.Fatalf("%s: %v", where, err)
			}
			cl.write(t, where, websocket.MessageText, v)
		case s.SendRaw != nil:
			cl.write(t, where, websocket.MessageText, []byte(*s.SendRaw))
		case s.SendBinary > 0:
			cl.write(t, where, websocket.MessageBinary, make([]byte, s.SendBinary))
		case s.SendBig > 0:
			cl.write(t, where, websocket.MessageText, bytes.Repeat([]byte("x"), s.SendBig))
		case s.Recv != nil:
			r := cl.next(t, where)
			if r.err != nil {
				t.Fatalf("%s: connection ended: %v (close %d)", where, r.err, websocket.CloseStatus(r.err))
			}
			assertJSON(t, where, s.Recv, r.data)
			assertAt(t, where, s.AtMS, start)
		case s.Close != nil:
			r := cl.next(t, where)
			if r.err == nil {
				t.Fatalf("%s: got frame %s, want the connection to end", where, r.data)
			}
			want := websocket.StatusCode(*s.Close)
			if *s.Close == 0 {
				want = -1 // dropped: no close frame
			}
			if got := websocket.CloseStatus(r.err); got != want {
				t.Fatalf("%s: connection ended with %v (close %d), want close %d", where, r.err, got, want)
			}
			assertAt(t, where, s.AtMS, start)
		case s.SilenceMS > 0:
			time.Sleep(time.Duration(s.SilenceMS) * time.Millisecond)
			synctest.Wait()
			select {
			case r := <-cl.frames:
				t.Fatalf("%s: got %s (err %v), want silence", where, r.data, r.err)
			default:
			}
		case s.SleepMS > 0:
			time.Sleep(time.Duration(s.SleepMS) * time.Millisecond)
			synctest.Wait()
		case s.PauseReading:
			cl.pause()
			paused = true
		case s.ResumeReading:
			cl.resume()
			paused = false
		case s.Shutdown:
			if err := srv.Shutdown(t.Context()); err != nil {
				t.Fatalf("%s: shutdown: %v", where, err)
			}
		default:
			t.Fatalf("%s: empty step", where)
		}
	}
	if !paused {
		synctest.Wait()
		select {
		case r := <-cl.frames:
			if r.err == nil {
				t.Fatalf("after the last step: unexpected frame %s", r.data)
			}
		default:
		}
	}
}

func describe(s *step) string {
	raw, err := json.Marshal(s, json.OmitZeroStructFields(true))
	if err != nil {
		return err.Error()
	}
	if len(raw) > 120 {
		return string(raw[:120]) + "…"
	}
	return string(raw)
}

func assertJSON(t *testing.T, where string, want jsontext.Value, got []byte) {
	t.Helper()
	var w, g any
	if err := json.Unmarshal(want, &w); err != nil {
		t.Fatalf("%s: transcript frame: %v", where, err)
	}
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("%s: server frame %s: %v", where, got, err)
	}
	if diff := cmp.Diff(w, g); diff != "" {
		t.Fatalf("%s: server frame differs (-want +got):\n%s\ngot: %s", where, diff, got)
	}
}

func assertAt(t *testing.T, where string, atMS *int64, start time.Time) {
	t.Helper()
	if atMS == nil {
		return
	}
	if got := time.Since(start).Milliseconds(); got != *atMS {
		t.Fatalf("%s: at %d ms, want %d ms", where, got, *atMS)
	}
}

func startServer(t *testing.T, open openStep) (*server.Server, *pipeListener) {
	principal, account := server.LocalOwner("tester")
	peer := func(net.Conn) error { return nil }
	switch open.Peer {
	case "", "ok":
	case "forbidden":
		peer = func(net.Conn) error { return server.ErrPeerForbidden }
	case "unknown":
		peer = func(net.Conn) error { return server.ErrPeerUnknown }
	default:
		t.Fatalf("open.peer %q", open.Peer)
	}
	srv := server.New(&server.Config{
		PeerCheck: peer,
		Session: session.Config{
			Server:           gen.ServerInfo{Version: "test", Build: "test", Protocol: gen.ProtocolVersion},
			AuthKind:         gen.AuthKindPeer,
			Principal:        principal,
			Account:          account,
			Authorizer:       server.LocalAuthorizer(),
			Clock:            clock.System{}, // the bubble's fake clock
			NewSessionID:     func() string { return "ses_test" },
			SendQueueEvents:  open.SendQueueEvents,
			MaxSubscriptions: open.MaxSubscriptions,
		},
	})
	l := newPipeListener()
	go func() { _ = srv.Serve(l) }()
	return srv, l
}

func dial(t *testing.T, l *pipeListener, subprotocols []string) *client {
	hc := &http.Client{Transport: &http.Transport{DialContext: l.dial}}
	c, resp, err := websocket.Dial(t.Context(), "ws://plumbd"+gen.Path, &websocket.DialOptions{
		HTTPClient:   hc,
		Subprotocols: subprotocols,
	})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	c.SetReadLimit(-1)
	cl := &client{c: c, frames: make(chan received, 1024), wake: make(chan struct{}, 1)}
	go cl.read()
	return cl
}

func (cl *client) read() {
	for {
		cl.mu.Lock()
		for cl.paused {
			cl.mu.Unlock()
			<-cl.wake
			cl.mu.Lock()
		}
		cl.mu.Unlock()
		_, data, err := cl.c.Read(context.Background())
		cl.frames <- received{data: data, err: err}
		if err != nil {
			return
		}
	}
}

// pause stops the reader before its next read (a read already waiting still takes one frame); resume undoes it.
func (cl *client) pause() {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	cl.paused = true
}

func (cl *client) resume() {
	cl.mu.Lock()
	cl.paused = false
	cl.mu.Unlock()
	select {
	case cl.wake <- struct{}{}:
	default:
	}
}

func (cl *client) next(t *testing.T, where string) received {
	t.Helper()
	select {
	case r := <-cl.frames:
		return r
	case <-time.After(10 * time.Minute):
		t.Fatalf("%s: nothing from the server for 10 minutes", where)
		return received{}
	}
}

func (cl *client) write(t *testing.T, where string, typ websocket.MessageType, data []byte) {
	t.Helper()
	if err := cl.c.Write(t.Context(), typ, data); err != nil {
		t.Fatalf("%s: write: %v", where, err)
	}
}

// pipeListener hands the server one end of a net.Pipe per dial, so the whole HTTP and WebSocket stack runs inside
// the synctest bubble.
type pipeListener struct {
	conns  chan net.Conn
	done   chan struct{}
	closed sync.Once
}

func newPipeListener() *pipeListener {
	return &pipeListener{conns: make(chan net.Conn), done: make(chan struct{})}
}

func (l *pipeListener) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	s, c := net.Pipe()
	select {
	case l.conns <- s:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.closed.Do(func() { close(l.done) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr{} }

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "pipe" }
