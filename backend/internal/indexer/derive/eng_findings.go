package derive

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/dups"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/findings"
	"plumb.app/backend/internal/engines/freshness"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/engines/islands"
	"plumb.app/backend/internal/engines/lifecycle"
	"plumb.app/backend/internal/engines/orphans"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

func init() { Register(findingsEngine{}) }

// EntityFindingResolved is the change-feed entity (S4, index feed) that records a resolved finding: the entity id is
// the fingerprint, the content hash the resolving commit's oid (empty for a folder snapshot, which has no commit).
const EntityFindingResolved = "finding_resolved"

// findingsInstructionIntent is the intent of the agent instruction files (§10.8: +1 severity).
const findingsInstructionIntent = "agent_instructions"

var (
	ruleMu      sync.Mutex
	ruleSources = []func() []engine.Rule{
		dups.Rules, lifecycle.Rules, islands.Rules, integrity.Rules, freshness.Rules, orphans.Rules,
	}
)

// RegisterRules adds a source of finding rules to the catalogue the findings engine accepts candidates for. An
// engine package that lands a finding rule calls it from the init of its eng_<name>.go; the findings engine reads
// the candidates of every registered rule and refuses a candidate of any other.
func RegisterRules(source func() []engine.Rule) {
	ruleMu.Lock()
	defer ruleMu.Unlock()
	ruleSources = append(ruleSources, source)
}

// FindingRules returns every registered finding rule, sorted by id.
func FindingRules() []engine.Rule {
	ruleMu.Lock()
	sources := slices.Clone(ruleSources)
	ruleMu.Unlock()
	var out []engine.Rule
	for _, s := range sources {
		out = append(out, s()...)
	}
	slices.SortFunc(out, func(a, b engine.Rule) int { return a.ID.Compare(b.ID) })
	return out
}

// findingsEngine is the L2 findings engine (APP_DESIGN §10.12, engines/findings): it turns every candidate of every
// registered rule into a findings row with its evidence, raises instruction-file findings by one severity step,
// writes the fingerprint aliases that let ledger states follow doc_aliases, and diffs against the previous run.
type findingsEngine struct{}

// Spec implements Engine.
func (findingsEngine) Spec() engine.Spec {
	rules := FindingRules()
	reads := []engine.Column{
		"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.intent",
		"ledger.finding_states", "ledger.doc_aliases",
	}
	for i := range rules {
		reads = append(reads, engine.CandidatesColumn(rules[i].ID))
	}
	return engine.Spec{
		Name: "findings", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: reads,
		Writes: []engine.Column{
			"findings.fingerprint", "findings.rule_id", "findings.rule_version", "findings.category", "findings.severity",
			"findings.default_state", "findings.subject_kind", "findings.subject_id", "findings.subject_path",
			"findings.subject_line", "findings.title", "findings.explanation", "findings.evidence_hash", "findings.basis",
			"findings.ai_cache_key", "findings.first_seen_commit_oid", "findings.detected_at",
			"finding_evidence.finding_id", "finding_evidence.evidence_id",
			"fingerprint_aliases.fingerprint", "fingerprint_aliases.ledger_fingerprint",
		},
	}
}

// Run implements Engine.
func (findingsEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: findings is an L2 engine and needs the L2 context and the ledger snapshot", ErrInput)
	}
	if env.Documents == nil || env.Index == nil || env.Findings == nil || env.Candidates == nil {
		return fmt.Errorf("%w: findings needs the Documents, Index, Findings and Candidates", ErrInput)
	}
	rules, err := engine.NewRuleSet(FindingRules())
	if err != nil {
		return fmt.Errorf("findings: rule catalogue: %w", err)
	}
	snap, err := findingsSnapshot(ctx, env)
	if err != nil {
		return err
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("findings: documents: %w", err)
	}
	instrDocs, instrPaths := map[string]bool{}, map[string]bool{}
	for i := range docs {
		if docs[i].Intent == findingsInstructionIntent {
			instrDocs[docs[i].Doc.String()] = true
			instrPaths[docs[i].Path.String()] = true
		}
	}
	old, err := pageAll(func(p store.Page) ([]store.FindingRecord, store.Cursor, error) {
		return env.Findings.Findings(ctx, env.Key, store.FindingFilter{}, p)
	})
	if err != nil {
		return fmt.Errorf("findings: previous run: %w", err)
	}
	prev := make([]findings.Previous, 0, len(old))
	for i := range old {
		o := &old[i]
		prev = append(prev, findings.Previous{
			Fingerprint: o.Fingerprint, Rule: o.Rule, Severity: o.Severity, SubjectPath: o.Subject.Path,
			EvidenceHash: o.EvidenceHash, FirstSeen: oidString(o.FirstSeenCommit),
		})
	}

	// Only human judgments count for derivation (§10.0): the alias join reads the human finding states.
	human := env.L2.Ledger.Human()
	var aliases []findings.DocAlias
	for _, a := range env.L2.Ledger.Rows().DocAliases {
		aliases = append(aliases, findings.DocAlias{Alias: a.AliasDocID, Canonical: a.CanonicalDocID})
	}
	res, err := findings.Build(&findings.Input{
		Rules: rules, Candidates: env.Candidates.All(), InstructionDocs: instrDocs, InstructionPaths: instrPaths,
		Aliases: aliases, Previous: prev, Tip: oidString(snap.Tip), AsOf: env.L2.Context.AsOf,
		HasState: func(fp string) bool { _, ok := human.EffectiveState(fp); return ok },
	})
	if err != nil {
		return err
	}

	recs := make([]store.FindingRecord, 0, len(res.Findings))
	for i := range res.Findings {
		rec, err := findingRecord(&res.Findings[i])
		if err != nil {
			return err
		}
		recs = append(recs, rec)
	}
	links := make([]store.FingerprintAlias, 0, len(res.Aliases))
	for _, a := range res.Aliases {
		links = append(links, store.FingerprintAlias{Fingerprint: a.Fingerprint, LedgerFingerprint: a.LedgerFingerprint})
	}
	// Emit before the replace: the two stores cannot share a transaction, and a crash between them must not lose
	// the resolution (a rerun still sees the fingerprint in the previous run and emits again; the upsert is idempotent).
	if err := emitResolved(ctx, env, &snap, res.Diff.Resolved); err != nil {
		return err
	}
	if err := env.Findings.Update(ctx, func(tx store.FindingTx) error {
		if err := tx.ReplaceFindings(env.Key, slices.Values(recs)); err != nil {
			return err
		}
		return tx.ReplaceFingerprintAliases(env.Key, slices.Values(links))
	}); err != nil {
		return fmt.Errorf("findings: write: %w", err)
	}
	return nil
}

// findingsSnapshot returns the snapshot row of env.Key (its tip and whether it is the default).
func findingsSnapshot(ctx context.Context, env *Env) (store.Snapshot, error) {
	all, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return env.Index.Snapshots(ctx, p) })
	if err != nil {
		return store.Snapshot{}, fmt.Errorf("findings: snapshots: %w", err)
	}
	for i := range all {
		if all[i].Key == env.Key {
			return all[i], nil
		}
	}
	return store.Snapshot{}, fmt.Errorf("findings: snapshot %s: %w", env.Key.ViewID(), store.ErrNotFound)
}

// emitResolved appends one change-feed row per resolved finding, in fingerprint order, in one unit (S4): the
// resolving commit is this run's tip. The diff is operational and never part of the L2 findings summary.
func emitResolved(ctx context.Context, env *Env, snap *store.Snapshot, resolved []findings.Resolved) error {
	if len(resolved) == 0 {
		return nil
	}
	if env.IndexDB == nil {
		return fmt.Errorf("%w: findings needs the IndexDB to record %d resolved findings", ErrInput, len(resolved))
	}
	view := snap.Key.ViewID()
	if snap.Default {
		view = "primary"
	}
	return env.IndexDB.Update(ctx, func(tx *infra.Tx) error {
		for i := range resolved {
			err := tx.Emit(store.Change{
				RepoID: env.RepoID.String(), ViewID: view, EntityKind: EntityFindingResolved,
				EntityID: resolved[i].Fingerprint, Op: store.OpUpsert, ContentHash: resolved[i].Commit,
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// findingRecord converts a finding into its store row. Evidence beyond store.MaxFindingEvidence is not written
// (the evidence hash still covers all of it).
func findingRecord(f *findings.Finding) (store.FindingRecord, error) {
	var first core.ObjectID
	if f.FirstSeen != "" {
		oid, err := core.ParseObjectID(f.FirstSeen)
		if err != nil {
			return store.FindingRecord{}, fmt.Errorf("findings: first seen commit of %s: %w", f.Fingerprint, err)
		}
		first = oid
	}
	ev := f.Evidence
	if len(ev) > store.MaxFindingEvidence {
		ev = ev[:store.MaxFindingEvidence]
	}
	return store.FindingRecord{
		Fingerprint: f.Fingerprint, Rule: f.Rule, DefaultState: string(f.DefaultState), Category: f.Category,
		Severity: f.Severity, Subject: f.Subject, Title: f.Title, Explanation: string(f.ExplanationJSON),
		EvidenceHash: f.EvidenceHash, Basis: f.Basis, FirstSeenCommit: first,
		DetectedAt: time.UnixMilli(f.DetectedAt).UTC(), Evidence: ev,
	}, nil
}

// oidString returns the hex of oid, "" for the zero id.
func oidString(oid core.ObjectID) string {
	if oid.IsZero() {
		return ""
	}
	return oid.String()
}
