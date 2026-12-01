package derive

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/orphans"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/store"
)

func init() { Register(orphansEngine{}) }

// orphansEngine is the L2 orphan producer (APP_DESIGN §10.5, engines/orphans): orphan.no_inbound@1,
// orphan.unreachable@1 and lifecycle.temporary_never_finalised@1 candidates from the references graph (links@1
// edges, and the code-comment edges of M5 when present), the root set and the documents' intents and last-change
// times. It writes nothing but candidates and always derives the whole snapshot.
type orphansEngine struct{}

// Spec implements Engine.
func (orphansEngine) Spec() engine.Spec {
	rules := []engine.RuleID{orphans.RuleNoInbound, orphans.RuleUnreachable, orphans.RuleTemporaryNeverFinalise}
	writes := make([]engine.Column, 0, len(rules))
	for _, r := range rules {
		writes = append(writes, engine.CandidatesColumn(r))
	}
	return engine.Spec{
		Name: "orphans", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent", "snapshot_documents.lifecycle_base", "snapshot_documents.last_changed_commit_id",
			"commits.oid", "commits.committer_time",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.layer",
		},
		Writes: writes,
		Rules:  rules,
		// The links@1 rows of the graph; code-comment edges of M5 join them through the same column set.
		SharedReads: []engine.RuleID{refs.RuleLinks},
	}
}

// Run implements Engine.
func (orphansEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil {
		return fmt.Errorf("%w: orphans is an L2 engine and needs the L2 context", ErrInput)
	}
	if env.Documents == nil || env.Index == nil || env.Graph == nil || env.Candidates == nil {
		return fmt.Errorf("%w: orphans needs the Documents, Index, Graph and Candidates", ErrInput)
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("orphans: documents: %w", err)
	}
	recs, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{
			Types:  []engine.EdgeType{engine.EdgeReferences, engine.EdgeDocuments},
			Layers: []engine.Layer{engine.L1},
		}, p)
	})
	if err != nil {
		return fmt.Errorf("orphans: edges: %w", err)
	}

	docs := make([]orphans.Doc, 0, len(snap))
	pathOf := make(map[string]string, len(snap))
	times := map[string]int64{} // commit oid -> committer time, ms
	for i := range snap {
		d := &snap[i]
		doc := orphans.Doc{UID: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String(), Intent: d.Intent, Lifecycle: d.LifecycleBase}
		if !d.LastChanged.IsZero() {
			key := d.LastChanged.String()
			ms, ok := times[key]
			if !ok {
				c, err := env.Index.Commit(ctx, d.LastChanged)
				if err != nil {
					return fmt.Errorf("orphans: commit %s of %s: %w", d.LastChanged, d.Path, err)
				}
				ms = c.Commit.CommittedAt.UnixMilli()
				times[key] = ms
			}
			doc.LastChangedMs = ms
		}
		pathOf[doc.UID] = doc.Path
		docs = append(docs, doc)
	}

	var edges []orphans.Edge
	links := map[string][]string{} // doc uid -> repository paths it links to (for the README's ADR directories)
	for i := range recs {
		e := &recs[i].Edge
		src := e.Src
		switch e.Dst.Kind {
		case engine.NodeDoc:
			edges = append(edges, orphans.Edge{Src: src.ID, Dst: e.Dst.ID, SrcIsDoc: src.Kind == engine.NodeDoc})
			links[src.ID] = append(links[src.ID], pathOf[e.Dst.ID])
		case engine.NodeFile:
			links[src.ID] = append(links[src.ID], e.Dst.ID)
		default: // other destinations (symbols, ...) are no document links
		}
	}
	rdocs := make([]refs.Doc, 0, len(docs))
	for i := range docs {
		d := &docs[i]
		rdocs = append(rdocs, refs.Doc{UID: d.UID, Path: d.Path, Intent: d.Intent, Links: links[d.UID]})
	}
	cands, err := orphans.Findings(&orphans.Input{
		Docs: docs, Edges: edges, Roots: refs.Roots(rdocs, nil), AsOf: env.L2.Context.AsOf,
	})
	if err != nil {
		return err
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("orphans: emit: %w", err)
		}
	}
	return nil
}
