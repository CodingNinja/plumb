package integration

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
	"plumb.app/backend/internal/service/agents"
	"plumb.app/backend/internal/service/findings"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/service/proposals"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// asEnv is a real daemon over a small git repository whose README (an authoritative document) links five source
// files, with the ops a person's app and an agent's MCP tools call.
type asEnv struct {
	d      *daemon.Daemon
	cfg    daemon.Config
	cat    *kit.Catalogue
	root   string
	repoID string
	n      int
}

func openAS(t *testing.T) *asEnv {
	t.Helper()
	root := daemontest.PlainFolder(t)
	files := map[string]string{
		"README.md": "# Telemetry\n\nThe pipeline: [reader](src/a.go), [parser](src/b.go), [filter](src/c.go), " +
			"[encoder](src/d.go) and [writer](src/e.go).\n",
	}
	srcs := []string{"src/a.go", "src/b.go", "src/c.go", "src/d.go", "src/e.go"}
	for _, s := range srcs {
		files[s] = "package src\n"
	}
	for p, body := range files {
		ntWrite(t, root, p, body)
	}
	ntGit(t, root, "init", "-q", "-b", "main")
	ntGit(t, root, "add", ".")
	ntGit(t, root, "commit", "-q", "-m", "first")
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	storetest.NoErr(t, err, "Register")
	daemontest.WaitIdle(t, rt)
	var contribs []kit.Contribution
	for _, set := range [][]func() kit.Contribution{findings.Contributions(), knowledge.Contributions(), proposals.Contributions(), agents.Contributions()} {
		for _, f := range set {
			contribs = append(contribs, f())
		}
	}
	cat, err := kit.NewCatalogue(d, contribs...)
	storetest.NoErr(t, err, "NewCatalogue")
	return &asEnv{d: d, cfg: cfg, cat: cat, root: root, repoID: rt.ID().String()}
}

func (e *asEnv) call(t *testing.T, p gen.Principal, method string, params map[string]any, out any) {
	t.Helper()
	if spec, _ := gen.LookupOp(method); spec.Idempotent && params["_meta"] == nil {
		e.n++
		params["_meta"] = map[string]any{"idempotency_key": fmt.Sprintf("as-key-%d", e.n)}
	}
	raw, err := json.Marshal(params)
	storetest.NoErr(t, err, "marshal")
	res, err := e.cat.Ops()[method](t.Context(), &p, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	b, err := json.Marshal(res)
	storetest.NoErr(t, err, "marshal result")
	storetest.NoErr(t, json.Unmarshal(b, out), "unmarshal result")
}

// TestAgentSessionsHookedSessionEndsWithReceiptGateAndTodayItem drives the plumb-hook events of one agent session
// (start, get_context, edits of five code files behind the README, a new document, end) through the spool, then
// checks the receipt, the documentation gate and the Today card, and that marking the card reviewed removes it.
func TestAgentSessionsHookedSessionEndsWithReceiptGateAndTodayItem(t *testing.T) {
	e := openAS(t)
	head := strings.TrimSpace(gitOut(t, e.root, "rev-parse", "HEAD"))
	const session = "sess-int"
	now := e.d.Clock().Now().UnixMilli()
	ev := func(at int64, body string) string {
		return fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":%q,"cwd":%q,%s}}`+"\n", now-20_000+at, session, e.root, body)
	}
	tool := func(at int64, name, rel, change string) string {
		return ev(at, `"hook_event_name":"PostToolUse","tool_name":"`+name+`","path":`+q(filepath.Join(e.root, rel))+`,"change":"`+change+`"`)
	}
	lines := ev(0, `"hook_event_name":"SessionStart","head":"`+head+`"`) +
		ev(100, `"hook_event_name":"PostToolUse","tool_name":"mcp__plumb__get_context","change":"mcp"`)
	for i, s := range []string{"src/a.go", "src/b.go", "src/c.go", "src/d.go", "src/e.go"} {
		ntWrite(t, e.root, s, "package src\n\n// changed by the agent\n")
		lines += tool(int64(200+100*i), "Edit", s, "modified")
	}
	ntWrite(t, e.root, "docs/notes.md", "# Notes\n\nWhat the agent did.\n")
	lines += tool(1000, "Write", "docs/notes.md", "created")

	spool := filepath.Join(e.cfg.DataDir, "spool")
	storetest.NoErr(t, os.MkdirAll(spool, 0o700), "mkdir spool")
	file := filepath.Join(spool, "2026-11-28.jsonl")
	//plumblint:ignore repowrite a test writing its own t.TempDir() data folder
	storetest.NoErr(t, os.WriteFile(file, []byte(lines), 0o600), "spool")
	if _, err := e.d.IngestSpool(t.Context()); err != nil {
		t.Fatal(err)
	}

	owner, _ := server.LocalOwner("tester")
	sessions := func() gen.AgentSessionReceipt {
		res, err := e.d.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: e.root, SessionID: session})
		if err != nil || len(res.Sessions) != 1 {
			t.Fatalf("sessions = %v, %v", res, err)
		}
		return res.Sessions[0]
	}
	if rc := sessions(); !rc.Live {
		t.Fatalf("before SessionEnd the session is not live: %+v", rc)
	}
	var live gen.TodayListResult
	e.call(t, owner, gen.MethodTodayList, map[string]any{"repo_id": e.repoID, "section": "needs_you", "limit": 200}, &live)
	if len(receiptCards(live.Items)) != 0 {
		t.Fatalf("a session still going already has a Today card: %+v", live.Items)
	}

	//plumblint:ignore repowrite a test writing its own t.TempDir() data folder
	storetest.NoErr(t, os.WriteFile(file, []byte(lines+ev(5000, `"hook_event_name":"SessionEnd","reason":"exit","head":"`+head+`"`)), 0o600), "spool end")
	if _, err := e.d.IngestSpool(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n, err := e.d.GateEndedSessions(t.Context()); err != nil || n != 1 {
		t.Fatalf("GateEndedSessions = %d, %v; want the ended session judged", n, err)
	}

	rc := sessions()
	storetest.NoErr(t, rc.Validate(), "receipt")
	if rc.Live || rc.Detection != gen.AgentDetectionHooked || rc.Confidence != 1 || rc.DetectionReason == "" {
		t.Errorf("detection = live %v %q %v %q", rc.Live, rc.Detection, rc.Confidence, rc.DetectionReason)
	}
	if !slices.Equal(rc.DocsCreated, []string{"docs/notes.md"}) || len(rc.DocsUpdated) != 0 || len(rc.DocsDeleted) != 0 {
		t.Errorf("docs created %v updated %v deleted %v", rc.DocsCreated, rc.DocsUpdated, rc.DocsDeleted)
	}
	if rc.FilesWrittenCount != 6 || !rc.ConsultedContext {
		t.Errorf("files written %d, consulted context %v", rc.FilesWrittenCount, rc.ConsultedContext)
	}
	if rc.Gate == nil || rc.Gate.Status != gen.DocGateStatusWarn || len(rc.Gate.Docs) != 1 || rc.Gate.Docs[0].Path != "README.md" || rc.Gate.Message == "" {
		t.Fatalf("gate = %+v; want warn naming README.md", rc.Gate)
	}

	var needs gen.TodayListResult
	e.call(t, owner, gen.MethodTodayList, map[string]any{"repo_id": e.repoID, "section": "needs_you", "limit": 200}, &needs)
	cards := receiptCards(needs.Items)
	if len(cards) != 1 {
		t.Fatalf("Today has %d receipt cards, want 1: %+v", len(cards), needs.Items)
	}
	card := cards[0]
	storetest.NoErr(t, card.Validate(), "card")
	r := card.Receipt
	if r == nil || r.SessionID != session || r.DocsAdded != 1 || len(r.Entries) != 1 || r.Entries[0].Doc.Path != "docs/notes.md" || r.Entries[0].Change != gen.ReceiptChangeNew {
		t.Fatalf("card receipt = %+v", r)
	}
	if r.Gate == nil || r.Gate.Result != gen.GateResultWarn || r.Gate.Summary == "" || !strings.Contains(card.Title, "finished") {
		t.Errorf("card gate = %+v, title %q", r.Gate, card.Title)
	}

	var ack gen.JudgmentResult
	e.call(t, owner, gen.MethodTodayAck, map[string]any{"item_ids": []string{card.ItemID}, "mode": "session_reviewed"}, &ack)
	for _, section := range []string{"needs_you", "later", "resolved"} {
		var res gen.TodayListResult
		e.call(t, owner, gen.MethodTodayList, map[string]any{"repo_id": e.repoID, "section": section, "limit": 200}, &res)
		if got := receiptCards(res.Items); len(got) != 0 {
			t.Errorf("after marking it reviewed, %s still has the receipt card: %+v", section, got)
		}
	}
}

func receiptCards(items []gen.TodayItem) []gen.TodayItem {
	var out []gen.TodayItem
	for _, it := range items {
		if it.Kind == gen.TodayItemKindSessionReceipt {
			out = append(out, it)
		}
	}
	return out
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	storetest.NoErr(t, err, "git")
	return string(out)
}

func q(s string) string { return `"` + s + `"` }
