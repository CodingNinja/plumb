package derive

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/dups"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/families"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/store"
)

func init() { Register(familiesEngine{}) }

// familiesEngine is the L1 version-family and same-topic engine (APP_DESIGN §10.5, engines/families): it writes
// DUPLICATES edges, rule families.version@1 from each loser of a version family to its winner and
// families.same_topic@1 between documents of one topic, with the cluster kind in the evidence. It always recomputes
// the whole snapshot: an edge depends on both of its documents and on the inbound counts of every document.
type familiesEngine struct{}

// Spec implements Engine.
func (familiesEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "families", Pack: engine.PackCore, Version: 1, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent", "snapshot_documents.last_changed_commit_id",
			"commits.oid", "commits.committer_time",
			"contents.is_generated", "contents.is_lfs_pointer", "sections.heading",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.rule_id",
			"subsystems.key", "entity_members.member_id", "entity_members.weight",
		},
		SharedReads: []engine.RuleID{refs.RuleLinks},
		Writes: []engine.Column{
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.confidence", "relationships.rule_id",
			"relationships.evidence_id", "relationships.layer",
			"evidence.kind", "evidence.snapshot_id", "evidence.path", "evidence.content_oid", "evidence.start_line",
			"evidence.end_line", "evidence.excerpt", "evidence.detail", "evidence.layer", "evidence.rule_id",
		},
		Rules: []engine.RuleID{families.RuleVersion, families.RuleSameTopic},
	}
}

// Run implements Engine.
func (familiesEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Contents == nil || env.Index == nil || env.Graph == nil {
		return fmt.Errorf("%w: families needs the Documents, Contents, Index and Graph stores", ErrInput)
	}
	docs, err := familiesDocs(ctx, env)
	if err != nil {
		return err
	}
	feed, err := readSubsystemFeed(ctx, env)
	if err != nil {
		return err
	}
	primary := feed.primary()
	fams := families.Families(docs, func(d *families.Doc) string { return primary[d.ID] })
	inFamily := map[string]int{}
	for i := range fams {
		for _, m := range fams[i].Members {
			inFamily[m.ID] = i + 1
		}
	}
	pairs, st := families.SameTopic(docs, func(a, b *families.Doc) bool {
		return inFamily[a.ID] != 0 && inFamily[a.ID] == inFamily[b.ID]
	})
	env.Logger.DebugContext(ctx, "families: topic candidates", "documents", len(docs), "families", len(fams),
		"pairs", st.Candidates, "skipped_buckets", st.SkippedBuckets)
	version, err := families.VersionEdges(fams)
	if err != nil {
		return err
	}
	topic, err := families.TopicEdges(pairs)
	if err != nil {
		return err
	}
	return env.Graph.Update(ctx, func(tx store.GraphTx) error {
		for _, set := range []struct {
			rule  engine.RuleID
			edges []engine.Edge
		}{{families.RuleVersion, version}, {families.RuleSameTopic, topic}} {
			records := make([]store.EdgeRecord, 0, len(set.edges))
			for i := range set.edges {
				records = append(records, store.EdgeRecord{Edge: set.edges[i], Rule: set.rule.String(), Layer: engine.L1})
			}
			if err := tx.ReplaceRuleRows(env.Key, set.rule.String(), engine.L1, slices.Values(records)); err != nil {
				return err
			}
		}
		return nil
	})
}

// familiesDocs builds the engine's documents: the snapshot's documents without the exempt ones (generated
// reference pages and LFS pointers), each with its headings, its outbound reference targets and inbound link count
// from the links@1 edges, and the time of the commit that last changed it.
func familiesDocs(ctx context.Context, env *Env) ([]families.Doc, error) {
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("families: documents: %w", err)
	}
	links, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{Rules: []string{refs.RuleLinks.String()}, Layers: []engine.Layer{engine.L1}}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("families: links: %w", err)
	}
	inbound := map[string]map[string]bool{} // target doc -> distinct source docs
	outbound := map[string]map[string]bool{}
	for i := range links {
		e := &links[i].Edge
		if e.Src.Kind != engine.NodeDoc || e.Src.ID == e.Dst.ID {
			continue
		}
		if outbound[e.Src.ID] == nil {
			outbound[e.Src.ID] = map[string]bool{}
		}
		outbound[e.Src.ID][string(e.Dst.Kind)+":"+e.Dst.ID] = true
		if e.Type == engine.EdgeReferences && e.Dst.Kind == engine.NodeDoc {
			if inbound[e.Dst.ID] == nil {
				inbound[e.Dst.ID] = map[string]bool{}
			}
			inbound[e.Dst.ID][e.Src.ID] = true
		}
	}
	times := map[core.ObjectID]int64{}
	commitTime := func(oid core.ObjectID) (int64, error) {
		if oid.IsZero() {
			return 0, nil
		}
		if t, ok := times[oid]; ok {
			return t, nil
		}
		c, err := env.Index.Commit(ctx, oid)
		switch {
		case err != nil && !errors.Is(err, store.ErrNotFound):
			return 0, fmt.Errorf("families: commit %s: %w", oid, err)
		case err != nil:
			times[oid] = 0
		default:
			times[oid] = c.Commit.CommittedAt.Unix()
		}
		return times[oid], nil
	}
	headings := map[core.ContentOID][]string{}
	var docs []families.Doc
	for i := range snap {
		d := &snap[i]
		if d.Intent == dups.IntentGeneratedReference || d.Intent == dups.IntentLFSPointer {
			continue
		}
		c, err := env.Contents.Content(ctx, d.Content)
		if err != nil {
			return nil, fmt.Errorf("families: %s: content: %w", d.Path, err)
		}
		if c.GeneratedReason != "" || c.IsLFSPointer {
			continue
		}
		h, ok := headings[d.Content]
		if !ok {
			rows, err := pageAll(func(p store.Page) ([]store.SectionRecord, store.Cursor, error) {
				return env.Contents.Sections(ctx, d.Content, p)
			})
			if err != nil {
				return nil, fmt.Errorf("families: %s: sections: %w", d.Path, err)
			}
			for j := range rows {
				if rows[j].Heading != "" {
					h = append(h, rows[j].Heading)
				}
			}
			headings[d.Content] = h
		}
		at, err := commitTime(d.LastChanged)
		if err != nil {
			return nil, err
		}
		id := d.Doc.String()
		docs = append(docs, families.Doc{
			ID: id, Path: d.Path.String(), ContentOID: d.Content.String(), Intent: d.Intent, ChangedAt: at,
			Inbound: len(inbound[id]), Refs: sortedKeys(outbound[id]), Headings: h,
		})
	}
	return docs, nil
}

func sortedKeys(m map[string]bool) []string { return slices.Sorted(maps.Keys(m)) }
