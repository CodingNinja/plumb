package islands

import (
	"encoding/json/v2"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// MaxListedMembers bounds the member paths named in a fix prompt (the evidence lists every member).
const MaxListedMembers = 8

// Candidate returns the orphan.island@1 candidate of an island: info, observed, on the member with the
// lexicographically first uid, with one evidence row per member. The fingerprint's evidence key is the constant
// "island", so the finding keeps its triage state while members come and go (decisions/m4-23-islands.md).
func Candidate(isl *Island) (engine.Candidate, error) {
	first := isl.Docs[0]
	label := isl.Label
	if label == "" {
		label = first.Path
	}
	paths := make([]string, 0, len(isl.Docs))
	ev := make([]engine.Evidence, 0, len(isl.Docs))
	for i := range isl.Docs {
		d := &isl.Docs[i]
		paths = append(paths, d.Path)
		ev = append(ev, engine.Evidence{Kind: engine.EvidenceLocation, Path: d.Path, ContentOID: d.ContentOID, StartLine: 1, EndLine: 1})
	}
	listed := paths[:min(len(paths), MaxListedMembers)]
	members := strings.Join(listed, ", ")
	if len(paths) > len(listed) {
		members += ", and " + strconv.Itoa(len(paths)-len(listed)) + " more"
	}
	values := map[string]string{"label": label, "doc_count": strconv.Itoa(len(isl.Docs)), "members": members, "age": ""}
	if isl.NewestMs != 0 {
		values["age"] = strconv.Itoa(isl.AgeDays)
	}
	rule := Rules()[0]
	title, err := engine.RenderTemplate(rule.TitleTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	fix, err := engine.RenderTemplate(rule.FixPromptTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	summary, err := engine.RenderTemplate(rule.SummaryTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	return engine.Candidate{
		Rule:       RuleIsland,
		Subject:    engine.Subject{Kind: engine.NodeDoc, ID: first.UID, Path: first.Path},
		SubjectKey: first.UID, EvidenceKey: "island",
		Evidence: ev, Severity: engine.Info, Basis: engine.Observed, Title: title,
		Explanation: engine.Explanation{Summary: summary}, FixPrompt: fix,
	}, nil
}

// ExplanationJSON is the islands.explanation value: the ranking inputs and the members, as a JSON object.
func ExplanationJSON(isl *Island) (string, error) {
	type member struct {
		Doc  string `json:"doc"`
		Path string `json:"path"`
	}
	out := struct {
		Rank      int      `json:"rank"`
		Score     float64  `json:"score"`
		Recency   float64  `json:"recency"`
		DocCount  int      `json:"doc_count"`
		Label     string   `json:"label"`
		Members   []member `json:"members"`
		Threshold struct {
			HalfLifeDays float64 `json:"recency_half_life_days"`
			MinDocs      int     `json:"min_docs"`
		} `json:"thresholds"`
	}{Rank: isl.Rank, Score: isl.Score, Recency: isl.Recency, DocCount: len(isl.Docs), Label: isl.Label}
	out.Threshold.HalfLifeDays, out.Threshold.MinDocs = RecencyHalfLifeDays, MinDocs
	for i := range isl.Docs {
		out.Members = append(out.Members, member{Doc: isl.Docs[i].UID, Path: isl.Docs[i].Path})
	}
	b, err := json.Marshal(out)
	return string(b), err
}
