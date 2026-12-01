//go:build cgo

package treesitter

import (
	"cmp"
	"context"
	"embed"
	"fmt"
	"slices"
	"strings"
	"sync"

	ts "github.com/tree-sitter/go-tree-sitter"

	"plumb.app/backend/internal/source/contract"
)

//go:embed highlight_queries
var highlightFiles embed.FS

// highlightQueryDirs lists, per language, the highlight_queries directories whose highlights.scm files are
// concatenated into one query: TypeScript and TSX extend JavaScript's, C++ extends C's.
var highlightQueryDirs = map[contract.Language][]string{
	contract.Swift:      {"swift"},
	contract.TypeScript: {"javascript", "typescript"},
	contract.TSX:        {"javascript", "typescript"},
	contract.JavaScript: {"javascript"},
	contract.Python:     {"python"},
	contract.Go:         {"go"},
	contract.Rust:       {"rust"},
	contract.C:          {"c"},
	contract.CPP:        {"c", "cpp"},
}

// captureKinds is the one capture-to-token table (decisions/m3a-15-capture-map.md). A capture name is looked
// up whole, then with trailing dot segments dropped (function.method falls back to function); a name with no
// row, or a row of TokenPlain, paints the node plain.
var captureKinds = map[string]contract.TokenKind{
	"keyword":            contract.TokenKeyword,
	"boolean":            contract.TokenKeyword,
	"constant.builtin":   contract.TokenKeyword,
	"attribute":          contract.TokenKeyword,
	"string":             contract.TokenString,
	"escape":             contract.TokenString,
	"character":          contract.TokenString,
	"number":             contract.TokenNumber,
	"comment":            contract.TokenComment,
	"type":               contract.TokenType,
	"constructor":        contract.TokenType,
	"function":           contract.TokenFunction,
	"constant.macro":     contract.TokenFunction,
	"property":           contract.TokenProperty,
	"variable.member":    contract.TokenProperty,
	"embedded":           contract.TokenPlain,
	"variable":           contract.TokenPlain,
	"operator":           contract.TokenPlain,
	"punctuation":        contract.TokenPlain,
	"delimiter":          contract.TokenPlain,
	"label":              contract.TokenPlain,
	"constant":           contract.TokenPlain,
	"spell":              contract.TokenPlain,
	"variable.builtin":   contract.TokenPlain,
	"variable.parameter": contract.TokenPlain,
}

func kindOfCapture(name string) contract.TokenKind {
	for name != "" {
		if k, ok := captureKinds[name]; ok {
			return k
		}
		i := strings.LastIndexByte(name, '.')
		if i < 0 {
			break
		}
		name = name[:i]
	}
	return contract.TokenPlain
}

// highlightQuery is a compiled highlights query with its per-capture token kinds.
type highlightQuery struct {
	query *ts.Query
	kinds []contract.TokenKind
	err   error
}

var highlightQueries sync.Map // contract.Language -> *sync.Once-guarded entry

type lazyHighlightQuery struct {
	once sync.Once
	hq   highlightQuery
}

func loadHighlightQuery(g *grammar) *highlightQuery {
	v, _ := highlightQueries.LoadOrStore(g.spec.lang, &lazyHighlightQuery{})
	l := v.(*lazyHighlightQuery)
	l.once.Do(func() {
		var src strings.Builder
		for _, dir := range highlightQueryDirs[g.spec.lang] {
			b, err := highlightFiles.ReadFile("highlight_queries/" + dir + "/highlights.scm")
			if err != nil {
				l.hq.err = fmt.Errorf("treesitter: %s highlights query: %w", g.spec.lang, err)
				return
			}
			src.Write(b)
			src.WriteByte('\n')
		}
		q, qerr := ts.NewQuery(g.language, src.String())
		if qerr != nil {
			l.hq.err = fmt.Errorf("treesitter: %s highlights query: %w", g.spec.lang, *qerr)
			return
		}
		l.hq.query = q
		for _, name := range q.CaptureNames() {
			l.hq.kinds = append(l.hq.kinds, kindOfCapture(name))
		}
	})
	return &l.hq
}

// Highlighter returns the tree-sitter highlighter for the 6 v1 families.
func Highlighter() contract.Highlighter { return highlighter{} }

type highlighter struct{}

// Supports reports whether lang has a grammar.
func (highlighter) Supports(lang contract.Language) bool { return lang.HasGrammar() }

// Highlight returns tokens that tile src in byte order with no gaps or overlaps (plain tokens fill the
// spaces), merging adjacent runs of one kind. A language with no grammar, an empty src or a src over
// MaxSourceBytes is one plain run (none for empty src).
func (highlighter) Highlight(ctx context.Context, lang contract.Language, src []byte) ([]contract.Token, error) {
	if len(src) == 0 {
		return []contract.Token{}, nil
	}
	plain := []contract.Token{{Kind: contract.TokenPlain, StartByte: 0, EndByte: len(src)}}
	if !lang.HasGrammar() || len(src) > MaxSourceBytes {
		return plain, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reg := loadRegistry()
	if reg.err != nil {
		return nil, reg.err
	}
	g := reg.grammars[lang]
	hq := loadHighlightQuery(g)
	if hq.err != nil {
		return nil, hq.err
	}
	pp, err := g.parsers.get()
	if err != nil {
		return nil, fmt.Errorf("treesitter: %s parser: %w", lang, err)
	}
	defer g.parsers.put(pp)
	tree := pp.parse(ctx, src)
	if tree == nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("treesitter: %s parse failed", lang)
	}
	defer tree.Close()
	return paint(ctx, hq, tree.RootNode(), src)
}

type capture struct {
	start, end int
	pattern    uint
	kind       contract.TokenKind
}

func isPlain(k contract.TokenKind) int {
	if k == contract.TokenPlain {
		return 1
	}
	return 0
}

// paint resolves the query's captures into one kind per byte: the narrowest capture wins, and among captures of
// one range a non-plain kind beats plain, then the earliest pattern wins.
func paint(ctx context.Context, hq *highlightQuery, root *ts.Node, src []byte) ([]contract.Token, error) {
	qc := ts.NewQueryCursor()
	defer qc.Close()
	var caps []capture
	matches := qc.Matches(hq.query, root, src)
	for m := matches.Next(); m != nil; m = matches.Next() {
		if len(caps)%cancelEvery == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		for i := range m.Captures {
			c := &m.Captures[i]
			s, e := int(c.Node.StartByte()), int(c.Node.EndByte())
			if e > s {
				caps = append(caps, capture{s, e, m.PatternIndex, hq.kinds[c.Index]})
			}
		}
	}
	// Widest first, so narrower captures paint over them; within a range the earliest pattern paints last.
	slices.SortFunc(caps, func(a, b capture) int {
		if c := cmp.Compare(b.end-b.start, a.end-a.start); c != 0 {
			return c
		}
		// Upstream files disagree on pattern order (a catch-all @variable comes first in JavaScript, last in
		// Go), so a plain-mapped capture never beats another kind on the same range.
		if c := cmp.Compare(isPlain(b.kind), isPlain(a.kind)); c != 0 {
			return c
		}
		return cmp.Compare(b.pattern, a.pattern)
	})
	kinds := make([]uint8, len(src))
	order := contract.TokenKinds()
	index := make(map[contract.TokenKind]uint8, len(order))
	for i, k := range order {
		index[k] = uint8(i)
	}
	plain := index[contract.TokenPlain]
	for i := range kinds {
		kinds[i] = plain
	}
	for _, c := range caps {
		v := index[c.kind]
		for i := c.start; i < c.end; i++ {
			kinds[i] = v
		}
	}
	var out []contract.Token
	for i := 0; i < len(kinds); {
		j := i + 1
		for j < len(kinds) && kinds[j] == kinds[i] {
			j++
		}
		out = append(out, contract.Token{Kind: order[kinds[i]], StartByte: i, EndByte: j})
		i = j
	}
	return out, nil
}
