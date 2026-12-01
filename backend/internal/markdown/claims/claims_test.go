package claims

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/markdown/doc"
)

func TestSameKeyDifferentSignature(t *testing.T) {
	r := Extract([]doc.TextBlock{
		para(tx("The sensor samples at 10 Hz.")),
		para(tx("The sensor samples at 20 Hz.")),
	}, Options{})
	if len(r.Candidates) != 2 {
		t.Fatalf("got %d claims", len(r.Candidates))
	}
	a, b := r.Candidates[0], r.Candidates[1]
	uid := testUID(t)
	if a.Claim.MaskedText != "the sensor samples at <num> hz" {
		t.Errorf("masked = %q", a.Claim.MaskedText)
	}
	if a.Key(uid) != b.Key(uid) {
		t.Error("keys differ for 10 Hz and 20 Hz")
	}
	if a.Claim.ValueSignature != "10" || b.Claim.ValueSignature != "20" {
		t.Errorf("signatures %q %q", a.Claim.ValueSignature, b.Claim.ValueSignature)
	}
	if len(a.Key(uid)) != 64 {
		t.Errorf("key %q is not 64 hex characters", a.Key(uid))
	}
	other := Key(mustUID(t, "docs/b.md"), a.Claim.MaskedText)
	if other == a.Key(uid) {
		t.Error("the key must depend on the document")
	}
}

func TestSentenceSplitting(t *testing.T) {
	text := "Run `make test` first. See e.g. the guide at docs/guide.md for more. Version 1.2.3 ships today! Is it ready? yes it is."
	var got []string
	for _, g := range splitSentences(text) {
		got = append(got, text[g.start:g.end])
	}
	want := []string{
		"Run `make test` first.",
		"See e.g. the guide at docs/guide.md for more.",
		"Version 1.2.3 ships today!",
		"Is it ready? yes it is.",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q", got)
	}
}

func TestLongSentenceSplitsAtSemicolons(t *testing.T) {
	filler := strings.Repeat("the build copies every generated file into place and then waits ", 4)
	long := "The cache lives in `cache/` " + filler + "; the lock file is `build.lock` and expires after 30 s; short."
	if n := len([]rune(long)); n < longSentenceRunes {
		t.Fatalf("test sentence has %d runes", n)
	}
	segs := splitSentences(long)
	if len(segs) != 3 {
		t.Fatalf("got %d pieces: %v", len(segs), segs)
	}
	short := "A short one; with a semicolon; stays whole at 5 s."
	if len(splitSentences(short)) != 1 {
		t.Error("a sentence under 300 characters must not split at semicolons")
	}
}

func TestTokenKinds(t *testing.T) {
	cases := []struct {
		name  string
		block doc.TextBlock
		want  []doc.CheckableToken
	}{
		{"identifier code", para(tx("Call "), cd("parseDoc"), tx(" before rendering.")), tk(doc.TokenIdentifier, "parseDoc")},
		{"identifier plain", para(tx("The ParseDoc function returns early.")), tk(doc.TokenIdentifier, "ParseDoc")},
		{"identifier snake", para(tx("Set the max_retries value.")), tk(doc.TokenIdentifier, "max_retries")},
		{"brand is not an identifier", para(tx("It is hosted on GitHub.")), nil},
		{"part code", para(tx("Our binnacle is S12X.")), tk(doc.TokenIdentifier, "S12X")},
		{"long part code", para(tx("The chip is an MC9S12XEP100 here.")), tk(doc.TokenIdentifier, "MC9S12XEP100")},
		{"short code is no token", para(tx("Ship it in Q3 please.")), nil},
		{"all-caps word is no token", para(tx("Read the NOTE first.")), nil},
		{"lower-case code is no token", para(tx("Our binnacle is s12x.")), nil},
		{"path code", para(tx("See "), cd("internal/core/docuid.go"), tx(" for details.")), tk(doc.TokenPath, "internal/core/docuid.go")},
		{"path plain file", para(tx("Edit Makefile or main.go to change it.")), tk(doc.TokenPath, "main.go")},
		{"path plain dir", para(tx("Files live under backend/internal/core/ today.")), tk(doc.TokenPath, "backend/internal/core/")},
		{"and/or is no path", para(tx("Use this and/or that.")), nil},
		{"number unit", para(tx("The timeout is 30 s.")), tk(doc.TokenNumberUnit, "30 s")},
		{"percent", para(tx("Coverage is 85% overall.")), tk(doc.TokenNumberUnit, "85%")},
		{"bare number is no token", para(tx("There are 3 retries.")), nil},
		{"hex", para(tx("The magic is 0xCAFE here.")), tk(doc.TokenHex, "0xCAFE")},
		{"sha", para(tx("Fixed in 9fceb02d.")), tk(doc.TokenHex, "9fceb02d")},
		{"endpoint", para(tx("Clients call GET /v1/items/{id} to read one.")), tk(doc.TokenEndpoint, "GET /v1/items/{id}")},
		{"endpoint code", para(tx("Clients call "), cd("/api/items"), tx(".")), tk(doc.TokenEndpoint, "/api/items")},
		{"config key code", para(tx("Set "), cd("server.port"), tx(" to change it.")), tk(doc.TokenConfigKey, "server.port")},
		{"env var", para(tx("Export PLUMB_DATA_DIR before starting.")), tk(doc.TokenConfigKey, "PLUMB_DATA_DIR")},
		{"version", para(tx("This needs Go 1.27.0 or newer.")), tk(doc.TokenVersion, "1.27.0")},
		{"version v", para(tx("Pinned to v2.4 for now.")), tk(doc.TokenVersion, "v2.4")},
		{"flag", para(tx("Pass --dry-run to skip writes.")), tk(doc.TokenFlag, "--dry-run")},
		{"command", para(tx("Run "), cd("make test-backend"), tx(" before pushing.")), tk(doc.TokenCommand, "make test-backend")},
		{"no tokens", para(tx("This is a plain sentence about nothing.")), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := Extract([]doc.TextBlock{tc.block}, Options{})
			var got []doc.CheckableToken
			for _, cand := range r.Candidates {
				got = append(got, cand.Claim.CheckableTokens...)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("token %d = %v, want %v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func tk(k doc.TokenKind, v string) []doc.CheckableToken {
	return []doc.CheckableToken{{Kind: k, Value: v}}
}

func TestMaskExamples(t *testing.T) {
	cases := []struct{ in, masked, sig string }{
		{"The timeout is 30 s.", "the timeout is <num> s", "30"},
		{"Call `parseDoc` with 3 retries (max 0x1F).", "call <id> with <num> retries (max <hex>)", "parseDoc\x1f3\x1f0x1F"},
		{"Pinned to 1.2.3 in `go.mod`.", "pinned to <num> in go.mod", "1.2.3"},
		{"Our binnacle is S12X, so the loader applies.", "our binnacle is <id>, so the loader applies", "S12X"},
		{"The gateway samples CAN id 0x1F201 at 10 Hz.", "the gateway samples can id <hex> at <num> hz", "0x1F201\x1f10"},
		{"Use “quoted”  words, 5 times!", "", ""}, // no checkable token: not a claim
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			parts := splitParts(tc.in)
			r := Extract([]doc.TextBlock{para(parts...)}, Options{})
			if tc.masked == "" {
				if len(r.Candidates) != 0 {
					t.Fatalf("unexpected claim %+v", r.Candidates[0].Claim)
				}
				return
			}
			if len(r.Candidates) != 1 {
				t.Fatalf("got %d claims", len(r.Candidates))
			}
			cl := r.Candidates[0].Claim
			if cl.MaskedText != tc.masked || cl.ValueSignature != tc.sig {
				t.Errorf("masked %q sig %q", cl.MaskedText, cl.ValueSignature)
			}
		})
	}
}

// splitParts turns `code` runs of a string into code parts.
func splitParts(s string) []part {
	var out []part
	for i, seg := range strings.Split(s, "`") {
		if seg != "" {
			out = append(out, part{text: seg, code: i%2 == 1})
		}
	}
	return out
}

func TestAssertionStrength(t *testing.T) {
	cases := []struct {
		text string
		want doc.Assertion
		cues []string
	}{
		{"The cache holds 10 MB.", doc.Asserted, []string{}},
		{"The cache probably holds 10 MB.", doc.Hedged, []string{"probably"}},
		{"The cache seems to hold 10 MB and may grow, probably.", doc.Hedged, []string{"seems", "may", "probably"}},
		{"We believe the nearest relative is the 10 MB cache.", doc.Hedged, []string{"we believe", "nearest"}},
		{"The cache is not yet verified at 10 MB.", doc.Hedged, []string{"not yet verified"}},
		{"Does the cache hold 10 MB?", doc.Speculative, []string{"?"}},
		{"The hypothesized cache is 10 MB; TBD.", doc.Hedged, []string{"hypothesized", "tbd"}},
		{"The cache is unlikely to hold 10 MB.", doc.Asserted, []string{}},
		{"Shipped in May 2026 with 10 MB.", doc.Asserted, []string{}},
		{"A mayor reads 10 MB.", doc.Asserted, []string{}},
		{"May 2026 ships 10 MB.", doc.Asserted, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			r := Extract([]doc.TextBlock{para(tx(tc.text))}, Options{})
			if len(r.Candidates) != 1 {
				t.Fatalf("got %d claims", len(r.Candidates))
			}
			cl := r.Candidates[0].Claim
			if cl.Assertion != tc.want || strings.Join(cl.HedgeCues, ",") != strings.Join(tc.cues, ",") {
				t.Errorf("assertion %s cues %v", cl.Assertion, cl.HedgeCues)
			}
			if cl.AssertionSource != doc.AssertionFromLexicon || cl.Extractor != ExtractorID || cl.Basis != doc.BasisObserved {
				t.Errorf("source %s extractor %s basis %s", cl.AssertionSource, cl.Extractor, cl.Basis)
			}
		})
	}
}

func TestHedgeDensityHeadingsAndSpeculation(t *testing.T) {
	blocks := []doc.TextBlock{
		blk(doc.TextHeading, 1, tx("Cache is 10 MB")),
		blk(doc.TextParagraph, 2, tx("The cache holds 10 MB. It probably grows. Nobody knows why.")),
		blk(doc.TextListItem, 2, tx("Maybe later, who may say?")),
	}
	r := Extract(blocks, Options{SpeculationSections: map[int]bool{2: true}})
	if len(r.Candidates) != 1 || !r.Candidates[0].InSpeculationSection {
		t.Fatalf("candidates %+v", r.Candidates)
	}
	if r.Candidates[0].Claim.Assertion != doc.Asserted {
		t.Error("the speculation flag must not change the assertion here")
	}
	if got, want := r.HedgeDensity, 2.0/4.0; got != want {
		t.Errorf("density %v want %v", got, want)
	}
	if !IsSpeculationHeading("Hypotheses and open questions") || IsSpeculationHeading("Results") {
		t.Error("IsSpeculationHeading")
	}
	if Extract(nil, Options{}).HedgeDensity != 0 {
		t.Error("empty density")
	}
}

func TestQuoteContextAndRange(t *testing.T) {
	b := para(tx("Intro words before the claim. The port key is "), cd("server.port"), tx(" always. Trailing words after."))
	r := Extract([]doc.TextBlock{b}, Options{})
	if len(r.Candidates) != 1 {
		t.Fatalf("got %d", len(r.Candidates))
	}
	cl := r.Candidates[0].Claim
	if cl.Text != "The port key is server.port always." {
		t.Errorf("text %q", cl.Text)
	}
	if cl.QuotePrefix != "Intro words before the claim. " || len(cl.QuoteSuffix) == 0 {
		t.Errorf("prefix %q suffix %q", cl.QuotePrefix, cl.QuoteSuffix)
	}
	// "The port key is " starts at text offset 30 (source byte 130); the code span adds two source
	// bytes, so the sentence ends 2 bytes later than its text length.
	wantStart := 130
	if cl.Range.StartByte != wantStart || cl.Range.EndByte != wantStart+len("The port key is server.port always.")+2 {
		t.Errorf("range %+v", cl.Range)
	}
	if cl.Range.StartLine != 1 || cl.Range.Col != wantStart+1 {
		t.Errorf("line/col %+v", cl.Range)
	}
}

func TestEmptyTokensAreNeverNil(t *testing.T) {
	r := Extract([]doc.TextBlock{para(tx("Nothing to see."))}, Options{})
	if r.Candidates == nil || r.Labels == nil || r.EpistemicLabels() == nil {
		t.Error("collections must be non-nil")
	}
}

func TestRepeatedTokensKeepKey(t *testing.T) {
	for _, pair := range [][2]string{
		{"parseDoc calls parseDoc twice.", "renameMe calls renameMe twice."},
		{"Build 0xCAFE then 0xCAFE again.", "Build 0xBEEF then 0xBEEF again."},
		{"Use v1.2.3 or v1.2.3 only.", "Use v2.0.0 or v2.0.0 only."},
	} {
		r := Extract([]doc.TextBlock{para(tx(pair[0])), para(tx(pair[1]))}, Options{})
		if len(r.Candidates) != 2 {
			t.Fatalf("%q: got %d claims", pair[0], len(r.Candidates))
		}
		a, b := r.Candidates[0], r.Candidates[1]
		if a.Key(testUID(t)) != b.Key(testUID(t)) {
			t.Errorf("%q: keys differ: %q vs %q", pair[0], a.Claim.MaskedText, b.Claim.MaskedText)
		}
		if a.Claim.ValueSignature == b.Claim.ValueSignature {
			t.Errorf("%q: signatures equal", pair[0])
		}
		if len(a.Claim.CheckableTokens) != 1 {
			t.Errorf("%q: tokens %v, want one", pair[0], a.Claim.CheckableTokens)
		}
	}
}

func TestSingleLetterUnits(t *testing.T) {
	for _, s := range []string{"The 5 A fuse blows.", "Option 2 A is chosen.", "See step 3 B here."} {
		r := Extract([]doc.TextBlock{para(tx(s))}, Options{})
		for _, c := range r.Candidates {
			t.Errorf("%q: unexpected claim %q", s, c.Claim.MaskedText)
		}
	}
	r := Extract([]doc.TextBlock{para(tx("The fuse is rated 5A."))}, Options{})
	if len(r.Candidates) != 1 || r.Candidates[0].Claim.CheckableTokens[0].Kind != doc.TokenNumberUnit {
		t.Errorf("5A not a number_unit: %+v", r.Candidates)
	}
}

func tableCell(parts ...part) doc.TextBlock { return blk(doc.TextTableCell, 1, parts...) }

// A glossary's description cell is no claim: its "8 bytes" is part of the definition (b2-10).
func TestDefinitionCellIsNotACheckableClaim(t *testing.T) {
	r := Extract([]doc.TextBlock{
		tableCell(tx("Multi-frame transport")),
		tableCell(tx("Schemes for carrying messages longer than 8 bytes across several frames")),
	}, Options{})
	if len(r.Candidates) != 0 {
		t.Fatalf("a glossary row gave %d claims: %q", len(r.Candidates), r.Candidates[0].Claim.Text)
	}
	if r.HedgeDensity != 0 {
		t.Errorf("hedge density %v", r.HedgeDensity)
	}
}

// Cells that state a fact, hold a value or point at code stay claims, and so does the same words in prose.
func TestFactCellsStayCheckable(t *testing.T) {
	cases := []struct {
		name  string
		block doc.TextBlock
		want  int
	}{
		{"a value", tableCell(tx("8 bytes")), 1},
		{"a short value with a version", tableCell(tx("v1.2.3")), 1},
		{"a statement with a verb", tableCell(tx("The payload is at most 8 bytes per frame")), 1},
		{"a cell that points at code", tableCell(tx("Schemes for carrying messages over "), cd("isotp"), tx(" across several frames")), 1},
		{"the same words in a paragraph", para(tx("Schemes for carrying messages longer than 8 bytes across several frames")), 1},
	}
	for _, c := range cases {
		if got := len(Extract([]doc.TextBlock{c.block}, Options{}).Candidates); got != c.want {
			t.Errorf("%s: got %d claims, want %d", c.name, got, c.want)
		}
	}
}
