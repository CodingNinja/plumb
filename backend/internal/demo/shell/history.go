package shell

import (
	"context"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/protocol/gen"
)

// historyStatus is the demo's history edge: a year back until the person asks for more, then all of it.
func (a *Area) historyStatus(repoID string) gen.HistoryStatusResult {
	asOf := a.w.Manifest.AsOf.UTC()
	if a.st.deepened[repoID] {
		return gen.HistoryStatusResult{Complete: true, Commits: 1200, Total: 1200, Setting: "all", Meta: a.meta(repoID)}
	}
	return gen.HistoryStatusResult{Since: asOf.AddDate(-1, 0, 0).Truncate(24 * time.Hour), Commits: 400, Total: 1200,
		Setting: "auto", Meta: a.meta(repoID)}
}

// HistoryStatus implements gen.ShellHandlers.
func (h *handlers) HistoryStatus(_ context.Context, _ *gen.Principal, p *gen.HistoryStatusParams) (*gen.HistoryStatusResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.readable(p.RepoID); err != nil {
		return nil, err
	}
	res := a.historyStatus(p.RepoID)
	return &res, nil
}

// HistoryDeepen implements gen.ShellHandlers: the demo reads all older history in one quick run.
func (h *handlers) HistoryDeepen(_ context.Context, _ *gen.Principal, p *gen.HistoryDeepenParams) (*gen.HistoryDeepenResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	if a.st.deepened[p.RepoID] {
		return &gen.HistoryDeepenResult{Status: a.historyStatus(p.RepoID)}, nil
	}
	if a.st.deepened == nil {
		a.st.deepened = map[string]bool{}
	}
	a.st.deepened[p.RepoID] = true
	a.st.jobs++
	job := "job_" + strings.TrimPrefix(r.ID, "r_") + "_" + strconv.Itoa(a.st.jobs)
	a.startRun(r, job, 0)
	return &gen.HistoryDeepenResult{Started: true, JobID: job, Status: a.historyStatus(p.RepoID)}, nil
}
