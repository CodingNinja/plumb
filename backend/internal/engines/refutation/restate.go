package refutation

import (
	"cmp"
	"encoding/json/v2"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/claims"
	"plumb.app/backend/internal/engines/engine"
)

// Assertion strengths as stored.
const (
	AssertAsserted = "asserted"
	AssertHedged   = "hedged"
	AssertSpec     = "speculative"
)

// Input is what Restated reads: every claim of the snapshot (hedged ones are the origins of the fix prompt), the
// active refutations and the matches between them. LineStarts maps a doc uid to its line start offsets (optional).
type Input struct {
	Claims      []Claim
	Refutations []Refutation
	Matches     []Match
	LineStarts  map[string][]int
}

// Detail is the evidence.detail JSON of a refuted_restated evidence row.
type Detail struct {
	Role         string `json:"role"` // claim | hedged_origin
	ClaimKey     string `json:"claim_key"`
	Quote        string `json:"quote"`
	Assertion    string `json:"assertion,omitempty"`
	RefutationID string `json:"refutation_id,omitempty"`
	Match        string `json:"match,omitempty"`
}

// Restated returns one candidate per (asserted claim, refutation) match, in claim then refutation order. Hedged
// and speculative claims keep their hedge and are never flagged. Severity is medium; high for a source_of_truth
// document (the findings engine's +1 covers instruction files, so those stay medium here and end up high).
func Restated(in *Input) ([]engine.Candidate, error) {
	hedged := map[string][]int{} // subject_key -> hedged claims
	for i := range in.Claims {
		c := &in.Claims[i]
		if c.Subject != "" && c.Assertion != AssertAsserted {
			k := claims.SubjectKey(c.Subject)
			hedged[k] = append(hedged[k], i)
		}
	}
	ms := slices.Clone(in.Matches)
	slices.SortFunc(ms, func(a, b Match) int {
		return cmp.Or(cmp.Compare(a.Claim, b.Claim), strings.Compare(in.Refutations[a.Ref].ID, in.Refutations[b.Ref].ID))
	})
	var out []engine.Candidate
	for _, m := range ms {
		c := &in.Claims[m.Claim]
		if c.Assertion != AssertAsserted {
			continue
		}
		cand, err := candidate(in, c, &in.Refutations[m.Ref], m.Kind, origin(in, c, hedged))
		if err != nil {
			return nil, err
		}
		out = append(out, cand)
	}
	return out, nil
}

// origin finds the hedged claim (in another or the same document) that said the same thing before: equal
// pattern_key, or equal subject with the object Jaccard of a match. Ties go to the smallest path, then claim key.
func origin(in *Input, c *Claim, hedged map[string][]int) *Claim {
	var best *Claim
	ct := strings.Fields(c.Object)
	for _, i := range hedged[claims.SubjectKey(c.Subject)] {
		h := &in.Claims[i]
		if h.Doc == c.Doc && h.ClaimKey == c.ClaimKey && h.Ordinal == c.Ordinal {
			continue
		}
		if h.PatternKey != c.PatternKey && Jaccard(ct, strings.Fields(h.Object)) < MinObjectJaccard {
			continue
		}
		if best == nil || cmp.Or(strings.Compare(h.Path, best.Path), strings.Compare(h.ClaimKey, best.ClaimKey)) < 0 {
			best = h
		}
	}
	return best
}

func lineOf(in *Input, c *Claim) int {
	ls := in.LineStarts[c.Doc]
	if len(ls) == 0 {
		return 0
	}
	return sort.SearchInts(ls, c.StartByte+1)
}

func excerpt(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > engine.MaxExcerpt {
		s = string([]rune(s)[:engine.MaxExcerpt])
	}
	return s
}

func evidenceOf(in *Input, c *Claim, d Detail) (engine.Evidence, error) {
	d.ClaimKey, d.Quote = c.ClaimKey, excerpt(c.Text)
	raw, err := json.Marshal(d)
	if err != nil {
		return engine.Evidence{}, err
	}
	ln := lineOf(in, c)
	return engine.Evidence{Kind: engine.EvidenceLocation, Path: c.Path, ContentOID: c.ContentOID, StartLine: ln, EndLine: ln,
		Excerpt: d.Quote, Detail: raw}, nil
}

func candidate(in *Input, c *Claim, r *Refutation, kind string, o *Claim) (engine.Candidate, error) {
	vals := map[string]string{"doc_path": c.Path, "doc_name": engine.DocName(c.Path), "claim": excerpt(c.Text), "statement": r.Statement(), "reason": r.Reason}
	if r.CorrectStatement != "" {
		vals["correct"] = r.CorrectStatement
	}
	if o != nil {
		vals["origin"], vals["origin_path"], vals["origin_quote"], vals["origin_assertion"] = "1", o.Path, excerpt(o.Text), o.Assertion
	}
	title, err := engine.RenderTemplate(titleRestated, vals)
	if err != nil {
		return engine.Candidate{}, err
	}
	fix, err := engine.RenderTemplate(fixRestated, vals)
	if err != nil {
		return engine.Candidate{}, err
	}
	summary, err := engine.RenderTemplate(summaryRestated, vals)
	if err != nil {
		return engine.Candidate{}, err
	}
	ev, err := evidenceOf(in, c, Detail{Role: "claim", Assertion: c.Assertion, RefutationID: r.ID, Match: kind})
	if err != nil {
		return engine.Candidate{}, err
	}
	evs := []engine.Evidence{ev}
	if o != nil {
		e, err := evidenceOf(in, o, Detail{Role: "hedged_origin", Assertion: o.Assertion})
		if err != nil {
			return engine.Candidate{}, err
		}
		evs = append(evs, e)
	}
	sev := engine.Medium
	if c.SourceOfTruth && !c.Instruction {
		sev = engine.High
	}
	return engine.Candidate{
		Rule: RuleRestated, Subject: engine.Subject{Kind: engine.NodeDoc, ID: c.Doc, Path: c.Path, Line: lineOf(in, c)},
		SubjectKey: c.Doc, EvidenceKey: c.ClaimKey + "#" + strconv.Itoa(c.Ordinal) + "@" + r.ID, Evidence: evs,
		Severity: sev, Basis: engine.Inferred, Title: title,
		Explanation: engine.Explanation{Summary: summary}, FixPrompt: fix,
	}, nil
}
