package invariant

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	pgen "plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/testsupport"
)

// mpWait is the correctness deadline of every wait here (lessons rule 9): generous, returning the moment the
// condition holds. The cold index of a fixture is slow on a loaded machine.
var mpWait = scaledWait(90 * time.Second)

// plumbdProc is a built plumbd running standalone on a sandbox repository.
type plumbdProc struct {
	t      *testing.T
	cmd    *exec.Cmd
	conn   *websocket.Conn
	stderr *lockedBuffer
	done   chan struct{} // closed once the process has exited
	err    error         // its Wait result, valid after done is closed
	next   int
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

// buildPlumbd builds the plumbd binary from the module into a temp dir.
func buildPlumbd(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "plumbd")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "plumb.app/backend/cmd/plumbd") //nolint:gosec // G204: building this module's own command.
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build plumbd: %v\n%s", err, out)
	}
	return bin
}

// startPlumbd runs bin -data <dataDir> -repo repo with extra environment entries. The socket sits in a short temp
// directory (sun_path limit).
func startPlumbd(t *testing.T, bin, dataDir, repo string, env ...string) *plumbdProc {
	t.Helper()
	sockDir, err := os.MkdirTemp("", "mp") //nolint:usetesting // t.TempDir paths exceed the 104-byte sun_path limit on macOS.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "p.sock")
	p := &plumbdProc{t: t, stderr: &lockedBuffer{}, done: make(chan struct{})}
	p.cmd = exec.Command(bin, "-data", dataDir, "-socket", sock, "-repo", repo) //nolint:gosec // G204: the binary this test just built.
	p.cmd.Env = append(os.Environ(), env...)
	p.cmd.Stderr = p.stderr
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { p.err = p.cmd.Wait(); close(p.done) }()
	t.Cleanup(func() {
		select {
		case <-p.done:
		default:
			_ = p.cmd.Process.Kill()
			<-p.done
		}
	})
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", sock)
	}}}
	deadline := time.Now().Add(mpWait)
	for time.Now().Before(deadline) {
		select {
		case <-p.done:
			t.Fatalf("plumbd exited early: %v\n%s", p.err, p.stderr.String())
		default:
		}
		c, resp, err := websocket.Dial(t.Context(), "ws://plumbd"+pgen.Path, &websocket.DialOptions{HTTPClient: hc, Subprotocols: []string{pgen.Subprotocol}})
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err == nil {
			c.SetReadLimit(pgen.MaxTextFrameBytes + 1024) // the protocol's own frame maximum, not the library's 32 KB default
			p.conn = c
			t.Cleanup(func() { _ = c.CloseNow() })
			return p
		}
		// Polling a real process for its listener to come up: not a behaviour under test.
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("plumbd did not listen:\n%s", p.stderr.String())
	return nil
}

// call sends one request and returns the result (nil on a JSON-RPC error) and the error object.
func (p *plumbdProc) call(method string, params any) (result, rpcErr map[string]any) {
	p.t.Helper()
	p.next++
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": strconv.Itoa(p.next), "method": method, "params": params})
	if err != nil {
		p.t.Fatal(err)
	}
	if err := p.conn.Write(p.t.Context(), websocket.MessageText, req); err != nil {
		p.t.Fatal(err)
	}
	for {
		_, data, err := p.conn.Read(p.t.Context())
		if err != nil {
			p.t.Fatalf("%s: %v\n%s", method, err, p.stderr.String())
		}
		var reply map[string]any
		if err := json.Unmarshal(data, &reply); err != nil {
			p.t.Fatal(err)
		}
		if reply["id"] != strconv.Itoa(p.next) {
			continue // an event frame
		}
		result, _ = reply["result"].(map[string]any)
		rpcErr, _ = reply["error"].(map[string]any)
		return result, rpcErr
	}
}

func (p *plumbdProc) hello() []string {
	p.t.Helper()
	res, e := p.call("session.hello", map[string]any{
		"client": map[string]any{"name": "mp-invariant", "version": "1", "platform": "macos", "build": "1"},
		"auth":   map[string]any{"kind": "peer"}, "want": map[string]any{"ops_version": "plumb.v1.0", "features": []string{}},
		"capabilities": []string{},
	})
	if e != nil {
		p.t.Fatalf("session.hello: %v", e)
	}
	var ops []string
	for _, v := range res["ops"].([]any) {
		ops = append(ops, v.(string))
	}
	return ops
}

// repoRow returns the first repos.list row.
func (p *plumbdProc) repoRow() map[string]any {
	p.t.Helper()
	res, e := p.call("repos.list", map[string]any{})
	if e != nil {
		p.t.Fatalf("repos.list: %v", e)
	}
	rows, _ := res["repos"].([]any)
	if len(rows) != 1 {
		p.t.Fatalf("repos.list: %d rows, want 1: %v", len(rows), res)
	}
	return rows[0].(map[string]any)
}

// waitReady waits until the repository's state is ready, returning early.
func (p *plumbdProc) waitReady(what string) {
	p.t.Helper()
	deadline := time.Now().Add(mpWait)
	for time.Now().Before(deadline) {
		if p.repoRow()["state"] == "ready" {
			return
		}
		// Polling the daemon's own state for an asynchronous index pass.
		time.Sleep(100 * time.Millisecond)
	}
	p.t.Fatalf("%s: the repository did not become ready (state %v)\n%s", what, p.repoRow()["state"], p.stderr.String())
}

// stop sends SIGTERM and waits for a clean exit.
func (p *plumbdProc) stop() {
	p.t.Helper()
	_ = p.conn.CloseNow()
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		p.t.Fatal(err)
	}
	select {
	case <-p.done:
		if p.err != nil {
			p.t.Fatalf("plumbd exit: %v\n%s", p.err, p.stderr.String())
		}
	case <-time.After(mpWait):
		p.t.Fatalf("plumbd did not stop\n%s", p.stderr.String())
	}
}

// exercise calls every bound op that needs only a repository id (and a document path or uid where the op takes
// one), whatever is bound now. Errors are fine (an unknown document is not found); the repository must stay as it
// was either way. It returns the methods called.
func (p *plumbdProc) exercise(ops []string, repoID string) []string {
	p.t.Helper()
	scope := map[string]any{"repo_id": repoID, "kind": "default"}
	uid := map[string]any{"scope": scope, "doc_uid": "doc-none"}
	calls := map[string]any{
		"repos.list":            map[string]any{},
		"repos.summary":         map[string]any{"scope": scope},
		"scopes.list":           map[string]any{"repo_id": repoID},
		"repos.reconcile":       map[string]any{"repo_id": repoID, "_meta": map[string]any{"idempotency_key": "mp-invariant-reconcile"}},
		"documents.history":     uid,
		"documents.connections": map[string]any{"scope": scope, "doc_uid": "doc-none", "direction": "outgoing"},
		"documents.overlays":    uid,
		"documents.get":         uid,
		"findings.list":         map[string]any{"scope": scope},
		"documents.sectionDiff": map[string]any{"scope": scope, "doc_uid": "doc-none", "base": map[string]any{"kind": "previous"}},
		"system.ping":           map[string]any{"nonce": "n"},
	}
	var called []string
	for _, m := range slices.Sorted(maps.Keys(calls)) {
		if !slices.Contains(ops, m) {
			continue
		}
		p.call(m, calls[m])
		called = append(called, m)
	}
	return called
}

// TestMPInvariant3DaemonReadOnly is APP_DESIGN §15.3 #3 for the running daemon: plumbd on a sandbox copy of
// entropy-small/telltale (also with core.fsmonitor=true) indexes it, re-indexes after an edit made outside Plumb and
// answers its read ops; the tree hash of .git (index and mtimes included) and the worktree is, after plumbd stops,
// exactly the hash taken after the test's own edit.
func TestMPInvariant3DaemonReadOnly(t *testing.T) {
	bin := buildPlumbd(t)
	for _, tc := range []struct {
		name      string
		fsmonitor bool
	}{{"fsmonitor_unset", false}, {"fsmonitor_true", true}} {
		t.Run(tc.name, func(t *testing.T) {
			root := testsupport.Sandbox(t, "small", "telltale")
			repo := filepath.Join(root, "telltale")
			if tc.fsmonitor {
				testsupport.ScratchGit(t, repo, "config", "core.fsmonitor", "true")
			}
			hasher := RepoTreeHasher{}
			before := hasher.Lines(t, root)
			dataDir := t.TempDir() // outside the repository: a data dir inside it is refused

			p := startPlumbd(t, bin, dataDir, repo)
			ops := p.hello()
			p.waitReady("after start")
			requireSame(t, "after the cold index", before, hasher.Lines(t, root))

			// An edit by the user, outside Plumb: the hash after it is the reference from here on.
			note := filepath.Join(repo, "edited-by-user.md")
			if err := os.WriteFile(note, []byte("# Edited by the user\n\nOutside Plumb.\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			afterEdit := hasher.Lines(t, root)
			summaryBefore, _ := p.call("repos.summary", map[string]any{"scope": map[string]any{"repo_id": p.repoRow()["repo_id"], "kind": "default"}})
			p.waitChanged("after the user's edit", p.repoRow()["repo_id"].(string), summaryBefore)
			requireSame(t, "after Plumb re-indexed the edit", afterEdit, hasher.Lines(t, root))

			called := p.exercise(ops, p.repoRow()["repo_id"].(string))
			p.waitReady("after the ops")
			if len(called) == 0 || !slices.Contains(called, "repos.list") {
				t.Fatalf("no op was exercised: %v", called)
			}
			requireSame(t, fmt.Sprintf("after calling %v", called), afterEdit, hasher.Lines(t, root))

			p.stop()
			requireSame(t, "after plumbd stopped", afterEdit, hasher.Lines(t, root))
			if tc.fsmonitor {
				// No fsmonitor daemon was started: its socket would sit under .git.
				if _, err := os.Stat(filepath.Join(repo, ".git", "fsmonitor--daemon.ipc")); err == nil {
					t.Error("an fsmonitor daemon was started")
				}
			}
		})
	}
}

// waitChanged waits, returning early, until repos.summary differs from before (the new file was indexed) and the
// repository is ready again.
func (p *plumbdProc) waitChanged(what, repoID string, before map[string]any) {
	p.t.Helper()
	old, _ := json.Marshal(before)
	deadline := time.Now().Add(mpWait)
	for time.Now().Before(deadline) {
		cur, _ := p.call("repos.summary", map[string]any{"scope": map[string]any{"repo_id": repoID, "kind": "default"}})
		if b, _ := json.Marshal(cur); !bytes.Equal(b, old) && p.repoRow()["state"] == "ready" {
			return
		}
		// Polling the daemon's own summary for an asynchronous re-index.
		time.Sleep(100 * time.Millisecond)
	}
	p.t.Fatalf("%s: plumbd did not pick up the edit\n%s", what, p.stderr.String())
}

// TestMPInvariant6NoNetwork is APP_DESIGN §15.3 #6 for the daemon with default settings: no INET socket while it
// runs (lsof, skipped where it is missing), and every git child it starts has GIT_NO_LAZY_FETCH=1. The binary has no
// test hook for the runner's environment, so a git wrapper first on PATH records each invocation's environment and
// then execs the real git.
func TestMPInvariant6NoNetwork(t *testing.T) {
	lsof, err := exec.LookPath("lsof")
	if err != nil {
		t.Skip("lsof is not installed; the no-network check needs it")
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	bin := buildPlumbd(t)
	root := testsupport.Sandbox(t, "small", "telltale")
	repo := filepath.Join(root, "telltale")
	wrapDir := t.TempDir()
	envLog := filepath.Join(wrapDir, "git-env.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"GIT_NO_LAZY_FETCH=${GIT_NO_LAZY_FETCH-unset} $*\" >> " + shQuote(envLog) + "\nexec " + shQuote(realGit) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(wrapDir, "git"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: an executable stand-in git.
		t.Fatal(err)
	}
	// Git discovery asks the login shell first (`$SHELL -lc 'command -v git'`): a stand-in shell that answers with
	// the wrapper makes plumbd use it.
	shell := filepath.Join(wrapDir, "shell")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\necho "+shQuote(filepath.Join(wrapDir, "git"))+"\n"), 0o700); err != nil { //nolint:gosec // G306: an executable stand-in shell.
		t.Fatal(err)
	}
	p := startPlumbd(t, bin, t.TempDir(), repo, "SHELL="+shell, "PATH="+wrapDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	p.hello()
	pid := strconv.Itoa(p.cmd.Process.Pid)
	checkSockets := func(when string) {
		t.Helper()
		out, err := exec.Command(lsof, "-nP", "-a", "-p", pid, "-i").CombinedOutput() //nolint:gosec // G204: lsof on the child this test started.
		if s := strings.TrimSpace(string(out)); s != "" {
			t.Errorf("%s: plumbd has network sockets:\n%s", when, s)
		} else if err != nil {
			var ee *exec.ExitError
			if !errors.As(err, &ee) || ee.ExitCode() != 1 {
				t.Fatalf("lsof: %v", err) // exit 1 with no output is lsof's "nothing matched"
			}
		}
	}
	checkSockets("at start")
	p.waitReady("indexing")
	checkSockets("while idle")
	p.stop()

	data, err := os.ReadFile(envLog) //nolint:gosec // G304: the wrapper log in the test's temp dir.
	if err != nil {
		t.Fatalf("the git wrapper was never run (plumbd did not use the PATH git): %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		t.Fatal("no git invocation was recorded")
	}
	repoRuns := 0
	for _, l := range lines {
		if !strings.HasSuffix(l, " --version") {
			repoRuns++
		}
		// `git --version` is discovery's probe of the executable: it runs outside any repository, before the runner's
		// contract, and cannot fetch.
		if !strings.HasPrefix(l, "GIT_NO_LAZY_FETCH=1 ") && !strings.HasSuffix(l, " --version") {
			t.Fatalf("a git child ran without GIT_NO_LAZY_FETCH=1: %q (%d invocations)", l, len(lines))
		}
	}
	if repoRuns == 0 {
		t.Fatal("only the version probe ran: no git child worked on the repository")
	}
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// scaledWait multiplies a hang deadline by PLUMB_TEST_DEADLINE_FACTOR (default 1): see tests/mcp.
func scaledWait(d time.Duration) time.Duration {
	if f, err := strconv.ParseFloat(os.Getenv("PLUMB_TEST_DEADLINE_FACTOR"), 64); err == nil && f > 0 {
		return time.Duration(float64(d) * f)
	}
	return d
}
