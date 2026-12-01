package findings_test

import (
	"errors"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/findings"
)

var (
	ruleLink = engine.MustRuleID("integrity.broken_link@1")
	ruleStal = engine.MustRuleID("staleness.freshness@3")
)

func rules(t *testing.T) *engine.RuleSet {
	t.Helper()
	rs, err := engine.NewRuleSet([]engine.Rule{
		{
			ID: ruleLink, Pack: engine.PackCore, Category: engine.CategoryIntegrity, DefaultSeverity: engine.Medium,
			Basis: engine.Observed, TitleTemplate: "Broken link {target}", FixPromptTemplate: "Fix `{target}`.",
		},
		{
			ID: ruleStal, Pack: engine.PackCore, Category: engine.CategoryStaleness, DefaultSeverity: engine.Medium,
			Basis: engine.Inferred, TitleTemplate: "Stale {doc_path}", FixPromptTemplate: "Update {doc_path}.",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func cand(rule engine.RuleID, doc, key string, sev engine.Severity) engine.Candidate {
	basis := engine.Observed
	if rule == ruleStal {
		basis = engine.Inferred
	}
	return engine.Candidate{
		Rule: rule, Subject: engine.Subject{Kind: engine.NodeDoc, ID: doc, Path: doc + ".md", Line: 1},
		SubjectKey: doc, EvidenceKey: key, Severity: sev, Basis: basis, Title: "t " + key,
		Evidence:    []engine.Evidence{{Kind: engine.EvidenceLink, Path: doc + ".md", StartLine: 1, EndLine: 1, Excerpt: key}},
		Explanation: engine.Explanation{Summary: "why " + key}, FixPrompt: "fix " + key,
	}
}

func build(t *testing.T, in *findings.Input) findings.Result {
	t.Helper()
	if in.Rules == nil {
		in.Rules = rules(t)
	}
	res, err := findings.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestNoEvidenceRefused(t *testing.T) {
	c := cand(ruleLink, "d_a", "x", engine.High)
	c.Evidence = nil
	_, err := findings.Build(&findings.Input{Rules: rules(t), Candidates: []engine.Candidate{c}})
	if !errors.Is(err, engine.ErrCandidate) {
		t.Fatalf("err = %v, want ErrCandidate", err)
	}
}

func TestUnregisteredRuleAndBasisRefused(t *testing.T) {
	c := cand(engine.MustRuleID("integrity.unknown@1"), "d_a", "x", engine.High)
	if _, err := findings.Build(&findings.Input{Rules: rules(t), Candidates: []engine.Candidate{c}}); !errors.Is(err, engine.ErrCandidate) {
		t.Errorf("unregistered rule: %v", err)
	}
	c = cand(ruleLink, "d_a", "x", engine.High)
	c.Basis = engine.Hypothesis
	if _, err := findings.Build(&findings.Input{Rules: rules(t), Candidates: []engine.Candidate{c}}); !errors.Is(err, engine.ErrCandidate) {
		t.Errorf("hypothesis basis: %v", err)
	}
	if _, err := findings.Build(&findings.Input{}); !errors.Is(err, findings.ErrInput) {
		t.Errorf("no catalogue: %v", err)
	}
}

func TestSeverityBump(t *testing.T) {
	res := build(t, &findings.Input{
		InstructionDocs:  map[string]bool{"d_claude": true},
		InstructionPaths: map[string]bool{"AGENTS.md": true},
		AsOf:             1234,
		Candidates: []engine.Candidate{
			cand(ruleStal, "d_claude", "a", engine.Medium),
			cand(ruleStal, "d_plain", "a", engine.Medium),
			cand(ruleLink, "d_claude", "crit", engine.Critical),
			func() engine.Candidate { // a non-doc subject on an instruction file path
				c := cand(ruleLink, "AGENTS.md", "f", engine.Low)
				c.Subject = engine.Subject{Kind: engine.NodeFile, ID: "AGENTS.md", Path: "AGENTS.md"}
				return c
			}(),
		},
	})
	got := map[string]engine.Severity{}
	for i := range res.Findings {
		f := &res.Findings[i]
		got[f.Subject.ID+"/"+f.EvidenceKey] = f.Severity
		if f.DetectedAt != 1234 {
			t.Errorf("detected_at = %d", f.DetectedAt)
		}
	}
	want := map[string]engine.Severity{
		"d_claude/a": engine.High, "d_plain/a": engine.Medium, "d_claude/crit": engine.Critical, "AGENTS.md/f": engine.Medium,
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: severity %q, want %q", k, got[k], w)
		}
	}
	// The bump never changes the fingerprint.
	if res.Findings[0].Fingerprint == "" {
		t.Fatal("no fingerprint")
	}
	for i := range res.Findings {
		f := &res.Findings[i]
		if f.Fingerprint != engine.Fingerprint(f.Rule, f.SubjectKey, f.EvidenceKey) {
			t.Errorf("fingerprint of %s changed by the bump", f.SubjectKey)
		}
	}
}

// The four history-rewrite shapes of §9.1.2: the ledger judged the finding under the pre-rewrite doc id; the live
// doc is the canonical one. Each shape differs only in the doc_aliases reason.
func TestAliasFingerprintsForHistoryRewrites(t *testing.T) {
	for _, tc := range []struct{ reason, alias string }{
		{"squash_merge", "b_squash"}, {"rebase", "b_rebase"}, {"unshallow", "d_shallow"}, {"history_rewrite", "d_old"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			ledgerFP := engine.Fingerprint(ruleLink, tc.alias, "docs/gone.md")
			in := &findings.Input{
				Candidates: []engine.Candidate{cand(ruleLink, "d_live", "docs/gone.md", engine.High)},
				Aliases:    []findings.DocAlias{{Alias: tc.alias, Canonical: "d_live"}},
				HasState:   func(fp string) bool { return fp == ledgerFP },
			}
			res := build(t, in)
			live := engine.Fingerprint(ruleLink, "d_live", "docs/gone.md")
			if len(res.Aliases) != 1 || res.Aliases[0] != (findings.Alias{Fingerprint: live, LedgerFingerprint: ledgerFP}) {
				t.Fatalf("aliases = %+v", res.Aliases)
			}
		})
	}
}

func TestAliasRules(t *testing.T) {
	live := engine.Fingerprint(ruleLink, "d_live", "k")
	a1 := engine.Fingerprint(ruleLink, "d_a1", "k")
	a2 := engine.Fingerprint(ruleLink, "d_a2", "k")
	base := func(has func(string) bool) findings.Result {
		return build(t, &findings.Input{
			Candidates: []engine.Candidate{cand(ruleLink, "d_live", "k", engine.High)},
			Aliases:    []findings.DocAlias{{Alias: "d_a2", Canonical: "d_live"}, {Alias: "d_a1", Canonical: "d_live"}, {Alias: "d_x", Canonical: "d_x"}},
			HasState:   has,
		})
	}
	if r := base(func(string) bool { return false }); len(r.Aliases) != 0 {
		t.Errorf("no ledger state: %+v", r.Aliases)
	}
	if r := base(func(fp string) bool { return fp == live || fp == a1 }); len(r.Aliases) != 0 {
		t.Errorf("live fingerprint has its own state, no alias wanted: %+v", r.Aliases)
	}
	r := base(func(fp string) bool { return fp == a1 || fp == a2 })
	if len(r.Aliases) != 1 || r.Aliases[0].LedgerFingerprint != a1 {
		t.Errorf("two aliases with state: the smallest alias uid wins, got %+v", r.Aliases)
	}
	if r := build(t, &findings.Input{Candidates: []engine.Candidate{cand(ruleLink, "d_live", "k", engine.High)}}); r.Aliases != nil {
		t.Errorf("no ledger: %+v", r.Aliases)
	}
}

func TestDiffNewResolvedChanged(t *testing.T) {
	keep := cand(ruleLink, "d_a", "keep", engine.Medium)
	changed := cand(ruleLink, "d_a", "changed", engine.Medium)
	fresh := cand(ruleLink, "d_a", "fresh", engine.Medium)
	fk, _ := engine.NewFinding(&keep, rules(t))
	fc, _ := engine.NewFinding(&changed, rules(t))
	goneFP := engine.Fingerprint(ruleLink, "d_a", "gone")
	res := build(t, &findings.Input{
		Candidates: []engine.Candidate{fresh, changed, keep},
		Tip:        "tip2",
		Previous: []findings.Previous{
			{Fingerprint: fk.Fingerprint, Rule: ruleLink, Severity: engine.Medium, EvidenceHash: fk.EvidenceHash, FirstSeen: "tip0"},
			{Fingerprint: fc.Fingerprint, Rule: ruleLink, Severity: engine.Medium, EvidenceHash: "old", FirstSeen: "tip1"},
			{Fingerprint: goneFP, Rule: ruleLink, Severity: engine.High, SubjectPath: "d_a.md", FirstSeen: "tip0"},
		},
	})
	d := res.Diff
	freshFP := engine.Fingerprint(ruleLink, "d_a", "fresh")
	if !slices.Equal(d.New, []string{freshFP}) {
		t.Errorf("new = %v", d.New)
	}
	if !slices.Equal(d.Changed, []string{fc.Fingerprint}) {
		t.Errorf("changed = %v", d.Changed)
	}
	if len(d.Resolved) != 1 || d.Resolved[0] != (findings.Resolved{
		Fingerprint: goneFP, Rule: ruleLink, Severity: engine.High, SubjectPath: "d_a.md", Commit: "tip2",
	}) {
		t.Errorf("resolved = %+v", d.Resolved)
	}
	first := map[string]string{}
	for i := range res.Findings {
		first[res.Findings[i].Fingerprint] = res.Findings[i].FirstSeen
	}
	if first[fk.Fingerprint] != "tip0" || first[fc.Fingerprint] != "tip1" || first[freshFP] != "tip2" {
		t.Errorf("first seen = %v", first)
	}
}

func TestFirstSeenFromCandidate(t *testing.T) {
	c := cand(ruleLink, "d_a", "k", engine.Low)
	c.FirstSeenCommit = "abc"
	res := build(t, &findings.Input{Candidates: []engine.Candidate{c}, Tip: "tip"})
	if res.Findings[0].FirstSeen != "abc" {
		t.Errorf("first seen = %q", res.Findings[0].FirstSeen)
	}
}

func TestColdBuildHasNoDiffHistory(t *testing.T) {
	res := build(t, &findings.Input{Candidates: []engine.Candidate{cand(ruleLink, "d_a", "k", engine.Low)}, Tip: "t"})
	if len(res.Diff.Resolved) != 0 || len(res.Diff.Changed) != 0 || len(res.Diff.New) != 1 {
		t.Errorf("diff = %+v", res.Diff)
	}
}

func TestDeterministicUnderCandidateOrder(t *testing.T) {
	var cands []engine.Candidate
	for _, d := range []string{"d_a", "d_b", "d_c"} {
		for _, k := range []string{"1", "2", "3"} {
			cands = append(cands, cand(ruleLink, d, k, engine.Medium), cand(ruleStal, d, k, engine.Low))
		}
	}
	dupe := cand(ruleLink, "d_a", "1", engine.High) // same fingerprint, higher severity: it wins in every order
	cands = append(cands, dupe)
	in := func(c []engine.Candidate) *findings.Input {
		return &findings.Input{
			Candidates: c, InstructionDocs: map[string]bool{"d_b": true}, Tip: "t", AsOf: 9,
			Aliases:  []findings.DocAlias{{Alias: "d_old", Canonical: "d_c"}},
			HasState: func(fp string) bool { return fp == engine.Fingerprint(ruleLink, "d_old", "2") },
		}
	}
	want := build(t, in(slices.Clone(cands)))
	if want.Duplicates != 1 || len(want.Findings) != 18 || len(want.Aliases) != 1 {
		t.Fatalf("baseline: dups %d findings %d aliases %d", want.Duplicates, len(want.Findings), len(want.Aliases))
	}
	for seed := range 20 {
		// Rotations of the list and of its reverse: 20 distinct orders without a random source.
		shuffled := slices.Clone(cands)
		if seed%2 == 1 {
			slices.Reverse(shuffled)
		}
		shuffled = append(shuffled[seed:], shuffled[:seed]...)
		got := build(t, in(shuffled))
		if len(got.Findings) != len(want.Findings) || !slices.Equal(got.Aliases, want.Aliases) {
			t.Fatalf("seed %d: shape differs", seed)
		}
		for i := range got.Findings {
			g, w := &got.Findings[i], &want.Findings[i]
			if g.Fingerprint != w.Fingerprint || g.Severity != w.Severity || g.EvidenceHash != w.EvidenceHash ||
				g.FirstSeen != w.FirstSeen || g.DetectedAt != w.DetectedAt || string(g.ExplanationJSON) != string(w.ExplanationJSON) {
				t.Fatalf("seed %d: finding %d differs: %+v vs %+v", seed, i, g.Fingerprint, w.Fingerprint)
			}
		}
	}
	// Sorted by fingerprint.
	if !slices.IsSortedFunc(want.Findings, func(a, b findings.Finding) int {
		switch {
		case a.Fingerprint < b.Fingerprint:
			return -1
		case a.Fingerprint > b.Fingerprint:
			return 1
		}
		return 0
	}) {
		t.Error("findings not sorted by fingerprint")
	}
}
