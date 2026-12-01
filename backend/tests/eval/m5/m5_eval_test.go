// Package m5 is the M5 engine eval: TestM5Eval scores the deterministic rules M5 registers against the
// expectations.json of the small, edge, injection and refusals fixture profiles (spec 11.12, 15.4), with M4's
// harness unchanged.
package m5

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/store/storetest/ledgerseed"
	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/tests/eval/harness"
)

// m5Rules are the finding rules M5's engines own (design/plans/M5-plan.md notes, "Rule ids and owners"). The extractor
// rules (claims.checkable@1, claims.spo@1, claims.epistemic_vocab@1), refusal.basis@1, instructions.stack@1 and
// impact.simulate@1 emit no findings: they are scored by the structured tests and listed in nonFinding.
var m5Rules = []string{
	"claims.evidence@1",
	"provenance.claim_lost_evidence@1", "consistency.claim_value_conflict@1", "provenance.certainty_escalation@1",
	"refutation.match@1", "provenance.refuted_restated@1",
	"refusal.premise@1",
	"instructions.dead_reference@2", "instructions.points_to_superseded@1", "instructions.conflict@1",
	"instructions.duplicate_drift@1", "instructions.absolute_unscoped@1", "instructions.agent_written_unreviewed@2",
	"instructions.stale_vs_decision@1",
	"instructions.command_mismatch@1", "consistency.toolchain_mismatch@1",
	"safety.agent_directed_text@1",
	"decision.assumption_changed@1", "decision.tripwire_hit@1",
	"consistency.doc_divergence@1",
	"agent.source_without_docs@1",
}

// divergenceRule is scored by TestM5DocDivergence: its findings live on the branch and worktree snapshots, and
// harness.Run reads the default snapshot only.
const divergenceRule = "consistency.doc_divergence@1"

// onDemand are M5 rules that no DAG engine emits during indexing: they are produced by the on-demand query APIs
// (backend/internal/indexer/query) and scored by their own tests (TestM5PremiseRefusal, TestM5QualityGate).
var onDemand = map[string]string{
	"refusal.premise@1":           "query.Refusal on a pasted refusal (TestM5PremiseRefusal)",
	"agent.source_without_docs@1": "query.Gate on a commit range (TestM5QualityGate)",
}

// nonFinding are rules M5 registers that never produce a finding row (extractor and edge rules).
var nonFinding = []string{
	"claims.checkable@1", "claims.spo@1", "claims.epistemic_vocab@1", "refusal.basis@1", "instructions.stack@1",
	"impact.simulate@1",
}

// queryOnly are non-finding rules owned by an on-demand API instead of a DAG engine.
var queryOnly = []string{"refusal.basis@1", "impact.simulate@1"}

// outOfScope are expectation rules (or expectation sections) no M4 or M5 engine registers, with the reason and
// the milestone that adds them (never silently dropped).
var outOfScope = map[string]string{
	"instructions.directive@2":               "negative-only rule id of edge/nonEnglish: no directive is extracted from de/ja docs; scored as 'no instructions.* finding on nonEnglish'",
	"parse_error":                            "negative-only marker of edge/encodings: checked by M3b's parse tests, not a rule",
	"any@high":                               "negative marker: every high/critical finding of the repo breaks it (harness)",
	"expected_alignment":                     "spec 10.20 alignment is a Should, built in M13",
	"expected_belief_trace":                  "belief traces need agent transcripts (M13 / v1.x)",
	"refusal source attribution and masking": "the Refusal Report (planted-token masking, source attribution) is M13",
}

// profiles are the fixture profiles TestM5Eval scores.
var profiles = []string{"small", "edge", "injection", "refusals"}

// opts gives each scenario repository its options. small/telltale carries both M5 ledger seeds: claimValues (the
// verification behind claim_lost_evidence) and premiseRefusal (the refutation behind refuted_restated).
var opts = map[string]harness.Opts{
	"bareWithWorktrees": {Subdir: "main"},
	"telltale": {LedgerSeed: "claimValues", Seed: func(t *testing.T, m *m3env.Env) {
		t.Helper()
		_, err := ledgerseed.Load(t.Context(), m.Files.Ledger(), expect.SeedPath(t, "premiseRefusal"),
			ledgerseed.Target{RepoID: m.ID, Org: m.Registered.OrgID})
		storetest.NoErr(t, err, "ledgerseed.Load premiseRefusal")
	}},
}

func TestM5Eval(t *testing.T) {
	registered := harness.RegisteredRules()
	var ids []string
	for _, id := range m5Rules {
		if _, ok := onDemand[id]; !ok && id != divergenceRule {
			ids = append(ids, id)
		}
	}
	rules := harness.Rules{IDs: ids, Exact: map[string]bool{}}
	scored := map[string]bool{}
	for _, id := range ids {
		scored[id] = true
	}
	for _, id := range append(slices.Clone(m5Rules), nonFinding...) {
		if _, ok := onDemand[id]; !ok && !slices.Contains(registered, id) && !slices.Contains(queryOnly, id) {
			t.Errorf("M5 rule not registered by any derive engine: %s", id)
		}
	}
	for _, profile := range profiles {
		t.Run(profile, func(t *testing.T) {
			exp := expect.Load(t, profile)
			var got []harness.Finding
			for _, repo := range repos(exp) {
				got = append(got, harness.Run(t, profile, repo, opts[repo])...)
			}
			tb := harness.Score(exp, got, rules)
			harness.Report(t, tb)
			failures := tb.Failures()
			for _, f := range harness.CheckOffsets(t, profile, exp, got, scored) {
				failures = append(failures, "fix prompt offsets: "+f)
			}
			if profile == "edge" {
				failures = append(failures, nonEnglishQuiet(got)...)
			}
			for _, f := range failures {
				t.Error(f)
			}
		})
	}
}

// nonEnglishQuiet asserts the edge/nonEnglish negatives that name rule ids no engine uses: no directive or claim
// rule fires on the de/ja docs.
func nonEnglishQuiet(got []harness.Finding) []string {
	var out []string
	for i := range got {
		g := &got[i]
		if g.Repo != "nonEnglish" {
			continue
		}
		for _, p := range []string{"instructions.", "claims.", "provenance.", "consistency.claim_value_conflict"} {
			if len(g.Rule) >= len(p) && g.Rule[:len(p)] == p {
				out = append(out, "edge/nonEnglish: "+g.Rule+" fired on "+g.Path)
			}
		}
	}
	return out
}

// TestM5EvalCoverage: every rule in every profile's expected_findings and negatives is registered by M4 or M5, or
// is on outOfScope with a reason.
func TestM5EvalCoverage(t *testing.T) {
	registered := harness.RegisteredRules()
	for _, profile := range profiles {
		exp := expect.Load(t, profile)
		seen := map[string]bool{}
		for i := range exp.ExpectedFindings {
			seen[exp.ExpectedFindings[i].Rule] = true
		}
		for i := range exp.Negative {
			seen[exp.Negative[i].Rule] = true
		}
		for _, r := range slices.Sorted(func(yield func(string) bool) {
			for k := range seen {
				if !yield(k) {
					return
				}
			}
		}) {
			if slices.Contains(registered, r) {
				continue
			}
			if why, ok := onDemand[r]; ok {
				t.Logf("%s %s is on demand: %s", profile, r, why)
				continue
			}
			if why, ok := outOfScope[r]; ok {
				t.Logf("%s %s out of scope: %s", profile, r, why)
				continue
			}
			t.Errorf("%s: rule %s is in the expectations but neither registered nor listed out of scope", profile, r)
		}
	}
	for k, why := range outOfScope {
		if slices.Contains(registered, k) {
			t.Errorf("outOfScope lists %s, which is now registered: drop it (%s)", k, why)
		}
	}
}

// repos returns the repositories an expectations file mentions (findings and negatives), sorted.
func repos(exp *expect.Expectations) []string {
	set := map[string]bool{}
	for i := range exp.ExpectedFindings {
		set[exp.ExpectedFindings[i].Repo] = true
	}
	for i := range exp.Negative {
		set[exp.Negative[i].Repo] = true
	}
	out := make([]string, 0, len(set))
	for r := range set {
		out = append(out, r)
	}
	slices.Sort(out)
	return out
}
