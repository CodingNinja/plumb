package knowledge_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/testsupport"
)

// newGateHarness is newHarness without the fixture repository: the gate tests register only their own small one.
func newGateHarness(t *testing.T) *harness {
	t.Helper()
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	env := &daemontest.Env{Daemon: daemontest.OpenDaemon(t, cfg), Config: cfg}
	var contribs []kit.Contribution
	for _, f := range knowledge.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, env: env, cat: cat}
}

// gateFiles is a repository whose README (an authoritative document: intent readme) links five source files.
var gateFiles = map[string]string{
	"README.md": "# Telemetry\n\nThe pipeline: [reader](src/a.go), [parser](src/b.go), [filter](src/c.go), " +
		"[encoder](src/d.go) and [writer](src/e.go).\n",
	"src/a.go": "package src\n\nfunc A() {}\n",
	"src/b.go": "package src\n\nfunc B() {}\n",
	"src/c.go": "package src\n\nfunc C() {}\n",
	"src/d.go": "package src\n\nfunc D() {}\n",
	"src/e.go": "package src\n\nfunc E() {}\n",
}

var gateSources = []string{"src/a.go", "src/b.go", "src/c.go", "src/d.go", "src/e.go"}

// gitOut runs git in dir and returns its trimmed output.
func (h *harness) gitOut(dir string, args ...string) string {
	h.t.Helper()
	cmd := exec.CommandContext(h.t.Context(), h.env.Config.Git.Path, args...) //nolint:gosec // G204: the test's own git binary and fixed arguments
	cmd.Dir, cmd.Env = dir, h.env.Config.GitEnviron()
	out, err := cmd.Output()
	if err != nil {
		h.t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

// spoolSession writes one hooked session to the spool: it starts at headBefore, edits files and ends at headAfter
// (either head may be empty), then has the daemon read the spool.
func (h *harness) spoolSession(dir, session, headBefore, headAfter string, files []string) {
	h.t.Helper()
	now := h.env.Daemon.Clock().Now().UnixMilli()
	ev := func(at int64, body string) string {
		return fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":%q,"cwd":%q,%s}}`+"\n", now-10_000+at, session, dir, body)
	}
	lines := ev(0, `"hook_event_name":"SessionStart","head":"`+headBefore+`"`)
	for i, f := range files {
		lines += ev(int64(100*(i+1)), `"hook_event_name":"PostToolUse","tool_name":"Edit","path":"`+filepath.Join(dir, f)+`","change":"modified"`)
	}
	lines += ev(5000, `"hook_event_name":"SessionEnd","reason":"exit","head":"`+headAfter+`"`)
	spool := filepath.Join(h.env.Config.DataDir, "spool")
	if err := os.MkdirAll(spool, 0o700); err != nil {
		h.t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(spool, "2026-11-28.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := f.WriteString(lines); err != nil {
		h.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.env.Daemon.IngestSpool(h.t.Context()); err != nil {
		h.t.Fatal(err)
	}
}

type gateRow struct {
	status, impacted, ack, spec string
	source, docs                int
}

// gateRows reads the session's ledger.gate_results rows, oldest first.
func (h *harness) gateRows(session string) []gateRow {
	h.t.Helper()
	rows, err := h.env.Daemon.Files().Ledger().Readers().QueryContext(h.t.Context(),
		`SELECT status, impacted_docs, COALESCE(ack_reason,''), COALESCE(range_spec,''), source_changed, docs_changed
		FROM gate_results WHERE session_id = ? ORDER BY id`, session)
	if err != nil {
		h.t.Fatal(err)
	}
	defer rows.Close()
	var out []gateRow
	for rows.Next() {
		var r gateRow
		if err := rows.Scan(&r.status, &r.impacted, &r.ack, &r.spec, &r.source, &r.docs); err != nil {
			h.t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// The daemon answers impact_of_changes' and report_session's gate through this interface.
var _ interface {
	DocGate(ctx context.Context, repoID, worktree, sessionID, reason, who string) gen.DocGate
} = (*daemon.Daemon)(nil)

func TestGateWarnsWhenASessionChangesCodeBehindTheReadmeAndImpactReturnsIt(t *testing.T) {
	h := newGateHarness(t)
	dir := h.readToolsRepoWith(gateFiles)
	h.spoolSession(dir, "sess-debt", "", "", gateSources)

	n, err := h.env.Daemon.GateEndedSessions(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("GateEndedSessions = %d, %v; want the ended session judged", n, err)
	}
	rows := h.gateRows("sess-debt")
	if len(rows) != 1 || rows[0].status != "warn" || rows[0].source != 5 || rows[0].docs != 0 || rows[0].spec != "session" ||
		!strings.Contains(rows[0].impacted, `"path":"README.md"`) || !strings.Contains(rows[0].impacted, "src/c.go") {
		t.Fatalf("gate_results = %+v; want one warn row naming README.md", rows)
	}
	if n, err := h.env.Daemon.GateEndedSessions(t.Context()); err != nil || n != 0 {
		t.Fatalf("second sweep = %d, %v; a judged session is not judged again", n, err)
	}

	var imp gen.KnowledgeImpactResult
	if err := h.call(gen.MethodKnowledgeImpactOfChanges, map[string]any{"repo_path": dir, "session_id": "sess-debt", "paths": gateSources}, &imp); err != nil {
		t.Fatal(err)
	}
	g := imp.Gate
	if g == nil || g.Status != gen.DocGateStatusWarn || len(g.Docs) != 1 || g.Docs[0].Path != "README.md" ||
		!strings.Contains(g.Docs[0].Reason, "and 2 more files this session changed") || !strings.Contains(g.Message, "5 code files") {
		t.Fatalf("impact_of_changes gate = %+v; want the session's warn naming README.md", g)
	}
	if err := g.Validate(); err != nil {
		t.Fatalf("gate does not validate: %v", err)
	}
	if rows := h.gateRows("sess-debt"); len(rows) != 1 {
		t.Fatalf("impact_of_changes on an ended, judged session wrote %d rows; want the stored verdict reused", len(rows))
	}

	// Without session_id there is no gate; with an id Plumb never saw, the worktree's changes are judged.
	var plain gen.KnowledgeImpactResult
	if err := h.call(gen.MethodKnowledgeImpactOfChanges, map[string]any{"repo_path": dir, "paths": gateSources}, &plain); err != nil {
		t.Fatal(err)
	}
	if plain.Gate != nil {
		t.Fatalf("gate without session_id = %+v", plain.Gate)
	}
	var unknown gen.KnowledgeImpactResult
	if err := h.call(gen.MethodKnowledgeImpactOfChanges, map[string]any{"repo_path": dir, "session_id": "sess-unknown"}, &unknown); err != nil {
		t.Fatal(err)
	}
	if unknown.Gate == nil || unknown.Gate.Status != gen.DocGateStatusPass || !strings.Contains(unknown.Gate.Message, "changed no code") {
		t.Fatalf("gate of an unrecorded session over a clean worktree = %+v", unknown.Gate)
	}
	if rows := h.gateRows("sess-unknown"); len(rows) != 1 || rows[0].spec != "worktree" || rows[0].status != "pass" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestGateDocsNotNeededTrailerPassesTheSession(t *testing.T) {
	h := newGateHarness(t)
	dir := h.readToolsRepoWith(gateFiles)
	before := h.gitOut(dir, "rev-parse", "HEAD")
	for _, f := range gateSources {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("package src\n\n// renamed\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h.git(dir, "add", ".")
	h.git(dir, "commit", "-q", "-m", "Rename helpers\n\nDocs-Not-Needed: internal rename, nothing the README says changed")
	after := h.gitOut(dir, "rev-parse", "HEAD")
	h.spoolSession(dir, "sess-ack", before, after, gateSources)

	if n, err := h.env.Daemon.GateEndedSessions(t.Context()); err != nil || n != 1 {
		t.Fatalf("GateEndedSessions = %d, %v", n, err)
	}
	rows := h.gateRows("sess-ack")
	if len(rows) != 1 || rows[0].status != "acknowledged" || rows[0].ack != "internal rename, nothing the README says changed" ||
		rows[0].spec != "session "+before+".."+after {
		t.Fatalf("gate_results = %+v; want acknowledged by the trailer over the session's commits", rows)
	}
	var imp gen.KnowledgeImpactResult
	if err := h.call(gen.MethodKnowledgeImpactOfChanges, map[string]any{"repo_path": dir, "session_id": "sess-ack", "range": before + ".." + after}, &imp); err != nil {
		t.Fatal(err)
	}
	if g := imp.Gate; g == nil || g.Status != gen.DocGateStatusPass || len(g.Docs) != 0 || !strings.Contains(g.Message, "internal rename") {
		t.Fatalf("impact_of_changes gate = %+v; want pass with the trailer's reason", g)
	}
}
