package docid

import (
	"cmp"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/lineage"
)

// doc is the engine's working state for one document.
type doc struct {
	meta  Document
	path  string              // the path it last arrived at
	blobs map[string]struct{} // every blob it has had on the default chain
	last  string              // newest commit that changed it
	open  map[string]int      // path -> index of its open row in engine.paths
	chain bool                // born on the default chain
}

// slot is a live default-chain path.
type slot struct {
	d    *doc
	blob string
}

// at names one side of a change: a chain index and a path.
type at struct {
	idx  int
	path string
}

func side(path, blob string) lineage.Side { return lineage.Side{Path: path, Blob: blob} }

// link is a lineage link resolved to the chain indexes of its add and its delete.
type link struct {
	from, to       lineage.Side
	via            Via
	sim            float64
	addIdx, delIdx int
	d              *doc // the doc the link continues, known once its delete or add is processed
}

type engine struct {
	in       *Input
	idx      map[string]int // commit oid -> chain index
	boundary map[string]bool
	docs     map[core.DocUID]*doc
	alive    map[string]*slot
	departed map[string][]slot // docs deleted at a path and not restored, oldest first
	history  map[string][]slot // every (doc, blob) the default chain ever had at a path, oldest first
	byAdd    map[at]*link
	byDel    map[at]*link
	copies   map[at]string // add -> copy source path
	paths    []DocPath
	revs     []Revision
	derived  []Derived
}

// Build computes document identities, paths, revisions, DERIVED_FROM pairs and snapshot membership.
func Build(in *Input) (Result, error) {
	e := &engine{
		in:       in,
		idx:      make(map[string]int, len(in.Chain)),
		boundary: make(map[string]bool, len(in.Boundaries)),
		docs:     map[core.DocUID]*doc{},
		alive:    map[string]*slot{},
		departed: map[string][]slot{},
		history:  map[string][]slot{},
		byAdd:    map[at]*link{},
		byDel:    map[at]*link{},
		copies:   map[at]string{},
	}
	if in.Shallow {
		for _, b := range in.Boundaries {
			e.boundary[b] = true
		}
	}
	if err := e.index(); err != nil {
		return Result{}, err
	}
	for i := range in.Chain {
		if err := e.commit(i); err != nil {
			return Result{}, err
		}
	}
	def := e.defaultMembers()
	return e.result(def, e.snapshots(def)), nil
}

func inputErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInput, fmt.Sprintf(format, args...))
}

func deletedBlob(ch *lineage.Change) string {
	if ch.OldBlob != "" {
		return ch.OldBlob
	}
	return ch.Blob
}

func isAdd(s lineage.Status) bool {
	return s == lineage.Added || s == lineage.Copied || s == lineage.Renamed
}

// nearest returns the largest index in the ascending list that is <= k, or -1.
func nearest(list []int, k int) int {
	n, found := slices.BinarySearch(list, k)
	if found {
		return k
	}
	if n == 0 {
		return -1
	}
	return list[n-1]
}

// index resolves every lineage link and copy to the chain indexes of the changes it pairs.
func (e *engine) index() error {
	adds := map[lineage.Side][]int{}
	dels := map[lineage.Side][]int{}
	for i, c := range e.in.Chain {
		if _, dup := e.idx[c.OID]; dup {
			return inputErr("commit %s appears twice in the chain", c.OID)
		}
		e.idx[c.OID] = i
		for _, ch := range c.Changes {
			switch ch.Status {
			case lineage.Added, lineage.Copied:
				adds[side(ch.Path, ch.Blob)] = append(adds[side(ch.Path, ch.Blob)], i)
			case lineage.Renamed:
				adds[side(ch.Path, ch.Blob)] = append(adds[side(ch.Path, ch.Blob)], i)
				dels[side(ch.OldPath, ch.OldBlob)] = append(dels[side(ch.OldPath, ch.OldBlob)], i)
			case lineage.Deleted:
				k := side(ch.Path, deletedBlob(&ch.Change))
				dels[k] = append(dels[k], i)
			case lineage.Modified, lineage.TypeChg:
			default:
				return inputErr("commit %s: unknown change status %q for %s", c.OID, ch.Status, ch.Path)
			}
		}
	}
	for _, l := range e.in.Lineage.Links {
		k, ok := e.idx[l.Commit]
		if !ok {
			return inputErr("lineage link %s -> %s names commit %s, not on the chain", l.From.Path, l.To.Path, l.Commit)
		}
		ai := nearest(adds[l.To], k)
		di := nearest(dels[l.From], k)
		if ai < 0 || di < 0 {
			return inputErr("lineage link %s -> %s at %s matches no add and delete", l.From.Path, l.To.Path, l.Commit)
		}
		if err := e.register(&link{from: l.From, to: l.To, via: Via(l.Via), sim: l.Similarity, addIdx: ai, delIdx: di}); err != nil {
			return err
		}
	}
	for i, c := range e.in.Chain {
		for _, ch := range c.Changes {
			if ch.Status != lineage.Renamed || e.byAdd[at{i, ch.Path}] != nil || e.byDel[at{i, ch.OldPath}] != nil {
				continue
			}
			l := &link{
				from: lineage.Side{Path: ch.OldPath, Blob: ch.OldBlob}, to: lineage.Side{Path: ch.Path, Blob: ch.Blob},
				via: ViaGitRename, sim: float64(ch.Similarity) / 100, addIdx: i, delIdx: i,
			}
			if err := e.register(l); err != nil {
				return err
			}
		}
	}
	for _, cp := range e.in.Lineage.Copies {
		k, ok := e.idx[cp.Commit]
		if !ok {
			return inputErr("copy %s -> %s names commit %s, not on the chain", cp.From.Path, cp.To.Path, cp.Commit)
		}
		ai := nearest(adds[cp.To], k)
		if ai < 0 {
			return inputErr("copy %s -> %s at %s matches no add", cp.From.Path, cp.To.Path, cp.Commit)
		}
		if err := e.registerCopy(at{ai, cp.To.Path}, cp.From.Path); err != nil {
			return err
		}
	}
	for i, c := range e.in.Chain {
		for _, ch := range c.Changes {
			if ch.Status == lineage.Copied {
				if _, ok := e.copies[at{i, ch.Path}]; !ok {
					e.copies[at{i, ch.Path}] = ch.OldPath
				}
			}
		}
	}
	return nil
}

func (e *engine) register(l *link) error {
	a, d := at{l.addIdx, l.to.Path}, at{l.delIdx, l.from.Path}
	if e.byAdd[a] != nil || e.byDel[d] != nil {
		return inputErr("two lineage links share the add of %s or the delete of %s", l.to.Path, l.from.Path)
	}
	e.byAdd[a], e.byDel[d] = l, l
	return nil
}

func (e *engine) registerCopy(a at, from string) error {
	if prev, ok := e.copies[a]; ok && prev != from {
		return inputErr("%s is a copy of both %s and %s", a.path, prev, from)
	}
	e.copies[a] = from
	return nil
}

func (e *engine) checkParents(i int) (root bool, err error) {
	c := &e.in.Chain[i]
	if i == 0 {
		if len(c.Parents) > 0 && !e.boundary[c.OID] {
			return false, inputErr("chain starts at %s, which is neither a root nor the shallow boundary", c.OID)
		}
		return true, nil
	}
	if len(c.Parents) == 0 || c.Parents[0] != e.in.Chain[i-1].OID {
		return false, inputErr("commit %s: first parent is not %s", c.OID, e.in.Chain[i-1].OID)
	}
	return false, nil
}

func sortedChanges(cs []Change) []Change {
	out := slices.Clone(cs)
	slices.SortFunc(out, func(a, b Change) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.OldPath, b.OldPath), cmp.Compare(a.Status, b.Status))
	})
	return out
}

// commit applies one chain commit: removals first, then modifications, then additions, each in path order, so
// that the result does not depend on the order of the changes.
func (e *engine) commit(i int) error {
	root, err := e.checkParents(i)
	if err != nil {
		return err
	}
	c := &e.in.Chain[i]
	changes := sortedChanges(c.Changes)
	srcs := map[string]*doc{}
	for _, ch := range changes {
		if root && ch.Status != lineage.Added {
			return inputErr("commit %s has no parent on the chain, so every change must be an add (%s is %q)",
				c.OID, ch.Path, ch.Status)
		}
		if from, ok := e.copies[at{i, ch.Path}]; ok && isAdd(ch.Status) {
			s := e.alive[from]
			if s == nil {
				return inputErr("commit %s: copy source %s has no document", c.OID, from)
			}
			srcs[ch.Path] = s.d
		}
	}
	revAt := map[*doc]int{}
	for _, ch := range changes {
		if ch.Status == lineage.Deleted || ch.Status == lineage.Renamed {
			if err := e.remove(i, &ch, revAt); err != nil {
				return err
			}
		}
	}
	for _, ch := range changes {
		if ch.Status == lineage.Modified || ch.Status == lineage.TypeChg {
			s := e.alive[ch.Path]
			if s == nil {
				return inputErr("commit %s modifies %s, which has no document", c.OID, ch.Path)
			}
			e.revise(revAt, s.d, &Revision{
				Commit: c.OID, Path: ch.Path, Change: Modified, Blob: ch.Blob, PrevBlob: s.blob,
				LinesAdded: ch.LinesAdded, LinesDeleted: ch.LinesDeleted, LinesKnown: ch.LinesKnown,
			})
			s.blob = ch.Blob
			s.d.blobs[ch.Blob] = struct{}{}
			e.history[ch.Path] = append(e.history[ch.Path], slot{d: s.d, blob: ch.Blob})
			s.d.last = c.OID
		}
	}
	for _, ch := range changes {
		if isAdd(ch.Status) {
			if err := e.add(i, root && e.in.Shallow, &ch, srcs[ch.Path], revAt); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *engine) remove(i int, ch *Change, revAt map[*doc]int) error {
	oid := e.in.Chain[i].OID
	p, blob := ch.Path, deletedBlob(&ch.Change)
	if ch.Status == lineage.Renamed {
		p, blob = ch.OldPath, ch.OldBlob
	}
	s := e.alive[p]
	if s == nil {
		return inputErr("commit %s deletes %s, which has no document", oid, p)
	}
	delete(e.alive, p)
	e.closePath(s.d, p, oid)
	if l := e.byDel[at{i, p}]; l != nil {
		if l.addIdx >= i {
			l.d = s.d
		}
		if l.addIdx > i {
			// The add comes in a later commit: this commit still removed the path, so record it for readers
			// of "what changed in commit X".
			e.revise(revAt, s.d, &Revision{
				Commit: oid, Path: p, Change: Deleted, PrevBlob: cmp.Or(blob, s.blob),
				LinesAdded: ch.LinesAdded, LinesDeleted: ch.LinesDeleted, LinesKnown: ch.LinesKnown,
			})
		}
		return nil
	}
	if blob == "" {
		blob = s.blob
	}
	e.revise(revAt, s.d, &Revision{
		Commit: oid, Path: p, Change: Deleted, PrevBlob: blob,
		LinesAdded: ch.LinesAdded, LinesDeleted: ch.LinesDeleted, LinesKnown: ch.LinesKnown,
	})
	s.d.last = oid
	e.departed[p] = append(e.departed[p], slot{d: s.d, blob: blob})
	return nil
}

func (e *engine) add(i int, shallowOrigin bool, ch *Change, copySrc *doc, revAt map[*doc]int) error {
	c := &e.in.Chain[i]
	p, blob := ch.Path, ch.Blob
	if e.alive[p] != nil {
		return inputErr("commit %s adds %s, which already has a document", c.OID, p)
	}
	rev := Revision{
		Commit: c.OID, Path: p, Blob: blob,
		LinesAdded: ch.LinesAdded, LinesDeleted: ch.LinesDeleted, LinesKnown: ch.LinesKnown,
	}
	var d *doc
	l := e.byAdd[at{i, p}]
	var prev string
	if l == nil {
		d, prev = e.takeDeparted(p, blob)
	}
	switch {
	case l != nil:
		d = l.d
		if d == nil {
			s := e.alive[l.from.Path]
			if s == nil {
				return inputErr("commit %s: lineage source %s of %s has no document", c.OID, l.from.Path, p)
			}
			d = s.d
			l.d = d
		}
		rev.Change, rev.OldPath, rev.PrevBlob = Renamed, l.from.Path, l.from.Blob
		if l.from.Path == p {
			rev.Change, rev.OldPath = Restored, ""
		}
		if l.via == ViaLineageHeuristic {
			d.meta.Basis = BasisHeuristic
		}
		e.openPath(d, p, c.OID, l.via, l.sim)
	case d != nil:
		rev.Change, rev.PrevBlob = Restored, prev
		e.openPath(d, p, c.OID, ViaAdd, 0)
	default:
		rp, err := core.ParseRepoPath(p)
		if err != nil {
			return inputErr("commit %s: %v", c.OID, err)
		}
		uid := core.CommittedDocUID(c.OID, rp)
		if e.docs[uid] != nil {
			return inputErr("commit %s adds %s twice", c.OID, p)
		}
		d = &doc{
			meta: Document{
				UID: uid, OriginCommit: c.OID, OriginPath: p, Basis: BasisGit,
				CreatedTime: c.AuthorTime, CreatedAgent: c.Agent, ShallowOrigin: shallowOrigin,
			},
			blobs: map[string]struct{}{}, open: map[string]int{}, chain: true,
		}
		e.docs[uid] = d
		rev.Change = Added
		e.openPath(d, p, c.OID, ViaAdd, 0)
		if copySrc != nil {
			e.derived = append(e.derived, Derived{Doc: uid, From: copySrc.meta.UID, Commit: c.OID})
		}
	}
	d.path = p
	d.last = c.OID
	d.blobs[blob] = struct{}{}
	e.alive[p] = &slot{d: d, blob: blob}
	e.history[p] = append(e.history[p], slot{d: d, blob: blob})
	e.revise(revAt, d, &rev)
	return nil
}

// takeDeparted removes and returns the newest doc deleted at p that once had blob, with the blob it was
// deleted with; nil when there is none.
func (e *engine) takeDeparted(p, blob string) (*doc, string) {
	ds := e.departed[p]
	for j, d := range slices.Backward(ds) {
		if _, ok := d.d.blobs[blob]; ok {
			s := d
			e.departed[p] = slices.Delete(ds, j, j+1)
			return s.d, s.blob
		}
	}
	return nil, ""
}

func (e *engine) openPath(d *doc, p, oid string, via Via, sim float64) {
	d.open[p] = len(e.paths)
	e.paths = append(e.paths, DocPath{UID: d.meta.UID, Path: p, FromCommit: oid, Via: via, Similarity: sim})
}

func (e *engine) closePath(d *doc, p, oid string) {
	if j, ok := d.open[p]; ok {
		e.paths[j].ToCommit = oid
		delete(d.open, p)
	}
}

// revise records r for d, keeping one revision per (doc, commit): a second change to the same doc in one commit
// (only possible while a lineage pair holds two paths) replaces the first when it is at the doc's current path.
func (e *engine) revise(revAt map[*doc]int, d *doc, r *Revision) {
	r.UID = d.meta.UID
	if j, ok := revAt[d]; ok {
		if r.Path == d.path {
			e.revs[j] = *r
		}
		return
	}
	revAt[d] = len(e.revs)
	e.revs = append(e.revs, *r)
}

func (e *engine) defaultMembers() []Member {
	out := make([]Member, 0, len(e.alive))
	for p, s := range e.alive {
		out = append(out, Member{
			UID: s.d.meta.UID, Path: p, Blob: s.blob, Present: true, Status: StatusClean, Diverges: Same, LastChanged: s.d.last,
		})
	}
	slices.SortFunc(out, func(a, b Member) int { return cmp.Compare(a.Path, b.Path) })
	return out
}

func (e *engine) result(def []Member, snaps []SnapshotResult) Result {
	r := Result{Default: def, Snapshots: snaps, Paths: e.paths, Revisions: e.revs}
	for _, d := range e.docs {
		r.Documents = append(r.Documents, d.meta)
	}
	slices.SortFunc(r.Documents, func(a, b Document) int { return a.UID.Compare(b.UID) })
	slices.SortStableFunc(r.Paths, func(a, b DocPath) int {
		return cmp.Or(a.UID.Compare(b.UID), cmp.Compare(e.idx[a.FromCommit], e.idx[b.FromCommit]), cmp.Compare(a.Path, b.Path))
	})
	slices.SortStableFunc(r.Revisions, func(a, b Revision) int {
		return cmp.Or(cmp.Compare(e.idx[a.Commit], e.idx[b.Commit]), a.UID.Compare(b.UID))
	})
	slices.SortFunc(e.derived, func(a, b Derived) int {
		return cmp.Or(a.Doc.Compare(b.Doc), a.From.Compare(b.From), cmp.Compare(a.Snapshot, b.Snapshot), cmp.Compare(a.Commit, b.Commit))
	})
	r.Derived = slices.Compact(e.derived)
	return r
}
