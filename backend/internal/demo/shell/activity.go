package shell

import (
	"context"
	"strconv"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// IndexActivity implements gen.ShellHandlers (b2-22): what each demo repository's index is doing, in the words the
// real daemon uses, derived from the demo's own index run (its progress sets how far the stages are) so the app's
// activity popover has something true to show: stages with counts and times, a few recent events, and the idle,
// paused and offline states.
func (h *handlers) IndexActivity(_ context.Context, _ *gen.Principal, p *gen.IndexActivityParams) (*gen.IndexActivityResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	res := &gen.IndexActivityResult{Repos: []gen.IndexActivityRepo{}, Meta: a.meta(p.RepoID)}
	if p.RepoID != "" {
		if _, err := a.repo(p.RepoID); err != nil {
			return nil, err
		}
	}
	for i := range a.w.Repos {
		if r := &a.w.Repos[i]; p.RepoID == "" || r.ID == p.RepoID {
			res.Repos = append(res.Repos, a.activity(r))
		}
	}
	return res, nil
}

func (a *Area) activity(r *world.Repo) gen.IndexActivityRepo {
	now := a.now()
	row := gen.IndexActivityRepo{
		RepoID: r.ID, Name: r.Name, State: gen.IndexRunStateIdle, LastIndexedAt: r.LastSnapshot.UTC(),
		Stages: []gen.IndexActivityStage{}, Events: []gen.IndexActivityEvent{},
	}
	ev := func(ago time.Duration, text string) {
		row.Events = append(row.Events, gen.IndexActivityEvent{At: now.Add(-ago), Text: text})
	}
	switch {
	case r.Access == world.AccessLost:
		row.State = gen.IndexRunStateOffline
		row.Reason = "Plumb can't find this folder. Check that it is still there and that its drive is connected."
		return row
	case a.isPaused(r.ID):
		row.State = gen.IndexRunStatePaused
		row.Reason = "Watching is paused, so new changes are not picked up. Resume it from the Plumb menu."
		ev(4*time.Minute, "Watching paused")
		return row
	}
	run := a.st.runs[r.ID]
	if run == nil {
		row.StartedAt, row.FinishedAt = now.Add(-9*time.Minute-40*time.Second), now.Add(-9*time.Minute)
		ev(9*time.Minute+40*time.Second, "Started indexing")
		ev(9*time.Minute, "Finished indexing")
		return row
	}
	row.State = gen.IndexRunStateIndexing
	row.Large = true
	f := float64(run.done) / float64(max(run.total, 1))
	row.StartedAt = now.Add(-time.Duration(40+f*200) * time.Second)
	stage := func(id, title, detail string, status gen.IndexStageStatus, done, total, count int64, unit string, took time.Duration) {
		s := gen.IndexActivityStage{ID: id, Title: title, Detail: detail, Status: status, Done: done, Total: total, Count: count, Unit: unit}
		if status != gen.IndexStageStatusWaiting {
			s.StartedAt = now.Add(-took)
		}
		if status == gen.IndexStageStatusRunning {
			s.MovedAt = now.Add(-time.Second)
		}
		if status == gen.IndexStageStatusDone {
			s.FinishedAt = s.StartedAt.Add(took / 2)
		}
		row.Stages = append(row.Stages, s)
	}
	branch := r.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	commits := int64(r.CommitCount)
	docs := int64(r.DocCount)
	switch {
	case f < 0.2:
		stage("history", "Reading history", "", gen.IndexStageStatusRunning, int64(f*5*float64(commits)), 0, 0, "commits", 8*time.Second)
		stage("files", "Read files", "", gen.IndexStageStatusWaiting, 0, 0, 0, "", 0)
		stage("documents", "Find documents", "", gen.IndexStageStatusWaiting, 0, 0, 0, "", 0)
		stage("checking", "Check "+branch, "claims, links, findings", gen.IndexStageStatusWaiting, 0, 0, 0, "", 0)
	case f < 0.6:
		stage("history", "Read history", "", gen.IndexStageStatusDone, 0, 0, commits, "commits", 30*time.Second)
		stage("files", "Reading files", "", gen.IndexStageStatusRunning, int64(f*float64(docs)*1.6), docs, 0, "files", 20*time.Second)
		stage("documents", "Find documents", "", gen.IndexStageStatusWaiting, 0, 0, 0, "", 0)
		stage("checking", "Check "+branch, "claims, links, findings", gen.IndexStageStatusWaiting, 0, 0, 0, "", 0)
	default:
		stage("history", "Read history", "", gen.IndexStageStatusDone, 0, 0, commits, "commits", 60*time.Second)
		stage("files", "Read files", "", gen.IndexStageStatusDone, 0, 0, docs, "files", 40*time.Second)
		stage("documents", "Found documents", "", gen.IndexStageStatusDone, 0, 0, docs, "documents", 25*time.Second)
		stage("checking", "Checking "+branch, "claims, links, findings", gen.IndexStageStatusRunning, 6, 14, 0, "checks", 15*time.Second)
		stage("others", "Other copies of the project", "", gen.IndexStageStatusWaiting, 0, 0, int64(len(r.Worktrees)+3), "", 0)
		ev(20*time.Second, "Documents are ready to read")
	}
	ev(2*time.Minute, "Started indexing")
	live := func(id, text string, ago time.Duration) {
		row.Events = append(row.Events, gen.IndexActivityEvent{ID: id, At: now.Add(-ago), Text: text, Live: true})
	}
	switch {
	case f < 0.2:
		live("history.progress", "Read "+strconv.FormatInt(int64(f*5*float64(commits)), 10)+" commits so far", 8*time.Second)
	case f < 0.6:
		live("files.progress", "Read "+strconv.FormatInt(int64(f*float64(docs)*1.6), 10)+" of "+strconv.FormatInt(docs, 10)+" files", 20*time.Second)
	default:
		live("checking.progress", "Checked 6 of 14 checks in "+branch, 15*time.Second)
	}
	if f >= 0.6 {
		ev(30*time.Second, "Skipped "+strconv.Itoa(len(r.Worktrees)+2)+" merged copies of the project")
	}
	return row
}
