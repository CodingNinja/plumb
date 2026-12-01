package directives

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"plumb.app/backend/internal/markdown/doc"
)

// Lexicon categories. Two subject tokens of the same category with different
// values (npm vs pnpm, Combine vs Observation, SQLite vs Postgres) are what
// instructions.conflict@1 compares (APP_DESIGN §10.8); Category returns it.
const (
	CategoryPackageManager = "package_manager"
	CategoryReactive       = "reactive"
	CategoryUIFramework    = "ui_framework"
	CategoryWebFramework   = "web_framework"
	CategoryServer         = "server_framework"
	CategoryTestRunner     = "test_runner"
	CategoryDatabase       = "database"
	CategoryCommand        = "command"
	CategoryPath           = "path"
)

// entry is one lexicon member: its canonical value, the spellings that match
// in prose (exact case; "ci" matches any case) and the doc kind it maps to.
// The doc.SubjectTokenKind enum has no test-runner or database kind, so those
// are "framework" tokens and Category tells them apart.
type entry struct {
	value    string
	category string
	kind     doc.SubjectTokenKind
	aliases  []string
	ci       bool
}

func pm(value string, aliases ...string) entry {
	return entry{value, CategoryPackageManager, doc.SubjectPackageManager, append([]string{value}, aliases...), true}
}

// fw is a framework or library whose name is a plain word or has a fixed
// spelling: matched case-sensitively in prose.
func fw(category, value string, aliases ...string) entry {
	return entry{value, category, doc.SubjectFramework, append([]string{value}, aliases...), false}
}

// fwCI is a framework with a distinctive spelling that matches in any case.
func fwCI(category, value string, aliases ...string) entry {
	return entry{value, category, doc.SubjectFramework, append([]string{value}, aliases...), true}
}

var lexicon = []entry{
	pm("npm"), pm("pnpm"), pm("yarn"), pm("bun"), pm("pip"), pm("pipenv"), pm("poetry"), pm("uv"),
	pm("cargo"), pm("composer"), pm("bundler"), pm("gradle"), pm("maven"), pm("cocoapods"), pm("carthage"),
	pm("nuget"), pm("swiftpm", "swift package manager"),

	fw(CategoryReactive, "Combine"), fw(CategoryReactive, "Observation"), fwCI(CategoryReactive, "RxSwift"),
	fwCI(CategoryReactive, "RxJS"),
	fwCI(CategoryUIFramework, "SwiftUI"), fwCI(CategoryUIFramework, "UIKit"), fwCI(CategoryUIFramework, "AppKit"),
	fw(CategoryWebFramework, "React"), fw(CategoryWebFramework, "Vue", "Vue.js"), fw(CategoryWebFramework, "Angular"),
	fw(CategoryWebFramework, "Svelte"), fw(CategoryWebFramework, "Next.js"), fwCI(CategoryWebFramework, "jQuery"),
	fw(CategoryWebFramework, "Tailwind"),
	fw(CategoryServer, "Express"), fw(CategoryServer, "Django"), fw(CategoryServer, "Flask"),
	fw(CategoryServer, "Rails", "Ruby on Rails"), fw(CategoryServer, "Spring"), fw(CategoryServer, "Vapor"),

	fwCI(CategoryTestRunner, "XCTest"), fw(CategoryTestRunner, "Swift Testing"), fw(CategoryTestRunner, "Jest", "jest"),
	fw(CategoryTestRunner, "Vitest", "vitest"), fw(CategoryTestRunner, "Mocha"), fwCI(CategoryTestRunner, "pytest"),
	fwCI(CategoryTestRunner, "JUnit"), fw(CategoryTestRunner, "RSpec"), fw(CategoryTestRunner, "Playwright"),
	fw(CategoryTestRunner, "Cypress"),

	fwCI(CategoryDatabase, "SQLite"), fwCI(CategoryDatabase, "Postgres", "PostgreSQL"), fwCI(CategoryDatabase, "MySQL"),
	fwCI(CategoryDatabase, "MariaDB"), fwCI(CategoryDatabase, "MongoDB"), fwCI(CategoryDatabase, "Redis"),
	fwCI(CategoryDatabase, "DynamoDB"), fw(CategoryDatabase, "SwiftData"), fw(CategoryDatabase, "Core Data", "CoreData"),
	fw(CategoryDatabase, "Realm"), fwCI(CategoryDatabase, "GRDB"),
}

// commandNames are the programs whose invocation in a code span is a command
// subject token ("make test", "pnpm install").
var commandNames = setOf(`make npm pnpm yarn bun npx swift xcodebuild xcrun cargo go git pytest docker just gh pip
	uv brew node python python3 ruby bundle rake gradle mvn tsc eslint prettier swiftlint swiftformat jest vitest
	sh bash zsh curl`)

var extRe = regexp.MustCompile(`\.[A-Za-z0-9]{1,6}$`)

// Category returns the lexicon category of a subject token ("package_manager",
// "reactive", "ui_framework", "test_runner", "database", "command", ...), or
// "" for a token the lexicon does not know.
func Category(t doc.SubjectToken) string {
	switch t.Kind {
	case doc.SubjectCommand:
		return CategoryCommand
	case doc.SubjectPath:
		return CategoryPath
	case doc.SubjectPackageManager, doc.SubjectFramework:
		for i := range lexicon {
			if lexicon[i].kind == t.Kind && lexicon[i].value == t.Value {
				return lexicon[i].category
			}
		}
	}
	return ""
}

// lexWord is a prose word or phrase of a sentence.
type lexWord struct {
	text   string
	pos    int
	inCode bool
}

// hit is a subject token with its position, for ordering.
type hit struct {
	pos int
	tok doc.SubjectToken
}

// subjectTokens returns the lexicon hits of a sentence of b: package
// managers, frameworks, test runners and databases by name in prose or code,
// and commands and paths from code spans. Ordered by first appearance, each
// (kind, value) once; never nil.
func subjectTokens(b *doc.TextBlock, sent span) []doc.SubjectToken {
	var hits []hit
	var code []span
	for _, sp := range b.Spans {
		if sp.Kind != doc.SpanCode || sp.TextEnd <= sent.start || sp.TextStart >= sent.end {
			continue
		}
		cs := span{max(sp.TextStart, sent.start), min(sp.TextEnd, sent.end)}
		code = append(code, cs)
		hits = append(hits, codeSpanHits(b.Text[cs.start:cs.end], cs.start)...)
	}
	for _, w := range lexWords(b.Text, sent, code) {
		if tok, ok := matchLexicon(w); ok {
			hits = append(hits, hit{w.pos, tok})
		}
	}
	slices.SortStableFunc(hits, func(a, c hit) int { return a.pos - c.pos })
	out := []doc.SubjectToken{}
	for _, h := range hits {
		if !slices.Contains(out, h.tok) {
			out = append(out, h.tok)
		}
	}
	return out
}

// codeSpanHits finds the command or path a code span names.
func codeSpanHits(s string, pos int) []hit {
	s = strings.TrimSpace(s)
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return nil
	}
	switch {
	case commandNames[fields[0]]:
		return []hit{{pos, doc.SubjectToken{Kind: doc.SubjectCommand, Value: strings.Join(fields, " ")}}}
	case len(fields) == 1 && (strings.Contains(s, "/") || extRe.MatchString(s)) && !strings.Contains(s, "://") && !strings.HasPrefix(s, "-"):
		return []hit{{pos, doc.SubjectToken{Kind: doc.SubjectPath, Value: s}}}
	}
	return nil
}

// lexWords returns the sentence's words and two-word phrases ("Core Data",
// "Swift Testing", "swift package manager"). Words are runs of letters,
// digits, '.', '+', '#' and '-' with edge punctuation trimmed.
func lexWords(text string, sent span, code []span) []lexWord {
	var words []lexWord
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		w := strings.Trim(text[start:end], ".-+#")
		if w != "" {
			pos := start + strings.Index(text[start:end], w)
			words = append(words, lexWord{w, pos, inSpans(code, pos)})
		}
		start = -1
	}
	for i, r := range text[sent.start:sent.end] {
		at := sent.start + i
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(".+#-", r) {
			if start < 0 {
				start = at
			}
			continue
		}
		flush(at)
	}
	flush(sent.end)
	n := len(words)
	for i := 0; i+1 < n; i++ {
		words = append(words, lexWord{words[i].text + " " + words[i+1].text, words[i].pos, words[i].inCode && words[i+1].inCode})
	}
	for i := 0; i+2 < n; i++ {
		words = append(words, lexWord{words[i].text + " " + words[i+1].text + " " + words[i+2].text, words[i].pos, false})
	}
	return words
}

func inSpans(spans []span, pos int) bool {
	for _, s := range spans {
		if pos >= s.start && pos < s.end {
			return true
		}
	}
	return false
}

// matchLexicon looks a word or phrase up: case-insensitively inside code
// spans and for "ci" entries, exactly otherwise.
func matchLexicon(w lexWord) (doc.SubjectToken, bool) {
	for i := range lexicon {
		e := &lexicon[i]
		for _, a := range e.aliases {
			if a == w.text || (e.ci || w.inCode) && strings.EqualFold(a, w.text) {
				return doc.SubjectToken{Kind: e.kind, Value: e.value}, true
			}
		}
	}
	return doc.SubjectToken{}, false
}
