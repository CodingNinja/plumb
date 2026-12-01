package docid

import (
	"cmp"
	"slices"
	"time" //plumblint:ignore enginepurity time.UnixMilli only, to hand first_seen to core.ProvisionalDocUID; no clock

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/lineage"
)

// smem is a document present in a snapshot being built.
type smem struct {
	d      *doc
	blob   string
	status Status
	last   string
}

// gone is a document the snapshot removed.
type gone struct {
	d           *doc
	blob        string
	uncommitted bool
	last        string
}

type snapState struct {
	e       *engine
	s       *Snapshot
	cur     map[string]*smem
	here    map[core.DocUID]bool
	left    map[string][]gone // removed at a path in this snapshot, oldest first
	removed map[core.DocUID]gone
}

func (e *engine) snapshots(def []Member) []SnapshotResult {
	snaps := slices.Clone(e.in.Snapshots)
	slices.SortFunc(snaps, func(a, b Snapshot) int { return cmp.Compare(a.Key, b.Key) })
	out := make([]SnapshotResult, 0, len(snaps))
	for i := range snaps {
		if i > 0 && snaps[i].Key == snaps[i-1].Key {
			out = append(out, SnapshotResult{Key: snaps[i].Key, Kind: snaps[i].Kind, Err: inputErr("snapshot %q appears twice", snaps[i].Key)})
			continue
		}
		out = append(out, e.isolated(&snaps[i], def))
	}
	return out
}

// isolated builds one snapshot; when it is inconsistent the result carries the error and any document or
// DERIVED_FROM pair the snapshot minted is rolled back, so the default chain and other snapshots are unaffected.
func (e *engine) isolated(s *Snapshot, def []Member) SnapshotResult {
	nd := len(e.derived)
	before := make(map[core.DocUID]bool, len(e.docs))
	for u := range e.docs {
		before[u] = true
	}
	r, err := e.snapshot(s, def)
	if err == nil {
		return r
	}
	for u := range e.docs {
		if !before[u] {
			delete(e.docs, u)
		}
	}
	e.derived = e.derived[:nd]
	return SnapshotResult{Key: s.Key, Kind: s.Kind, Err: err}
}

func (e *engine) snapshot(s *Snapshot, def []Member) (SnapshotResult, error) {
	switch s.Kind {
	case KindBranch:
		if len(s.Uncommitted) > 0 {
			return SnapshotResult{}, inputErr("snapshot %q is a branch but has uncommitted changes", s.Key)
		}
	case KindWorktree:
	default:
		return SnapshotResult{}, inputErr("snapshot %q has unknown kind %q", s.Key, s.Kind)
	}
	st := &snapState{
		e: e, s: s, cur: make(map[string]*smem, len(def)), here: make(map[core.DocUID]bool, len(def)),
		left: map[string][]gone{}, removed: map[core.DocUID]gone{},
	}
	for _, m := range def {
		st.cur[m.Path] = &smem{d: e.docs[m.UID], blob: m.Blob, status: StatusClean, last: m.LastChanged}
		st.here[m.UID] = true
	}
	if err := st.apply(s.Committed, false); err != nil {
		return SnapshotResult{}, err
	}
	if err := st.apply(s.Uncommitted, true); err != nil {
		return SnapshotResult{}, err
	}
	return SnapshotResult{Key: s.Key, Kind: s.Kind, Members: st.members(def)}, nil
}

func sortedSnapChanges(cs []SnapChange) []SnapChange {
	out := slices.Clone(cs)
	slices.SortFunc(out, func(a, b SnapChange) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.OldPath, b.OldPath), cmp.Compare(a.Status, b.Status))
	})
	return out
}

// apply lays one layer of changes over the snapshot: removals, then modifications, then additions.
func (st *snapState) apply(changes []SnapChange, uncommitted bool) error {
	key := st.s.Key
	changes = sortedSnapChanges(changes)
	srcs := map[string]*doc{}
	for _, ch := range changes {
		if ch.Status == lineage.Copied {
			m := st.cur[ch.OldPath]
			if m == nil {
				return inputErr("snapshot %q: copy source %s has no document", key, ch.OldPath)
			}
			srcs[ch.Path] = m.d
		}
	}
	moved := map[string]*smem{}
	for _, ch := range changes {
		switch ch.Status {
		case lineage.Deleted:
			m := st.cur[ch.Path]
			if m == nil {
				return inputErr("snapshot %q deletes %s, which has no document", key, ch.Path)
			}
			delete(st.cur, ch.Path)
			delete(st.here, m.d.meta.UID)
			g := gone{d: m.d, blob: m.blob, uncommitted: uncommitted, last: m.last}
			if !uncommitted {
				g.last = ch.LastChanged
			}
			st.left[ch.Path] = append(st.left[ch.Path], g)
			st.removed[m.d.meta.UID] = g
		case lineage.Renamed:
			m := st.cur[ch.OldPath]
			if m == nil {
				return inputErr("snapshot %q renames %s, which has no document", key, ch.OldPath)
			}
			delete(st.cur, ch.OldPath)
			moved[ch.Path] = m
		case lineage.Added, lineage.Copied, lineage.Modified, lineage.TypeChg:
		default:
			return inputErr("snapshot %q: unknown change status %q for %s", key, ch.Status, ch.Path)
		}
	}
	for _, ch := range changes {
		if ch.Status == lineage.Modified || ch.Status == lineage.TypeChg {
			m := st.cur[ch.Path]
			if m == nil {
				return inputErr("snapshot %q modifies %s, which has no document", key, ch.Path)
			}
			m.blob = ch.Blob
			touch(m, &ch, uncommitted)
		}
	}
	for _, ch := range changes {
		if !isAdd(ch.Status) {
			continue
		}
		if st.cur[ch.Path] != nil {
			return inputErr("snapshot %q adds %s, which already has a document", key, ch.Path)
		}
		if ch.Status == lineage.Renamed {
			m := moved[ch.Path]
			m.blob = ch.Blob
			touch(m, &ch, uncommitted)
			st.cur[ch.Path] = m
			continue
		}
		if err := st.addNew(&ch, uncommitted, srcs[ch.Path]); err != nil {
			return err
		}
	}
	return nil
}

func touch(m *smem, ch *SnapChange, uncommitted bool) {
	if !uncommitted {
		m.last = ch.LastChanged
		return
	}
	if m.status != StatusUntracked {
		m.status = StatusModified
	}
}

// addNew gives an added path its identity: a doc it restores, else a new b_ (committed) or p_ (uncommitted).
func (st *snapState) addNew(ch *SnapChange, uncommitted bool, copySrc *doc) error {
	m := &smem{blob: ch.Blob, status: StatusClean, last: ch.LastChanged}
	if uncommitted {
		m.status, m.last = StatusUntracked, ""
	}
	m.d = st.restore(ch.Path, ch.Blob)
	if m.d == nil {
		d, err := st.mint(ch, uncommitted)
		if err != nil {
			return err
		}
		m.d = d
		if copySrc != nil {
			commit := ch.LastChanged
			if uncommitted {
				commit = ""
			}
			st.e.derived = append(st.e.derived, Derived{Doc: d.meta.UID, From: copySrc.meta.UID, Commit: commit, Snapshot: st.s.Key})
		}
	}
	uid := m.d.meta.UID
	if st.here[uid] {
		return inputErr("snapshot %q holds %s twice (at %s)", st.s.Key, uid, ch.Path)
	}
	st.here[uid] = true
	delete(st.removed, uid)
	st.cur[ch.Path] = m
	return nil
}

// restore finds a doc that was at p and had blob: first one this snapshot removed there, then one the default
// chain deleted there. It takes the found doc out of the snapshot's removed lists.
func (st *snapState) restore(p, blob string) *doc {
	ls := st.left[p]
	for j, g := range slices.Backward(ls) {

		_, had := g.d.blobs[blob]
		if !st.here[g.d.meta.UID] && (g.blob == blob || (g.d.chain && had)) {
			st.left[p] = slices.Delete(ls, j, j+1)
			return g.d
		}
	}
	ds := st.e.departed[p]
	for _, d := range slices.Backward(ds) {
		d := d.d
		if _, had := d.blobs[blob]; had && !st.here[d.meta.UID] {
			return d
		}
	}
	// A default doc that left p by a rename or lineage link (the snapshot forked before that) shows up here
	// with exactly the blob it had at p.
	hs := st.e.history[p]
	for _, h := range slices.Backward(hs) {
		if h.blob == blob && !st.here[h.d.meta.UID] {
			return h.d
		}
	}
	return nil
}

func (st *snapState) mint(ch *SnapChange, uncommitted bool) (*doc, error) {
	rp, err := core.ParseRepoPath(ch.Path)
	if err != nil {
		return nil, inputErr("snapshot %q: %v", st.s.Key, err)
	}
	var uid core.DocUID
	var created int64
	switch {
	case uncommitted:
		if ch.FirstSeen == 0 {
			return nil, inputErr("snapshot %q: uncommitted %s has no first_seen", st.s.Key, ch.Path)
		}
		uid = core.ProvisionalDocUID(st.e.in.RepoID, rp, time.UnixMilli(ch.FirstSeen))
		created = ch.FirstSeen / 1000
	case st.s.FirstOwnCommit == "":
		return nil, inputErr("snapshot %q adds committed %s but has no first own commit", st.s.Key, ch.Path)
	default:
		uid = core.BranchOnlyDocUID(st.e.in.RepoID, rp, st.s.FirstOwnCommit)
	}
	if d := st.e.docs[uid]; d != nil {
		return d, nil
	}
	d := &doc{
		meta:  Document{UID: uid, OriginPath: ch.Path, Basis: BasisGit, CreatedTime: created},
		path:  ch.Path,
		blobs: map[string]struct{}{},
		open:  map[string]int{},
	}
	st.e.docs[uid] = d
	return d, nil
}

func (st *snapState) members(def []Member) []Member {
	tip := make(map[core.DocUID]Member, len(def))
	for _, m := range def {
		tip[m.UID] = m
	}
	out := make([]Member, 0, len(st.cur)+len(st.removed))
	for p, m := range st.cur {
		div := DivAdded
		if t, ok := tip[m.d.meta.UID]; ok {
			div = DivModified
			if t.Path == p && t.Blob == m.blob {
				div = Same
			}
		}
		out = append(out, Member{
			UID: m.d.meta.UID, Path: p, Blob: m.blob, Present: true, Status: m.status, Diverges: div, LastChanged: m.last,
		})
	}
	for _, t := range def {
		if st.here[t.UID] || st.cur[t.Path] != nil {
			// A present member owns the path: snapshot_documents is unique on (snapshot, path).
			continue
		}
		g := st.removed[t.UID]
		status := StatusClean
		if g.uncommitted {
			status = StatusModified
		}
		out = append(out, Member{
			UID: t.UID, Path: t.Path, Blob: t.Blob, Status: status, Diverges: DivMissing, LastChanged: g.last,
		})
	}
	slices.SortFunc(out, func(a, b Member) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), presentFirst(a.Present, b.Present), a.UID.Compare(b.UID))
	})
	return out
}

// presentFirst orders a present member before a missing one at the same path.
func presentFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}
