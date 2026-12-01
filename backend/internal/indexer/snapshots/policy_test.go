package snapshots

import (
	"context"
	"fmt"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/core/settings"
	engine "plumb.app/backend/internal/engines/snapshots"
	"plumb.app/backend/internal/store"
)

// commitTimes is an Index that only answers Commit, from a map; any other call panics (nil embedded interface),
// which proves the policy reads nothing else. Source is nil in these builders: no git process can run.
type commitTimes struct {
	Index
	at map[core.ObjectID]time.Time
}

func (c *commitTimes) Commit(_ context.Context, oid core.ObjectID) (store.StoredCommit, error) {
	t, ok := c.at[oid]
	if !ok {
		return store.StoredCommit{}, store.ErrNotFound
	}
	return store.StoredCommit{Commit: repo.Commit{OID: oid, CommittedAt: t}}, nil
}

func oidN(t *testing.T, n int) core.ObjectID {
	t.Helper()
	o, err := core.ParseObjectID(fmt.Sprintf("%040x", n+1))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// manyWorktrees is a repository with 300 linked worktrees: worktree i last committed i hours ago; the main
// checkout is at /r.
func manyWorktrees(t *testing.T, now time.Time) (*state, *commitTimes) {
	t.Helper()
	idx := &commitTimes{at: map[core.ObjectID]time.Time{}}
	st := &state{facts: repo.Facts{WorktreeRoot: "/r"}, worktrees: []repo.Worktree{{Path: "/r", Main: true, Head: oidN(t, 0)}}}
	idx.at[oidN(t, 0)] = now.Add(-400 * 24 * time.Hour)
	for i := 1; i <= 300; i++ {
		h := oidN(t, i)
		idx.at[h] = now.Add(-time.Duration(i) * time.Hour)
		st.worktrees = append(st.worktrees, repo.Worktree{Path: fmt.Sprintf("/wt/w%03d", i), Branch: fmt.Sprintf("refs/heads/b%03d", i), Head: h})
	}
	return st, idx
}

func TestPolicyWorktreesAtScale(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	st, idx := manyWorktrees(t, now)
	b := New(Deps{Index: idx, Clock: clock.Fixed(now)})
	ctx := context.Background()
	recent := &Policy{Worktrees: settings.WorktreesRecent, RecentDays: 14, RecentMax: 8, Pinned: []string{"w200"},
		OnDemand: true, Picks: []store.SnapshotKey{{Kind: store.SnapshotWorktree, Name: "/wt/w299"}}}
	in := b.includedWorktrees(ctx, st, recent)
	want := []string{"/r", "/wt/w200", "/wt/w299"}
	for i := 1; i <= 8; i++ {
		want = append(want, fmt.Sprintf("/wt/w%03d", i))
	}
	if len(in) != len(want) {
		t.Fatalf("recent: got %d worktrees %v, want %v", len(in), in, want)
	}
	for _, p := range want {
		if !in[p] {
			t.Errorf("recent: %s not included", p)
		}
	}
	// A live job in an old worktree makes it the most recent one.
	b.MarkActive("/wt/w250")
	if in = b.includedWorktrees(ctx, st, recent); !in["/wt/w250"] || in["/wt/w008"] {
		t.Errorf("after activity in w250: got %v", in)
	}
	// Never: picks are ignored.
	never := *recent
	never.OnDemand = false
	if in = b.includedWorktrees(ctx, st, &never); in["/wt/w299"] {
		t.Error("a pick was honoured with on demand off")
	}
	cases := []struct {
		mode string
		n    int
	}{{settings.WorktreesAll, 301}, {settings.WorktreesCurrent, 1}, {settings.WorktreesNone, 0}}
	for _, c := range cases {
		if got := len(b.includedWorktrees(ctx, st, &Policy{Worktrees: c.mode, RecentDays: 14, RecentMax: 8})); got != c.n {
			t.Errorf("%s: %d worktrees, want %d", c.mode, got, c.n)
		}
	}
}

func TestPolicyBranches(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	var cands []engine.Branch
	for i := 1; i <= 300; i++ {
		cands = append(cands, engine.Branch{Ref: fmt.Sprintf("refs/heads/b%03d", i), LastKnowledgeCommit: now.Add(-time.Duration(i) * 24 * time.Hour).Unix()})
	}
	cands[250].Pinned = true
	cands[100].LinkedWorktree = true
	sel := func(p *Policy) map[string]engine.Reason {
		out := map[string]engine.Reason{}
		for _, s := range selectBranches(p, cands, now.UnixMilli()) {
			out[s.Ref] = s.Reason
		}
		return out
	}
	got := sel(&Policy{Branches: settings.BranchesRecent, RecentDays: 30, RecentMax: 5})
	if len(got) != 7 || got["refs/heads/b251"] != engine.ReasonPinned || got["refs/heads/b101"] != engine.ReasonWorktree ||
		got["refs/heads/b005"] != engine.ReasonAuto || got["refs/heads/b006"] != "" {
		t.Errorf("recent 30 days, at most 5: %v", got)
	}
	if got = sel(&Policy{Branches: settings.BranchesRecent, RecentDays: 3, RecentMax: 8}); len(got) != 5 {
		t.Errorf("recent 3 days: %v", got)
	}
	if got = sel(&Policy{Branches: settings.BranchesDefault}); len(got) != 1 || got["refs/heads/b251"] == "" {
		t.Errorf("default only: %v", got)
	}
	if got = sel(&Policy{Branches: settings.BranchesAll}); len(got) != 300 {
		t.Errorf("all: %d", len(got))
	}
}

// The worktree cap and the history window at their defaults (fp-40a): 300 worktrees, 10 of them active in the last
// 7 days, give 8 eager worktrees plus the open checkout, and with 8 recent branches the eager set stays near 18.
func TestPolicyWorktreeCapAndHistoryDefaults(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	st, idx := manyWorktrees(t, now)
	for i := 1; i <= 300; i++ { // w001..w010 active within 7 days, the rest 8+ days ago
		ago := time.Duration(i) * time.Hour
		if i > 10 {
			ago = (8*24 + time.Duration(i)) * time.Hour
		}
		idx.at[oidN(t, i)] = now.Add(-ago)
	}
	p := PolicyFrom(settings.Map(settings.Resolve(settings.ScopeRepo)))
	if p.WorktreeDays != 7 || p.WorktreeMax != 8 {
		t.Fatalf("defaults: worktree cap %d days, %d most; want 7, 8", p.WorktreeDays, p.WorktreeMax)
	}
	in := New(Deps{Index: idx, Clock: clock.Fixed(now)}).includedWorktrees(context.Background(), st, p)
	if len(in) != 9 || !in["/r"] || !in["/wt/w008"] || in["/wt/w009"] {
		t.Errorf("got %d worktrees %v, want the open checkout and w001..w008", len(in), in)
	}
	var cands []engine.Branch
	for i := 1; i <= 300; i++ {
		cands = append(cands, engine.Branch{Ref: fmt.Sprintf("refs/heads/b%03d", i), LastKnowledgeCommit: now.Add(-time.Duration(i) * time.Hour).Unix()})
	}
	if eager := len(in) + len(selectBranches(p, cands, now.UnixMilli())) + 1; eager > 18 {
		t.Errorf("eager set %d snapshots, want at most 18", eager)
	}
	if w := HistoryWindowOf(settings.HistoryAuto, 2_171); !w.All {
		t.Errorf("auto, 2,171 commits: %+v, want all history", w)
	}
	if w := HistoryWindowOf(settings.HistoryAuto, 1_300_000); w != (HistoryWindow{Days: 365, MinCommits: 5_000, MaxCommits: 50_000}) {
		t.Errorf("auto, 1.3M commits: %+v, want 12 months clamped 5k-50k", w)
	}
	if w := HistoryWindowOf(settings.History6Mo, 1_300_000); w != (HistoryWindow{Days: 182}) {
		t.Errorf("6 months: %+v", w)
	}
}
