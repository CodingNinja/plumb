package lifecycle

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// Source says where an explicit supersession was written. The order is the preference when several statements name
// the same pair: the author's frontmatter, then the ADR status, then a sentence next to a link.
type Source string

// The supersession sources.
const (
	SourceFrontmatter Source = "frontmatter"
	SourceADR         Source = "ADR status"
	SourceLink        Source = "link sentence"
)

func (s Source) rank() int {
	switch s {
	case SourceFrontmatter:
		return 0
	case SourceADR:
		return 1
	default:
		return 2
	}
}

// The frontmatter keys: Supersedes lists documents this one replaces, SupersededBy documents that replace it.
var (
	supersedesKeys    = []string{"supersedes"}
	supersededByKeys  = []string{"superseded_by", "superseded-by", "supersededby"}
	frontmatterLinkRe = regexp.MustCompile(`^\[\[(.+?)\]\]$|^\[.*?\]\((.+?)\)$`)
)

// FrontmatterTargets returns the values of the frontmatter keys supersedes and superseded_by as the document
// references they hold (a string or a list of strings; [[wiki]] and [text](path) forms are unwrapped, an anchor
// is dropped). The key it came from is in the second result of each pair.
func FrontmatterTargets(fm map[string]any) (supersedes, supersededBy []Ref) {
	return refsOf(fm, supersedesKeys), refsOf(fm, supersededByKeys)
}

// Ref is one document reference written in frontmatter: Key is the frontmatter key as written, Value the
// reference after unwrapping.
type Ref struct {
	Key   string
	Value string
}

func refsOf(fm map[string]any, keys []string) []Ref {
	var out []Ref
	for _, k := range slices.Sorted(maps.Keys(fm)) {
		if !slices.Contains(keys, strings.ToLower(k)) {
			continue
		}
		var vals []string
		switch v := fm[k].(type) {
		case string:
			vals = []string{v}
		case []any:
			for _, e := range v {
				if s, ok := e.(string); ok {
					vals = append(vals, s)
				}
			}
		}
		for _, s := range vals {
			if r := unwrap(s); r != "" {
				out = append(out, Ref{Key: k, Value: r})
			}
		}
	}
	return out
}

func unwrap(s string) string {
	s = strings.TrimSpace(s)
	if m := frontmatterLinkRe.FindStringSubmatch(s); m != nil {
		s = m[1] + m[2]
	}
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// Direction says which way a sentence next to a link reads.
type Direction int

// The directions of a link sentence.
const (
	// Unclear: the sentence has a supersession word but no reading of who replaces whom, so no edge is written.
	Unclear Direction = iota
	// ThisSupersedesTarget: "This replaces [old]".
	ThisSupersedesTarget
	// TargetSupersedesThis: "Superseded by [new]", "Deprecated, see [new] instead".
	TargetSupersedesThis
)

// Relation is one explicit statement that Newer supersedes Older (document uids), found in the document at Path.
type Relation struct {
	Newer, Older string
	Source       Source
	// Path and ContentOID name the document the statement is written in; Line is its 1-based line (0 for none);
	// Excerpt is the statement (frontmatter value, ADR line or link sentence).
	Path, ContentOID string
	Line             int
	Excerpt          string
	// Key is the frontmatter key or the ADR key the statement names, for the evidence detail.
	Key string
}

// Edges returns the lifecycle.supersedes@1 edges of rels: one direct SUPERSEDES edge per (newer, older) with
// confidence 1, never a self edge, the preferred source (frontmatter, ADR, link) and then the earliest line
// supplying the evidence. The result is sorted by source and destination.
func Edges(rels []Relation) []engine.Edge {
	best := map[[2]string]*Relation{}
	for i := range rels {
		r := &rels[i]
		if r.Newer == "" || r.Older == "" || r.Newer == r.Older {
			continue
		}
		k := [2]string{r.Newer, r.Older}
		if old, ok := best[k]; !ok || cmp.Or(cmp.Compare(r.Source.rank(), old.Source.rank()), cmp.Compare(r.Line, old.Line), strings.Compare(r.Path, old.Path)) < 0 {
			best[k] = r
		}
	}
	out := make([]engine.Edge, 0, len(best))
	for _, r := range best {
		out = append(out, engine.Edge{
			Src: engine.Node{Kind: engine.NodeDoc, ID: r.Newer}, Type: engine.EdgeSupersedes,
			Dst:  engine.Node{Kind: engine.NodeDoc, ID: r.Older},
			Tier: engine.Direct, Confidence: 1, Evidence: evidenceOf(r),
		})
	}
	slices.SortFunc(out, func(a, b engine.Edge) int {
		return cmp.Or(cmp.Compare(a.Src.ID, b.Src.ID), cmp.Compare(a.Dst.ID, b.Dst.ID))
	})
	return out
}

func evidenceOf(r *Relation) *engine.Evidence {
	kind := engine.EvidenceLink
	switch r.Source {
	case SourceFrontmatter:
		kind = engine.EvidenceFrontmatter
	case SourceADR:
		kind = engine.EvidenceLocation
	case SourceLink:
		kind = engine.EvidenceLink
	}
	detail, err := json.Marshal(map[string]string{"source": string(r.Source), "key": r.Key}, json.Deterministic(true))
	if err != nil { // a map of strings always marshals
		detail = nil
	}
	ex := r.Excerpt
	if rs := []rune(ex); len(rs) > engine.MaxExcerpt {
		ex = string(rs[:engine.MaxExcerpt])
	}
	return &engine.Evidence{
		Kind: kind, Path: r.Path, ContentOID: r.ContentOID, StartLine: r.Line, EndLine: r.Line,
		Excerpt: ex, Detail: jsontext.Value(detail),
	}
}
