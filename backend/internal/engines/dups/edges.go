package dups

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"slices"

	"plumb.app/backend/internal/engines/engine"
)

// Detail is the evidence detail of an exact or near DUPLICATES edge ({jaccard, containment, shared_sections}); the
// L2 engine reads it back to build the finding.
type Detail struct {
	Class          Class    `json:"class"`
	Jaccard        float64  `json:"jaccard"`
	Containment    float64  `json:"containment"`
	SharedSections []string `json:"shared_sections"`
}

// ParseDetail decodes the evidence detail of an exact or near edge.
func ParseDetail(v jsontext.Value) (Detail, error) {
	var d Detail
	if err := json.Unmarshal(v, &d); err != nil {
		return Detail{}, fmt.Errorf("dups: edge detail: %w", err)
	}
	return d, nil
}

// round2 keeps two decimals, the precision of the percentages shown to a person.
func round2(f float64) float64 { return math.Round(f*100) / 100 }

func docEdge(copyDoc, orig *Doc, tier engine.Tier, confidence float64, ev *engine.Evidence) engine.Edge {
	return engine.Edge{
		Src: engine.Node{Kind: engine.NodeDoc, ID: copyDoc.ID}, Type: engine.EdgeDuplicates,
		Dst:  engine.Node{Kind: engine.NodeDoc, ID: orig.ID},
		Tier: tier, Confidence: confidence, Evidence: ev,
	}
}

func evidence(doc *Doc, excerpt string, detail any) (*engine.Evidence, error) {
	raw, err := json.Marshal(detail, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	return &engine.Evidence{
		Kind: engine.EvidenceLiteralMatch, Path: doc.Path, ContentOID: doc.ContentOID,
		Excerpt: truncate(excerpt, engine.MaxExcerpt), Detail: jsontext.Value(raw),
	}, nil
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// ExactEdge is the DUPLICATES edge from a copy to its original (rule dups.exact@1): direct, confidence 1, because
// equal normalized text is observed, not estimated.
func ExactEdge(copyDoc, orig *Doc, shared []string) (engine.Edge, error) {
	ev, err := evidence(copyDoc, "same text as "+orig.Path, Detail{
		Class: ClassNear, Jaccard: 1, Containment: 1, SharedSections: capList(shared),
	})
	if err != nil {
		return engine.Edge{}, err
	}
	return docEdge(copyDoc, orig, engine.Direct, 1, ev), nil
}

// NearEdge is the DUPLICATES edge of a pair whose Similarity classified as substantial or near (rule
// dups.near@2): structural, confidence the Jaccard. copyDoc and orig are in Pair order.
func NearEdge(copyDoc, orig *Doc, s Similarity, c Class, shared []string) (engine.Edge, error) {
	d := Detail{Class: c, Jaccard: round2(s.Jaccard), Containment: round2(s.Contained()), SharedSections: capList(shared)}
	ev, err := evidence(copyDoc, fmt.Sprintf("%.0f%% overlap with %s", s.Jaccard*100, orig.Path), d)
	if err != nil {
		return engine.Edge{}, err
	}
	return docEdge(copyDoc, orig, engine.Structural, min(1, max(0, s.Jaccard)), ev), nil
}

func capList(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l[:min(len(l), MaxListed)]
}

type sectionPair struct {
	From    string       `json:"from"`
	To      string       `json:"to"`
	Hamming int          `json:"hamming"`
	Class   SectionClass `json:"class"`
}

// SectionDetail is the evidence detail of a section edge.
type SectionDetail struct {
	Duplicate int           `json:"duplicate"`
	Similar   int           `json:"similar"`
	Sections  []sectionPair `json:"sections"`
}

// SectionEdges turns section matches into one DUPLICATES edge per pair of documents (rule dups.section@1): from the
// document that sorts later to the one that sorts first, structural, confidence 1 - hamming/64 of the closest
// match, with the matched sections (at most MaxListed, closest first) as evidence. matches must be in Sections'
// order.
func SectionEdges(matches []SectionMatch) ([]engine.Edge, error) {
	type group struct {
		copyDoc, orig *Doc
		best          *SectionMatch
		d             SectionDetail
	}
	byPair := map[Pair]*group{}
	var order []Pair
	for i := range matches {
		m := &matches[i]
		p := Pair{Copy: m.B.Doc, Original: m.A.Doc}
		g := byPair[p]
		if g == nil {
			g = &group{
				copyDoc: &Doc{ID: m.B.Doc, Path: m.B.DocPath, ContentOID: m.B.ContentOID},
				orig:    &Doc{ID: m.A.Doc, Path: m.A.DocPath, ContentOID: m.A.ContentOID},
				best:    m,
			}
			byPair[p] = g
			order = append(order, p)
		}
		if m.Class == SectionDuplicate {
			g.d.Duplicate++
		} else {
			g.d.Similar++
		}
		if len(g.d.Sections) < MaxListed {
			g.d.Sections = append(g.d.Sections, sectionPair{From: m.B.Path, To: m.A.Path, Hamming: m.Hamming, Class: m.Class})
		}
	}
	slices.SortFunc(order, ComparePair)
	out := make([]engine.Edge, 0, len(order))
	for _, p := range order {
		g := byPair[p]
		ev, err := evidence(g.copyDoc, "section "+truncate(g.best.B.Heading, 120)+" also appears in "+g.orig.Path, g.d)
		if err != nil {
			return nil, err
		}
		ev.StartLine, ev.EndLine = g.best.B.StartLine, g.best.B.EndLine
		out = append(out, docEdge(g.copyDoc, g.orig, engine.Structural, 1-float64(g.best.Hamming)/64, ev))
	}
	return out, nil
}

// Finding is what the L2 engine knows about one duplicate pair.
type Finding struct {
	Rule engine.RuleID
	// Newer is the document the finding is about (the one committed later) and Older the document it duplicates.
	Newer, Older Doc
	Detail       Detail
	// Severity is Medium, or High for an exact duplicate of two authoritative-looking documents.
	Severity engine.Severity
	// FirstSeenCommit is the oid of the commit that last changed Newer ("" when unknown).
	FirstSeenCommit string
}

func percent(f float64) string { return fmt.Sprintf("%.0f", f*100) }

// Candidate builds the finding candidate. The subject is the newer document by uid (so the finding follows it across
// renames) and the evidence key the older document's uid.
func (f *Finding) Candidate() (engine.Candidate, error) {
	rule, ok := ruleOf(f.Rule)
	if !ok {
		return engine.Candidate{}, fmt.Errorf("dups: %s is not a duplicates finding rule", f.Rule)
	}
	values := map[string]string{
		"path": f.Newer.Path, "other": f.Older.Path, "percent": percent(f.Detail.Jaccard),
		"contained": percent(f.Detail.Containment),
	}
	title, err := engine.RenderTemplate(rule.TitleTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	fix, err := engine.RenderTemplate(rule.FixPromptTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	raw, err := json.Marshal(f.Detail, json.Deterministic(true))
	if err != nil {
		return engine.Candidate{}, err
	}
	summary, err := engine.RenderTemplate(rule.SummaryTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	excerpt := "same text as " + f.Older.Path
	if f.Rule == RuleNear {
		excerpt = percent(f.Detail.Jaccard) + "% overlap with " + f.Older.Path
	}
	signal := engine.Signal{ID: "overlap", Detail: fmt.Sprintf("jaccard %.2f, containment %.2f", f.Detail.Jaccard, f.Detail.Containment), Data: jsontext.Value(raw)}
	return engine.Candidate{
		Rule:    f.Rule,
		Subject: engine.Subject{Kind: engine.NodeDoc, ID: f.Newer.ID, Path: f.Newer.Path},
		// The newer document's uid, so the finding follows it across renames; the older one's uid names what it
		// duplicates.
		SubjectKey: f.Newer.ID, EvidenceKey: f.Older.ID,
		Evidence: []engine.Evidence{
			{
				Kind: engine.EvidenceLiteralMatch, Path: f.Newer.Path, ContentOID: f.Newer.ContentOID,
				Excerpt: truncate(excerpt, engine.MaxExcerpt), Detail: jsontext.Value(raw),
			},
			{Kind: engine.EvidenceLocation, Path: f.Older.Path, ContentOID: f.Older.ContentOID, Excerpt: truncate(f.Older.Path, engine.MaxExcerpt)},
		},
		Severity: f.Severity, Basis: rule.Basis, Title: title,
		Explanation: engine.Explanation{
			Summary: summary, Signals: []engine.Signal{signal},
			Suggestion: "Keep one document and link to it from the other.",
		},
		FixPrompt: fix, FirstSeenCommit: f.FirstSeenCommit,
	}, nil
}

func ruleOf(id engine.RuleID) (engine.Rule, bool) {
	rules := Rules()
	for i := range rules {
		if rules[i].ID == id {
			return rules[i], true
		}
	}
	return engine.Rule{}, false
}
