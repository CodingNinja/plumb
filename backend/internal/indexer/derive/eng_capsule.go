package derive

import (
	"context"
	"fmt"
	"slices"
	"time"

	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() { Register(capsuleEngine{}) }

// capsuleEngine is the L2 capsule engine (APP_DESIGN §10.16, engines/capsule): one memory capsule per subsystem at
// the default budget, built from the same inputs as the on-demand query.Capsule (query.CapsuleCorpus) and stored
// with ReplaceCapsules. It always derives the whole snapshot: a capsule reads findings, decisions, claims and the
// ledger, so any change can alter any subsystem's capsule, and the hash tells readers what changed.
type capsuleEngine struct{}

// Spec implements Engine.
func (capsuleEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "capsules", Pack: engine.PackCore, Version: 2, Layer: engine.L2,
		Reads: []engine.Column{
			"subsystems.key", "subsystems.coverage", "entity_members.member_id", "entity_members.member_kind",
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.intent",
			"snapshot_documents.lifecycle_base", "snapshot_documents.last_changed_commit_id",
			"doc_scores.authority", "doc_scores.freshness_band", "doc_scores.validity",
			"findings.fingerprint", "findings.rule_id", "findings.severity", "findings.title", "findings.subject_path",
			"suppression_matches.fingerprint", "fingerprint_aliases.ledger_fingerprint",
			"ledger.finding_states", "ledger.refutations", "ledger.verifications",
		},
		Writes: []engine.Column{
			"capsules.subsystem_key", "capsules.budget_tokens", "capsules.capsule_hash", "capsules.token_estimate",
			"capsules.markdown", "capsules.json", "capsules.built_at",
		},
	}
}

// Run implements Engine.
func (capsuleEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil || env.IndexDB == nil {
		return fmt.Errorf("%w: capsules is an L2 engine and needs the L2 context, the ledger snapshot and the IndexDB", ErrInput)
	}
	readers, err := query.OpenCapsuleReaders(env.IndexDB, env.RepoID)
	if err != nil {
		return fmt.Errorf("capsules: %w", err)
	}
	if env.Findings != nil { // this pass's findings are staged until it ends: read them, so the capsule matches get_context
		readers.Findings = env.Findings
	}
	asOf := time.UnixMilli(env.L2.Context.AsOf).UTC()
	corpus, err := query.LoadCapsuleCorpus(ctx, readers, env.Key, query.CapsuleMeta{
		Snapshot: env.Key.Name, AsOf: asOf, Ledger: env.L2.Ledger,
	})
	if err != nil {
		return err
	}
	subs, err := corpus.Subsystems(ctx)
	if err != nil {
		return err
	}
	recs := make([]store.CapsuleRecord, 0, len(subs))
	for i := range subs {
		in, err := corpus.Inputs(ctx, &subs[i])
		if err != nil {
			return fmt.Errorf("capsules: %s: %w", subs[i].Key, err)
		}
		c := capsule.Build(&in, capsule.DefaultBudget)
		recs = append(recs, store.CapsuleRecord{
			Subsystem: subs[i].Key, BudgetTokens: capsule.DefaultBudget, CapsuleHash: c.Hash, TokenEstimate: c.TokenEstimate,
			Markdown: c.Markdown, JSON: c.JSON, BuiltAt: asOf,
		})
	}
	views, err := recindex.NewViews(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("capsules: views: %w", err)
	}
	if err := views.Update(ctx, func(tx store.ViewTx) error { return tx.ReplaceCapsules(env.Key, slices.Values(recs)) }); err != nil {
		return fmt.Errorf("capsules: write: %w", err)
	}
	return nil
}
