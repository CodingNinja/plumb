package derive

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/safety"
	"plumb.app/backend/internal/secrets"
	"plumb.app/backend/internal/store"
)

func init() {
	Register(safetyEngine{})
	RegisterRules(safety.Rules)
}

// safetyEngine is the L2 producer of safety.agent_directed_text@1 (APP_DESIGN §10.8, engines/safety): flag-only
// candidates for agent-addressed text in documents that are not instruction files, and of safety.secret_in_doc@1
// (§13.4): a password or key written in any document, instruction files included, carried only masked. Files
// Plumb never reads (secrets.NeverRead: .env, key stores) are not read at all. It reads the original bytes
// through Env.Extractor (RepoSource only) and writes nothing but candidates. It derives the whole snapshot because
// candidates are the complete set of open findings; the extractor caches bytes per content within a run.
type safetyEngine struct{}

// Spec implements Engine.
func (safetyEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "safety", Pack: engine.PackCore, Version: 3, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent",
		},
		Writes: []engine.Column{
			engine.CandidatesColumn(safety.RuleAgentDirectedText), engine.CandidatesColumn(safety.RuleSecretInDoc),
		},
		Rules: []engine.RuleID{safety.RuleAgentDirectedText, safety.RuleSecretInDoc},
	}
}

// Run implements Engine.
func (safetyEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil {
		return fmt.Errorf("%w: safety is an L2 engine and needs the L2 context", ErrInput)
	}
	if env.Documents == nil || env.Extractor == nil || env.Candidates == nil {
		return fmt.Errorf("%w: safety needs the Documents store, the Extractor and the Candidates", ErrInput)
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("safety: documents: %w", err)
	}
	docs := make([]safety.Doc, 0, len(snap))
	for i := range snap {
		d := &snap[i]
		doc := safety.Doc{UID: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String(), Intent: d.Intent}
		if !secrets.NeverRead(d.Path.String()) {
			raw, avail, err := docRead(ctx, env, d)
			if err != nil {
				return fmt.Errorf("safety: %s: bytes: %w", d.Path, err)
			}
			if avail == repo.Present {
				doc.Bytes = raw
			}
		}
		docs = append(docs, doc)
	}
	cands, err := safety.Findings(&safety.Input{Docs: docs})
	if err != nil {
		return err
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("safety: emit: %w", err)
		}
	}
	return nil
}
