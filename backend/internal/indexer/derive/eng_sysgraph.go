package derive

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/imports"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/engines/sysgraph"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() { Register(sysGraphEngine{}) }

// sysGraphEngine is the L2 engine of the Systems map (decisions/sys-map-backend.md): the connections between systems
// and the decision count of each system, computed once per snapshot while deriving and stored in system_graphs, so
// systems.graph and systems.list only read one row. It reads what is already indexed (the systems and their
// members after overrides, the links@1 edges from documents, the imports@1 edges between code files, the visible
// decisions) and indexes nothing new.
type sysGraphEngine struct{}

// Spec implements Engine.
func (sysGraphEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "system_graph", Pack: engine.PackCore, Version: 2, Layer: engine.L2,
		Reads: []engine.Column{
			"subsystems.key", "subsystems.title", "subsystems.root_paths", "subsystems.parent_key",
			"subsystems.coverage", "entity_members.member_id", "entity_members.weight",
			"snapshot_documents.doc_id", "snapshot_documents.path",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.rule_id", "evidence.start_line",
			"decisions.key", "decisions.source_doc_id", "decisions.source_path",
		},
		SharedReads: []engine.RuleID{refs.RuleLinks, imports.Rule},
		Writes: []engine.Column{
			"system_graphs.snapshot_id", "system_graphs.graph", "system_graphs.decision_counts", "system_graphs.built_at",
		},
	}
}

// Run implements Engine. It derives the whole snapshot: one scan of the document edges, linear in the references.
func (sysGraphEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.Documents == nil || env.Graph == nil || env.IndexDB == nil {
		return fmt.Errorf("%w: system_graph is an L2 engine and needs the L2 context, Documents, Graph and IndexDB", ErrInput)
	}
	in, err := loadSysGraphInput(ctx, env)
	if err != nil {
		return err
	}
	g := sysgraph.Derive(in)
	graph, err := json.Marshal(struct {
		Edges []sysgraph.Edge `json:"edges"`
		More  int             `json:"more"`
	}{g.Edges, g.More})
	if err != nil {
		return fmt.Errorf("system_graph: %w", err)
	}
	counts, err := json.Marshal(g.DecisionCounts)
	if err != nil {
		return fmt.Errorf("system_graph: %w", err)
	}
	if g.DecisionCounts == nil {
		counts = []byte("{}")
	}
	views, err := recindex.NewViews(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("system_graph: views: %w", err)
	}
	rec := store.SystemGraphRecord{Graph: graph, DecisionCounts: counts, BuiltAt: time.UnixMilli(env.L2.Context.AsOf).UTC()}
	if err := views.Update(ctx, func(tx store.ViewTx) error {
		return tx.ReplaceSystemGraphs(env.Key, iter.Seq[store.SystemGraphRecord](slices.Values([]store.SystemGraphRecord{rec})))
	}); err != nil {
		return fmt.Errorf("system_graph: write: %w", err)
	}
	return nil
}

// loadPlacement reads the systems, their member documents and the documents' paths of the snapshot: what places a
// document or a path in a system.
func loadPlacement(ctx context.Context, env *Env) (*sysgraph.Input, error) {
	in := &sysgraph.Input{}
	sr, err := recindex.NewSubsystems(env.IndexDB, env.RepoID.String())
	if err != nil {
		return nil, fmt.Errorf("system_graph: subsystems: %w", err)
	}
	subs, err := pageAll(func(p store.Page) ([]store.SubsystemRecord, store.Cursor, error) {
		return sr.Subsystems(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("system_graph: subsystems: %w", err)
	}
	for i := range subs {
		s := &subs[i]
		if s.Status == store.SubsystemRemoved {
			continue
		}
		in.Systems = append(in.Systems, sysgraph.System{Key: s.Key, Title: s.Title, Parent: s.ParentKey, Roots: s.RootPaths})
		ms, err := pageAll(func(p store.Page) ([]store.MemberRecord, store.Cursor, error) {
			return sr.Members(ctx, env.Key, store.OwnerRef{Kind: store.OwnerSubsystem, Key: s.Key}, p)
		})
		if err != nil {
			return nil, fmt.Errorf("system_graph: members of %s: %w", s.Key, err)
		}
		for j := range ms {
			if ms[j].MemberKind == store.MemberDoc {
				in.Members = append(in.Members, sysgraph.Member{System: s.Key, Doc: ms[j].MemberID, Weight: ms[j].Weight})
			}
		}
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("system_graph: documents: %w", err)
	}
	for i := range docs {
		in.Docs = append(in.Docs, sysgraph.Doc{ID: docs[i].Doc.String(), Path: docs[i].Path.String()})
	}
	return in, nil
}

func loadSysGraphInput(ctx context.Context, env *Env) (*sysgraph.Input, error) {
	in, err := loadPlacement(ctx, env)
	if err != nil {
		return nil, err
	}
	edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{Rules: []string{refs.RuleLinks.String()}, Tiers: []engine.Tier{engine.Direct}}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("system_graph: edges: %w", err)
	}
	for i := range edges {
		e := &edges[i].Edge
		if e.Src.Kind != engine.NodeDoc {
			continue
		}
		r := sysgraph.Ref{Doc: e.Src.ID}
		if e.Evidence != nil {
			r.Line = e.Evidence.StartLine
		}
		switch e.Dst.Kind {
		case engine.NodeDoc:
			r.DstDoc = e.Dst.ID
		case engine.NodeFile:
			r.DstPath = e.Dst.ID
		case engine.NodeSymbol:
			p, _, ok := strings.Cut(e.Dst.ID, "::")
			if !ok {
				continue
			}
			r.DstPath = p
		default:
			continue
		}
		in.Refs = append(in.Refs, r)
	}
	codeEdges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{Rules: []string{imports.Rule.String()}, Types: []engine.EdgeType{engine.EdgeDependsOn}}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("system_graph: code imports: %w", err)
	}
	for i := range codeEdges {
		e := &codeEdges[i].Edge
		if e.Src.Kind != engine.NodeFile || e.Dst.Kind != engine.NodeFile {
			continue // an outside package is in no system
		}
		im := sysgraph.Import{From: e.Src.ID, To: e.Dst.ID}
		if e.Evidence != nil {
			im.Line = e.Evidence.StartLine
		}
		in.Imports = append(in.Imports, im)
	}
	dr, err := recindex.NewDecisions(env.IndexDB, env.RepoID.String())
	if err != nil {
		return nil, fmt.Errorf("system_graph: decisions: %w", err)
	}
	ds, err := pageAll(func(p store.Page) ([]store.DecisionRecord, store.Cursor, error) {
		return dr.Visible(ctx, env.Key, store.DecisionFilter{}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("system_graph: decisions: %w", err)
	}
	for i := range ds {
		in.Decisions = append(in.Decisions, sysgraph.Decision{Key: ds[i].Key, DocID: ds[i].SourceDocID, Path: ds[i].SourcePath, System: ds[i].Subsystem})
	}
	return in, nil
}
