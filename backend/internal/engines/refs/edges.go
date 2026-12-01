package refs

import (
	"cmp"
	"encoding/json/jsontext"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// The link_resolutions.status values that produce an edge. Every other status (missing, ambiguous, case
// mismatch, outside the repository, ignored, external, missing anchor) produces none: integrity reports them.
const (
	StatusOK              = "ok"
	StatusOKNotCheckedOut = "ok_not_checked_out"
)

// The links.kind values the engine tells apart. Every other kind that resolves (inline, reference, autolink,
// image, wikilink, html, import) is an explicit link; url and command mentions never produce an edge.
const (
	KindPathMention    = "path_mention"
	KindSymbolMention  = "symbol_mention"
	KindURLMention     = "url_mention"
	KindCommandMention = "command_mention"
)

// Link is one link or mention of one document with what resolving it gave in the snapshot.
type Link struct {
	// Doc is the uid of the document holding the link; DocPath its path in the snapshot and ContentOID its content.
	Doc        string
	DocPath    string
	ContentOID string
	// Kind is links.kind; Raw the text as written (cut to engine.MaxExcerpt characters for the evidence); Written
	// links.target_path; Line the 1-based line.
	Kind    string
	Raw     string
	Written string
	Line    int
	// Status is link_resolutions.status and the Target fields its targets ("" for none).
	Status          string
	TargetDoc       string
	TargetFile      string
	TargetSymbolKey string
	// TargetIsDir is true when TargetFile names a directory of the snapshot tree.
	TargetIsDir bool
	// Ambiguous is true when more than one symbol answered to a symbol mention (the resolution kept the first).
	Ambiguous bool
}

// candidate is one edge before the best of its (src, type, dst) is chosen.
type candidate struct {
	edge  engine.Edge
	rank  int // 0 explicit link, 1 path mention, 2 symbol mention: the preferred evidence among equal tiers
	order string
}

// Edges returns the links@1 edges of links, sorted by source, type and destination. One edge per (source,
// type, destination): when several links of a document name the same target the strongest tier wins, then the
// explicit link over a mention, then the earliest line.
//
//   - A resolved link to a document is doc -> doc REFERENCES, to a file doc -> file REFERENCES, to a symbol doc ->
//     symbol MENTIONS. A link to the document itself produces no edge.
//   - Tier direct (confidence 1.0): an explicit link to a file or document, a path mention that names the file's
//     full path, a symbol mention that one symbol answers to.
//   - Tier structural (confidence 0.5): a link or mention that names a directory, a path mention that matched only
//     the end of a file's path, a symbol mention several symbols answer to (decisions/m4-16-tiers.md).
func Edges(links []Link) []engine.Edge {
	best := map[[5]string]candidate{}
	for i := range links {
		c, ok := edgeOf(&links[i])
		if !ok {
			continue
		}
		k := [5]string{string(c.edge.Src.Kind), c.edge.Src.ID, string(c.edge.Type), string(c.edge.Dst.Kind), c.edge.Dst.ID}
		if old, seen := best[k]; !seen || better(&c, &old) {
			best[k] = c
		}
	}
	out := make([]engine.Edge, 0, len(best))
	for _, c := range best { //nolint:gocritic // rangeValCopy: the candidates are copied once, then sorted
		out = append(out, c.edge)
	}
	slices.SortFunc(out, compareEdges)
	return out
}

func compareEdges(a, b engine.Edge) int { //nolint:gocritic // hugeParam: slices.SortFunc passes values
	return cmp.Or(
		cmp.Compare(a.Src.Kind, b.Src.Kind), cmp.Compare(a.Src.ID, b.Src.ID),
		cmp.Compare(a.Type, b.Type),
		cmp.Compare(a.Dst.Kind, b.Dst.Kind), cmp.Compare(a.Dst.ID, b.Dst.ID))
}

// better reports whether a is the evidence to keep over b.
func better(a, b *candidate) bool {
	return cmp.Or(
		cmp.Compare(a.edge.Tier, b.edge.Tier),
		cmp.Compare(a.rank, b.rank),
		cmp.Compare(a.edge.Evidence.StartLine, b.edge.Evidence.StartLine),
		strings.Compare(a.order, b.order)) < 0
}

// edgeOf builds the edge of one link; ok is false when the link produces none.
func edgeOf(l *Link) (candidate, bool) {
	if l.Status != StatusOK && l.Status != StatusOKNotCheckedOut {
		return candidate{}, false
	}
	e := engine.Edge{Src: engine.Node{Kind: engine.NodeDoc, ID: l.Doc}, Evidence: &engine.Evidence{
		Path: l.DocPath, ContentOID: l.ContentOID, StartLine: l.Line, EndLine: l.Line, Excerpt: excerpt(l.Raw),
	}}
	var rank int
	var match string
	switch l.Kind {
	case KindURLMention, KindCommandMention:
		return candidate{}, false
	case KindSymbolMention:
		if l.TargetSymbolKey == "" {
			return candidate{}, false
		}
		rank, match = 2, MatchExact
		e.Type, e.Dst = engine.EdgeMentions, engine.Node{Kind: engine.NodeSymbol, ID: l.TargetSymbolKey}
		e.Tier, e.Confidence = engine.Direct, ConfidenceDirect
		if l.Ambiguous {
			match = MatchAmbiguous
		}
		e.Evidence.Kind, e.Evidence.SymbolKey = engine.EvidenceSymbolMatch, l.TargetSymbolKey
	default:
		e.Type, e.Tier, e.Confidence = engine.EdgeReferences, engine.Direct, ConfidenceDirect
		switch {
		case l.TargetDoc != "":
			if l.TargetDoc == l.Doc {
				return candidate{}, false
			}
			e.Dst = engine.Node{Kind: engine.NodeDoc, ID: l.TargetDoc}
		case l.TargetFile != "":
			if l.TargetFile == l.DocPath {
				return candidate{}, false
			}
			e.Dst = engine.Node{Kind: engine.NodeFile, ID: l.TargetFile}
		default:
			return candidate{}, false
		}
		e.Evidence.Kind, match = engine.EvidenceLink, MatchExplicit
		if l.Kind == KindPathMention {
			rank, e.Evidence.Kind = 1, engine.EvidencePathMention
			match = MatchExact
			if !sameFile(l.Written, l.TargetFile) {
				match = MatchSuffix
			}
		}
		if l.TargetIsDir && l.TargetDoc == "" {
			match = MatchDirectory
		}
	}
	if match == MatchSuffix || match == MatchDirectory || match == MatchAmbiguous {
		e.Tier, e.Confidence = engine.Structural, ConfidenceStructural
	}
	e.Evidence.Detail = jsontext.Value(`{"match":"` + match + `"}`)
	return candidate{edge: e, rank: rank, order: l.Raw}, true
}

// sameFile reports whether a path mention as written names target as its full repository path, ignoring a leading
// "./" or "/" and a trailing "/".
func sameFile(written, target string) bool {
	w := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(written, "./"), "/"), "/")
	return w != "" && w == target
}

// excerpt cuts s to engine.MaxExcerpt characters, never inside a character.
func excerpt(s string) string {
	n := 0
	for i := range s {
		if n == engine.MaxExcerpt {
			return s[:i]
		}
		n++
	}
	return s
}
