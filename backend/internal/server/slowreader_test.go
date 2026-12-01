package server

import (
	"context"
	"encoding/json/v2"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// TestSlowReaderKeepsTheSessionWhilePlumbdWritesALargeAnswer (pf-06b): the client asks for a 2 MB answer, pings
// plumbd as it starts to arrive and then reads nothing for 6 s; it pings again and reads the answer slowly (64 KB
// every 200 ms, about 6.4 s). coder/websocket gives the pong to a ping 5 s to get onto the wire. Before, the first
// pong could not, the read side failed and plumbd dropped a client that was still there ("plumbd closed the
// connection"). Now that pong is skipped and the connection kept; the answer goes out in fragments, so the second
// pong slips in between two of them; the answer arrives complete and the session stays up.
func TestSlowReaderKeepsTheSessionWhilePlumbdWritesALargeAnswer(t *testing.T) {
	const answerBytes = 2 << 20
	blob := strings.Repeat("x", answerBytes)
	principal, account := LocalOwner("tester")
	srv := New(&Config{
		Session: session.Config{
			Server:     gen.ServerInfo{Version: "t", Build: "t", Protocol: gen.ProtocolVersion},
			AuthKind:   gen.AuthKindPeer,
			Principal:  principal,
			Account:    account,
			Authorizer: LocalAuthorizer(),
			Ops: map[string]gen.Handler[*gen.Principal]{
				gen.MethodReposList: func(context.Context, *gen.Principal, func(any) error) (any, error) {
					return map[string]string{"blob": blob}, nil
				},
			},
		},
		PeerCheck: func(net.Conn) error { return nil },
	})
	dir, err := os.MkdirTemp("/tmp", "pf06b") // a Unix socket path must stay under 104 bytes
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})

	// 60 s only catches a hang; the test takes about 13 s.
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}}}
	c, resp, err := websocket.Dial(ctx, "ws://plumbd"+gen.Path, &websocket.DialOptions{
		HTTPClient: hc, Subprotocols: []string{gen.Subprotocol},
	})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(-1)

	if err := c.Write(ctx, websocket.MessageText, []byte(hello("slow-reader"))); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Read(ctx); err != nil {
		t.Fatalf("no welcome: %v", err)
	}
	req := `{"jsonrpc":"2.0","id":"big","method":"repos.list","params":{}}`
	if err := c.Write(ctx, websocket.MessageText, []byte(req)); err != nil {
		t.Fatal(err)
	}
	_, r, err := c.Reader(ctx) // the answer has started: plumbd is writing it
	if err != nil {
		t.Fatal(err)
	}
	firstCtx, firstCancel := context.WithTimeout(ctx, 8*time.Second)
	defer firstCancel()
	go func() { _ = c.Ping(firstCtx) }() // its pong cannot be sent while the client reads nothing; not asserted
	time.Sleep(6 * time.Second)
	pinged := make(chan error, 1)
	go func() { pinged <- c.Ping(ctx) }()

	var got []byte
	buf := make([]byte, 64<<10)
	start := time.Now()
	for {
		n, err := io.ReadFull(r, buf)
		got = append(got, buf[:n]...)
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			t.Fatalf("the answer broke off after %d bytes and %s: %v", len(got), time.Since(start).Round(time.Millisecond), err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	var m struct {
		ID     string            `json:"id"`
		Result map[string]string `json:"result"`
	}
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("answer of %d bytes does not decode: %v", len(got), err)
	}
	if m.ID != "big" || m.Result["blob"] != blob {
		t.Fatalf("answer id %q with %d blob bytes; want id big with %d", m.ID, len(m.Result["blob"]), answerBytes)
	}
	t.Logf("2 MB answer read in %s", time.Since(start).Round(time.Millisecond))

	// The session is still up: a new request gets its answer, and the ping was answered.
	if err := c.Write(ctx, websocket.MessageText, []byte(`{"jsonrpc":"2.0","id":"again","method":"repos.list","params":{}}`)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Read(ctx); err != nil {
		t.Fatalf("session dropped after the slow read: %v", err)
	}
	if err := <-pinged; err != nil {
		t.Fatalf("the client's ping got no pong: %v", err)
	}
}
