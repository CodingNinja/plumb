package derive

import (
	"context"
	"fmt"
	"slices"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/store"
)

func init() { Register(refsEngine{}) }

// refsEngine is the L1 references engine (rule links@1): it turns the snapshot's link resolutions into the graph's
// doc -> doc, doc -> file and doc -> symbol edges (engines/refs, decisions/m4-16-tiers.md).
type refsEngine struct{}

// Spec implements Engine.
func (refsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "refs", Pack: engine.PackCore, Version: 1, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_files.path", "links.kind", "links.raw", "links.target_path", "links.line",
			"link_resolutions.status", "link_resolutions.target_doc_id", "link_resolutions.target_file_path",
			"link_resolutions.target_symbol_key", "link_resolutions.candidates",
		},
		Writes: []engine.Column{
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.confidence", "relationships.rule_id",
			"relationships.evidence_id", "relationships.layer",
			"evidence.kind", "evidence.snapshot_id", "evidence.path", "evidence.content_oid", "evidence.symbol_key",
			"evidence.start_line", "evidence.end_line", "evidence.excerpt", "evidence.detail", "evidence.layer",
			"evidence.rule_id",
		},
		Rules: []engine.RuleID{refs.RuleLinks},
	}
}

// Run implements Engine. A full run replaces every links@1 row of the snapshot; a dirty run replaces only the
// outbound rows of the dirty docs (every dirty doc, so a doc that lost all its links loses its rows).
func (refsEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Contents == nil || env.Links == nil || env.Overlays == nil || env.Graph == nil {
		return fmt.Errorf("%w: refs needs the Documents, Contents, Links, Overlays and Graph stores", ErrInput)
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("refs: documents: %w", err)
	}
	isFile, err := fileSet(ctx, env)
	if err != nil {
		return err
	}
	var links []refs.Link
	for i := range docs {
		d := &docs[i]
		if !env.Dirty.HasDoc(d.Doc) {
			continue
		}
		ls, err := docLinks(ctx, env, d, isFile)
		if err != nil {
			return err
		}
		links = append(links, ls...)
	}
	recs := make([]store.EdgeRecord, 0, len(links))
	for _, e := range refs.Edges(links) {
		recs = append(recs, store.EdgeRecord{Edge: e, Rule: refs.RuleLinks.String(), Layer: engine.L1})
	}
	rule := refs.RuleLinks.String()
	return env.Graph.Update(ctx, func(tx store.GraphTx) error {
		if env.Dirty.Full() {
			return tx.ReplaceRuleRows(env.Key, rule, engine.L1, slices.Values(recs))
		}
		var srcs []engine.Node
		for _, d := range env.Dirty.Docs() {
			srcs = append(srcs, engine.Node{Kind: engine.NodeDoc, ID: d.String()})
		}
		return tx.ReplaceRuleRowsFrom(env.Key, rule, engine.L1, srcs, slices.Values(recs))
	})
}

// fileSet returns the lookup of the snapshot's effective file paths, read once (a link target that is not a
// document and not a file is a directory).
func fileSet(ctx context.Context, env *Env) (func(string) bool, error) {
	files := map[string]struct{}{}
	for f, err := range env.Overlays.EffectiveFiles(ctx, env.Key) {
		if err != nil {
			return nil, fmt.Errorf("refs: files: %w", err)
		}
		files[f.Path.String()] = struct{}{}
	}
	return func(p string) bool { _, ok := files[p]; return ok }, nil
}

// docLinks joins the links of d's content with their resolutions in the snapshot.
func docLinks(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord, isFile func(string) bool) ([]refs.Link, error) {
	res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return env.Links.ResolutionsFor(ctx, env.Key, d.Content, p)
	})
	if err != nil {
		return nil, fmt.Errorf("refs: resolutions of %s: %w", d.Path, err)
	}
	if len(res) == 0 {
		return nil, nil
	}
	recs, err := pageAll(func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return env.Contents.Links(ctx, d.Content, p)
	})
	if err != nil {
		return nil, fmt.Errorf("refs: links of %s: %w", d.Path, err)
	}
	byOrdinal := make(map[int]*store.LinkRecord, len(recs))
	for i := range recs {
		byOrdinal[recs[i].Key.Ordinal] = &recs[i]
	}
	out := make([]refs.Link, 0, len(res))
	for i := range res {
		r := &res[i]
		rec, ok := byOrdinal[r.Link.Ordinal]
		if !ok {
			continue
		}
		l := refs.Link{
			Doc: d.Doc.String(), DocPath: d.Path.String(), ContentOID: d.Content.String(),
			Kind: rec.Kind, Raw: rec.Raw, Written: rec.TargetPath, Line: rec.Line,
			Status: string(r.Status), TargetFile: r.TargetFile.String(), TargetSymbolKey: r.TargetSymbolKey,
			Ambiguous: len(r.Candidates) > 1,
		}
		if !r.TargetDoc.IsZero() {
			l.TargetDoc = r.TargetDoc.String()
		}
		l.TargetIsDir = l.TargetFile != "" && l.TargetDoc == "" && !isFile(l.TargetFile)
		out = append(out, l)
	}
	return out, nil
}
