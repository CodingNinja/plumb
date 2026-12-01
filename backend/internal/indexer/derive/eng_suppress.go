package derive

import (
	"context"
	"fmt"
	"slices"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/suppress"
	"plumb.app/backend/internal/store"
)

func init() { Register(suppressEngine{}) }

// suppressEngine is the L2 suppression engine (APP_DESIGN §9.2, invariant #12, engines/suppress): it matches the
// ledger's human suppressions against the findings the findings engine wrote and replaces the snapshot's
// suppression_matches. Doc ids on both sides are collapsed through doc_aliases first. Suppressions that could not
// apply (no rule and no category, or a glob that does not compile) match nothing and are logged.
type suppressEngine struct{}

// Spec implements Engine.
func (suppressEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "suppress", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"findings.fingerprint", "findings.rule_id", "findings.rule_version", "findings.category",
			"findings.subject_kind", "findings.subject_id", "findings.subject_path",
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.intent",
			"ledger.suppressions", "ledger.doc_aliases",
		},
		Writes: []engine.Column{"suppression_matches.fingerprint", "suppression_matches.suppression_id"},
	}
}

// Run implements Engine.
func (suppressEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: suppress is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Documents == nil || env.Findings == nil {
		return fmt.Errorf("%w: suppress needs the Documents and Findings stores", ErrInput)
	}
	ledger := env.L2.Ledger
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("suppress: documents: %w", err)
	}
	intentOf := make(map[string]string, len(docs))
	for i := range docs {
		intentOf[docs[i].Doc.String()] = docs[i].Intent
	}
	recs, err := pageAll(func(p store.Page) ([]store.FindingRecord, store.Cursor, error) {
		return env.Findings.Findings(ctx, env.Key, store.FindingFilter{}, p)
	})
	if err != nil {
		return fmt.Errorf("suppress: findings: %w", err)
	}
	findings := make([]suppress.Finding, 0, len(recs))
	for i := range recs {
		r := &recs[i]
		f := suppress.Finding{
			Fingerprint: r.Fingerprint, Rule: r.Rule.String(), Category: string(r.Category), Path: r.Subject.Path,
		}
		if r.Subject.Kind == engine.NodeDoc {
			f.Doc = ledger.Canonical(r.Subject.ID)
			f.Intent = intentOf[r.Subject.ID]
		}
		findings = append(findings, f)
	}
	rows := ledger.Human().Rows()
	sups := make([]suppress.Suppression, 0, len(rows.Suppressions))
	for i := range rows.Suppressions {
		s := &rows.Suppressions[i]
		doc := s.DocID
		if doc != "" {
			doc = ledger.Canonical(doc)
		}
		sups = append(sups, suppress.Suppression{
			ID: s.ID, RuleID: s.RuleID, Category: s.Category, DocID: doc, PathGlob: s.PathGlob, Intent: s.Intent,
			ExpiresAtMs: s.ExpiresAt,
		})
	}
	res := suppress.Run(findings, sups, env.L2.Context.AsOf)
	if env.Logger != nil && len(res.Invalid) > 0 {
		env.Logger.WarnContext(ctx, "suppress: suppressions that match nothing (no rule or category, or a bad glob)", "ids", res.Invalid)
	}
	out := make([]store.SuppressionMatch, 0, len(res.Matches))
	for _, m := range res.Matches {
		out = append(out, store.SuppressionMatch{Fingerprint: m.Fingerprint, SuppressionID: m.SuppressionID})
	}
	return env.Findings.Update(ctx, func(tx store.FindingTx) error {
		return tx.ReplaceSuppressionMatches(env.Key, slices.Values(out))
	})
}
