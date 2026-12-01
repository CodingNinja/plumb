package docs

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/attribution"
	"plumb.app/backend/internal/engines/docid"
	"plumb.app/backend/internal/store"
)

// revKey names a revision: (document, commit).
type revKey struct{ doc, commit string }

// output is every row one run writes, in the store's shapes.
type output struct {
	docs []store.DocumentRecord // by uid
	revs map[revKey]store.RevisionRecord
	// revOrder is the revisions in chain order, the order they are written in.
	revOrder []revKey
	bursts   []store.BurstRecord
	edges    []store.LineageEdge
	snaps    map[store.SnapshotKey][]store.SnapshotDocumentRecord
	snapKeys []store.SnapshotKey // the default first, then the order of the snapshot list
	// pending is the uncommitted new paths whose first sighting must stay stored.
	pending map[core.RepoPath]bool
}

func (o *output) hasDoc(uid string) bool {
	_, ok := slices.BinarySearchFunc(o.docs, uid, func(d store.DocumentRecord, u string) int {
		return strings.Compare(d.UID.String(), u)
	})
	return ok
}

// output converts the engine result into store records.
func (p *Pass) output(ctx context.Context, res *docid.Result, def *store.Snapshot, sn *snapSet) (*output, error) {
	out := &output{
		revs: map[revKey]store.RevisionRecord{}, snaps: map[store.SnapshotKey][]store.SnapshotDocumentRecord{},
		pending: map[core.RepoPath]bool{},
	}
	if err := p.documents(res, out); err != nil {
		return nil, err
	}
	for i := range res.Revisions {
		r := &res.Revisions[i]
		rec, err := revision(r)
		if err != nil {
			return nil, err
		}
		k := revKey{r.UID.String(), r.Commit}
		out.revs[k] = rec
		out.revOrder = append(out.revOrder, k)
	}
	out.bursts = bursts(res, def.Key.Name, out)
	seenEdge := map[[2]string]bool{}
	for _, d := range res.Derived {
		k := [2]string{d.Doc.String(), d.From.String()}
		if d.Snapshot != "" || d.Doc == d.From || seenEdge[k] {
			continue // the store keeps the default snapshot's lineage only
		}
		seenEdge[k] = true
		out.edges = append(out.edges, store.LineageEdge{
			Type: store.EdgeDerivedFrom, Src: d.Doc, Dst: d.From, Tier: store.TierDirect, Confidence: 1,
		})
	}
	if err := p.memberships(ctx, res, def, sn, out); err != nil {
		return nil, err
	}
	for rp := range sn.pending {
		out.pending[rp] = true
	}
	return out, nil
}

func (p *Pass) documents(res *docid.Result, out *output) error {
	paths := map[core.DocUID][]docid.DocPath{}
	for _, dp := range res.Paths {
		paths[dp.UID] = append(paths[dp.UID], dp)
	}
	for i := range res.Documents {
		d := &res.Documents[i]
		rec := store.DocumentRecord{
			UID: d.UID, Basis: store.LineageBasis(d.Basis), CreatedByAgent: d.CreatedAgent,
		}
		var err error
		if rec.OriginPath, err = core.ParseRepoPath(d.OriginPath); err != nil {
			return fmt.Errorf("docs: document %s origin path: %w", d.UID, err)
		}
		if rec.Origin, err = parseCommit(d.OriginCommit); err != nil {
			return err
		}
		if d.CreatedTime > 0 {
			rec.Created = time.Unix(d.CreatedTime, 0).UTC()
		}
		ps := paths[d.UID]
		if len(ps) > store.MaxDocumentPaths {
			p.log.Warn("docs pass: document has more paths than the store keeps; the oldest are left out",
				"doc", d.UID.String(), "paths", len(ps))
			ps = ps[len(ps)-store.MaxDocumentPaths:]
		}
		current := rec.OriginPath
		for _, dp := range ps {
			sp := store.DocumentPath{Via: store.PathVia(dp.Via)}
			if sp.Path, err = core.ParseRepoPath(dp.Path); err != nil {
				return fmt.Errorf("docs: document %s path: %w", d.UID, err)
			}
			if sp.From, err = parseCommit(dp.FromCommit); err != nil {
				return err
			}
			if sp.To, err = parseCommit(dp.ToCommit); err != nil {
				return err
			}
			if dp.Via != docid.ViaAdd && dp.Similarity > 0 {
				s := dp.Similarity
				sp.Similarity = &s
			}
			rec.Paths = append(rec.Paths, sp)
			current = sp.Path
		}
		rec.AdapterID = p.d.AdapterFor(current)
		out.docs = append(out.docs, rec)
	}
	slices.SortFunc(out.docs, func(a, b store.DocumentRecord) int { return a.UID.Compare(b.UID) })
	return nil
}

func revision(r *docid.Revision) (store.RevisionRecord, error) {
	rec := store.RevisionRecord{Doc: r.UID, Change: store.RevisionChange(r.Change)}
	var err error
	if rec.Commit, err = parseCommit(r.Commit); err != nil {
		return rec, err
	}
	if rec.Path, err = core.ParseRepoPath(r.Path); err != nil {
		return rec, fmt.Errorf("docs: revision path: %w", err)
	}
	if r.OldPath != "" {
		if rec.OldPath, err = core.ParseRepoPath(r.OldPath); err != nil {
			return rec, fmt.Errorf("docs: revision old path: %w", err)
		}
	}
	if rec.Content, err = parseBlob(r.Blob); err != nil {
		return rec, err
	}
	if rec.PrevContent, err = parseBlob(r.PrevBlob); err != nil {
		return rec, err
	}
	if r.LinesKnown {
		added, deleted := r.LinesAdded, r.LinesDeleted
		rec.LinesAdded, rec.LinesDeleted = &added, &deleted
	}
	return rec, nil
}

// bursts groups the agent-created documents of the default chain (§10.2). A burst member is the document's
// "added" revision, so documents without one (b_ and p_) cannot join.
func bursts(res *docid.Result, branch string, out *output) []store.BurstRecord {
	var created []attribution.Created
	origin := map[core.DocUID]core.ObjectID{}
	for i := range res.Documents {
		d := &res.Documents[i]
		if d.OriginCommit == "" || d.CreatedAgent == "" {
			continue
		}
		if _, ok := out.revs[revKey{d.UID.String(), d.OriginCommit}]; !ok {
			continue
		}
		created = append(created, attribution.Created{Doc: d.UID, Branch: branch, Agent: d.CreatedAgent, Created: d.CreatedTime})
		origin[d.UID] = out.revs[revKey{d.UID.String(), d.OriginCommit}].Commit
	}
	var recs []store.BurstRecord
	for _, b := range attribution.Bursts(created) {
		rec := store.BurstRecord{
			Started: time.Unix(b.Started, 0).UTC(), Ended: time.Unix(b.Ended, 0).UTC(), AgentKind: b.Agent, Branch: b.Branch,
		}
		for _, uid := range b.Members {
			rec.Members = append(rec.Members, store.BurstMember{Doc: uid, Commit: origin[uid]})
		}
		recs = append(recs, rec)
	}
	return recs
}

// memberships builds the snapshot_documents rows: the default snapshot's documents and each other snapshot's.
// snapshot_documents.content_id must name a stored content, so a member whose blob the content pass has not
// stored (yet) is left out until a later run.
func (p *Pass) memberships(ctx context.Context, res *docid.Result, def *store.Snapshot, sn *snapSet, out *output) error {
	var blobs []string
	for _, m := range res.Default {
		blobs = append(blobs, m.Blob)
	}
	for _, s := range res.Snapshots {
		for _, m := range s.Members {
			blobs = append(blobs, m.Blob)
		}
	}
	stored, err := p.storedContents(ctx, blobs)
	if err != nil {
		return err
	}
	skipped := 0
	add := func(key store.SnapshotKey, m *docid.Member, div store.Divergence) error {
		if !m.Present { // a default document this snapshot deleted is not a document of the snapshot
			return nil
		}
		if !stored[m.Blob] {
			skipped++
			return nil
		}
		rec := store.SnapshotDocumentRecord{Doc: m.UID, Status: store.FileStatus(m.Status), Diverges: div}
		if m.Status == "" {
			rec.Status = store.FileClean
		}
		var err error
		if rec.Path, err = core.ParseRepoPath(m.Path); err != nil {
			return fmt.Errorf("docs: member path: %w", err)
		}
		if rec.Content, err = parseBlob(m.Blob); err != nil {
			return err
		}
		if rec.LastChanged, err = parseCommit(m.LastChanged); err != nil {
			return err
		}
		out.snaps[key] = append(out.snaps[key], rec)
		return nil
	}
	out.snapKeys = append(out.snapKeys, def.Key)
	out.snaps[def.Key] = nil
	for i := range res.Default {
		if err := add(def.Key, &res.Default[i], store.DivergeNone); err != nil {
			return err
		}
	}
	for _, s := range res.Snapshots {
		key, ok := sn.keys[s.Key]
		if !ok {
			return fmt.Errorf("docs: doc identity returned unknown snapshot %q", s.Key)
		}
		if s.Err != nil {
			p.log.WarnContext(ctx, "docs pass: snapshot input is inconsistent; it gets no documents this run",
				"snapshot", s.Key, "err", s.Err.Error())
		}
		div := func(m *docid.Member) store.Divergence { return store.Divergence(m.Diverges) }
		if key == def.Key { // a plain folder: its one snapshot is the default one, so it diverges from nothing
			div = func(*docid.Member) store.Divergence { return store.DivergeNone }
		} else {
			out.snapKeys = append(out.snapKeys, key)
			out.snaps[key] = nil
		}
		for i := range s.Members {
			if err := add(key, &s.Members[i], div(&s.Members[i])); err != nil {
				return err
			}
		}
	}
	if skipped > 0 {
		p.log.InfoContext(ctx, "docs pass: snapshot documents without a stored content left out", "count", skipped)
	}
	return nil
}

// storedContents reports which blobs have a stored content row.
func (p *Pass) storedContents(ctx context.Context, blobs []string) (map[string]bool, error) {
	set := map[string]bool{}
	for _, b := range blobs {
		set[b] = false
	}
	var oids []core.ContentOID
	for _, b := range slices.Sorted(maps.Keys(set)) {
		oid, err := parseBlob(b)
		if err != nil {
			return nil, err
		}
		if !oid.IsZero() {
			oids = append(oids, oid)
		}
	}
	for chunk := range slices.Chunk(oids, store.MaxLimit) {
		got, err := p.d.Content.Signals(ctx, chunk)
		if err != nil {
			return nil, fmt.Errorf("docs: stored contents: %w", err)
		}
		for oid := range got {
			set[oid.String()] = true
		}
	}
	return set, nil
}

func parseCommit(s string) (core.ObjectID, error) {
	if s == "" {
		return core.ObjectID{}, nil
	}
	oid, err := core.ParseObjectID(s)
	if err != nil {
		return oid, fmt.Errorf("docs: commit %q: %w", s, err)
	}
	return oid, nil
}

func parseBlob(s string) (core.ContentOID, error) {
	if s == "" {
		return core.ContentOID{}, nil
	}
	oid, err := core.ParseContentOID(s)
	if err != nil {
		return oid, fmt.Errorf("docs: blob %q: %w", s, err)
	}
	return oid, nil
}
