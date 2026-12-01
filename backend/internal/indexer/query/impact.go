package query

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/impact"
	"plumb.app/backend/internal/engines/linkres"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/records/index"
)

// reverseEdgeCap is the most inbound edges read for one node (S10: bounded work): five pages of the store maximum.
const reverseEdgeCap = 5 * store.MaxLimit

// ImpactRequest names what changed. Seeds are combined: Nodes as given, Paths as file nodes (plus the document at
// the path), Range from the Source diff, WorkingTree from the Source status of that worktree.
type ImpactRequest struct {
	// Snapshot is the snapshot to read; the zero value means the service's default.
	Snapshot store.SnapshotKey
	Nodes    []engine.Node
	Paths    []string
	// Range is a commit range (base..tip); both must be set to use it. A zero base means the empty tree.
	RangeBase, RangeTip core.ObjectID
	UseRange            bool
	// WorkingTree is the absolute path of a worktree whose uncommitted changes are the seeds.
	WorkingTree string
	// MaxDocHops is as impact.Input; Limit bounds the items (Bound applies).
	MaxDocHops int
	Limit      int
}

// ImpactResult is the grouped report and the seeds that were used.
type ImpactResult struct {
	Seeds  []engine.Node
	Report impact.Report
}

// graphView is what the impact APIs read; tests give fakes.
type graphView struct {
	graph store.GraphReader
	docs  store.DocumentReader
	score store.ScoreReader
}

func (s *Service) view(ctx context.Context) (*graphView, error) {
	x, err := s.d.Files.Index(ctx, s.d.RepoID)
	if err != nil {
		return nil, fmt.Errorf("query: open index: %w", err)
	}
	db := x.DB()
	id := s.d.RepoID.String()
	g, err := index.NewGraph(db, id)
	if err != nil {
		return nil, err
	}
	d, err := index.NewDocuments(db, id)
	if err != nil {
		return nil, err
	}
	sc, err := index.NewScores(db, id)
	if err != nil {
		return nil, err
	}
	return &graphView{graph: g, docs: d, score: sc}, nil
}

// Impact answers what a change reaches: documents ranked and grouped Direct / Structural (Semantic stays empty
// without AI).
func (s *Service) Impact(ctx context.Context, req *ImpactRequest) (ImpactResult, error) {
	v, err := s.view(ctx)
	if err != nil {
		return ImpactResult{}, err
	}
	key := req.Snapshot
	if key == (store.SnapshotKey{}) {
		key = s.d.Default
	}
	paths := slices.Clone(req.Paths)
	if req.UseRange {
		for ch, err := range s.d.Source.Diff(ctx, req.RangeBase, req.RangeTip) {
			if err != nil {
				return ImpactResult{}, fmt.Errorf("query: diff: %w", err)
			}
			paths = append(paths, ch.Path.String())
			if !ch.OldPath.IsZero() {
				paths = append(paths, ch.OldPath.String())
			}
			if len(paths) > store.MaxLimit*10 {
				return ImpactResult{}, errors.New("query: range changes too many files to analyse; narrow the range")
			}
		}
	}
	if req.WorkingTree != "" {
		for st, err := range s.d.Source.Status(ctx, req.WorkingTree) {
			if err != nil {
				return ImpactResult{}, fmt.Errorf("query: status: %w", err)
			}
			paths = append(paths, st.Path.String())
		}
	}
	return v.impact(ctx, key, req.Nodes, paths, req.MaxDocHops, req.Limit)
}

func (v *graphView) impact(ctx context.Context, key store.SnapshotKey, nodes []engine.Node, paths []string, hops, limit int) (ImpactResult, error) {
	seeds, err := v.seeds(ctx, key, nodes, paths)
	if err != nil {
		return ImpactResult{}, err
	}
	in, err := v.input(ctx, key, seeds, hops, Bound(limit))
	if err != nil {
		return ImpactResult{}, err
	}
	return ImpactResult{Seeds: seeds, Report: impact.Impact(in.input())}, nil
}

// seeds turns paths into file nodes plus the document at each path, and dedupes in a stable order.
func (v *graphView) seeds(ctx context.Context, key store.SnapshotKey, nodes []engine.Node, paths []string) ([]engine.Node, error) {
	seeds := slices.Clone(nodes)
	for _, p := range paths {
		seeds = append(seeds, engine.Node{Kind: engine.NodeFile, ID: p})
		rp, err := core.ParseRepoPath(p)
		if err != nil {
			continue
		}
		rec, err := v.docs.DocumentAt(ctx, key, rp)
		switch {
		case errors.Is(err, store.ErrNotFound):
		case err != nil:
			return nil, err
		default:
			seeds = append(seeds, engine.Node{Kind: engine.NodeDoc, ID: rec.Doc.String()})
		}
	}
	slices.SortFunc(seeds, func(a, b engine.Node) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
	})
	return slices.Compact(seeds), nil
}

// run is one impact run's prepared state: reverse edges are read lazily and the first read error is kept.
type run struct {
	v     *graphView
	key   store.SnapshotKey
	seeds []engine.Node
	hops  int
	limit int
	info  map[string]impact.DocInfo
	err   error
}

func (r *run) input() *impact.Input {
	return &impact.Input{
		Seeds: r.seeds, MaxDocHops: r.hops, Limit: r.limit,
		Reverse: r.reverse,
		Docs: func(id string) (impact.DocInfo, bool) {
			d, ok := r.info[id]
			return d, ok
		},
	}
}

func (r *run) reverse(n engine.Node) []engine.Edge {
	if r.err != nil {
		return nil
	}
	var out []engine.Edge
	var page store.Page
	page.Limit = store.MaxLimit
	for len(out) < reverseEdgeCap {
		recs, next, err := r.v.graph.Inbound(context.Background(), r.key, n, page)
		if err != nil {
			r.err = err
			return nil
		}
		for i := range recs {
			out = append(out, recs[i].Edge)
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	return out
}

// input runs the traversal once to learn which documents it reaches, loads only those documents' facts, and
// returns the run ready for the real pass.
func (v *graphView) input(ctx context.Context, key store.SnapshotKey, seeds []engine.Node, hops, limit int) (*run, error) {
	r := &run{v: v, key: key, seeds: seeds, hops: hops, limit: limit}
	probe := r.input()
	probe.Limit = 0
	probe.Docs = func(string) (impact.DocInfo, bool) { return impact.DocInfo{}, true }
	reached := impact.Impact(probe)
	if r.err != nil {
		return nil, r.err
	}
	want := map[string]bool{}
	for _, it := range reached.All() {
		want[it.Node.ID] = true
	}
	info, err := v.docInfo(ctx, key, want)
	if err != nil {
		return nil, err
	}
	r.info = info
	return r, nil
}

// docInfo scans the snapshot's documents and scores (paged, stopping when every wanted document is found).
func (v *graphView) docInfo(ctx context.Context, key store.SnapshotKey, want map[string]bool) (map[string]impact.DocInfo, error) {
	info := map[string]impact.DocInfo{}
	if len(want) == 0 {
		return info, nil
	}
	var page store.Page
	page.Limit = store.MaxLimit
	for {
		recs, next, err := v.docs.SnapshotDocuments(ctx, key, page)
		if err != nil {
			return nil, err
		}
		for i := range recs {
			if id := recs[i].Doc.String(); want[id] {
				info[id] = impact.DocInfo{Path: recs[i].Path.String(), Intent: recs[i].Intent, Authority: store.DefaultAuthority}
			}
		}
		if next == "" || len(info) == len(want) {
			break
		}
		page.Cursor = next
	}
	page = store.Page{Limit: store.MaxLimit}
	found := 0
	for {
		recs, next, err := v.score.DocScores(ctx, key, page)
		if err != nil {
			return nil, err
		}
		for i := range recs {
			id := recs[i].Doc.String()
			if d, ok := info[id]; ok {
				d.Authority = recs[i].Authority
				info[id] = d
				found++
			}
		}
		if next == "" || found == len(info) {
			break
		}
		page.Cursor = next
	}
	return info, nil
}

// LinkSource gives the links of the document at a path, for the simulation's re-resolution. M8's wiring supplies it
// from the stored contents (ContentReader.Links).
type LinkSource interface {
	Links(ctx context.Context, docPath string) ([]impact.Ref, error)
}

// SimulateRequest is a hypothetical removal (RenameTo empty) or rename of one path.
type SimulateRequest struct {
	Snapshot store.SnapshotKey
	Path     string
	RenameTo string
	// Oracle is the snapshot's link oracle as the links pass builds it; the overlay never changes it.
	Oracle linkres.Oracle
	Links  LinkSource
	// MaxDocHops and Limit as in ImpactRequest.
	MaxDocHops int
	Limit      int
}

// Simulate answers what removing or renaming one node would break: the references that stop resolving and the
// impacted documents by tier. Nothing is persisted.
func (s *Service) Simulate(ctx context.Context, req *SimulateRequest) (impact.SimReport, error) {
	v, err := s.view(ctx)
	if err != nil {
		return impact.SimReport{}, err
	}
	key := req.Snapshot
	if key == (store.SnapshotKey{}) {
		key = s.d.Default
	}
	return v.simulate(ctx, key, req)
}

func (v *graphView) simulate(ctx context.Context, key store.SnapshotKey, req *SimulateRequest) (impact.SimReport, error) {
	if req.Path == "" || req.Oracle == nil || req.Links == nil {
		return impact.SimReport{}, errors.Join(ErrDeps, errors.New("simulate needs a path, an oracle and a link source"))
	}
	seeds, err := v.seeds(ctx, key, nil, []string{req.Path})
	if err != nil {
		return impact.SimReport{}, err
	}
	r, err := v.input(ctx, key, seeds, req.MaxDocHops, Bound(req.Limit))
	if err != nil {
		return impact.SimReport{}, err
	}
	// Referrers: the documents with a direct edge into a seed, which are the ones to re-resolve.
	refDocs := map[string]bool{}
	for _, sd := range seeds {
		for _, e := range r.reverse(sd) {
			if e.Src.Kind == engine.NodeDoc {
				refDocs[e.Src.ID] = true
			}
		}
	}
	if r.err != nil {
		return impact.SimReport{}, r.err
	}
	info, err := v.docInfo(ctx, key, refDocs)
	if err != nil {
		return impact.SimReport{}, err
	}
	ids := make([]string, 0, len(info))
	for id := range info {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var referrers []impact.Referrer
	for _, id := range ids {
		links, err := req.Links.Links(ctx, info[id].Path)
		if err != nil {
			return impact.SimReport{}, err
		}
		referrers = append(referrers, impact.Referrer{Doc: engine.Node{Kind: engine.NodeDoc, ID: id}, Path: info[id].Path, Links: links})
	}
	return impact.Simulate(&impact.SimInput{
		Seeds: seeds, Path: req.Path, RenameTo: req.RenameTo, Base: req.Oracle, Referrers: referrers,
		Impact: *r.input(),
	}), nil
}
