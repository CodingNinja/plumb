package snapshots

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/core/settings"
	engine "plumb.app/backend/internal/engines/snapshots"
	"plumb.app/backend/internal/store"
)

// Policy is a repository's snapshot policy (design/plans/daemon-settings.md, option B of
// design/plans/indexing-scale.md): which worktrees and branches get a snapshot. It is the one place that decides;
// Sync asks for it at the start of every run, so a settings change applies at the next run.
type Policy struct {
	// Worktrees is settings.WorktreesAll, WorktreesRecent, WorktreesCurrent or WorktreesNone.
	Worktrees string
	// Branches is settings.BranchesAll, BranchesRecent or BranchesDefault.
	Branches string
	// RecentDays and RecentMax bound "recently active": activity within RecentDays, at most RecentMax of each kind.
	RecentDays, RecentMax int
	// WorktreeDays and WorktreeMax bound "recently active" worktrees (settings.IndexWorktreeDays, 7 and 8 by
	// default), so hundreds of agent worktrees never widen the eager set; zero falls back to RecentDays/RecentMax.
	WorktreeDays, WorktreeMax int
	// History is the index.history value (settings.HistoryAuto, History6Mo ... HistoryAll): how far back the history
	// walk goes (HistoryWindowOf).
	History string
	// Pinned names branches (a full ref or a short name) and worktrees (a path or a folder name) that are always
	// indexed.
	Pinned []string
	// OnDemand says a snapshot left out may be indexed when the user picks it (Picks); false means never.
	OnDemand bool
	// Picks are the snapshots the user picked in the Scope menu ("Index now"); honoured only when OnDemand.
	Picks []store.SnapshotKey
}

// PolicyFrom is the policy of a repository's resolved settings (core/settings).
func PolicyFrom(values map[string]any) *Policy {
	return &Policy{
		Worktrees: settings.String(values, settings.IndexWorktrees), Branches: settings.String(values, settings.IndexBranches),
		RecentDays: int(settings.Int(values, settings.IndexRecentDays)), RecentMax: int(settings.Int(values, settings.IndexRecentMax)),
		WorktreeDays: int(settings.Int(values, settings.IndexWorktreeDays)), WorktreeMax: int(settings.Int(values, settings.IndexWorktreeMax)),
		History: settings.String(values, settings.IndexHistory),
		Pinned:  settings.Strings(values, settings.IndexPinned), OnDemand: settings.String(values, settings.IndexOthers) != settings.OthersNever,
	}
}

func (p *Policy) picked(key store.SnapshotKey) bool {
	return p.OnDemand && slices.Contains(p.Picks, key)
}

func (p *Policy) pinnedBranch(ref string) bool {
	for _, e := range p.Pinned {
		if e == ref || "refs/heads/"+e == ref {
			return true
		}
	}
	return false
}

func (p *Policy) pinnedWorktree(path string) bool {
	for _, e := range p.Pinned {
		if e == path || (!strings.Contains(e, "/") && e == filepath.Base(path)) {
			return true
		}
	}
	return false
}

// worktreeCap is the window and the cap for recently active worktrees.
func (p *Policy) worktreeCap() (time.Duration, int) {
	days, most := p.WorktreeDays, p.WorktreeMax
	if days <= 0 {
		days = p.RecentDays
	}
	if most <= 0 {
		most = p.RecentMax
	}
	return time.Duration(max(days, 1)) * 24 * time.Hour, max(most, 1)
}

// MarkActive records activity in a worktree (a live job named it), so "recently active" counts it from now even
// when its HEAD commit is old: it is being edited.
func (b *Builder) MarkActive(worktree string) {
	if worktree == "" {
		return
	}
	b.activeMu.Lock()
	b.active[worktree] = b.clock.Now()
	b.activeMu.Unlock()
}

// includedWorktrees decides which worktrees get a snapshot under p: the open worktree (the one Plumb was opened on)
// unless the policy is none, pinned and picked ones always, then all, or the recently active ones newest first, at
// most WorktreeMax active within WorktreeDays. The answer costs one index lookup per worktree (its HEAD commit's time), never a git process.
func (b *Builder) includedWorktrees(ctx context.Context, st *state, p *Policy) map[string]bool {
	in := map[string]bool{}
	type cand struct {
		path string
		at   time.Time
	}
	var recent []cand
	now := b.clock.Now()
	window, most := p.worktreeCap()
	for _, wt := range st.worktrees {
		key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wt.Path}
		open := wt.Main || sameDir(wt.Path, st.facts.WorktreeRoot)
		switch {
		case p.pinnedWorktree(wt.Path) || p.picked(key):
			in[wt.Path] = true
		case p.Worktrees == settings.WorktreesNone:
		case open:
			in[wt.Path] = true
		case p.Worktrees == settings.WorktreesAll:
			in[wt.Path] = true
		case p.Worktrees == settings.WorktreesRecent:
			at := b.activityOf(ctx, wt)
			if at.IsZero() || now.Sub(at) <= window {
				recent = append(recent, cand{wt.Path, at})
			}
		}
	}
	// Newest first; a worktree whose HEAD commit is not indexed yet (zero time) comes after the known ones.
	slices.SortFunc(recent, func(a, c cand) int {
		if d := c.at.Compare(a.at); d != 0 {
			return d
		}
		return cmp.Compare(a.path, c.path)
	})
	for i, c := range recent {
		if i >= most {
			break
		}
		in[c.path] = true
	}
	return in
}

// activityOf is the latest of the worktree's HEAD commit time (from the index) and its last live job; zero when
// neither is known.
func (b *Builder) activityOf(ctx context.Context, wt repo.Worktree) time.Time {
	b.activeMu.Lock()
	at := b.active[wt.Path]
	b.activeMu.Unlock()
	if wt.Head.IsZero() {
		return at
	}
	sc, err := b.d.Index.Commit(ctx, wt.Head)
	switch {
	case err == nil:
		if sc.Commit.CommittedAt.After(at) {
			at = sc.Commit.CommittedAt
		}
	case !errors.Is(err, store.ErrNotFound):
		b.logger.WarnContext(ctx, "snapshots: worktree HEAD commit unreadable", "path", wt.Path, "error", err)
	}
	return at
}

// selectBranches is engines/snapshots.TrackedBranches under p: All tracks every branch; Default only the pinned
// and picked ones; Recent the spec's rule with the policy's window and cap (pinned, linked worktree, recently
// merged within 7 days, then knowledge commits within RecentDays, at most RecentMax).
func selectBranches(p *Policy, cands []engine.Branch, asOf int64) []engine.Selection {
	var out []engine.Selection
	switch p.Branches {
	case settings.BranchesAll:
		for _, c := range cands {
			out = append(out, engine.Selection{Ref: c.Ref, Reason: engine.ReasonAuto})
		}
		return out
	case settings.BranchesDefault:
		for _, c := range cands {
			if c.Pinned {
				out = append(out, engine.Selection{Ref: c.Ref, Reason: engine.ReasonPinned})
			}
		}
		return out
	}
	window := int64(max(p.RecentDays, 1)) * 24 * 60 * 60 * 1000
	var auto []engine.Branch
	var rest []engine.Branch
	for _, c := range cands {
		if !c.Pinned && !c.LinkedWorktree && !c.Merged && c.LastKnowledgeCommit > 0 {
			if age := asOf - c.LastKnowledgeCommit*1000; age >= 0 && age <= window {
				auto = append(auto, c)
			}
			continue
		}
		rest = append(rest, c)
	}
	// The engine orders and filters pinned, worktree and recently merged; auto is ours (window and cap).
	out = slices.DeleteFunc(engine.TrackedBranches(rest, asOf), func(s engine.Selection) bool { return s.Reason == engine.ReasonAuto })
	slices.SortFunc(auto, func(a, c engine.Branch) int {
		if d := cmp.Compare(c.LastKnowledgeCommit, a.LastKnowledgeCommit); d != 0 {
			return d
		}
		return cmp.Compare(a.Ref, c.Ref)
	})
	for i, c := range auto {
		if i >= max(p.RecentMax, 1) {
			break
		}
		out = append(out, engine.Selection{Ref: c.Ref, Reason: engine.ReasonAuto})
	}
	return out
}

// History windows of settings.IndexHistory under HistoryAuto (indexing-limits.md 4.1, decisions/fp-40a-indexing-limits.md
// question 1): all history up to AutoAllCommits, otherwise the last AutoDays clamped to AutoMinCommits-AutoMaxCommits.
const (
	AutoAllCommits = 20_000
	AutoDays       = 365
	AutoMinCommits = 5_000
	AutoMaxCommits = 50_000
)

// HistoryWindow is how far back the history walker goes. All means every commit. Otherwise the walk stops at the
// first commit older than Days, but never before MinCommits commits and never after MaxCommits (zero: no bound).
// The edge it reaches is fixed: later runs add new commits at the front and never drop old ones (question 4), and
// nothing deepens the window unless the person asks (question 2).
type HistoryWindow struct {
	All                    bool
	Days                   int
	MinCommits, MaxCommits int
}

// HistoryWindowOf resolves the index.history value for a default branch of commits commits (counted once, at the
// first index). Days values are a plain window; an unknown value is treated as automatic.
func HistoryWindowOf(value string, commits int) HistoryWindow {
	switch value {
	case settings.HistoryAll:
		return HistoryWindow{All: true}
	case settings.History6Mo, settings.History1Yr, settings.History2Yr:
		days, _ := strconv.Atoi(value)
		return HistoryWindow{Days: days}
	}
	if commits <= AutoAllCommits {
		return HistoryWindow{All: true}
	}
	return HistoryWindow{Days: AutoDays, MinCommits: AutoMinCommits, MaxCommits: AutoMaxCommits}
}
