package snapshots

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/indexer/pathfilter"
	"plumb.app/backend/internal/store"
)

// Index is the index store as the builder uses it: it reads what Ingest wrote and writes snapshots.
type Index interface {
	store.IndexReader
	store.IndexWriter
}

// Overlays is the overlay store: it lists a snapshot's own rows and evicts snapshots.
type Overlays interface {
	store.OverlayReader
	store.OverlayWriter
}

// Pins says which branches the user pinned (§10.2: manual pins are tracked whatever their age).
type Pins interface {
	// PinnedBranches returns the full ref names of the pinned branches.
	PinnedBranches(ctx context.Context) ([]string, error)
}

// Deps are what a Builder needs.
type Deps struct {
	Source   repo.Full
	Index    Index
	Overlays Overlays
	// Clock gives the as-of time of branch selection and the use time of commit snapshots; nil means clock.System.
	Clock clock.Clock
	// Pins may be nil: nothing is pinned.
	Pins Pins
	// Logger may be nil.
	Logger *slog.Logger
	// Policy, when set, is asked at the start of every Sync which worktrees and branches get a snapshot (policy.go);
	// nil (or a nil answer) keeps the built-in rules: every worktree, engines/snapshots.TrackedBranches.
	Policy func(ctx context.Context) *Policy
	// Filter, when set, gives the files the repository's settings leave out (pathfilter) at the start of every Sync;
	// nil leaves out nothing.
	Filter func() *pathfilter.Filter
}

// Builder keeps the non-default snapshots of one repository up to date. Its methods are serialised: the index lane
// is one writer (S31) and indexing work is serialisable (S26).
type Builder struct {
	d      Deps
	clock  clock.Clock
	logger *slog.Logger

	mu sync.Mutex
	// builtAgainst is the default tip each overlay was last computed against, in this process. An overlay not in
	// the map (after a restart) is recomputed once; a changed default tip recomputes every overlay.
	builtAgainst map[store.SnapshotKey]core.ObjectID
	// The caches hold git answers by (default tip, tip). Each Sync keeps only the entries it used.
	diffs     cache[[]committedRow]
	merged    cache[bool]
	mergedAt  cache[int64]
	knowledge cache[knowledgeAt]
	classes   cache[map[core.RepoPath]byte]

	// filter is the current Sync's file filter (nil: none); guarded by mu.
	filter *pathfilter.Filter
	// active is when a live job last named each worktree (MarkActive); it counts as activity for the policy.
	activeMu sync.Mutex
	active   map[string]time.Time
	// unread holds, per worktree path, the HEAD commit the last Sync left waiting because the index has not read it
	// yet (history_behind.go); guarded by unreadMu.
	unreadMu sync.Mutex
	unread   map[string]core.ObjectID
}

// New returns a Builder.
func New(d Deps) *Builder { //nolint:gocritic // hugeParam: built once per repository.
	b := &Builder{d: d, clock: d.Clock, logger: d.Logger, builtAgainst: map[store.SnapshotKey]core.ObjectID{}, active: map[string]time.Time{}}
	if b.clock == nil {
		b.clock = clock.System{}
	}
	if b.logger == nil {
		b.logger = slog.New(slog.DiscardHandler)
	}
	return b
}

// Sync brings every worktree snapshot and tracked-branch snapshot up to date and retires the branch snapshots that
// are no longer tracked. why says what moved: nil is a full sync; a job that names a worktree and only concerns
// files (Fast, Subtree, Storm) re-reads just that worktree's status. A snapshot whose inputs did not move writes
// nothing, so a second Sync is a no-op. A failure of one snapshot does not stop the others; the errors are joined.
func (b *Builder) Sync(ctx context.Context, why *change.Job) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.resetUnread()
	b.filter = nil
	if b.d.Filter != nil {
		b.filter = b.d.Filter()
	}
	st, err := b.load(ctx)
	if err != nil {
		return err
	}
	if st.facts.CommonDir == "" {
		return b.syncFolder(ctx, st) // a plain folder: its one snapshot is the folder itself
	}
	if st.def == nil {
		b.logger.InfoContext(ctx, "snapshots: no default snapshot yet; nothing to overlay")
		return nil
	}
	b.rotate()
	scoped := why != nil && why.Worktree != "" &&
		(why.Kind == change.Fast || why.Kind == change.Subtree || why.Kind == change.Storm)
	if scoped {
		b.MarkActive(why.Worktree)
	}
	if b.d.Policy != nil {
		if st.policy = b.d.Policy(ctx); st.policy != nil {
			st.included = b.includedWorktrees(ctx, st, st.policy)
		}
	}
	var errs []error
	flipped := false // a worktree started or stopped being skipped, which moves its branch's snapshot too
	for _, wt := range st.worktrees {
		if scoped && wt.Path != why.Worktree {
			continue
		}
		if st.policy != nil && !st.included[wt.Path] {
			// Left out by the repository's settings: no snapshot (scopes.list shows it as not indexed).
			if err := b.leaveOut(ctx, st, wt); err != nil {
				errs = append(errs, fmt.Errorf("snapshots: worktree %s: %w", wt.Path, err))
			}
			continue
		}
		was := st.skipped[wt.Path]
		if err := b.syncWorktree(ctx, st, wt); err != nil {
			errs = append(errs, fmt.Errorf("snapshots: worktree %s: %w", wt.Path, err))
		}
		flipped = flipped || was != st.skipped[wt.Path]
	}
	if scoped {
		if flipped {
			errs = append(errs, b.syncBranches(ctx, st)...)
		}
		return errors.Join(errs...)
	}
	errs = append(errs, b.dropGoneWorktrees(ctx, st)...)
	errs = append(errs, b.syncBranches(ctx, st)...)
	errs = append(errs, b.refreshCommits(ctx, st)...)
	return errors.Join(errs...)
}

// state is what one Sync reads once.
type state struct {
	facts     repo.Facts
	volume    repo.VolumeKind
	algo      core.HashAlgo
	def       *store.Snapshot
	existing  map[store.SnapshotKey]store.Snapshot
	worktrees []repo.Worktree
	refs      []repo.Ref
	// policy is the repository's snapshot policy for this run (nil: the built-in rules) and included the worktrees
	// it gives a snapshot (policy.go).
	policy   *Policy
	included map[string]bool
	// skipped holds the paths of the worktrees that are merged and clean (engines/snapshots Worktree.Skipped): they
	// have a lightweight evicted row and no overlay. It starts from the stored rows and each syncWorktree updates it.
	skipped map[string]bool
}

func (b *Builder) load(ctx context.Context) (*state, error) {
	facts, err := b.d.Source.Facts(ctx)
	if err != nil {
		return nil, fmt.Errorf("snapshots: facts: %w", err)
	}
	rec, err := b.d.Index.Repository(ctx)
	if err != nil {
		return nil, fmt.Errorf("snapshots: repository: %w", err)
	}
	st := &state{
		facts: facts, volume: rec.Volume, algo: core.HashSHA1,
		existing: map[store.SnapshotKey]store.Snapshot{}, skipped: map[string]bool{},
	}
	if facts.ObjectFormat == repo.SHA256 {
		st.algo = core.HashSHA256
	}
	snaps, err := listAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return b.d.Index.Snapshots(ctx, p) })
	if err != nil {
		return nil, fmt.Errorf("snapshots: list snapshots: %w", err)
	}
	for i := range snaps {
		st.existing[snaps[i].Key] = snaps[i]
		if snaps[i].Key.Kind == store.SnapshotWorktree && snaps[i].State == store.SnapshotEvicted {
			st.skipped[snaps[i].Key.Name] = true
		}
		if snaps[i].Default {
			st.def = &snaps[i]
		}
	}
	if st.worktrees, err = b.d.Source.Worktrees(ctx); err != nil {
		return nil, fmt.Errorf("snapshots: worktrees: %w", err)
	}
	if st.def == nil {
		return st, nil
	}
	if st.def.Base != nil {
		return nil, fmt.Errorf("snapshots: default snapshot %s is an overlay", st.def.Key.Name)
	}
	refs, err := listAll(func(p store.Page) ([]repo.Ref, store.Cursor, error) { return b.d.Index.Refs(ctx, p) })
	if err != nil {
		return nil, fmt.Errorf("snapshots: list refs: %w", err)
	}
	st.refs = refs
	return st, nil
}

// keysOf returns the keys of the existing snapshots of one kind, ordered by name.
func (st *state) keysOf(kind store.SnapshotKind) []store.SnapshotKey {
	var out []store.SnapshotKey
	for k := range st.existing {
		if k.Kind == kind {
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(a, c store.SnapshotKey) int { return strings.Compare(a.Name, c.Name) })
	return out
}

func (b *Builder) rotate() {
	b.diffs.rotate()
	b.merged.rotate()
	b.mergedAt.rotate()
	b.knowledge.rotate()
	b.classes.rotate()
}

// knowledgeAt is a cached lastKnowledge answer with the commit it came from (zero when there was none).
type knowledgeAt struct {
	at     int64
	commit core.ObjectID
}

// pair keys the git caches.
type pair struct{ base, tip core.ObjectID }

// cache is a two-generation cache: rotate drops the entries the last round did not touch.
type cache[V any] struct{ cur, prev map[pair]V }

func (c *cache[V]) get(k pair) (V, bool) {
	if v, ok := c.cur[k]; ok {
		return v, true
	}
	v, ok := c.prev[k]
	if ok {
		c.put(k, v)
	}
	return v, ok
}

func (c *cache[V]) put(k pair, v V) {
	if c.cur == nil {
		c.cur = map[pair]V{}
	}
	c.cur[k] = v
}

func (c *cache[V]) rotate() { c.prev, c.cur = c.cur, nil }

// listAll collects every page of a store list.
func listAll[T any](fn func(store.Page) ([]T, store.Cursor, error)) ([]T, error) {
	var out []T
	page := store.Page{Limit: store.MaxLimit}
	for {
		items, next, err := fn(page)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

func sortedFiles(m map[core.RepoPath]store.SnapshotFile) []store.SnapshotFile {
	out := make([]store.SnapshotFile, 0, len(m))
	for _, f := range m {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, c store.SnapshotFile) int { return a.Path.Compare(c.Path) })
	return out
}
