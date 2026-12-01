package codecomments_test

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/adapters/codecomments"
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	srccontract "plumb.app/backend/internal/source/contract"
)

func path(t *testing.T) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath("Sources/Trim.swift")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func comment(text string, line int) srccontract.Comment {
	n := 1
	for _, c := range text {
		if c == '\n' {
			n++
		}
	}
	return srccontract.Comment{
		Kind: srccontract.CommentLine, Text: text,
		Range: doc.SourceRange{StartLine: line, EndLine: line + n - 1},
	}
}

func TestDecisionMarkers(t *testing.T) {
	t.Parallel()
	r := codecomments.Extract(path(t), []srccontract.Comment{
		comment("DECISION: poll the sensor at 50 Hz because the bus saturates above that\nand a second line", 10),
		comment("ADR: use the bus lock", 20),
		comment("WHY: the filter must run before the limiter", 30),
		comment("see DECISION: not at the start", 40),
	})
	if len(r.Decisions) != 3 {
		t.Fatalf("decisions = %d, want 3: %+v", len(r.Decisions), r.Decisions)
	}
	d := r.Decisions[0]
	if d.SourceKind != contract.DecisionFromCodeComment || d.Basis != doc.BasisObserved || d.Status != contract.DecisionAccepted ||
		d.Extractor != codecomments.RuleDecision || d.Key != "comment:Sources/Trim.swift#poll-the-sensor-at-50-hz-because-the-bus-saturates-above-tha" {
		t.Errorf("decision %+v", d)
	}
	if d.RationaleQuote != "because the bus saturates above that and a second line" ||
		d.DecisionText != "poll the sensor at 50 Hz because the bus saturates above that and a second line" ||
		d.SourceRange.StartLine != 10 || d.SourceRange.EndLine != 11 {
		t.Errorf("decision text %q quote %q range %+v", d.DecisionText, d.RationaleQuote, d.SourceRange)
	}
	w := r.Decisions[2]
	if w.Basis != doc.BasisInferred || w.Status != contract.DecisionUnknown || w.Extractor != codecomments.RuleWhy ||
		w.RationaleQuote != "the filter must run before the limiter" {
		t.Errorf("why decision %+v", w)
	}
	if got := r.Rules(); !slices.Equal(got, []string{codecomments.RuleDecision, codecomments.RuleWhy}) {
		t.Errorf("rules %v", got)
	}
}

func TestIdeaMarkers(t *testing.T) {
	t.Parallel()
	r := codecomments.Extract(path(t), []srccontract.Comment{
		comment("TODO: support two sensors\nuntil the bus v2 lands\n\nunrelated paragraph", 5),
		comment("FIXME(theo): clamp negative angles", 9),
		comment("HACK sleep to dodge the race, revisit when the driver supports interrupts", 12),
		comment("TODO should this be async?", 14),
		comment("- TODO: a bullet\n- FIXME: another", 20),
		comment("TODO:", 30),
		comment("TODOS are fine", 31),
	})
	want := []struct {
		title  string
		status contract.IdeaStatus
		revis  string
		line   int
	}{
		{"support two sensors", contract.IdeaDeferred, "until the bus v2 lands", 5},
		{"clamp negative angles", contract.IdeaOpenQuestion, "", 9},
		{"sleep to dodge the race, revisit when the driver supports interrupts", contract.IdeaDeferred, "revisit when the driver supports interrupts", 12},
		{"should this be async?", contract.IdeaOpenQuestion, "", 14},
		{"a bullet", contract.IdeaDeferred, "", 20},
		{"another", contract.IdeaOpenQuestion, "", 21},
	}
	if len(r.Ideas) != len(want) {
		t.Fatalf("ideas = %d, want %d: %+v", len(r.Ideas), len(want), r.Ideas)
	}
	for i, w := range want {
		g := r.Ideas[i]
		if g.Title != w.title || g.Status != w.status || g.RevisitCondition != w.revis || g.SourceRange.StartLine != w.line ||
			g.Extractor != codecomments.RuleTodo || g.Basis != doc.BasisObserved {
			t.Errorf("idea %d = %+v, want %+v", i, g, w)
		}
	}
	if r.Ideas[0].Key != "todo:Sources/Trim.swift#support-two-sensors" {
		t.Errorf("key %q", r.Ideas[0].Key)
	}
}

func TestDuplicateKeysAndDocs(t *testing.T) {
	t.Parallel()
	doc1 := comment("Drives the motor.", 3)
	doc1.Kind, doc1.Documents = srccontract.CommentDoc, "TrimActuator"
	r := codecomments.Extract(path(t), []srccontract.Comment{
		comment("TODO: tune", 1), comment("TODO: tune", 2), doc1,
	})
	if len(r.Ideas) != 2 || r.Ideas[0].Key == r.Ideas[1].Key {
		t.Errorf("duplicate keys: %+v", r.Ideas)
	}
	if len(r.Docs) != 1 || r.Docs[0].Symbol != "TrimActuator" || r.Docs[0].Text != "Drives the motor." {
		t.Errorf("docs %+v", r.Docs)
	}
	if r2 := codecomments.Extract(path(t), nil); len(r2.Decisions)+len(r2.Ideas)+len(r2.Docs) != 0 {
		t.Errorf("no comments gave %+v", r2)
	}
}
