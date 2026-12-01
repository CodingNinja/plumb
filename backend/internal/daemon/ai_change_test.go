package daemon_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/protocol/gen"
	svcai "plumb.app/backend/internal/service/ai"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport"
)

// aiChangeRepo is a git repository whose one document was written in one commit and rewritten in the next.
func aiChangeRepo(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "repo")
	env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = repo, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "SYNC.md"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	git("init", "-q", "-b", "main")
	write("# Sync\n\nSync runs every 5 minutes. It is reliable.\n")
	git("add", ".")
	git("commit", "-q", "-m", "sync doc")
	write("# Sync\n\nSync runs on every event. It is reliable.\n\n## Retries\n\nA failed sync retries three times.\n")
	git("add", ".")
	git("commit", "-q", "-m", "sync on events")
	return repo
}

// TestAIFeedQueuesChangeExplain: a cold index of a repository whose document was rewritten queues an explanation
// of its latest commit (old and new sentences) and the briefing narrative, and ai.request explains a named commit on demand.
func TestAIFeedQueuesChangeExplain(t *testing.T) {
	passes := make(chan daemon.AIPass, 16)
	t.Cleanup(daemon.SetAIFeedForTest(50*time.Millisecond, func(p daemon.AIPass) {
		select {
		case passes <- p:
		default:
		}
	}))
	d := daemontest.OpenDaemon(t, daemontest.Config(t, testsupport.DataDir(t)))
	rt, err := d.Register(t.Context(), aiChangeRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	deadline := time.After(daemontest.WaitDeadline)
	for changes, briefing := 0, false; changes == 0 || !briefing; {
		select {
		case p := <-passes:
			changes += p.Changes
			briefing = briefing || p.Briefing
		case <-deadline:
			t.Fatalf("within %s: %d change explanations queued, briefing narrative queued %v", daemontest.WaitDeadline, changes, briefing)
		}
	}
	recs, _, err := rt.Readers().Documents.Documents(t.Context(), store.Page{})
	if err != nil || len(recs) != 1 {
		t.Fatalf("documents: %d %v", len(recs), err)
	}
	revs, _, err := rt.Readers().Documents.Revisions(t.Context(), recs[0].UID, store.Page{})
	if err != nil || len(revs) != 2 {
		t.Fatalf("revisions: %d %v", len(revs), err)
	}
	subject := intelligence.Subject{Kind: "change", ID: recs[0].UID.String() + "@" + revs[0].Commit.String()}
	bind, err := d.AIRouter().Store().SubjectResults(t.Context(), rt.ID().String(), subject)
	if err != nil || len(bind) != 1 || bind[0].Task != intelligence.TaskChangeExplain || bind[0].Route != intelligence.RouteQueued {
		t.Fatalf("change binding for %v: %+v %v", subject, bind, err)
	}

	brief, err := d.AIRouter().Store().SubjectResults(t.Context(), rt.ID().String(), intelligence.Subject{Kind: "briefing", ID: svcai.BriefingSubjectID})
	if err != nil || len(brief) != 1 || brief[0].Task != intelligence.TaskAnswerCite {
		t.Fatalf("briefing binding: %+v %v", brief, err)
	}

	// On demand: the newest commit dedupes into the queued job; the first commit is an addition (nothing to explain).
	env := &daemontest.Env{Daemon: d, Repo: rt}
	res, err := aiOp(t, env, "ai.request", map[string]any{"repo_id": rt.ID().String(), "task": "change.explain",
		"subject": map[string]string{"kind": "change", "id": subject.ID}})
	if err != nil || res.(*gen.AIRequestResult).Route != gen.AIRoute(intelligence.RouteQueued) {
		t.Fatalf("ai.request newest change: %+v %v", res, err)
	}
	res, err = aiOp(t, env, "ai.request", map[string]any{"repo_id": rt.ID().String(), "task": "change.explain",
		"subject": map[string]string{"kind": "change", "id": recs[0].UID.String() + "@" + revs[1].Commit.String()}})
	if err != nil || res.(*gen.AIRequestResult).SkipReason != "no_input" {
		t.Fatalf("ai.request first commit: %+v %v", res, err)
	}
	if _, err = aiOp(t, env, "ai.request", map[string]any{"repo_id": rt.ID().String(), "task": "change.explain",
		"subject": map[string]string{"kind": "change", "id": recs[0].UID.String()}}); err == nil {
		t.Fatal("a change without a commit should be invalid")
	}
	// Today on screen asks for the narrative at visible priority: it joins the queued job.
	res, err = aiOp(t, env, "ai.request", map[string]any{"repo_id": rt.ID().String(), "task": "answer.cite", "priority": "visible",
		"subject": map[string]string{"kind": "briefing", "id": svcai.BriefingSubjectID}})
	if r, _ := res.(*gen.AIRequestResult); err != nil || r.Route != gen.AIRoute(intelligence.RouteQueued) || r.JobID == "" {
		t.Fatalf("ai.request briefing: %+v %v", res, err)
	}
}
