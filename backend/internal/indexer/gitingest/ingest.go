package gitingest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/indexer/pathfilter"
	"plumb.app/backend/internal/store"
)

// Deps are what an Ingester needs besides the repository, its Source and its writer.
type Deps struct {
	// VolumeKind and WatchMode are stored on the repository row; the caller decides them (no watcher calls here).
	VolumeKind repo.VolumeKind
	WatchMode  repo.WatchMode
	// Clock stamps snapshots; nil means clock.System.
	Clock clock.Clock
	// Logger may be nil.
	Logger *slog.Logger
	// Reader is optional. With it, a new Ingester over an index that was already filled continues from the stored
	// refs and default snapshot instead of walking the whole history again. Without it, an Ingester remembers what
	// its own earlier runs wrote. Reader is also what lets a new Ingester notice that a repository was unshallowed
	// since the index was written (the stored row says shallow); without it only an Ingester that already completed
	// a run can tell, so long-lived callers over an existing index must set it.
	Reader store.IndexReader
	// Filter, when set, gives the files the repository's settings leave out (pathfilter) at the start of every
	// Ingest: they get no row in the default snapshot. Nil leaves out nothing.
	Filter func() *pathfilter.Filter
	// Window, when set, decides how far back the cold history walk goes (indexing-limits.md 4.1), given the commit
	// count (-1 when the source cannot count). Nil means all history.
	Window func(ctx context.Context, commits int) Window
	// Edge, when set, keeps the edge of history between runs (index meta). Nil keeps it in memory only.
	Edge EdgeStore
}

// Counters say how much work an Ingester has done.
type Counters struct {
	// HistoryWalks is the number of history walks started (calls of Source.Commits for ingest).
	HistoryWalks int64
	// CommitsWritten is the number of commits handed to the writer.
	CommitsWritten int64
}

// Ingester ingests one repository's git topology. Ingest, SnapshotAtCommit, RecordCheckpoint and UpdateRootPath
// are serialised: the index lane is one writer (S31) and indexing work is serialisable (S26).
type Ingester struct {
	id     repo.RepoID
	src    repo.Source
	w      store.IndexWriter
	deps   Deps
	clock  clock.Clock
	logger *slog.Logger

	walks, written atomic.Int64

	mu sync.Mutex
	// refs are the refs of the last successful Ingest (name to oid); nil before the first one.
	refs map[string]core.ObjectID
	// defaultKey, defaultPaths describe the default snapshot the last Ingest wrote.
	defaultKey   *store.SnapshotKey
	defaultPaths map[core.RepoPath]struct{}
	// shallowSeen says the last successful Ingest recorded its shallow state; wasShallow and boundary are that
	// state (boundary is the content of the git dir's shallow file, "" when not shallow).
	shallowSeen, wasShallow bool
	boundary                string
	// tipKey, tip name the default snapshot IngestTip wrote ahead of the history walk (tip zero: none pending); the
	// walk then skips that commit and Ingest does not write the snapshot again while the tip is unchanged.
	tipKey store.SnapshotKey
	tip    core.ObjectID
	// onCommits is IngestBatched's callback for the run in progress (nil otherwise); committed counts this run's commits.
	onCommits func(ctx context.Context, committed int) error
	committed int
	// edge is the edge of history last loaded or saved; lim, walked and reached belong to the walk in progress
	// (walk.go): lim is its stop condition (nil: none), walked counts the commits it has seen written (plus the
	// ones earlier walks wrote), and reached holds the oldest commit of each pass.
	edge    *Edge
	lim     *limit
	walked  int
	reached map[string]*reach
	pass    string
}

// New returns an Ingester for repository id.
func New(id repo.RepoID, src repo.Source, w store.IndexWriter, deps Deps) *Ingester {
	clk := deps.Clock
	if clk == nil {
		clk = clock.System{}
	}
	logger := deps.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Ingester{id: id, src: src, w: w, deps: deps, clock: clk, logger: logger}
}

// Counters returns the work done so far.
func (g *Ingester) Counters() Counters {
	return Counters{HistoryWalks: g.walks.Load(), CommitsWritten: g.written.Load()}
}

// Ingest brings the index up to date with the repository: facts, worktrees, history, refs and the default
// snapshot. It is safe to run again at any time, and to run again after an interruption.
func (g *Ingester) Ingest(ctx context.Context) error { return g.IngestBatched(ctx, nil) }

// IngestBatched is Ingest that calls onCommits (when not nil) after each unit of commits the history walk writes,
// with the number of commits this run has written so far, so a caller can publish the history as it streams in
// (newest first: the default branch's first-parent line, then the rest). An error from onCommits stops the run.
func (g *Ingester) IngestBatched(ctx context.Context, onCommits func(ctx context.Context, committed int) error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.onCommits, g.committed = onCommits, 0
	defer func() { g.onCommits = nil }()

	facts, err := g.src.Facts(ctx)
	if err != nil {
		return fmt.Errorf("gitingest: facts: %w", err)
	}
	rewalk, boundary := g.historyChanged(ctx, &facts)
	// While a cold re-walk is pending the row keeps saying "shallow": the real facts (and so the sticky was_shallow
	// flip) are written only after the walk succeeded, so a failed run is detected as an unshallow again on retry,
	// also by a fresh Ingester that has no memory of it.
	early := facts
	if rewalk {
		early.Shallow = true
	}
	if err := g.upsertRepository(ctx, &early); err != nil {
		return err
	}
	if facts.CommonDir == "" {
		return nil // a plain folder has no git topology
	}
	wts, err := g.src.Worktrees(ctx)
	if err != nil {
		return fmt.Errorf("gitingest: worktrees: %w", err)
	}
	if err := g.w.Update(ctx, func(tx store.IndexTx) error { return tx.ReplaceWorktrees(wts) }); err != nil {
		return fmt.Errorf("gitingest: worktrees: %w", err)
	}

	refs, err := collect(g.src.Refs(ctx))
	if err != nil {
		return fmt.Errorf("gitingest: refs: %w", err)
	}
	oldRefs, err := g.knownRefs(ctx)
	if err != nil {
		return err
	}
	if err := g.walkHistory(ctx, &facts, refs, oldRefs, rewalk); err != nil {
		return err
	}
	if rewalk {
		if err := g.upsertRepository(ctx, &facts); err != nil {
			return err
		}
	}
	g.shallowSeen, g.wasShallow, g.boundary = true, facts.Shallow, boundary
	if err := g.writeRefs(ctx, refs, oldRefs); err != nil {
		return err
	}
	if name, tip, ok := defaultTip(facts.DefaultRef, wts, refs); ok && !g.tip.IsZero() && g.tip == tip &&
		g.tipKey == (store.SnapshotKey{Kind: store.SnapshotBranch, Name: name}) {
		g.tip = core.ObjectID{} // IngestTip wrote this very snapshot
		return nil
	}
	g.tip = core.ObjectID{}
	return g.writeDefaultSnapshot(ctx, &facts, wts, refs)
}

// IngestTip is the first step of a cold ingest (scale rule: the history walk is a P3 backfill and never delays the
// first publish): the repository row, the worktrees, the default tip's commit and the default snapshot, without
// walking the history. It does nothing (false) when the index already holds refs (an incremental run walks only
// what is new), for a plain folder, or when there is no default ref. Ingest must follow it: it walks the history
// (skipping the tip commit) and writes the refs; until then the index has the default snapshot but not the commits
// behind its tip.
func (g *Ingester) IngestTip(ctx context.Context) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	facts, err := g.src.Facts(ctx)
	if err != nil {
		return false, fmt.Errorf("gitingest: facts: %w", err)
	}
	if facts.CommonDir == "" {
		return false, nil
	}
	oldRefs, err := g.knownRefs(ctx)
	if err != nil || len(oldRefs) > 0 {
		return false, err
	}
	rewalk, _ := g.historyChanged(ctx, &facts)
	early := facts
	early.Shallow = early.Shallow || rewalk // as Ingest: the real facts are written once the walk succeeded
	if err := g.upsertRepository(ctx, &early); err != nil {
		return false, err
	}
	wts, err := g.src.Worktrees(ctx)
	if err != nil {
		return false, fmt.Errorf("gitingest: worktrees: %w", err)
	}
	if err := g.w.Update(ctx, func(tx store.IndexTx) error { return tx.ReplaceWorktrees(wts) }); err != nil {
		return false, fmt.Errorf("gitingest: worktrees: %w", err)
	}
	refs, err := collect(g.src.Refs(ctx))
	if err != nil {
		return false, fmt.Errorf("gitingest: refs: %w", err)
	}
	name, tip, ok := defaultTip(facts.DefaultRef, wts, refs)
	if !ok {
		return false, nil
	}
	if err := g.putCommits(ctx, repo.Range{Tips: []core.ObjectID{tip}, MaxCount: 1}, nil); err != nil {
		return false, err
	}
	if err := g.writeDefaultSnapshot(ctx, &facts, wts, refs); err != nil {
		return false, err
	}
	g.tipKey, g.tip = store.SnapshotKey{Kind: store.SnapshotBranch, Name: name}, tip
	return true, nil
}

// knownRefs returns the refs of the last successful run: from memory, else from the reader, else none.
func (g *Ingester) knownRefs(ctx context.Context) (map[string]core.ObjectID, error) {
	if g.refs != nil {
		return g.refs, nil
	}
	out := map[string]core.ObjectID{}
	if g.deps.Reader == nil {
		return out, nil
	}
	var cur store.Cursor
	for {
		page, next, err := g.deps.Reader.Refs(ctx, store.Page{Cursor: cur, Limit: store.IndexUnitRows})
		if err != nil {
			return nil, fmt.Errorf("gitingest: stored refs: %w", err)
		}
		for _, r := range page {
			out[r.Name] = r.OID
		}
		if next == "" {
			return out, nil
		}
		cur = next
	}
}

func (g *Ingester) upsertRepository(ctx context.Context, facts *repo.Facts) error {
	if err := g.w.Update(ctx, func(tx store.IndexTx) error {
		return tx.UpsertRepository(*facts, g.deps.VolumeKind, g.deps.WatchMode)
	}); err != nil {
		return fmt.Errorf("gitingest: repository: %w", err)
	}
	return nil
}

// historyChanged says whether the shallow boundary moved since the last run (unshallowed, deepened or shortened), in
// which case the history behind the old boundary was never walked and an incremental walk with the old tips
// excluded would miss it. It also returns the current boundary. The previous state comes from memory, else from the
// stored repository row (which can only tell shallow from not shallow). It must run before the row is upserted.
func (g *Ingester) historyChanged(ctx context.Context, facts *repo.Facts) (bool, string) {
	boundary := ""
	if facts.Shallow && facts.CommonDir != "" {
		if b, err := os.ReadFile(filepath.Join(facts.CommonDir, "shallow")); err == nil {
			boundary = string(b)
		}
	}
	switch {
	case g.shallowSeen:
		return g.wasShallow && (!facts.Shallow || g.boundary != boundary), boundary
	case g.deps.Reader != nil:
		if rec, err := g.deps.Reader.Repository(ctx); err == nil {
			return rec.Facts.Shallow && !facts.Shallow, boundary
		}
	}
	return false, boundary
}

func (g *Ingester) walkHistory(ctx context.Context, facts *repo.Facts, refs []repo.Ref, old map[string]core.ObjectID, rewalk bool) error {
	newTips := tips(refs)
	oldTips := tips(refsOf(old))
	if len(newTips) == 0 {
		return nil
	}
	if len(oldTips) != 0 && !rewalk {
		if err := g.deepen(ctx); err != nil {
			return err
		}
	}
	if len(oldTips) == 0 || rewalk {
		// PutCommits is idempotent: a re-walk rewrites rows it already has and adds the ones behind the old boundary.
		return g.coldWalk(ctx, facts, refs, newTips)
	}
	if slices.EqualFunc(newTips, oldTips, func(a, b core.ObjectID) bool { return a == b }) {
		return nil
	}
	// Incremental: what the new tips reach that the old ones did not.
	if err := g.putCommits(ctx, repo.Range{Tips: newTips, Exclude: oldTips}, nil); err != nil {
		return err
	}
	// Commits the old tips reached and the new ones do not are unreachable now. A rewritten history whose old
	// objects were collected cannot be walked; the rows stay reachable then, and the next sweep decides.
	var gone []core.ObjectID
	g.walks.Add(1)
	for c, err := range g.src.Commits(ctx, repo.Range{Tips: oldTips, Exclude: newTips}) {
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			g.logger.WarnContext(ctx, "gitingest: old tips cannot be walked; unreachable commits not flagged", "error", err)
			gone = nil
			break
		}
		gone = append(gone, c.OID)
	}
	for chunk := range slices.Chunk(gone, store.IndexUnitRows) {
		if err := g.w.Update(ctx, func(tx store.IndexTx) error { return tx.MarkUnreachable(slices.Values(chunk)) }); err != nil {
			return fmt.Errorf("gitingest: mark unreachable: %w", err)
		}
	}
	return nil
}

// coldWalk writes the default branch's first-parent line first, so the timeline is usable early, then every other
// commit the tracked refs reach, newest first, stopping at the history window (walk.go) and recording the edge.
func (g *Ingester) coldWalk(ctx context.Context, facts *repo.Facts, refs []repo.Ref, all []core.ObjectID) error {
	seen := map[core.ObjectID]struct{}{}
	if !g.tip.IsZero() {
		seen[g.tip] = struct{}{} // IngestTip wrote it
	}
	w, total := g.window(ctx)
	stored, have := g.loadEdge(ctx)
	var cut time.Time
	if have && stored.Setting == w.Setting {
		cut = stored.Cutoff // the edge never slides
	}
	lim := limitOf(w, g.clock.Now(), cut)
	g.lim, g.walked, g.reached = &lim, 0, map[string]*reach{}
	defer func() { g.lim, g.reached = nil, nil }()
	g.pass = facts.DefaultRef
	if tip, ok := refTip(refs, facts.DefaultRef); ok {
		if err := g.putCommits(ctx, repo.Range{Tips: []core.ObjectID{tip}, FirstParent: true}, seen); err != nil {
			return err
		}
	}
	g.pass = "*"
	if err := g.putCommits(ctx, repo.Range{Tips: all}, seen); err != nil {
		return err
	}
	g.saveWalkEdge(ctx, w, lim, total)
	return nil
}

// putCommits walks r and writes its commits in units of store.IndexUnitRows, skipping the ones in seen and adding
// the ones it writes to it (seen may be nil).
func (g *Ingester) putCommits(ctx context.Context, r repo.Range, seen map[core.ObjectID]struct{}) error {
	g.walks.Add(1)
	batch := make([]store.CommitRecord, 0, store.IndexUnitRows)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := g.fillFiles(ctx, batch); err != nil {
			return err
		}
		if err := g.countLines(ctx, batch); err != nil {
			return err
		}
		recs := slices.Clone(batch)
		batch = batch[:0]
		if err := g.w.Update(ctx, func(tx store.IndexTx) error { return tx.PutCommits(slices.Values(recs)) }); err != nil {
			return fmt.Errorf("gitingest: commits: %w", err)
		}
		g.written.Add(int64(len(recs)))
		g.committed += len(recs)
		if g.onCommits != nil {
			return g.onCommits(ctx, g.committed)
		}
		return nil
	}
	for c, err := range g.src.Commits(ctx, r) {
		if err != nil {
			return fmt.Errorf("gitingest: history: %w", err)
		}
		if _, dup := seen[c.OID]; dup {
			continue
		}
		if g.lim != nil {
			if g.lim.stops(g.walked, c.CommittedAt) {
				g.markStopped()
				break // the stop condition: the iterator is dropped, so git is told to stop
			}
			g.walked++
			g.noteReach(&c)
		}
		if seen != nil {
			seen[c.OID] = struct{}{}
		}
		batch = append(batch, store.CommitRecord{Commit: c})
		if len(batch) == store.IndexUnitRows {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}

// fillFiles sets the Files of every record in batch from the changes the history walk already read
// (repo.Commit.Files); only a commit whose source did not read them (FilesKnown is false) costs a Diff.
func (g *Ingester) fillFiles(ctx context.Context, batch []store.CommitRecord) error {
	for i := range batch {
		c := &batch[i].Commit
		if !c.FilesKnown {
			files, err := g.commitFiles(ctx, c)
			if err != nil {
				return err
			}
			batch[i].Files = files
			continue
		}
		var files []store.CommitFile
		for _, fc := range c.Files {
			files = append(files, store.CommitFile{FileChange: fc, Kind: classify(fc.Path)})
		}
		batch[i].Files = files
		c.Files, c.FilesKnown = nil, false // the rows hold them now
	}
	return nil
}

// commitFiles lists a commit's changes against its first parent (the empty tree for a root commit).
func (g *Ingester) commitFiles(ctx context.Context, c *repo.Commit) ([]store.CommitFile, error) {
	var base core.ObjectID
	if len(c.Parents) > 0 {
		base = c.Parents[0]
	}
	var files []store.CommitFile
	for fc, err := range g.src.Diff(ctx, base, c.OID) {
		if err != nil {
			return nil, fmt.Errorf("gitingest: diff %s: %w", c.OID, err)
		}
		files = append(files, store.CommitFile{FileChange: fc, Kind: classify(fc.Path)})
	}
	return files, nil
}

func (g *Ingester) writeRefs(ctx context.Context, refs []repo.Ref, old map[string]core.ObjectID) error {
	current := make(map[string]core.ObjectID, len(refs))
	for _, r := range refs {
		current[r.Name] = r.OID
	}
	var gone []string
	for name := range old {
		if _, ok := current[name]; !ok {
			gone = append(gone, name)
		}
	}
	slices.Sort(gone)
	for chunk := range slices.Chunk(refs, store.IndexUnitRows) {
		if err := g.w.Update(ctx, func(tx store.IndexTx) error { return tx.UpsertRefs(chunk) }); err != nil {
			return fmt.Errorf("gitingest: refs: %w", err)
		}
	}
	if len(gone) > 0 {
		if err := g.w.Update(ctx, func(tx store.IndexTx) error { return tx.DeleteRefs(gone) }); err != nil {
			return fmt.Errorf("gitingest: delete refs: %w", err)
		}
	}
	g.refs = current
	return nil
}

// defaultTip names the default snapshot's branch and tip: the default ref, else the main worktree's branch.
func defaultTip(defaultRef string, wts []repo.Worktree, refs []repo.Ref) (string, core.ObjectID, bool) {
	name := defaultRef
	tip, ok := refTip(refs, name)
	if !ok {
		// No default ref: follow the main worktree's branch, if it has one.
		for _, wt := range wts {
			if wt.Main && wt.Branch != "" && !wt.Head.IsZero() {
				name, tip, ok = wt.Branch, wt.Head, true
			}
		}
	}
	return name, tip, ok
}

func (g *Ingester) writeDefaultSnapshot(ctx context.Context, facts *repo.Facts, wts []repo.Worktree, refs []repo.Ref) error {
	name, tip, ok := defaultTip(facts.DefaultRef, wts, refs)
	if !ok {
		g.logger.InfoContext(ctx, "gitingest: no default ref; no default snapshot")
		return nil
	}
	key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: name}
	now := g.clock.Now()
	snap := store.Snapshot{Key: key, Tip: tip, Default: true, State: store.SnapshotReady, IndexedAt: now, LastUsedAt: now}
	paths, err := g.writeSnapshot(ctx, facts, &snap, g.previousPaths(ctx, key))
	if err != nil {
		return err
	}
	g.defaultKey, g.defaultPaths = &key, paths
	return nil
}

// previousPaths returns the paths a snapshot with this key held after the last run, so rows of files that left the
// tree can be removed.
func (g *Ingester) previousPaths(ctx context.Context, key store.SnapshotKey) map[core.RepoPath]struct{} {
	if g.defaultKey != nil && *g.defaultKey == key {
		return g.defaultPaths
	}
	if g.deps.Reader == nil {
		return nil
	}
	out := map[core.RepoPath]struct{}{}
	var cur store.Cursor
	for {
		page, next, err := g.deps.Reader.SnapshotFiles(ctx, key, store.Page{Cursor: cur, Limit: store.IndexUnitRows})
		if err != nil {
			return nil // not stored yet (ErrNotFound) or unreadable: nothing to clean up
		}
		for _, f := range page {
			out[f.Path] = struct{}{}
		}
		if next == "" {
			return out
		}
		cur = next
	}
}

// writeSnapshot upserts snap and writes a row for every file of its tip's tree, then deletes the rows of paths in
// previous that the tree no longer has. It returns the paths of the tree.
func (g *Ingester) writeSnapshot(ctx context.Context, facts *repo.Facts, snap *store.Snapshot, previous map[core.RepoPath]struct{}) (map[core.RepoPath]struct{}, error) {
	if err := g.w.Update(ctx, func(tx store.IndexTx) error { return tx.UpsertSnapshot(*snap) }); err != nil {
		return nil, fmt.Errorf("gitingest: snapshot %s: %w", snap.Key.Name, err)
	}
	probe := g.newProbe(facts)
	var filter *pathfilter.Filter
	if g.deps.Filter != nil {
		filter = g.deps.Filter()
	}
	paths := map[core.RepoPath]struct{}{}
	batch := make([]store.SnapshotFile, 0, store.IndexUnitRows)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		files := slices.Clone(batch)
		batch = batch[:0]
		return g.w.Update(ctx, func(tx store.IndexTx) error { return tx.PutSnapshotFiles(snap.Key, slices.Values(files)) })
	}
	for e, err := range g.src.Tree(ctx, snap.Tip) {
		if err != nil {
			return nil, fmt.Errorf("gitingest: tree of %s: %w", snap.Tip, err)
		}
		if e.Mode == repo.ModeGitlink || e.Mode == repo.ModeTree {
			continue // a submodule or directory has no content of its own
		}
		avail, err := probe.availability(ctx, e)
		if err != nil {
			return nil, err
		}
		size := e.Size
		if filter.Skip(e.Path, classify(e.Path), &size) {
			continue // left out by the repository's settings
		}
		batch = append(batch, snapshotRow(e, avail, &size))
		paths[e.Path] = struct{}{}
		if len(batch) == store.IndexUnitRows {
			if err := flush(); err != nil {
				return nil, fmt.Errorf("gitingest: snapshot files: %w", err)
			}
		}
	}
	if err := flush(); err != nil {
		return nil, fmt.Errorf("gitingest: snapshot files: %w", err)
	}
	var stale []core.RepoPath
	for p := range previous {
		if _, ok := paths[p]; !ok {
			stale = append(stale, p)
		}
	}
	slices.SortFunc(stale, func(a, b core.RepoPath) int { return strings.Compare(a.String(), b.String()) })
	for chunk := range slices.Chunk(stale, store.IndexUnitRows) {
		if err := g.w.Update(ctx, func(tx store.IndexTx) error {
			return tx.DeleteSnapshotFiles(snap.Key, slices.Values(chunk))
		}); err != nil {
			return nil, fmt.Errorf("gitingest: delete snapshot files: %w", err)
		}
	}
	return paths, nil
}

// SnapshotAtCommit builds the "commit" snapshot of a commit that is already stored (Ingest has walked it): state
// ready, full rows, the same availability rules as the default snapshot. Overlays are M3.
func (g *Ingester) SnapshotAtCommit(ctx context.Context, oid core.ObjectID) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	facts, err := g.src.Facts(ctx)
	if err != nil {
		return fmt.Errorf("gitingest: facts: %w", err)
	}
	now := g.clock.Now()
	snap := store.Snapshot{
		Key: store.SnapshotKey{Kind: store.SnapshotCommit, Name: oid.String()}, Tip: oid, State: store.SnapshotReady,
		IndexedAt: now, LastUsedAt: now,
	}
	_, err = g.writeSnapshot(ctx, &facts, &snap, nil)
	return err
}

// RecordCheckpoint stores the watcher's resume point for the repository.
func (g *Ingester) RecordCheckpoint(ctx context.Context, cp change.Checkpoint) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.w.Update(ctx, func(tx store.IndexTx) error { return tx.RecordCheckpoint(cp) })
}

// UpdateRootPath moves the repository to newRoot. It re-walks nothing.
func (g *Ingester) UpdateRootPath(ctx context.Context, newRoot string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.w.Update(ctx, func(tx store.IndexTx) error { return tx.UpdateRootPath(newRoot) })
}

// probe decides a tree entry's availability. A disk check (ReadFile) is made only where the disk can differ from
// the tree: a sparse checkout, or a volume whose files may be placeholders. A blob check (ReadBlob) is made only in
// a partial clone, where an object may be missing. Neither is made otherwise, so an ordinary repository costs no
// reads.
type probe struct {
	g         *Ingester
	root      string
	disk      bool
	partial   bool
	blobCache map[core.ContentOID]repo.Availability
}

func (g *Ingester) newProbe(facts *repo.Facts) *probe {
	cloud := g.deps.VolumeKind == repo.VolumeICloudDrive || g.deps.VolumeKind == repo.VolumeCloudFiles
	return &probe{
		g: g, root: facts.WorktreeRoot, disk: facts.Sparse || cloud, partial: facts.PartialClone,
		blobCache: map[core.ContentOID]repo.Availability{},
	}
}

func (p *probe) availability(ctx context.Context, e repo.TreeEntry) (repo.Availability, error) {
	if p.disk {
		// ReadFile reports dataless, offline and not-checked-out without opening the file. It reads a present
		// file's content, which is the price of asking; only those volumes and sparse repositories pay it.
		_, avail, err := p.g.src.ReadFile(ctx, p.root, e.Path)
		switch {
		case err != nil && !isMissing(err):
			return "", fmt.Errorf("gitingest: disk state of %s: %w", e.Path, err)
		case err == nil && avail != repo.Present:
			return avail, nil
		}
	}
	if p.partial && !e.Blob.IsZero() {
		if a, ok := p.blobCache[e.Blob]; ok {
			return a, nil
		}
		_, a, err := p.g.src.ReadBlob(ctx, e.Blob)
		if err != nil {
			return "", fmt.Errorf("gitingest: blob %s: %w", e.Blob, err)
		}
		p.blobCache[e.Blob] = a
		return a, nil
	}
	return repo.Present, nil
}

func collect[T any](seq iter.Seq2[T, error]) ([]T, error) {
	var out []T
	for v, err := range seq {
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func refTip(refs []repo.Ref, name string) (core.ObjectID, bool) {
	if name == "" {
		return core.ObjectID{}, false
	}
	for _, r := range refs {
		if r.Name == name {
			return r.OID, true
		}
	}
	return core.ObjectID{}, false
}

func refsOf(m map[string]core.ObjectID) []repo.Ref {
	out := make([]repo.Ref, 0, len(m))
	for _, name := range slices.Sorted(maps.Keys(m)) {
		out = append(out, repo.Ref{Name: name, OID: m[name]})
	}
	return out
}

// tips returns the distinct, sorted target oids of refs.
func tips(refs []repo.Ref) []core.ObjectID {
	set := map[core.ObjectID]struct{}{}
	for _, r := range refs {
		if !r.OID.IsZero() {
			set[r.OID] = struct{}{}
		}
	}
	out := slices.Collect(maps.Keys(set))
	slices.SortFunc(out, core.ObjectID.Compare)
	return out
}

func isMissing(err error) bool { return errors.Is(err, fs.ErrNotExist) }
