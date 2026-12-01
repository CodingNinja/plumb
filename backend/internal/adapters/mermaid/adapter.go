// Package mermaid is the "mermaid" knowledge adapter for .mmd and .mermaid
// files (APP_DESIGN §10.4): node, participant and edge labels become
// symbol_mention links with a "diagram:" origin (decisions/m3a-13-diagram-mentions.md).
// The markdown adapter reuses markdown/mermaid for fenced mermaid blocks.
package mermaid

import (
	"context"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/mermaid"
	"plumb.app/backend/internal/markdown/text"
)

// Version is bumped whenever the Output for some Input can change. The label
// parser (markdown/mermaid) is embedded: a change to it bumps this too.
const Version = 1

// Adapter is the mermaid adapter. The zero value is ready to use.
type Adapter struct{}

var _ contract.Adapter = Adapter{}

// ID returns contract.Mermaid.
func (Adapter) ID() contract.ID { return contract.Mermaid }

// Version returns Version.
func (Adapter) Version() int { return Version }

// Match claims .mmd and .mermaid files with a mid-range score.
func (Adapter) Match(path core.RepoPath, _ contract.Sniff) (int, bool) {
	p := strings.ToLower(path.String())
	if strings.HasSuffix(p, ".mmd") || strings.HasSuffix(p, ".mermaid") {
		return 50, true
	}
	return 0, false
}

// Extract parses the diagram. A diagram kind it does not read gives a Content
// and no links, never an error.
func (Adapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	if err := ctx.Err(); err != nil {
		return contract.Output{}, err
	}
	n := text.Normalise(in.Bytes)
	var links []doc.Link
	if mentions := mermaid.Parse(n.Text); len(mentions) > 0 {
		links = mermaid.ToLinks(mentions, doc.NoSection, n.Map.Range)
	}
	title := path(in.Path)
	return contract.Output{
		Content: contract.Content{
			ByteSize:    len(in.Bytes),
			LineCount:   n.Map.LineCount(),
			WordCount:   len(strings.Fields(string(n.Text))),
			Title:       title,
			TitleSource: doc.TitleFromFilename,
			Encoding:    n.Encoding,
			LineEndings: n.LineEndings,
			ParseStatus: doc.ParseComplete,
			HasMermaid:  true,
		},
		Links:      links,
		Sections:   []contract.SectionRecord{},
		Symbols:    []contract.SymbolRecord{},
		Entities:   []contract.EntityRecord{},
		Claims:     []contract.ClaimCandidate{},
		Directives: []contract.DirectiveRecord{},
		Decisions:  []contract.DecisionRecord{},
		Ideas:      []contract.IdeaRecord{},
		Facts:      []contract.Fact{},
		Edges:      []contract.Edge{},
		Extractors: []contract.Ref{},
	}, nil
}

// path returns the file name without its directory or extension.
func path(p core.RepoPath) string {
	s := p.String()
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.LastIndexByte(s, '.'); i > 0 {
		s = s[:i]
	}
	return s
}
