package hook_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/hook"
)

// spoolEvents returns the spool lines of the fixed test day.
func spoolEvents(t *testing.T, dir string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "spool", "2026-11-25.jsonl")) //nolint:gosec // G304: under t.TempDir
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func TestReadSpoolsPathBlobAndLineWindow(t *testing.T) {
	dir, work := t.TempDir(), realTemp(t)
	register(t, dir, work)
	file := filepath.Join(work, "doc.md")
	if err := os.WriteFile(file, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ev := `{"session_id":"s1","hook_event_name":"PostToolUse","cwd":` + quote(work) + `,"tool_name":"Read",` +
		`"tool_input":{"file_path":` + quote(file) + `,"offset":10,"limit":5},"tool_response":"not an object"}`
	if code, out := run(t, dir, ev, nil); code != 0 || out != "" {
		t.Fatalf("code %d output %q", code, out)
	}
	lines := spoolEvents(t, dir)
	if len(lines) != 1 {
		t.Fatalf("lines %v", lines)
	}
	// git hash-object of "hello\n".
	for _, want := range []string{`"change":"read"`, `"oid":"ce013625030ba8dba906f756967f9e9ca394464a"`, `"offset":10`, `"limit":5`, `"path":` + quote(file)} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("spool line lacks %s: %s", want, lines[0])
		}
	}
	if strings.Contains(lines[0], "not an object") || strings.Contains(lines[0], "tool_response") {
		t.Errorf("the tool response must not be spooled: %s", lines[0])
	}
}

func TestWriteIsCreatedWhenTheResponseSaysSoAndBigFilesGetNoBlob(t *testing.T) {
	dir, work := t.TempDir(), realTemp(t)
	register(t, dir, work)
	file := filepath.Join(work, "big.txt")
	if err := os.WriteFile(file, []byte(strings.Repeat("x", 300<<10)), 0o600); err != nil {
		t.Fatal(err)
	}
	ev := `{"session_id":"s1","hook_event_name":"PostToolUse","cwd":` + quote(work) + `,"tool_name":"Write",` +
		`"tool_input":{"file_path":` + quote(file) + `},"tool_response":{"type":"create","filePath":"x"}}`
	run(t, dir, ev, nil)
	lines := spoolEvents(t, dir)
	if len(lines) != 1 || !strings.Contains(lines[0], `"change":"created"`) || strings.Contains(lines[0], `"oid"`) {
		t.Fatalf("lines %v", lines)
	}
}

func TestOtherToolsAreNotSpooled(t *testing.T) {
	dir := t.TempDir()
	register(t, dir, "/x")
	run(t, dir, `{"session_id":"s1","hook_event_name":"PostToolUse","cwd":"/x","tool_name":"Bash","tool_input":{"command":"ls"}}`, nil)
	if got := spoolEvents(t, dir); got != nil {
		t.Fatalf("spooled %v", got)
	}
}

func TestSessionEndSpoolsHeadFromTheGitDirectory(t *testing.T) {
	dir, work := t.TempDir(), realTemp(t)
	register(t, dir, work)
	oid := strings.Repeat("ab", 20)
	if err := os.MkdirAll(filepath.Join(work, ".git", "refs", "heads"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, ".git", "HEAD"), []byte("ref: refs/heads/topic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, ".git", "refs", "heads", "topic"), []byte(oid+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(work, "pkg")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	run(t, dir, `{"session_id":"s1","hook_event_name":"SessionEnd","cwd":`+quote(sub)+`,"reason":"clear"}`, nil)
	lines := spoolEvents(t, dir)
	if len(lines) != 1 || !strings.Contains(lines[0], `"head":"`+oid+`"`) || !strings.Contains(lines[0], `"reason":"clear"`) {
		t.Fatalf("lines %v", lines)
	}
}

func TestGitHeadOfALinkedWorktreeAndPackedRefs(t *testing.T) {
	root := t.TempDir()
	common := filepath.Join(root, "main", ".git")
	wtGit := filepath.Join(common, "worktrees", "wt")
	wt := filepath.Join(root, "wt")
	for _, d := range []string{wtGit, wt} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	oid := strings.Repeat("cd", 20)
	files := map[string]string{
		filepath.Join(wt, ".git"):            "gitdir: " + wtGit + "\n",
		filepath.Join(wtGit, "HEAD"):         "ref: refs/heads/feature\n",
		filepath.Join(wtGit, "commondir"):    "../..\n",
		filepath.Join(common, "packed-refs"): "# pack-refs\n" + oid + " refs/heads/feature\n",
	}
	for p, body := range files {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := hook.GitHead(wt); got != oid {
		t.Fatalf("GitHead = %q, want %q", got, oid)
	}
	if got := hook.GitHead(t.TempDir()); got != "" {
		t.Fatalf("no repository: %q", got)
	}
}

func stopWith(t *testing.T, dir string, check func(context.Context, string, string, string) ([]string, error), in string) string {
	t.Helper()
	var out strings.Builder
	hook.Run(t.Context(), &hook.Env{DataDir: dir, Now: func() time.Time { return fixedNow }, Stdin: strings.NewReader(in), Stdout: &out, Check: check})
	return out.String()
}

func TestStopPrintsOneLineOncePerChange(t *testing.T) {
	dir := t.TempDir()
	in := `{"session_id":"s1","hook_event_name":"Stop","cwd":"/x","stop_hook_active":false}`
	docs := []string{"docs/a.md", "docs/b.md"}
	check := func(context.Context, string, string, string) ([]string, error) { return docs, nil }
	out := stopWith(t, dir, check, in)
	if out != `{"systemMessage":"Plumb: 2 docs may need updating: docs/a.md, docs/b.md"}`+"\n" {
		t.Fatalf("output %q", out)
	}
	if again := stopWith(t, dir, check, in); again != "" {
		t.Fatalf("the same line must not repeat: %q", again)
	}
	docs = []string{"docs/a.md", "docs/b.md", "docs/c.md"}
	if changed := stopWith(t, dir, check, in); !strings.Contains(changed, "3 docs") {
		t.Fatalf("a changed list prints again: %q", changed)
	}
	docs = nil
	if none := stopWith(t, dir, check, in); none != "" {
		t.Fatalf("nothing to say: %q", none)
	}
	docs = []string{"docs/a.md", "docs/b.md", "docs/c.md"}
	if again := stopWith(t, dir, check, in); again == "" {
		t.Fatal("after an empty answer the line may show again")
	}
}

func TestStopMessageShapes(t *testing.T) {
	cases := map[string][]string{
		"":                                     nil,
		"Plumb: 1 doc may need updating: a.md": {"a.md"},
		"Plumb: 5 docs may need updating: a.md, b.md, c.md, and 2 more": {"a.md", "b.md", "c.md", "d.md", "e.md"},
		"Plumb: 1 doc may need updating: ok.md":                         {"bad name\x1b[31m.md", "ok.md"},
	}
	for want, docs := range cases {
		if got := hook.StopMessage(docs); got != want {
			t.Errorf("StopMessage(%q) = %q, want %q", docs, got, want)
		}
	}
}

func TestStopFailsOpenWhenTheDaemonIsDownOrSlowOrWrong(t *testing.T) {
	dir := t.TempDir()
	in := `{"session_id":"s1","hook_event_name":"Stop","cwd":"/x"}`
	// No daemon: the real client dials a socket that is not there.
	if out := stopWith(t, dir, nil, in); out != "" {
		t.Fatalf("no daemon: %q", out)
	}
	fail := func(context.Context, string, string, string) ([]string, error) { return nil, hook.ErrRejected }
	if out := stopWith(t, dir, fail, in); out != "" {
		t.Fatalf("rejected: %q", out)
	}
	start := time.Now()
	slow := func(ctx context.Context, _, _, _ string) ([]string, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if out := stopWith(t, dir, slow, in); out != "" || time.Since(start) > hook.StopTimeout+time.Second {
		t.Fatalf("slow daemon: %q after %v", out, time.Since(start))
	}
}

func TestCheckOverSocketAsksAgentsSessionsAndReadsTheAnswer(t *testing.T) {
	var seen []string
	sock := serve(t, func(m string) string {
		seen = append(seen, m)
		if m == "agents.sessions" {
			return `"result":{"sessions":[{"session_id":"s1","impact_checked":true,"docs_to_update":["docs/a.md"]}]}`
		}
		return `"result":{}`
	})
	docs, err := hook.CheckOverSocket(t.Context(), sock, "s1", "/x")
	if err != nil || len(docs) != 1 || docs[0] != "docs/a.md" || strings.Join(seen, ",") != "session.hello,agents.sessions" {
		t.Fatalf("docs %v err %v seen %v", docs, err, seen)
	}
	// An answer that could not check the impact says nothing.
	sock = serve(t, func(m string) string {
		return `"result":{"sessions":[{"session_id":"s1","impact_checked":false,"docs_to_update":["docs/a.md"]}]}`
	})
	if docs, err := hook.CheckOverSocket(t.Context(), sock, "s1", "/x"); err != nil || len(docs) != 0 {
		t.Fatalf("unchecked: %v %v", docs, err)
	}
}
