package derive

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/islands"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/store"
)

func init() { Register(islandsEngine{}) }

// islandsEngine is the L2 islands engine (APP_DESIGN §10.5, engines/islands): union-find over the documents on the
// direct and structural edges of the graph, written as graph_components and islands, plus one orphan.island@1
// candidate per island. It always derives the whole snapshot. Subsystems (m5-31) are nodes of the graph: each is
// united with its member documents, and a component holding a documented subsystem (coverage) is never an island.
type islandsEngine struct{}

// Spec implements Engine.
func (islandsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "islands", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent", "snapshot_documents.last_changed_commit_id",
			"commits.oid", "commits.committer_time", "sections.heading",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.rule_id",
			"subsystems.key", "subsystems.coverage", "entity_members.member_id", "entity_members.weight",
		},
		SharedReads: []engine.RuleID{refs.RuleLinks},
		Writes: []engine.Column{
			"graph_components.component_id", "graph_components.node_kind", "graph_components.node_id",
			"islands.component_id", "islands.doc_count", "islands.file_count", "islands.newest_change_time",
			"islands.oldest_change_time", "islands.label", "islands.explanation",
			engine.CandidatesColumn(islands.RuleIsland),
		},
		Rules: []engine.RuleID{islands.RuleIsland},
	}
}

// Run implements Engine.
func (islandsEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil {
		return fmt.Errorf("%w: islands is an L2 engine and needs the L2 context", ErrInput)
	}
	if env.Index == nil || env.Documents == nil || env.Contents == nil || env.Graph == nil || env.Scores == nil ||
		env.Candidates == nil {
		return fmt.Errorf("%w: islands needs the Index, Documents, Contents, Graph, Scores and Candidates", ErrInput)
	}
	recs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("islands: documents: %w", err)
	}
	edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{Tiers: []engine.Tier{engine.Direct, engine.Structural}}, p)
	})
	if err != nil {
		return fmt.Errorf("islands: edges: %w", err)
	}
	in := islands.Input{AsOfMs: env.L2.Context.AsOf}
	roots := islandRoots(recs, edges)
	headings := map[core.ContentOID][]string{}
	for i := range recs {
		d := &recs[i]
		if _, ok := headings[d.Content]; !ok {
			if headings[d.Content], err = docHeadings(ctx, env, d); err != nil {
				return err
			}
		}
		doc := islands.Doc{
			UID: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String(),
			Root: roots[d.Doc.String()], Headings: headings[d.Content],
		}
		if !d.LastChanged.IsZero() {
			c, err := env.Index.Commit(ctx, d.LastChanged)
			switch {
			case err == nil:
				doc.ChangedMs = c.Commit.CommittedAt.UnixMilli()
			case !errors.Is(err, store.ErrNotFound):
				return fmt.Errorf("islands: commit %s: %w", d.LastChanged, err)
			}
		}
		in.Docs = append(in.Docs, doc)
	}
	for i := range edges {
		// A duplicate edge says two documents say the same thing, not that one leads to the other: similar notes
		// are not an island (m4-32).
		if edges[i].Edge.Type == engine.EdgeDuplicates {
			continue
		}
		e := &edges[i].Edge
		in.Links = append(in.Links, islands.Link{A: e.Src, B: e.Dst, Tier: e.Tier})
	}
	feed, err := readSubsystemFeed(ctx, env)
	if err != nil {
		return err
	}
	in.Subsystems, in.Links = feed.islandInput(in.Links)
	res := islands.Find(&in)
	comps := make([]store.Component, len(res.Components))
	for i, c := range res.Components {
		comps[i] = store.Component{ID: c.ID, Nodes: c.Nodes}
	}
	rows := make([]store.Island, 0, len(res.Islands))
	for i := range res.Islands {
		isl := &res.Islands[i]
		expl, err := islands.ExplanationJSON(isl)
		if err != nil {
			return fmt.Errorf("islands: explanation: %w", err)
		}
		row := store.Island{
			Component: isl.Component, DocCount: len(isl.Docs), FileCount: len(isl.Docs), Label: isl.Label,
			Explanation: expl,
		}
		if isl.NewestMs != 0 {
			row.Newest, row.Oldest = time.UnixMilli(isl.NewestMs).UTC(), time.UnixMilli(isl.OldestMs).UTC()
		}
		rows = append(rows, row)
		cand, err := islands.Candidate(isl)
		if err != nil {
			return fmt.Errorf("islands: candidate: %w", err)
		}
		if err := env.Candidates.Emit(cand); err != nil {
			return fmt.Errorf("islands: emit: %w", err)
		}
	}
	if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error { return tx.ReplaceComponents(env.Key, comps, rows) }); err != nil {
		return fmt.Errorf("islands: write: %w", err)
	}
	return nil
}

// islandRoots returns the uids of the root set R (refs.Roots). Navigation entries are not persisted in M4 (see
// decisions/m4-16-gaps.md), so nav is empty; a README's links come from its links@1 edges.
func islandRoots(recs []store.SnapshotDocumentRecord, edges []store.EdgeRecord) map[string]bool {
	pathOf := make(map[string]string, len(recs))
	for i := range recs {
		pathOf[recs[i].Doc.String()] = recs[i].Path.String()
	}
	targets := map[string][]string{}
	for i := range edges {
		e := &edges[i]
		if e.Rule != refs.RuleLinks.String() || e.Edge.Src.Kind != engine.NodeDoc {
			continue
		}
		switch e.Edge.Dst.Kind { //nolint:exhaustive // only documents and files name a repository path
		case engine.NodeDoc:
			if p, ok := pathOf[e.Edge.Dst.ID]; ok {
				targets[e.Edge.Src.ID] = append(targets[e.Edge.Src.ID], p)
			}
		case engine.NodeFile:
			targets[e.Edge.Src.ID] = append(targets[e.Edge.Src.ID], e.Edge.Dst.ID)
		}
	}
	docs := make([]refs.Doc, 0, len(recs))
	for i := range recs {
		uid := recs[i].Doc.String()
		docs = append(docs, refs.Doc{UID: uid, Path: recs[i].Path.String(), Intent: recs[i].Intent, Links: targets[uid]})
	}
	out := map[string]bool{}
	for _, uid := range refs.Roots(docs, nil) {
		out[uid] = true
	}
	return out
}

// docHeadings returns the heading texts of d's content.
func docHeadings(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord) ([]string, error) {
	secs, err := pageAll(func(p store.Page) ([]store.SectionRecord, store.Cursor, error) {
		return env.Contents.Sections(ctx, d.Content, p)
	})
	if err != nil {
		return nil, fmt.Errorf("islands: %s: sections: %w", d.Path, err)
	}
	out := make([]string, 0, len(secs))
	for i := range secs {
		if secs[i].Heading != "" {
			out = append(out, secs[i].Heading)
		}
	}
	return slices.Clip(out), nil
}

// islandInput returns the subsystem nodes and the links with one structural link from each subsystem to each of its
// member documents added.
func (f *subsystemFeed) islandInput(links []islands.Link) ([]islands.Subsystem, []islands.Link) {
	subs := make([]islands.Subsystem, len(f.Subsystems))
	for i, s := range f.Subsystems {
		subs[i] = islands.Subsystem{ID: s.Key, Documented: s.Documented}
	}
	for _, m := range f.Members {
		links = append(links, islands.Link{
			A:    engine.Node{Kind: engine.NodeSubsystem, ID: m.Subsystem},
			B:    engine.Node{Kind: engine.NodeDoc, ID: m.Doc},
			Tier: engine.Structural,
		})
	}
	return subs, links
}
