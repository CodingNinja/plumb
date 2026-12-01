// Package index implements store.IndexWriter and store.IndexReader on SQLite for one repository's index.sqlite
// (APP_DESIGN §9.2: repositories, worktrees, refs, commits, commit_files, snapshots, snapshot_files). Writes go
// through the file's writer lane (S31) in units of at most store.IndexUnitRows rows, each with its change-feed rows
// in the same transaction (S4); reads use the read-only pool and page by cursors that encode the last sort key
// (S8, S9, S10). Nothing outside this package sees SQL.
//
// Stored units: commit times are Unix seconds (git's precision); snapshot last_used_at and indexed_at are Unix
// milliseconds; both are UTC.
package index

import (
	"context"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// ViewPrimary is the change-feed view of the default snapshot and of everything not about a snapshot.
const ViewPrimary = "primary"

// Feed entity kinds the index emits.
const (
	EntityRepository = "repository"
	EntityWorktree   = "worktree"
	EntityRef        = "ref"
	EntityCommit     = "commit"
	EntitySnapshot   = "snapshot"
)

// Index is the SQLite implementation of store.IndexWriter and store.IndexReader for one repository.
type Index struct {
	db   *infra.DB
	repo string
}

var (
	_ store.IndexWriter = (*Index)(nil)
	_ store.IndexReader = (*Index)(nil)
)

// New returns the index of repository id on db, which must be an opened index database (infra.KindIndex) with a
// writer lane; a read-only DB serves only the reader side.
func New(db *infra.DB, id repo.RepoID) (*Index, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if id.IsZero() {
		return nil, errors.New("index: need a repository id")
	}
	return &Index{db: db, repo: id.String()}, nil
}

// Update implements store.IndexWriter.
func (x *Index) Update(ctx context.Context, fn func(store.IndexTx) error) error {
	rec := &recorder{x: x}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	b := &batcher{ctx: ctx, x: x}
	for _, op := range rec.ops {
		if err := op(b); err != nil {
			return err
		}
	}
	return b.flush()
}

// batcher packs the steps of a write into units of at most store.IndexUnitRows rows.
type batcher struct {
	ctx     context.Context
	x       *Index
	pending []func(*unit) error
	rows    int
	// atomic keeps every step in one unit: add never flushes, so flush (the end of the Update) commits them all in
	// one transaction (the staged L2 swap, store.AtomicFindingWriter).
	atomic bool
}

// add queues a step of the given row weight. A step is never split, so a heavy one (a commit with thousands of
// file changes) is a unit of its own.
func (b *batcher) add(rows int, step func(*unit) error) error {
	if b.atomic {
		b.pending = append(b.pending, step)
		b.rows += rows
		return nil
	}
	if b.rows > 0 && b.rows+rows > store.IndexUnitRows {
		if err := b.flush(); err != nil {
			return err
		}
	}
	b.pending = append(b.pending, step)
	b.rows += rows
	if b.rows >= store.IndexUnitRows {
		return b.flush()
	}
	return nil
}

// flush applies the queued steps as one lane unit.
func (b *batcher) flush() error {
	steps := b.pending
	b.pending, b.rows = nil, 0
	if len(steps) == 0 {
		return nil
	}
	return b.x.db.Update(b.ctx, func(tx *infra.Tx) error {
		u := &unit{tx: tx, repo: b.x.repo, snapshots: map[store.SnapshotKey]snapshotRow{}}
		for _, step := range steps {
			if err := step(u); err != nil {
				return err
			}
		}
		return nil
	})
}

func notFound(what string) error { return fmt.Errorf("%w: %s", store.ErrNotFound, what) }
