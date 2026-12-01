package derive

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/factcheck"
	"plumb.app/backend/internal/store"
)

func init() {
	Register(factcheckEngine{})
	RegisterRules(factcheck.Rules)
}

// factcheckEngine is the L2 producer of instructions.command_mismatch@1 and consistency.toolchain_mismatch@1
// (APP_DESIGN §10.5, engines/factcheck). It reads the missing_command link resolutions and the manifest facts
// from the index, and the bytes of the guides, readmes and agent files through Env.Extractor (RepoSource only).
// It writes nothing but candidates, and derives the whole snapshot because candidates are the complete open set.
type factcheckEngine struct{}

// Spec implements Engine.
func (factcheckEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "factcheck", Pack: engine.PackCore, Version: 2, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent", "links.raw", "links.line", "link_resolutions.status",
			"facts.key", "facts.value", "facts.source_path", "facts.source_line",
		},
		Writes: []engine.Column{
			engine.CandidatesColumn(factcheck.RuleCommandMismatch), engine.CandidatesColumn(factcheck.RuleToolchainMismatch),
		},
		Rules: []engine.RuleID{factcheck.RuleCommandMismatch, factcheck.RuleToolchainMismatch},
	}
}

// Run implements Engine.
func (factcheckEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil {
		return fmt.Errorf("%w: factcheck is an L2 engine and needs the L2 context", ErrInput)
	}
	if env.Documents == nil || env.Contents == nil || env.Links == nil || env.Extractor == nil || env.Candidates == nil {
		return fmt.Errorf("%w: factcheck needs the Documents, Contents and Links stores, the Extractor and the Candidates", ErrInput)
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("factcheck: documents: %w", err)
	}
	facts, err := pageAll(func(p store.Page) ([]store.FactRecord, store.Cursor, error) {
		return env.Contents.Facts(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("factcheck: facts: %w", err)
	}
	in := &factcheck.Input{}
	for _, f := range facts {
		in.Facts = append(in.Facts, factcheck.Fact{Key: f.Key, Value: f.Value, SourcePath: f.SourcePath, SourceLine: f.SourceLine})
	}
	byContent := map[core.ContentOID][]string{}
	for i := range snap {
		d := &snap[i]
		if d.Intent != factcheck.IntentAgentInstructions && d.Intent != factcheck.IntentGuideSetup && d.Intent != factcheck.IntentReadme {
			continue
		}
		doc := factcheck.Doc{UID: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String(), Intent: d.Intent}
		if len(facts) > 0 {
			raw, avail, err := docRead(ctx, env, d)
			if err != nil {
				return fmt.Errorf("factcheck: %s: bytes: %w", d.Path, err)
			}
			if avail == repo.Present {
				doc.Bytes = raw
			}
		}
		in.Docs = append(in.Docs, doc)
		byContent[d.Content] = append(byContent[d.Content], doc.UID)
	}
	if len(byContent) > 0 {
		res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
			return env.Links.Resolutions(ctx, env.Key, p)
		})
		if err != nil {
			return fmt.Errorf("factcheck: resolutions: %w", err)
		}
		missing := map[core.ContentOID]map[int]bool{}
		for _, r := range res {
			if r.Status != store.LinkMissingCommand || byContent[r.Link.ContentOID] == nil {
				continue
			}
			if missing[r.Link.ContentOID] == nil {
				missing[r.Link.ContentOID] = map[int]bool{}
			}
			missing[r.Link.ContentOID][r.Link.Ordinal] = true
		}
		for oid, ords := range missing {
			links, err := pageAll(func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
				return env.Contents.Links(ctx, oid, p)
			})
			if err != nil {
				return fmt.Errorf("factcheck: links: %w", err)
			}
			for _, l := range links {
				if !ords[l.Key.Ordinal] {
					continue
				}
				for _, uid := range byContent[oid] {
					in.Mentions = append(in.Mentions, factcheck.Mention{DocUID: uid, Raw: l.Raw, Line: l.Line})
				}
			}
		}
	}
	cands, err := factcheck.Findings(in)
	if err != nil {
		return err
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("factcheck: emit: %w", err)
		}
	}
	return nil
}
