package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

type fakeDaemon struct {
	results map[string]string
	calls   []string
}

func (f *fakeDaemon) Call(_ context.Context, m string, _ map[string]any) (json.RawMessage, error) {
	f.calls = append(f.calls, m)
	r, ok := f.results[m]
	if !ok {
		return nil, errors.New("unexpected " + m)
	}
	return json.RawMessage(r), nil
}
func (f *fakeDaemon) Ops() map[string]bool {
	m := map[string]bool{"repos.add": true}
	for k := range f.results {
		m[k] = true
	}
	return m
}
func (f *fakeDaemon) Close() {}

type rig struct {
	t    *testing.T
	home string
	cwd  string
	d    *fakeDaemon
	in   string
}

func (r *rig) run(args ...string) (string, error) {
	var out bytes.Buffer
	env := &Env{
		In: strings.NewReader(r.in), Out: &out, Err: &out, Home: r.home, Version: "t",
		Getenv: func(k string) string {
			if k == "PATH" {
				return filepath.Join(r.home, ".local", "bin")
			}
			return ""
		},
		Cwd: func() (string, error) { return r.cwd, nil },
		Exe: filepath.Join(r.home, "App", "plumb"),
		Dial: func(context.Context, string) (Daemon, error) {
			if r.d == nil {
				return nil, errUnreachable
			}
			return r.d, nil
		},
	}
	root := &cobra.Command{Use: "plumb", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(&out)
	AddCommands(root, env)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func newRig(t *testing.T) *rig {
	h := t.TempDir()
	return &rig{t: t, home: h, cwd: filepath.Join(h, "repo")}
}

const repoList = `{"repos":[{"repo_id":"r1","name":"telltale","health":"calm","state":"ready","needs_you_count":0,"local_root":"%CWD%"}],"_meta":{"snapshot_id":"s","generation":1,"indexed_at":"2026-01-01T00:00:00Z","stale":false}}`

func (r *rig) daemon(extra map[string]string) {
	m := map[string]string{"repos.list": strings.ReplaceAll(repoList, "%CWD%", r.cwd)}
	for k, v := range extra {
		m[k] = v
	}
	r.d = &fakeDaemon{results: m}
}

func exitCode(err error) int {
	var e *ExitError
	if errors.As(err, &e) {
		return e.Code
	}
	return -1
}

func TestStatusSaysPlainly(t *testing.T) {
	r := newRig(t)
	r.daemon(nil)
	out, err := r.run("status")
	if err != nil || !strings.Contains(out, "telltale: up to date") || !strings.Contains(out, "Nothing needs you") {
		t.Errorf("status: %q %v", out, err)
	}
}

func TestStatusWhenPlumbIsNotRunning(t *testing.T) {
	r := newRig(t)
	_, err := r.run("status")
	if exitCode(err) != ExitUnavailable || !strings.Contains(err.Error(), "isn't running") {
		t.Errorf("err = %v", err)
	}
}

func TestAddReportsAlreadyAdded(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"repos.add": `{"repo_id":"r1","root_path":"/x","already_added":true}`})
	out, err := r.run("add", "/x")
	if err != nil || !strings.Contains(out, "already added") {
		t.Errorf("add: %q %v", out, err)
	}
}

func TestCheckFormatsAndExitCode(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"findings.list": `{"findings":[{"finding_id":"f","rule_id":"orphan.doc","rule_version":1,"category":"integrity","severity":"high","state":"confirmed","basis":"observed","title":"Doc points nowhere","subject":{"doc_uid":"u","path":"docs/a.md"},"line":7,"strongest_evidence":{"basis":"observed","text":"t","evidence":[]},"detected_at":"2026-01-01T00:00:00Z","evidence_changed":false}],"counts":{"confirmed":1,"suspected":0,"historical":0,"intentional_exception":0,"dismissed":0,"verified_correct":0,"resolved":0,"suppressed":0},"_meta":{"snapshot_id":"s","generation":1,"indexed_at":"2026-01-01T00:00:00Z","stale":false}}`})
	out, err := r.run("check", "--format", "github")
	if exitCode(err) != ExitFindings || !strings.HasPrefix(out, "::error file=docs/a.md,line=7::Doc points nowhere") {
		t.Errorf("github: %q %v", out, err)
	}
	out, err = r.run("check", "--format", "sarif", "--fail-on", "never")
	var doc map[string]any
	if err != nil || json.Unmarshal([]byte(out), &doc) != nil || doc["version"] != "2.1.0" {
		t.Errorf("sarif: %q %v", out, err)
	}
	if out, err = r.run("check", "--rules", "-integrity", "--fail-on", "low"); err != nil || !strings.Contains(out, "No open findings") {
		t.Errorf("rules filter: %q %v", out, err)
	}
	if _, err = r.run("check", "--base", "main"); exitCode(err) != ExitUnavailable || !strings.Contains(err.Error(), "not built yet") {
		t.Errorf("base: %v", err)
	}
	if _, err = r.run("check", "--fail-on", "bogus"); exitCode(err) != ExitUsage {
		t.Errorf("fail-on: %v", err)
	}
}

func TestHooksInstallKeepsOtherSettingsAndUninstallRestores(t *testing.T) {
	r := newRig(t)
	p := filepath.Join(r.home, ".claude", "settings.json")
	orig := `{"model":"x","hooks":{"Stop":[{"hooks":[{"type":"command","command":"/bin/other"}]}]}}`
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil || os.WriteFile(p, []byte(orig), 0o600) != nil {
		t.Fatal(err)
	}
	r.in = "n\n"
	if out, _ := r.run("hooks", "install", "--user"); !strings.Contains(out, "+ ") || !strings.Contains(out, "Nothing changed") {
		t.Errorf("declined: %q", out)
	}
	if b, _ := os.ReadFile(p); string(b) != orig {
		t.Error("file changed after declining")
	}
	if out, err := r.run("hooks", "install", "--user", "--yes"); err != nil || !strings.Contains(out, "Done") {
		t.Fatalf("install: %q %v", out, err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "/bin/other") || !strings.Contains(string(b), "plumb-hook") || !strings.Contains(string(b), `"model"`) {
		t.Errorf("settings after install: %s", b)
	}
	if out, _ := r.run("hooks", "install", "--user", "--yes"); !strings.Contains(out, "already") {
		t.Errorf("second install: %q", out)
	}
	if _, err := r.run("hooks", "uninstall", "--user", "--yes"); err != nil {
		t.Fatal(err)
	}
	var m, want map[string]any
	b, _ = os.ReadFile(p)
	_ = json.Unmarshal(b, &m)
	_ = json.Unmarshal([]byte(orig), &want)
	if a, c := pretty(m), pretty(want); a != c {
		t.Errorf("after uninstall:\n%s\nwant:\n%s", a, c)
	}
}

func TestHooksRefuseInvalidSettings(t *testing.T) {
	r := newRig(t)
	p := filepath.Join(r.home, ".claude", "settings.json")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte("{nope"), 0o600)
	if _, err := r.run("hooks", "install", "--user", "--yes"); err == nil {
		t.Error("installed into invalid JSON")
	}
}

func TestInstallLinksAndIntegrations(t *testing.T) {
	r := newRig(t)
	app := filepath.Join(r.home, "App")
	_ = os.MkdirAll(app, 0o755)
	for _, n := range []string{"plumb", "plumb-hook"} {
		_ = os.WriteFile(filepath.Join(app, n), []byte("x"), 0o755)
	}
	if out, err := r.run("install"); err != nil || strings.Count(out, "Linked") != 2 {
		t.Fatalf("install: %q %v", out, err)
	}
	if out, _ := r.run("install"); strings.Count(out, "already in place") != 2 {
		t.Errorf("reinstall: %q", out)
	}
	r.daemon(nil)
	if out, _ := r.run("doctor"); !strings.Contains(out, "ok       "+filepath.Join(r.home, ".local", "bin", "plumb")) {
		t.Errorf("doctor: %q", out)
	}
	out, _ := r.run("integrations", "list")
	if !strings.Contains(out, "link plumb-hook") || !strings.Contains(out, "set up") {
		t.Errorf("list: %q", out)
	}
	if _, err := r.run("integrations", "remove", "links", "--yes"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(r.home, ".local", "bin", "plumb")); err == nil {
		t.Error("link still there")
	}
	if _, err := r.run("integrations", "remove"); exitCode(err) != ExitUsage {
		t.Errorf("remove with nothing named: %v", err)
	}
}

func TestPrePushRefusesAnExistingHook(t *testing.T) {
	r := newRig(t)
	hooks := filepath.Join(r.cwd, ".git", "hooks")
	_ = os.MkdirAll(hooks, 0o755)
	_ = os.WriteFile(filepath.Join(hooks, "pre-push"), []byte("#!/bin/sh\n"), 0o755)
	out, err := r.run("hooks", "install", "--pre-push", "--yes")
	if exitCode(err) != ExitUsage || !strings.Contains(out, "won't change git hooks you already have") {
		t.Errorf("%q %v", out, err)
	}
	_ = os.Remove(filepath.Join(hooks, "pre-push"))
	r.in = "y\n"
	if _, err := r.run("hooks", "install", "--pre-push"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(hooks, "pre-push")); !strings.Contains(string(b), prePushMark) {
		t.Error("hook not written")
	}
	if _, err := r.run("hooks", "uninstall", "--pre-push", "--yes"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(hooks, "pre-push")); err == nil {
		t.Error("hook not removed")
	}
}

func TestNotBuiltCommandsSayWhichTask(t *testing.T) {
	r := newRig(t)
	for _, c := range []string{"impl-for"} {
		if _, err := r.run(c, "x"); err == nil || !strings.Contains(err.Error(), "m89-05") {
			t.Errorf("%s: %v", c, err)
		}
	}
}

// check says how current its answer is: a list of findings with no age reads as "now".
func TestCheckSaysWhenPlumbIsStillReading(t *testing.T) {
	r := newRig(t)
	empty := `{"findings":[],"counts":{"confirmed":0,"suspected":0,"historical":0,"intentional_exception":0,"dismissed":0,"verified_correct":0,"resolved":0,"suppressed":0},"_meta":{"snapshot_id":"s","generation":1,"indexed_at":"2026-01-01T00:00:00Z","stale":false}}`
	reading := strings.ReplaceAll(strings.ReplaceAll(repoList, "%CWD%", r.cwd), `"state":"ready"`, `"state":"indexing"`)
	if !strings.Contains(reading, `"state":"indexing"`) {
		t.Fatal("the test's repository list has no ready state to change")
	}
	r.daemon(map[string]string{"findings.list": empty, "repos.list": reading})
	out, err := r.run("check")
	if err != nil || !strings.Contains(out, "still reading this repository") {
		t.Errorf("text: %q %v", out, err)
	}
	out, err = r.run("check", "--format", "json")
	if err != nil || !strings.Contains(out, `"behind": true`) && !strings.Contains(out, `"behind":true`) {
		t.Errorf("json: %q %v", out, err)
	}
	// A repository Plumb has finished reading, in a folder that is not a git checkout: nothing to add.
	r.daemon(map[string]string{"findings.list": empty})
	if out, err = r.run("check"); err != nil || strings.Contains(out, "still reading") || strings.Contains(out, "after Plumb last read") {
		t.Errorf("ready: %q %v", out, err)
	}
}
