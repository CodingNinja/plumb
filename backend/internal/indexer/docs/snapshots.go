package docs

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/docid"
	"plumb.app/backend/internal/engines/lineage"
	"plumb.app/backend/internal/store"
)

// snapSet is the non-default snapshots as docid takes them.
type snapSet struct {
	inputs []docid.Snapshot
	// keys maps a docid snapshot key back to the store's.
	keys map[string]store.SnapshotKey
	// pending holds the uncommitted new paths (p_ documents) of this run with their first sighting; fresh are the
	// ones first seen now, which the write records.
	pending map[core.RepoPath]time.Time
	fresh   map[core.RepoPath]bool
}

// files maps a knowledge path to its blob oid.
type files map[string]string

// snapshotInputs builds the docid input of every branch and worktree snapshot that overlays the default one.
// Committed changes are the snapshot's HEAD files against the default tip; uncommitted ones (worktrees) the
// worktree files against HEAD.
func (p *Pass) snapshotInputs(ctx context.Context, snaps []store.Snapshot, def *store.Snapshot, st *state,
	h *history, mode lineage.Mode, sig lineage.Signals,
) (*snapSet, error) {
	tip := replay(h.chain)
	out := &snapSet{keys: map[string]store.SnapshotKey{}, pending: map[core.RepoPath]time.Time{}, fresh: map[core.RepoPath]bool{}}
	byTip := map[core.ObjectID]files{} // HEAD files of the branch snapshots, for worktrees on those branches
	for _, kind := range []store.SnapshotKind{store.SnapshotBranch, store.SnapshotWorktree} {
		for i := range snaps {
			s := &snaps[i]
			if s.Default || s.Key.Kind != kind {
				continue
			}
			if s.Base == nil || *s.Base != def.Key {
				p.log.DebugContext(ctx, "docs pass: snapshot does not overlay the default snapshot, skipped",
					"snapshot", s.Key.ViewID())
				continue
			}
			rows, err := p.overlayRows(ctx, s.Key)
			if err != nil {
				return nil, err
			}
			in := docid.Snapshot{Key: s.Key.ViewID(), Kind: docid.KindBranch}
			eff := overlay(tip, rows, false)
			head := eff
			if kind == store.SnapshotWorktree {
				in.Kind = docid.KindWorktree
				switch b, ok := byTip[s.Tip]; {
				case s.Tip == def.Tip:
					head = tip
				case ok:
					head = b
				default:
					// No branch snapshot shows this HEAD: the overlay's clean rows are what HEAD committed.
					head = overlay(tip, rows, true)
				}
			} else if _, ok := byTip[s.Tip]; !ok {
				byTip[s.Tip] = eff
			}
			committed := diff(tip, head)
			if len(committed) > 0 || kind == store.SnapshotBranch {
				first, last, err := p.ownCommits(ctx, s.Tip, def.Tip, st.ancestors)
				if err != nil {
					return nil, err
				}
				in.FirstOwnCommit = first
				for j := range committed {
					committed[j].LastChanged = last[committed[j].Path]
				}
			}
			in.Committed = pairRenames(committed, mode, sig)
			if kind == store.SnapshotWorktree {
				in.Uncommitted = pairRenames(diff(head, eff), mode, sig)
				for j := range in.Uncommitted {
					ch := &in.Uncommitted[j]
					if ch.Status != lineage.Added {
						continue
					}
					at, err := p.firstSeen(ctx, ch.Path, out)
					if err != nil {
						return nil, err
					}
					ch.FirstSeen = at.UnixMilli()
				}
			}
			out.keys[in.Key] = s.Key
			out.inputs = append(out.inputs, in)
		}
	}
	return out, nil
}

// firstSeen returns when an uncommitted path was first seen: the stored moment, else now (whole milliseconds,
// which is what the store keeps and what the p_ id hashes).
func (p *Pass) firstSeen(ctx context.Context, path string, out *snapSet) (time.Time, error) {
	rp, err := core.ParseRepoPath(path)
	if err != nil {
		return time.Time{}, fmt.Errorf("docs: uncommitted path %q: %w", path, err)
	}
	if at, ok := out.pending[rp]; ok {
		return at, nil
	}
	at, ok, err := p.d.Docs.FirstSeen(ctx, rp)
	if err != nil {
		return time.Time{}, fmt.Errorf("docs: first seen of %s: %w", path, err)
	}
	if !ok {
		at = p.d.Clock.Now().UTC().Truncate(time.Millisecond)
		out.fresh[rp] = true
	}
	out.pending[rp] = at
	return at, nil
}

// ownCommits walks the snapshot's first-parent chain from tip back to the first commit on the default branch
// (git log --first-parent tip ^default). It returns the oldest own commit ("" if there is none) and, per knowledge
// path, the newest own commit that changed it.
func (p *Pass) ownCommits(ctx context.Context, tip, defTip core.ObjectID, onDefault map[string]bool,
) (first string, last map[string]string, err error) {
	last = map[string]string{}
	seen := map[core.ObjectID]bool{}
	for cur := tip; !cur.IsZero() && cur != defTip && !onDefault[cur.String()] && !seen[cur]; {
		seen[cur] = true
		c, err := p.d.Index.Commit(ctx, cur)
		if err != nil {
			return "", nil, fmt.Errorf("docs: snapshot commit %s: %w", cur, err)
		}
		first = cur.String()
		if c.TouchesKnowledge {
			fs, err := p.knowledgeFiles(ctx, cur)
			if err != nil {
				return "", nil, err
			}
			for i := range fs {
				for _, path := range []core.RepoPath{fs[i].Path, fs[i].OldPath} {
					if !path.IsZero() && last[path.String()] == "" {
						last[path.String()] = first
					}
				}
			}
		}
		if len(c.Commit.Parents) == 0 {
			break
		}
		cur = c.Commit.Parents[0]
	}
	return first, last, nil
}

func (p *Pass) overlayRows(ctx context.Context, key store.SnapshotKey) ([]store.SnapshotFile, error) {
	var out []store.SnapshotFile
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := p.d.Overlays.OverlayRows(ctx, key, page)
		if err != nil {
			return nil, fmt.Errorf("docs: overlay rows of %s: %w", key.ViewID(), err)
		}
		out = append(out, rows...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// replay returns the knowledge files at the end of the chain.
func replay(chain []docid.Commit) files {
	f := files{}
	for i := range chain {
		for j := range chain[i].Changes {
			ch := &chain[i].Changes[j]
			switch ch.Status {
			case lineage.Deleted:
				delete(f, ch.Path)
			case lineage.Renamed:
				delete(f, ch.OldPath)
				f[ch.Path] = ch.Blob
			case lineage.Added, lineage.Modified, lineage.TypeChg, lineage.Copied:
				f[ch.Path] = ch.Blob
			}
		}
	}
	return f
}

// overlay lays an overlay's rows over base: tombstones delete, knowledge rows set. With committedOnly only the
// clean rows (what HEAD has) are applied.
func overlay(base files, rows []store.SnapshotFile, committedOnly bool) files {
	f := maps.Clone(base)
	for i := range rows {
		r := &rows[i]
		switch {
		case r.IgnoredUntracked:
		case committedOnly && r.Status != store.FileClean:
		case r.Status == store.FileTombstone:
			delete(f, r.Path.String())
		case r.Kind == store.FileKnowledge && !r.Content.IsZero():
			f[r.Path.String()] = r.Content.String()
		}
	}
	return f
}

// diff lists the changes from old to cur, by path.
func diff(old, cur files) []docid.SnapChange {
	var out []docid.SnapChange
	for _, path := range slices.Sorted(maps.Keys(cur)) {
		b, was := old[path]
		switch {
		case !was:
			out = append(out, docid.SnapChange{Status: lineage.Added, Path: path, Blob: cur[path]})
		case b != cur[path]:
			out = append(out, docid.SnapChange{Status: lineage.Modified, Path: path, Blob: cur[path], OldBlob: b})
		}
	}
	for _, path := range slices.Sorted(maps.Keys(old)) {
		if _, ok := cur[path]; !ok {
			out = append(out, docid.SnapChange{Status: lineage.Deleted, Path: path, OldBlob: old[path]})
		}
	}
	return out
}

// pairRenames runs lineage over one layer of snapshot changes and turns each linked delete+add into a rename, so a
// document a branch or worktree moved keeps its identity.
func pairRenames(chs []docid.SnapChange, mode lineage.Mode, sig lineage.Signals) []docid.SnapChange {
	c := lineage.Commit{OID: "snapshot"}
	for i := range chs {
		c.Changes = append(c.Changes, chs[i].Change)
	}
	cs := []lineage.Commit{c}
	res := lineage.Detect(cs, mode, restrict(sig, cs))
	if len(res.Links) == 0 {
		return chs
	}
	at := make(map[string]int, len(chs))
	for i := range chs {
		at[chs[i].Path] = i
	}
	drop := map[int]bool{}
	for _, l := range res.Links {
		from, okF := at[l.From.Path]
		to, okT := at[l.To.Path]
		if !okF || !okT || chs[from].Status != lineage.Deleted || chs[to].Status != lineage.Added {
			continue
		}
		chs[to].Status, chs[to].OldPath, chs[to].OldBlob = lineage.Renamed, chs[from].Path, chs[from].OldBlob
		if chs[to].LastChanged == "" {
			chs[to].LastChanged = chs[from].LastChanged
		}
		drop[from] = true
	}
	out := make([]docid.SnapChange, 0, len(chs)-len(drop))
	for i := range chs {
		if !drop[i] {
			out = append(out, chs[i])
		}
	}
	return out
}
