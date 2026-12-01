package hook_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/datadir"
	"plumb.app/backend/internal/hook"
)

// everyEvent is one of each event the hook can spool, in folder cwd. PreToolUse runs with no daemon (it is spooled
// only when plumbd cannot be asked), and "Notification" stands for any other event name (the default branch).
func everyEvent(cwd string) []string {
	ev := func(name, rest string) string {
		return `{"session_id":"s1","hook_event_name":"` + name + `","cwd":` + quote(cwd) + rest + `}`
	}
	return []string{
		ev("SessionStart", `,"source":"startup"`),
		ev("PostToolUse", `,"tool_name":"Write","tool_input":{"file_path":`+quote(filepath.Join(cwd, "a.go"))+`}`),
		ev("PostToolUse", `,"tool_name":"mcp__plumb__search","tool_input":{"q":"x"}`),
		ev("PreToolUse", `,"tool_name":"Write","tool_input":{"file_path":"a.go"}`),
		ev("Notification", `,"message":"hello"`),
		ev("SessionEnd", `,"reason":"exit"`),
	}
}

// runAll runs every event in cwd and fails on a non-zero exit code.
func runAll(t *testing.T, dir, cwd string) {
	t.Helper()
	for _, in := range everyEvent(cwd) {
		if code, _ := run(t, dir, in, nil); code != 0 {
			t.Fatalf("exit code %d for %s", code, in)
		}
	}
}

func noSpool(t *testing.T, dir, why string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "spool")); !os.IsNotExist(err) {
		t.Fatalf("%s: something was spooled: %v %v", why, err, spoolEvents(t, dir))
	}
}

// The privacy rule (fp-01): a session in a folder the person never added to Plumb leaves no spool line.
func TestUnregisteredFolderIsNotRecorded(t *testing.T) {
	base := realTemp(t)
	repo, sibling, other := filepath.Join(base, "app"), filepath.Join(base, "app2"), filepath.Join(base, "other-project")
	for _, p := range []string{repo, sibling, other} {
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, cwd := range []string{other, sibling, base, "", "relative/app"} {
		dir := t.TempDir()
		register(t, dir, repo)
		runAll(t, dir, cwd)
		noSpool(t, dir, "cwd "+cwd)
	}
}

// A folder that only links into a registered repository is judged by where it really is, and the other way round.
func TestUnregisteredSymlinkIntoARegisteredFolderIsJudgedByItsRealPath(t *testing.T) {
	base := realTemp(t)
	repo, outside := filepath.Join(base, "app"), filepath.Join(base, "outside")
	for _, p := range []string{repo, outside} {
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	linkIn, linkOut := filepath.Join(base, "link-in"), filepath.Join(repo, "link-out")
	if err := os.Symlink(repo, linkIn); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, linkOut); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	register(t, dir, repo)
	runAll(t, dir, linkOut)
	noSpool(t, dir, "a link inside the repository to a folder outside it")
	runAll(t, dir, linkIn)
	if got := len(spoolEvents(t, dir)); got != len(everyEvent(linkIn)) {
		t.Fatalf("a link to the repository: %d lines, want %d", got, len(everyEvent(linkIn)))
	}
}

// Until the daemon has said which folders count, nothing is recorded; the SessionStart briefing still prints.
func TestUnregisteredWhenTheListIsMissingOrUnreadable(t *testing.T) {
	repo := realTemp(t)
	for name, body := range map[string]*string{
		"missing": nil, "empty file": new(""), "not json": new("[/x"), "not a list": new(`{"` + repo + `":1}`),
		"list of numbers": new("[1,2]"), "empty list": new("[]"), "relative root": new(`["."]`),
	} {
		dir := t.TempDir()
		writeRoots(t, dir, map[string]string{repo: "b.txt"}, map[string]string{"b.txt": "the briefing"})
		if body != nil {
			if err := os.WriteFile(hook.ReposFile(dir), []byte(*body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if hook.Registered(dir, repo) {
			t.Errorf("%s: Registered is true", name)
		}
		runAll(t, dir, repo)
		noSpool(t, dir, name)
		if _, out := run(t, dir, everyEvent(repo)[0], nil); !strings.Contains(out, "the briefing") {
			t.Errorf("%s: the SessionStart briefing must still print, got %q", name, out)
		}
	}
	dir := t.TempDir()
	big := "[" + strings.Repeat(`"`+repo+`",`, (1<<20)/len(repo)) + quote(repo) + "]"
	if err := os.MkdirAll(filepath.Dir(hook.ReposFile(dir)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook.ReposFile(dir), []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	if hook.Registered(dir, repo) {
		t.Error("a list over 1 MiB must be refused")
	}
}

// Inside a registered repository or one of its worktrees, every event is spooled exactly as before.
func TestRegisteredRepositoryAndWorktreeAreRecorded(t *testing.T) {
	base := realTemp(t)
	repo, wt := filepath.Join(base, "plumb"), filepath.Join(base, "plumb", ".worktrees", "fp-09")
	deep := filepath.Join(wt, "clients")
	for _, p := range []string{repo, deep} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, cwd := range []string{repo, filepath.Join(repo, ".worktrees"), wt, deep} {
		dir := t.TempDir()
		register(t, dir, repo, wt)
		if !hook.Registered(dir, cwd) {
			t.Fatalf("%s: Registered is false", cwd)
		}
		runAll(t, dir, cwd)
		lines := spoolEvents(t, dir)
		if len(lines) != len(everyEvent(cwd)) {
			t.Fatalf("%s: %d lines, want %d: %v", cwd, len(lines), len(everyEvent(cwd)), lines)
		}
		for i, want := range []string{`"SessionStart"`, `"change":"modified"`, `"change":"mcp"`, `"PreToolUse"`, `"Notification"`, `"SessionEnd"`} {
			if !strings.Contains(lines[i], want) || !strings.Contains(lines[i], `"cwd":`+quote(cwd)) {
				t.Errorf("%s: line %d lacks %s: %s", cwd, i, want, lines[i])
			}
		}
	}
	// A worktree listed on its own (outside the main checkout) counts too.
	away := filepath.Join(base, "elsewhere-wt")
	if err := os.Mkdir(away, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	register(t, dir, repo, away)
	runAll(t, dir, away)
	if got := len(spoolEvents(t, dir)); got != len(everyEvent(away)) {
		t.Fatalf("separate worktree: %d lines", got)
	}
}

func TestRegisteredListPathMatchesTheDaemonLayout(t *testing.T) {
	if got, want := hook.ReposFile("d"), filepath.Join("d", filepath.FromSlash(datadir.ReposName)); got != want {
		t.Fatalf("hook reads %s, the daemon writes %s", got, want)
	}
}
