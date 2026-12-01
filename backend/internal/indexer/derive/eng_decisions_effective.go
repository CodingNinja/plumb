package derive

import (
	"context"
	"fmt"
	"slices"
	"time"

	"plumb.app/backend/internal/engines/decisions"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() { Register(decisionsEffectiveEngine{}) }

// decisionsEffectiveEngine is the L2 engine decisions.effective (APP_DESIGN §10.10): decision_effective, the basis
// and status of every decision after the ledger's accepted registrations (a human-accepted agent registration
// becomes judged), and the decision.assumption_changed@1 candidates from re-checking each assumption's evidence
// against the snapshot's files. It writes the table only for the default snapshot (the table is repository-wide).
type decisionsEffectiveEngine struct{}

// Spec implements Engine.
func (decisionsEffectiveEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "decisions_effective", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"decisions.key", "decisions.status", "decisions.basis", "decisions.superseded_by_key",
			"decisions.source_path", "decisions.source_line", "decisions.assumptions", "decisions.title",
			"snapshot_files.path", "snapshot_files.content_oid", "snapshot_files.status",
			"ledger.accepted_registrations",
		},
		Writes: []engine.Column{
			"decision_effective.repo_id", "decision_effective.key", "decision_effective.effective_basis",
			"decision_effective.effective_status", "decision_effective.accepted_at",
			engine.CandidatesColumn(decisions.RuleAssumptionChanged),
		},
		Rules: []engine.RuleID{decisions.RuleAssumptionChanged},
	}
}

// Run implements Engine.
func (decisionsEffectiveEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: decisions_effective is an L2 engine and needs the ledger", ErrInput)
	}
	if env.Index == nil || env.IndexDB == nil || env.Candidates == nil {
		return fmt.Errorf("%w: decisions_effective needs the Index, IndexDB and Candidates", ErrInput)
	}
	ds, err := recindex.NewDecisions(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("decisions_effective: store: %w", err)
	}
	var recs []store.DecisionRecord
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := ds.Visible(ctx, env.Key, store.DecisionFilter{}, page)
		if err != nil {
			return fmt.Errorf("decisions_effective: visible: %w", err)
		}
		recs = append(recs, rows...)
		if next == "" {
			break
		}
		page.Cursor = next
	}

	if env.Key == env.Default {
		rows := make([]decisions.Row, 0, len(recs))
		for i := range recs {
			r := &recs[i]
			rows = append(rows, decisions.Row{Key: r.Key, Status: string(r.Status), Basis: string(r.Basis), SupersededBy: r.SupersededBy})
		}
		var regs []decisions.Registration
		for _, a := range env.L2.Ledger.Human().Rows().AcceptedRegistrations {
			regs = append(regs, decisions.Registration{Key: a.Key, Status: a.AcceptedStatus, AtMs: a.At})
		}
		eff := decisions.EffectiveRows(rows, regs)
		out := make([]store.EffectiveDecision, 0, len(eff))
		for _, e := range eff {
			row := store.EffectiveDecision{Key: e.Key, EffectiveBasis: engine.Basis(e.Basis), Status: store.DecisionStatus(e.Status)}
			if e.AcceptedMs > 0 {
				row.AcceptedAt = time.UnixMilli(e.AcceptedMs).UTC()
			}
			out = append(out, row)
		}
		if err := ds.Update(ctx, func(tx store.DecisionTx) error { return tx.ReplaceEffective(slices.Values(out)) }); err != nil {
			return fmt.Errorf("decisions_effective: write: %w", err)
		}
	}
	return recheckAssumptions(ctx, env, recs)
}

// recheckAssumptions emits an assumption_changed candidate for every stored assumption whose evidence changed.
func recheckAssumptions(ctx context.Context, env *Env, recs []store.DecisionRecord) error {
	var ds []decisions.Decided
	want := map[string]bool{}
	for i := range recs {
		r := &recs[i]
		if r.Assumptions == "" {
			continue
		}
		as, err := decisions.Parse(r.Assumptions)
		if err != nil {
			return fmt.Errorf("decisions_effective: assumptions of %s: %w", r.Key, err)
		}
		for _, a := range as {
			for _, id := range a.EvidenceIDs {
				ref, _ := decisions.SplitEvidence(id)
				want[ref] = true
			}
		}
		ds = append(ds, decisions.Decided{Key: r.Key, Title: r.Title, Path: r.SourcePath, Line: r.SourceLine, Assumptions: as})
	}
	if len(ds) == 0 {
		return nil
	}
	current := map[string]string{}
	files, err := shownFiles(ctx, env)
	if err != nil {
		return fmt.Errorf("decisions_effective: files: %w", err)
	}
	for i := range files {
		if f := &files[i]; want[f.Path.String()] && !f.Content.IsZero() {
			current[f.Path.String()] = f.Content.String()
		}
	}
	cands, err := decisions.Findings(&decisions.FindingsInput{Decisions: ds, Current: current})
	if err != nil {
		return err
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("decisions_effective: emit: %w", err)
		}
	}
	return nil
}
