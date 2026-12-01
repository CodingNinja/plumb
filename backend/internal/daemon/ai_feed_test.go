package daemon_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/protocol/gen"
	svcai "plumb.app/backend/internal/service/ai"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// TestAIFeedQueuesChangedDocs: once a cold index settles, each indexed document with prose gets one doc.summarize
// job, the newest ones their change explanation, the briefing gets its narrative queued, and a later pass over an unchanged index queues nothing more.
func TestAIFeedQueuesChangedDocs(t *testing.T) {
	passes := make(chan daemon.AIPass, 16)
	restore := daemon.SetAIFeedForTest(50*time.Millisecond, func(p daemon.AIPass) {
		select {
		case passes <- p:
		default:
		}
	})
	t.Cleanup(restore)
	env := daemontest.OpenPlain(t)
	deadline := time.After(daemontest.WaitDeadline)
	queued, briefing := 0, false
	for queued < len(daemontest.PlainDocs) || !briefing {
		select {
		case p := <-passes:
			queued += p.Summaries
			briefing = briefing || p.Briefing
		case <-deadline:
			t.Fatalf("index-time AI pass queued %d documents within %s, want %d", queued, daemontest.WaitDeadline, len(daemontest.PlainDocs))
		}
	}
	r := env.Daemon.AIRouter()
	// Queued: each document's summary once, and the briefing narrative (answer.cite for the repository). The
	// briefing's input changes while the findings settle, so a second narrative may follow the first; the newest
	// documents' change explanations and the candidate findings' adjudications (m89-01) may join. Nothing else.
	jobs, err := r.Store().Runnable(t.Context(), time.Now().Add(24*time.Hour), 200)
	if err != nil {
		t.Fatal(err)
	}
	perTask := map[intelligence.TaskID]int{}
	for _, j := range jobs {
		perTask[j.Input.Task]++
	}
	if perTask[intelligence.TaskDocSummarize] != len(daemontest.PlainDocs) || perTask[intelligence.TaskAnswerCite] < 1 {
		t.Fatalf("queued jobs by task = %v, want %d summaries and a briefing narrative", perTask, len(daemontest.PlainDocs))
	}
	for task := range perTask {
		switch task {
		case intelligence.TaskDocSummarize, intelligence.TaskAnswerCite, intelligence.TaskChangeExplain, intelligence.TaskDuplicateAdjudicate, intelligence.TaskContradictionCheck:
		default:
			t.Errorf("an index-time pass queued an unexpected %s job", task)
		}
	}
	if n, _, err := r.Store().QueueCounts(t.Context(), env.Repo.ID().String()); err != nil || n != len(jobs) {
		t.Errorf("QueueCounts = %d (%v), the queue holds %d", n, err, len(jobs))
	}
	bind, err := r.Store().SubjectResults(t.Context(), env.Repo.ID().String(), intelligence.Subject{Kind: "doc", ID: firstDocUID(t, env)})
	if err != nil || len(bind) != 1 || bind[0].Task != intelligence.TaskDocSummarize || bind[0].Route != intelligence.RouteQueued {
		t.Fatalf("subject binding: %+v %v", bind, err)
	}
}

func firstDocUID(t *testing.T, env *daemontest.Env) string {
	t.Helper()
	recs, _, err := env.Repo.Readers().Documents.Documents(t.Context(), store.Page{})
	if err != nil || len(recs) == 0 {
		t.Fatalf("documents: %v", err)
	}
	return recs[0].UID.String()
}

func aiOp(t *testing.T, env *daemontest.Env, method string, params any) (any, error) {
	t.Helper()
	raw, _ := json.Marshal(params)
	for _, f := range svcai.Contributions() {
		if op, ok := f().(kit.Op); ok && op.Method == method {
			call := &kit.Call{Method: method, Runtime: env.Daemon, Principal: &gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser}}
			return op.Handler(t.Context(), call, func(into any) error { return json.Unmarshal(raw, into) })
		}
	}
	t.Fatalf("no op %s", method)
	return nil, nil
}

// TestAIRequestBuildsInputsFromTheIndex: ai.request queues an interactive job whose evidence comes from the index
// (a document, a folder, a finding), and refuses a task that does not fit the subject.
func TestAIRequestBuildsInputsFromTheIndex(t *testing.T) {
	t.Cleanup(daemon.SetAIFeedForTest(time.Hour, nil)) // keep index-time work out of the way
	env := daemontest.OpenPlain(t)
	repoID := env.Repo.ID().String()
	r := env.Daemon.AIRouter()
	check := func(name string, params map[string]any, task intelligence.TaskID) {
		t.Helper()
		params["repo_id"] = repoID
		res, err := aiOp(t, env, gen.MethodAiRequest, params)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := res.(*gen.AIRequestResult)
		if got.Route != "queued" || got.JobID == "" {
			t.Fatalf("%s: %+v", name, got)
		}
		j, ok, err := r.Store().Job(t.Context(), got.JobID)
		if err != nil || !ok || j.Input.Task != task || len(j.Input.Evidence) == 0 || j.Priority != intelligence.PriorityInteractive {
			t.Fatalf("%s: job %+v %v", name, j, err)
		}
	}
	check("summary", map[string]any{"task": "doc.summarize", "subject": map[string]any{"kind": "doc", "id": firstDocUID(t, env)}}, intelligence.TaskDocSummarize)
	check("area", map[string]any{"task": "answer.cite", "subject": map[string]any{"kind": "area", "id": "docs"}}, intelligence.TaskAnswerCite)
	snap, err := kit.ResolveScope(t.Context(), env.Repo, gen.Scope{RepoID: repoID, Kind: gen.ScopeKindDefault})
	if err != nil {
		t.Fatal(err)
	}
	fr, _ := kit.As[store.FindingReader](env.Repo.Index())
	fs, _, err := fr.Findings(t.Context(), snap.Key, store.FindingFilter{}, store.Page{})
	if err != nil || len(fs) == 0 {
		t.Fatalf("the plain folder has no finding (%v)", err)
	}
	check("fix prompt", map[string]any{"task": "fix.prompt.draft", "subject": map[string]any{"kind": "finding", "id": fs[0].Fingerprint}}, intelligence.TaskFixPromptDraft)
	if _, err := aiOp(t, env, gen.MethodAiRequest, map[string]any{"repo_id": repoID, "task": "duplicate.adjudicate",
		"subject": map[string]any{"kind": "finding", "id": fs[0].Fingerprint}}); !errors.Is(err, gen.ErrInvalidParams) {
		t.Fatalf("a %s finding was sent to duplicate.adjudicate: %v", fs[0].Rule, err)
	}
	res, err := aiOp(t, env, gen.MethodAiRequest, map[string]any{"repo_id": repoID, "task": "answer.cite", "subject": map[string]any{"kind": "area", "id": "nowhere"}})
	if err != nil || res.(*gen.AIRequestResult).SkipReason != svcai.SkipNoInput {
		t.Fatalf("an empty folder: %+v %v", res, err)
	}
}
