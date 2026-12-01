package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/service"
	"plumb.app/backend/internal/testsupport"
)

func TestRepoPathsLayers(t *testing.T) {
	sep := string(os.PathListSeparator)
	if got := repoPaths(nil, "a"+sep+sep+"b"); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("environment: %q", got)
	}
	if got := repoPaths(repoList{"x"}, "a"+sep+"b"); !slices.Equal(got, []string{"x"}) {
		t.Errorf("flags win over the environment: %q", got)
	}
	if got := repoPaths(nil, ""); len(got) != 0 {
		t.Errorf("nothing set: %q", got)
	}
}

func TestCheckDataDirRefusals(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := checkDataDir(filepath.Join(repo, "data"), []string{repo}); err == nil || !strings.Contains(err.Error(), "inside the repository") {
		t.Errorf("data dir inside repo: %v", err)
	}
	data := filepath.Join(root, "data")
	if err := checkDataDir(data, []string{filepath.Join(root, "repo"), root}); err == nil {
		t.Errorf("repo containing the data dir was accepted")
	}
	if err := checkDataDir(data, []string{filepath.Join(data, "r")}); err == nil || !strings.Contains(err.Error(), "inside the data directory") {
		t.Errorf("repo inside data dir: %v", err)
	}
	if err := checkDataDir(data, []string{repo}); err != nil {
		t.Errorf("separate directories refused: %v", err)
	}
}

func TestRunRefusesDataDirInsideRepo(t *testing.T) {
	repo := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := run(t.Context(), []string{"-data", filepath.Join(repo, "data"), "-repo", repo}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "inside the repository") {
		t.Errorf("run = %d, stderr %q", code, stderr.String())
	}
}

func TestRunRejectsRepoInDemoMode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"-mode", "demo", "-repo", "x"}, &stdout, &stderr); code != 2 {
		t.Errorf("run = %d, stderr %q", code, stderr.String())
	}
}

// TestStandaloneServesRegisteredRepo runs standalone with -repo on a sandbox copy: session.hello answers with exactly
// the catalogue's bound ops (plus the session's own), repos.list lists the repository, and the log names the mode,
// data dir and repos (S50).
func TestStandaloneServesRegisteredRepo(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	repo := filepath.Join(root, "telltale")
	t.Chdir(t.TempDir())
	path := filepath.Join("data", "run", "plumb.sock")
	runCtx, stop := context.WithCancel(t.Context())
	defer stop()
	var stdout, stderr syncBuffer
	exited := make(chan int, 1)
	go func() { exited <- run(runCtx, []string{"-data", "data", "-repo", repo}, &stdout, &stderr) }()

	c := dialWhenUp(t, path, exited)
	defer func() { _ = c.CloseNow() }()
	hello := call(t, c, `{"jsonrpc":"2.0","id":"1","method":"session.hello","params":{"client":{"name":"test","version":"1","platform":"macos","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":[]},"capabilities":[]}}`)
	var ops []string
	for _, v := range hello["result"].(map[string]any)["ops"].([]any) {
		ops = append(ops, v.(string))
	}
	if want := catalogueOps(t); !slices.Equal(without(ops, "session.", "system.", "account.", "subscribe", "unsubscribe"), want) {
		t.Errorf("welcome ops %v, catalogue %v", ops, want)
	}
	list := call(t, c, `{"jsonrpc":"2.0","id":"2","method":"repos.list","params":{}}`)
	b, err := json.Marshal(list["result"])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"name":"telltale"`) {
		t.Errorf("repos.list = %s", b)
	}
	log := stderr.String()
	for _, want := range []string{"mode=standalone", "data=data", "repos=", repo} {
		if !strings.Contains(log, want) {
			t.Errorf("start log lacks %q:\n%s", want, log)
		}
	}
	stop()
	if code := <-exited; code != 0 {
		t.Fatalf("run = %d, stderr %s", code, stderr.String())
	}
}

// catalogueOps is the sorted method set of a catalogue built on a throwaway daemon.
func catalogueOps(t *testing.T) []string {
	t.Helper()
	d, err := daemon.Open(t.Context(), daemon.Config{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	cat, err := service.Build(d)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for m := range cat.Ops() {
		out = append(out, m)
	}
	slices.Sort(out)
	return out
}

func without(ops []string, prefixes ...string) []string {
	var out []string
	for _, o := range ops {
		skip := false
		for _, p := range prefixes {
			skip = skip || strings.HasPrefix(o, p)
		}
		if !skip {
			out = append(out, o)
		}
	}
	slices.Sort(out)
	return out
}

// TestStandaloneServesAPlainFolder registers a folder that is not a git repository (-repo) and reads its documents
// through the session once the cold index is done.
func TestStandaloneServesAPlainFolder(t *testing.T) {
	folder := daemontest.PlainFolder(t)
	t.Chdir(t.TempDir())
	path := filepath.Join("data", "run", "plumb.sock")
	runCtx, stop := context.WithCancel(t.Context())
	defer stop()
	var stdout, stderr syncBuffer
	exited := make(chan int, 1)
	go func() { exited <- run(runCtx, []string{"-data", "data", "-repo", folder}, &stdout, &stderr) }()

	c := dialWhenUp(t, path, exited)
	defer func() { _ = c.CloseNow() }()
	call(t, c, `{"jsonrpc":"2.0","id":"1","method":"session.hello","params":{"client":{"name":"test","version":"1","platform":"macos","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":[]},"capabilities":[]}}`)
	list := call(t, c, `{"jsonrpc":"2.0","id":"2","method":"repos.list","params":{}}`)
	repos, _ := list["result"].(map[string]any)["repos"].([]any)
	if len(repos) != 1 {
		t.Fatalf("repos.list = %v, want the plain folder", list["result"])
	}
	row, _ := repos[0].(map[string]any)
	if row["name"] != "plainfolder" {
		t.Errorf("repo name = %v, want plainfolder", row["name"])
	}
	req := `{"jsonrpc":"2.0","id":"3","method":"documents.list","params":{"scope":{"repo_id":"` + row["repo_id"].(string) + `","kind":"default"},"limit":50}}`
	ctx, cancel := context.WithTimeout(t.Context(), daemontest.WaitDeadline)
	defer cancel()
	var items []any
	for ctx.Err() == nil && len(items) < len(daemontest.PlainDocs) {
		if err := c.Write(ctx, websocket.MessageText, []byte(req)); err != nil {
			t.Fatal(err)
		}
		_, data, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("documents.list: %v (indexed so far: %d)", err, len(items))
		}
		var reply map[string]any
		if err := json.Unmarshal(data, &reply); err != nil {
			t.Fatal(err)
		}
		// Until the cold index finishes the default scope has no snapshot: a catalogue error, then the rows.
		res, _ := reply["result"].(map[string]any)
		items, _ = res["items"].([]any)
	}
	if len(items) != len(daemontest.PlainDocs) {
		t.Fatalf("documents.list = %d items within %s, want %d", len(items), daemontest.WaitDeadline, len(daemontest.PlainDocs))
	}
	stop()
	if code := <-exited; code != 0 {
		t.Fatalf("run = %d, stderr %s", code, stderr.String())
	}
}
