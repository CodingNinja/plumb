package conformance

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/demo/shell"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
)

var recordShell = flag.Bool("record-shell", false, "rewrite testdata/demo_shell_transcripts from the scripts in demo_shell_test.go")

// TestDemoShellTranscripts replays testdata/demo_shell_transcripts against a demo host with the shell area alone:
// repos, Today, findings, judgments and their events, the timer's index.progress, agents and notifications, the
// repo_missing answer, idempotent replay and a topic no demo area serves.
func TestDemoShellTranscripts(t *testing.T) {
	runDemoTranscripts(t, "demo_shell_transcripts", func() []host.Area { return []host.Area{shell.New()} })
}

// A script is what -record-shell turns into a transcript: the sends and how long to wait, with the server's
// frames recorded as the expected answers. Review the recorded files (git diff) before committing them.
type script struct {
	name  string
	note  string
	demo  *demoOpen
	steps []scriptStep
}

type scriptStep struct {
	send  any   // a request map (id and jsonrpc are added)
	sleep int64 // ms to wait first
	recv  int   // frames to record after the send
	quiet int64 // ms of silence to assert after the recv
}

func shellScripts(w *world.World) []script {
	repo := func(name string) *world.Repo {
		r, ok := w.RepoByName(name)
		if !ok {
			panic("no repo " + name)
		}
		return r
	}
	tell, helm, edge := repo("telltale"), repo("helm-ios"), repo("edge-proxy")
	findingItems := func(repoID string, n int) []world.Item {
		var out []world.Item
		for i := range w.Items {
			if it := &w.Items[i]; it.RepoID == repoID && it.FindingID != "" && it.Section == world.SectionNeedsYou && len(out) < n {
				out = append(out, *it)
			}
		}
		return out
	}
	fi := findingItems(tell.ID, 3)
	scope := func(id string) map[string]any {
		return map[string]any{"repo_id": id, "kind": "default", "name": "main"}
	}
	key := func(k string) map[string]any { return map[string]any{"idempotency_key": k} }
	req := func(method string, params map[string]any) map[string]any {
		return map[string]any{"method": method, "params": params}
	}
	sub := func(topic string, params map[string]any) map[string]any {
		return map[string]any{"method": "subscribe", "params": map[string]any{"topic": topic, "params": params}}
	}
	timer := &demoOpen{EventsMS: 2000}
	return []script{
		{
			name: "repos_and_scopes", note: "repos.list shows every designed repo state; scopes.list lists main, the branch with its Not yet in main delta and the agent worktree; repos.summary counts the sidebar",
			steps: []scriptStep{
				{send: req("repos.list", map[string]any{}), recv: 1},
				{send: req("scopes.list", map[string]any{"repo_id": tell.ID}), recv: 1},
				{send: req("scopes.list", map[string]any{"repo_id": tell.ID, "query": "can"}), recv: 1},
				{send: req("repos.summary", map[string]any{"scope": scope(tell.ID)}), recv: 1},
			},
		},
		{
			name: "today_get_and_list", note: "today.get: headline, chips, quiet start; today.list pages NEEDS YOU with a cursor",
			steps: []scriptStep{
				{send: req("today.get", map[string]any{"repo_id": helm.ID}), recv: 1},
				{send: req("today.get", map[string]any{"repo_id": tell.ID}), recv: 1},
				{send: req("today.list", map[string]any{"repo_id": tell.ID, "section": "needs_you", "limit": 2}), recv: 1},
				{send: req("today.list", map[string]any{"repo_id": tell.ID, "section": "later", "limit": 1}), recv: 1},
				{send: req("findings.list", map[string]any{"scope": scope(tell.ID), "limit": 2, "severities": []string{"critical"}}), recv: 1},
				{send: req("findings.get", map[string]any{"finding_id": fi[0].FindingID}), recv: 1},
			},
		},
		{
			name: "triage_events", note: "findings.setState hides the item (today.item.removed.v1 judged) and updates the counts; judgments.undo brings it back with today.item.added.v1",
			steps: []scriptStep{
				{send: sub("today", map[string]any{"repo_id": tell.ID}), recv: 1},
				{send: req("findings.setState", map[string]any{"finding_ids": []string{fi[0].FindingID}, "state": "dismissed", "extent": "item", "_meta": key("k1")}), recv: 3},
				{send: req("findings.setState", map[string]any{"finding_ids": []string{fi[1].FindingID}, "state": "suspected", "extent": "item", "_meta": key("k2")}), recv: 2},
				{send: req("judgments.undo", map[string]any{"judgment_id": "jdg_" + "UNDO1", "_meta": key("k3")}), recv: 1},
			},
		},
		{
			name: "idempotent_replay", note: "the same idempotency key sent twice returns the identical result and applies once: no second removal event, one judgment",
			steps: []scriptStep{
				{send: sub("today", map[string]any{"repo_id": tell.ID}), recv: 1},
				{send: req("findings.setState", map[string]any{"finding_ids": []string{fi[2].FindingID}, "state": "historical", "extent": "item", "_meta": key("same")}), recv: 3},
				{send: req("findings.setState", map[string]any{"finding_ids": []string{fi[2].FindingID}, "state": "historical", "extent": "item", "_meta": key("same")}), recv: 1, quiet: 1000},
				{send: req("demo.reset", map[string]any{"_meta": key("reset-1")}), recv: 3},
				{send: req("demo.reset", map[string]any{"_meta": key("reset-1")}), recv: 1, quiet: 1000},
			},
		},
		{
			name: "index_progress", note: "index.progress: the snapshot lists the helm-ios run (28/44), the timer climbs it, then index.idle.v1",
			demo: timer,
			steps: []scriptStep{
				{send: sub("index.progress", map[string]any{}), recv: 1},
				{sleep: 1, recv: 0},
				{recv: 5},
			},
		},
		{
			name: "agents_and_notifications", note: "agents.activity: the live session grows, then ends; notifications: the digest at as_of, then real-time ones inside the caps",
			demo: timer,
			steps: []scriptStep{
				{send: sub("agents.activity", map[string]any{"repo_id": tell.ID}), recv: 1},
				{send: sub("notifications", map[string]any{}), recv: 1},
				{recv: 8},
			},
		},
		{
			name: "repo_missing", note: "edge-proxy lost access: reads of its snapshot work, ops that need the folder answer repo_missing; an unknown repo is not_found",
			steps: []scriptStep{
				{send: req("today.get", map[string]any{"repo_id": edge.ID}), recv: 1},
				{send: req("scopes.list", map[string]any{"repo_id": edge.ID}), recv: 1},
				{send: req("repos.reconcile", map[string]any{"repo_id": edge.ID, "_meta": key("r1")}), recv: 1},
				{send: req("repos.setWatching", map[string]any{"repo_id": "r_unknown", "paused": true, "_meta": key("r2")}), recv: 1},
			},
		},
		{
			name: "reconcile", note: "repos.reconcile returns a job id and an index.progress run starts at once (the timer is off: it stays at 0)",
			steps: []scriptStep{
				{send: sub("index.progress", map[string]any{"repo_id": tell.ID}), recv: 1},
				{send: req("repos.reconcile", map[string]any{"repo_id": tell.ID, "_meta": key("rc1")}), recv: 2},
			},
		},
		{
			name: "watching", note: "repos.setWatching flips the repo to paused and back: repo.updated.v1 on the repos topic",
			steps: []scriptStep{
				{send: sub("repos", map[string]any{}), recv: 1},
				{send: req("repos.setWatching", map[string]any{"repo_id": tell.ID, "paused": true, "_meta": key("w1")}), recv: 2},
				{send: req("repos.setWatching", map[string]any{"repo_id": tell.ID, "paused": false, "_meta": key("w2")}), recv: 2},
			},
		},
		{
			name: "unserved_topic", note: "documents.detail belongs to the reader area, which this host does not run: subscribing answers unavailable",
			steps: []scriptStep{
				{send: sub("documents.detail", map[string]any{"scope": scope(tell.ID), "doc_uid": fi[0].SubjectID}), recv: 1},
			},
		},
	}
}

const helloLine = `{"jsonrpc":"2.0","id":"1","method":"session.hello","params":{"client":{"name":"conformance","version":"1.0","platform":"test","build":"1"},"auth":{"kind":"peer"},"want":{"ops_version":"plumb.v1.0","features":["demo"]},"capabilities":["open_in_editor","render_mermaid","native_notifications"]}}`

// TestRecordDemoShell rewrites the transcripts (go test ./tests/conformance -run TestRecordDemoShell -record-shell).
func TestRecordDemoShell(t *testing.T) {
	if !*recordShell {
		t.Skip("run with -record-shell to rewrite testdata/demo_shell_transcripts")
	}
	w := hosttest.World(t)
	dir := filepath.Join("testdata", "demo_shell_transcripts")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, sc := range shellScripts(w) {
		t.Run(sc.name, func(t *testing.T) {
			var lines []string
			synctest.Test(t, func(t *testing.T) { lines = recordScript(t, w, &sc) })
			out := strings.Join(lines, "\n") + "\n"
			if err := os.WriteFile(filepath.Join(dir, sc.name+".jsonl"), []byte(out), 0o600); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func recordScript(t *testing.T, w *world.World, sc *script) []string {
	cfg := host.Config{World: w}
	var lines []string
	if sc.demo != nil {
		cfg.Events = time.Duration(sc.demo.EventsMS) * time.Millisecond
		d, err := json.Marshal(map[string]any{"demo": sc.demo})
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, string(d))
	}
	note, _ := json.Marshal(map[string]string{"note": sc.note})
	lines = append(lines, string(note))
	start := time.Now()
	h, err := host.New(&cfg, shell.New())
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); h.Run(ctx) }()
	base := hosttest.Session()
	srv := server.New(&server.Config{PeerCheck: func(net.Conn) error { return nil }, Session: h.SessionConfig(&base)})
	l := newPipeListener()
	go func() { _ = srv.Serve(l) }()
	cl := dial(t, l, []string{gen.Subprotocol})
	defer func() {
		_ = cl.c.CloseNow()
		_ = srv.Shutdown(t.Context())
		_ = l.Close()
		stop()
		<-done
		synctest.Wait()
	}()
	id := 0
	defer func() {
		if t.Failed() {
			for _, l := range lines {
				t.Log(l[:min(len(l), 220)])
			}
		}
	}()
	timed := sc.demo != nil
	record := func(n int, drain bool) {
		if drain {
			// Without the timer every frame is the answer to a write or an event of one: take what arrives.
			time.Sleep(5 * time.Millisecond)
			synctest.Wait()
			n = len(cl.frames)
		}
		for range n {
			r := cl.next(t, "record")
			if r.err != nil {
				t.Fatalf("connection ended: %v", r.err)
			}
			line := map[string]any{"recv": jsontext.Value(r.data)}
			if ms := time.Since(start).Milliseconds(); timed && ms > 0 {
				line["at_ms"] = ms
			}
			b, err := json.Marshal(line)
			if err != nil {
				t.Fatal(err)
			}
			lines = append(lines, string(b))
		}
	}
	sendLine := func(raw string) {
		lines = append(lines, `{"send":`+raw+`}`)
		cl.write(t, "send", websocket.MessageText, []byte(raw))
	}
	sendLine(helloLine)
	record(1, false)
	var undoTarget string
	for _, st := range sc.steps {
		if st.sleep > 0 {
			time.Sleep(time.Duration(st.sleep) * time.Millisecond)
			synctest.Wait()
		}
		if st.send != nil {
			id++
			m := st.send.(map[string]any)
			m["jsonrpc"], m["id"] = "2.0", strconv.Itoa(id+1)
			if p, ok := m["params"].(map[string]any); ok && m["method"] == "judgments.undo" {
				p["judgment_id"] = undoTarget
			}
			raw, err := json.Marshal(m, json.Deterministic(true))
			if err != nil {
				t.Fatal(err)
			}
			before := len(lines)
			sendLine(string(raw))
			record(st.recv, !timed)
			for _, l := range lines[before:] {
				if i := strings.Index(l, `"judgment_id":"jdg_`); i >= 0 && strings.Contains(l, `"recv"`) && undoTarget == "" {
					undoTarget = l[i+len(`"judgment_id":"`) : i+len(`"judgment_id":"`)+16]
				}
			}
		} else {
			record(st.recv, false)
		}
		if st.quiet > 0 {
			lines = append(lines, fmt.Sprintf(`{"silence_ms":%d}`, st.quiet))
			time.Sleep(time.Duration(st.quiet) * time.Millisecond)
			synctest.Wait()
			select {
			case r := <-cl.frames:
				t.Fatalf("unexpected frame during silence: %s", r.data)
			default:
			}
		}
	}
	return lines
}
