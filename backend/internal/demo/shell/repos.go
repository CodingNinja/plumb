package shell

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

const dayLen = 24 * time.Hour

// meta is the _meta of a read of repoID ("" for all repositories).
func (a *Area) meta(repoID string) gen.ResultMeta {
	if m, ok := a.h.Meta(repoID); ok {
		return m
	}
	id := "all"
	if repoID != "" {
		id = strings.TrimPrefix(repoID, "r_")
	}
	return gen.ResultMeta{SnapshotID: "snap_" + id + "_1", Generation: 1, IndexedAt: a.w.Manifest.AsOf.UTC()}
}

// quietNow is the repo's quiet-start position on the demo clock: the world's day on the world's as_of, one more
// per elapsed day. ended is true once the seven days are over.
func (a *Area) quietNow(r *world.Repo) (day int, ended bool) {
	q := r.QuietStart
	if q == nil {
		return 0, true
	}
	if q.Over {
		return q.Of, true
	}
	day = q.Day + int(a.now().Sub(a.w.Manifest.AsOf)/dayLen)
	return min(day, q.Of), day > q.Of
}

func (a *Area) needsYou(repoID string) int {
	n := 0
	for i := range a.st.items {
		it := &a.st.items[i]
		if it.hide == "" && it.Section == world.SectionNeedsYou && (repoID == "" || it.RepoID == repoID) {
			n++
		}
	}
	return n
}

func (a *Area) held(repoID string) int {
	n := 0
	for i := range a.st.items {
		it := &a.st.items[i]
		if it.hide == "" && it.Section == world.SectionLater && (repoID == "" || it.RepoID == repoID) {
			n++
		}
	}
	return n
}

func (a *Area) isPaused(repoID string) bool { return a.st.pausedAll || a.st.paused[repoID] }

func (a *Area) health(r *world.Repo) gen.RepoHealth {
	if r.Access == world.AccessLost {
		return gen.RepoHealthLostAccess
	}
	if a.isPaused(r.ID) {
		return gen.RepoHealthPaused
	}
	n := a.needsYou(r.ID)
	switch r.Menu.State {
	case world.MenuNeedsYou:
		if n > 0 {
			return gen.RepoHealthNeedsYou
		}
	case world.MenuDrifting:
		if n > 0 {
			return gen.RepoHealthDrifting
		}
	}
	return gen.RepoHealthCalm
}

func (a *Area) repoState(r *world.Repo) gen.RepoState {
	switch {
	case r.Access == world.AccessLost:
		return gen.RepoStateMissing
	case a.isPaused(r.ID):
		return gen.RepoStatePaused
	case a.st.runs[r.ID] != nil:
		return gen.RepoStateIndexing
	case r.IndexState == world.IndexEmpty:
		return gen.RepoStateEmpty
	case r.IndexState == world.IndexStale || r.ResultsStale:
		return gen.RepoStateStale
	}
	return gen.RepoStateReady
}

func (a *Area) quietStart(r *world.Repo) *gen.QuietStart {
	q := r.QuietStart
	if q == nil {
		return nil
	}
	day, ended := a.quietNow(r)
	if q.Over && !q.Dismissable {
		return nil // long over and announced: nothing to show
	}
	return &gen.QuietStart{
		RepoID: r.ID, RepoName: r.Name, Day: int64(day), Days: int64(q.Of), HeldCount: int64(a.held(r.ID)),
		Ended: ended, DailyLimit: 5,
	}
}

func (a *Area) liveSession(repoID string) *gen.LiveSessionRef {
	var best *gen.AgentSession
	for _, s := range a.st.live {
		if s.Live && s.RepoID == repoID && (best == nil || s.SessionID < best.SessionID) {
			best = s
		}
	}
	if best == nil {
		return nil
	}
	return &gen.LiveSessionRef{SessionID: best.SessionID, Agent: best.Agent, DocsTouched: best.DocsTouched}
}

func (a *Area) repoRow(r *world.Repo) gen.RepoRow {
	row := gen.RepoRow{
		RepoID: r.ID, Name: r.Name, Health: a.health(r), State: a.repoState(r), NeedsYouCount: int64(a.needsYou(r.ID)),
		LiveSession: a.liveSession(r.ID), QuietStart: a.quietStart(r), DefaultBranch: r.DefaultBranch,
		LocalRoot: "~/code/" + r.Name, LastIndexedAt: r.LastSnapshot.UTC(),
	}
	if name := a.settingsState().names[r.ID]; name != "" {
		row.Name = name
	}
	if m, ok := a.h.Meta(r.ID); ok {
		row.LastIndexedAt = m.IndexedAt
	}
	if top := a.topItem(r.ID); top != nil {
		row.TopItem = &gen.TodayItemRef{ItemID: top.ID, Kind: itemKind(top.Kind), Title: top.Title}
	}
	return row
}

func (a *Area) topItem(repoID string) *itemRec {
	for i := range a.st.items {
		it := &a.st.items[i]
		if it.hide == "" && it.Section == world.SectionNeedsYou && it.RepoID == repoID {
			return it
		}
	}
	return nil
}

// ReposList implements gen.ShellHandlers.
func (h *handlers) ReposList(_ context.Context, _ *gen.Principal, p *gen.ReposListParams) (*gen.ReposListResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	res := a.reposSnapshot()
	start, limit, err := pageOf(p.Cursor, p.Limit, len(res.Repos))
	if err != nil {
		return nil, err
	}
	end := min(start+limit, len(res.Repos))
	if end < len(res.Repos) {
		res.NextCursor = strconv.Itoa(end)
	}
	res.Repos = res.Repos[start:end]
	return res, nil
}

func (a *Area) reposSnapshot() *gen.ReposListResult {
	rows := make([]gen.RepoRow, 0, len(a.w.Repos))
	for i := range a.w.Repos {
		if a.st.settings != nil && a.st.settings.removed[a.w.Repos[i].ID] {
			continue // repos.remove (settings.go)
		}
		rows = append(rows, a.repoRow(&a.w.Repos[i]))
	}
	return &gen.ReposListResult{Repos: rows, Meta: a.meta("")}
}

// pageOf reads an offset cursor and a limit (0 means the default).
func pageOf(cursor string, limit int64, total int) (start, n int, err error) {
	n = defaultPage
	if limit > 0 {
		n = int(min(limit, maxPage))
	}
	if cursor == "" {
		return 0, n, nil
	}
	start, err = strconv.Atoi(cursor)
	if err != nil || start < 0 || start > total {
		return 0, 0, invalidParams("bad cursor")
	}
	return start, n, nil
}

func (a *Area) brokenRefs(repoID string) int64 {
	n := int64(0)
	for i := range a.w.Links {
		l := &a.w.Links[i]
		if l.RepoID != repoID {
			continue
		}
		switch l.Status {
		case world.LinkOK, world.LinkExternal, world.LinkOutsideRepo, world.LinkNotCheckedOut:
		default:
			n++
		}
	}
	return n
}

func (a *Area) openFindings(repoID string) (n int64) {
	for _, id := range a.sorted[repoID] {
		f := &a.w.Findings[a.findings[id]]
		if st := a.findingState(f).State; st == world.StateSuspected || st == world.StateConfirmed {
			n++
		}
	}
	return n
}

// agentProblems is the Agents badge: the confirmed findings in the instructions and agent categories, the ones the
// Agents page lists under "needs a look" (suspected ones are only "possible" there). The state already leaves out a
// check turned off in Settings, so the badge and the page agree, as the real service's counter does.
func (a *Area) agentProblems(repoID string) (n int64) {
	for _, id := range a.sorted[repoID] {
		f := &a.w.Findings[a.findings[id]]
		if c := category(f.Category); (c == gen.FindingCategoryInstructions || c == gen.FindingCategoryAgent) && a.findingState(f).State == world.StateConfirmed {
			n++
		}
	}
	return n
}

// ReposSummary implements gen.ShellHandlers.
func (h *handlers) ReposSummary(_ context.Context, _ *gen.Principal, p *gen.ReposSummaryParams) (*gen.ReposSummary, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.Scope.RepoID != "" {
		if _, err := a.repo(p.Scope.RepoID); err != nil {
			return nil, err
		}
	}
	return a.summary(p.Scope), nil
}

func (a *Area) summary(scope gen.Scope) *gen.ReposSummary {
	s := &gen.ReposSummary{
		Scope: scope, WatchingPaused: a.st.pausedAll || (scope.RepoID != "" && a.st.paused[scope.RepoID]),
		CompanionConnected: true, CompanionName: a.companion(), Meta: a.meta(scope.RepoID),
	}
	var done, total int64
	running, pausedAny := false, false
	for i := range a.w.Repos {
		r := &a.w.Repos[i]
		if scope.RepoID != "" && r.ID != scope.RepoID {
			continue
		}
		c := &s.Counts
		c.Today += int64(a.needsYou(r.ID))
		c.Findings += a.openFindings(r.ID)
		c.AgentContext += a.agentProblems(r.ID)
		c.AgentsLive += liveCount(a.liveSession(r.ID))
		for j := range a.w.Docs {
			d := &a.w.Docs[j]
			if d.RepoID != r.ID || d.Deleted || !docInScope(d, r, &scope) {
				continue
			}
			c.Documents++
			switch d.Intent.Value {
			case "architecture":
				c.Systems++
			case "decision":
				c.Decisions++
			case "design_proposal", "research":
				c.Ideas++
			case "agent_instructions":
				c.AgentFiles++
			}
		}
		for j := range a.st.items {
			it := &a.st.items[j]
			if it.RepoID == r.ID && it.hide == "" && it.Section != world.SectionResolved &&
				(it.Kind == world.ItemConflict || it.Kind == world.ItemInstructionConflict) {
				c.Conflicts++
			}
		}
		for _, id := range a.sorted[r.ID] {
			f := &a.w.Findings[a.findings[id]]
			if f.Rule == "lifecycle.temporary_never_finalised@1" && (a.findingState(f).State == world.StateSuspected || a.findingState(f).State == world.StateConfirmed) {
				c.SafeToArchive++
			}
		}
		s.MenuBar.Documents += int64(r.DocCount)
		s.MenuBar.AwaitingReview += int64(a.needsYou(r.ID))
		s.MenuBar.BrokenRefs += a.brokenRefs(r.ID)
		if run := a.st.runs[r.ID]; run != nil {
			running, done, total = true, done+int64(run.done), total+int64(run.total)
		}
		pausedAny = pausedAny || a.isPaused(r.ID)
		if at := r.LastSnapshot.UTC(); at.After(s.LastIndexedAt) {
			s.LastIndexedAt = at
		}
	}
	switch {
	case running:
		s.Index = gen.IndexFooter{Activity: gen.IndexActivityIndexing, Done: done, Total: total}
	case pausedAny:
		s.Index = gen.IndexFooter{Activity: gen.IndexActivityPaused}
	default:
		s.Index = gen.IndexFooter{Activity: gen.IndexActivityIdle}
	}
	return s
}

func liveCount(l *gen.LiveSessionRef) int64 {
	if l == nil {
		return 0
	}
	return 1
}

// docInScope: a branch or worktree scope shows the default-branch documents and its own.
func docInScope(d *world.Doc, r *world.Repo, scope *gen.Scope) bool {
	switch scope.Kind {
	case gen.ScopeKindBranch, gen.ScopeKindWorktree:
		return d.Branch == "" || d.Branch == r.DefaultBranch || d.Branch == scope.Name
	case gen.ScopeKindDefault, gen.ScopeKindCommit, gen.ScopeKindWorkingTree:
	}
	return d.Branch == "" || d.Branch == r.DefaultBranch
}

func (a *Area) companion() string {
	for i := range a.w.Items {
		if d := a.w.Items[i].FromDevice; d != "" {
			return d
		}
	}
	return ""
}

// ReposSetWatching implements gen.ShellHandlers.
func (h *handlers) ReposSetWatching(_ context.Context, _ *gen.Principal, p *gen.ReposSetWatchingParams) (*gen.WatchingResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	var ids []string
	if p.RepoID != "" {
		r, err := a.readable(p.RepoID)
		if err != nil {
			return nil, err
		}
		ids = []string{r.ID}
		a.st.paused[r.ID] = p.Paused
	} else {
		a.st.pausedAll = p.Paused
		if !p.Paused {
			clear(a.st.paused)
		}
		for i := range a.w.Repos {
			if a.w.Repos[i].Access != world.AccessLost {
				ids = append(ids, a.w.Repos[i].ID)
			}
		}
	}
	a.publishRepos(ids...)
	return &gen.WatchingResult{Paused: p.Paused, RepoIds: ids}, nil
}

// ReposReconcile implements gen.ShellHandlers.
func (h *handlers) ReposReconcile(_ context.Context, _ *gen.Principal, p *gen.ReposReconcileParams) (*gen.ReconcileResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	a.st.jobs++
	job := "job_" + strings.TrimPrefix(r.ID, "r_") + "_" + strconv.Itoa(a.st.jobs)
	a.startRun(r, job, 0)
	return &gen.ReconcileResult{JobID: job}, nil
}

// ReposUpgradeIndex implements gen.ShellHandlers. The demo's saved results are always current, so a rebuild is
// the same quick run as a reconcile (the Mac app's rebuild flow is covered by the fixture backend).
func (h *handlers) ReposUpgradeIndex(_ context.Context, _ *gen.Principal, p *gen.ReposUpgradeIndexParams) (*gen.IndexUpgradeResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	a.st.jobs++
	job := "job_" + strings.TrimPrefix(r.ID, "r_") + "_" + strconv.Itoa(a.st.jobs)
	a.startRun(r, job, 0)
	return &gen.IndexUpgradeResult{JobID: job}, nil
}

// ScopesList implements gen.ShellHandlers.
func (h *handlers) ScopesList(_ context.Context, _ *gen.Principal, p *gen.ScopesListParams) (*gen.ScopesListResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	dirty := 0
	for i := range r.Worktrees {
		dirty += len(r.Worktrees[i].DirtyDocs)
	}
	rows := a.scopeRows(r)
	if q := strings.ToLower(strings.TrimSpace(p.Query)); q != "" {
		rows = slices.DeleteFunc(rows, func(row gen.ScopeRow) bool {
			return !strings.Contains(strings.ToLower(row.Label), q) && (row.HeadCommit == "" || !strings.HasPrefix(row.HeadCommit, q))
		})
	}
	start, limit, err := pageOf(p.Cursor, p.Limit, len(rows))
	if err != nil {
		return nil, err
	}
	end := min(start+limit, len(rows))
	branch := cmpOr(r.DefaultBranch, "main")
	res := &gen.ScopesListResult{
		Current: gen.Scope{RepoID: r.ID, Kind: gen.ScopeKindDefault, Name: branch}, DefaultBranch: branch,
		WorkingTreeDirty: int64(dirty), Scopes: rows[start:end], Meta: a.meta(r.ID),
	}
	if end < len(rows) {
		res.NextCursor = strconv.Itoa(end)
	}
	return res, nil
}

func (a *Area) agentOnBranch(repoID, branch string) string {
	for _, s := range a.st.live {
		if s.Live && s.RepoID == repoID && s.Branch == branch {
			return s.Agent
		}
	}
	return ""
}

func (a *Area) scopeRows(r *world.Repo) []gen.ScopeRow {
	var rows []gen.ScopeRow
	for _, b := range r.Branches {
		kind := gen.ScopeKindBranch
		if b.Default {
			kind = gen.ScopeKindDefault
		}
		row := gen.ScopeRow{Scope: gen.Scope{RepoID: r.ID, Kind: kind, Name: b.Name}, Label: b.Name, HeadCommit: b.Head, Agent: a.agentOnBranch(r.ID, b.Name)}
		if !b.Default && !b.Merged {
			row.NotInMain = a.notInMain(r, b.Name, b.NewDocs, nil)
		}
		rows = append(rows, row)
	}
	for _, w := range r.Worktrees {
		rows = append(rows, gen.ScopeRow{
			Scope: gen.Scope{RepoID: r.ID, Kind: gen.ScopeKindWorktree, Name: w.Name}, Label: w.Name, HeadCommit: w.Head,
			Agent: a.agentOnBranch(r.ID, w.Branch), NotInMain: a.notInMain(r, w.Branch, len(w.DirtyDocs), w.DirtyDocs),
		})
	}
	for _, tag := range r.Tags {
		rows = append(rows, gen.ScopeRow{Scope: gen.Scope{RepoID: r.ID, Kind: gen.ScopeKindCommit, Name: tag}, Label: tag})
	}
	return rows
}

// notInMain counts what a branch or worktree has that main does not: its new documents, the conflicts and the
// open findings on them.
func (a *Area) notInMain(r *world.Repo, branch string, docs int, paths []string) *gen.NotInMain {
	n := &gen.NotInMain{Docs: int64(docs)}
	onBranch := map[string]bool{}
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		if d.RepoID == r.ID && (d.Branch == branch || slices.Contains(paths, d.Path)) {
			onBranch[d.ID] = true
		}
	}
	for i := range a.st.items {
		it := &a.st.items[i]
		if onBranch[it.SubjectID] && it.hide == "" && it.Section != world.SectionResolved &&
			(it.Kind == world.ItemConflict || it.Kind == world.ItemInstructionConflict) {
			n.Conflicts++
		}
	}
	for id := range onBranch {
		for _, fid := range a.docFind[id] {
			if st := a.findingState(&a.w.Findings[a.findings[fid]]).State; st == world.StateSuspected || st == world.StateConfirmed {
				n.Findings++
			}
		}
	}
	return n
}

func cmpOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
