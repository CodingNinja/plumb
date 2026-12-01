package harness

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/testsupport/expect"
)

func finding(rule, path string, line int, sev string) expect.Finding {
	return expect.Finding{Repo: "r", Rule: rule, Path: path, Line: line, Severity: sev, Basis: "observed", DefaultState: "confirmed"}
}

func got(rule, path string, line int, sev string) Finding {
	return Finding{Repo: "r", Rule: rule, Path: path, Line: line, Severity: sev, Basis: "observed", DefaultState: "confirmed"}
}

const (
	exactRule = "integrity.broken_link@1"
	softRule  = "orphan.no_inbound@1"
)

func rules() Rules {
	return Rules{IDs: []string{exactRule, softRule}, Exact: map[string]bool{exactRule: true}}
}

func row(t *testing.T, tb *Table, rule string) RuleScore {
	t.Helper()
	for i := range tb.Rows {
		r := tb.Rows[i]
		if r.Rule == rule {
			return r
		}
	}
	t.Fatalf("no row for %s in %+v", rule, tb.Rows)
	return RuleScore{}
}

func TestExactRulesMatchOnLineAndAttributes(t *testing.T) {
	exp := &expect.Expectations{ExpectedFindings: []expect.Finding{
		finding(exactRule, "a.md", 3, "medium"), finding(exactRule, "b.md", 4, "medium"), finding(exactRule, "c.md", 5, "medium"),
	}}
	tb := Score(exp, []Finding{
		got(exactRule, "a.md", 3, "medium"), // exact hit
		got(exactRule, "b.md", 9, "medium"), // wrong line: FN and FP
		got(exactRule, "c.md", 5, "high"),   // wrong severity: FN, FP and a mismatch
	}, rules())
	r := row(t, tb, exactRule)
	if r.TP != 1 || r.FP != 2 || r.FN != 2 || len(r.Mismatches) != 1 || r.Pass() {
		t.Fatalf("got tp/fp/fn %d/%d/%d mismatches %v pass %v", r.TP, r.FP, r.FN, r.Mismatches, r.Pass())
	}
	if !strings.Contains(r.Mismatches[0], "severity want medium got high") {
		t.Fatalf("mismatch text: %v", r.Mismatches)
	}
}

func TestSoftRulesMatchOnPathAndReportTheLine(t *testing.T) {
	var exp expect.Expectations
	var found []Finding
	for _, p := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		exp.ExpectedFindings = append(exp.ExpectedFindings, finding(softRule, p+".md", 0, "info"))
		found = append(found, got(softRule, p+".md", 7, "low")) // line and severity differ: still a hit
	}
	tb := Score(&exp, found, rules())
	r := row(t, tb, softRule)
	if r.TP != 10 || r.FP != 0 || r.FN != 0 || !r.Pass() || len(r.Lines) != 10 || len(r.Mismatches) != 10 {
		t.Fatalf("got %+v", r)
	}
	// One miss in ten is recall 0.90: passes; two misses are the warning band (0.833, still a pass); three fail
	// (0.769); one extra in ten fails precision 0.909.
	exp.ExpectedFindings = append(exp.ExpectedFindings, finding(softRule, "k.md", 0, "info"))
	if r := row(t, Score(&exp, found, rules()), softRule); r.Recall < MinRecall || !r.Pass() {
		t.Fatalf("recall %.3f should pass", r.Recall)
	}
	exp.ExpectedFindings = append(exp.ExpectedFindings, finding(softRule, "l.md", 0, "info"))
	if r := row(t, Score(&exp, found, rules()), softRule); !r.Pass() || !r.RecallWarning() {
		t.Fatalf("recall %.3f should be a warning, not a failure", r.Recall)
	}
	exp.ExpectedFindings = append(exp.ExpectedFindings, finding(softRule, "m.md", 0, "info"))
	if r := row(t, Score(&exp, found, rules()), softRule); r.Pass() {
		t.Fatalf("recall %.3f should fail", r.Recall)
	}
	extra := append(slices.Clone(found), got(softRule, "z.md", 0, "info"))
	if r := row(t, Score(&expect.Expectations{ExpectedFindings: exp.ExpectedFindings[:10]}, extra, rules()), softRule); r.Pass() || len(r.Extras) != 1 {
		t.Fatalf("precision %.3f should fail with extras %v", r.Precision, r.Extras)
	}
}

func TestNegatives(t *testing.T) {
	exp := &expect.Expectations{Negative: []expect.Negative{
		{Repo: "r", Rule: "any@high"},
		{Repo: "r", Rule: softRule, Path: "keep.md", Note: "not an orphan"},
		{Repo: "r", Rule: "instructions.conflict@1", Path: "AGENTS.md"}, // unregistered: not scored
	}}
	tb := Score(exp, []Finding{
		got(softRule, "keep.md", 0, "info"), got(softRule, "other.md", 0, "info"),
		got(exactRule, "x.md", 1, "high"),
		{Repo: "elsewhere", Rule: exactRule, Path: "y.md", Severity: "critical"},
	}, rules())
	if len(tb.Violations) != 1 || !strings.Contains(tb.Violations[0], "any@high high: integrity.broken_link@1") {
		t.Fatalf("any@high violations: %v", tb.Violations)
	}
	if r := row(t, tb, softRule); len(r.Violations) != 1 || r.Pass() {
		t.Fatalf("named negative: %+v", r)
	}
	if len(tb.Failures()) < 2 {
		t.Fatalf("failures: %v", tb.Failures())
	}
}

func TestNotImplementedAndDeferred(t *testing.T) {
	exp := &expect.Expectations{ExpectedFindings: []expect.Finding{
		finding("instructions.conflict@1", "AGENTS.md", 9, "high"),
		finding(softRule, "m5.md", 0, "info"),
		finding(softRule, "a.md", 0, "info"),
	}}
	d := Deferred{Rule: softRule, Path: "m5.md", Reason: "needs subsystems", Reenable: "M5 m5-12"}
	tb := Score(exp, []Finding{got(softRule, "a.md", 0, "info"), got(softRule, "m5.md", 0, "info")}, rules(), d)
	if len(tb.NotImplemented) != 1 || tb.NotImplemented[0] != "instructions.conflict@1" {
		t.Fatalf("not implemented: %v", tb.NotImplemented)
	}
	if len(tb.Deferred) != 1 || tb.Deferred[0].Count != 1 {
		t.Fatalf("deferred: %+v", tb.Deferred)
	}
	if r := row(t, tb, softRule); r.TP != 1 || r.FP != 0 || r.FN != 0 {
		t.Fatalf("deferred findings must not count as extras: %+v", r)
	}
}

func TestPromptStart(t *testing.T) {
	if n, ok := PromptStart("In a.md:5 (bytes 184-210), the link"); !ok || n != 184 {
		t.Fatalf("got %d %v", n, ok)
	}
	if _, ok := PromptStart("no offsets"); ok {
		t.Fatal("found offsets in a prompt without any")
	}
}

func TestUnplantedRuleIsNotAFalsePositive(t *testing.T) {
	exp := &expect.Expectations{ExpectedFindings: []expect.Finding{finding(exactRule, "a.md", 3, "medium")}}
	in := []Finding{got(exactRule, "a.md", 3, "medium"), got(softRule, "z.md", 0, "info")}
	rs := rules()
	if r := row(t, Score(exp, in, rs), softRule); r.FP != 1 || len(r.Unplanted) != 0 {
		t.Fatalf("an unplanted rule not on the allow list must be a false positive: %+v", r)
	}
	rs.AllowUnplanted = map[string]bool{softRule: true}
	r := row(t, Score(exp, in, rs), softRule)
	if r.FP != 0 || len(r.Unplanted) != 1 || !r.Pass() {
		t.Fatalf("unplanted: %+v", r)
	}
}

func TestMatchedFindingDoesNotBreakItsPathNegative(t *testing.T) {
	exp := &expect.Expectations{
		ExpectedFindings: []expect.Finding{finding(softRule, "a.md", 0, "info")},
		Negative:         []expect.Negative{{Repo: "r", Rule: softRule, Path: "a.md", Note: "other line"}},
	}
	tb := Score(exp, []Finding{got(softRule, "a.md", 0, "info")}, rules())
	if r := row(t, tb, softRule); len(r.Violations) != 0 {
		t.Fatalf("violations: %v", r.Violations)
	}
	tb = Score(exp, []Finding{got(softRule, "a.md", 0, "info"), got(softRule, "a.md", 0, "info")}, rules())
	if r := row(t, tb, softRule); len(r.Violations) != 1 {
		t.Fatalf("a second finding on the negative path must break it: %v", r.Violations)
	}
}

func TestPromptRange(t *testing.T) {
	if a, b, ok := PromptRange("In a.md:5 (bytes 184-210), the link"); !ok || a != 184 || b != 210 {
		t.Fatalf("got %d %d %v", a, b, ok)
	}
}
