package docs

import (
	"context"
	"fmt"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/docid"
	"plumb.app/backend/internal/engines/lineage"
	"plumb.app/backend/internal/store"
)

// folderView is the docid snapshot key the folder snapshot is built under; it is the store key's view id.
var folderView = store.SnapshotKey{Kind: store.SnapshotFolder}.ViewID()

// runFolder is Run for a plain folder (decisions/mp-20-plain-folder-daemon.md): there is no history, so the default
// chain is empty and the folder's knowledge files are all uncommitted new paths, which docid gives provisional (p_)
// ids from the moment Plumb first saw them (the stored first sighting of the path keeps the id the same from run to
// run and across restarts). Without history nothing says a file was moved, so a moved file is a new document at its
// new path and the old one is gone. Each run rebuilds the ids from the rows; only what differs from the last run is
// written.
func (p *Pass) runFolder(ctx context.Context, def *store.Snapshot) error {
	rows, err := p.overlayRows(ctx, def.Key)
	if err != nil {
		return err
	}
	const mode = lineage.PartialClone // no object store to ask for lineage signals
	sn := &snapSet{keys: map[string]store.SnapshotKey{folderView: def.Key}, pending: map[core.RepoPath]time.Time{}, fresh: map[core.RepoPath]bool{}}
	in := docid.Snapshot{Key: folderView, Kind: docid.KindWorktree}
	in.Uncommitted = diff(files{}, overlay(files{}, rows, false))
	for i := range in.Uncommitted {
		at, err := p.firstSeen(ctx, in.Uncommitted[i].Path, sn)
		if err != nil {
			return err
		}
		in.Uncommitted[i].FirstSeen = at.UnixMilli()
	}
	sn.inputs = []docid.Snapshot{in}
	res, err := docid.Build(&docid.Input{RepoID: p.d.RepoID.String(), Snapshots: sn.inputs})
	if err != nil {
		return fmt.Errorf("docs: doc identity: %w", err)
	}
	out, err := p.output(ctx, &res, def, sn)
	if err != nil {
		return err
	}
	prev := p.st
	if prev != nil && (prev.defaultKey != def.Key || prev.out == nil) {
		prev = nil
	}
	next := &state{defaultKey: def.Key, mode: mode, out: out}
	if err := p.write(ctx, prev, next, sn); err != nil {
		p.st = nil
		return err
	}
	p.st, p.lastCold, p.lastAppended = next, prev == nil, 0
	p.log.InfoContext(ctx, "docs pass done (plain folder)", "repo", p.d.RepoID.String(), "cold", prev == nil,
		"documents", len(out.docs))
	return nil
}
