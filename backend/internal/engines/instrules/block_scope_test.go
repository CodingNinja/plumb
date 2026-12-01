package instrules_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/instrules"
	"plumb.app/backend/internal/markdown/directives"
	"plumb.app/backend/internal/markdown/parse"
)

// unscopedLines parses src as an instruction file with no folder scope of its own (the whole repository), runs the
// rules and returns the lines the "always or never rule with no limits" rule flags.
func unscopedLines(t *testing.T, src string) []int {
	t.Helper()
	res, err := parse.Parse(context.Background(), []byte(src), parse.Options{Path: "CLAUDE.md"})
	if err != nil {
		t.Fatal(err)
	}
	in := instrules.Input{Files: []instrules.File{{Doc: "d", Path: "CLAUDE.md", Lines: strings.Split(src, "\n")}}}
	for _, d := range directives.Extract(res.Doc.TextBlocks) {
		in.Directives = append(in.Directives, instrules.Directive{Doc: "d", Path: "CLAUDE.md", Line: d.Range.StartLine,
			Key: d.NormalisedText, Text: d.Text, Modality: string(d.Modality), Subject: d.Subject,
			IsAbsolute: d.IsAbsolute, Origin: instrules.OriginHuman})
	}
	cands, _, err := instrules.Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for _, c := range cands {
		if c.Rule == instrules.RuleAbsoluteUnscoped {
			lines = append(lines, c.Subject.Line)
		}
	}
	return lines
}

// An always/never sentence is scoped by the block it is written in: the condition the bullet opens with covers its
// later sentences too, however the extractor split them.
func TestLaterSentenceInheritsBulletOpening(t *testing.T) {
	for name, src := range map[string]string{
		"bold when clause":    "- **When exporting reports:** use the shared exporter and a cutoff. Never email the raw file.\n",
		"plain if clause":     "- If a job is stuck: read the queue first. Never restart the worker by hand.\n",
		"before clause comma": "- Before you merge, run the linter and the unit tests. Never skip the unit tests.\n",
		"after clause":        "- After the nightly build finishes: read the summary. Never ignore a red step.\n",
		"during clause":       "- **During a release:** freeze the branch. Always tag the commit.\n",
		"unless clause":       "- Unless the owner says otherwise, keep output short. Never print the whole log.\n",
		"numbered item":       "1. When a test fails: read the output. Never delete the test.\n",
		"wrapped bullet":      "- **When exporting reports:** use the shared exporter\n  and a cutoff. Never email the raw file.\n",
		"label then clause":   "- **Reports too.** For any change to a report, run the preview. Never ship without it.\n",
	} {
		if got := unscopedLines(t, src); len(got) != 0 {
			t.Errorf("%s: flagged lines %v, want none\n%s", name, got, src)
		}
	}
}

func TestPlaceNamedInBulletScopesIt(t *testing.T) {
	for name, src := range map[string]string{
		"folder in backticks":    "- Cached copies live in `var/cache/`. Never edit them by hand.\n",
		"file in backticks":      "- Limits are set once in `config/limits.yaml`. Never hard-code them.\n",
		"place in same sentence": "- Never touch `vendor/` yourself.\n",
		"under a folder":         "- Everything under build/ is generated. Never commit it.\n",
	} {
		if got := unscopedLines(t, src); len(got) != 0 {
			t.Errorf("%s: flagged lines %v, want none\n%s", name, got, src)
		}
	}
}

func TestNestedBulletInheritsParentCondition(t *testing.T) {
	for name, src := range map[string]string{
		"under a lead-in paragraph": "**Charts too.** For any change to a chart, check the legend:\n\n" +
			"- Colours come from the palette module. Never invent a hex value.\n",
		"paragraph directly above":         "While you edit the exporter:\n- Keep the fields in order. Never rename a field.\n",
		"nested under a bullet":            "- When you change a schema:\n  - Add a migration. Never edit an old one.\n",
		"parent sentence with a full stop": "- When you change a schema, follow these steps.\n  - Add a migration. Never edit an old one.\n",
		"two levels down":                  "- If the build breaks:\n  - Read the log:\n    - Never retry blindly.\n",
	} {
		if got := unscopedLines(t, src); len(got) != 0 {
			t.Errorf("%s: flagged lines %v, want none\n%s", name, got, src)
		}
	}
}

// A bare rule has no condition, no place and no scoping parent, so it still has no limits, even under a section
// heading (a heading names a topic, not a place or a condition) or beside a bullet that is scoped.
func TestBareAbsoluteRuleStillFires(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []int
	}{
		"bare paragraph":                  {"Never claim a test passed without running it.\n", []int{1}},
		"bare bullet":                     {"- Always sign off with the ticket number.\n", []int{1}},
		"under a heading":                 {"## Your report says\n\nNever claim a test passed without running it.\n", []int{3}},
		"later sentence of a bare bullet": {"- Keep replies short. Never apologise twice.\n", []int{1}},
		"scoped sibling does not scope the next bullet": {
			"- **When exporting reports:** use the shared exporter.\n- Never email the raw file.\n", []int{2}},
		"plain lead-in paragraph without a condition": {
			"Some house rules:\n\n- Never email the raw file.\n", []int{3}},
		"backticked word is not a place":      {"- The key is `as_of`. Never leave it empty.\n", []int{1}},
		"command in backticks is not a place": {"- Run `make check` often. Never skip it.\n", []int{1}},
	}
	for name, c := range cases {
		got := unscopedLines(t, c.src)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: flagged lines %v, want %v\n%s", name, got, c.want, c.src)
		}
	}
}

// The card of agent-written lines lists each line number once, and says when the list is cut.
func TestAgentWrittenCardListsLinesOnceAndSaysWhenCut(t *testing.T) {
	var ds []instrules.Directive
	// Fourteen lines; every third line holds two rules (two sentences).
	for line := 1; line <= 14; line++ {
		n := 1
		if line%3 == 0 {
			n = 2
		}
		for k := 0; k < n; k++ {
			ds = append(ds, instrules.Directive{Doc: "d", Path: "CLAUDE.md", Line: line, ContentOID: "c",
				Key: fmt.Sprintf("k%d-%d", line, k), Text: "Use the tool.", Modality: instrules.ModalityMust,
				Origin: instrules.OriginAgent, OriginCommit: "abc"})
		}
	}
	cands, _, err := instrules.Evaluate(instrules.Input{Directives: ds})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, c := range cands {
		if c.Rule != instrules.RuleAgentWrittenUnreviewed {
			continue
		}
		found = true
		text := c.Explanation.Summary
		if !strings.Contains(text, "14 lines") {
			t.Errorf("summary should count the 14 distinct lines: %q", text)
		}
		if !strings.Contains(text, "(lines 1, 2, 3, 4, 5, 6, 7, 8, 9, 10 and 4 more)") {
			t.Errorf("summary should list each line once and say 4 more: %q", text)
		}
		if !strings.Contains(c.FixPrompt, "lines 1, 2, 3, 4, 5, 6, 7, 8, 9, 10 and 4 more") {
			t.Errorf("fix prompt should say the list is cut: %q", c.FixPrompt)
		}
	}
	if !found {
		t.Fatal("no agent-written card")
	}
}

// A short list is not cut: no "and N more", no repeated numbers.
func TestAgentWrittenCardShortListIsNotCut(t *testing.T) {
	var ds []instrules.Directive
	for _, line := range []int{4, 4, 9} {
		ds = append(ds, instrules.Directive{Doc: "d", Path: "CLAUDE.md", Line: line, ContentOID: "c",
			Key: fmt.Sprintf("k%d-%d", line, len(ds)), Text: "Use the tool.", Modality: instrules.ModalityMust,
			Origin: instrules.OriginAgent})
	}
	cands, _, err := instrules.Evaluate(instrules.Input{Directives: ds})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cands {
		if c.Rule == instrules.RuleAgentWrittenUnreviewed {
			if !strings.Contains(c.Explanation.Summary, "(lines 4, 9)") || strings.Contains(c.Explanation.Summary, "more") {
				t.Errorf("summary: %q", c.Explanation.Summary)
			}
		}
	}
}
