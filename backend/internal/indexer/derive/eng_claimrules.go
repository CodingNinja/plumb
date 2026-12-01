package derive

import (
	"context"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/claimrules"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/records/index"
)

func init() {
	Register(claimRulesEngine{})
	RegisterRules(claimrules.Rules)
}

// authorityLabelReader is what the score store offers to read back snapshot_documents.authority_label.
type authorityLabelReader interface {
	AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
}

// claimRulesEngine is the L2 producer of the three claim rules (APP_DESIGN §10.9, engines/claimrules). It reads the
// snapshot's claims and claim states, the authority labels, document creation times and the human verifications,
// and emits candidates only. Cross-snapshot conflicts are the divergence engine's.
type claimRulesEngine struct{}

// Spec implements Engine.
func (claimRulesEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "claimrules", Pack: engine.PackCore, Version: 3, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.authority_label", "documents.created_time",
			"claims.doc_id", "claims.claim_key", "claims.value_signature", "claims.text", "claims.checkable_tokens",
			"claims.assertion", "claims.start_byte", "claims.end_byte", "claims.epistemic_label", "claims.pattern_key",
			"claim_states.state", "claim_states.basis",
			"ledger.verifications", "ledger.doc_aliases",
		},
		Writes: []engine.Column{
			engine.CandidatesColumn(claimrules.RuleLostEvidence), engine.CandidatesColumn(claimrules.RuleValueConflict),
			engine.CandidatesColumn(claimrules.RuleCertaintyEscal),
		},
		Rules: []engine.RuleID{claimrules.RuleLostEvidence, claimrules.RuleValueConflict, claimrules.RuleCertaintyEscal},
	}
}

// Run implements Engine. L2 always derives the whole snapshot.
func (claimRulesEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: claimrules is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Documents == nil || env.Extractor == nil || env.Candidates == nil || env.IndexDB == nil {
		return fmt.Errorf("%w: claimrules needs the Documents store, the Extractor, the Candidates and the IndexDB", ErrInput)
	}
	// The runner wraps env.Scores (countingScores), which hides AuthorityLabelOf: without the fallback every label
	// read "" and certainty_escalation never fired in a real index (fp-27c). The topics engine wrote the labels
	// before this engine runs (the DAG orders it by snapshot_documents.authority_label).
	labels, ok := env.Scores.(authorityLabelReader)
	if !ok {
		s, err := index.NewScores(env.IndexDB, env.RepoID.String())
		if err != nil {
			return fmt.Errorf("claimrules: scores store: %w", err)
		}
		labels = s
	}
	claims, err := index.NewClaims(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("claimrules: claims store: %w", err)
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("claimrules: documents: %w", err)
	}
	states, err := claimStates(ctx, claims, env.Key)
	if err != nil {
		return err
	}
	verified := humanClaimVerifications(env.L2.Ledger.Human())

	var in claimrules.Input
	for i := range docs {
		d := &docs[i]
		recs, err := pageAll(func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
			return claims.ClaimsOfDoc(ctx, d.Content, d.Doc, p)
		})
		if err != nil {
			return fmt.Errorf("claimrules: %s: claims: %w", d.Path, err)
		}
		if len(recs) == 0 {
			continue
		}
		var label string
		if labels != nil {
			if l, ok, err := labels.AuthorityLabelOf(ctx, env.Key, d.Doc); err != nil {
				return fmt.Errorf("claimrules: %s: authority: %w", d.Path, err)
			} else if ok {
				label = string(l.Label)
			}
		}
		var created int64
		if rec, err := env.Documents.Document(ctx, d.Doc); err == nil && !rec.Created.IsZero() {
			created = rec.Created.UnixMilli()
		}
		recs = recs[:min(len(recs), claimrules.MaxClaimsPerDoc)]
		for j := range recs {
			r := &recs[j]
			st := states[store.ClaimRef{Doc: r.Doc, ClaimKey: r.ClaimKey, Ordinal: r.Ordinal}]
			c := claimrules.Claim{
				Doc: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String(), ClaimKey: r.ClaimKey,
				Ordinal: r.Ordinal, ValueSignature: r.ValueSignature, Text: r.Text, PatternKey: r.PatternKey,
				Assertion: string(r.Assertion),
				Label:     r.EpistemicLabel, StartByte: r.StartByte, EndByte: r.EndByte, State: string(st.State),
				StateJudged: st.Basis == engine.Judged,
				Verified:    verified.has(d.Doc.String(), r.ClaimKey), Authority: label, CreatedMs: created,
			}
			for _, t := range r.Tokens {
				c.Tokens = append(c.Tokens, claimrules.Token{Kind: t.Kind, Value: t.Value})
			}
			in.Claims = append(in.Claims, c)
		}
	}
	hits := claimrules.Detect(&in)
	in.LineStarts = map[string][]int{}
	for _, uid := range claimrules.Docs(&in, hits) {
		i := slices.IndexFunc(docs, func(d store.SnapshotDocumentRecord) bool { return d.Doc.String() == uid })
		raw, avail, err := docRead(ctx, env, &docs[i])
		if err != nil {
			return fmt.Errorf("claimrules: %s: bytes: %w", docs[i].Path, err)
		}
		if avail == repo.Present {
			in.LineStarts[uid] = lineStarts(raw)
		}
	}
	cands, err := claimrules.Candidates(&in, hits)
	if err != nil {
		return err
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("claimrules: emit: %w", err)
		}
	}
	return nil
}

// claimStates reads every claim state of the snapshot.
func claimStates(ctx context.Context, claims *index.Claims, key store.SnapshotKey) (map[store.ClaimRef]store.ClaimStateRecord, error) {
	rows, err := pageAll(func(p store.Page) ([]store.ClaimStateRecord, store.Cursor, error) {
		return claims.States(ctx, key, store.ClaimStateFilter{}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("claimrules: states: %w", err)
	}
	out := make(map[store.ClaimRef]store.ClaimStateRecord, len(rows))
	for i := range rows {
		out[rows[i].Claim] = rows[i]
	}
	return out, nil
}

// verifiedSet holds the (doc, claim key) pairs a human judged verification covers; "" is the whole document.
type verifiedSet map[[2]string]struct{}

func (v verifiedSet) has(doc, claimKey string) bool {
	_, a := v[[2]string{doc, claimKey}]
	_, b := v[[2]string{doc, ""}]
	return a || b
}

// humanClaimVerifications collects the judged, current verifications of the human ledger view by canonical doc.
func humanClaimVerifications(human *ledgerview.Snapshot) verifiedSet {
	out := verifiedSet{}
	rows := human.Rows()
	for i := range rows.Verifications {
		v := &rows.Verifications[i]
		if v.Basis != "judged" || v.ActorKind != ledgerview.Human || v.SupersededBy != "" || v.SectionAnchor != "" {
			continue
		}
		out[[2]string{human.Canonical(v.DocID), v.ClaimKey}] = struct{}{}
	}
	return out
}

// lineStarts returns the byte offsets at which each line of raw starts.
func lineStarts(raw []byte) []int {
	out := []int{0}
	for i, b := range raw {
		if b == '\n' && i+1 < len(raw) {
			out = append(out, i+1)
		}
	}
	return out
}
