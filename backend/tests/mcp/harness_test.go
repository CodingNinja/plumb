// Package mcp holds the M8a acceptance tests: the real plumb binary (the stdio MCP bridge) against the real plumbd
// binary running standalone on a sandbox copy of entropy-small/telltale (APP_DESIGN 15.1 MCP tests, 15.3 #3, #10,
// #16), and the live check on a fresh clone of this repository (TestLiveDogfood, PLUMB_LIVE_CLONE=1).
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	pgen "plumb.app/backend/internal/protocol/gen"
)

// update regenerates the golden transcripts. Only a human who has read the diff passes it (never make approve-golden).
var update = flag.Bool("update", false, "rewrite testdata/*.jsonl from this run")

// wait is the correctness deadline of every wait here (lessons rule 9): generous, returning the moment the
// condition holds. The cold index of a checkout is slow on a loaded machine.
var wait = scaledWait(90 * time.Second)

var (
	binOnce sync.Once
	binDir  string
	binErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if binDir != "" {
		_ = os.RemoveAll(binDir)
	}
	os.Exit(code)
}

// bins builds plumbd and plumb once per test run and returns their paths.
func bins(t *testing.T) (plumbd, plumb string) {
	t.Helper()
	binOnce.Do(func() {
		binDir, binErr = os.MkdirTemp("", "m8a-bin") //nolint:usetesting // shared by every test of the run and removed in TestMain.
		if binErr != nil {
			return
		}
		cmd := exec.Command("go", "build", "-o", binDir, "plumb.app/backend/cmd/plumbd", "plumb.app/backend/cmd/plumb") //nolint:gosec // G204: this module's own commands.
		if out, err := cmd.CombinedOutput(); err != nil {
			binErr = fmt.Errorf("go build: %w\n%s", err, out)
		}
	})
	if binErr != nil {
		t.Fatal(binErr)
	}
	return filepath.Join(binDir, "plumbd"), filepath.Join(binDir, "plumb")
}

// daemon is a running plumbd -mode standalone.
type daemon struct {
	t      *testing.T
	cmd    *exec.Cmd
	sock   string
	stderr *lockedBuffer
	done   chan struct{}
	err    error
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// startDaemon runs plumbd on repo with a data directory outside it and returns once the door listens. The socket
// sits in a short private directory (sun_path limit); the data directory is the test's own.
func startDaemon(t *testing.T, repo string) *daemon {
	t.Helper()
	plumbd, _ := bins(t)
	sockDir, err := os.MkdirTemp("", "m8a") //nolint:usetesting // t.TempDir paths exceed the 104-byte sun_path limit on macOS.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	d := &daemon{t: t, sock: filepath.Join(sockDir, "p.sock"), stderr: &lockedBuffer{}, done: make(chan struct{})}
	d.cmd = exec.Command(plumbd, "-mode", "standalone", "-data", filepath.Join(t.TempDir(), "data"), "-socket", d.sock, "-repo", repo) //nolint:gosec // G204: the binary this test just built.
	d.cmd.Stderr = d.stderr
	if err := d.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { d.err = d.cmd.Wait(); close(d.done) }()
	t.Cleanup(d.stop)
	return d
}

// stop sends SIGTERM and waits for the process; safe to call twice.
func (d *daemon) stop() {
	select {
	case <-d.done:
		return
	default:
	}
	_ = d.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-d.done:
	case <-time.After(wait):
		_ = d.cmd.Process.Kill()
		<-d.done
	}
}

// rpc is a plumb.v1 client session on the daemon's socket.
type rpc struct {
	t    *testing.T
	conn *websocket.Conn
	next int
	ops  []string
}

// dial opens a session as client (name decides the principal: plumb-mcp is the agent) and says hello. It retries
// until the daemon listens, returning early.
func (d *daemon) dial(client string) *rpc {
	d.t.Helper()
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var nd net.Dialer
		return nd.DialContext(ctx, "unix", d.sock)
	}}}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		select {
		case <-d.done:
			d.t.Fatalf("plumbd exited early: %v\n%s", d.err, d.stderr.String())
		default:
		}
		c, resp, err := websocket.Dial(d.t.Context(), "ws://plumbd"+pgen.Path, &websocket.DialOptions{HTTPClient: hc, Subprotocols: []string{pgen.Subprotocol}})
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err != nil {
			time.Sleep(20 * time.Millisecond) // polling a real process for its listener to come up
			continue
		}
		c.SetReadLimit(pgen.MaxTextFrameBytes + 1024) // the protocol's own frame maximum, not the library's 32 KB default
		d.t.Cleanup(func() { _ = c.CloseNow() })
		r := &rpc{t: d.t, conn: c}
		res, e := r.call("session.hello", map[string]any{
			"client": map[string]any{"name": client, "version": "1", "platform": "macos", "build": "1"},
			"auth":   map[string]any{"kind": "peer"}, "want": map[string]any{"ops_version": pgen.ProtocolVersion, "features": []string{}},
			"capabilities": []string{},
		})
		if e != nil {
			d.t.Fatalf("session.hello: %v", e)
		}
		for _, v := range res["ops"].([]any) {
			r.ops = append(r.ops, v.(string))
		}
		return r
	}
	d.t.Fatalf("plumbd did not listen:\n%s", d.stderr.String())
	return nil
}

// call sends one request and returns the result (nil on an error) and the error object.
func (r *rpc) call(method string, params any) (result, rpcErr map[string]any) {
	r.t.Helper()
	r.next++
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": strconv.Itoa(r.next), "method": method, "params": params})
	if err != nil {
		r.t.Fatal(err)
	}
	if err := r.conn.Write(r.t.Context(), websocket.MessageText, req); err != nil {
		r.t.Fatal(err)
	}
	for {
		_, data, err := r.conn.Read(r.t.Context())
		if err != nil {
			r.t.Fatalf("%s: %v", method, err)
		}
		var reply map[string]any
		if err := json.Unmarshal(data, &reply); err != nil {
			r.t.Fatal(err)
		}
		if reply["id"] != strconv.Itoa(r.next) {
			continue // an event frame
		}
		result, _ = reply["result"].(map[string]any)
		rpcErr, _ = reply["error"].(map[string]any)
		return result, rpcErr
	}
}

// waitIndexed returns once every registered repository is ready (the cold index is done), returning early.
func (d *daemon) waitIndexed(limit time.Duration) {
	d.t.Helper()
	r := d.dial("m8a-acceptance")
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		res, e := r.call("repos.list", map[string]any{})
		if e != nil {
			d.t.Fatalf("repos.list: %v", e)
		}
		rows, _ := res["repos"].([]any)
		ready := len(rows) > 0
		for _, row := range rows {
			if row.(map[string]any)["state"] != "ready" {
				ready = false
			}
		}
		if ready {
			return
		}
		select {
		case <-d.done:
			d.t.Fatalf("plumbd exited while indexing: %v\n%s", d.err, d.stderr.String())
		default:
		}
		time.Sleep(100 * time.Millisecond) // polling the daemon's own state for an asynchronous index pass
	}
	d.t.Fatalf("the repository did not become ready within %s\n%s", limit, d.stderr.String())
}

// session is one plumb mcp process driven over stdio with raw newline-delimited JSON-RPC.
type session struct {
	t     *testing.T
	cmd   *exec.Cmd
	in    io.WriteCloser
	out   *bufio.Reader
	id    int
	norm  func([]byte) []byte
	lines [][]byte // the transcript: "-> {...}" and "<- {...}" lines, volatile fields normalised
}

// startMCP runs `plumb mcp --socket <sock> --tools <profile>` in dir (the working directory resolves the repository)
// and initialises it.
func startMCP(t *testing.T, sock, dir, profile string, norm func([]byte) []byte) *session {
	t.Helper()
	_, plumb := bins(t)
	s := &session{t: t, norm: norm}
	s.cmd = exec.Command(plumb, "mcp", "--socket", sock, "--tools", profile) //nolint:gosec // G204: the binary this test just built.
	s.cmd.Dir = dir
	stderr := &lockedBuffer{}
	s.cmd.Stderr = stderr
	var err error
	if s.in, err = s.cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	stdout, err := s.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	s.out = bufio.NewReaderSize(stdout, 1<<20)
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.in.Close()
		done := make(chan struct{})
		go func() { _ = s.cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(wait):
			_ = s.cmd.Process.Kill()
			<-done
		}
	})
	s.request("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "m8a-acceptance", "version": "1"}})
	s.notify("notifications/initialized")
	return s
}

func (s *session) send(msg map[string]any) {
	s.t.Helper()
	raw, err := json.Marshal(msg)
	if err != nil {
		s.t.Fatal(err)
	}
	s.lines = append(s.lines, append([]byte("-> "), s.norm(canon(s.t, raw))...))
	if _, err := s.in.Write(append(raw, '\n')); err != nil {
		s.t.Fatal(err)
	}
}

func (s *session) notify(method string) {
	s.t.Helper()
	s.send(map[string]any{"jsonrpc": "2.0", "method": method})
}

// request sends one request and returns the decoded response. The read has no timer of its own: a hung bridge ends
// with the test binary's -timeout.
func (s *session) request(method string, params any) map[string]any {
	s.t.Helper()
	s.id++
	s.send(map[string]any{"jsonrpc": "2.0", "id": s.id, "method": method, "params": params})
	line, err := s.out.ReadBytes('\n')
	if err != nil {
		s.t.Fatalf("%s: %v", method, err)
	}
	s.lines = append(s.lines, append([]byte("<- "), s.norm(canon(s.t, line))...))
	var resp map[string]any
	if err := json.Unmarshal(line, &resp); err != nil {
		s.t.Fatalf("%s: %v", method, err)
	}
	if got := fmt.Sprint(resp["id"]); got != strconv.Itoa(s.id) {
		s.t.Fatalf("%s: response id %v, want %d", method, resp["id"], s.id)
	}
	return resp
}

// tool calls a tool and returns its result object.
func (s *session) tool(name string, args map[string]any) map[string]any {
	s.t.Helper()
	resp := s.request("tools/call", map[string]any{"name": name, "arguments": args})
	if e, ok := resp["error"]; ok {
		s.t.Fatalf("%s: protocol error %v", name, e)
	}
	res, _ := resp["result"].(map[string]any)
	return res
}

// canon re-encodes a JSON line with sorted keys, so a transcript does not depend on map order.
func canon(t *testing.T, raw []byte) []byte {
	t.Helper()
	var v any
	if err := json.Unmarshal(bytes.TrimSpace(raw), &v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, raw)
	}
	out, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var (
	reTime  = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z`)
	reUUID  = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	reHead  = regexp.MustCompile(`"head":"[0-9a-f]+"`)
	reTrace = regexp.MustCompile(`"trace_id":"[^"]*"`)
	// reGeneration: _meta.generation is the publish counter, history rather than content: it grows with every index
	// run (m4-13), so the golden comparison ignores its value. Tests assert separately that it is above zero.
	reGeneration = regexp.MustCompile(`"generation":\d+`)
)

// goldenForm blanks the volatile publish counter, in the transcript and in the golden file alike.
func goldenForm(b []byte) []byte {
	return reGeneration.ReplaceAll(b, []byte(`"generation":"<GEN>"`))
}

// normaliser returns the function that replaces what changes between runs: the sandbox root (both spellings),
// timestamps, repository and snapshot ids, the head commit and trace ids.
func normaliser(roots ...string) func([]byte) []byte {
	var spellings []string
	for _, r := range roots {
		spellings = append(spellings, r)
		if real, err := filepath.EvalSymlinks(r); err == nil && real != r {
			spellings = append(spellings, real)
		}
	}
	slices.SortFunc(spellings, func(a, b string) int { return len(b) - len(a) }) // /private/var/... before /var/...
	return func(b []byte) []byte {
		s := string(b)
		for _, r := range spellings {
			s = strings.ReplaceAll(s, r, "<ROOT>")
		}
		s = reTime.ReplaceAllString(s, "<TIME>")
		s = reUUID.ReplaceAllString(s, "<UUID>")
		s = reHead.ReplaceAllString(s, `"head":"<HEAD>"`)
		s = reTrace.ReplaceAllString(s, `"trace_id":"<TRACE>"`)
		return []byte(s)
	}
}

// transcript returns the session's lines as one file body.
func (s *session) transcript() []byte {
	return append(bytes.Join(s.lines, []byte("\n")), '\n')
}

// golden compares the transcript with testdata/<name>.jsonl, or rewrites it under -update.
func (s *session) golden(name string) {
	s.t.Helper()
	path := filepath.Join("testdata", name+".jsonl")
	got := s.transcript()
	if *update {
		if err := os.WriteFile(path, goldenForm(got), 0o600); err != nil {
			s.t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // G304: a testdata file named by this test.
	if err != nil {
		s.t.Fatalf("%v (regenerate with go test ./tests/mcp -run %s -update, after reading the diff)", err, s.t.Name())
	}
	got, want = goldenForm(got), goldenForm(want)
	if bytes.Equal(got, want) {
		return
	}
	gl, wl := bytes.Split(got, []byte("\n")), bytes.Split(want, []byte("\n"))
	for i := range max(len(gl), len(wl)) {
		var g, w []byte
		if i < len(gl) {
			g = gl[i]
		}
		if i < len(wl) {
			w = wl[i]
		}
		if !bytes.Equal(g, w) {
			s.t.Fatalf("transcript %s differs at line %d:\n got: %s\nwant: %s", path, i+1, clip(g), clip(w))
		}
	}
}

func clip(b []byte) string {
	if len(b) > 1500 {
		return string(b[:1500]) + "..."
	}
	return string(b)
}

// treeHash is a recursive sha256 of everything under root: each path's name, type, mode and modification time in
// nanoseconds, and a file's bytes or a symlink's target. Folder times are included on purpose, so a lock file
// created and removed under .git is seen.
func treeHash(t *testing.T, root string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		_, _ = fmt.Fprintf(h, "%s %s %o %d\n", rel, info.Mode().Type(), info.Mode().Perm(), info.ModTime().UnixNano())
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			_, _ = io.WriteString(h, target)
		case info.Mode().IsRegular():
			f, err := os.Open(p) //nolint:gosec // G304: walking a sandbox this test owns.
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			_, err = io.Copy(h, f)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("hash %s: %v", root, err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// textOf returns the single text block of a tool result.
func textOf(t *testing.T, res map[string]any) string {
	t.Helper()
	content, _ := res["content"].([]any)
	if len(content) != 1 {
		t.Fatalf("want one content block, got %v", res["content"])
	}
	block, _ := content[0].(map[string]any)
	return fmt.Sprint(block["text"])
}

// structured returns structuredContent.
func structured(res map[string]any) map[string]any {
	m, _ := res["structuredContent"].(map[string]any)
	return m
}

// scaledWait multiplies a hang deadline by PLUMB_TEST_DEADLINE_FACTOR (default 1): a cold index of the fixture takes
// minutes on a busy machine, and the factor is how a run says so (the same switch as daemontest.WaitDeadline).
func scaledWait(d time.Duration) time.Duration {
	if f, err := strconv.ParseFloat(os.Getenv("PLUMB_TEST_DEADLINE_FACTOR"), 64); err == nil && f > 0 {
		return time.Duration(float64(d) * f)
	}
	return d
}
