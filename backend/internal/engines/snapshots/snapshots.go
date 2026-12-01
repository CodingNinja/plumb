package snapshots

import (
	"cmp"
	"slices"
)

const (
	msPerSecond = int64(1000)
	// AutoWindowMs is how far back a knowledge-touching commit makes a branch auto-tracked (14 days).
	AutoWindowMs = 14 * 24 * 60 * 60 * msPerSecond
	// MergedWindowMs is how long a merged branch stays "recently merged" (7 days).
	MergedWindowMs = 7 * 24 * 60 * 60 * msPerSecond
	// AutoCap is the most auto-tracked branches.
	AutoCap = 8
	// OverlayMaxPercent: a commit snapshot is full when more than this percent of files differ.
	OverlayMaxPercent = 30
	// CommitSnapshotCap is the LRU size of commit snapshots.
	CommitSnapshotCap = 5
	// CommitIdleMs evicts a commit snapshot unused for this long (1 hour).
	CommitIdleMs = 60 * 60 * msPerSecond
)

// Reason says why a branch is tracked.
type Reason string

// The reasons, in output priority order.
const (
	ReasonPinned         Reason = "pinned"
	ReasonWorktree       Reason = "worktree"
	ReasonRecentlyMerged Reason = "recently_merged"
	ReasonAuto           Reason = "auto"
)

// Branch is one candidate branch. Times are Unix seconds; zero means none.
type Branch struct {
	Ref                 string
	Tip                 string
	LastKnowledgeCommit int64
	Merged              bool
	MergedAt            int64
	LinkedWorktree      bool
	// WorktreeSkipped marks a branch whose only worktree is skipped (Worktree.Skipped): the branch is dropped with
	// it unless pinned. LinkedWorktree is then false.
	WorktreeSkipped bool
	Pinned          bool
}

// Worktree is one worktree as the planner sees it: what decides whether it is worth a snapshot.
type Worktree struct {
	Path   string
	Branch string // full ref name; "" when detached
	// Main marks the main checkout; Open marks the worktree the daemon was opened on. Neither is ever skipped.
	Main, Open bool
	// Merged: the worktree's HEAD is an ancestor of the default tip (the default tip itself counts).
	Merged bool
	// Clean: no tracked change (modified, staged, deleted, conflicted) and no untracked knowledge file.
	Clean bool
}

// Skipped reports whether the worktree gets no snapshot (PO decision 2026-11-27): its HEAD is merged into the
// default branch and it has nothing uncommitted, so it would only show an old copy of the default. The worktree is
// tracked again the moment it gets a commit that is not in the default branch, or an uncommitted change.
func (w Worktree) Skipped() bool { return !w.Main && !w.Open && w.Merged && w.Clean }

// Selection is one tracked branch and the reason it is tracked.
type Selection struct {
	Ref    string
	Reason Reason
}

// TrackedBranches picks the branches to snapshot at asOf (Unix ms).
//
// Pinned and linked-worktree branches are always tracked (reason pinned wins over worktree), except an unpinned
// branch whose only worktree is skipped, which is dropped. Other merged
// branches are tracked as recently merged while asOf-MergedAt <= 7 days, then retire. Other unmerged branches
// are auto-tracked when their last knowledge-touching commit is within 14 days before asOf (inclusive), newest
// first, at most 8. The result is ordered pinned, worktree, recently_merged, auto; each group newest first, ties by ref.
func TrackedBranches(branches []Branch, asOf int64) []Selection {
	type cand struct {
		ref  string
		time int64
	}
	var pinned, worktree, merged, auto []cand
	for _, b := range branches {
		switch {
		case b.Pinned:
			pinned = append(pinned, cand{b.Ref, b.LastKnowledgeCommit})
		case b.WorktreeSkipped:
			// its worktree is merged and clean: no snapshot for either
		case b.LinkedWorktree:
			worktree = append(worktree, cand{b.Ref, b.LastKnowledgeCommit})
		case b.Merged:
			if age := asOf - b.MergedAt*msPerSecond; age >= 0 && age <= MergedWindowMs {
				merged = append(merged, cand{b.Ref, b.MergedAt})
			}
		case b.LastKnowledgeCommit > 0:
			if age := asOf - b.LastKnowledgeCommit*msPerSecond; age >= 0 && age <= AutoWindowMs {
				auto = append(auto, cand{b.Ref, b.LastKnowledgeCommit})
			}
		}
	}
	order := func(a, b cand) int {
		if c := cmp.Compare(b.time, a.time); c != 0 {
			return c
		}
		return cmp.Compare(a.ref, b.ref)
	}
	for _, g := range [][]cand{pinned, worktree, merged, auto} {
		slices.SortFunc(g, order)
	}
	if len(auto) > AutoCap {
		auto = auto[:AutoCap]
	}
	out := make([]Selection, 0, len(pinned)+len(worktree)+len(merged)+len(auto))
	add := func(g []cand, r Reason) {
		for _, c := range g {
			out = append(out, Selection{Ref: c.ref, Reason: r})
		}
	}
	add(pinned, ReasonPinned)
	add(worktree, ReasonWorktree)
	add(merged, ReasonRecentlyMerged)
	add(auto, ReasonAuto)
	return out
}

// OverlayOrFull reports whether a commit snapshot must be a full copy: changed files exceed 30% of total.
// An empty tree (total <= 0) is a full copy, which costs nothing.
func OverlayOrFull(changed, total int) (full bool) {
	if total <= 0 {
		return true
	}
	return changed*100 > total*OverlayMaxPercent
}

// CommitSnapshot is a cached commit snapshot. LastUsedMs is Unix ms.
type CommitSnapshot struct {
	Key        string
	LastUsedMs int64
}

// EvictCommitSnapshots returns the keys to evict at now (Unix ms): every snapshot unused for more than 1 hour,
// then the least recently used of the rest until at most 5 remain. Eviction order is oldest first, ties by key.
func EvictCommitSnapshots(snaps []CommitSnapshot, now int64) []string {
	sorted := slices.Clone(snaps)
	slices.SortFunc(sorted, func(a, b CommitSnapshot) int {
		if c := cmp.Compare(a.LastUsedMs, b.LastUsedMs); c != 0 {
			return c
		}
		return cmp.Compare(a.Key, b.Key)
	})
	var evict []string
	var keep []CommitSnapshot
	for _, s := range sorted {
		if now-s.LastUsedMs > CommitIdleMs {
			evict = append(evict, s.Key)
		} else {
			keep = append(keep, s)
		}
	}
	for i := range len(keep) - CommitSnapshotCap {
		evict = append(evict, keep[i].Key)
	}
	return evict
}

// Kind is the snapshot kind of a Not-yet-in-main row.
type Kind string

// Row kinds.
const (
	KindBranch   Kind = "branch"
	KindWorktree Kind = "worktree"
)

// NotYetInMain is one row of the "Not yet in main" panel (§4.5.14). AgeSeconds is the age of the row's tip at
// the as-of time, so the most recent row has the smallest age. A recently merged branch has RecentlyMerged set.
type NotYetInMain struct {
	SnapshotKey    string
	Kind           Kind
	Ref            string
	WorktreePath   string
	AgentKind      string
	Ahead          int
	Behind         int
	AgeSeconds     int64
	Added          int
	Modified       int
	Missing        int
	RecentlyMerged bool
}

// Sort orders rows in place: open rows before recently merged, then most recent first (smallest age), then by
// ref, worktree path and snapshot key so the result is deterministic.
func Sort(rows []NotYetInMain) {
	slices.SortStableFunc(rows, func(a, b NotYetInMain) int {
		if a.RecentlyMerged != b.RecentlyMerged {
			if a.RecentlyMerged {
				return 1
			}
			return -1
		}
		return cmp.Or(
			cmp.Compare(a.AgeSeconds, b.AgeSeconds),
			cmp.Compare(a.Ref, b.Ref),
			cmp.Compare(a.WorktreePath, b.WorktreePath),
			cmp.Compare(a.SnapshotKey, b.SnapshotKey),
		)
	})
}
