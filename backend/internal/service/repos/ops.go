package repos

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const version = "1"

// Contributions are the constructors service.Register takes: the ops and the three topics.
func Contributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler, lim kit.Limits) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h, Limits: lim}
		}
	}
	topic := func(t gen.Topic, src func(rt kit.Runtime) session.TopicSource) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Topic{Pack: kit.CorePack, Version: version, Topic: t, Source: src}
		}
	}
	return []func() kit.Contribution{
		op(gen.MethodReposList, listOp, kit.Limits{Default: 50, Max: 200}),
		op(gen.MethodReposSummary, summaryOp, kit.Limits{}),
		op(gen.MethodScopesList, scopesOp, kit.Limits{Default: 50, Max: 200}),
		op(gen.MethodReposUpgradeIndex, upgradeIndexOp, kit.Limits{}),
		op(gen.MethodReposSetWatching, setWatchingOp, kit.Limits{}),
		op(gen.MethodReposReconcile, reconcileOp, kit.Limits{}),
		op(gen.MethodReposAdd, addOp, kit.Limits{}),
		op(gen.MethodReposUpdate, updateOp, kit.Limits{}),
		op(gen.MethodIndexActivity, activityOp, kit.Limits{}),
		topic(gen.TopicRepos, reposTopic),
		topic(gen.TopicReposSummary, summaryTopic),
		topic(gen.TopicIndexProgress, progressTopic),
	}
}

func listOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	bind(call.Catalogue)
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	rs, next, err := call.Runtime.Repos(ctx, page)
	if err != nil {
		return nil, err
	}
	res, err := listResult(ctx, rs, counters(call.Runtime))
	if err != nil {
		return nil, err
	}
	res.NextCursor = call.Next(next)
	return res, nil
}

// listResult is the repos.list result for rs: one row each, and a _meta that sums the repositories' generations.
func listResult(ctx context.Context, rs []kit.Repo, cs []kit.SummaryCounter) (*gen.ReposListResult, error) {
	res := &gen.ReposListResult{Repos: make([]gen.RepoRow, 0, len(rs))}
	for _, r := range rs {
		row, info, err := rowOf(ctx, r, cs)
		if err != nil {
			return nil, err
		}
		res.Repos = append(res.Repos, row)
		res.Meta.Generation += info.generation
		res.Meta.Stale = res.Meta.Stale || info.stale
		if info.indexedAt.After(res.Meta.IndexedAt) {
			res.Meta.IndexedAt = info.indexedAt
		}
	}
	res.Meta.SnapshotID = "repos@" + strconv.FormatInt(res.Meta.Generation, 10)
	return res, nil
}

func summaryOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposSummaryParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	bind(call.Catalogue)
	r, err := call.Runtime.Repo(ctx, p.Scope.RepoID)
	if err != nil {
		return nil, err
	}
	return summarize(ctx, r, p.Scope, counters(call.Runtime))
}

// summarize is the repos.summary of r for scope: the document count of the scope's snapshot, the index footer from
// the runtime status, and what the registered counters add.
func summarize(ctx context.Context, r kit.Repo, scope gen.Scope, cs []kit.SummaryCounter) (*gen.ReposSummary, error) {
	snap, err := kit.ResolveScope(ctx, r, scope)
	if err != nil {
		return nil, err
	}
	docs, err := countDocuments(ctx, r, snap.Key)
	if err != nil {
		return nil, err
	}
	st := r.Status()
	s := &gen.ReposSummary{
		Scope: scope,
		Counts: gen.SidebarCounts{Documents: docs, NotComputed: []string{
			"today", "systems", "decisions", "ideas", "agent_context", "agents_live", "findings", "safe_to_archive",
			"conflicts", "agent_files",
		}},
		MenuBar:        gen.MenuBarStats{Documents: docs, NotComputed: []string{"awaiting_review", "broken_refs"}},
		LastIndexedAt:  snap.IndexedAt.UTC(),
		WatchingPaused: st.State == kit.StatePaused,
	}
	switch st.State {
	case kit.StateIndexing:
		s.Index = gen.IndexFooter{Activity: gen.IndexActivityIndexing, Done: st.Done, Total: st.Total}
	case kit.StatePaused:
		s.Index = gen.IndexFooter{Activity: gen.IndexActivityPaused}
	case kit.StateIdle, kit.StateOffline, kit.StateFailed:
		s.Index = gen.IndexFooter{Activity: gen.IndexActivityIdle}
	}
	if s.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	for _, c := range cs {
		if err := c.CountSummary(ctx, r, snap, s); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// countDocuments is the number of documents the snapshot holds.
func countDocuments(ctx context.Context, r kit.Repo, key store.SnapshotKey) (int64, error) {
	var n int64
	page := store.Page{}.Normalize()
	for {
		rows, next, err := r.Readers().Documents.SnapshotDocuments(ctx, key, page)
		if err != nil {
			return 0, err
		}
		n += int64(len(rows))
		if next == "" {
			return n, nil
		}
		page.Cursor = next
	}
}

func scopesOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ScopesListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	bind(call.Catalogue)
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	all, err := allSnapshots(ctx, r)
	if err != nil {
		return nil, err
	}
	snaps := slices.DeleteFunc(slices.Clone(all), func(sn store.Snapshot) bool { return sn.State == store.SnapshotEvicted })
	def := defaultSnapshot(snaps)
	div, err := r.Readers().Documents.DivergenceCounts(ctx)
	if err != nil {
		return nil, err
	}
	rec, err := r.Index().Repository(ctx)
	if err != nil {
		return nil, err
	}
	active := kit.ActiveRoot(r, &rec)
	id := r.ID().String()
	branch := defaultBranch(ctx, r, def)
	if branch == "" {
		branch = "main"
	}
	res := &gen.ScopesListResult{DefaultBranch: branch, Current: gen.Scope{RepoID: id, Kind: gen.ScopeKindDefault, Name: branch}}
	// Current is where the repository opens: the working copy, named by the branch it is on, when that is not the
	// default branch (fp-29a); on the default branch nothing changes.
	if cur, _, err := kit.OpenScope(ctx, r); err == nil && cur.Kind == gen.ScopeKindWorkingTree {
		res.Current = cur
	}
	var rows, merged []gen.ScopeRow
	for i := range all {
		// A merged, clean worktree is not indexed; it is listed, after the others, as "merged" so it does not vanish.
		if sn := &all[i]; mergedWorktree(sn) {
			if sc := kit.ScopeOf(id, sn, active); sc.Kind == gen.ScopeKindWorktree {
				row := scopeRow(sc, filepath.Base(sc.Name), sn, nil)
				row.State = gen.ScopeRowStateMerged
				merged = append(merged, row)
			}
		}
	}
	for i := range snaps {
		sn := &snaps[i]
		sc := kit.ScopeOf(id, sn, active)
		d := divergence(div, sn.Key)
		switch sc.Kind {
		case gen.ScopeKindDefault:
			sc.Name = branch
			rows = append(rows, scopeRow(sc, branch, sn, nil))
		case gen.ScopeKindBranch:
			rows = append(rows, deriving(r, sn, scopeRow(sc, sc.Name, sn, notInMain(d, sn.MergedIntoDefault))))
		case gen.ScopeKindWorktree:
			rows = append(rows, deriving(r, sn, scopeRow(sc, filepath.Base(sc.Name), sn, notInMain(d, false))))
		case gen.ScopeKindWorkingTree:
			res.WorkingTreeDirty = int64(d.Added + d.Modified + d.Missing)
		case gen.ScopeKindCommit:
		}
	}
	slices.SortFunc(merged, func(a, b gen.ScopeRow) int { return strings.Compare(a.Label, b.Label) })
	rows = append(rows, merged...)
	rows = append(rows, notIndexedRows(ctx, call.Runtime, r, all, branch)...)
	if q := strings.ToLower(strings.TrimSpace(p.Query)); q != "" {
		rows = slices.DeleteFunc(rows, func(row gen.ScopeRow) bool {
			return !strings.Contains(strings.ToLower(row.Label), q) && (row.HeadCommit == "" || !strings.HasPrefix(row.HeadCommit, q))
		})
	}
	res.Scopes, res.NextCursor, err = slicePage(call, rows, page)
	if err != nil {
		return nil, err
	}
	if def != nil {
		res.Meta, err = kit.MetaOf(ctx, r, def)
	} else {
		st := r.Status()
		res.Meta = kit.ResultMeta(&rec, &store.Snapshot{}, &st)
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

func divergence(all []store.SnapshotDivergence, key store.SnapshotKey) store.SnapshotDivergence {
	for _, d := range all {
		if d.Key == key {
			return d
		}
	}
	return store.SnapshotDivergence{}
}

// deriving marks a row whose snapshot is still waiting for its background derive (ix-02): the menu shows
// "Indexing…" until its findings are there.
func deriving(r kit.Repo, sn *store.Snapshot, row gen.ScopeRow) gen.ScopeRow {
	if kit.SnapshotDeriving(r, sn.Key) {
		row.State = gen.ScopeRowStateIndexing
	}
	return row
}

func scopeRow(sc gen.Scope, label string, sn *store.Snapshot, nim *gen.NotInMain) gen.ScopeRow {
	row := gen.ScopeRow{Scope: sc, Label: label, NotInMain: nim, UpdatedAt: sn.IndexedAt.UTC()}
	if !sn.Tip.IsZero() {
		row.HeadCommit = sn.Tip.String()
	}
	return row
}

// notInMain is the "+N docs" of a scope that differs from the default: its documents that are added, modified or
// missing. Conflicts and findings need the engines. A scope that does not differ, or a branch that is merged, has
// none (a worktree with uncommitted documents differs even when its branch is merged).
func notInMain(d store.SnapshotDivergence, merged bool) *gen.NotInMain {
	n := d.Added + d.Modified + d.Missing
	if n == 0 || merged {
		return nil
	}
	return &gen.NotInMain{Docs: int64(n), NotComputed: []string{"conflicts", "findings"}}
}

// slicePage is the page of rows that starts at the page's offset cursor and the client cursor of the next page.
func slicePage(call *kit.Call, rows []gen.ScopeRow, page store.Page) ([]gen.ScopeRow, string, error) {
	start := 0
	if page.Cursor != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(string(page.Cursor), "o"))
		if err != nil || !strings.HasPrefix(string(page.Cursor), "o") || n < 0 || n > len(rows) {
			return nil, "", store.ErrInvalidCursor
		}
		start = n
	}
	end := min(start+page.Limit, len(rows))
	var next store.Cursor
	if end < len(rows) {
		next = store.Cursor("o" + strconv.Itoa(end))
	}
	return slices.Clone(rows[start:end]), call.Next(next), nil
}

func setWatchingOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposSetWatchingParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	bind(call.Catalogue)
	var targets []kit.Repo
	if p.RepoID != "" {
		r, err := call.Runtime.Repo(ctx, p.RepoID)
		if err != nil {
			return nil, err
		}
		if err := offline(r); err != nil {
			return nil, err
		}
		targets = []kit.Repo{r}
	} else {
		all, err := allRepos(ctx, call.Runtime)
		if err != nil {
			return nil, err
		}
		targets = slices.DeleteFunc(all, func(r kit.Repo) bool { return r.Status().State == kit.StateOffline })
	}
	res := &gen.WatchingResult{Paused: p.Paused, RepoIds: make([]string, 0, len(targets))}
	var errs []error
	cs := counters(call.Runtime)
	for _, r := range targets {
		if err := r.SetWatching(ctx, p.Paused); err != nil {
			errs = append(errs, err)
			continue
		}
		res.RepoIds = append(res.RepoIds, r.ID().String())
		if row, _, err := rowOf(ctx, r, cs); err == nil {
			call.Runtime.Events().Publish(ctx, kit.Event{
				Topic: gen.TopicRepos, Key: r.ID().String(), Kind: gen.EventKindRepoUpdatedV1, Data: &row,
			})
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return res, nil
}

func reconcileOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposReconcileParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	bind(call.Catalogue)
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	if err := offline(r); err != nil {
		return nil, err
	}
	if p.Kind == gen.ReconcileKindFast {
		if c, ok := kit.As[fastChecker](call.Runtime); ok {
			job, err := c.CheckNow(ctx, p.RepoID)
			if err != nil {
				return nil, err
			}
			return &gen.ReconcileResult{JobID: job}, nil
		}
	}
	job, err := r.Reconcile(ctx)
	if err != nil {
		return nil, err
	}
	return &gen.ReconcileResult{JobID: job}, nil
}

// fastChecker is the runtime's fast reconcile (Check for changes now); without it a fast reconcile runs deep.
type fastChecker interface {
	CheckNow(ctx context.Context, repoID string) (jobID string, err error)
}

// indexUpgrader is a repository that can rebuild its saved results after the user agreed (repos.upgradeIndex).
type indexUpgrader interface {
	UpgradeIndex(ctx context.Context) (jobID string, err error)
}

func upgradeIndexOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposUpgradeIndexParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	bind(call.Catalogue)
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	u, ok := kit.As[indexUpgrader](r)
	if !ok {
		return nil, gen.NewApplicationError(gen.PlumbCodeConflict, "error.index_no_upgrade_needed",
			"this project's results are up to date", false, nil)
	}
	job, err := u.UpgradeIndex(ctx)
	if err != nil {
		return nil, err
	}
	return &gen.IndexUpgradeResult{JobID: job}, nil
}
