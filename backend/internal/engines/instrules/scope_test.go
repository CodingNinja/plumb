package instrules

import "testing"

// CLAUDE.md of fish-mfd: rules that name when or where they apply are not "no limits".
func TestScopedAbsoluteRulesAreNotUnscoped(t *testing.T) {
	scoped := []struct {
		text  string
		above []string
	}{
		{"When fetching real data: never print a credential.", nil},
		{"Before you commit, always run the checks.", nil},
		{"- Never use the global interpreter.", []string{"**In Python code:**", ""}},
		{"In the collector, never block on the network.", nil},
	}
	for _, c := range scoped {
		if !namesScope(c.text, c.above) {
			t.Errorf("%q should name its scope", c.text)
		}
	}
	for _, text := range []string{"Never print a credential.", "Always use tabs."} {
		if namesScope(text, []string{"## Style", "Some prose line."}) {
			t.Errorf("%q has no scope", text)
		}
	}
	d := Directive{Doc: "d", Path: "CLAUDE.md", Line: 3, Text: "- never print a credential", IsAbsolute: true}
	in := &Input{Directives: []Directive{d}, Files: []File{{Doc: "d", Path: "CLAUDE.md", Lines: []string{"x", "**When fetching real data:**", "- never print a credential"}}}}
	cands, _, err := Evaluate(*in)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cands {
		if c.Rule == RuleAbsoluteUnscoped {
			t.Fatalf("scoped rule reported as unscoped: %+v", c.Title)
		}
	}
}
