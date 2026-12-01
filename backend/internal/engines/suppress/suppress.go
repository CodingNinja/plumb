package suppress

import (
	"cmp"
	"slices"
)

// Finding is what the matcher needs of one finding. Doc and Intent are empty when the subject is not a document
// (or the document is not in the snapshot); Doc is the canonical doc id (through doc_aliases).
type Finding struct {
	Fingerprint string
	Rule        string // the full rule id, "name@version"
	Category    string
	Doc         string
	Path        string
	Intent      string
}

// Suppression is one human suppressions row, the nullable columns as "" and expires_at as Unix ms (0 = never).
// DocID must already be the canonical doc id.
type Suppression struct {
	ID          string
	RuleID      string
	Category    string
	DocID       string
	PathGlob    string
	Intent      string
	ExpiresAtMs int64
}

// Match is one suppression_matches row.
type Match struct {
	Fingerprint   string
	SuppressionID string
}

// Result is the matches (sorted by fingerprint, then suppression id) and the ids of the suppressions that could
// not apply: no rule and no category, or a glob that does not compile. They match nothing.
type Result struct {
	Matches []Match
	Invalid []string
}

// Compare orders matches.
func (m Match) Compare(o Match) int {
	return cmp.Or(cmp.Compare(m.Fingerprint, o.Fingerprint), cmp.Compare(m.SuppressionID, o.SuppressionID))
}

// Run matches every finding against every suppression at asOfMs (Unix ms UTC). A suppression applies to a finding when it is not
// expired (expires_at < as_of expires it; equal does not; 0 never) and every non-empty field agrees: the rule id
// (exact, version included), the category, the doc id, the path glob against the finding's path and the intent. A
// suppression with neither rule nor category matches nothing. Finding order does not matter.
func Run(findings []Finding, sups []Suppression, asOfMs int64) Result {
	var res Result
	for i := range sups {
		s := &sups[i]
		if s.RuleID == "" && s.Category == "" {
			res.Invalid = append(res.Invalid, s.ID)
			continue
		}
		if s.ExpiresAtMs != 0 && s.ExpiresAtMs < asOfMs {
			continue
		}
		var glob *Glob
		if s.PathGlob != "" {
			g, err := CompileGlob(s.PathGlob)
			if err != nil {
				res.Invalid = append(res.Invalid, s.ID)
				continue
			}
			glob = g
		}
		for j := range findings {
			if covers(s, glob, &findings[j]) {
				res.Matches = append(res.Matches, Match{Fingerprint: findings[j].Fingerprint, SuppressionID: s.ID})
			}
		}
	}
	slices.SortFunc(res.Matches, Match.Compare)
	res.Matches = slices.Compact(res.Matches)
	slices.Sort(res.Invalid)
	return res
}

func covers(s *Suppression, glob *Glob, f *Finding) bool {
	switch {
	case s.RuleID != "" && s.RuleID != f.Rule,
		s.Category != "" && s.Category != f.Category,
		s.DocID != "" && s.DocID != f.Doc,
		s.Intent != "" && s.Intent != f.Intent,
		glob != nil && !glob.Match(f.Path):
		return false
	}
	return true
}
