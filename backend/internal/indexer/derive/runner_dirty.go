package derive

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// expandDirty returns the L1 dirty set of a batch (§10: the docs and files the batch touched plus their one-hop
// neighbours). The rule, recorded in decisions/m4-06-dirty-set.md:
//
//   - seeds: the batch's docs and files, plus the snapshot path of each batch doc and the snapshot doc at each
//     batch file;
//   - one hop out through links: the target doc and target file of every resolution of a seed doc's links
//     (link_resolutions, already re-resolved by S5 for this batch);
//   - one hop in through links: the docs whose links resolve to a seed file (InboundSources, the reverse of
//     links_target, which also names links whose target went missing);
//   - one hop either way through relationships: the doc and file ends of every stored edge (any rule, any layer)
//     leaving or entering a seed doc or seed file. These are the previous run's edges, so a removed link still
//     dirties its old target;
//   - each doc found adds its snapshot path and each file found the snapshot doc at it (the same node, not a hop).
//
// Neighbours of neighbours are not added.
func expandDirty(ctx context.Context, env *Env, batch *DirtySet) (*DirtySet, error) {
	if env.Documents == nil || env.Links == nil || env.Graph == nil {
		return nil, fmt.Errorf("%w: a dirty run needs the Documents, Links and Graph readers", ErrInput)
	}
	key := env.Key
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("derive: dirty set: %w", err)
	}
	s := newNodeSet(snap)
	for _, d := range batch.Docs() {
		s.addDoc(d)
	}
	for _, f := range batch.Files() {
		s.addFile(f)
	}
	seedDocs, seedFiles := s.sortedDocs(), s.sortedFiles()

	for _, d := range seedDocs {
		rec, ok := s.byDoc[d]
		if !ok {
			continue
		}
		res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
			return env.Links.ResolutionsFor(ctx, key, rec.Content, p)
		})
		if err != nil {
			return nil, fmt.Errorf("derive: dirty set: resolutions of %s: %w", d, err)
		}
		for i := range res {
			if !res[i].TargetDoc.IsZero() {
				s.addDoc(res[i].TargetDoc)
			}
			if !res[i].TargetFile.IsZero() {
				s.addFile(res[i].TargetFile)
			}
		}
	}
	for _, f := range seedFiles {
		srcs, err := pageAll(func(p store.Page) ([]core.ContentOID, store.Cursor, error) {
			return env.Links.InboundSources(ctx, key, f.String(), p)
		})
		if err != nil {
			return nil, fmt.Errorf("derive: dirty set: inbound links of %s: %w", f, err)
		}
		for _, oid := range srcs {
			for _, d := range s.byContent[oid] {
				s.addDoc(d)
			}
		}
	}
	nodes := make([]engine.Node, 0, len(seedDocs)+len(seedFiles))
	for _, d := range seedDocs {
		nodes = append(nodes, engine.Node{Kind: engine.NodeDoc, ID: d.String()})
	}
	for _, f := range seedFiles {
		nodes = append(nodes, engine.Node{Kind: engine.NodeFile, ID: f.String()})
	}
	for _, n := range nodes {
		if err := s.addEdgeEnds(ctx, env.Graph, key, n); err != nil {
			return nil, err
		}
	}
	return NewDirtySet(s.sortedDocs(), s.sortedFiles()), nil
}

// nodeSet is the dirty docs and files being collected, with the snapshot's doc <-> path maps.
type nodeSet struct {
	byDoc     map[core.DocUID]store.SnapshotDocumentRecord
	byPath    map[core.RepoPath]core.DocUID
	byContent map[core.ContentOID][]core.DocUID
	docs      map[core.DocUID]bool
	files     map[core.RepoPath]bool
}

func newNodeSet(snap []store.SnapshotDocumentRecord) *nodeSet {
	s := &nodeSet{
		byDoc: map[core.DocUID]store.SnapshotDocumentRecord{}, byPath: map[core.RepoPath]core.DocUID{},
		byContent: map[core.ContentOID][]core.DocUID{}, docs: map[core.DocUID]bool{}, files: map[core.RepoPath]bool{},
	}
	for i := range snap {
		r := &snap[i]
		s.byDoc[r.Doc] = *r
		s.byPath[r.Path] = r.Doc
		s.byContent[r.Content] = append(s.byContent[r.Content], r.Doc)
	}
	return s
}

// addDoc adds d and its snapshot path.
func (s *nodeSet) addDoc(d core.DocUID) {
	s.docs[d] = true
	if r, ok := s.byDoc[d]; ok {
		s.files[r.Path] = true
	}
}

// addFile adds f and the snapshot doc at it.
func (s *nodeSet) addFile(f core.RepoPath) {
	s.files[f] = true
	if d, ok := s.byPath[f]; ok {
		s.docs[d] = true
	}
}

// addNode adds a doc or file node; other kinds (symbols, subsystems, ...) are not L1 dirty units and are ignored,
// as is a node id that does not parse.
func (s *nodeSet) addNode(n engine.Node) {
	switch n.Kind {
	case engine.NodeDoc:
		if d, err := core.ParseDocUID(n.ID); err == nil {
			s.addDoc(d)
		}
	case engine.NodeFile:
		if f, err := core.ParseRepoPath(n.ID); err == nil {
			s.addFile(f)
		}
	default:
	}
}

// addEdgeEnds adds the other end of every edge leaving or entering n.
func (s *nodeSet) addEdgeEnds(ctx context.Context, g store.GraphReader, key store.SnapshotKey, n engine.Node) error {
	out, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) { return g.Outbound(ctx, key, n, p) })
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("derive: dirty set: edges from %v: %w", n, err)
	}
	in, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) { return g.Inbound(ctx, key, n, p) })
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("derive: dirty set: edges to %v: %w", n, err)
	}
	for i := range out {
		s.addNode(out[i].Edge.Dst)
	}
	for i := range in {
		s.addNode(in[i].Edge.Src)
	}
	return nil
}

func (s *nodeSet) sortedDocs() []core.DocUID {
	return slices.SortedFunc(maps.Keys(s.docs), core.DocUID.Compare)
}

func (s *nodeSet) sortedFiles() []core.RepoPath {
	return slices.SortedFunc(maps.Keys(s.files), core.RepoPath.Compare)
}

// pageAll reads every page of a list method.
func pageAll[T any](list func(store.Page) ([]T, store.Cursor, error)) ([]T, error) {
	var out []T
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := list(page)
		if err != nil {
			return out, err
		}
		out = append(out, rows...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}
