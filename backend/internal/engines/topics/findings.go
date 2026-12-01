package topics

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strconv"

	"plumb.app/backend/internal/engines/engine"
)

// Candidates returns one authority.competing_descriptions@1 candidate per contested cluster of res, in cluster key
// order. The subject is the better ranked of the two documents; the evidence names both. Severity is medium, high
// when either document is architecture or agent instructions.
func Candidates(res *Result, docs []Doc) ([]engine.Candidate, error) {
	byUID := make(map[string]*Doc, len(docs))
	for i := range docs {
		byUID[docs[i].UID] = &docs[i]
	}
	var out []engine.Candidate
	for i := range res.Clusters {
		c := &res.Clusters[i]
		if !c.IsContested || len(c.Members) < MinMembers {
			continue
		}
		a, b := byUID[c.Members[0].Doc], byUID[c.Members[1].Doc]
		cand, err := competing(c, a, b)
		if err != nil {
			return nil, err
		}
		out = append(out, cand)
	}
	return out, nil
}

func competing(c *Cluster, a, b *Doc) (engine.Candidate, error) {
	values := map[string]string{
		"path": a.Path, "other": b.Path, "a": strconv.Itoa(a.Authority), "b": strconv.Itoa(b.Authority),
		"gap_limit": strconv.Itoa(ContestedMaxGap),
	}
	title, err := engine.RenderTemplate(competingTitle, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	fix, err := engine.RenderTemplate(competingFix, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	sev := engine.Medium
	for _, d := range []*Doc{a, b} {
		if d.Intent == IntentArchitecture || d.Intent == IntentAgentInstructions {
			sev = engine.High
		}
	}
	ev := make([]engine.Evidence, 0, 2)
	for i, d := range []*Doc{a, b} {
		raw, err := json.Marshal(struct {
			Doc       string `json:"doc"`
			Authority int    `json:"authority"`
			Rank      int    `json:"rank"`
			Cluster   string `json:"cluster"`
			Kind      string `json:"cluster_kind"`
		}{d.UID, d.Authority, i + 1, c.Key, c.Kind}, json.Deterministic(true))
		if err != nil {
			return engine.Candidate{}, fmt.Errorf("topics: evidence of %s: %w", d.Path, err)
		}
		ev = append(ev, engine.Evidence{Kind: engine.EvidenceLocation, Path: d.Path, ContentOID: d.ContentOID, Detail: raw})
	}
	pair := []string{a.UID, b.UID}
	slices.Sort(pair)
	summary, err := engine.RenderTemplate(competingSummary, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	return engine.Candidate{
		Rule:    RuleCompeting,
		Subject: engine.Subject{Kind: engine.NodeDoc, ID: a.UID, Path: a.Path},
		// The sorted pair, not the cluster or the rank order, is the identity: a third member joining, or the two
		// swapping places, keeps the same finding.
		SubjectKey: pair[0], EvidenceKey: pair[1],
		Evidence: ev, Severity: sev, Basis: engine.Inferred, Title: title,
		Explanation: engine.Explanation{Summary: summary, Suggestion: "Decide which document is the source of truth."},
		FixPrompt:   fix,
	}, nil
}
