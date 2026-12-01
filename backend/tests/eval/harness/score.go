package harness

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/testsupport/expect"
)

// Thresholds of the non-exact rules (spec 11.12).
const (
	MinPrecision = 0.95
	MinRecall    = 0.90
	// WarnRecall is the floor of the recall warning band (BUILD_PROMPT M4 acceptance, PO 2026-11-26): a recall below
	// MinRecall and at or above WarnRecall is a warning, not a failure. Precision below MinPrecision always fails.
	WarnRecall = 0.80
)

// Rules selects what Score scores.
type Rules struct {
	// IDs are the rules to score (stored ids such as "integrity.broken_link@1"); expectations and findings of any
	// other rule are ignored by Score (expectations are listed as not implemented yet).
	IDs []string
	// Exact are the rules matched on (repo, path, line) whose severity, basis and default state must match as well;
	// everything else matches on (repo, path) and only lists attribute mismatches.
	Exact map[string]bool
	// AllowUnplanted names the rules whose findings in a profile that plants none of them are listed, not counted
	// as false positives (the edge profile's orphans: m4-32). Every other unplanted finding is a false positive.
	AllowUnplanted map[string]bool
}

// Deferred is an expectation that cannot be met yet: it is excluded from scoring and listed with its reason and the
// rule or task that re-enables it. Empty Path and Repo match every path and repo of the rule.
type Deferred struct {
	Scenario string
	Rule     string
	Repo     string
	Path     string
	Reason   string
	Reenable string
}

func (d *Deferred) matches(rule, repo, path string) bool {
	return d.Rule == rule && (d.Repo == "" || d.Repo == repo) && (d.Path == "" || d.Path == path)
}

// RuleScore is one row of the per-rule table.
type RuleScore struct {
	Rule       string
	Exact      bool
	TP, FP, FN int
	Precision  float64
	Recall     float64
	// Mismatches list matched findings with a wrong severity, basis or default state (failures for exact rules).
	Mismatches []string
	// Misses and Extras name the expected findings not produced and the produced ones not expected.
	Misses, Extras []string
	// Lines lists, for non-exact rules, matches whose line differs (reported, not a failure).
	Lines []string
	// Violations are broken negatives of this rule.
	Violations []string
	// Unplanted lists findings of a rule the profile plants no expectation for: reported, not false positives.
	Unplanted []string
}

// RecallWarning reports whether the recall is in the warning band: below MinRecall, at or above WarnRecall.
func (r *RuleScore) RecallWarning() bool {
	return !r.Exact && r.Recall < MinRecall && r.Recall >= WarnRecall
}

// Pass reports whether the row meets its gate: exact rules need no FP, FN or mismatch; the others P and R.
func (r *RuleScore) Pass() bool {
	if len(r.Violations) > 0 {
		return false
	}
	if r.Exact {
		return r.FP == 0 && r.FN == 0 && len(r.Mismatches) == 0
	}
	return r.Precision >= MinPrecision && r.Recall >= WarnRecall
}

// Table is the result of Score.
type Table struct {
	Rows []RuleScore
	// NotImplemented lists rules with expectations that are not in Rules.IDs.
	NotImplemented []string
	// Deferred lists the deferred rows that set expectations aside, with how many.
	Deferred []DeferredHit
	// Violations are the broken "any@high" negatives.
	Violations []string
}

// DeferredHit is a Deferred row with the number of expectations it set aside.
type DeferredHit struct {
	Deferred
	Count int
}

// Failures returns one line per gate miss.
func (tb *Table) Failures() []string {
	var out []string
	for i := range tb.Rows {
		r := &tb.Rows[i]
		if !r.Pass() {
			out = append(out, fmt.Sprintf("%s: P=%.2f R=%.2f %d/%d/%d mismatches=%v misses=%v extras=%v violations=%v",
				r.Rule, r.Precision, r.Recall, r.TP, r.FP, r.FN, r.Mismatches, r.Misses, r.Extras, r.Violations))
		}
	}
	return append(out, tb.Violations...)
}

// Score compares findings with the expectations (and negatives) of the rules in rules. Expectations and findings
// carry their repo, so one call can score several repositories of a profile.
func Score(exp *expect.Expectations, got []Finding, rules Rules, deferred ...Deferred) *Table {
	scored := map[string]bool{}
	rows := map[string]*RuleScore{}
	for _, id := range rules.IDs {
		scored[id] = true
		rows[id] = &RuleScore{Rule: id, Exact: rules.Exact[id]}
	}
	tb := &Table{}
	notImpl := map[string]bool{}
	hits := make([]int, len(deferred))
	used := make([]bool, len(got))
	setAside := func(rule, repo, path string) bool {
		i := slices.IndexFunc(deferred, func(d Deferred) bool { return d.matches(rule, repo, path) })
		if i >= 0 {
			hits[i]++
		}
		return i >= 0
	}
	planted := map[string]bool{}
	for i := range exp.ExpectedFindings {
		planted[exp.ExpectedFindings[i].Rule] = true
	}
	for i := range exp.ExpectedFindings {
		e := &exp.ExpectedFindings[i]
		if !scored[e.Rule] {
			notImpl[e.Rule] = true
			continue
		}
		if setAside(e.Rule, e.Repo, e.Path) {
			continue
		}
		row := rows[e.Rule]
		idx := -1
		for j := range got {
			if !used[j] && matches(row.Exact, e, &got[j]) {
				idx = j
				break
			}
		}
		if idx < 0 {
			row.FN++
			row.Misses = append(row.Misses, where(e.Repo, e.Path, e.Line))
			continue
		}
		used[idx] = true
		g := &got[idx]
		if bad := attrDiff(e, g); bad != "" {
			row.Mismatches = append(row.Mismatches, where(e.Repo, e.Path, e.Line)+" "+bad)
			if row.Exact {
				row.FN++
				row.FP++
				continue
			}
		}
		row.TP++
		if !row.Exact && e.Line != g.Line {
			row.Lines = append(row.Lines, fmt.Sprintf("%s got line %d", where(e.Repo, e.Path, e.Line), g.Line))
		}
	}
	for j := range got {
		g := &got[j]
		if used[j] || !scored[g.Rule] || slices.ContainsFunc(deferred, func(d Deferred) bool { return d.matches(g.Rule, g.Repo, g.Path) }) {
			continue
		}
		if !planted[g.Rule] && rules.AllowUnplanted[g.Rule] {
			rows[g.Rule].Unplanted = append(rows[g.Rule].Unplanted, where(g.Repo, g.Path, g.Line))
			continue
		}
		rows[g.Rule].FP++
		rows[g.Rule].Extras = append(rows[g.Rule].Extras, where(g.Repo, g.Path, g.Line))
	}
	negatives(exp, got, used, scored, rows, tb)
	for _, id := range slices.Sorted(maps.Keys(rows)) {
		r := rows[id]
		r.Precision, r.Recall = ratio(r.TP, r.TP+r.FP), ratio(r.TP, r.TP+r.FN)
		if r.TP+r.FP+r.FN > 0 || len(r.Violations) > 0 || len(r.Unplanted) > 0 {
			tb.Rows = append(tb.Rows, *r)
		}
	}
	tb.NotImplemented = slices.Sorted(maps.Keys(notImpl))
	for i, d := range deferred {
		if hits[i] > 0 {
			tb.Deferred = append(tb.Deferred, DeferredHit{d, hits[i]})
		}
	}
	return tb
}

func negatives(exp *expect.Expectations, got []Finding, used []bool, scored map[string]bool, rows map[string]*RuleScore, tb *Table) {
	for _, n := range exp.Negative {
		switch {
		case n.Rule == "any@high":
			for i := range got {
				if g := &got[i]; g.Repo == n.Repo && (g.Severity == "high" || g.Severity == "critical") {
					tb.Violations = append(tb.Violations, fmt.Sprintf("any@high %s: %s %s", g.Severity, g.Rule, where(g.Repo, g.Path, g.Line)))
				}
			}
		case scored[n.Rule]:
			for i := range got {
				g := &got[i]
				// A finding matched to a planted expectation never breaks a path-level negative.
				if !used[i] && g.Rule == n.Rule && g.Repo == n.Repo && (n.Path == "" || g.Path == n.Path) {
					rows[n.Rule].Violations = append(rows[n.Rule].Violations, where(g.Repo, g.Path, g.Line)+" ("+n.Note+")")
				}
			}
		}
	}
}

func matches(exact bool, e *expect.Finding, g *Finding) bool {
	return e.Rule == g.Rule && e.Repo == g.Repo && e.Path == g.Path && (!exact || e.Line == g.Line)
}

func attrDiff(e *expect.Finding, g *Finding) string {
	var bad []string
	for _, c := range []struct{ name, want, got string }{
		{"severity", e.Severity, g.Severity}, {"basis", e.Basis, g.Basis}, {"default_state", e.DefaultState, g.DefaultState},
	} {
		if c.want != "" && c.want != c.got {
			bad = append(bad, fmt.Sprintf("%s want %s got %s", c.name, c.want, c.got))
		}
	}
	return strings.Join(bad, ", ")
}

func where(repo, path string, line int) string {
	return fmt.Sprintf("%s:%s:%d", repo, path, line)
}

func ratio(num, den int) float64 {
	if den == 0 {
		return 1
	}
	return float64(num) / float64(den)
}

// Report logs the table: one line per rule (`rule P=.. R=.. tp/fp/fn`), then what is mismatched, missed, extra,
// violated, not implemented or deferred.
func Report(t testing.TB, tb *Table) {
	t.Helper()
	for i := range tb.Rows {
		r := &tb.Rows[i]
		mode := "path"
		if r.Exact {
			mode = "exact"
		}
		t.Logf("%s P=%.2f R=%.2f %d/%d/%d (%s)", r.Rule, r.Precision, r.Recall, r.TP, r.FP, r.FN, mode)
		if r.RecallWarning() {
			t.Logf("  WARN recall %.2f is below %.2f and at or above %.2f", r.Recall, MinRecall, WarnRecall)
		}
		for _, group := range []struct {
			name  string
			lines []string
		}{{"mismatch", r.Mismatches}, {"missed", r.Misses}, {"extra", r.Extras}, {"line", r.Lines}, {"unplanted (not counted)", r.Unplanted}, {"negative broken", r.Violations}} {
			for _, l := range group.lines {
				t.Logf("  %s %s", group.name, l)
			}
		}
	}
	for _, v := range tb.Violations {
		t.Logf("negative broken %s", v)
	}
	for _, r := range tb.NotImplemented {
		t.Logf("%s not implemented yet", r)
	}
	for _, d := range tb.Deferred {
		t.Logf("deferred %s %s %s x%d: %s (re-enabled by %s)", d.Scenario, d.Rule, d.Path, d.Count, d.Reason, d.Reenable)
	}
}
