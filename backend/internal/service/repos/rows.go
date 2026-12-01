package repos

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// catalogues remembers the catalogue of each runtime an op of this package ran in. A topic source is built with the
// runtime only (kit.Topic.Source), so it finds the registered SummaryCounters through the catalogue an op saw.
var (
	cataloguesMu sync.Mutex
	catalogues   = map[kit.Runtime]*kit.Catalogue{}
)

func bind(c *kit.Catalogue) {
	cataloguesMu.Lock()
	catalogues[c.Runtime()] = c
	cataloguesMu.Unlock()
}

// counters are the SummaryCounters registered for rt; none until an op of this package has run.
func counters(rt kit.Runtime) []kit.SummaryCounter {
	cataloguesMu.Lock()
	c := catalogues[rt]
	cataloguesMu.Unlock()
	if c == nil {
		return nil
	}
	return kit.All[kit.SummaryCounter](c)
}

// snapshots lists every stored snapshot of r that is not evicted. An index that cannot be read yet (an offline
// repository without one) has none.
func snapshots(ctx context.Context, r kit.Repo) ([]store.Snapshot, error) {
	all, err := allSnapshots(ctx, r)
	return slices.DeleteFunc(all, func(sn store.Snapshot) bool { return sn.State == store.SnapshotEvicted }), err
}

// allSnapshots lists every stored snapshot of r, evicted ones too (the lightweight rows of merged, clean worktrees
// among them, which only the scope menu lists).
func allSnapshots(ctx context.Context, r kit.Repo) ([]store.Snapshot, error) {
	var out []store.Snapshot
	page := store.Page{}.Normalize()
	for {
		snaps, next, err := r.Index().Snapshots(ctx, page)
		if err != nil {
			if r.Status().State == kit.StateOffline {
				return nil, nil
			}
			return nil, err
		}
		out = append(out, snaps...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// mergedWorktree reports whether sn is the lightweight row of a merged, clean worktree (indexer/snapshots
// skipWorktree): evicted, merged into the default branch, nothing of its own to index.
func mergedWorktree(sn *store.Snapshot) bool {
	return sn.State == store.SnapshotEvicted && sn.Key.Kind == store.SnapshotWorktree && sn.MergedIntoDefault
}

func defaultSnapshot(snaps []store.Snapshot) *store.Snapshot {
	for i := range snaps {
		if snaps[i].Default {
			return &snaps[i]
		}
	}
	return nil
}

// branchName is the short name of a ref ("refs/heads/main" and "origin/main" both give "main").
func branchName(ref string) string {
	ref = strings.TrimPrefix(ref, "refs/heads/")
	return strings.TrimPrefix(ref, "origin/")
}

// defaultBranch is the repository's default branch: the default snapshot's branch, else the default ref.
func defaultBranch(ctx context.Context, r kit.Repo, def *store.Snapshot) string {
	if def != nil && def.Key.Kind == store.SnapshotBranch {
		return branchName(def.Key.Name)
	}
	if rec, err := r.Index().Repository(ctx); err == nil {
		return branchName(rec.Facts.DefaultRef)
	}
	return ""
}

// rowOf is the repos.list row of r from its stored data and runtime status, and the facts its result _meta needs.
func rowOf(ctx context.Context, r kit.Repo, cs []kit.SummaryCounter) (row gen.RepoRow, info rowInfo, err error) {
	snaps, err := snapshots(ctx, r)
	if err != nil {
		return row, info, err
	}
	def := defaultSnapshot(snaps)
	st := r.Status()
	rec := r.Record()
	row = gen.RepoRow{
		RepoID: r.ID().String(), Name: rec.DisplayName, Health: gen.RepoHealthUnknown, State: repoState(&st, def),
		DefaultBranch: defaultBranch(ctx, r, def), LocalRoot: rec.RootPath, Confidential: rec.IsConfidential, NotComputed: []string{"needs_you_count"},
	}
	switch st.State {
	case kit.StateOffline:
		row.Health = gen.RepoHealthLostAccess
	case kit.StatePaused:
		row.Health = gen.RepoHealthPaused
	case kit.StateIndexing, kit.StateIdle, kit.StateFailed, kit.StateNeedsUpgrade, kit.StateNewerVersion:
	}
	row.LastIndexedAt = st.IndexedAt.UTC()
	if def != nil {
		info.generation, info.indexedAt = def.Generation, def.IndexedAt.UTC()
		if row.LastIndexedAt.IsZero() {
			row.LastIndexedAt = info.indexedAt
		}
	}
	info.stale = st.State == kit.StateIndexing || (def != nil && def.State != store.SnapshotReady)
	for _, c := range cs {
		if err := c.CountRow(ctx, r, &row); err != nil {
			return row, info, fmt.Errorf("%s: %w", c.Key(), err)
		}
	}
	return row, info, nil
}

// rowInfo is what a result's _meta takes from one row.
type rowInfo struct {
	generation int64
	indexedAt  time.Time
	stale      bool
}

// repoState maps the runtime status (and, when idle, the default snapshot) to the sidebar's state word.
func repoState(st *kit.Status, def *store.Snapshot) gen.RepoState {
	switch st.State {
	case kit.StateOffline:
		return gen.RepoStateMissing
	case kit.StatePaused:
		return gen.RepoStatePaused
	case kit.StateIndexing:
		return gen.RepoStateIndexing
	case kit.StateFailed:
		return gen.RepoStateStale
	case kit.StateNeedsUpgrade:
		return gen.RepoStateNeedsUpgrade
	case kit.StateNewerVersion:
		return gen.RepoStateNewerVersion
	case kit.StateIdle:
	}
	switch {
	case def == nil:
		return gen.RepoStateEmpty
	case def.State != store.SnapshotReady:
		return gen.RepoStateStale
	}
	return gen.RepoStateReady
}

func offline(r kit.Repo) error {
	if r.Status().State == kit.StateOffline {
		return fmt.Errorf("%w: %s is offline", kit.ErrRepoMissing, r.ID())
	}
	return nil
}

// allRepos lists every registered repository.
func allRepos(ctx context.Context, rt kit.Runtime) ([]kit.Repo, error) {
	var out []kit.Repo
	page := store.Page{}.Normalize()
	for {
		rs, next, err := rt.Repos(ctx, page)
		if err != nil {
			return nil, err
		}
		out = append(out, rs...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}
