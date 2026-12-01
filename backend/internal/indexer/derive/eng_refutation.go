package derive

import (
	"context"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/refutation"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/records/index"
)

func init() {
	Register(refutationEngine{})
	RegisterRules(refutation.Rules)
}

// refutationEngine is the L2 producer of refutation.match@1 (claim_refutations) and
// provenance.refuted_restated@1 (APP_DESIGN §10.19, engines/refutation). Only active human refutations of the
// ledger view are matched; a revoked row stops matching in the next pass.
type refutationEngine struct{}

// Spec implements Engine.
func (refutationEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "refutation", Pack: engine.PackCore, Version: 2, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent", "snapshot_documents.authority_label",
			"claims.doc_id", "claims.claim_key", "claims.text", "claims.assertion", "claims.start_byte",
			"claims.subject_norm", "claims.predicate_norm", "claims.object_norm", "claims.pattern_key",
			"ledger.refutations",
		},
		Writes: []engine.Column{
			"claim_refutations.claim_id", "claim_refutations.snapshot_id", "claim_refutations.refutation_id",
			"claim_refutations.match", engine.CandidatesColumn(refutation.RuleRestated),
		},
		Rules: []engine.RuleID{refutation.RuleMatch, refutation.RuleRestated},
	}
}

// Run implements Engine. L2 always derives the whole snapshot.
func (refutationEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: refutation is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Documents == nil || env.Extractor == nil || env.Candidates == nil || env.IndexDB == nil {
		return fmt.Errorf("%w: refutation needs the Documents store, the Extractor, the Candidates and the IndexDB", ErrInput)
	}
	cs, err := index.NewClaims(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("refutation: claims store: %w", err)
	}
	rows := env.L2.Ledger.Human().Rows()
	var raw []refutation.Refutation
	for i := range rows.Refutations {
		r := &rows.Refutations[i]
		raw = append(raw, refutation.Refutation{ID: r.ID, Subject: r.SubjectText, Predicate: r.PredicateText, Object: r.ObjectText,
			PatternKey: r.PatternKey, SubjectKey: r.SubjectKey, Reason: r.Reason, CorrectStatement: r.CorrectStatement,
			At: r.At, RevokedAt: r.RevokedAt})
	}
	refs := refutation.Active(raw, env.L2.Context.AsOf)

	var in refutation.Input
	var refs2 []store.ClaimRef
	type docSrc struct {
		oid  core.ContentOID
		path core.RepoPath
		rec  *store.SnapshotDocumentRecord
	}
	sources := map[string]docSrc{}
	if len(refs) > 0 {
		docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
			return env.Documents.SnapshotDocuments(ctx, env.Key, p)
		})
		if err != nil {
			return fmt.Errorf("refutation: documents: %w", err)
		}
		labels, _ := env.Scores.(authorityLabelReader)
		for i := range docs {
			d := &docs[i]
			recs, err := pageAll(func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
				return cs.ClaimsOfDoc(ctx, d.Content, d.Doc, p)
			})
			if err != nil {
				return fmt.Errorf("refutation: %s: claims: %w", d.Path, err)
			}
			sot := false
			if labels != nil && len(recs) > 0 {
				if l, ok, err := labels.AuthorityLabelOf(ctx, env.Key, d.Doc); err != nil {
					return fmt.Errorf("refutation: %s: authority: %w", d.Path, err)
				} else if ok {
					sot = string(l.Label) == "source_of_truth"
				}
			}
			sources[d.Doc.String()] = docSrc{d.Content, d.Path, d}
			for j := range recs[:min(len(recs), 2000)] {
				r := &recs[j]
				if r.Subject == "" || r.Object == "" {
					continue
				}
				in.Claims = append(in.Claims, refutation.Claim{
					Doc: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String(), ClaimKey: r.ClaimKey,
					Ordinal: r.Ordinal, Text: r.Text, Assertion: string(r.Assertion), StartByte: r.StartByte,
					Subject: r.Subject, Predicate: r.Predicate, Object: r.Object, PatternKey: r.PatternKey,
					Instruction: d.Intent == findingsInstructionIntent, SourceOfTruth: sot,
				})
				refs2 = append(refs2, store.ClaimRef{Doc: r.Doc, ClaimKey: r.ClaimKey, Ordinal: r.Ordinal})
			}
		}
		in.Refutations = refs
		in.Matches = refutation.MatchClaims(in.Claims, refs)
	}

	out := make([]store.ClaimRefutation, 0, len(in.Matches))
	for _, m := range in.Matches {
		out = append(out, store.ClaimRefutation{Claim: refs2[m.Claim], RefutationID: refs[m.Ref].ID, Match: store.RefutationMatch(m.Kind)})
	}
	if err := cs.Update(ctx, func(tx store.ClaimTx) error {
		return tx.ReplaceRefutations(env.Key, slices.Values(out))
	}); err != nil {
		return fmt.Errorf("refutation: write: %w", err)
	}
	if len(in.Matches) == 0 {
		return nil
	}

	// Line numbers only for the documents that get a finding.
	in.LineStarts = map[string][]int{}
	for _, m := range in.Matches {
		c := &in.Claims[m.Claim]
		if _, done := in.LineStarts[c.Doc]; done || c.Assertion != refutation.AssertAsserted {
			continue
		}
		src := sources[c.Doc]
		b, avail, err := docRead(ctx, env, src.rec)
		if err != nil {
			return fmt.Errorf("refutation: %s: bytes: %w", c.Path, err)
		}
		if avail == repo.Present {
			in.LineStarts[c.Doc] = lineStarts(b)
		} else {
			in.LineStarts[c.Doc] = nil
		}
	}
	cands, err := refutation.Restated(&in)
	if err != nil {
		return err
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("refutation: emit: %w", err)
		}
	}
	return nil
}
