//go:build cgo

package treesitter

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"plumb.app/backend/internal/source/contract"
)

// cancelEvery is how many query matches or tree nodes are processed between
// context checks.
const cancelEvery = 512

// entry is one tags-query match: a symbol (kind set) or a scope that only
// names its members' container (an impl block, an extension, a namespace).
type entry struct {
	node     ts.Node
	nameNode ts.Node
	pattern  uint
	kind     contract.SymbolKind
	scope    captureRole // roleScopeType, roleScopeNamespace, or roleIgnore for a symbol
	name     string
	explicit string // the @container capture's text, or ""
	body     *ts.Node

	// Resolved by resolve, in source order (outer entries first).
	parent    *entry
	container string
	qualified string
	local     bool // nested in a function or method body: not a symbol
	exported  *bool
}

func (e *entry) isScope() bool { return e.scope != roleIgnore }

// isTypeContainer reports whether e's members are a type's members (so a
// function in it is a method).
func (e *entry) isTypeContainer() bool {
	if e.isScope() {
		return e.scope == roleScopeType
	}
	switch e.kind {
	case contract.SymbolClass, contract.SymbolStruct, contract.SymbolEnum, contract.SymbolProtocol,
		contract.SymbolInterface, contract.SymbolType:
		return true
	default:
		return false
	}
}

func (e *entry) isCallable() bool {
	return !e.isScope() && (e.kind == contract.SymbolFunction || e.kind == contract.SymbolMethod)
}

// extraction is the state of one Extract call.
type extraction struct {
	g     *grammar
	src   []byte
	root  *ts.Node
	lines lineIndex
}

func newExtraction(g *grammar, src []byte, root *ts.Node) *extraction {
	return &extraction{g: g, src: src, root: root, lines: newLineIndex(src)}
}

func (x *extraction) text(n *ts.Node) string { return string(x.src[n.StartByte():n.EndByte()]) }

// collect runs the tags query and resolves every match's container and
// qualified name. The result is in source order, outer entries first.
func (x *extraction) collect(ctx context.Context) ([]*entry, error) {
	qc := ts.NewQueryCursor()
	defer qc.Close()
	matches := qc.Matches(x.g.query, x.root, x.src)
	byID := make(map[uintptr]*entry)
	count := 0
	for m := matches.Next(); m != nil; m = matches.Next() {
		count++
		if count%cancelEvery == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		e := x.entryOf(m)
		if e == nil {
			continue
		}
		// One node matched by several patterns: the earliest pattern wins.
		if old, ok := byID[e.node.Id()]; ok && old.pattern <= e.pattern {
			continue
		}
		byID[e.node.Id()] = e
	}
	entries := slices.Collect(maps.Values(byID))
	slices.SortFunc(entries, func(a, b *entry) int {
		if c := cmp.Compare(a.node.StartByte(), b.node.StartByte()); c != 0 {
			return c
		}
		return cmp.Compare(b.node.EndByte(), a.node.EndByte())
	})
	x.resolve(entries, byID)
	return entries, nil
}

func (x *extraction) entryOf(m *ts.QueryMatch) *entry {
	e := &entry{pattern: m.PatternIndex}
	var haveNode, haveName bool
	for i := range m.Captures {
		c := &m.Captures[i]
		switch x.g.roles[c.Index] {
		case roleDefinition:
			e.node, e.kind, haveNode = c.Node, x.g.kinds[c.Index], true
		case roleScopeType, roleScopeNamespace:
			e.node, e.scope, haveNode = c.Node, x.g.roles[c.Index], true
		case roleName:
			if !haveName {
				e.nameNode, haveName = c.Node, true
			}
		case roleContainer:
			e.explicit = collapse(x.text(&c.Node))
		case roleBody:
			body := c.Node
			e.body = &body
		case roleIgnore:
		}
	}
	if !haveNode || !haveName {
		return nil
	}
	e.name = collapse(x.text(&e.nameNode))
	if e.name == "" {
		return nil
	}
	if x.g.spec.lang == contract.Rust && e.scope == roleScopeType && e.node.Kind() == "impl_item" {
		if tr := e.node.ChildByFieldName("trait"); tr != nil {
			// A trait impl names its members' container X::Trait, so two
			// impls on one type do not both define X::fmt.
			name := traitSpace.ReplaceAllString(collapse(x.text(tr)), "$1")
			// The path before the trait is dropped (fmt::Display -> Display).
			head, _, _ := strings.Cut(name, "<")
			if i := strings.LastIndex(head, "::"); i >= 0 {
				name = name[i+2:]
			}
			e.name += "::" + name
		}
	}
	return e
}

// traitSpace matches the spaces around <, > and , in a trait path, removed
// so names are stable across formatting.
var traitSpace = regexp.MustCompile(`\s*([<>,])\s*`)

// resolve sets each entry's parent, container, qualified name and locality,
// and turns functions whose container is a type into methods.
func (x *extraction) resolve(entries []*entry, byID map[uintptr]*entry) {
	sep := x.g.spec.sep
	namespaces := make(map[string]bool)
	for _, e := range entries {
		for p := e.node.Parent(); p != nil; p = p.Parent() {
			if a, ok := byID[p.Id()]; ok {
				e.parent = a
				break
			}
		}
		parts := []string{}
		typeContainer := false
		if a := e.parent; a != nil {
			e.local = a.local || a.isCallable()
			parts = append(parts, a.qualified)
			typeContainer = a.isTypeContainer()
		}
		if e.explicit != "" {
			parts = append(parts, e.explicit)
			typeContainer = true
		}
		name := e.name
		if sep == "::" {
			segments := splitQualified(name)
			if len(segments) > 1 {
				prefix := strings.Join(segments[:len(segments)-1], sep)
				name = segments[len(segments)-1]
				parts = append(parts, prefix)
				// An out-of-line member definition (Engine::apply); a function
				// defined into a namespace of this file (ns::f) stays a function.
				typeContainer = !namespaces[joinNonEmpty(sep, parts...)]
			}
		}
		e.name = name
		e.container = joinNonEmpty(sep, parts...)
		e.qualified = joinNonEmpty(sep, e.container, name)
		if e.kind == contract.SymbolFunction && typeContainer {
			e.kind = contract.SymbolMethod
		}
		if e.scope == roleScopeNamespace {
			namespaces[e.qualified] = true
		}
		e.exported = x.exported(e)
	}
}

// splitQualified splits a C++ or Rust qualified name on "::" outside
// template arguments.
func splitQualified(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '<':
			depth++
		case s[i] == '>' && depth > 0:
			depth--
		case depth == 0 && strings.HasPrefix(s[i:], "::"):
			out = append(out, strings.TrimSpace(s[start:i]))
			start = i + 2
			i++
		}
	}
	return append(out, strings.TrimSpace(s[start:]))
}

func joinNonEmpty(sep string, parts ...string) string {
	kept := parts[:0:0]
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

// collapse trims s and turns every run of whitespace into one space.
func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// signature returns e's normalised signature (the declaration up to its body,
// comments dropped, whitespace collapsed, a trailing "{", ":", "=", "=>", ";"
// or "," removed)
// and its body node, or nil when it has none.
func (x *extraction) signature(e *entry, comments []comment) (string, *ts.Node) {
	body := e.body
	if body == nil {
		body = e.node.ChildByFieldName("body")
	}
	start, end := e.node.StartByte(), e.node.EndByte()
	if body != nil && body.StartByte() > start {
		end = body.StartByte()
	} else {
		body = nil
	}
	sig := collapse(x.withoutComments(int(start), int(end), comments))
	for {
		trimmed := strings.TrimSpace(sig)
		switch {
		case strings.HasSuffix(trimmed, "=>"):
			trimmed = trimmed[:len(trimmed)-2]
		case trimmed != "" && strings.ContainsRune("{:=;,", rune(trimmed[len(trimmed)-1])):
			trimmed = trimmed[:len(trimmed)-1]
		}
		if trimmed == sig {
			return sig, body
		}
		sig = trimmed
	}
}

// withoutComments returns src[start:end] with the comments inside it removed.
func (x *extraction) withoutComments(start, end int, comments []comment) string {
	var b strings.Builder
	at := start
	i, _ := slices.BinarySearchFunc(comments, start, func(c comment, n int) int { return cmp.Compare(c.start, n) })
	for ; i < len(comments) && comments[i].start < end; i++ {
		b.Write(x.src[at:comments[i].start])
		b.WriteByte(' ')
		at = min(comments[i].end, end)
	}
	b.Write(x.src[at:end])
	return b.String()
}

func hashHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// symbol builds the record for e; doc is its doc comment text.
func (x *extraction) symbol(e *entry, doc string, comments []comment) contract.Symbol {
	sig, body := x.signature(e, comments)
	s := contract.Symbol{
		Name:          e.name,
		QualifiedName: e.qualified,
		Kind:          e.kind,
		Container:     e.container,
		Range:         x.lines.rangeOf(int(e.node.StartByte()), int(e.node.EndByte())),
		Signature:     sig,
		SignatureHash: hashHex(sig),
		DocComment:    doc,
		Exported:      e.exported,
	}
	if body != nil {
		s.BodyHash = hashHex(collapse(x.text(body)))
	}
	return s
}

// finish turns entries into symbols, attaches doc comments and returns both
// lists in source order.
func (x *extraction) finish(entries []*entry, comments []comment) ([]contract.Symbol, []contract.Comment) {
	byEnd := make(map[int]int, len(comments))
	byStart := make(map[int]int, len(comments))
	for i := range comments {
		byEnd[comments[i].end] = i
		byStart[comments[i].start] = i
	}
	symbols := []contract.Symbol{}
	seen := make(map[[2]string]bool)
	for _, e := range entries {
		if e.isScope() || e.local {
			continue
		}
		sym := x.symbol(e, "", comments)
		// Same qualified name and signature hash means the same §9.1.1 key
		// (alternative #ifdef macros, reassigned module variables): keep the
		// first occurrence only.
		id := [2]string{sym.QualifiedName, sym.SignatureHash}
		if seen[id] {
			continue
		}
		seen[id] = true
		if i, ok := x.docComment(e, byEnd, byStart, comments); ok {
			comments[i].documents = e.qualified
			comments[i].kind = contract.CommentDoc
			sym.DocComment = comments[i].text
		}
		symbols = append(symbols, sym)
	}
	out := make([]contract.Comment, len(comments))
	for i := range comments {
		c := &comments[i]
		out[i] = contract.Comment{Kind: c.kind, Text: c.text, Range: x.lines.rangeOf(c.start, c.end), Documents: c.documents}
	}
	return symbols, out
}
