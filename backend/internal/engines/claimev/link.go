package claimev

import (
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// Token is one checkable token of a claim (kind and value as the claims engine wrote them).
type Token struct{ Kind, Value string }

// Claim is the part of a claim evidence linking needs.
type Claim struct {
	Key    string
	Text   string
	Tokens []Token
}

// Symbol is one code symbol of the snapshot. Key is the graph symbol id ("<path>::<qualified name>").
type Symbol struct {
	Name, Qualified, Kind, Path, Key string
	StartLine, EndLine               int
}

// Fact is one typed fact of the snapshot's manifests (facts.key, value, source).
type Fact struct {
	Key, Value, Path string
	Line             int
}

// LiteralHit is a literal found in a dependency file by FindLiteral; Structural is set when the file is the
// document's subsystem's rather than one of its direct dependencies.
type LiteralHit struct {
	Literal    string
	Path       string
	Line       int
	Excerpt    string
	Structural bool
}

// LinkInput is everything Link reads. Symbols is keyed by symbol name and must hold the names LookupNames
// returned for the claim's tokens; Files is the snapshot's file set.
type LinkInput struct {
	Claim   Claim
	Files   map[string]bool
	Symbols map[string][]Symbol
	Facts   []Fact
	Hits    []LiteralHit
}

// Row is one evidence row for a claim with its stance, tier and confidence.
type Row struct {
	Evidence   engine.Evidence
	Stance     string
	Tier       engine.Tier
	Confidence float64
}

// TestNames are the conventional names of tests of an identifier.
func TestNames(ident string) []string {
	title := strings.ToUpper(ident[:1]) + ident[1:]
	return []string{"test" + title, "Test" + title, "test_" + ident, "Test_" + ident, ident + "Test", ident + "Tests", title + "Tests", title + "Test"}
}

// LookupNames returns the symbol names Link wants in LinkInput.Symbols for the tokens: the identifier itself, its
// last segment, and the conventional test names. Sorted and distinct, so the adapter's reads are deterministic.
func LookupNames(tokens []Token) []string {
	var out []string
	for _, t := range tokens {
		if t.Kind != "identifier" && t.Kind != "config_key" || len(t.Value) < MinIdentifierLen {
			continue
		}
		out = append(out, t.Value)
		last := lastSegment(t.Value)
		if last != t.Value && len(last) >= MinIdentifierLen {
			out = append(out, last)
		}
		if t.Kind == "identifier" {
			out = append(out, TestNames(last)...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func lastSegment(s string) string {
	if i := strings.LastIndexAny(s, ".:/"); i >= 0 && i < len(s)-1 {
		return s[i+1:]
	}
	return s
}

// Link links the claim to evidence: identifiers to symbols (direct symbol_match), paths to files (direct
// path_mention), literals to the hits found in dependency files (literal_match, direct or structural), tests named
// after identifiers (structural test), and versions and commands to facts (direct fact, supporting or
// contradicting). The result is ordered by token, bounded by MaxEvidencePerClaim and free of duplicates.
func Link(in *LinkInput) []Row {
	var out []Row
	seen := map[string]bool{}
	add := func(l Row, key string) {
		if len(out) >= MaxEvidencePerClaim || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, l)
	}
	for _, t := range in.Claim.Tokens {
		switch t.Kind {
		case "path":
			p := strings.TrimPrefix(t.Value, "./")
			if in.Files[p] {
				add(Row{Evidence: engine.Evidence{Kind: engine.EvidencePathMention, Path: p, Excerpt: clip(t.Value)},
					Stance: Supports, Tier: engine.Direct, Confidence: ConfPath}, "path\x00"+p)
			}
		case "identifier", "config_key":
			linkSymbols(in, t, add)
		case "version":
			linkVersion(in, t, add)
		case "command":
			linkCommand(in, t, add)
		}
		if IsLiteralKind(t.Kind) {
			for i := range in.Hits {
				h := &in.Hits[i]
				if h.Literal != t.Value {
					continue
				}
				tier := engine.Direct
				if h.Structural {
					tier = engine.Structural
				}
				add(Row{Evidence: engine.Evidence{Kind: engine.EvidenceLiteralMatch, Path: h.Path, StartLine: h.Line, EndLine: h.Line,
					Excerpt: clip(h.Excerpt)}, Stance: Supports, Tier: tier, Confidence: ConfLiteral}, "lit\x00"+h.Literal+"\x00"+h.Path)
			}
		}
	}
	return out
}

func linkSymbols(in *LinkInput, t Token, add func(Row, string)) {
	if len(t.Value) < MinIdentifierLen {
		return
	}
	var found []Symbol
	for _, s := range in.Symbols[t.Value] {
		if isTest(s) {
			continue
		}
		found = append(found, s)
	}
	if len(found) == 0 && lastSegment(t.Value) != t.Value {
		for _, s := range in.Symbols[lastSegment(t.Value)] {
			if !isTest(s) && (s.Qualified == t.Value || strings.HasSuffix(t.Value, s.Qualified)) {
				found = append(found, s)
			}
		}
	}
	sortSymbols(found)
	conf := ConfUniqueSymbol
	if len(found) > 1 {
		conf = ConfAmbiguousSymbol
	}
	for _, s := range found[:min(len(found), MaxSymbolMatches)] {
		add(Row{Evidence: engine.Evidence{Kind: engine.EvidenceSymbolMatch, Path: s.Path, SymbolKey: s.Key,
			StartLine: s.StartLine, EndLine: s.EndLine, Excerpt: clip(s.Qualified)},
			Stance: Supports, Tier: engine.Direct, Confidence: conf}, "sym\x00"+s.Key)
	}
	if t.Kind != "identifier" {
		return
	}
	last := lastSegment(t.Value)
	var tests []Symbol
	for _, n := range TestNames(last) {
		for _, s := range in.Symbols[n] {
			if isTest(s) {
				tests = append(tests, s)
			}
		}
	}
	sortSymbols(tests)
	for _, s := range tests[:min(len(tests), MaxTestMatches)] {
		add(Row{Evidence: engine.Evidence{Kind: engine.EvidenceTest, Path: s.Path, SymbolKey: s.Key,
			StartLine: s.StartLine, EndLine: s.EndLine, Excerpt: clip(s.Qualified)},
			Stance: Supports, Tier: engine.Structural, Confidence: ConfTest}, "test\x00"+s.Key)
	}
}

func isTest(s Symbol) bool { return s.Kind == "test" }

func sortSymbols(s []Symbol) {
	slices.SortFunc(s, func(a, b Symbol) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
}

// linkVersion compares a version token with the facts of the tool the claim names: "Node 18" against
// node.version = 18.2.0 supports, against 20.1.0 contradicts. Only facts whose key says version (or tools) and
// whose family name (the key's first segment) the claim's text mentions are compared.
func linkVersion(in *LinkInput, t Token, add func(Row, string)) {
	text := strings.ToLower(in.Claim.Text)
	want := normVersion(t.Value)
	if want == "" {
		return
	}
	for i := range in.Facts {
		f := &in.Facts[i]
		if !strings.Contains(f.Key, "version") && !strings.HasSuffix(f.Key, ".tools") {
			continue
		}
		family, _, _ := strings.Cut(f.Key, ".")
		if family == "" || !strings.Contains(text, strings.ToLower(family)) {
			continue
		}
		have := normVersion(f.Value)
		stance := Contradicts
		if have == want || strings.HasPrefix(have, want+".") || strings.HasPrefix(want, have+".") {
			stance = Supports
		}
		add(factLink(f, stance), "fact\x00"+f.Key+"\x00"+f.Path+"\x00"+t.Value)
	}
}

// linkCommand supports a command token ("make lint", "npm run test") when the manifests define that target or
// script. A command with no matching fact gets no evidence here: command mismatches are the fact check's finding.
func linkCommand(in *LinkInput, t Token, add func(Row, string)) {
	words := strings.Fields(t.Value)
	if len(words) < 2 {
		return
	}
	name := words[len(words)-1]
	for i := range in.Facts {
		f := &in.Facts[i]
		switch {
		case f.Key == "make:"+name && words[0] == "make":
		case f.Key == "script:"+name && slices.Contains([]string{"npm", "yarn", "pnpm", "bun"}, words[0]):
		default:
			continue
		}
		add(factLink(f, Supports), "fact\x00"+f.Key+"\x00"+f.Path+"\x00"+t.Value)
	}
}

func factLink(f *Fact, stance string) Row {
	return Row{Evidence: engine.Evidence{Kind: engine.EvidenceFact, Path: f.Path, StartLine: f.Line, EndLine: f.Line,
		Excerpt: clip(f.Key + " = " + f.Value)}, Stance: stance, Tier: engine.Direct, Confidence: ConfFact}
}

func normVersion(v string) string {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.TrimLeft(v, "v^~>=< ")
	if i := strings.IndexAny(v, " ,|"); i >= 0 {
		v = v[:i]
	}
	return v
}

func clip(s string) string {
	if r := []rune(s); len(r) > engine.MaxExcerpt {
		return string(r[:engine.MaxExcerpt])
	}
	return s
}
