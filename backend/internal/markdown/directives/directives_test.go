package directives_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/directives"
	"plumb.app/backend/internal/markdown/doc"
)

// block builds a block from marked text: `code` segments are code spans. The
// block's Text is the plain text (no backticks); the source is the Markdown
// line "- " + marked, and every span maps one-to-one onto it.
func block(kind doc.TextBlockKind, marked string) doc.TextBlock {
	var text strings.Builder
	var spans []doc.TextSpan
	src := 2 // the "- " marker
	for i, p := range strings.Split(marked, "`") {
		k := doc.SpanText
		if i%2 == 1 {
			k = doc.SpanCode
			src++ // opening backtick
		}
		if p != "" {
			spans = append(spans, doc.TextSpan{
				TextStart: text.Len(), TextEnd: text.Len() + len(p), Kind: k,
				Source: doc.SourceRange{StartByte: src, EndByte: src + len(p), StartLine: 1, EndLine: 1, Col: src + 1},
			})
		}
		text.WriteString(p)
		src += len(p)
		if i%2 == 1 {
			src++ // closing backtick
		}
	}
	return doc.TextBlock{
		Kind: kind, SectionOrdinal: 1, Text: text.String(), Spans: spans,
		Range: doc.SourceRange{StartByte: 0, EndByte: src, StartLine: 1, EndLine: 1, Col: 1},
	}
}

func one(t *testing.T, marked string) doc.Directive {
	t.Helper()
	got := directives.Extract([]doc.TextBlock{block(doc.TextListItem, marked)})
	if len(got) != 1 {
		t.Fatalf("%q: got %d directives, want 1: %+v", marked, len(got), got)
	}
	return got[0]
}

func TestModalityAndSubject(t *testing.T) {
	cases := []struct {
		in       string
		modality doc.Modality
		subject  string
	}{
		{"Never add database migrations without asking first.", doc.ModalityMustNot, "database migrations"},
		{"Always use pnpm for installs.", doc.ModalityMust, "pnpm"},
		{"Do not edit the generated files in Sources/Gen.", doc.ModalityMustNot, "generated files"},
		{"Don't commit secrets.", doc.ModalityMustNot, "secrets"},
		{"Don’t commit secrets.", doc.ModalityMustNot, "secrets"},
		{"Use SwiftUI for new screens.", doc.ModalityShould, "swiftui"},
		{"Prefer value types over classes.", doc.ModalityPrefer, "value types"},
		{"Avoid the singleton pattern, it hides dependencies.", doc.ModalityAvoid, "singleton pattern"},
		{"Only use the public API of the engine.", doc.ModalityMust, "public api"},
		{"Only maintainers merge releases.", doc.ModalityMust, "maintainers merge releases"},
		{"You must run the linter before pushing.", doc.ModalityMust, "linter"},
		{"Please never try to edit lockfiles by hand.", doc.ModalityMustNot, "lockfiles"},
		{"Rule: never log tokens or passwords.", doc.ModalityMustNot, "tokens"},
		{"Tests should not touch the network.", doc.ModalityAvoid, "tests"},
		{"Global mutable state is banned.", doc.ModalityMustNot, "global mutable state"},
		{"Database migrations are required to be reversible.", doc.ModalityMust, "database migrations"},
		{"Public functions must have doc comments.", doc.ModalityMust, "public functions"},
		{"Commits should be small.", doc.ModalityShould, "commits"},
		{"The build must not use the network.", doc.ModalityMustNot, "build"},
		{"Never (ever) panic in library code.", doc.ModalityMustNot, ""},
	}
	for _, c := range cases {
		d := one(t, c.in)
		if d.Modality != c.modality || d.Subject != c.subject {
			t.Errorf("%q: modality %s subject %q, want %s %q", c.in, d.Modality, d.Subject, c.modality, c.subject)
		}
		if d.RuleID != directives.RuleID {
			t.Errorf("%q: rule %q", c.in, d.RuleID)
		}
	}
}

// TestConditionLabelIsDirective: agent instruction files key rules by condition ("When writing under data/: go
// through the shared writers"). The label says when, the body what to do: a directive although no cue word is in it.
func TestConditionLabelIsDirective(t *testing.T) {
	for _, in := range []string{
		"When writing anything under `store/`: go through the shared writers in `core/writers.py`.",
		"Before you commit: run the formatter on changed files.",
		"If a migration fails: restore the backup first.",
	} {
		d := one(t, in)
		if d.Modality != doc.ModalityShould || d.RuleID != directives.RuleID {
			t.Errorf("%q: modality %s rule %s, want should %s", in, d.Modality, d.RuleID, directives.RuleID)
		}
	}
	for _, s := range []string{
		"Note: the build is slow on cold caches.", // a label that is no condition
		"When in doubt: ask.",                     // a body of one word
		"The weather when it rains: wet and cold.",
	} {
		if got := directives.Extract([]doc.TextBlock{block(doc.TextListItem, s)}); len(got) != 0 {
			t.Errorf("%q: got %+v", s, got)
		}
	}
}

func TestNoDirective(t *testing.T) {
	for _, s := range []string{
		"This project is a markdown tool.",
		"Why do we always use pnpm?",
		"The weather is nice today.",
		"",
	} {
		if got := directives.Extract([]doc.TextBlock{block(doc.TextParagraph, s)}); len(got) != 0 {
			t.Errorf("%q: got %+v", s, got)
		}
	}
	heading := block(doc.TextHeading, "Never use npm")
	cell := block(doc.TextTableCell, "Never use npm")
	if got := directives.Extract([]doc.TextBlock{heading, cell}); len(got) != 0 {
		t.Errorf("heading and table cell must not yield directives: %+v", got)
	}
}

func TestMultipleSentencesAndAbbreviations(t *testing.T) {
	got := directives.Extract([]doc.TextBlock{block(doc.TextParagraph,
		"We build with SwiftPM. Never use e.g. CocoaPods. Always run `make test` before pushing! It is fast.")})
	var texts []string
	for _, d := range got {
		texts = append(texts, d.Text)
	}
	want := []string{"Never use e.g. CocoaPods.", "Always run make test before pushing!"}
	if diff := cmp.Diff(want, texts); diff != "" {
		t.Errorf("sentences (-want +got):\n%s", diff)
	}
}

func TestIsAbsolute(t *testing.T) {
	cases := map[string]bool{
		"Never commit secrets.":                           true,
		"Always sign commits.":                            true,
		"Never use npm for installs.":                     false,
		"Always run the linter when you touch Sources.":   false,
		"Never use Combine until 2027-01-01.":             false,
		"Never use the old API unless asked.":             false,
		"Never use this temporarily banned flag.":         false,
		"Do not commit secrets.":                          false,
		"Use pnpm.":                                       false,
		"Always keep the changelog up to date if needed.": false,
	}
	for in, want := range cases {
		if got := one(t, in).IsAbsolute; got != want {
			t.Errorf("%q: IsAbsolute = %v, want %v", in, got, want)
		}
	}
}

func TestSubjectTokens(t *testing.T) {
	d := one(t, "Never use npm or Yarn; run `pnpm install` and edit `Sources/App/main.swift` with SwiftUI and Combine, not Observation; also SQLite, not Postgres, and XCTest.")
	want := []doc.SubjectToken{
		{Kind: doc.SubjectPackageManager, Value: "npm"},
		{Kind: doc.SubjectPackageManager, Value: "yarn"},
		{Kind: doc.SubjectCommand, Value: "pnpm install"},
		{Kind: doc.SubjectPackageManager, Value: "pnpm"},
		{Kind: doc.SubjectPath, Value: "Sources/App/main.swift"},
		{Kind: doc.SubjectFramework, Value: "SwiftUI"},
		{Kind: doc.SubjectFramework, Value: "Combine"},
		{Kind: doc.SubjectFramework, Value: "Observation"},
		{Kind: doc.SubjectFramework, Value: "SQLite"},
		{Kind: doc.SubjectFramework, Value: "Postgres"},
		{Kind: doc.SubjectFramework, Value: "XCTest"},
	}
	if diff := cmp.Diff(want, d.SubjectTokens); diff != "" {
		t.Errorf("subject tokens (-want +got):\n%s", diff)
	}
	cats := map[string]string{}
	for _, tok := range d.SubjectTokens {
		cats[tok.Value] = directives.Category(tok)
	}
	for v, c := range map[string]string{
		"npm": directives.CategoryPackageManager, "Combine": directives.CategoryReactive,
		"Observation": directives.CategoryReactive, "SwiftUI": directives.CategoryUIFramework,
		"SQLite": directives.CategoryDatabase, "XCTest": directives.CategoryTestRunner,
		"pnpm install": directives.CategoryCommand, "Sources/App/main.swift": directives.CategoryPath,
	} {
		if cats[v] != c {
			t.Errorf("Category(%s) = %q, want %q", v, cats[v], c)
		}
	}
}

func TestSubjectTokensCaseAndWordLikeNames(t *testing.T) {
	// "combine" the verb is not lexicon hits; names in
	// code spans match in any case.
	all := directives.Extract([]doc.TextBlock{block(doc.TextListItem, "Always combine the results. Use `combine` here.")})
	if len(all) != 2 || len(all[0].SubjectTokens) != 0 || len(all[1].SubjectTokens) != 1 || all[1].SubjectTokens[0].Value != "Combine" {
		t.Errorf("code-span match: %+v", all)
	}
	if d := one(t, "Use the Swift Testing framework and Core Data."); len(d.SubjectTokens) != 2 {
		t.Errorf("multi-word names: %+v", d.SubjectTokens)
	}
	if d := one(t, "Never do that."); d.SubjectTokens == nil || d.Agents == nil {
		t.Errorf("slices must not be nil: %+v", d)
	}
}

func TestNormalisedTextAndKey(t *testing.T) {
	d := one(t, "Never   use  NPM here!")
	if d.NormalisedText != "never use npm here" {
		t.Errorf("NormalisedText = %q", d.NormalisedText)
	}
	if directives.Normalise(d.NormalisedText) != d.NormalisedText {
		t.Error("Normalise is not idempotent")
	}
	uid := core.CommittedDocUID("0123456789abcdef0123456789abcdef01234567", mustPath(t, "CLAUDE.md"))
	other := core.CommittedDocUID("0123456789abcdef0123456789abcdef01234567", mustPath(t, "AGENTS.md"))
	k := directives.Key(uid, d.NormalisedText)
	if len(k) != 64 {
		t.Errorf("key length %d", len(k))
	}
	if k != directives.Key(uid, "  Never use NPM here. ") {
		t.Error("Key must normalise its text")
	}
	if k == directives.Key(other, d.NormalisedText) {
		t.Error("different documents must give different keys")
	}
	if k == directives.Key(uid, "never use pnpm here") {
		t.Error("different texts must give different keys")
	}
}

func mustPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRange(t *testing.T) {
	b := block(doc.TextListItem, "We use Go. Never use `npm` here.")
	got := directives.Extract([]doc.TextBlock{b})
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	// source line: "- We use Go. Never use `npm` here."
	src := "- We use Go. Never use `npm` here."
	r := got[0].Range
	if src[r.StartByte:r.EndByte] != "We use Go." || r.StartLine != 1 || r.Col != 3 {
		t.Errorf("range 0 = %+v %q", r, src[r.StartByte:r.EndByte])
	}
	r = got[1].Range
	if src[r.StartByte:r.EndByte] != "Never use `npm` here." || r.Col != 14 {
		t.Errorf("range 1 = %+v %q", r, src[r.StartByte:r.EndByte])
	}
}

func TestDeterministic(t *testing.T) {
	blocks := []doc.TextBlock{
		block(doc.TextListItem, "Never use npm."), block(doc.TextParagraph, "Prefer SwiftUI over UIKit. Avoid Combine."),
	}
	first := directives.Extract(blocks)
	for range 20 {
		if diff := cmp.Diff(first, directives.Extract(blocks)); diff != "" {
			t.Fatalf("non-deterministic:\n%s", diff)
		}
	}
	if len(first) != 3 {
		t.Errorf("got %d directives", len(first))
	}
}
