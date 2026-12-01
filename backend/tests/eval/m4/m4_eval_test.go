// Package m4 is the M4 engine eval: TestM4Eval scores the deterministic rules M4 registers against the
// expectations.json of the small, edge and injection fixture profiles (spec 11.12, 15.4).
package m4

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/tests/eval/harness"
)

// exactRules are the rules matched on (path, line) with severity, basis and default state checked (spec 11.12:
// integrity rules are exact).
var exactRules = map[string]bool{
	"integrity.broken_anchor@1": true, "integrity.broken_link@1": true, "integrity.case_mismatch@1": true,
	"integrity.link_to_renamed@1": true, "integrity.missing_reference@1": true,
}

// deferred lists expectations M4 cannot meet because they need an input only M5 produces (PO approved 2026-11-26,
// decisions/m4-32-eval-harness-and-deferrals.md). Every other expectation of a registered M4 rule is M4's to meet.
var deferred = []harness.Deferred{
	{
		Scenario: "small/telltale", Rule: "authority.competing_descriptions@1", Repo: "telltale", Path: "SETUP.md",
		Reason:   "SETUP.md vs README.md compete on the node version, which needs a shared-fact cluster from claim extraction",
		Reenable: "M5 claims/factcheck tasks",
	},
	{
		Scenario: "small/telltale", Rule: "staleness.freshness@4", Repo: "telltale", Path: "CLAUDE.md",
		Reason:   "CLAUDE.md:13 needs '/spec' directory mention extraction and command-to-manifest-fact dependencies (M5 inputs); today the file scores 81",
		Reenable: "M5 claims/factcheck tasks",
	},
}

// opts are the m4env options of the repositories that are not indexed from their folder.
var opts = map[string]harness.Opts{
	"bareWithWorktrees": {Subdir: "main"},
}

// profiles are the fixture profiles TestM4Eval scores.
var profiles = []string{"small", "edge", "injection"}

// m5Rules are registered after M4 and need what M4's run does not have (the claims ledger seed, or a second
// snapshot to compare with); tests/eval/m5 scores them with their inputs.
var m5Rules = map[string]bool{
	"consistency.doc_divergence@1": true, "provenance.certainty_escalation@1": true,
	"provenance.claim_lost_evidence@1": true, "provenance.refuted_restated@1": true,
}

func TestM4Eval(t *testing.T) {
	registered := slices.DeleteFunc(harness.RegisteredRules(), func(id string) bool { return m5Rules[id] })
	rules := harness.Rules{IDs: registered, Exact: exactRules, AllowUnplanted: map[string]bool{"orphan.no_inbound@1": true, "orphan.unreachable@1": true}}
	scored := map[string]bool{}
	for _, id := range registered {
		scored[id] = true
	}
	var failures []string
	for _, profile := range profiles {
		exp := expect.Load(t, profile)
		var got []harness.Finding
		for _, repo := range repos(exp) {
			got = append(got, harness.Run(t, profile, repo, opts[repo])...)
		}
		tb := harness.Score(exp, got, rules, deferred...)
		t.Logf("== profile %s", profile)
		harness.Report(t, tb)
		for _, f := range tb.Failures() {
			failures = append(failures, profile+": "+f)
		}
		for _, f := range harness.CheckOffsets(t, profile, exp, got, scored) {
			failures = append(failures, profile+": fix prompt offsets: "+f)
		}
	}
	for _, f := range failures {
		t.Error(f)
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
