package factcheck

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/engine"
)

func toolchainOf(t *testing.T, intent, body string, facts ...Fact) []engine.Candidate {
	t.Helper()
	got, err := Findings(&Input{Facts: facts, Docs: []Doc{{UID: "d", Path: "G.md", Intent: intent, Bytes: []byte(body)}}})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

var nvm = Fact{Key: "node.version", Value: "22", SourcePath: ".nvmrc", SourceLine: 1}

func TestRulesCatalogue(t *testing.T) {
	rs := Rules()
	if len(rs) != 2 || rs[0].ID != RuleCommandMismatch || rs[1].ID != RuleToolchainMismatch {
		t.Fatalf("rules: %+v", rs)
	}
}

func TestToolchainSpecExample(t *testing.T) {
	// .nvmrc 22: SETUP.md:3 says 18, README.md:17 says 20
	setup := "# Setup\n\nInstall Node 18.\n"
	readme := strings.Repeat("x\n", 16) + "Requires Node.js v20 or later\n"
	got, err := Findings(&Input{Facts: []Fact{nvm}, Docs: []Doc{
		{UID: "r", Path: "README.md", Intent: IntentReadme, Bytes: []byte(readme)},
		{UID: "s", Path: "SETUP.md", Intent: IntentGuideSetup, Bytes: []byte(setup)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d", len(got))
	}
	if got[0].Subject.Path != "README.md" || got[0].Evidence[0].StartLine != 17 || got[0].EvidenceKey != "Node:20" {
		t.Errorf("readme: %+v", got[0])
	}
	if got[1].Subject.Path != "SETUP.md" || got[1].Evidence[0].StartLine != 3 || got[1].Severity != engine.Medium {
		t.Errorf("setup: %+v", got[1])
	}
	for _, c := range got {
		if len(c.Evidence) != 2 || c.Evidence[1].Kind != engine.EvidenceFact || c.Evidence[1].Path != ".nvmrc" || c.Basis != engine.Observed {
			t.Errorf("evidence: %+v", c.Evidence)
		}
		if c.Title == "" || c.FixPrompt == "" {
			t.Errorf("no title or fix prompt")
		}
	}
}

func TestToolchainSeverityByIntent(t *testing.T) {
	c := toolchainOf(t, IntentAgentInstructions, "Use Node 18\n", nvm)
	if len(c) != 1 || c[0].Severity != engine.High {
		t.Errorf("agent file: %+v", c)
	}
}

func TestToolchainNoFinding(t *testing.T) {
	cases := map[string]struct {
		intent, body string
		facts        []Fact
	}{
		"matching":        {IntentReadme, "Node 22\n", []Fact{nvm}},
		"minor matches":   {IntentReadme, "Node 22.3.1\n", []Fact{nvm}},
		"no facts":        {IntentReadme, "Node 18\n", nil},
		"other tool fact": {IntentReadme, "Node 18\n", []Fact{{Key: "go.version", Value: "1.22", SourcePath: "go.mod"}}},
		"wrong intent":    {"architecture", "Node 18\n", []Fact{nvm}},
		"historical":      {IntentReadme, "Node 18 was previously required\nDeprecated: Node 16\n", []Fact{nvm}},
		"empty bytes":     {IntentReadme, "", []Fact{nvm}},
		"not comparable":  {IntentReadme, "Node 18\n", []Fact{{Key: "node.version", Value: "lts/*", SourcePath: ".nvmrc"}}},
		"range":           {IntentReadme, "Node 18\n", []Fact{{Key: "engines.node", Value: ">=16 <21", SourcePath: "package.json"}}},
		"bound ok":        {IntentReadme, "Node 20\n", []Fact{{Key: "engines.node", Value: ">=18", SourcePath: "package.json"}}},
		"no number":       {IntentReadme, "Node is great\n", []Fact{nvm}},
	}
	for name, c := range cases {
		if got := toolchainOf(t, c.intent, c.body, c.facts...); len(got) != 0 {
			t.Errorf("%s: unexpected %+v", name, got)
		}
	}
}

func TestToolchainOtherTools(t *testing.T) {
	facts := []Fact{
		{Key: "go.version", Value: "1.24", SourcePath: "go.mod", SourceLine: 3},
		{Key: "swift.tools", Value: "6.0", SourcePath: "Package.swift", SourceLine: 1},
		{Key: "python.requires", Value: ">=3.10", SourcePath: "pyproject.toml", SourceLine: 5},
	}
	body := "Go 1.21\nSwift 5.9\nPython 3.8\n"
	got := toolchainOf(t, IntentGuideSetup, body, facts...)
	var keys []string
	for _, c := range got {
		keys = append(keys, c.EvidenceKey)
	}
	if want := []string{"Go:1.21", "Swift:5.9", "Python:3.8"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("keys %v want %v", keys, want)
	}
	if ok := toolchainOf(t, IntentGuideSetup, "Go 1.24\nSwift 6.0\nPython 3.12\n", facts...); len(ok) != 0 {
		t.Errorf("agreeing claims flagged: %+v", ok)
	}
}

func TestToolchainSeveralFactsAgreeWithOne(t *testing.T) {
	facts := []Fact{nvm, {Key: "engines.node", Value: ">=18", SourcePath: "package.json"}}
	if got := toolchainOf(t, IntentReadme, "Node 20\n", facts...); len(got) != 0 {
		t.Errorf("agrees with engines.node: %+v", got)
	}
	if got := toolchainOf(t, IntentReadme, "Node 16\n", facts...); len(got) != 1 {
		t.Errorf("agrees with none: %+v", got)
	}
}

func TestToolchainDedupAndLimits(t *testing.T) {
	// the same claim on many lines gives one finding, at its first line
	got := toolchainOf(t, IntentReadme, "a\nNode 18\nNode 18\n", nvm)
	if len(got) != 1 || got[0].Evidence[0].StartLine != 2 {
		t.Errorf("dedup: %+v", got)
	}
	// claims per document are bounded
	var b strings.Builder
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&b, "Node %d\n", i)
	}
	if n := len(toolchainOf(t, IntentReadme, b.String(), nvm)); n > MaxClaimsPerDoc+1 || n < MaxClaimsPerDoc {
		t.Errorf("claims not bounded: %d", n)
	}
	// a claim past the line limit is not seen
	long := strings.Repeat("x", MaxLineBytes) + " Node 18\n"
	if got := toolchainOf(t, IntentReadme, long, nvm); len(got) != 0 {
		t.Errorf("claim past MaxLineBytes: %+v", got)
	}
	// nor past the scan limit
	big := strings.Repeat("y\n", MaxScanBytes/2+10) + "Node 18\n"
	if got := toolchainOf(t, IntentReadme, big, nvm); len(got) != 0 {
		t.Errorf("claim past MaxScanBytes: %+v", got)
	}
}

func TestCommandWrongPackageManager(t *testing.T) {
	facts := []Fact{{Key: "package_manager", Value: "pnpm", SourcePath: "pnpm-lock.yaml", SourceLine: 1}}
	in := &Input{Facts: facts,
		Docs:     []Doc{{UID: "c", Path: "CLAUDE.md", Intent: IntentAgentInstructions}, {UID: "r", Path: "README.md", Intent: IntentReadme}},
		Mentions: []Mention{{DocUID: "c", Raw: "$ npm test", Line: 8}, {DocUID: "r", Raw: "yarn install", Line: 2}}}
	got, err := Findings(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d", len(got))
	}
	c := got[0]
	if c.Subject.Path != "CLAUDE.md" || c.Severity != engine.High || c.Rule != RuleCommandMismatch {
		t.Errorf("claude: %+v", c)
	}
	if c.Evidence[0].StartLine != 8 || c.Evidence[0].Excerpt != "npm test" || c.Evidence[1].Path != "pnpm-lock.yaml" || c.Evidence[1].Kind != engine.EvidenceFact {
		t.Errorf("evidence: %+v", c.Evidence)
	}
	if !strings.Contains(string(c.Evidence[0].Detail), ReasonWrongPackageManager) {
		t.Errorf("detail: %s", c.Evidence[0].Detail)
	}
	if got[1].Severity != engine.Medium {
		t.Errorf("readme severity %v", got[1].Severity)
	}
}

func TestCommandMissingTarget(t *testing.T) {
	in := &Input{
		Docs:     []Doc{{UID: "a", Path: "AGENTS.md", Intent: IntentAgentInstructions}},
		Mentions: []Mention{{DocUID: "a", Raw: "make lint", Line: 7}, {DocUID: "a", Raw: "cd x && FOO=1 make lint", Line: 9}},
		Facts:    []Fact{{Key: "make:build", Value: "swift build", SourcePath: "Makefile", SourceLine: 1}},
	}
	got, err := Findings(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d", len(got))
	}
	for _, c := range got {
		if len(c.Evidence) != 1 || !strings.Contains(string(c.Evidence[0].Detail), ReasonMissingTarget) || !strings.Contains(string(c.Evidence[0].Detail), `"tool":"make"`) {
			t.Errorf("evidence: %+v detail %s", c.Evidence, c.Evidence[0].Detail)
		}
	}
	if got[0].Evidence[0].StartLine != 7 || got[0].Severity != engine.High {
		t.Errorf("first: %+v", got[0])
	}
}

func TestCommandSamePackageManagerIsMissingTarget(t *testing.T) {
	facts := []Fact{{Key: "package_manager", Value: "pnpm", SourcePath: "pnpm-lock.yaml"}}
	in := &Input{Facts: facts, Docs: []Doc{{UID: "a", Path: "A.md", Intent: IntentReadme}},
		Mentions: []Mention{{DocUID: "a", Raw: "pnpm run nope", Line: 1}}}
	got, _ := Findings(in)
	if len(got) != 1 || !strings.Contains(string(got[0].Evidence[0].Detail), ReasonMissingTarget) {
		t.Fatalf("got %+v", got)
	}
}

func TestCommandIgnored(t *testing.T) {
	in := &Input{
		Docs: []Doc{{UID: "a", Path: "docs/a.md", Intent: "architecture"}, {UID: "b", Path: "B.md", Intent: IntentReadme}},
		Mentions: []Mention{
			{DocUID: "a", Raw: "npm test", Line: 1},   // intent not checked
			{DocUID: "b", Raw: "   ", Line: 2},        // empty
			{DocUID: "zzz", Raw: "npm test", Line: 3}, // unknown doc
		},
	}
	got, err := Findings(in)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestExcerptTruncatesOnRuneBoundary(t *testing.T) {
	s := strings.Repeat("é", 150)
	e := excerpt(s)
	if len(e) > 200 || !strings.HasPrefix(s, e) || !utf8.ValidString(e) {
		t.Errorf("excerpt len %d", len(e))
	}
}

func TestDeterminism(t *testing.T) {
	mk := func(rev bool) *Input {
		docs := []Doc{
			{UID: "a", Path: "A.md", Intent: IntentReadme, Bytes: []byte("Node 18\nGo 1.10\n")},
			{UID: "b", Path: "B.md", Intent: IntentAgentInstructions, Bytes: []byte("Node 16\n")},
			{UID: "c", Path: "C.md", Intent: IntentGuideSetup, Bytes: []byte("Python 3.1\n")},
		}
		ms := []Mention{{"b", "npm i", 3}, {"b", "make x", 1}, {"a", "yarn", 2}}
		facts := []Fact{nvm, {Key: "go.version", Value: "1.22", SourcePath: "go.mod"}, {Key: "python.version", Value: "3.12", SourcePath: ".python-version"}, {Key: "package_manager", Value: "pnpm", SourcePath: "pnpm-lock.yaml"}}
		if rev {
			for _, s := range []any{docs, ms, facts} {
				switch v := s.(type) {
				case []Doc:
					for i, j := 0, len(v)-1; i < j; i, j = i+1, j-1 {
						v[i], v[j] = v[j], v[i]
					}
				case []Mention:
					for i, j := 0, len(v)-1; i < j; i, j = i+1, j-1 {
						v[i], v[j] = v[j], v[i]
					}
				case []Fact:
					for i, j := 0, len(v)-1; i < j; i, j = i+1, j-1 {
						v[i], v[j] = v[j], v[i]
					}
				}
			}
		}
		return &Input{Docs: docs, Mentions: ms, Facts: facts}
	}
	a, err := Findings(mk(false))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Findings(mk(true))
	if len(a) < 6 || !reflect.DeepEqual(a, b) {
		t.Errorf("order dependent or too few (%d vs %d)", len(a), len(b))
	}
	in := mk(false)
	before := fmt.Sprint(in.Mentions, in.Docs, in.Facts)
	_, _ = Findings(in)
	if fmt.Sprint(in.Mentions, in.Docs, in.Facts) != before {
		t.Error("input mutated")
	}
}
