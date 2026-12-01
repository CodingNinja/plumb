package factcheck

import "testing"

func TestCompatible(t *testing.T) {
	cases := []struct {
		claim, val string
		ok, cmp    bool
	}{
		{"18", "22", false, true}, {"22", "22", true, true}, {"22.1", "22", true, true},
		{"20", ">=18", true, true}, {"16", ">=18", false, true}, {"3.8", ">=3.10", false, true},
		{"20", "lts/*", false, false}, {"20", "20.x", true, true}, {"18", ">=16 <21", false, false},
	}
	for _, c := range cases {
		if ok, cmp := compatible(c.claim, c.val); ok != c.ok || cmp != c.cmp {
			t.Errorf("compatible(%q,%q)=%v,%v want %v,%v", c.claim, c.val, ok, cmp, c.ok, c.cmp)
		}
	}
}

func TestFindings(t *testing.T) {
	facts := []Fact{{Key: "node.version", Value: "22", SourcePath: ".nvmrc", SourceLine: 1}, {Key: "package_manager", Value: "pnpm", SourcePath: "pnpm-lock.yaml"}}
	in := &Input{
		Facts: facts,
		Docs: []Doc{
			{UID: "a", Path: "CLAUDE.md", Intent: IntentAgentInstructions},
			{UID: "s", Path: "SETUP.md", Intent: IntentGuideSetup, Bytes: []byte("# S\n\nUse Node 18.\nNode used to be 14.\nNode 22 works.\n")},
			{UID: "x", Path: "docs/x.md", Intent: "architecture", Bytes: []byte("Node 12\n")},
		},
		Mentions: []Mention{{DocUID: "a", Raw: "npm test", Line: 8}, {DocUID: "a", Raw: "npm test", Line: 8}},
	}
	got, err := Findings(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d candidates: %+v", len(got), got)
	}
	if got[0].Rule != RuleCommandMismatch || got[0].Severity != "high" || len(got[0].Evidence) != 2 {
		t.Errorf("command candidate: %+v", got[0])
	}
	if got[1].Rule != RuleToolchainMismatch || got[1].EvidenceKey != "Node:18" || got[1].Evidence[0].StartLine != 3 {
		t.Errorf("toolchain candidate: %+v", got[1])
	}
}
