package derive

import (
	"context"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/intent"
	"plumb.app/backend/internal/indexer/frontmatter"
	"plumb.app/backend/internal/store"
)

func init() { Register(intentEngine{}) }

// intentEngine is the L1 intent engine (APP_DESIGN §10.7, engines/intent): it classifies every document from its
// path, adapter, frontmatter, structure features and the generated and LFS flags, and writes the intent,
// intent_confidence and intent_basis columns. It owns no other classification column: stance, lifecycle_base and
// its basis belong to the lifecycle engine, so the adapter passes through the values the row already holds.
type intentEngine struct{}

// Spec implements Engine.
func (intentEngine) Spec() engine.Spec {
	return engine.Spec{
		// Version 2: the classifier changed (ui-03: notes/ is a weak hint, docs analysis is a guide, the head word breaks
		// ties). A bump re-derives every document in the background (pipeline.Versions, decisions/ix-01-index-version.md).
		Name: "intent", Pack: engine.PackCore, Version: 2, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"contents.adapter_id", "contents.title", "contents.frontmatter", "contents.structure_features",
			"contents.doc_language", "contents.is_generated", "contents.is_lfs_pointer",
		},
		Writes: []engine.Column{
			"snapshot_documents.intent", "snapshot_documents.intent_confidence", "snapshot_documents.intent_basis",
		},
	}
}

// Run implements Engine. A dirty run classifies only the dirty documents.
func (intentEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Contents == nil || env.Scores == nil {
		return fmt.Errorf("%w: intent needs the Documents, Contents and Scores stores", ErrInput)
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("intent: documents: %w", err)
	}
	contents := map[core.ContentOID]*store.ContentRecord{}
	var out []store.DocClassification
	for i := range docs {
		d := &docs[i]
		if !env.Dirty.HasDoc(d.Doc) {
			continue
		}
		c := contents[d.Content]
		if c == nil {
			rec, err := env.Contents.Content(ctx, d.Content)
			if err != nil {
				return fmt.Errorf("intent: %s: content: %w", d.Path, err)
			}
			c = &rec
			contents[d.Content] = c
		}
		in, err := intentInput(d, c)
		if err != nil {
			return fmt.Errorf("intent: %s: %w", d.Path, err)
		}
		res := intent.Classify(&in)
		out = append(out, store.DocClassification{
			Doc: d.Doc, Intent: string(res.Intent), IntentConfidence: res.Confidence, IntentBasis: string(res.Basis),
			Stance:             orDefault(d.Stance, store.DefaultStance),
			LifecycleBase:      orDefault(d.LifecycleBase, store.DefaultLifecycleBase),
			LifecycleBaseBasis: orDefault(d.LifecycleBaseBasis, store.DefaultLifecycleBasis),
		})
	}
	if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error {
		return tx.SetL1Classification(env.Key, slices.Values(out))
	}); err != nil {
		return fmt.Errorf("intent: write: %w", err)
	}
	return nil
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// intentInput builds the pure classifier's input from a snapshot document and its content row. A frontmatter that
// is not a JSON object counts as no frontmatter (the parse error is the adapter's to report, not intent's).
func intentInput(d *store.SnapshotDocumentRecord, c *store.ContentRecord) (intent.Input, error) {
	in := intent.Input{
		Path: d.Path.String(), AdapterID: c.AdapterID, Title: c.Title, Language: c.Language,
		IsGenerated: c.GeneratedReason != "", IsLFSPointer: c.IsLFSPointer,
		StructureFeatures: make(map[string]float64, len(c.StructureFeatures)),
	}
	for _, f := range c.StructureFeatures {
		in.StructureFeatures[f.Name] = f.Value
	}
	in.Frontmatter = frontmatter.Map(c.Frontmatter)
	return in, nil
}
