package tests

import (
	"regexp"
	"strings"
	"unicode"

	srccontract "plumb.app/backend/internal/source/contract"
)

// lineView is the normalised text split into lines with their start offsets.
type lineView struct {
	text   []byte
	starts []int
}

func newLineView(text []byte) lineView {
	starts := []int{0}
	for i, c := range text {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	return lineView{text: text, starts: starts}
}

func (v lineView) count() int { return len(v.starts) }

// line returns line n (1-based) without its terminator.
func (v lineView) line(n int) string {
	if n < 1 || n > len(v.starts) {
		return ""
	}
	end := len(v.text)
	if n < len(v.starts) {
		end = v.starts[n] - 1
	}
	return string(v.text[v.starts[n-1]:end])
}

// attributesAbove returns the declaration's first line and the attribute,
// annotation and comment lines directly above it (until a blank or other line),
// joined: where "@Test", "#[test]" or "[Fact]" live.
func (v lineView) attributesAbove(startLine int) string {
	var b strings.Builder
	b.WriteString(v.line(startLine))
	for n := startLine - 1; n >= 1 && n >= startLine-8; n-- {
		t := strings.TrimSpace(v.line(n))
		if !strings.HasPrefix(t, "@") && !strings.HasPrefix(t, "#[") && !strings.HasPrefix(t, "[") &&
			!strings.HasPrefix(t, "//") && !strings.HasPrefix(t, "#") {
			break
		}
		b.WriteByte('\n')
		b.WriteString(t)
	}
	return b.String()
}

var (
	goTestName     = regexp.MustCompile(`^(?:Test|Benchmark|Fuzz)(?:[\p{Lu}\p{N}_].*)?$`)
	pyTestName     = regexp.MustCompile(`^test_`)
	camelTestName  = regexp.MustCompile(`^test[\p{Lu}\p{N}_]`)
	rubyTestName   = regexp.MustCompile(`^test_`)
	rustTestAttr   = regexp.MustCompile(`#\[\s*(?:\w+::)*(?:test|rstest|test_case)\b`)
	javaTestAttr   = regexp.MustCompile(`@(?:Test|ParameterizedTest|RepeatedTest|TestFactory)\b`)
	swiftTestAttr  = regexp.MustCompile(`@Test\b`)
	csharpTestAttr = regexp.MustCompile(`\[\s*(?:Fact|Theory|Test|TestCase|TestMethod|DataTestMethod)\b`)
	phpTestAttr    = regexp.MustCompile(`#\[\s*Test\b|@test\b`)
)

// isTestSymbol reports whether an ordinary function or method of lang is a
// test (the test-function queries of the symbol-based languages).
func isTestSymbol(lang srccontract.Language, s *srccontract.Symbol, v lineView) bool {
	if s.Kind == srccontract.SymbolTest { // the heuristic extractor already marks the tests it recognises
		return true
	}
	if s.Kind != srccontract.SymbolFunction && s.Kind != srccontract.SymbolMethod {
		return false
	}
	name := s.Name
	attrs := func() string { return v.attributesAbove(s.Range.StartLine) }
	switch lang {
	case srccontract.Go:
		return s.Container == "" && goTestName.MatchString(name)
	case srccontract.Python:
		return pyTestName.MatchString(name) || (s.Container != "" && camelTestName.MatchString(name))
	case srccontract.Swift:
		return (s.Container != "" && camelTestName.MatchString(name)) || swiftTestAttr.MatchString(attrs())
	case srccontract.ObjectiveC:
		return camelTestName.MatchString(name)
	case srccontract.Rust:
		return rustTestAttr.MatchString(attrs())
	case srccontract.Java, srccontract.Kotlin, srccontract.Scala:
		return javaTestAttr.MatchString(attrs()) || (lang == srccontract.Java && camelTestName.MatchString(name) && s.Container != "")
	case srccontract.CSharp:
		return csharpTestAttr.MatchString(attrs())
	case srccontract.PHP:
		return (s.Container != "" && camelTestName.MatchString(name)) || phpTestAttr.MatchString(attrs())
	case srccontract.Ruby:
		return rubyTestName.MatchString(name)
	default:
		return false
	}
}

// testedByName is the tested-name candidate of an ordinary test function, or "".
func testedByName(lang srccontract.Language, s *srccontract.Symbol) string {
	name := s.Name
	switch lang {
	case srccontract.Go:
		rest := name
		for _, p := range []string{"Test", "Benchmark", "Fuzz"} {
			if strings.HasPrefix(rest, p) {
				rest = rest[len(p):]
				break
			}
		}
		if i := strings.IndexByte(rest, '_'); i >= 0 {
			rest = rest[:i]
		}
		return rest
	case srccontract.Python, srccontract.Ruby, srccontract.Rust:
		if rest, ok := strings.CutPrefix(name, "test_"); ok {
			return rest
		}
	default:
	}
	if s.Container != "" {
		container := s.Container
		if i := strings.LastIndexAny(container, ".:"); i >= 0 {
			container = container[i+1:]
		}
		if isTestContainer(container) {
			return stripTestMarker(container)
		}
	}
	if camelTestName.MatchString(name) {
		return strings.TrimLeft(name[4:], "_")
	}
	return ""
}

// callTest is a test written as a call or macro (describe/it, TEST_CASE),
// not as a declaration, found by scanning lines.
type callTest struct {
	title     string
	container string // the enclosing describe titles joined with " > "
	line      int
	col       int // 0-based byte column of the match start
	text      string
	// tested is the tested-name candidate of this test, or "".
	tested string
	// group marks a describe/context: it names a scope and is not a test itself.
	group bool
}

var (
	jsCall = regexp.MustCompile("^(\\s*)(describe|context|suite|it|test|specify|group)(?:\\.\\w+)*\\s*(?:\\.each\\s*(?:\\([^)]*\\)|`[^`]*`)\\s*)?\\(\\s*(?:'((?:\\\\.|[^'\\\\])*)'|\"((?:\\\\.|[^\"\\\\])*)\"|`([^`]*)`)")
	rbCall = regexp.MustCompile(`^(\s*)(?:RSpec\.)?(describe|context|it|specify|scenario|feature|example)\s*\(?\s*(?:'([^']*)'|"([^"]*)"|([A-Z][\w:]*))`)
	// Catch2/doctest, GoogleTest, Boost.Test macros.
	cStringMacro = regexp.MustCompile(`^(\s*)(TEST_CASE|SCENARIO|TEST_CASE_METHOD|TEMPLATE_TEST_CASE|DOCTEST_TEST_CASE)\s*\(\s*(?:\w+\s*,\s*)?"((?:\\.|[^"\\])*)"`)
	cSuiteMacro  = regexp.MustCompile(`^(\s*)(TEST|TEST_F|TEST_P|TYPED_TEST|TYPED_TEST_P|TEST_G|TEST_GROUP)\s*\(\s*(\w+)\s*,\s*(\w+)\s*\)`)
	cBoostMacro  = regexp.MustCompile(`^(\s*)BOOST_(?:AUTO_TEST_CASE|FIXTURE_TEST_CASE)\s*\(\s*(\w+)`)
	firstWord    = regexp.MustCompile(`^[A-Za-z_$][\w$]*(?:(?:\.|::)[A-Za-z_$][\w$]*)*`)
)

// scanCallTests finds the tests of lang that are calls or macros. nil for
// languages without such tests.
func scanCallTests(lang srccontract.Language, v lineView) []callTest {
	switch lang {
	case srccontract.TypeScript, srccontract.TSX, srccontract.JavaScript, srccontract.Dart:
		return scanScoped(v, func(line string) (indent, kind, title string, ok bool) {
			m := jsCall.FindStringSubmatch(line)
			if m == nil {
				return "", "", "", false
			}
			return m[1], m[2], firstNonEmpty(m[3], m[4], m[5]), true
		})
	case srccontract.Ruby:
		return scanScoped(v, func(line string) (indent, kind, title string, ok bool) {
			m := rbCall.FindStringSubmatch(line)
			if m == nil {
				return "", "", "", false
			}
			return m[1], m[2], firstNonEmpty(m[3], m[4], m[5]), true
		})
	case srccontract.C, srccontract.CPP, srccontract.ObjectiveC:
		return scanMacros(v)
	default:
		return nil
	}
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func isGroupKind(kind string) bool {
	switch kind {
	case "describe", "context", "suite", "group", "feature":
		return true
	}
	return false
}

// scanScoped scans describe/it style files. Scope is by indentation: a group
// line opens a scope that ends at the next line with the same or less indent.
func scanScoped(v lineView, match func(line string) (indent, kind, title string, ok bool)) []callTest {
	type scope struct {
		indent int
		title  string
	}
	var stack []scope
	var out []callTest
	for n := 1; n <= v.count(); n++ {
		line := v.line(n)
		indent, kind, title, ok := match(line)
		if !ok || title == "" {
			continue
		}
		width := len(strings.ReplaceAll(indent, "\t", "    "))
		for len(stack) > 0 && stack[len(stack)-1].indent >= width {
			stack = stack[:len(stack)-1]
		}
		titles := make([]string, len(stack))
		for i, sc := range stack {
			titles[i] = sc.title
		}
		ct := callTest{
			title: title, container: strings.Join(titles, " > "), line: n, col: len(indent),
			text: strings.TrimSpace(line), group: isGroupKind(kind),
		}
		if len(titles) > 0 {
			ct.tested = identifierPrefix(titles[0])
		} else if ct.group {
			ct.tested = identifierPrefix(title)
		}
		if ct.group {
			stack = append(stack, scope{width, title})
		}
		out = append(out, ct)
	}
	return out
}

func scanMacros(v lineView) []callTest {
	var out []callTest
	for n := 1; n <= v.count(); n++ {
		line := v.line(n)
		if m := cStringMacro.FindStringSubmatch(line); m != nil {
			out = append(out, callTest{title: m[3], line: n, col: len(m[1]), text: strings.TrimSpace(line), tested: identifierPrefix(m[3])})
		} else if m := cSuiteMacro.FindStringSubmatch(line); m != nil {
			if m[2] == "TEST_GROUP" {
				continue
			}
			out = append(out, callTest{title: m[3] + "." + m[4], line: n, col: len(m[1]), text: strings.TrimSpace(line), tested: stripTestMarker(m[3])})
		} else if m := cBoostMacro.FindStringSubmatch(line); m != nil {
			out = append(out, callTest{title: m[2], line: n, col: len(m[1]), text: strings.TrimSpace(line), tested: stripTestMarker(m[2])})
		}
	}
	return out
}

// identifierPrefix returns the code name a test title starts with:
// "computeTrim moves one step" -> "computeTrim", "TrimFilter" -> "TrimFilter".
// A title that is a single word is taken as written; in a longer title the
// first word counts only when it reads as code (camelCase, snake_case or
// qualified), so "Handles empty input" gives none.
func identifierPrefix(title string) string {
	title = strings.TrimSpace(title)
	w := firstWord.FindString(title)
	if w == "" {
		return ""
	}
	if w == title {
		return w
	}
	for i, r := range w {
		if i > 0 && unicode.IsUpper(r) || r == '_' || r == '.' || r == ':' || r == '$' {
			return w
		}
	}
	return ""
}
