package claimev_test

import (
	"testing"

	"plumb.app/backend/internal/engines/claimev"
	"plumb.app/backend/internal/engines/engine"
)

func kinds(rows []claimev.Row) []engine.EvidenceKind {
	var out []engine.EvidenceKind
	for i := range rows {
		out = append(out, rows[i].Evidence.Kind)
	}
	return out
}

func TestLinkSymbolPathTest(t *testing.T) {
	in := &claimev.LinkInput{
		Claim: claimev.Claim{Key: "k", Text: "ParseFrame in src/a.go decodes", Tokens: []claimev.Token{
			{Kind: "identifier", Value: "ParseFrame"}, {Kind: "path", Value: "src/a.go"}, {Kind: "path", Value: "src/gone.go"},
		}},
		Files: map[string]bool{"src/a.go": true},
		Symbols: map[string][]claimev.Symbol{
			"ParseFrame":     {{Name: "ParseFrame", Qualified: "ParseFrame", Kind: "function", Path: "src/a.go", Key: "src/a.go::ParseFrame", StartLine: 3}},
			"TestParseFrame": {{Name: "TestParseFrame", Qualified: "TestParseFrame", Kind: "test", Path: "src/a_test.go", Key: "src/a_test.go::TestParseFrame"}},
		},
	}
	rows := claimev.Link(in)
	want := []engine.EvidenceKind{engine.EvidenceSymbolMatch, engine.EvidenceTest, engine.EvidencePathMention}
	got := kinds(rows)
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if rows[0].Tier != engine.Direct || rows[1].Tier != engine.Structural {
		t.Errorf("tiers %v %v", rows[0].Tier, rows[1].Tier)
	}
	if names := claimev.LookupNames(in.Claim.Tokens); len(names) < 2 {
		t.Errorf("lookup names %v", names)
	}
}

func TestLinkLiteralAndFacts(t *testing.T) {
	body := []byte("a\nconst id = 0x1F201\nb\n")
	line, ex, ok := claimev.FindLiteral(body, "0x1F201")
	if !ok || line != 2 || ex != "const id = 0x1F201" {
		t.Fatalf("FindLiteral = %d %q %v", line, ex, ok)
	}
	if _, _, ok := claimev.FindLiteral(body, "0x2"); ok {
		t.Error("absent literal found")
	}
	in := &claimev.LinkInput{
		Claim: claimev.Claim{Text: "Node 18 and make lint", Tokens: []claimev.Token{
			{Kind: "hex", Value: "0x1F201"}, {Kind: "version", Value: "18"}, {Kind: "command", Value: "make lint"},
		}},
		Hits:  []claimev.LiteralHit{{Literal: "0x1F201", Path: "f.swift", Line: line, Excerpt: ex, Structural: true}},
		Facts: []claimev.Fact{{Key: "node.version", Value: "20.1.0", Path: "package.json"}, {Key: "make:lint", Value: "x", Path: "Makefile"}},
	}
	rows := claimev.Link(in)
	if len(rows) != 3 {
		t.Fatalf("rows %v", kinds(rows))
	}
	if rows[0].Tier != engine.Structural || rows[1].Stance != claimev.Contradicts || rows[2].Stance != claimev.Supports {
		t.Errorf("rows %+v", rows)
	}
}

func TestDecide(t *testing.T) {
	sup := []claimev.Row{{Stance: claimev.Supports, Tier: engine.Direct}}
	cases := []struct {
		name string
		in   claimev.StateInput
		want claimev.State
	}{
		{"none", claimev.StateInput{}, claimev.Unevidenced},
		{"supported", claimev.StateInput{Links: sup}, claimev.Supported},
		{"verified", claimev.StateInput{Links: sup, Verified: true, Deps: []claimev.DepCheck{{Kind: "file"}}}, claimev.Verified},
		{"drifted", claimev.StateInput{Links: sup, Verified: true, Deps: []claimev.DepCheck{{Changed: true}}}, claimev.Drifted},
		{"gone", claimev.StateInput{Verified: true, Deps: []claimev.DepCheck{{Kind: "literal", Gone: true}}}, claimev.Contradicted},
		{"contradicts", claimev.StateInput{Links: []claimev.Row{{Stance: claimev.Contradicts}}}, claimev.Contradicted},
	}
	for _, c := range cases {
		if got := claimev.Decide(&c.in); got.State != c.want {
			t.Errorf("%s: %v want %v", c.name, got.State, c.want)
		}
	}
	if r := claimev.Decide(&cases[4].in); !r.LostDirect {
		t.Error("a verified claim with a gone dependency lost its direct evidence")
	}
	if r := claimev.Decide(&cases[2].in); r.Basis != engine.Judged {
		t.Errorf("verified basis %v", r.Basis)
	}
}
