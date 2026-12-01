// Package heuristic extracts code symbols and comments with regular
// expressions and line rules (APP_DESIGN §10.4). It is the extractor of the
// languages that have no tree-sitter grammar (Java, Kotlin, Ruby, C#, PHP,
// Bash, ...) and of the 6 v1 families when the backend is built without cgo.
// Its output is always labelled partial: it cannot see every declaration and
// may misread unusual layouts, but it never fails on malformed source.
//
// A small lexer first blanks comments and string contents, so braces, quotes
// and comment markers inside them cannot mislead the line rules. Each
// language then has an ordered rule list matched against the start of every
// line outside function bodies; blocks end at the matching brace, the
// indentation or the matching "end", and the body hash is set only when that
// end was found.
package heuristic

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"sort"
	"strings"

	"plumb.app/backend/internal/source/contract"
)

// ID is the source_parses.extractor value of this extractor's output.
const ID = "heuristic@1"

// MaxSourceBytes is the largest file the extractor reads (S10 bounded work).
// A larger file gets a Parse with no symbols or comments, marked Partial.
const MaxSourceBytes = 4 << 20

const cancelEvery = 512

// All returns the heuristic extractor, which supports every language of the
// source/contract table.
func All() []contract.Extractor { return []contract.Extractor{extractor{}} }

type extractor struct{}

// Supports reports whether lang is in the language table.
func (extractor) Supports(lang contract.Language) bool {
	_, ok := loadSpecs()[lang]
	return ok
}

// Extract returns lang's symbols and comments in source order. src is UTF-8.
func (extractor) Extract(ctx context.Context, lang contract.Language, src []byte) (contract.Parse, error) {
	sp, ok := loadSpecs()[lang]
	if !ok {
		return contract.Parse{}, fmt.Errorf("heuristic: unsupported language %q", lang)
	}
	out := contract.Parse{Language: lang, Extractor: ID, Symbols: []contract.Symbol{}, Comments: []contract.Comment{}, Partial: true}
	if err := ctx.Err(); err != nil {
		return contract.Parse{}, err
	}
	if len(src) > MaxSourceBytes {
		return out, nil
	}
	x := newRun(sp, lang, src)
	if err := x.walk(ctx); err != nil {
		return contract.Parse{}, err
	}
	out.Symbols, out.Comments = x.finish()
	return out, nil
}

// frame is an open container: a class body, namespace, impl block.
type frame struct {
	end       int
	qualified string
	typeLike  bool // members are methods and fields
	bodyDepth int  // brace depth of the members
	kind      contract.SymbolKind
	traitImpl bool
}

type entry struct {
	sym     contract.Symbol
	line    int // 0-based line of the declaration
	docFrom int // Python: where the body starts, or -1
	docTo   int
}

type run struct {
	sp        *langSpec
	lang      contract.Language
	src       []byte
	lx        lexed
	lines     lineIndex
	lineEnd   []int
	match     map[int]int
	openDepth map[int]int
	depthAt   []int
	cmts      []comment
	entries   []entry
	frames    []*frame
	skipTo    int
	seen      map[[2]string]bool
	budget    int // bytes of block scanning left; bounds the work on adversarial input
}

// spend uses n bytes of the scanning budget and reports whether any was left.
func (x *run) spend(n int) bool {
	x.budget -= n
	return x.budget >= 0
}

func newRun(sp *langSpec, lang contract.Language, src []byte) *run {
	x := &run{sp: sp, lang: lang, src: src, lx: lex(&sp.lex, src), lines: newLineIndex(src), seen: map[[2]string]bool{}, budget: 16*len(src) + 1<<20}
	n := x.lines.count()
	x.lineEnd = make([]int, n)
	for i := range n {
		end := len(src)
		if i+1 < n {
			end = x.lines.starts[i+1]
		}
		for end > x.lines.starts[i] && (src[end-1] == '\n' || src[end-1] == '\r') {
			end--
		}
		x.lineEnd[i] = end
	}
	x.cmts = mergeComments(src, x.lines, x.lx.comments)
	if sp.style == styleBrace {
		x.matchBraces()
	}
	return x
}

// matchBraces pairs braces and records the brace depth at each line start.
func (x *run) matchBraces() {
	x.match = map[int]int{}
	x.openDepth = map[int]int{}
	x.depthAt = make([]int, x.lines.count())
	var stack []int
	line := 0
	for i, c := range x.lx.skel {
		for line < len(x.depthAt) && x.lines.starts[line] <= i {
			x.depthAt[line] = len(stack)
			line++
		}
		switch c {
		case '{':
			stack = append(stack, i)
			x.openDepth[i] = len(stack)
		case '}':
			if n := len(stack); n > 0 {
				x.match[stack[n-1]] = i
				stack = stack[:n-1]
			}
		}
	}
	for ; line < len(x.depthAt); line++ {
		x.depthAt[line] = len(stack)
	}
}

func (x *run) top() *frame {
	if n := len(x.frames); n > 0 {
		return x.frames[n-1]
	}
	return nil
}

// walk matches the rules against every declaration line outside function bodies.
func (x *run) walk(ctx context.Context) error {
	var group *goGroup
	for li := range x.lines.count() {
		if li%cancelEvery == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		ls := x.lines.starts[li]
		if ls < x.skipTo {
			continue
		}
		for len(x.frames) > 0 && ls >= x.top().end {
			x.frames = x.frames[:len(x.frames)-1]
		}
		le := x.lineEnd[li]
		a := ls
		for a < le && (x.lx.skel[a] == ' ' || x.lx.skel[a] == '\t') {
			a++
		}
		if a >= le {
			continue
		}
		line := string(x.lx.skel[a:le])
		inType := x.top() != nil && x.top().typeLike
		if x.sp.style == styleBrace {
			want := 0
			if f := x.top(); f != nil {
				want = f.bodyDepth
			}
			if x.depthAt[li] != want {
				continue
			}
		}
		if x.lang == contract.Go {
			if group != nil && ls >= group.end {
				group = nil
			}
			if group != nil {
				if h, ok := group.entry(line); ok {
					x.emit(li, a, line, &h, inType)
				}
				continue
			}
			if g, ok := x.openGoGroup(a, line); ok {
				group = g
				continue
			}
		}
		for i := range x.sp.rules {
			r := &x.sp.rules[i]
			if r.where == inTypeOnly && !inType || r.where == outsideType && inType {
				continue
			}
			h, ok := r.match(line, inType)
			if ok && x.emit(li, a, line, &h, inType) {
				break
			}
		}
	}
	return nil
}

func join(parent, name string) string {
	switch {
	case parent == "":
		return name
	case name == "":
		return parent
	}
	return parent + "." + name
}

// emit turns a rule hit into a symbol and a container frame. It returns false
// when the declaration turns out not to be one (a required block is missing).
func (x *run) emit(li, a int, line string, h *hit, inType bool) bool {
	var e extent
	switch {
	case h.atEnd:
		e = x.atEndExtent(li, a)
	case x.sp.style == styleBrace:
		e = x.braceExtent(a, h)
	case x.sp.style == styleIndent:
		e = x.indentExtent(li, a, h)
	default:
		e = x.endExtent(li, a, h, line)
	}
	if !e.ok || e.end < a {
		return false
	}
	if h.trailName {
		if !e.hasBlock {
			return false
		}
		if n := x.wordAt(e.end); n != "" {
			h.name = n
		}
	}
	if h.name == "" && !h.silent {
		return false
	}
	var parent string
	if f := x.top(); f != nil {
		parent = f.qualified
	}
	container := parent
	if h.container != "" {
		container = join(parent, strings.ReplaceAll(h.container, "::", "."))
	}
	h.name = strings.ReplaceAll(h.name, "::", ".")
	name := h.name
	methodish := h.container != ""
	if i := strings.LastIndexByte(name, '.'); i >= 0 && h.splitName {
		container = join(container, name[:i])
		name = name[i+1:]
		methodish = true
	}
	qualified := join(container, name)
	kind := h.kind
	switch {
	case inType && h.inKind != "":
		kind = h.inKind
	case kind == contract.SymbolFunction && methodish:
		kind = contract.SymbolMethod
	}
	if !h.silent {
		x.addSymbol(li, a, line, &e, inType, name, qualified, container, kind)
	}
	if h.scope && e.scopeEnd > a {
		bodyDepth := 0
		switch {
		case x.sp.style == styleBrace && e.open >= 0:
			bodyDepth = x.openDepth[e.open]
		case x.sp.style == styleBrace:
			bodyDepth = x.depthAt[li]
		}
		x.frames = append(x.frames, &frame{end: e.scopeEnd, qualified: qualified, typeLike: h.typeLike, bodyDepth: bodyDepth, kind: kind, traitImpl: h.traitImpl})
		hdrEnd := e.sigEnd
		if e.open >= 0 {
			hdrEnd = e.open
		}
		x.skipTo = max(x.skipTo, x.nextLineStart(hdrEnd))
	} else {
		x.skipTo = max(x.skipTo, e.end)
	}
	return true
}

func (x *run) nextLineStart(at int) int {
	l := x.lines.line(at)
	if l >= x.lines.count() {
		return len(x.src)
	}
	return x.lines.starts[l]
}

// wordAt returns the identifier that follows offset at, after spaces and "*".
func (x *run) wordAt(at int) string {
	i := at
	for i < len(x.lx.skel) && (x.lx.skel[i] == ' ' || x.lx.skel[i] == '\t' || x.lx.skel[i] == '*') {
		i++
	}
	j := i
	for j < len(x.lx.skel) && isIdent(x.lx.skel[j]) {
		j++
	}
	return string(x.lx.skel[i:j])
}

// atEndExtent is the extent of an Objective-C @interface or @implementation: up to its @end.
func (x *run) atEndExtent(li, a int) extent {
	le := x.lineEnd[li]
	end := len(x.lx.skel)
	if k := strings.Index(string(x.lx.skel[a:]), "\n@end"); k >= 0 {
		end = a + k + len("\n@end")
	}
	return extent{ok: true, sigEnd: le, end: end, open: -1, bodyFrom: -1, bodyTo: -1, scopeEnd: end}
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func hashHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// signature normalises code[a:sigEnd]: whitespace collapsed and a trailing
// "{", ":", "=", "=>", ";" or "," removed.
func signature(code string) string {
	sig := collapse(code)
	for {
		t := strings.TrimSpace(sig)
		switch {
		case strings.HasSuffix(t, "=>"):
			t = t[:len(t)-2]
		case t != "" && strings.ContainsRune("{:=;,", rune(t[len(t)-1])):
			t = t[:len(t)-1]
		}
		if t == sig {
			return sig
		}
		sig = t
	}
}

func (x *run) addSymbol(li, a int, line string, e *extent, inType bool, name, qualified, container string, kind contract.SymbolKind) {
	sigEnd := min(max(e.sigEnd, a), len(x.lx.code))
	sig := signature(string(x.lx.code[a:sigEnd]))
	if sig == "" {
		sig = name
	}
	if e.end <= a {
		e.end = min(len(x.src), a+1)
	}
	var attrs string
	if x.sp.isTest != nil {
		attrs = x.attrText(li)
	}
	if (kind == contract.SymbolFunction || kind == contract.SymbolMethod) && x.sp.isTest != nil && x.sp.isTest(name, sig, attrs, inType) {
		kind = contract.SymbolTest
	}
	f := x.top()
	d := decl{name: name, line: line, kind: kind, inType: inType}
	if f != nil {
		d.typeKind, d.traitImpl = f.kind, f.traitImpl
	}
	s := contract.Symbol{
		Name: name, QualifiedName: qualified, Kind: kind, Container: container,
		Range:     x.lines.rangeOf(a, e.end),
		Signature: sig, SignatureHash: hashHex(sig),
		Exported: x.sp.exported(&d),
	}
	if e.bodyFrom >= 0 && e.bodyTo > e.bodyFrom && e.bodyTo <= len(x.src) {
		s.BodyHash = hashHex(collapse(string(x.src[e.bodyFrom:e.bodyTo])))
	}
	id := [2]string{qualified, s.SignatureHash}
	if x.seen[id] {
		return
	}
	x.seen[id] = true
	en := entry{sym: s, line: li, docFrom: -1}
	if x.sp.style == styleIndent && e.hasBlock {
		en.docFrom, en.docTo = e.sigEnd+1, e.end
	}
	x.entries = append(x.entries, en)
}

// attrStart returns the first line of the attribute lines directly above line li.
func (x *run) attrStart(li int) int {
	j := li
	for j > 0 {
		ls, le := x.lines.starts[j-1], x.lineEnd[j-1]
		t := strings.TrimSpace(string(x.lx.skel[ls:le]))
		if t == "" || !hasAnyPrefix(t, x.sp.attrPrefixes) {
			break
		}
		j--
	}
	return j
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// attrText is the attribute lines above line li, joined.
func (x *run) attrText(li int) string {
	first := x.attrStart(li)
	if first == li {
		return ""
	}
	return string(x.lx.skel[x.lines.starts[first]:x.lineEnd[li-1]])
}

// finish attaches doc comments and returns the symbols and comments in source order.
func (x *run) finish() ([]contract.Symbol, []contract.Comment) {
	cmts := x.cmts
	byEndLine := map[int]int{}
	for i := range cmts {
		c := &cmts[i]
		endLine := x.lines.line(max(c.end-1, c.start)) - 1
		if ownLine(x.src, c.start) && (c.end >= x.lineEnd[endLine] || strings.TrimSpace(string(x.lx.code[c.end:x.lineEnd[endLine]])) == "") {
			byEndLine[endLine] = i
		}
	}
	if x.sp.style == styleIndent {
		cmts = x.attachDocstrings(cmts)
	}
	syms := make([]contract.Symbol, 0, len(x.entries))
	for i := range x.entries {
		en := &x.entries[i]
		if x.sp.style != styleIndent {
			if ci, ok := byEndLine[x.attrStart(en.line)-1]; ok {
				c := &cmts[ci]
				plain := x.sp.plainDocs && (c.kind == contract.CommentLine || c.kind == contract.CommentBlock)
				if c.documents == "" && !innerDocStyles[c.style] && (c.kind == contract.CommentDoc || plain) {
					c.documents = en.sym.QualifiedName
					c.kind = contract.CommentDoc
					en.sym.DocComment = c.text
				}
			}
		}
		syms = append(syms, en.sym)
	}
	comments := make([]contract.Comment, len(cmts))
	for i := range cmts {
		c := &cmts[i]
		comments[i] = contract.Comment{Kind: c.kind, Text: c.text, Range: x.lines.rangeOf(c.start, c.end), Documents: c.documents}
	}
	return syms, comments
}

// attachDocstrings adds the Python docstrings of the module and of every
// class and function as doc comments, in source order.
func (x *run) attachDocstrings(cmts []comment) []comment {
	add := func(from, to int) (comment, bool) {
		sp, ok := x.docstringAfter(from, to)
		if !ok {
			return comment{}, false
		}
		raw := string(x.src[sp.start:sp.end])
		return comment{start: sp.start, end: sp.end, style: `"""`, kind: contract.CommentDoc, text: cleanDocstring(raw)}, true
	}
	if c, ok := add(0, len(x.src)); ok {
		cmts = append(cmts, c)
	}
	for i := range x.entries {
		en := &x.entries[i]
		if en.docFrom < 0 {
			continue
		}
		if c, ok := add(en.docFrom, en.docTo); ok {
			en.sym.DocComment = c.text
			c.documents = en.sym.QualifiedName
			cmts = append(cmts, c)
		}
	}
	slices.SortStableFunc(cmts, func(p, q comment) int { return cmp.Compare(p.start, q.start) })
	return cmts
}

// docstringAfter finds the string literal that is the first statement at or after from.
func (x *run) docstringAfter(from, to int) (span, bool) {
	skel := x.lx.skel
	i := from
	for i < to && (skel[i] == ' ' || skel[i] == '\t' || skel[i] == '\n' || skel[i] == '\r') {
		i++
	}
	for k := 0; k < 2 && i < to && strings.IndexByte("rRuUbBfF", skel[i]) >= 0; k++ {
		i++
	}
	n := sort.Search(len(x.lx.strs), func(k int) bool { return x.lx.strs[k].start >= i })
	if n >= len(x.lx.strs) || x.lx.strs[n].start != i || x.lx.strs[n].end > to {
		return span{}, false
	}
	sp := x.lx.strs[n]
	start := sp.start
	for start > from && strings.IndexByte("rRuUbBfF", skel[start-1]) >= 0 {
		start--
	}
	le := x.lineEndOf(max(sp.end-1, 0))
	if rest := strings.TrimSpace(string(skel[sp.end:max(le, sp.end)])); rest != "" && rest != ";" {
		return span{}, false
	}
	return span{start, sp.end}, true
}
