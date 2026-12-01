package snapshots

import (
	"context"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	engine "plumb.app/backend/internal/engines/snapshots"
	"plumb.app/backend/internal/store"
)

// CommitSnapshot makes the "view at commit" snapshot of a commit Ingest has already stored and marks it used now.
// It is an overlay of the default snapshot, or a full copy of the commit's tree when more than 30% of the files
// differ (engines/snapshots.OverlayOrFull). Asking again for a commit that is built against the current default
// tip only refreshes its use time.
func (b *Builder) CommitSnapshot(ctx context.Context, oid core.ObjectID) (store.SnapshotKey, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	key := store.SnapshotKey{Kind: store.SnapshotCommit, Name: oid.String()}
	st, err := b.load(ctx)
	if err != nil {
		return key, err
	}
	if st.def == nil {
		return key, errors.New("snapshots: no default snapshot to compare the commit with")
	}
	b.rotate()
	if _, have := st.existing[key]; !have || b.builtAgainst[key] != st.def.Tip {
		if err := b.buildCommit(ctx, st, key, oid); err != nil {
			return key, err
		}
	}
	err = b.d.Overlays.Update(ctx, func(tx store.OverlayTx) error { return tx.TouchSnapshot(key, b.clock.Now()) })
	if err != nil {
		return key, fmt.Errorf("snapshots: use of %s: %w", key.ViewID(), err)
	}
	return key, nil
}

// refreshCommits rebuilds the stored commit snapshots whose overlay was computed against another default tip.
func (b *Builder) refreshCommits(ctx context.Context, st *state) []error {
	var errs []error
	for _, key := range st.keysOf(store.SnapshotCommit) {
		if b.builtAgainst[key] == st.def.Tip {
			continue
		}
		oid, err := core.ParseObjectID(key.Name)
		if err != nil {
			errs = append(errs, fmt.Errorf("snapshots: commit snapshot %q: %w", key.Name, err))
			continue
		}
		if err := b.buildCommit(ctx, st, key, oid); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// buildCommit writes the snapshot of oid: an overlay of the default snapshot, or its whole tree.
func (b *Builder) buildCommit(ctx context.Context, st *state, key store.SnapshotKey, oid core.ObjectID) error {
	rows, err := b.committed(ctx, st.def.Tip, oid)
	if err != nil {
		return err
	}
	total, err := b.countFiles(ctx, oid)
	if err != nil {
		return err
	}
	p := b.newProbe(st, st.facts.WorktreeRoot)
	w := &want{snap: store.Snapshot{Key: key, Tip: oid}}
	if engine.OverlayOrFull(len(rows), total) {
		if w.files, err = b.fullRows(ctx, oid, p); err != nil {
			return err
		}
	} else {
		w.snap.Base = &st.def.Key
		rs, err := b.newRowSet(ctx, rows, p)
		if err != nil {
			return err
		}
		w.files = sortedFiles(rs.files)
	}
	var existing *store.Snapshot
	if s, ok := st.existing[key]; ok {
		existing = &s
	}
	if err := b.reconcile(ctx, w, existing); err != nil {
		return fmt.Errorf("snapshots: commit snapshot %s: %w", oid, err)
	}
	b.builtAgainst[key] = st.def.Tip
	return nil
}

// countFiles counts the files of a commit's tree (not directories or submodules).
func (b *Builder) countFiles(ctx context.Context, oid core.ObjectID) (int, error) {
	n := 0
	for e, err := range b.d.Source.Tree(ctx, oid) {
		if err != nil {
			return 0, fmt.Errorf("snapshots: tree of %s: %w", oid, err)
		}
		if e.Mode != repo.ModeGitlink && e.Mode != repo.ModeTree {
			n++
		}
	}
	return n, nil
}

// fullRows lists every file of a commit's tree as a clean row, as gitingest does for a default snapshot.
func (b *Builder) fullRows(ctx context.Context, oid core.ObjectID, p *probe) ([]store.SnapshotFile, error) {
	var out []store.SnapshotFile
	for e, err := range b.d.Source.Tree(ctx, oid) {
		if err != nil {
			return nil, fmt.Errorf("snapshots: tree of %s: %w", oid, err)
		}
		if e.Mode == repo.ModeGitlink || e.Mode == repo.ModeTree {
			continue
		}
		avail, err := p.availability(ctx, e.Path, e.Blob)
		if err != nil {
			return nil, err
		}
		size := e.Size
		out = append(out, file(e.Path, store.SnapshotFile{
			Content: e.Blob, Status: store.FileClean, Size: &size, Availability: avail,
		}))
	}
	return out, nil
}

// Evict removes the commit snapshots that were unused for an hour, then the least recently used ones beyond five
// (engines/snapshots.EvictCommitSnapshots), at the clock's now.
func (b *Builder) Evict(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	snaps, err := listAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) {
		return b.d.Overlays.SnapshotsByKind(ctx, store.SnapshotCommit, p)
	})
	if err != nil {
		return fmt.Errorf("snapshots: list commit snapshots: %w", err)
	}
	cs := make([]engine.CommitSnapshot, 0, len(snaps))
	for i := range snaps {
		cs = append(cs, engine.CommitSnapshot{Key: snaps[i].Key.Name, LastUsedMs: snaps[i].LastUsedAt.UnixMilli()})
	}
	var errs []error
	for _, name := range engine.EvictCommitSnapshots(cs, b.clock.Now().UnixMilli()) {
		errs = append(errs, b.deleteSnapshot(ctx, store.SnapshotKey{Kind: store.SnapshotCommit, Name: name}))
	}
	return errors.Join(errs...)
}
