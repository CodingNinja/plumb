package daemon

import (
	"context"
	"strconv"
	"time"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// historyRungs are the windows history.deepen steps through, in days; past the last one is all history.
var historyRungs = []int{182, 365, 730}

// HistoryEdge says how far back history has been read and how far the repository's runtime is reading now
// (service/history reaches it with kit.As).
func (rt *RepoRuntime) HistoryEdge(ctx context.Context) (since time.Time, complete bool, commits, total int, setting string, running, paused, known bool, err error) {
	st := rt.Status()
	running = st.State == kit.StateIndexing
	paused = st.State == kit.StatePaused || st.State == kit.StateOffline
	p := rt.pipeline()
	if p == nil {
		return
	}
	e, ok, err := p.HistoryEdge(ctx)
	if err != nil || !ok {
		return
	}
	return e.Date, e.Complete, e.Commits, e.Total, e.Setting, running, paused, true, nil
}

// DeepenHistory widens the how-much-history setting so the next run reads older history, and starts that run.
// started is false when the history asked for is already read or already being read.
func (rt *RepoRuntime) DeepenHistory(ctx context.Context, to gen.HistoryDeepenTo, value string) (started bool, jobID string, err error) {
	since, complete, _, _, _, _, _, known, err := rt.HistoryEdge(ctx)
	if err != nil {
		return false, "", err
	}
	if complete {
		return false, "", nil
	}
	now := rt.d.clk.Now()
	target := cs.HistoryAll
	if to != gen.HistoryDeepenToAll {
		days := 0
		if to == gen.HistoryDeepenToDate {
			t, perr := time.Parse("2006-01-02", value)
			if perr != nil {
				return false, "", gen.NewApplicationError(gen.PlumbCodeInvalidParams, "error.history_bad_date",
					"the date should look like 2024-01-31", false, nil)
			}
			days = int(now.Sub(t).Hours()/24) + 1
		} else if known && !since.IsZero() {
			days = int(now.Sub(since).Hours()/24) + 1
		}
		for _, r := range historyRungs {
			if r >= days && (to == gen.HistoryDeepenToDate || r > days) {
				target = strconv.Itoa(r)
				break
			}
		}
	}
	if cur, _ := rt.values()[cs.IndexHistory].(string); cur == target {
		return false, "", nil // already asked for; the run reading it shows in the status
	}
	out, err := rt.d.UpdateSettings(ctx, cs.ScopeRepo, rt.id.String(), []cs.Change{{Key: cs.IndexHistory, Value: target}}, "")
	if err != nil {
		return false, "", err
	}
	return true, out.JobID, nil
}
