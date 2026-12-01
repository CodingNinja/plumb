package claims

import (
	"context"
	"reflect"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/epistemic"
	mdclaims "plumb.app/backend/internal/markdown/claims"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/parse"
)

func docUID(t *testing.T, path string) core.DocUID {
	t.Helper()
	p, err := core.ParseRepoPath(path)
	if err != nil {
		t.Fatal(err)
	}
	return core.CommittedDocUID("0123456789abcdef0123456789abcdef01234567", p)
}

// extract runs M3a's extraction on md, as the markdown adapter does.
func extract(t *testing.T, md string) ([]doc.Claim, []doc.Section) {
	t.Helper()
	res, err := parse.Parse(context.Background(), []byte(md), parse.Options{Path: "x.md"})
	if err != nil {
		t.Fatal(err)
	}
	r := mdclaims.Extract(res.Doc.TextBlocks, mdclaims.Options{})
	out := make([]doc.Claim, 0, len(r.Candidates))
	for i := range r.Candidates {
		out = append(out, r.Candidates[i].Claim)
	}
	return out, res.Doc.Sections
}

func one(t *testing.T, md string) doc.Claim {
	t.Helper()
	cs, _ := extract(t, md)
	if len(cs) != 1 {
		t.Fatalf("%q: %d claims, want 1", md, len(cs))
	}
	return cs[0]
}

func TestAssertionCertaintyEscalationPair(t *testing.T) {
	inferred := one(t, "# Which image\n\n[INFERRED] The uxdbwabr image is the nearest relative of our binnacle `S12X`.\n")
	// M3a finds no checkable token in "S12X" written plainly (handoffs/m5-07.md Needs), so the candidate is the one
	// the extractor gives for the sentence with the value in backticks, with the fixture's text.
	capture := one(t, "# Capture\n\n- Our helm is `S12X` (uxdbwabr).\n")
	capture.Text = "Our helm is S12X (uxdbwabr)."
	ctx := &Context{Intent: "investigation"}
	if s := Assertion(&inferred, ctx); s.Assertion != doc.Hedged || s.Source != doc.AssertionFromLexicon {
		t.Errorf("FIRMWARE_INVENTORY nearest relative: %+v, want hedged by the lexicon", s)
	}
	if s := Assertion(&capture, ctx); s.Assertion != doc.Asserted || s.Source != doc.AssertionFromLexicon {
		t.Errorf("CAPTURE_SUMMARY helm: %+v, want asserted", s)
	}
}

func TestAssertionSpeculationSection(t *testing.T) {
	cs, secs := extract(t, "# Report\n\n## Hypothesis\n\n### Detail\n\nThe loader uses `boot2`.\n")
	spec := SpeculationSections(secs)
	if len(cs) != 1 || !spec[cs[0].SectionOrdinal] {
		t.Fatalf("claims %d, speculation sections %v", len(cs), spec)
	}
	in := &Context{Intent: "investigation", InSpeculationSection: true}
	if s := Assertion(&cs[0], in); s.Assertion != doc.Speculative || s.Source != doc.AssertionFromSection {
		t.Errorf("investigation hypothesis: %+v", s)
	}
	other := &Context{Intent: "architecture", InSpeculationSection: true}
	if s := Assertion(&cs[0], other); s.Assertion != doc.Asserted {
		t.Errorf("architecture hypothesis section: %+v, want asserted (only investigations)", s)
	}
}

func TestAssertionVocabularyOverride(t *testing.T) {
	vocab := epistemic.Adopt(occurrences(map[string]int{"READ": 6, "INFERRED": 6, "UNKNOWN": 1}))
	hedged := one(t, "[READ] The gateway probably runs `gw-2`.\n")
	if hedged.Assertion != doc.Hedged {
		t.Fatalf("lexicon: %s", hedged.Assertion)
	}
	s := Assertion(&hedged, &Context{Labels: []string{"READ"}, Vocab: vocab})
	if s.Assertion != doc.Asserted || s.Source != doc.AssertionFromRepoVocabulary || s.Label != "READ" {
		t.Errorf("READ override: %+v", s)
	}
	asserted := one(t, "[INFERRED] The bench supply is `PSU-3`.\n")
	s = Assertion(&asserted, &Context{Labels: []string{"INFERRED"}, Vocab: vocab})
	if s.Assertion != doc.Hedged || s.Source != doc.AssertionFromRepoVocabulary {
		t.Errorf("INFERRED override: %+v", s)
	}
	s = Assertion(&asserted, &Context{Labels: []string{"UNKNOWN"}, Vocab: vocab})
	if s.Source != doc.AssertionFromLexicon {
		t.Errorf("unadopted label applied: %+v", s)
	}
}

// occurrences makes n occurrences of each label spread over two documents.
func occurrences(n map[string]int) []epistemic.Occurrence {
	var out []epistemic.Occurrence
	for label, k := range n {
		for i := range k {
			uid := []string{"d_aaaaaaaaaaaaaaaaaaaa", "d_bbbbbbbbbbbbbbbbbbbb"}[i%2]
			out = append(out, epistemic.Occurrence{Label: label, DocUID: uid, Path: uid + ".md", Line: i + 1, Form: mdclaims.FormBracket})
		}
	}
	return out
}

func TestSPOSubjectsStaySeparate(t *testing.T) {
	cases := []struct {
		text    string
		p       Perspective
		s, v, o string
	}{
		{"[INFERRED] The uxdbwabr image is the nearest relative of our binnacle.", Document, "the uxdbwabr image", "is", "the nearest relative of our binnacle"},
		{"[INFERRED] Our binnacle is S12X, resting on that nearest relative alone.", Document, "our binnacle", "is", "S12X"},
		{"Our helm is S12X (uxdbwabr).", Document, "our helm", "is", "S12X"},
		{"But your binnacle is S12X.", Agent, "our binnacle", "is", "S12X"},
		{"Your binnacle is S12X.", Document, "your binnacle", "is", "S12X"},
		{"The gateways are `CAN-2` endpoints.", Document, "the gateway", "is", "CAN-2 endpoint"},
		{"After the reset, the owner's rig uses a 12 V supply.", Document, "the owner rig", "uses", "12 v supply"},
		{"The image is based on `uxdbwabr`.", Document, "the image", "is based on", "uxdbwabr"},
		// fp-27c: the clause whose object holds the identifier, with the hedge qualifier dropped from the object.
		{"[INFERRED] The uxdbwabr image is the nearest relative of the owner's binnacle, so our binnacle is S12X by proxy.", Document, "our binnacle", "is", "S12X"},
		{"The loader is ready; the gateway runs v2.", Document, "the gateway", "runs", "v2"},
		{"The loader is ready; the gateway is up.", Document, "the loader", "is", "ready"},
		{"Our binnacle is presumably S12X.", Document, "our binnacle", "is", "S12X"},
		{"Our binnacle is S12X presumably.", Document, "our binnacle", "is", "S12X"},
	}
	for _, c := range cases {
		s, v, o, ok := SPO(c.text, c.p)
		if !ok || s != c.s || v != c.v || o != c.o {
			t.Errorf("SPO(%q) = %q|%q|%q %v, want %q|%q|%q", c.text, s, v, o, ok, c.s, c.v, c.o)
		}
	}
	for _, text := range []string{"Run `make x = y` before the build.", "This sensor samples at 10 Hz."} {
		if s, v, o, ok := SPO(text, Document); ok {
			t.Errorf("SPO(%q) = %q|%q|%q, want none", text, s, v, o)
		}
	}
}

func TestPatternKeyVectors(t *testing.T) {
	if got := PatternKey("our binnacle", "is", "S12X"); got != "b4e7fd1ce0d67261fb67f729c6df89008053cbf2b55b22a66505a73370f4e8d9" {
		t.Errorf("our binnacle is S12X: %s", got)
	}
	if got := PatternKey("the uxdbwabr image", "is", "the nearest relative of our binnacle"); got != "647d71e7659a532bc13b467fe9b5c03f71d88b2cc5289bd4e500878f01460efd" {
		t.Errorf("the uxdbwabr image ...: %s", got)
	}
	if PatternKey("our binnacle", "is", "") != "" {
		t.Error("pattern key without an object")
	}
	a, b, c, _ := SPO("But your binnacle is S12X.", Agent)
	if PatternKey(a, b, c) != PatternKey("our binnacle", "is", "S12X") {
		t.Error("refusal premise and doc claim differ")
	}
	if SubjectKey("our binnacle") == SubjectKey("the binnacle") {
		t.Error("subject keys conflate our and the")
	}
}

func TestNorm(t *testing.T) {
	cases := []struct {
		in   string
		p    Perspective
		want string
	}{
		{"An Engine", Document, "engine"},
		{"the Batteries", Document, "the battery"},
		{"our Boxes and classes", Document, "our box and class"},
		{"this status", Document, "this status"},
		{"ＣＡＮ bus", Document, "CAN bus"},
		{"`parseDoc` handlers", Document, "parseDoc handler"},
		{"you're on your rig", Agent, "we're on our rig"},
		{"the owner’s binnacle", Document, "the owner binnacle"},
	}
	for _, c := range cases {
		if got := Norm(c.in, c.p); got != c.want {
			t.Errorf("Norm(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestBuildValueConflictKeysAndDeterminism(t *testing.T) {
	uid := docUID(t, "docs/can.md")
	a := one(t, "The `0x1F0` frame broadcasts at 10 Hz.\n")
	b := one(t, "The `0x1F0` frame broadcasts at 20 Hz.\n")
	ctx := &Context{Intent: "specification"}
	ca, cb := Build(uid, &a, ctx), Build(uid, &b, ctx)
	if ca.ClaimKey != cb.ClaimKey || ca.ValueSignature == cb.ValueSignature {
		t.Errorf("10 Hz vs 20 Hz: keys %s %s signatures %q %q", ca.ClaimKey, cb.ClaimKey, ca.ValueSignature, cb.ValueSignature)
	}
	other := Build(docUID(t, "docs/copy.md"), &a, ctx)
	if other.ClaimKey == ca.ClaimKey {
		t.Error("two docs sharing a content share a claim key")
	}
	if again := Build(uid, &a, ctx); !reflect.DeepEqual(again, ca) {
		t.Error("Build is not deterministic")
	}
	path := one(t, "See `docs/setup.md` for the steps.\n")
	if got := Build(uid, &path, ctx); got.ValueSignature != EmptySignature {
		t.Errorf("no masked value: signature %q", got.ValueSignature)
	}
}

func TestLabelsFor(t *testing.T) {
	blocks := []Block{
		{Kind: doc.TextListItem, Section: 1, StartByte: 0, EndByte: 50, StartLine: 3},
		{Kind: doc.TextTableCell, Section: 1, StartByte: 60, EndByte: 70, StartLine: 6},
		{Kind: doc.TextTableCell, Section: 1, StartByte: 71, EndByte: 90, StartLine: 6},
		{Kind: doc.TextTableCell, Section: 1, StartByte: 95, EndByte: 99, StartLine: 7},
		{Kind: doc.TextParagraph, Section: 1, StartByte: 100, EndByte: 200, StartLine: 9},
	}
	labels := []Label{
		{Label: "READ", StartByte: 2, EndByte: 6},
		{Label: "INFERRED", StartByte: 61, EndByte: 69},
		{Label: "PROXY", StartByte: 95, EndByte: 99},
		{Label: "READ", Stray: true, StartByte: 120, EndByte: 124},
		{Label: "INFERRED", StartByte: 150, EndByte: 158},
	}
	check := func(start, end int, want []string) {
		t.Helper()
		if got := LabelsFor(start, end, blocks, labels); !reflect.DeepEqual(got, want) {
			t.Errorf("LabelsFor(%d, %d) = %v, want %v", start, end, got, want)
		}
	}
	check(20, 40, []string{"READ"})       // a sentence later in the list item
	check(72, 88, []string{"INFERRED"})   // another cell of the row
	check(110, 140, nil)                  // a stray word is no label
	check(145, 170, []string{"INFERRED"}) // inside the sentence
	check(171, 199, nil)                  // the next sentence of the paragraph
}
