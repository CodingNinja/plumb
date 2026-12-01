//go:build cgo

// Package treesitter extracts code symbols and comments with the tree-sitter
// grammars of the 6 v1 families (APP_DESIGN §10.4, AM1 §4.2, V55). The
// grammars are C, so the extractors exist only in cgo builds; without cgo All
// returns none and the source adapter uses the heuristic extractor.
//
// Symbols come from one tags query per grammar (queries/<dir>/tags.scm, see
// queries/README.md); qualified names, containers, signatures, hashes, doc
// comments and exported flags are derived from the tree around each match.
// Parsers, trees and query cursors are C memory: every one is closed here.
package treesitter

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/source/contract"
)

// MaxSourceBytes is the largest file the extractors parse (S10 bounded work).
// A larger file gets a Parse with no symbols or comments, marked Partial.
const MaxSourceBytes = 4 << 20

// All returns one extractor per v1 family, in contract.Families order.
func All() []contract.Extractor {
	out := make([]contract.Extractor, 0, len(contract.Families()))
	for _, f := range contract.Families() {
		out = append(out, &extractor{family: f})
	}
	return out
}

// extractor handles the languages of one family. It is stateless; the
// grammars and parser pools are shared through the registry.
type extractor struct {
	family contract.Family
}

// Supports reports whether lang belongs to this extractor's family.
func (e *extractor) Supports(lang contract.Language) bool {
	return lang.Family() == e.family && lang.HasGrammar()
}

// Extract parses src as lang and returns its symbols and comments in source order.
func (e *extractor) Extract(ctx context.Context, lang contract.Language, src []byte) (contract.Parse, error) {
	if !e.Supports(lang) {
		return contract.Parse{}, fmt.Errorf("treesitter: the %s extractor does not support %q", e.family, lang)
	}
	reg := loadRegistry()
	if reg.err != nil {
		return contract.Parse{}, reg.err
	}
	g := reg.grammars[lang]
	out := contract.Parse{Language: lang, Extractor: g.id, Symbols: []contract.Symbol{}, Comments: []contract.Comment{}}
	if err := ctx.Err(); err != nil {
		return contract.Parse{}, err
	}
	if len(src) > MaxSourceBytes {
		out.Partial = true
		return out, nil
	}
	pp, err := g.parsers.get()
	if err != nil {
		return contract.Parse{}, fmt.Errorf("treesitter: %s parser: %w", lang, err)
	}
	defer g.parsers.put(pp)
	tree := pp.parse(ctx, src)
	if tree == nil {
		if err := ctx.Err(); err != nil {
			return contract.Parse{}, err
		}
		return contract.Parse{}, fmt.Errorf("treesitter: %s parse failed", lang)
	}
	defer tree.Close()
	root := tree.RootNode()
	x := newExtraction(g, src, root)
	entries, err := x.collect(ctx)
	if err != nil {
		return contract.Parse{}, err
	}
	comments, err := x.comments(ctx)
	if err != nil {
		return contract.Parse{}, err
	}
	out.Symbols, out.Comments = x.finish(entries, comments)
	out.Partial = root.HasError()
	return out, nil
}
