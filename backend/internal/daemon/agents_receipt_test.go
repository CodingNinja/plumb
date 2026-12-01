package daemon_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/findings"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/proposals"
	"plumb.app/backend/internal/store/infra"
)

// git runs git in dir with a fixed identity and returns its trimmed output.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Agent", "-c", "user.email=agent@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// reportSession sends knowledge.report_session as an agent, through the proposals ops.
func reportSession(t *testing.T, env *daemontest.Env, params map[string]any) {
	t.Helper()
	var contribs []kit.Contribution
	for _, f := range proposals.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	agent := &gen.Principal{SubjectID: "agent:test", Kind: gen.PrincipalKindAgent, Display: "Test Agent", OrgID: string(env.Repo.Record().OrgID), Scopes: []string{"repo:read"}}
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cat.Ops()[gen.MethodKnowledgeReportSession](t.Context(), agent, func(v any) error { return json.Unmarshal(raw, v) }); err != nil {
		t.Fatalf("report_session: %v", err)
	}
}

func receiptOf(t *testing.T, env *daemontest.Env, session string) gen.AgentSessionReceipt {
	t.Helper()
	res, err := env.Daemon.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root, SessionID: session})
	if err != nil || len(res.Sessions) != 1 {
		t.Fatalf("sessions = %v, %v", res, err)
	}
	rc := res.Sessions[0]
	if err := rc.Validate(); err != nil {
		t.Fatalf("receipt breaks the schema: %v", err)
	}
	return rc
}

// One session that creates a document, edits one, deletes one through the shell (only git sees it), leaves
// FOO_SUMMARY.md uncommitted, reads a document with open findings, calls get_context and reports one thing it could
// not verify plus a document it says it changed but did not: every receipt field (as-02 a1).
func TestReceiptOfAFullSession(t *testing.T) {
	// The generated plain folder made a git repository: small, so the daemon is ready fast. docs/guide.md has a
	// broken link, an open finding.
	env := daemontest.OpenPlainAt(t, func(root string) {
		git(t, root, "init", "-q")
		git(t, root, "add", "-A")
		git(t, root, "commit", "-q", "-m", "start")
	})
	root := env.Root
	open, err := findings.OpenByPath(t.Context(), env.Daemon, env.Repo)
	if err != nil {
		t.Fatal(err)
	}
	var withFindings []string
	for p, f := range open {
		if strings.HasSuffix(p, ".md") && f.Open > 0 && p != "README.md" && p != "notes/ideas.md" {
			withFindings = append(withFindings, p)
		}
	}
	if len(withFindings) == 0 {
		t.Fatal("the plain folder has no document with open findings")
	}
	sort.Strings(withFindings)
	readDoc := withFindings[0]

	before := git(t, root, "rev-parse", "HEAD")
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/new-guide.md", "# New guide\n\nWritten by the agent.\n")
	old, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	write("README.md", string(old)+"\nOne more line.\n")
	git(t, root, "rm", "-q", "notes/ideas.md")
	git(t, root, "add", "docs/new-guide.md", "README.md")
	git(t, root, "commit", "-q", "-m", "agent work")
	write("FOO_SUMMARY.md", "# What I did\n")
	after := git(t, root, "rev-parse", "HEAD")

	const session = "sess-full"
	base := int64(1_700_200_000_000)
	ev := func(at int64, body string) string {
		return fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":%q,"cwd":%q,%s}}`+"\n", base+at, session, root, body)
	}
	tool := func(at int64, name, rel, change string) string {
		return ev(at, `"hook_event_name":"PostToolUse","tool_name":"`+name+`","path":`+q(filepath.Join(root, rel))+`,"change":"`+change+`"`)
	}
	// The hooks report a Write over a new file as modified; git tells it was created.
	lines := ev(0, `"hook_event_name":"SessionStart","head":"`+before+`"`) +
		ev(100, `"hook_event_name":"PostToolUse","tool_name":"mcp__plumb__get_context","change":"mcp"`) +
		tool(1000, "Read", readDoc, "read") +
		tool(2000, "Write", "docs/new-guide.md", "modified") +
		tool(3000, "Edit", "README.md", "modified") +
		tool(4000, "Write", "FOO_SUMMARY.md", "modified") +
		ev(9000, `"hook_event_name":"SessionEnd","reason":"exit","head":"`+after+`"`)
	spool := filepath.Join(env.Config.DataDir, "spool")
	if err := os.MkdirAll(spool, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spool, "2026-11-28.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	reportSession(t, env, map[string]any{
		"repo_path": root, "session_id": session, "summary": "Added the new guide.", "_meta": map[string]any{"idempotency_key": "report-1"},
		"docs_touched": []string{"docs/new-guide.md", "docs/plan.md"},
		"unverified":   []map[string]any{{"text": "the gateway timeout", "doc": "docs/new-guide.md", "reason": "no hardware here"}},
	})

	rc := receiptOf(t, env, session)
	if rc.Detection != gen.AgentDetectionHooked || rc.Confidence != 1 || rc.DetectionReason == "" {
		t.Errorf("detection = %q %v %q", rc.Detection, rc.Confidence, rc.DetectionReason)
	}
	if !slices.Equal(rc.DocsCreated, []string{"docs/new-guide.md", "FOO_SUMMARY.md"}) {
		t.Errorf("created = %v", rc.DocsCreated)
	}
	if !slices.Equal(rc.DocsUpdated, []string{"README.md"}) {
		t.Errorf("updated = %v", rc.DocsUpdated)
	}
	if !slices.Equal(rc.DocsDeleted, []string{"notes/ideas.md"}) {
		t.Errorf("deleted = %v", rc.DocsDeleted)
	}
	if !slices.Equal(rc.Artifacts, []string{"FOO_SUMMARY.md"}) {
		t.Errorf("artifacts = %v", rc.Artifacts)
	}
	want := open[readDoc]
	if len(rc.DocsReadWithFindings) != 1 || rc.DocsReadWithFindings[0].Path != readDoc ||
		rc.DocsReadWithFindings[0].OpenFindings != int64(want.Open) || rc.DocsReadWithFindings[0].WorstSeverity != want.Worst {
		t.Errorf("read with findings = %+v, want %s %+v", rc.DocsReadWithFindings, readDoc, want)
	}
	if !rc.ConsultedContext {
		t.Error("consulted_context = false after get_context")
	}
	if len(rc.Submissions) != 1 || rc.Submissions[0].Kind != string(gen.ProposalKindSessionReport) ||
		rc.Submissions[0].Title != "Added the new guide." || rc.Submissions[0].ProposalID == "" {
		t.Errorf("submissions = %+v", rc.Submissions)
	}
	wantCNV := []string{
		"Agent did not verify: the gateway timeout (docs/new-guide.md). Why: no hardware here",
		"Agent said it updated docs/plan.md; docs/plan.md is unchanged.",
	}
	if !slices.Equal(rc.CouldNotVerify, wantCNV) {
		t.Errorf("could not verify = %q", rc.CouldNotVerify)
	}
	if rc.Gate == nil || rc.Gate.Status != gen.DocGateStatusPass || rc.Gate.Message == "" {
		t.Errorf("gate = %+v; want pass: the gate has already run at the session's end", rc.Gate)
	}
	if rc.GitCheck == nil || !rc.GitCheck.Checked || !slices.Contains(rc.GitCheck.CommittedNotSaid, "notes/ideas.md") {
		t.Errorf("git check = %+v", rc.GitCheck)
	}

	// A later gate result (as-03) shows on the stored receipt; the newest row wins.
	led := env.Daemon.Files().Ledger()
	if err := led.Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO gate_results (repo_id, session_id, at, status, source_changed, docs_changed, impacted_docs)
			VALUES (?, ?, ?, 'warn', 1, 0, ?)`, env.Repo.ID().String(), session, time.Now().Add(time.Hour).UnixMilli(),
			`[{"doc_id":"d1","path":"docs/can-gateway.md","via_paths":["Sources/Gateway.swift"]}]`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	rc2 := receiptOf(t, env, session)
	if rc2.Gate == nil || rc2.Gate.Status != gen.DocGateStatusWarn || len(rc2.Gate.Docs) != 1 ||
		rc2.Gate.Docs[0].Path != "docs/can-gateway.md" || !strings.Contains(rc2.Gate.Docs[0].Reason, "Sources/Gateway.swift") ||
		!strings.Contains(rc2.Gate.Message, "docs/can-gateway.md") {
		t.Errorf("gate after a warn row = %+v", rc2.Gate)
	}
	if !slices.Equal(rc2.DocsCreated, rc.DocsCreated) || len(rc2.Submissions) != 1 {
		t.Errorf("stored receipt changed: %+v", rc2)
	}
	t.Run("StoredByAnOlderDaemon", func(t *testing.T) { olderReceipt(t, env) })
}

// A receipt stored by a daemon before as-02 still decodes and is completed; its impact is kept (as-02 a2). It shares
// the full session's daemon.
func olderReceipt(t *testing.T, env *daemontest.Env) {
	spool := filepath.Join(env.Config.DataDir, "spool")
	if err := os.WriteFile(filepath.Join(spool, "2026-11-25.jsonl"), []byte(spoolLines(env.Root, "sess-old", 1_700_300_000_000)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Daemon.IngestSpool(t.Context()); err != nil {
		t.Fatal(err)
	}
	// What ag-03 stored: no detection, no as-02 fields, an impact already worked out.
	old := `{"session_id":"sess-old","repo_id":"` + env.Repo.ID().String() + `","agent":"claude-code","started_at":"2023-11-17T22:13:20Z","live":false,` +
		`"files_read_count":1,"files_written_count":2,"files_read":["README.md"],"files_written":["src/main.go","notes.md"],` +
		`"docs_read":["README.md"],"docs_written":["notes.md"],"docs_to_update":["docs/kept.md"],"impact_checked":true}`
	if err := env.Daemon.Files().Ledger().Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`UPDATE agent_sessions SET receipt = ? WHERE id = 'sess-old'`, old)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	rc := receiptOf(t, env, "sess-old")
	if rc.Detection != gen.AgentDetectionHooked || !rc.ImpactChecked || !slices.Equal(rc.DocsToUpdate, []string{"docs/kept.md"}) {
		t.Fatalf("old receipt = %+v", rc)
	}
	if rc.Gate == nil || rc.Gate.Status != gen.DocGateStatusNotChecked {
		t.Fatalf("gate = %+v", rc.Gate)
	}
	// notes.md was created and edited (hooks), and is not on disk or in git: written and removed again, or never
	// committed with an unknown start. The heads are not real commits, so the hooks decide.
	if !slices.Equal(rc.DocsCreated, []string{"notes.md"}) {
		t.Fatalf("created = %v", rc.DocsCreated)
	}
}

// A session with no worktree whose report gives absolute paths inside the repository: a file it really changed gets
// no "is unchanged" line, and one it did not change still does (t-05 a1).
func TestReceiptAbsoluteReportPathNoWorktree(t *testing.T) {
	env := daemontest.OpenPlainAt(t, func(root string) {
		git(t, root, "init", "-q")
		git(t, root, "add", "-A")
		git(t, root, "commit", "-q", "-m", "start")
	})
	root := env.Root
	p := filepath.Join(root, "README.md")
	old, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(old, []byte("\nOne more line.\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	const session = "sess-abs"
	base := int64(1_700_400_000_000)
	ev := func(at int64, body string) string {
		return fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":%q,"cwd":%q,%s}}`+"\n", base+at, session, root, body)
	}
	lines := ev(0, `"hook_event_name":"SessionStart"`) +
		ev(1000, `"hook_event_name":"PostToolUse","tool_name":"Edit","path":`+q(p)+`,"change":"modified"`) +
		ev(9000, `"hook_event_name":"SessionEnd","reason":"exit"`)
	spool := filepath.Join(env.Config.DataDir, "spool")
	if err := os.MkdirAll(spool, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spool, "2026-11-28.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	reportSession(t, env, map[string]any{
		"repo_path": root, "session_id": session, "summary": "Edited the readme.", "_meta": map[string]any{"idempotency_key": "report-abs"},
		"docs_touched": []string{p, filepath.Join(root, "docs/plan.md")},
	})
	rc := receiptOf(t, env, session)
	want := []string{"Agent said it updated docs/plan.md; docs/plan.md is unchanged."}
	if !slices.Equal(rc.CouldNotVerify, want) {
		t.Errorf("could not verify = %q, want %q", rc.CouldNotVerify, want)
	}
}
