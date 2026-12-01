package hook_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/hook"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

var fixedNow = time.Date(2026, 11, 25, 23, 59, 59, 0, time.UTC)

func run(t *testing.T, dataDir, event string, ask func(context.Context, string, string) error) (code int, stdout string) {
	t.Helper()
	var out bytes.Buffer
	code = hook.Run(t.Context(), &hook.Env{
		DataDir: dataDir, Now: func() time.Time { return fixedNow },
		Stdin: strings.NewReader(event), Stdout: &out, Ask: ask,
	})
	return code, out.String()
}

func event(name, cwd string) string {
	return `{"session_id":"s1","hook_event_name":"` + name + `","cwd":` + quote(cwd) + `,"tool_name":"Write","tool_input":{"file_path":"/x/a.go"}}`
}

// register writes the daemon's list of registered folders (run/repos.json) into dataDir, as plumbd does.
func register(t *testing.T, dataDir string, roots ...string) {
	t.Helper()
	if roots == nil {
		roots = []string{}
	}
	data, err := json.Marshal(roots)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "run"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook.ReposFile(dataDir), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// realTemp is a new temporary directory, symlink-resolved (macOS's /var is /private/var).
func realTemp(t *testing.T) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func quote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestPostToolUseAppendsOneSpoolLine(t *testing.T) {
	dir := t.TempDir()
	register(t, dir, "/x")
	for range 2 {
		if code, out := run(t, dir, event("PostToolUse", "/x")+"\n", nil); code != 0 || out != "" {
			t.Fatalf("code %d output %q", code, out)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "spool", "2026-11-25.jsonl")) //nolint:gosec // G304: a file under t.TempDir
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %d", len(lines))
	}
	var rec struct {
		V     int            `json:"v"`
		T     int64          `json:"t"`
		Event map[string]any `json:"event"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatal(err)
	}
	if rec.V != 1 || rec.T != fixedNow.UnixMilli() || rec.Event["tool_name"] != "Write" || rec.Event["path"] != "/x/a.go" || rec.Event["change"] != "modified" {
		t.Fatalf("bad record %+v", rec)
	}
	info, _ := os.Stat(filepath.Join(dir, "spool", "2026-11-25.jsonl"))
	if info.Mode().Perm() != 0o600 {
		t.Errorf("spool file mode %v", info.Mode().Perm())
	}
}

func TestSpoolLineFlattensNewlines(t *testing.T) {
	got := string(hook.SpoolLine([]byte("{\n \"a\": 1\r\n}\n"), fixedNow))
	if strings.Count(got, "\n") != 1 || !strings.HasSuffix(got, "}\n") {
		t.Fatalf("not one line: %q", got)
	}
}

func TestOversizedEventIsDroppedNotTruncated(t *testing.T) {
	dir := t.TempDir()
	big := `{"session_id":"s","hook_event_name":"PostToolUse","x":"` + strings.Repeat("a", hook.MaxSpoolLine) + `"}`
	if code, _ := run(t, dir, big, nil); code != 0 {
		t.Fatal(code)
	}
	if _, err := os.Stat(filepath.Join(dir, "spool")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("spool should not exist: %v", err)
	}
	if err := hook.AppendSpool(dir, fixedNow, []byte(big)); !errors.Is(err, hook.ErrLineTooLong) {
		t.Fatalf("want ErrLineTooLong, got %v", err)
	}
}

func TestMalformedInputFailsOpenSilently(t *testing.T) {
	dir := t.TempDir()
	for _, in := range []string{"", "not json", `{"session_id":"s"}`, `{"hook_event_name":"Stop"}`, `[1]`} {
		if code, out := run(t, dir, in, nil); code != 0 || out != "" {
			t.Errorf("%q: code %d output %q", in, code, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "spool")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("nothing should be spooled")
	}
	if code, _ := run(t, "", event("Stop", "/x"), nil); code != 0 {
		t.Fatal("empty data dir must still exit 0")
	}
}

func writeRoots(t *testing.T, dir string, roots map[string]string, files map[string]string) {
	t.Helper()
	b := filepath.Join(dir, "run", "briefing")
	if err := os.MkdirAll(b, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(roots)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b, "index.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(b, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSessionStartPrintsBriefingForLongestPrefix(t *testing.T) {
	dir := t.TempDir()
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(repo, "wt")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	register(t, dir, repo)
	writeRoots(t, dir, map[string]string{repo: "outer.txt", sub: "inner.txt"},
		map[string]string{"outer.txt": "outer briefing\n", "inner.txt": "inner briefing\n"})
	deep := filepath.Join(sub, "pkg")
	if err := os.Mkdir(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	code, out := run(t, dir, event("SessionStart", deep), nil)
	if code != 0 {
		t.Fatal(code)
	}
	var reply struct {
		Specific struct {
			Name    string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		t.Fatalf("%v: %q", err, out)
	}
	// No plumbd is running in this test, and the briefing says so before the briefing itself.
	if reply.Specific.Name != "SessionStart" || !strings.HasSuffix(reply.Specific.Context, "\ninner briefing") ||
		!strings.HasPrefix(reply.Specific.Context, "Plumb is not running") {
		t.Fatalf("got %+v", reply)
	}
	// The start is recorded too (cwd and HEAD for the daemon), after the briefing is printed.
	if data, err := os.ReadFile(filepath.Join(dir, "spool", "2026-11-25.jsonl")); err != nil || strings.Count(string(data), "\n") != 1 || !strings.Contains(string(data), `"hook_event_name":"SessionStart"`) {
		t.Errorf("SessionStart must spool one start line: %v %q", err, data)
	}
}

func TestBriefingEmptyCases(t *testing.T) {
	dir := t.TempDir()
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	if got := hook.Briefing(dir, repo); got != "" {
		t.Errorf("no index.json: %q", got)
	}
	writeRoots(t, dir, map[string]string{repo: "b.txt", repo + "x": "../escape.txt"}, map[string]string{
		"b.txt": strings.Repeat("a", 5000),
	})
	if got := hook.Briefing(dir, repo); got != "" {
		t.Errorf("oversized briefing must be dropped: %d bytes", len(got))
	}
	other, _ := filepath.EvalSymlinks(t.TempDir())
	if got := hook.Briefing(dir, other); got != "" {
		t.Errorf("no matching root: %q", got)
	}
	for _, name := range []string{"../escape.txt", "sub/b.txt", ".hidden", "index.json", ""} {
		writeRoots(t, dir, map[string]string{repo: name}, map[string]string{"b.txt": "x"})
		if got := hook.Briefing(dir, repo); got != "" {
			t.Errorf("file name %q must be refused, got %q", name, got)
		}
	}
	if got := hook.Briefing(dir, filepath.Join(repo, "missing")); got != "" {
		t.Errorf("missing cwd: %q", got)
	}
}

func TestBriefingRootIsNotAStringPrefix(t *testing.T) {
	dir := t.TempDir()
	base, _ := filepath.EvalSymlinks(t.TempDir())
	root := filepath.Join(base, "app")
	sibling := filepath.Join(base, "app2")
	for _, p := range []string{root, sibling} {
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeRoots(t, dir, map[string]string{root: "b.txt"}, map[string]string{"b.txt": "hi"})
	if got := hook.Briefing(dir, sibling); got != "" {
		t.Errorf("sibling directory matched: %q", got)
	}
	if got := hook.Briefing(dir, root); got != "hi" {
		t.Errorf("root itself: %q", got)
	}
}

// serve runs a minimal plumb.v1 door on a Unix socket: it answers each request with reply(method).
func serve(t *testing.T, reply func(method string) string) string {
	t.Helper()
	t.Setenv("TMPDIR", "/tmp") // macOS limits socket paths to 104 bytes; its default temp dir is too long
	sock := filepath.Join(t.TempDir(), "p.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{gen.Subprotocol}})
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for {
			_, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			var req struct {
				ID     string `json:"id"`
				Method string `json:"method"`
			}
			if json.Unmarshal(data, &req) != nil {
				return
			}
			out := reply(req.Method)
			if out == "" {
				<-r.Context().Done()
				return
			}
			if c.Write(r.Context(), websocket.MessageText, []byte(`{"jsonrpc":"2.0","id":"`+req.ID+`",`+out+`}`)) != nil {
				return
			}
		}
	}), ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return sock
}

func TestRequestOverSocketSendsHelloThenOneRequest(t *testing.T) {
	var seen []string
	sock := serve(t, func(m string) string { seen = append(seen, m); return `"result":{}` })
	if err := hook.RequestOverSocket(t.Context(), sock, "s1"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, ",") != "session.hello,system.ping" {
		t.Fatalf("saw %v", seen)
	}
}

func TestRequestOverSocketReportsRejection(t *testing.T) {
	sock := serve(t, func(string) string { return `"error":{"code":-32603,"message":"internal error"}` })
	if err := hook.RequestOverSocket(t.Context(), sock, "s1"); !errors.Is(err, hook.ErrRejected) {
		t.Fatalf("got %v", err)
	}
}

func TestRequestOverSocketHonoursDeadline(t *testing.T) {
	sock := serve(t, func(string) string { return "" })
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := hook.RequestOverSocket(ctx, sock, "s1"); err == nil {
		t.Fatal("want a timeout error")
	}
	perfwarn.Check(t, "hook.request-over-socket-deadline", time.Since(start), time.Second)
}

func TestRequestOverSocketRefusesLongPath(t *testing.T) {
	if err := hook.RequestOverSocket(t.Context(), "/"+strings.Repeat("a", 110), "s"); err == nil {
		t.Fatal("want an error")
	}
}

func TestPreToolUseFailsOpenAndSpoolsWhenDaemonIsDown(t *testing.T) {
	dir := t.TempDir()
	register(t, dir, "/x")
	code, out := run(t, dir, event("PreToolUse", "/x"), nil) // no socket in dir
	if code != 0 || out != "" {
		t.Fatalf("code %d output %q", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "spool", "2026-11-25.jsonl")); err != nil {
		t.Fatalf("event must be spooled when plumbd is down: %v", err)
	}
}

func TestPreToolUseUsesDaemonAndDoesNotSpoolWhenItAnswers(t *testing.T) {
	dir := t.TempDir()
	register(t, dir, "/x")
	var gotSocket, gotSession string
	ask := func(_ context.Context, socket, session string) error {
		gotSocket, gotSession = socket, session
		return nil
	}
	if code, out := run(t, dir, event("PreToolUse", "/x"), ask); code != 0 || out != "" {
		t.Fatalf("code %d output %q", code, out)
	}
	if gotSocket != hook.SocketPath(dir) || gotSession != "s1" {
		t.Fatalf("ask(%q, %q)", gotSocket, gotSession)
	}
	if _, err := os.Stat(filepath.Join(dir, "spool")); err == nil {
		t.Error("answered event must not be spooled")
	}
}

func TestPreToolUseGivesTheDaemonAtMost250ms(t *testing.T) {
	var budget time.Duration
	ask := func(ctx context.Context, _, _ string) error {
		dl, ok := ctx.Deadline()
		if !ok {
			t.Error("no deadline")
		}
		budget = time.Until(dl)
		return errors.New("slow")
	}
	run(t, t.TempDir(), event("PreToolUse", "/x"), ask)
	if budget <= 0 || budget > hook.RequestTimeout {
		t.Fatalf("budget %v, want in (0, %v]", budget, hook.RequestTimeout)
	}
	if hook.RequestTimeout != 250*time.Millisecond {
		t.Fatal("the contract is 250 ms")
	}
}

func TestSocketPathMatchesTheDaemonLayout(t *testing.T) {
	if got := hook.SocketPath("d"); got != filepath.Join("d", "run", "plumb.sock") {
		t.Fatal(got)
	}
	if gen.Path != "/v1/ws" || gen.Subprotocol != "plumb.v1+json" {
		t.Fatalf("the door changed (%s, %s): update internal/hook/client.go", gen.Path, gen.Subprotocol)
	}
}

// The hook is spawned on every tool call: it must not link the store, the dispatcher or a SQLite driver.
func TestImportGraphStaysSmall(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "plumb.app/backend/cmd/plumb-hook")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list failed: %v", err)
	}
	for dep := range strings.FieldsSeq(string(out)) {
		for _, banned := range []string{
			"plumb.app/backend/internal/store", "plumb.app/backend/internal/protocol/dispatch", "plumb.app/backend/internal/protocol/gen",
			"plumb.app/backend/internal/server", "modernc.org/sqlite", "github.com/mattn/go-sqlite3", "database/sql",
		} {
			if dep == banned || strings.HasPrefix(dep, banned+"/") {
				t.Errorf("plumb-hook links %s (banned: %s)", dep, banned)
			}
		}
	}
}

// sessionContext runs a SessionStart in cwd and returns the context handed to the agent.
func sessionContext(t *testing.T, dataDir, cwd string) string {
	t.Helper()
	code, out := run(t, dataDir, event("SessionStart", cwd), nil)
	if code != 0 {
		t.Fatal(code)
	}
	var reply struct {
		Specific struct {
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		t.Fatalf("%v: %q", err, out)
	}
	return reply.Specific.Context
}

// The briefing is a file written earlier for one copy. It is handed over as it is only when Plumb is running and the
// session starts in the copy it was written for; otherwise the agent is told first.
func TestBriefingSaysWhenItCannotBeTrusted(t *testing.T) {
	// A short data directory: a Unix socket path is limited to about 100 bytes.
	dir, err := os.MkdirTemp("/tmp", "plb")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The main checkout and a worktree inside its folder that Plumb has not read yet (no entry of its own).
	wt := filepath.Join(repo, ".worktrees", "agent-1")
	for _, d := range []string{filepath.Join(repo, ".git"), wt} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	register(t, dir, repo)
	writeRoots(t, dir, map[string]string{repo: "main.txt"}, map[string]string{"main.txt": "main briefing\n"})

	// Plumb is not running.
	if got := sessionContext(t, dir, repo); !strings.HasPrefix(got, "Plumb is not running") || !strings.HasSuffix(got, "\nmain briefing") {
		t.Errorf("plumbd down: %q", got)
	}

	// Plumb is running: the copy the briefing was written for gets it as written.
	if err := os.MkdirAll(filepath.Join(dir, "run"), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", filepath.Join(dir, "run", "plumb.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	if got := sessionContext(t, dir, repo); got != "main briefing" {
		t.Errorf("plumbd up, own copy: %q, want the briefing as written", got)
	}
	// A session in the unread worktree is told the briefing is about another copy.
	got := sessionContext(t, dir, wt)
	if !strings.HasPrefix(got, "Plumb has not read this copy ("+wt+") yet") || !strings.Contains(got, repo) || !strings.HasSuffix(got, "\nmain briefing") {
		t.Errorf("unread worktree: %q", got)
	}
}
