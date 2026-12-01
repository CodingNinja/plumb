package briefing

import (
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/judged"
	"plumb.app/backend/internal/intelligence/judge"
)

func item(rule, title, path string, line int, sev engine.Severity, st judged.State) judge.Item {
	return judge.Item{Candidate: judge.Candidate{Rule: rule + "@1", Title: title, SubjectPath: path, SubjectLine: line, Severity: sev}, State: st}
}

func TestRollupOneCardPerCauseRankedBySeverity(t *testing.T) {
	var items []judge.Item
	for i := 1; i <= 9; i++ {
		items = append(items, item("integrity.missing_reference", "a mentions a file that was deleted: docs/plans/marathon-log.md",
			"docs/a"+string(rune('0'+i))+".md", i, engine.Low, judged.Confirmed))
	}
	items = append(items, item("staleness.freshness", "arch.md is out of date: line 4", "arch.md", 4, engine.High, judged.Confirmed))
	items = append(items, item("orphan.no_inbound", "x isn't linked: x.md", "x.md", 1, engine.Critical, judged.Rejected))
	cards := Rollup(items)
	if len(cards) != 2 {
		t.Fatalf("want 2 cards (rejected hidden, 9 mentions rolled up), got %d", len(cards))
	}
	if cards[0].Severity != engine.High || len(cards[1].Places) != 9 ||
		cards[1].Title != "docs/plans/marathon-log.md is mentioned in 9 places" {
		t.Fatalf("unexpected cards: %+v", cards)
	}
}

func TestAnswerKeyRun(t *testing.T) {
	root := "../../../../Evals/finding-key/"
	base := map[string]judged.Precision{"instructions.agent_written_unreviewed": {1, 1}, "integrity.missing_reference": {5, 10}}
	r, err := RunKey(root+"fish-mfd.findings.json", root+"fish-mfd.labels.json", root+"fish-mfd.review.json", base)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + r.Text()) // drops warn here; they never fail the run
	if p := r.Precision["integrity.missing_reference"]; p != (judged.Precision{Real: 1, Total: 10}) {
		t.Fatalf("precision %+v", p)
	}
	if len(r.Warnings) != 1 || len(r.JudgeOnly) != len(r.Precision) {
		t.Fatalf("warnings %v judge-only %v", r.Warnings, r.JudgeOnly)
	}
	for name, p := range r.Precision {
		if want, ok := judged.AnswerKey[name]; ok && want != p {
			t.Errorf("judged.AnswerKey[%s] = %+v, the run measured %+v", name, want, p)
		}
	}
}

func TestMissedProblemBecomesCandidateRule(t *testing.T) {
	dir := t.TempDir()
	w := func(n, s string) string { p := filepath.Join(dir, n); _ = os.WriteFile(p, []byte(s), 0o644); return p }
	f := w("f.json", `{"findings":[{"key":"k","rule_id":"r@1","path":"a.md"}]}`)
	l := w("l.json", `{"labels":{"k":{"label":"real"}}}`)
	v := w("v.json", `{"found":[{"path":"a.md","kind":"x"},{"path":"b.md","kind":"two docs disagree on a date"}]}`)
	r, err := RunKey(f, l, v, nil)
	if err != nil || r.Matched != 1 || len(r.CandidateRules) != 1 {
		t.Fatalf("%v %+v", err, r)
	}
}

func TestBriefRollsUpFindings(t *testing.T) {
	mk := func(line int) judge.Item {
		return judge.Item{State: judged.Unchecked, Candidate: judge.Candidate{Rule: "integrity.missing_reference@1",
			Title: "mentions a file that doesn't exist: docs/x.md", Severity: engine.Critical, SubjectPath: "a.md", SubjectLine: line}}
	}
	b := Brief(&Input{Findings: []judge.Item{mk(1), mk(2), mk(3)}})
	if len(b.Findings) != 1 || len(b.Findings[0].Places) != 3 {
		t.Fatalf("want one card with 3 places, got %+v", b.Findings)
	}
}

func TestApplyMakesRulesJudgeOnly(t *testing.T) {
	old := judged.AnswerKey
	defer judged.UseAnswerKey(old)
	r := &KeyReport{Precision: map[string]judged.Precision{"x.y": {Real: 3, Total: 40}}}
	r.Apply()
	if judged.TrustedRule(judged.AnswerKey, "x.y@1") {
		t.Fatal("rule under 90% must be judge-only after Apply")
	}
}

func TestSavedKeyIsNextBaselineAndPlumbdTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key.json")
	if err := SaveKey(path, "r", map[string]judged.Precision{"integrity.missing_reference": {Real: 9, Total: 10}}); err != nil {
		t.Fatal(err)
	}
	base, err := LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	root := "../../../../Evals/finding-key/"
	r, err := RunKey(root+"fish-mfd.findings.json", root+"fish-mfd.labels.json", "", base)
	if err != nil || len(r.Warnings) != 1 {
		t.Fatalf("a drop from the saved key must warn: %v %v", err, r.Warnings)
	}
	if !SameKey(MeasuredKey(), r.Precision) {
		t.Fatalf("answerkey.json is out of date: run plumb finding-key\nbuilt in %v\nmeasured %v", MeasuredKey(), r.Precision)
	}
}
