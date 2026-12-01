package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/protocol/gen"
)

func TestRunPrintsVersion(t *testing.T) {
	for _, args := range [][]string{{"-version"}, {"--version"}} {
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), args, &stdout, &stderr); code != 0 {
			t.Fatalf("run(%q) = %d, stderr %q", args, code, stderr.String())
		}
		if got := stdout.String(); !strings.HasPrefix(got, "plumbd ") || !strings.HasSuffix(got, "\n") {
			t.Errorf("run(%q) printed %q", args, got)
		}
	}
}

func TestRunLinkTimeVersion(t *testing.T) {
	saved := version
	t.Cleanup(func() { version = saved })
	version = "0.1.0-test"
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"-version"}, &stdout, &stderr); code != 0 || stdout.String() != "plumbd 0.1.0-test\n" {
		t.Errorf("run = %d, %q", code, stdout.String())
	}
}

func TestRunRejectsArguments(t *testing.T) {
	for _, args := range [][]string{{"serve"}, {"-nope"}, {"-mode", "hosted"}} {
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), args, &stdout, &stderr); code != 2 || stderr.Len() == 0 || stdout.Len() != 0 {
			t.Errorf("run(%q) = %d, stdout %q, stderr %q", args, code, stdout.String(), stderr.String())
		}
	}
}

func TestSocketPathLayers(t *testing.T) {
	if got := socketPath("d", ""); got != filepath.Join("d", "run", "plumb.sock") {
		t.Errorf("data dir: %q", got)
	}
	if got := socketPath("/d", "/s.sock"); got != "/s.sock" {
		t.Errorf("socket flag wins: %q", got)
	}
}

func TestDataDirLayers(t *testing.T) {
	t.Setenv("PLUMB_DATA_DIR", "/env/data")
	if got, _ := resolveDataDir(modeStandalone, ""); got != "/env/data" {
		t.Errorf("standalone with $PLUMB_DATA_DIR: %q", got)
	}
	if got, _ := resolveDataDir(modeStandalone, "/flag"); got != "/flag" {
		t.Errorf("standalone with -data: %q", got)
	}
	if got, _ := resolveDataDir(modeDemo, ""); got != filepath.Join(os.TempDir(), "plumb-demo") {
		t.Errorf("demo ignores $PLUMB_DATA_DIR and defaults to the temp dir: %q", got)
	}
	if got, _ := resolveDataDir(modeDemo, "/flag"); got != "/flag" {
		t.Errorf("demo with -data: %q", got)
	}
	t.Setenv("PLUMB_DATA_DIR", "")
	if got, _ := resolveDataDir(modeStandalone, ""); !strings.HasSuffix(got, "Plumb") {
		t.Errorf("standalone default: %q", got)
	}
}

// syncBuffer is a bytes.Buffer safe for the daemon's logger and the test to share.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// TestServeLocalDoor runs the daemon on a real Unix socket: the modes of the socket and its directory, a handshake
// and a ping, then shutdown closes the session with 4503.
func TestServeLocalDoor(t *testing.T) {
	// A relative socket path keeps it under the 104-byte sun_path limit of macOS whatever the temp dir is.
	t.Chdir(t.TempDir())
	path := filepath.Join("data", "run", "plumb.sock")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stdout, stderr syncBuffer
	exited := make(chan int, 1)
	go func() { exited <- run(ctx, []string{"-data", "data"}, &stdout, &stderr) }()

	c := dialWhenUp(t, path, exited)
	defer func() { _ = c.CloseNow() }()
	if runtime.GOOS != "windows" {
		assertMode(t, filepath.Dir(path), fs.ModeDir|0o700)
		assertMode(t, path, fs.ModeSocket|0o600)
	}
	if c.Subprotocol() != gen.Subprotocol {
		t.Fatalf("subprotocol %q", c.Subprotocol())
	}
	call(t, c, `{"jsonrpc":"2.0","id":"1","method":"session.hello","params":{"client":{"name":"test","version":"1","platform":"macos","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":[]},"capabilities":[]}}`)
	reply := call(t, c, `{"jsonrpc":"2.0","id":"2","method":"system.ping","params":{"nonce":"n"}}`)
	if reply["result"] == nil {
		t.Fatalf("ping reply %v", reply)
	}

	cancel()
	_, _, err := c.Read(t.Context())
	if got := websocket.CloseStatus(err); got != websocket.StatusCode(gen.CloseDaemonRestarting) {
		t.Fatalf("after shutdown: %v (close %d), want 4503", err, got)
	}
	if code := <-exited; code != 0 {
		t.Fatalf("run = %d, stderr %s", code, stderr.String())
	}
	if _, err := os.Lstat(path); err == nil {
		t.Errorf("the socket is still there after shutdown")
	}
}

func dialWhenUp(t *testing.T, path string, exited <-chan int) *websocket.Conn {
	t.Helper()
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", path)
	}}}
	for range 200 {
		select {
		case code := <-exited:
			t.Fatalf("plumbd exited with %d", code)
		default:
		}
		c, resp, err := websocket.Dial(t.Context(), "ws://plumbd"+gen.Path, &websocket.DialOptions{
			HTTPClient: hc, Subprotocols: []string{gen.Subprotocol},
		})
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err == nil {
			c.SetReadLimit(gen.MaxTextFrameBytes + 1024) // the protocol's own frame maximum, not the library's 32 KB default
			return c
		}
		// Polling for the daemon to start listening: a real process start, not a behaviour under test.
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("plumbd did not start listening")
	return nil
}

func call(t *testing.T, c *websocket.Conn, req string) map[string]any {
	t.Helper()
	if err := c.Write(t.Context(), websocket.MessageText, []byte(req)); err != nil {
		t.Fatal(err)
	}
	_, data, err := c.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var reply map[string]any
	if err := json.Unmarshal(data, &reply); err != nil {
		t.Fatal(err)
	}
	if reply["error"] != nil {
		t.Fatalf("%s: error %v", req, reply["error"])
	}
	return reply
}

func assertMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode() & (fs.ModeType | fs.ModePerm); got != want {
		t.Errorf("%s: mode %v, want %v", path, got, want)
	}
}
