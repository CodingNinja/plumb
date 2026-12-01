package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const previewJSON = `{"path":"/r/.plumb/annotations.json","current_text":"","proposed_text":"x","proposed_sha256":"abc","unchanged":false,"lines":[{"op":"same","text":"{"},{"op":"add","text":"  \"v\": 1"}],"_meta":{"snapshot_id":"s","generation":1,"indexed_at":"2026-01-01T00:00:00Z","stale":false}}`

func TestAnnotationExportAsksThenWrites(t *testing.T) {
	r := newRig(t)
	r.in = "y\n"
	r.daemon(map[string]string{"annotations.exportPreview": previewJSON, "annotations.export": `{"path":"/r/.plumb/annotations.json","bytes":42}`})
	out, err := r.runTTY("annotations", "export")
	if err != nil || !strings.Contains(out, `+ "v": 1`) || !strings.Contains(out, "Wrote /r/.plumb/annotations.json") {
		t.Errorf("out %q err %v", out, err)
	}
}

func TestAnnotationExportDeclined(t *testing.T) {
	r := newRig(t)
	r.in = "n\n"
	r.daemon(map[string]string{"annotations.exportPreview": previewJSON})
	out, err := r.runTTY("annotations", "export")
	if err != nil || !strings.Contains(out, "Nothing was written") || len(r.d.calls) != 2 {
		t.Errorf("out %q err %v calls %v", out, err, r.d.calls)
	}
}

func TestAnnotationExportWithoutTerminalNeedsYes(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"annotations.exportPreview": previewJSON, "annotations.export": `{"path":"/p","bytes":1}`})
	if _, err := r.run("annotations", "export"); exitCode(err) != ExitUsage {
		t.Errorf("err %v", err)
	}
	if _, err := r.run("annotations", "export", "--yes"); err != nil {
		t.Errorf("yes: %v", err)
	}
}

func TestAnnotationImportExplains(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"annotations.status": `{"ledger_path":"/l","ledger_bytes":1,"counts":{"finding_states":0,"suppressions":0,"doc_overrides":0,"verifications":0,"tripwires":0,"refutations":0},"repo_file":{"path":"/r/.plumb/annotations.json","exists":true,"entries":5,"in_use":true,"overridden_by_ledger":2},"shared":true,"waiting":[],"_meta":{"snapshot_id":"s","generation":1,"indexed_at":"2026-01-01T00:00:00Z","stale":false}}`})
	out, err := r.run("annotations", "import")
	if err != nil || !strings.Contains(out, "reads .plumb/annotations.json by itself") || !strings.Contains(out, "holds 5 judgment(s) and is in use") || !strings.Contains(out, "2 of them are overridden") {
		t.Errorf("out %q err %v", out, err)
	}
}

func TestLedgerExportRefusesOverwrite(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"ledger.export": `{"path":"/x","bytes":9,"rows":3,"repos":1}`})
	f := filepath.Join(t.TempDir(), "l.jsonl")
	if out, err := r.run("ledger", "export", f); err != nil || !strings.Contains(out, "Saved 3 judgment(s) from 1 repository") {
		t.Errorf("out %q err %v", out, err)
	}
	os.WriteFile(f, []byte("x"), 0o644)
	if _, err := r.run("ledger", "export", f); exitCode(err) != ExitUsage {
		t.Errorf("err %v", err)
	}
	if _, err := r.run("ledger", "export", f, "--force"); err != nil {
		t.Errorf("force %v", err)
	}
}

func TestLedgerImportSaysItPlainly(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"ledger.import": `{"imported":3,"unchanged":1,"conflicts":[{"kind":"suppressions","doc_path":"a.md","kept":"existing","reason":"Yours is newer."}],"waiting":1,"unmatched_repos":["/old/repo"]}`})
	out, err := r.run("ledger", "import", "f.jsonl", "--dry-run")
	for _, w := range []string{"Dry run", "Would import 3", "1 are waiting", "a.md", "kept yours", "/old/repo", "plumb add"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in %q", w, out)
		}
	}
	if err != nil {
		t.Error(err)
	}
	if out, _ := r.run("ledger", "import", "f.jsonl", "--json"); !strings.Contains(out, `"imported": 3`) {
		t.Errorf("json %q", out)
	}
}

// runTTY runs as if a person were at a terminal.
func (r *rig) runTTY(args ...string) (string, error) {
	var out bytes.Buffer
	env := &Env{In: strings.NewReader(r.in), Out: &out, Err: &out, Home: r.home, Version: "t", Interactive: true,
		Getenv: func(string) string { return "" }, Cwd: func() (string, error) { return r.cwd, nil },
		Dial: func(context.Context, string) (Daemon, error) { return r.d, nil }}
	root := &cobra.Command{Use: "plumb", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(&out)
	AddCommands(root, env)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}
