package claimev_test

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/claimev"
	"plumb.app/backend/internal/engines/engine"
)

func sym(name, qual, kind, path string) claimev.Symbol {
	return claimev.Symbol{Name: name, Qualified: qual, Kind: kind, Path: path, Key: path + "::" + qual, StartLine: 1, EndLine: 2}
}

func TestLookupNamesSortedDistinctAndFiltered(t *testing.T) {
	toks := []claimev.Token{
		{Kind: "identifier", Value: "Pkg.ParseFrame"}, {Kind: "identifier", Value: "Pkg.ParseFrame"},
		{Kind: "identifier", Value: "abc"}, {Kind: "path", Value: "src/a.go"}, {Kind: "config_key", Value: "app.timeout"},
	}
	got := claimev.LookupNames(toks)
	for i := 1; i < len(got); i++ {
		if got[i-1] >= got[i] {
			t.Fatalf("not sorted and distinct: %v", got)
		}
	}
	has := func(n string) bool {
		for _, g := range got {
			if g == n {
				return true
			}
		}
		return false
	}
	for _, n := range []string{"Pkg.ParseFrame", "ParseFrame", "TestParseFrame", "ParseFrameTests", "app.timeout", "timeout"} {
		if !has(n) {
			t.Errorf("missing %q in %v", n, got)
		}
	}
	for _, n := range []string{"abc", "src/a.go", "Testtimeout"} {
		if has(n) {
			t.Errorf("unexpected %q in %v", n, got)
		}
	}
	if claimev.LookupNames(nil) != nil {
		t.Error("no tokens must give no names")
	}
	if !reflect.DeepEqual(got, claimev.LookupNames(toks)) {
		t.Error("LookupNames not deterministic")
	}
}

func TestLinkMinIdentifierAndSymbolBounds(t *testing.T) {
	var syms []claimev.Symbol
	for i := 0; i < 6; i++ {
		syms = append(syms, sym("Foo", "Foo", "function", fmt.Sprintf("p%d/a.go", 5-i)))
	}
	in := &claimev.LinkInput{
		Claim:   claimev.Claim{Tokens: []claimev.Token{{Kind: "identifier", Value: "Foo"}, {Kind: "identifier", Value: "Fooo"}}},
		Symbols: map[string][]claimev.Symbol{"Foo": syms, "Fooo": syms},
	}
	rows := claimev.Link(in)
	if len(rows) != claimev.MaxSymbolMatches {
		t.Fatalf("want %d rows (short identifier skipped), got %d", claimev.MaxSymbolMatches, len(rows))
	}
	for i := range rows {
		if rows[i].Confidence != claimev.ConfAmbiguousSymbol {
			t.Errorf("ambiguous confidence %v", rows[i].Confidence)
		}
		if i > 0 && rows[i-1].Evidence.Path > rows[i].Evidence.Path {
			t.Errorf("rows not sorted by path")
		}
	}
	if rows[0].Evidence.Path != "p0/a.go" {
		t.Errorf("first path %q", rows[0].Evidence.Path)
	}
	in.Symbols = map[string][]claimev.Symbol{"Fooo": syms[:1]}
	in.Claim.Tokens = in.Claim.Tokens[1:]
	if r := claimev.Link(in); len(r) != 1 || r[0].Confidence != claimev.ConfUniqueSymbol {
		t.Errorf("unique: %+v", r)
	}
}

func TestLinkQualifiedFallbackAndTestSymbolsNotMatched(t *testing.T) {
	in := &claimev.LinkInput{
		Claim: claimev.Claim{Tokens: []claimev.Token{{Kind: "identifier", Value: "Decoder.parseFrame"}}},
		Symbols: map[string][]claimev.Symbol{
			"parseFrame": {sym("parseFrame", "Decoder.parseFrame", "method", "a.swift"), sym("parseFrame", "Other.parseFrame", "method", "b.swift"),
				sym("parseFrame", "parseFrame", "test", "c_test.swift")},
		},
	}
	rows := claimev.Link(in)
	if len(rows) != 1 || rows[0].Evidence.Path != "a.swift" || rows[0].Evidence.Kind != engine.EvidenceSymbolMatch {
		t.Fatalf("rows %+v", rows)
	}
}

func TestLinkPathNormalisation(t *testing.T) {
	in := &claimev.LinkInput{
		Claim: claimev.Claim{Tokens: []claimev.Token{{Kind: "path", Value: "./src/a.go"}, {Kind: "path", Value: "src/a.go"}}},
		Files: map[string]bool{"src/a.go": true},
	}
	rows := claimev.Link(in)
	if len(rows) != 1 || rows[0].Evidence.Path != "src/a.go" || rows[0].Confidence != claimev.ConfPath {
		t.Fatalf("duplicate path not collapsed: %+v", rows)
	}
}

func TestLinkVersionRules(t *testing.T) {
	facts := []claimev.Fact{
		{Key: "node.version", Value: "^18.2.0", Path: "package.json", Line: 4},
		{Key: "python.version", Value: "3.11", Path: "pyproject.toml"},
		{Key: "node.engines", Value: "x", Path: "package.json"},
	}
	cases := []struct {
		name, text, ver string
		want            []string
	}{
		{"prefix supports", "uses Node 18", "18", []string{claimev.Supports}},
		{"mismatch contradicts", "uses Node 20", "20", []string{claimev.Contradicts}},
		{"18 vs 181 contradicts", "uses node 181", "181", []string{claimev.Contradicts}},
		{"unnamed tool no evidence", "requires version 18", "18", nil},
		{"other family", "needs Python 3.11", "3.11", []string{claimev.Supports}},
		{"v prefix", "node v18.2.0", "v18.2.0", []string{claimev.Supports}},
	}
	for _, c := range cases {
		rows := claimev.Link(&claimev.LinkInput{Claim: claimev.Claim{Text: c.text, Tokens: []claimev.Token{{Kind: "version", Value: c.ver}}}, Facts: facts})
		var got []string
		for i := range rows {
			got = append(got, rows[i].Stance)
			if rows[i].Evidence.Kind != engine.EvidenceFact || rows[i].Tier != engine.Direct {
				t.Errorf("%s: kind/tier %+v", c.name, rows[i])
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: stances %v want %v", c.name, got, c.want)
		}
	}
}

func TestLinkCommandRules(t *testing.T) {
	facts := []claimev.Fact{{Key: "make:lint", Path: "Makefile"}, {Key: "script:test", Path: "package.json"}}
	cases := []struct {
		cmd  string
		want int
	}{
		{"make lint", 1}, {"make test", 0}, {"npm run test", 1}, {"make", 0}, {"npm run lint", 0}, {"pnpm test", 1}, {"cargo test", 0},
	}
	for _, c := range cases {
		rows := claimev.Link(&claimev.LinkInput{Claim: claimev.Claim{Tokens: []claimev.Token{{Kind: "command", Value: c.cmd}}}, Facts: facts})
		if len(rows) != c.want {
			t.Errorf("%q: %d rows want %d", c.cmd, len(rows), c.want)
		}
		for i := range rows {
			if rows[i].Stance != claimev.Supports {
				t.Errorf("%q stance %s", c.cmd, rows[i].Stance)
			}
		}
	}
}

func TestLinkLiteralTiersAndDedupe(t *testing.T) {
	in := &claimev.LinkInput{
		Claim: claimev.Claim{Tokens: []claimev.Token{{Kind: "hex", Value: "0xAB"}, {Kind: "hex", Value: "0xAB"}, {Kind: "flag", Value: "--nope"}}},
		Hits: []claimev.LiteralHit{
			{Literal: "0xAB", Path: "a.c", Line: 3, Excerpt: "x"},
			{Literal: "0xAB", Path: "b.c", Line: 4, Excerpt: "y", Structural: true},
			{Literal: "0xCD", Path: "c.c", Line: 1},
		},
	}
	rows := claimev.Link(in)
	if len(rows) != 2 {
		t.Fatalf("rows %d", len(rows))
	}
	if rows[0].Tier != engine.Direct || rows[1].Tier != engine.Structural {
		t.Errorf("tiers %v %v", rows[0].Tier, rows[1].Tier)
	}
	if rows[0].Evidence.StartLine != 3 || rows[0].Evidence.Kind != engine.EvidenceLiteralMatch || rows[0].Confidence != claimev.ConfLiteral {
		t.Errorf("row %+v", rows[0])
	}
}

func TestLinkBoundedAndDeterministic(t *testing.T) {
	var hits []claimev.LiteralHit
	for i := 0; i < 200; i++ {
		hits = append(hits, claimev.LiteralHit{Literal: "0x1", Path: fmt.Sprintf("f%03d.c", i), Line: 1})
	}
	in := &claimev.LinkInput{Claim: claimev.Claim{Tokens: []claimev.Token{{Kind: "hex", Value: "0x1"}}}, Hits: hits}
	a, b := claimev.Link(in), claimev.Link(in)
	if len(a) != claimev.MaxEvidencePerClaim {
		t.Fatalf("len %d want %d", len(a), claimev.MaxEvidencePerClaim)
	}
	if !reflect.DeepEqual(a, b) {
		t.Error("Link not deterministic")
	}
	if got := claimev.Link(&claimev.LinkInput{}); len(got) != 0 {
		t.Error("empty input must give no rows")
	}
}

func TestLinkClipsExcerpts(t *testing.T) {
	long := strings.Repeat("é", engine.MaxExcerpt+50)
	rows := claimev.Link(&claimev.LinkInput{
		Claim: claimev.Claim{Tokens: []claimev.Token{{Kind: "hex", Value: "0x1"}}},
		Hits:  []claimev.LiteralHit{{Literal: "0x1", Path: "a", Line: 1, Excerpt: long}},
	})
	if n := len([]rune(rows[0].Evidence.Excerpt)); n != engine.MaxExcerpt {
		t.Errorf("excerpt runes %d", n)
	}
}

func TestTestNames(t *testing.T) {
	got := claimev.TestNames("parseFrame")
	for _, n := range []string{"testParseFrame", "TestParseFrame", "test_parseFrame", "parseFrameTest", "parseFrameTests", "ParseFrameTests"} {
		found := false
		for _, g := range got {
			found = found || g == n
		}
		if !found {
			t.Errorf("missing %s in %v", n, got)
		}
	}
}

func TestLiteralTokens(t *testing.T) {
	got := claimev.LiteralTokens([]claimev.Token{
		{Kind: "hex", Value: "0x1"}, {Kind: "identifier", Value: "Foo"}, {Kind: "hex", Value: "0x1"}, {Kind: "version", Value: "2"},
		{Kind: "flag", Value: ""}, {Kind: "endpoint", Value: "/api"},
	})
	if want := []string{"0x1", "2", "/api"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	if claimev.IsLiteralKind("identifier") || !claimev.IsLiteralKind("number_unit") {
		t.Error("IsLiteralKind")
	}
}

func TestFindLiteralEdges(t *testing.T) {
	if _, _, ok := claimev.FindLiteral([]byte("abc"), ""); ok {
		t.Error("empty literal must not match")
	}
	if _, _, ok := claimev.FindLiteral(nil, "x"); ok {
		t.Error("nil body")
	}
	// case-insensitive fallback for hex written in lower case
	if line, _, ok := claimev.FindLiteral([]byte("x\ny = 0xab\n"), "0xAB"); !ok || line != 2 {
		t.Errorf("lower-case fallback: %d %v", line, ok)
	}
	// hit on the last line without trailing newline
	if line, ex, ok := claimev.FindLiteral([]byte("a\n  tail 42  "), "42"); !ok || line != 2 || ex != "tail 42" {
		t.Errorf("last line: %d %q %v", line, ex, ok)
	}
	// first hit wins
	if line, _, _ := claimev.FindLiteral([]byte("1\n42\n42\n"), "42"); line != 2 {
		t.Errorf("first hit line %d", line)
	}
	// bytes past the cap are not searched
	body := append(bytes.Repeat([]byte("a"), claimev.MaxLiteralFileBytes), []byte("NEEDLE")...)
	if _, _, ok := claimev.FindLiteral(body, "NEEDLE"); ok {
		t.Error("literal beyond the byte cap found")
	}
	// long line excerpt is cut to 200 runes
	_, ex, _ := claimev.FindLiteral([]byte(strings.Repeat("ü", 300)+"K"), "K")
	if len([]rune(ex)) > 200 {
		t.Errorf("excerpt %d runes", len([]rune(ex)))
	}
}

func TestDecideOrderAndBasis(t *testing.T) {
	sup := claimev.Row{Stance: claimev.Supports, Tier: engine.Direct}
	structural := claimev.Row{Stance: claimev.Supports, Tier: engine.Structural}
	semantic := claimev.Row{Stance: claimev.Supports, Tier: engine.Semantic}
	mention := claimev.Row{Stance: claimev.Mentions, Tier: engine.Direct}
	contra := claimev.Row{Stance: claimev.Contradicts, Tier: engine.Direct}
	cases := []struct {
		name  string
		in    claimev.StateInput
		state claimev.State
		basis engine.Basis
		lost  bool
	}{
		{"direct supported observed", claimev.StateInput{Links: []claimev.Row{sup}}, claimev.Supported, engine.Observed, false},
		{"structural supported inferred", claimev.StateInput{Links: []claimev.Row{structural}}, claimev.Supported, engine.Inferred, false},
		{"semantic only unevidenced", claimev.StateInput{Links: []claimev.Row{semantic}}, claimev.Unevidenced, engine.Observed, false},
		{"mentions only unevidenced", claimev.StateInput{Links: []claimev.Row{mention}}, claimev.Unevidenced, engine.Observed, false},
		{"contradiction beats verification", claimev.StateInput{Links: []claimev.Row{sup, contra}, Verified: true}, claimev.Contradicted, engine.Observed, false},
		{"contradiction with gone dep loses direct", claimev.StateInput{Links: []claimev.Row{contra}, Verified: true, Deps: []claimev.DepCheck{{Gone: true}}}, claimev.Contradicted, engine.Observed, true},
		{"gone beats changed", claimev.StateInput{Verified: true, Deps: []claimev.DepCheck{{Changed: true}, {Gone: true}}}, claimev.Contradicted, engine.Observed, true},
		{"drift", claimev.StateInput{Verified: true, Deps: []claimev.DepCheck{{}, {Changed: true}}}, claimev.Drifted, engine.Observed, false},
		{"verified no deps", claimev.StateInput{Verified: true}, claimev.Verified, engine.Judged, false},
		{"unverified deps ignored", claimev.StateInput{Links: []claimev.Row{sup}, Deps: []claimev.DepCheck{{Gone: true}, {Changed: true}}}, claimev.Supported, engine.Observed, false},
	}
	for _, c := range cases {
		r := claimev.Decide(&c.in)
		if r.State != c.state || r.Basis != c.basis || r.LostDirect != c.lost || r.Reason == "" {
			t.Errorf("%s: got %+v want state=%s basis=%v lost=%v", c.name, r, c.state, c.basis, c.lost)
		}
	}
}

// The seeded claimValues case: the literal removed after a verification makes the claim contradicted.
func TestClaimValuesLiteralRemovedContradicts(t *testing.T) {
	lit := "0x1F201"
	before := []byte("let id = 0x1F201\n")
	after := []byte("let id = 0x1F202\n")
	if _, _, ok := claimev.FindLiteral(before, lit); !ok {
		t.Fatal("literal must be present before")
	}
	_, _, ok := claimev.FindLiteral(after, lit)
	r := claimev.Decide(&claimev.StateInput{Verified: true, Deps: []claimev.DepCheck{{Kind: "literal", Gone: !ok}}})
	if r.State != claimev.Contradicted || !r.LostDirect {
		t.Errorf("got %+v", r)
	}
}

func TestRulesAndIDs(t *testing.T) {
	if claimev.Rules() != nil {
		t.Error("claimev owns no finding rules")
	}
	if claimev.RuleEvidence.String() != "claims.evidence@1" || claimev.RuleVerification.String() != "claims.verification@1" {
		t.Errorf("%v %v", claimev.RuleEvidence, claimev.RuleVerification)
	}
}
