package heuristic

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"plumb.app/backend/internal/source/contract"
)

type blockMode uint8

const (
	blkNone blockMode = iota // a statement: constants, fields, aliases
	blkOpt                   // a declaration with an optional body
	blkReq                   // a declaration that must have a brace body
)

type whereKind uint8

const (
	anywhere    whereKind = iota
	inTypeOnly            // only directly inside a class, struct, trait, ...
	outsideType           // only at file or namespace level
)

type blockStyle uint8

const (
	styleBrace  blockStyle = iota // blocks end at the matching "}"
	styleIndent                   // Python: blocks end where the indentation falls back
	styleEnd                      // Ruby and Lua: blocks end at the matching "end"
)

// hit is a rule's reading of one declaration line.
type hit struct {
	name, container string
	kind, inKind    contract.SymbolKind // inKind replaces kind directly inside a type
	scope           bool                // opens a container frame
	silent          bool                // a container that is not a symbol itself (namespace, impl, extension)
	typeLike        bool                // members of the container are methods and fields
	traitImpl       bool
	block           blockMode
	arrow           bool // must end in "=>": an arrow function
	from            int  // offset in the line where the signature scan starts
	atEnd           bool // Objective-C: the container ends at "@end"
	trailName       bool // C typedef: the name follows the closing brace
	splitName       bool // name is qualified ("A::b"): the last part is the symbol
}

// rule recognises one kind of declaration at the start of a line. Either re
// (with the optional groups name, cont, kw and from) or fn does the matching.
type rule struct {
	re                      *regexp.Regexp
	fn                      func(line string, inType bool) (hit, bool)
	kind, inKind            contract.SymbolKind
	kinds                   map[string]contract.SymbolKind // by the kw group
	scope, silent, typeLike bool
	block                   blockMode
	where                   whereKind
	arrow                   bool
	exclude                 map[string]bool // names that are keywords, not declarations
	atEnd, trailName        bool
	nameIdx, contIdx        int
	kwIdx, fromIdx          int
}

func (r *rule) match(line string, inType bool) (hit, bool) {
	if r.fn != nil {
		return r.fn(line, inType)
	}
	m := r.re.FindStringSubmatchIndex(line)
	if m == nil {
		return hit{}, false
	}
	h := hit{
		kind: r.kind, inKind: r.inKind, scope: r.scope, silent: r.silent, typeLike: r.typeLike,
		block: r.block, arrow: r.arrow, from: m[1], atEnd: r.atEnd, trailName: r.trailName,
	}
	group := func(i int) (string, int, bool) {
		if i < 0 || m[2*i] < 0 {
			return "", 0, false
		}
		return line[m[2*i]:m[2*i+1]], m[2*i], true
	}
	if s, _, ok := group(r.nameIdx); ok {
		h.name = s
		h.from = m[2*r.nameIdx+1]
	}
	if s, _, ok := group(r.contIdx); ok {
		h.container = s
	}
	if _, at, ok := group(r.fromIdx); ok {
		h.from = at
	}
	if kw, _, ok := group(r.kwIdx); ok {
		k, found := r.kinds[strings.Join(strings.Fields(kw), " ")]
		if !found {
			return hit{}, false
		}
		h.kind = k
	}
	if r.exclude[h.name] {
		return hit{}, false
	}
	return h, true
}

// decl describes a declaration for the exported and test predicates.
type decl struct {
	name, line string
	kind       contract.SymbolKind
	inType     bool
	typeKind   contract.SymbolKind // kind of the enclosing container
	traitImpl  bool
}

// before returns the part of the declaration line before the name: its modifiers.
func (d *decl) before() string {
	for from := 0; from < len(d.line); {
		i := strings.Index(d.line[from:], d.name)
		if i < 0 {
			break
		}
		i += from
		end := i + len(d.name)
		if (i == 0 || !isIdent(d.line[i-1])) && (end >= len(d.line) || !isIdent(d.line[end])) {
			return d.line[:i]
		}
		from = i + 1
	}
	return d.line
}

// has reports whether one of words is a whole word of the modifiers.
func (d *decl) has(words ...string) bool {
	for _, f := range strings.FieldsFunc(d.before(), func(r rune) bool { return !unicode.IsLetter(r) && r != '_' }) {
		if slices.Contains(words, f) {
			return true
		}
	}
	return false
}

// langSpec is everything the extractor knows about one language.
type langSpec struct {
	lex          lexSpec
	style        blockStyle
	rules        []rule
	eqBody       bool // "= expression" can be a body (Kotlin, Scala)
	newlineEnds  bool // a declaration may end at a line break
	plainDocs    bool // an adjacent plain comment documents the next symbol (Go, Ruby, Bash, Lua)
	attrPrefixes []string
	isTest       func(name, sig, attrs string, inType bool) bool
	exported     func(d *decl) *bool
}

const (
	idPat  = `[\p{L}_][\p{L}\p{N}_]*`
	idjPat = `[\p{L}_$][\p{L}\p{N}_$]*`
)

// rx compiles a pattern anchored at the start of the (indentation-trimmed) line.
// ID and IDJ stand for an identifier, the latter with "$".
func rx(p string) *regexp.Regexp {
	p = strings.ReplaceAll(p, "IDJ", idjPat)
	p = strings.ReplaceAll(p, "ID", idPat)
	return regexp.MustCompile(`^(?:` + p + `)`)
}

func keywords(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// prep fills the group indexes of the rules.
func prep(rules []rule) []rule {
	for i := range rules {
		r := &rules[i]
		r.nameIdx, r.contIdx, r.kwIdx, r.fromIdx = -1, -1, -1, -1
		if r.re != nil {
			r.nameIdx, r.contIdx = r.re.SubexpIndex("name"), r.re.SubexpIndex("cont")
			r.kwIdx, r.fromIdx = r.re.SubexpIndex("kw"), r.re.SubexpIndex("from")
		}
	}
	return rules
}

var specsOnce = sync.OnceValue(buildSpecs)

func loadSpecs() map[contract.Language]*langSpec { return specsOnce() }

func firstUpper(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

func buildSpecs() map[contract.Language]*langSpec {
	ts := tsSpec()
	c := cSpec(false)
	m := map[contract.Language]*langSpec{
		contract.Swift:      swiftSpec(),
		contract.TypeScript: ts,
		contract.TSX:        ts,
		contract.JavaScript: jsSpec(ts),
		contract.Python:     pythonSpec(),
		contract.Go:         goSpec(),
		contract.Rust:       rustSpec(),
		contract.C:          c,
		contract.CPP:        c,
		contract.ObjectiveC: cSpec(true),
		contract.Java:       javaSpec(),
		contract.Kotlin:     kotlinSpec(),
		contract.Ruby:       rubySpec(),
		contract.CSharp:     csharpSpec(),
		contract.PHP:        phpSpec(),
		contract.Bash:       bashSpec(),
		contract.Scala:      scalaSpec(),
		contract.Dart:       dartSpec(),
		contract.Lua:        luaSpec(),
	}
	for _, row := range contract.Languages() {
		if _, ok := m[row.Language]; !ok {
			panic("heuristic: no spec for language " + string(row.Language))
		}
	}
	return m
}

func cLikeLex() lexSpec {
	return lexSpec{
		lineComments: []string{"//"}, blockComments: [][2]string{{"/*", "*/"}},
		dq: true, sq: sqChar,
	}
}

// ---- Swift ----

const (
	swiftAttr = `(?:@[\w.]+(?:\([^)]*\))?\s+)*`
	swiftMods = `(?:(?:public|open|internal|fileprivate|private|package|final|static|class|override|mutating|nonmutating|convenience|required|lazy|dynamic|nonisolated|indirect|weak|unowned|optional|prefix|postfix|infix|distributed)(?:\([a-z]+\))?\s+)*`
)

func swiftSpec() *langSpec {
	lx := cLikeLex()
	lx.nest, lx.tripleDq, lx.sq = true, true, sqNone
	pre := swiftAttr + swiftMods
	return &langSpec{
		lex: lx, newlineEnds: true, attrPrefixes: []string{"@"},
		rules: prep([]rule{
			{re: rx(pre + `func\s+(?P<name>ID|[^\s\w(<]+)`), kind: contract.SymbolFunction, inKind: contract.SymbolMethod, block: blkOpt},
			{re: rx(pre + `(?P<name>init|deinit)\b[?!]?`), kind: contract.SymbolMethod, block: blkOpt},
			{re: rx(pre + `(?P<name>subscript)\s*[(<]`), kind: contract.SymbolMethod, block: blkOpt},
			{re: rx(pre + `(?:let|var)\s+(?P<name>ID)`), kind: contract.SymbolConst, inKind: contract.SymbolField},
			{
				re: rx(pre + `(?P<kw>class|struct|enum|protocol|actor)\s+(?P<name>ID)`), scope: true, typeLike: true, block: blkOpt,
				kinds: map[string]contract.SymbolKind{
					"class": contract.SymbolClass, "struct": contract.SymbolStruct, "enum": contract.SymbolEnum,
					"protocol": contract.SymbolProtocol, "actor": contract.SymbolClass,
				},
			},
			{re: rx(pre + `extension\s+(?P<name>ID(?:\.ID)*)`), scope: true, silent: true, typeLike: true, block: blkOpt},
			{re: rx(pre + `typealias\s+(?P<name>ID)`), kind: contract.SymbolType},
			{re: rx(pre + `macro\s+(?P<name>ID)`), kind: contract.SymbolMacro, block: blkOpt},
		}),
		isTest: func(name, sig, attrs string, inType bool) bool {
			return inType && strings.HasPrefix(name, "test") && strings.HasSuffix(sig, "()") || strings.Contains(attrs, "@Test")
		},
		exported: func(d *decl) *bool {
			if d.typeKind == contract.SymbolProtocol {
				return new(true)
			}
			return new(d.has("public", "open"))
		},
	}
}

// ---- TypeScript, TSX and JavaScript ----

func tsSpec() *langSpec {
	lx := cLikeLex()
	lx.sq, lx.backtick, lx.regex = sqString, 't', true
	const pre = `(?:export\s+)?(?:default\s+)?(?:declare\s+)?`
	const members = `(?:@IDJ(?:\.IDJ)*(?:\([^)]*\))?\s+)*(?:(?:public|private|protected|static|async|override|abstract|readonly|declare|get|set|accessor)\s+)*`
	notNames := keywords("if", "for", "while", "switch", "catch", "return", "function", "with", "new", "typeof", "else", "do", "await", "yield", "throw", "delete", "void", "in", "of")
	return &langSpec{
		lex: lx, newlineEnds: true, attrPrefixes: []string{"@"},
		rules: prep([]rule{
			{re: rx(pre + `(?:abstract\s+)?class\s+(?P<name>IDJ)`), kind: contract.SymbolClass, scope: true, typeLike: true, block: blkOpt},
			{re: rx(pre + `interface\s+(?P<name>IDJ)`), kind: contract.SymbolInterface, scope: true, typeLike: true, block: blkOpt},
			{re: rx(pre + `(?:const\s+)?enum\s+(?P<name>IDJ)`), kind: contract.SymbolEnum, block: blkOpt},
			{re: rx(pre + `(?:namespace|module)\s+(?P<name>IDJ(?:\.IDJ)*)`), scope: true, silent: true, block: blkOpt},
			{re: rx(pre + `type\s+(?P<name>IDJ)\s*[<=]`), kind: contract.SymbolType},
			{re: rx(pre + `(?:async\s+)?function\s*\*?\s*(?P<name>IDJ)`), kind: contract.SymbolFunction, block: blkOpt},
			{re: rx(pre + `(?:const|let|var)\s+(?P<name>IDJ)\s*(?::[^=]*)?=\s*(?P<from>)(?:async\s+)?function\b`), kind: contract.SymbolFunction, block: blkOpt},
			{re: rx(pre + `(?:const|let|var)\s+(?P<name>IDJ)\s*(?::[^=]*)?=\s*(?P<from>)(?:async\s+)?(?:\(|IDJ\s*=>)`), kind: contract.SymbolFunction, block: blkOpt, arrow: true},
			{re: rx(pre + `(?:const|let|var)\s+(?P<name>IDJ)`), kind: contract.SymbolConst},
			{re: rx(members + `\*?\s*(?P<name>#?IDJ|\[[^\]]+\])\s*[?!]?\s*(?:<[^>(]*>\s*)?\(`), kind: contract.SymbolMethod, block: blkOpt, where: inTypeOnly, exclude: notNames},
			{re: rx(members + `(?P<name>#?IDJ)\s*[?!]?\s*(?::|=|;)`), kind: contract.SymbolField, where: inTypeOnly, exclude: notNames},
		}),
		exported: func(d *decl) *bool {
			switch {
			case d.has("export"):
				return new(true)
			case d.inType:
				return new(!d.has("private", "protected") && !strings.HasPrefix(d.name, "#"))
			}
			return new(false)
		},
	}
}

// jsSpec is the TypeScript spec with unknown export status for names that are not exported:
// CommonJS files export through module.exports.
func jsSpec(ts *langSpec) *langSpec {
	js := *ts
	js.exported = func(d *decl) *bool {
		if p := ts.exported(d); p != nil && (*p || d.inType) {
			return p
		}
		return nil
	}
	return &js
}

// ---- Python ----

func pythonSpec() *langSpec {
	return &langSpec{
		lex: lexSpec{
			lineComments: []string{"#"}, dq: true, sq: sqString, tripleDq: true, tripleSq: true,
		},
		style: styleIndent, attrPrefixes: []string{"@"},
		rules: prep([]rule{
			{re: rx(`(?:async\s+)?def\s+(?P<name>ID)`), kind: contract.SymbolFunction, inKind: contract.SymbolMethod, block: blkOpt},
			{re: rx(`class\s+(?P<name>ID)`), kind: contract.SymbolClass, scope: true, typeLike: true, block: blkOpt},
			{re: rx(`(?P<name>[A-Z][A-Z0-9_]*)\s*(?::[^=]+)?=(?:[^=]|$)`), kind: contract.SymbolConst},
			{re: rx(`type\s+(?P<name>ID)\s*(?:\[[^\]]*\])?\s*=[^=]`), kind: contract.SymbolType},
		}),
		isTest: func(name, _, _ string, _ bool) bool { return strings.HasPrefix(name, "test_") },
		exported: func(d *decl) *bool {
			dunder := strings.HasPrefix(d.name, "__") && strings.HasSuffix(d.name, "__")
			return new(!strings.HasPrefix(d.name, "_") || dunder)
		},
	}
}

// ---- Go ----

var goKeywords = keywords("func", "type", "const", "var", "package", "import", "return", "if", "for", "switch", "case", "default", "struct", "interface")

func goSpec() *langSpec {
	lx := cLikeLex()
	lx.backtick = 'r'
	return &langSpec{
		lex: lx, newlineEnds: true, plainDocs: true,
		rules: prep([]rule{
			{re: rx(`func\s*\(\s*(?:ID\s+)?\*?\s*(?P<cont>ID)(?:\[[^\]]*\])?\s*\)\s*(?P<name>ID)`), kind: contract.SymbolMethod, block: blkOpt},
			{re: rx(`func\s+(?P<name>ID)\s*[(\[]`), kind: contract.SymbolFunction, block: blkOpt},
			{re: rx(`type\s+(?P<name>ID)(?:\[[^\]]*\])?\s+struct\b`), kind: contract.SymbolStruct, block: blkOpt},
			{re: rx(`type\s+(?P<name>ID)(?:\[[^\]]*\])?\s+interface\b`), kind: contract.SymbolInterface, block: blkOpt},
			{re: rx(`type\s+(?P<name>ID)\b[^(]`), kind: contract.SymbolType},
			{re: rx(`(?:const|var)\s+(?P<name>ID)`), kind: contract.SymbolConst},
		}),
		isTest: func(name, sig, _ string, _ bool) bool {
			for _, p := range []string{"Test", "Benchmark", "Fuzz"} {
				if rest, ok := strings.CutPrefix(name, p); ok {
					r, _ := utf8.DecodeRuneInString(rest)
					if rest != "" && unicode.IsLower(r) {
						continue
					}
					return strings.Contains(sig, "testing.")
				}
			}
			return false
		},
		exported: func(d *decl) *bool { return new(firstUpper(d.name)) },
	}
}

var (
	goGroupOpen = regexp.MustCompile(`^(type|const|var)\s*\(\s*$`)
	goEntry     = regexp.MustCompile(`^(` + idPat + `)(?:\[[^\]]*\])?\s*(=?)\s*(.*)$`)
)

// goGroup is an open "type ( ... )", "const ( ... )" or "var ( ... )" block.
type goGroup struct {
	kw  string
	end int
}

func (x *run) openGoGroup(a int, line string) (*goGroup, bool) {
	m := goGroupOpen.FindStringSubmatch(line)
	if m == nil {
		return nil, false
	}
	depth := 0
	end := len(x.lx.skel)
	for i := a + strings.IndexByte(line, '('); i < len(x.lx.skel); i++ {
		switch x.lx.skel[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 {
			end = i + 1
			break
		}
	}
	return &goGroup{kw: m[1], end: end}, true
}

// entry reads one line of the group as a declaration.
func (g *goGroup) entry(line string) (hit, bool) {
	m := goEntry.FindStringSubmatch(line)
	if len(m) == 0 || m[1] == "_" || goKeywords[m[1]] {
		return hit{}, false
	}
	h := hit{name: m[1], from: len(m[1]), kind: contract.SymbolConst}
	if g.kw == "type" {
		switch {
		case strings.HasPrefix(m[3], "struct"):
			h.kind, h.block = contract.SymbolStruct, blkOpt
		case strings.HasPrefix(m[3], "interface"):
			h.kind, h.block = contract.SymbolInterface, blkOpt
		default:
			h.kind = contract.SymbolType
		}
	}
	return h, true
}

// ---- Rust ----

func rustSpec() *langSpec {
	lx := cLikeLex()
	lx.nest, lx.rustRaw, lx.dqMulti = true, true, true
	const vis = `(?:pub(?:\s*\([^)]*\))?\s+)?`
	testAttr := regexp.MustCompile(`#\[(?:\w+::)*test\b`)
	return &langSpec{
		lex: lx, attrPrefixes: []string{"#[", "#!["},
		rules: prep([]rule{
			{re: rx(vis + `(?:default\s+)?(?:const\s+)?(?:async\s+)?(?:unsafe\s+)?(?:extern\s+(?:"[^"]*"\s+)?)?fn\s+(?P<name>ID)`), kind: contract.SymbolFunction, inKind: contract.SymbolMethod, block: blkOpt},
			{re: rx(vis + `(?:struct|union)\s+(?P<name>ID)`), kind: contract.SymbolStruct, block: blkOpt},
			{re: rx(vis + `enum\s+(?P<name>ID)`), kind: contract.SymbolEnum, block: blkOpt},
			{re: rx(vis + `(?:unsafe\s+)?(?:auto\s+)?trait\s+(?P<name>ID)`), kind: contract.SymbolInterface, scope: true, typeLike: true, block: blkOpt},
			{fn: rustImpl},
			{re: rx(vis + `mod\s+(?P<name>ID)\s*\{`), scope: true, silent: true, block: blkReq},
			{re: rx(`(?:unsafe\s+)?extern\s+"[^"]*"\s*\{`), scope: true, silent: true, block: blkReq},
			{re: rx(vis + `type\s+(?P<name>ID)`), kind: contract.SymbolType},
			{re: rx(vis + `(?:const|static)(?:\s+mut)?\s+(?P<name>ID)\s*:`), kind: contract.SymbolConst},
			{re: rx(`macro_rules!\s*(?P<name>ID)`), kind: contract.SymbolMacro, block: blkOpt},
		}),
		isTest: func(_, _, attrs string, _ bool) bool { return testAttr.MatchString(attrs) },
		exported: func(d *decl) *bool {
			switch {
			case d.typeKind == contract.SymbolInterface:
				return new(true)
			case d.traitImpl:
				return nil
			}
			return new(d.has("pub"))
		},
	}
}

// rustImpl reads "impl<T> Trait for Type<T> {" and "impl Type {" as an unnamed
// container named after the implementing type.
func rustImpl(line string, _ bool) (hit, bool) {
	s := strings.TrimPrefix(line, "unsafe ")
	rest, ok := strings.CutPrefix(s, "impl")
	if !ok || rest != "" && isIdent(rest[0]) {
		return hit{}, false
	}
	rest = strings.TrimLeft(rest, " \t")
	if strings.HasPrefix(rest, "<") {
		rest = rest[skipAngles(rest):]
	}
	rest = strings.TrimLeft(rest, "! \t")
	if i := strings.IndexByte(rest, '{'); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.Index(rest, " where "); i >= 0 {
		rest = rest[:i]
	}
	traitImpl := false
	depth := 0
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '<':
			depth++
		case '>':
			if i == 0 || rest[i-1] != '-' {
				depth--
			}
		case ' ':
			if depth == 0 && strings.HasPrefix(rest[i:], " for ") {
				rest, traitImpl = rest[i+len(" for "):], true
			}
		}
		if traitImpl {
			break
		}
	}
	return hit{name: rustTypeName(rest), scope: true, silent: true, typeLike: true, traitImpl: traitImpl, block: blkOpt, from: 4}, true
}

// skipAngles returns the offset after the "<...>" group at the start of s.
func skipAngles(s string) int {
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '<':
			depth++
		case '>':
			if i == 0 || s[i-1] != '-' {
				depth--
				if depth == 0 {
					return i + 1
				}
			}
		}
	}
	return len(s)
}

// rustTypeName returns the last segment of the first type path in s.
func rustTypeName(s string) string {
	i := 0
	for i < len(s) && (s[i] < 'A' || s[i] > 'Z') && (s[i] < 'a' || s[i] > 'z') && s[i] != '_' {
		i++
	}
	for {
		j := i
		for j < len(s) && isIdent(s[j]) {
			j++
		}
		w := s[i:j]
		if w == "dyn" || w == "mut" || w == "const" || w == "impl" {
			for j < len(s) && s[j] == ' ' {
				j++
			}
			i = j
			continue
		}
		if strings.HasPrefix(s[j:], "::") {
			i = j + 2
			continue
		}
		return w
	}
}

// ---- C, C++ and Objective-C ----

var cNotNames = keywords("if", "for", "while", "switch", "return", "sizeof", "catch", "else", "do", "case", "default", "defined",
	"alignof", "decltype", "typeof", "static_assert", "_Static_assert", "throw", "new", "delete", "using", "typedef", "goto",
	"co_return", "co_yield", "co_await", "__attribute__", "asm", "__asm__", "noexcept", "alignas", "namespace", "template",
	"requires", "else", "operator")

func cSpec(objc bool) *langSpec {
	lx := cLikeLex()
	lx.cppRaw = true
	rules := []rule{
		{re: rx(`#\s*define\s+(?P<name>ID)`), kind: contract.SymbolMacro},
		{re: rx(`(?:inline\s+)?namespace\s*(?P<name>ID(?:::ID)*)?\s*(?:\{|$)`), scope: true, silent: true, block: blkReq},
		{re: rx(`extern\s*"[^"]*"\s*(?:\{|$)`), scope: true, silent: true, block: blkReq},
		{re: rx(`typedef\s+(?P<kw>struct|union|enum)\b\s*(?P<name>ID)?`), kinds: map[string]contract.SymbolKind{"struct": contract.SymbolStruct, "union": contract.SymbolStruct, "enum": contract.SymbolEnum}, block: blkReq, trailName: true},
		{
			re:    rx(`(?:template\s*<[^>]*>\s*)?(?P<kw>struct|class|union)\s+` + cAttrs + `(?P<name>ID(?:::ID)*)\s*(?:final\b\s*)?(?::[^{;]*)?(?:\{|$)`),
			kinds: map[string]contract.SymbolKind{"struct": contract.SymbolStruct, "class": contract.SymbolClass, "union": contract.SymbolStruct}, scope: true, typeLike: true, block: blkReq,
		},
		{
			re:    rx(`(?:template\s*<[^>]*>\s*)?(?P<kw>enum(?:\s+(?:class|struct))?)\s+` + cAttrs + `(?P<name>ID(?:::ID)*)\s*(?::[^{;]*)?(?:\{|$)`),
			kinds: map[string]contract.SymbolKind{"enum": contract.SymbolEnum, "enum class": contract.SymbolEnum, "enum struct": contract.SymbolEnum}, block: blkReq,
		},
		{re: rx(`using\s+(?P<name>ID)\s*=`), kind: contract.SymbolType},
		{re: rx(`typedef\s+[^;{}()]*?\b(?P<name>ID)\s*(?:\[[^\]]*\]\s*)*;`), kind: contract.SymbolType},
		{re: rx(`(?:(?:static|extern|inline)\s+)*(?:constexpr|const)\s+[\w:<>*&\s]+?\b(?P<name>ID)\s*(?:\[[^\]]*\]\s*)?=`), kind: contract.SymbolConst},
		{fn: cFunction},
	}
	if objc {
		objcRules := []rule{
			{
				re: rx(`@(?P<kw>interface|protocol)\s+(?P<name>ID)\s*(?:[:(<{]|$)`), kinds: map[string]contract.SymbolKind{"interface": contract.SymbolClass, "protocol": contract.SymbolProtocol},
				scope: true, typeLike: true, atEnd: true, block: blkOpt,
			},
			{re: rx(`@implementation\s+(?P<name>ID)\s*(?:[:(<{]|$)`), scope: true, silent: true, typeLike: true, atEnd: true, block: blkOpt},
			{re: rx(`[-+]\s*\([^)]*\)\s*(?P<name>ID)`), kind: contract.SymbolMethod, block: blkOpt, where: inTypeOnly},
		}
		rules = append(objcRules, rules...)
	}
	return &langSpec{lex: lx, rules: prep(rules), exported: func(*decl) *bool { return nil }, attrPrefixes: []string{"[["}}
}

const cAttrs = `(?:(?:\[\[[^\]]*\]\]|__attribute__\s*\(\(.*?\)\)|alignas\s*\([^)]*\)|[A-Z][A-Z0-9_]+)\s+)*`

// stripAngles removes balanced "<...>" groups from s.
func stripAngles(s string) string {
	var b strings.Builder
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
				continue
			}
			b.WriteByte(s[i])
		default:
			if depth == 0 {
				b.WriteByte(s[i])
			}
		}
	}
	return b.String()
}

// cFunction reads a C or C++ function definition or prototype: an optional
// return type, a (qualified) name and a parameter list.
func cFunction(line string, inType bool) (hit, bool) {
	paren := strings.IndexByte(line, '(')
	if paren <= 0 || line[0] == '#' {
		return hit{}, false
	}
	head := strings.TrimRight(line[:paren], " \t")
	if next := strings.TrimLeft(line[paren+1:], " \t"); next != "" && strings.IndexByte("*&^(", next[0]) >= 0 && !strings.HasSuffix(head, "operator") {
		return hit{}, false // a function pointer or a parenthesised declarator, not a function
	}
	if strings.HasSuffix(head, "operator") && strings.HasPrefix(line[paren:], "()") {
		j := paren + 2
		for j < len(line) && line[j] == ' ' {
			j++
		}
		if j >= len(line) || line[j] != '(' {
			return hit{}, false
		}
		head += "()"
	}
	ns := len(head)
	if k := strings.LastIndex(head, "operator"); k >= 0 && (k == 0 || !isIdent(head[k-1])) && (k+8 == len(head) || !isIdent(head[k+8])) {
		ns = k
		for ns > 0 && (isIdent(head[ns-1]) || head[ns-1] == ':') {
			ns--
		}
	} else {
		for ns > 0 && (isIdent(head[ns-1]) || head[ns-1] == ':' || head[ns-1] == '~') {
			ns--
		}
	}
	name, prefix := head[ns:], strings.TrimSpace(head[:ns])
	last := name[strings.LastIndex(name, "::")+1:]
	last = strings.TrimLeft(last, ":~")
	if name == "" || last == "" || cNotNames[last] && !strings.HasPrefix(last, "operator") || !isIdent(last[0]) || last[0] >= '0' && last[0] <= '9' {
		return hit{}, false
	}
	stripped := stripAngles(prefix)
	for w := range strings.FieldsSeq(stripped) {
		if cNotNames[w] && w != "template" {
			return hit{}, false
		}
	}
	if strings.ContainsAny(stripped, "=().,\"?!") || strings.Contains(stripped, "->") || strings.Contains(stripped, "<<") || strings.Contains(stripped, ">>") {
		return hit{}, false
	}
	if strings.ContainsRune(strings.ReplaceAll(stripped, "::", ""), ':') {
		return hit{}, false
	}
	if prefix == "" && !inType && !strings.Contains(name, "::") {
		return hit{}, false
	}
	block := blkOpt
	if strings.ToUpper(last) == last && len(last) > 1 {
		block = blkReq
	}
	return hit{name: name, kind: contract.SymbolFunction, inKind: contract.SymbolMethod, block: block, from: len(head), splitName: true}, true
}

// ---- Java ----

const (
	javaAttr = `(?:@IDJ(?:\.IDJ)*(?:\([^)]*\))?\s+)*`
	javaMods = `(?:(?:public|protected|private|static|final|abstract|synchronized|native|strictfp|default|sealed|non-sealed|transient|volatile)\s+)*`
)

func javaSpec() *langSpec {
	lx := cLikeLex()
	lx.tripleDq = true
	pre := javaAttr + javaMods
	notNames := keywords("if", "for", "while", "switch", "return", "new", "catch", "synchronized", "throw", "else", "super", "this", "try", "do", "assert")
	return &langSpec{
		lex: lx, attrPrefixes: []string{"@"},
		rules: prep([]rule{
			{
				re: rx(pre + `(?P<kw>@interface|class|interface|enum|record)\s+(?P<name>ID)`), scope: true, typeLike: true, block: blkOpt,
				kinds: map[string]contract.SymbolKind{
					"@interface": contract.SymbolInterface, "class": contract.SymbolClass, "interface": contract.SymbolInterface,
					"enum": contract.SymbolEnum, "record": contract.SymbolClass,
				},
			},
			{re: rx(javaAttr + `(?:(?:public|private|protected)\s+)?static\s+final\s+[\w.<>\[\],?]+\s+(?P<name>ID)\s*[=;]`), kind: contract.SymbolConst, where: inTypeOnly},
			{re: rx(pre + `(?:<[^>]*>\s+)?(?:[\w.$<>\[\],?& ]+?\s+)?(?P<name>ID)\s*\(`), kind: contract.SymbolMethod, block: blkOpt, where: inTypeOnly, exclude: notNames},
		}),
		isTest: func(_, _, attrs string, _ bool) bool {
			return strings.Contains(attrs, "@Test") || strings.Contains(attrs, "@ParameterizedTest")
		},
		exported: func(d *decl) *bool {
			switch {
			case d.has("public"):
				return new(true)
			case d.typeKind == contract.SymbolInterface && !d.has("private"):
				return new(true)
			}
			return new(false)
		},
	}
}

// ---- Kotlin ----

const (
	kotlinAttr = `(?:@IDJ(?:\.IDJ)*(?:\([^)]*\))?\s+)*`
	kotlinMods = `(?:(?:public|private|protected|internal|open|final|abstract|override|suspend|inline|noinline|crossinline|operator|infix|tailrec|external|data|sealed|inner|enum|annotation|companion|const|lateinit|expect|actual|value)\s+)*`
)

func kotlinSpec() *langSpec {
	lx := cLikeLex()
	lx.nest, lx.tripleDq = true, true
	pre := kotlinAttr + kotlinMods
	vis := `(?:(?:public|private|protected|internal|open|final|abstract|sealed|data|inner|expect|actual)\s+)*`
	return &langSpec{
		lex: lx, newlineEnds: true, eqBody: true, attrPrefixes: []string{"@"},
		rules: prep([]rule{
			{re: rx(kotlinAttr + vis + `enum\s+class\s+(?P<name>ID)`), kind: contract.SymbolEnum, scope: true, typeLike: true, block: blkOpt},
			{
				re: rx(pre + `(?P<kw>class|interface|object)\s+(?P<name>ID)`), scope: true, typeLike: true, block: blkOpt,
				kinds: map[string]contract.SymbolKind{"class": contract.SymbolClass, "interface": contract.SymbolInterface, "object": contract.SymbolClass},
			},
			{re: rx(kotlinAttr + vis + `(?:fun\s+)?interface\s+(?P<name>ID)`), kind: contract.SymbolInterface, scope: true, typeLike: true, block: blkOpt},
			{re: rx(kotlinAttr + vis + `companion\s+object(?:\s+ID)?`), scope: true, silent: true, typeLike: true, block: blkOpt},
			{re: rx(pre + `fun\s+(?:<[^>]*>\s+)?(?:[\w.<>?,]+?\.)?(?P<name>ID)\s*\(`), kind: contract.SymbolFunction, inKind: contract.SymbolMethod, block: blkOpt},
			{re: rx(pre + `typealias\s+(?P<name>ID)`), kind: contract.SymbolType},
			{re: rx(pre + `(?:val|var)\s+(?:<[^>]*>\s+)?(?:[\w.<>?]+\.)?(?P<name>ID)`), kind: contract.SymbolConst, inKind: contract.SymbolField},
		}),
		isTest: func(_, _, attrs string, _ bool) bool { return strings.Contains(attrs, "@Test") },
		exported: func(d *decl) *bool {
			return new(!d.has("private", "protected", "internal"))
		},
	}
}

// ---- C# ----

const (
	csAttr = `(?:\[[^\]]*\]\s*)*`
	csMods = `(?:(?:public|private|protected|internal|static|virtual|override|abstract|sealed|async|partial|readonly|extern|unsafe|new|volatile|required|file)\s+)*`
)

var csTestAttr = regexp.MustCompile(`\[(?:Test|TestMethod|Fact|Theory|TestCase)\b`)

func csharpSpec() *langSpec {
	lx := cLikeLex()
	lx.csVerbatim, lx.tripleDq = true, true
	pre := csAttr + csMods
	notNames := keywords("if", "for", "foreach", "while", "switch", "using", "lock", "return", "new", "catch", "await", "throw", "else",
		"base", "this", "fixed", "nameof", "typeof", "sizeof", "checked", "unchecked", "when", "do", "yield")
	return &langSpec{
		lex: lx, attrPrefixes: []string{"["},
		rules: prep([]rule{
			{re: rx(`namespace\s+(?P<name>ID(?:\.ID)*)`), scope: true, silent: true, block: blkOpt},
			{
				re: rx(pre + `(?P<kw>class|struct|interface|enum|record(?:\s+(?:struct|class))?)\s+(?P<name>ID)`), scope: true, typeLike: true, block: blkOpt,
				kinds: map[string]contract.SymbolKind{
					"class": contract.SymbolClass, "struct": contract.SymbolStruct, "interface": contract.SymbolInterface,
					"enum": contract.SymbolEnum, "record": contract.SymbolClass, "record class": contract.SymbolClass, "record struct": contract.SymbolStruct,
				},
			},
			{re: rx(csAttr + csMods + `const\s+[\w.<>\[\],?]+\s+(?P<name>ID)\s*=`), kind: contract.SymbolConst},
			{re: rx(pre + `(?:[\w.<>\[\],?\s]+?\s+)?(?P<name>ID)\s*(?:<[^>]*>\s*)?\(`), kind: contract.SymbolMethod, block: blkOpt, where: inTypeOnly, exclude: notNames},
			{re: rx(pre + `[\w.<>\[\],?]+\s+(?P<name>ID)\s*(?:\{|=>)`), kind: contract.SymbolField, block: blkOpt, where: inTypeOnly},
			{re: rx(pre + `[\w.<>\[\],?]+\s+(?P<name>ID)\s*(?:=|;)`), kind: contract.SymbolField, where: inTypeOnly},
		}),
		isTest: func(_, _, attrs string, _ bool) bool { return csTestAttr.MatchString(attrs) },
		exported: func(d *decl) *bool {
			return new(d.has("public") || d.typeKind == contract.SymbolInterface)
		},
	}
}

// ---- PHP ----

func phpSpec() *langSpec {
	lx := cLikeLex()
	lx.lineComments = []string{"//", "#"}
	lx.hashNotAttr, lx.dqMulti, lx.sq, lx.sqMulti, lx.heredoc = true, true, sqString, true, 'p'
	const vis = `(?:(?:public|private|protected|static|final|abstract)\s+)*`
	return &langSpec{
		lex: lx, attrPrefixes: []string{"#["},
		rules: prep([]rule{
			{re: rx(`namespace\s+(?P<name>[\w\\]+)\s*\{`), scope: true, silent: true, block: blkReq},
			{
				re: rx(`(?:(?:abstract|final|readonly)\s+)*(?P<kw>class|interface|trait|enum)\s+(?P<name>ID)`), scope: true, typeLike: true, block: blkOpt,
				kinds: map[string]contract.SymbolKind{"class": contract.SymbolClass, "interface": contract.SymbolInterface, "trait": contract.SymbolClass, "enum": contract.SymbolEnum},
			},
			{re: rx(vis + `function\s+&?\s*(?P<name>ID)\s*\(`), kind: contract.SymbolFunction, inKind: contract.SymbolMethod, block: blkOpt},
			{re: rx(`(?:(?:public|private|protected|final)\s+)*const\s+(?:[\w?]+\s+)?(?P<name>ID)\s*=`), kind: contract.SymbolConst},
			{re: rx(`(?:public|private|protected|var)(?:\s+(?:static|readonly))*\s+(?:[\w\\?|]+\s+)?\$(?P<name>ID)`), kind: contract.SymbolField, where: inTypeOnly},
		}),
		isTest: func(name, _, _ string, inType bool) bool { return inType && strings.HasPrefix(name, "test") },
		exported: func(d *decl) *bool {
			return new(!d.has("private", "protected"))
		},
	}
}

// ---- Bash ----

func bashSpec() *langSpec {
	return &langSpec{
		lex: lexSpec{
			lineComments: []string{"#"}, hashAtWord: true, dq: true, dqMulti: true, sq: sqString, sqMulti: true,
			heredoc: 'b', escapeOutside: true,
		},
		newlineEnds: true, plainDocs: true,
		rules: prep([]rule{
			{re: rx(`function\s+(?P<name>[\w:.-]+)`), kind: contract.SymbolFunction, block: blkReq},
			{re: rx(`(?P<name>[A-Za-z_][\w:.-]*)\s*\(\s*\)`), kind: contract.SymbolFunction, block: blkReq},
			{re: rx(`(?:(?:readonly|export|declare\s+-[a-zA-Z]+)\s+)?(?P<name>[A-Z][A-Z0-9_]*)=`), kind: contract.SymbolConst},
		}),
		exported: func(*decl) *bool { return nil },
	}
}

// ---- Ruby ----

func rubySpec() *langSpec {
	return &langSpec{
		lex: lexSpec{
			lineComments: []string{"#"}, rubyBegin: true, dq: true, dqMulti: true, interp: true, sq: sqString, sqMulti: true, heredoc: 'r',
		},
		style: styleEnd, plainDocs: true,
		rules: prep([]rule{
			{re: rx(`class\s*<<\s*\w+`), scope: true, silent: true, typeLike: true, block: blkOpt},
			{re: rx(`class\s+(?P<name>[A-Z]\w*(?:::[A-Z]\w*)*)`), kind: contract.SymbolClass, scope: true, typeLike: true, block: blkOpt},
			{re: rx(`module\s+(?P<name>[A-Z]\w*(?:::[A-Z]\w*)*)`), kind: contract.SymbolType, scope: true, typeLike: true, block: blkOpt},
			{re: rx(`(?:(?:private|public|protected|module_function)\s+)?def\s+(?:(?:self|[A-Z]\w*)\.)?(?P<name>\w+[?!=]?|[^\s\w(]+)`), kind: contract.SymbolFunction, inKind: contract.SymbolMethod, block: blkOpt},
			{re: rx(`(?P<name>[A-Z][A-Z0-9_]*)\s*=[^=~]`), kind: contract.SymbolConst},
		}),
		exported: func(*decl) *bool { return nil },
	}
}

// ---- Lua ----

func luaSpec() *langSpec {
	return &langSpec{
		lex:   lexSpec{lineComments: []string{"--"}, luaLong: true, dq: true, sq: sqString},
		style: styleEnd, plainDocs: true,
		rules: prep([]rule{
			{re: rx(`(?:local\s+)?function\s+(?P<cont>ID(?:\.ID)*)[.:](?P<name>ID)\s*\(`), kind: contract.SymbolFunction, block: blkOpt},
			{re: rx(`(?:local\s+)?function\s+(?P<name>ID)\s*\(`), kind: contract.SymbolFunction, block: blkOpt},
		}),
		exported: func(d *decl) *bool { return new(!strings.HasPrefix(strings.TrimSpace(d.line), "local ")) },
	}
}

// ---- Scala ----

func scalaSpec() *langSpec {
	lx := cLikeLex()
	lx.nest, lx.tripleDq = true, true
	const pre = `(?:@IDJ(?:\([^)]*\))?\s+)*(?:(?:private|protected|override|final|sealed|abstract|implicit|lazy|case|inline|open|transparent|opaque)(?:\[\w+\])?\s+)*`
	return &langSpec{
		lex: lx, newlineEnds: true, eqBody: true, attrPrefixes: []string{"@"},
		rules: prep([]rule{
			{
				re: rx(pre + `(?P<kw>class|trait|object|enum)\s+(?P<name>ID)`), scope: true, typeLike: true, block: blkOpt,
				kinds: map[string]contract.SymbolKind{"class": contract.SymbolClass, "trait": contract.SymbolInterface, "object": contract.SymbolClass, "enum": contract.SymbolEnum},
			},
			{re: rx(pre + `def\s+(?P<name>ID|[^\s\w(\[]+)`), kind: contract.SymbolFunction, inKind: contract.SymbolMethod, block: blkOpt},
			{re: rx(pre + `(?:val|var)\s+(?P<name>ID)`), kind: contract.SymbolConst, inKind: contract.SymbolField},
			{re: rx(pre + `type\s+(?P<name>ID)`), kind: contract.SymbolType},
		}),
		exported: func(d *decl) *bool { return new(!d.has("private", "protected")) },
	}
}

// ---- Dart ----

func dartSpec() *langSpec {
	lx := cLikeLex()
	lx.nest, lx.tripleDq, lx.tripleSq, lx.sq = true, true, true, sqString
	notNames := keywords("if", "for", "while", "switch", "return", "new", "catch", "assert", "throw", "super", "this", "await", "yield", "else", "do", "try")
	return &langSpec{
		lex: lx, attrPrefixes: []string{"@"},
		rules: prep([]rule{
			{
				re: rx(`(?:(?:abstract|base|final|interface|sealed|mixin)\s+)*(?P<kw>class|mixin|enum|extension)\s+(?P<name>ID)`), scope: true, typeLike: true, block: blkOpt,
				kinds: map[string]contract.SymbolKind{"class": contract.SymbolClass, "mixin": contract.SymbolClass, "enum": contract.SymbolEnum, "extension": contract.SymbolClass},
			},
			{re: rx(`typedef\s+(?P<name>ID)`), kind: contract.SymbolType},
			{re: rx(`(?:const|final)\s+(?:[\w.<>?]+\s+)?(?P<name>ID)\s*=`), kind: contract.SymbolConst},
			{re: rx(`(?:(?:static|external|abstract)\s+)*(?:[\w.<>?]+\s+)?(?:get|set)\s+(?P<name>ID)`), kind: contract.SymbolMethod, block: blkOpt, where: inTypeOnly},
			{re: rx(`(?:(?:static|external|abstract|factory)\s+)*(?:[\w.<>?,\[\] ]+?\s+)?(?P<name>ID(?:\.ID)?)\s*(?:<[^>]*>\s*)?\(`), kind: contract.SymbolFunction, inKind: contract.SymbolMethod, block: blkOpt, exclude: notNames},
		}),
		exported: func(d *decl) *bool { return new(!strings.HasPrefix(d.name, "_")) },
	}
}
