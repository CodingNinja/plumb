// Package source is the "source" knowledge adapter (APP_DESIGN §10.4): code
// symbols with signature and body hashes for the files of the language table.
// The tree-sitter extractors of the 6 v1 families run when the backend is
// built with cgo; every other language, and every language in a CGO_ENABLED=0
// build, goes to the heuristic extractor and is labelled partial
// (decisions/m3a-21-source-extractor-choice.md). JSON, YAML and TOML are not
// in the language table: the config adapter owns them.
package source

import (
	"bytes"
	"context"
	"slices"
	"strings"

	"plumb.app/backend/internal/adapters/codecomments"
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/text"
	srccontract "plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/source/heuristic"
	"plumb.app/backend/internal/source/treesitter"
)

// Version is bumped whenever the Output for some Input can change. The
// sub-extractors (tree-sitter queries and grammars, the heuristic rules) are
// folded into it: a change to one of them bumps this too.
const Version = 1

// MatchScore is the Match score of a source file: above Markdown, below the
// tests adapter, which outranks it for test paths.
const MatchScore = 20

// Adapter is the source adapter. The zero value is ready to use.
type Adapter struct{}

var _ contract.Adapter = Adapter{}

// ID returns contract.Source.
func (Adapter) ID() contract.ID { return contract.Source }

// Version returns Version.
func (Adapter) Version() int { return Version }

// Embedded lists the sub-extractors folded into this adapter's version, for
// the registry's manifest golden. The tree-sitter extractors (cgo builds only)
// are not listed, so the manifest is the same in every build; each parse
// records the extractor that ran in SourceParse.Extractor and Output.Extractors.
func (Adapter) Embedded() []contract.Ref {
	ref, _ := contract.ParseRef(heuristic.ID)
	return append([]contract.Ref{ref}, codecomments.Refs()...)
}

// Match claims the files whose extension is in the language table.
func (Adapter) Match(path core.RepoPath, _ contract.Sniff) (int, bool) {
	if _, ok := srccontract.LanguageOf(path); ok {
		return MatchScore, true
	}
	return 0, false
}

// Extract reads one source file. A file over text.SourceOnlyThreshold, or of
// a language outside the table, gives a Content and no symbols. Malformed
// source never fails: the result is labelled partial.
func (Adapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	r, err := Read(ctx, in)
	return r.Output, err
}

// Result is a read source file: the Output and what a wrapping adapter (the
// tests adapter) needs to add records without parsing again.
type Result struct {
	Output contract.Output
	// Text is the normalised UTF-8 text (LF line ends, no BOM) the extractor
	// saw; Map converts offsets in it to ranges over the original bytes.
	Text     []byte
	Map      *text.OffsetMap
	Language srccontract.Language
	// Comments are the file's comments with ranges over the original bytes.
	Comments []srccontract.Comment
	// Parsed is false when no extractor ran (unknown language, source-only file).
	Parsed bool
}

// Read extracts in. Symbol ranges in Output are already over the original bytes.
func Read(ctx context.Context, in contract.Input) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	n := text.Normalise(in.Bytes)
	r := Result{Output: emptyOutput(in, n), Text: n.Text, Map: n.Map}
	lang, ok := srccontract.LanguageOf(in.Path)
	if !ok {
		return r, nil
	}
	r.Language = lang
	if len(in.Bytes) > text.SourceOnlyThreshold {
		r.Output.Content.ParseStatus = doc.ParseSourceOnly
		return r, nil
	}
	parse, err := Extractor(lang).Extract(ctx, lang, n.Text)
	if err != nil {
		return r, err
	}
	r.Parsed = true
	symbols := make([]contract.SymbolRecord, len(parse.Symbols))
	for i := range parse.Symbols {
		symbols[i] = parse.Symbols[i]
		symbols[i].Range = n.Map.Range(symbols[i].Range.StartByte, symbols[i].Range.EndByte)
	}
	r.Output.Symbols = symbols
	r.Output.SourceParse = &contract.SourceParse{
		Language:    lang,
		Extractor:   parse.Extractor,
		SymbolCount: len(symbols),
		Partial:     parse.Partial,
	}
	if ref, err := contract.ParseRef(parse.Extractor); err == nil {
		r.Output.Extractors = []contract.Ref{ref}
	}
	r.Comments = make([]srccontract.Comment, len(parse.Comments))
	for i := range parse.Comments {
		r.Comments[i] = parse.Comments[i]
		r.Comments[i].Range = n.Map.Range(r.Comments[i].Range.StartByte, r.Comments[i].Range.EndByte)
	}
	commentPass(in.Path, &r)
	return r, nil
}

// commentPass runs the code-comments rules: decision candidates and ideas go
// into the Output, and a doc comment fills the DocComment of the symbol it
// documents when the extractor left it empty.
func commentPass(path core.RepoPath, r *Result) {
	found := codecomments.Extract(path, r.Comments)
	r.Output.Decisions = append(r.Output.Decisions, found.Decisions...)
	r.Output.Ideas = append(r.Output.Ideas, found.Ideas...)
	rules := found.Rules()
	for _, d := range found.Docs {
		for i := range r.Output.Symbols {
			if s := &r.Output.Symbols[i]; s.QualifiedName == d.Symbol && s.DocComment == "" {
				s.DocComment = d.Text
				rules = append(rules, codecomments.RuleDocs)
				break
			}
		}
	}
	for _, id := range rules {
		if ref, err := contract.ParseRef(id); err == nil {
			r.Output.Extractors = append(r.Output.Extractors, ref)
		}
	}
	slices.SortFunc(r.Output.Extractors, contract.Ref.Compare)
	r.Output.Extractors = slices.Compact(r.Output.Extractors)
}

// Extractor returns the extractor for lang: the first tree-sitter extractor
// that supports it (none without cgo), otherwise the heuristic extractor.
func Extractor(lang srccontract.Language) srccontract.Extractor {
	for _, e := range treesitter.All() {
		if e.Supports(lang) {
			return e
		}
	}
	return heuristic.All()[0]
}

func emptyOutput(in contract.Input, n *text.Normalised) contract.Output {
	return contract.Output{
		Content: contract.Content{
			ByteSize:    len(in.Bytes),
			LineCount:   n.Map.LineCount(),
			WordCount:   len(bytes.Fields(n.Text)),
			Title:       title(in.Path),
			TitleSource: doc.TitleFromFilename,
			Encoding:    n.Encoding,
			LineEndings: n.LineEndings,
			ParseStatus: doc.ParseComplete,
		},
		Sections:    []contract.SectionRecord{},
		Links:       []contract.LinkRecord{},
		Symbols:     []contract.SymbolRecord{},
		Entities:    []contract.EntityRecord{},
		Claims:      []contract.ClaimCandidate{},
		Directives:  []contract.DirectiveRecord{},
		Decisions:   []contract.DecisionRecord{},
		Ideas:       []contract.IdeaRecord{},
		Facts:       []contract.Fact{},
		Edges:       []contract.Edge{},
		IntentHints: []contract.IntentHint{},
		Extractors:  []contract.Ref{},
	}
}

// title is the file name without its directory or extension.
func title(p core.RepoPath) string {
	s := p.Base()
	if i := strings.LastIndexByte(s, '.'); i > 0 {
		s = s[:i]
	}
	return s
}
