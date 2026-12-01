package findings

import (
	"encoding/json/v2"
	"fmt"
	"strings"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// explanation is findings.explanation: {summary, signals[], suggestion, fix_prompt_template}.
type explanation struct {
	Summary           string `json:"summary"`
	Suggestion        string `json:"suggestion"`
	FixPromptTemplate string `json:"fix_prompt_template"`
}

func parseExplanation(raw string) explanation {
	var e explanation
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &e) // a stored explanation is engine-written; an unreadable one shows no text
	}
	return e
}

// title is the finding's title; a finding with none shows its rule's template from the catalogue, and a rule the
// catalogue does not know (a pack that is gone) is still shown, by its id string (S54).
func (v *view) title(rec *store.FindingRecord) string {
	switch {
	case rec.Title != "":
		return rec.Title
	case v.rules[rec.Rule.String()].TitleTemplate != "":
		return v.rules[rec.Rule.String()].TitleTemplate
	}
	return rec.Rule.String()
}

// category is the finding's category as the client's enum has it. The stored category is the rule's; one the
// catalogue's enum does not name (a pack's own) is shown as the generic quality category with the rule id as title.
func category(c engine.Category) gen.FindingCategory {
	if g := gen.FindingCategory(c); g.Known() {
		return g
	}
	return gen.FindingCategoryQuality
}

func severity(s engine.Severity) gen.Severity {
	if g := gen.Severity(s); g.Known() {
		return g
	}
	return gen.SeverityInfo
}

func basis(b engine.Basis) gen.Basis {
	if g := gen.Basis(b); g.Known() {
		return g
	}
	return gen.BasisUnknown
}

// docRef is the subject as a document reference; ok is false for a subject that is not a document.
func docRef(s *engine.Subject) (*gen.DocRef, bool) {
	if s.Kind != engine.NodeDoc || s.ID == "" {
		return nil, false
	}
	return &gen.DocRef{DocUID: s.ID, Path: s.Path}, true
}

// evidenceRef is one evidence row as a chip.
func evidenceRef(e *engine.Evidence, b gen.Basis, rec *store.FindingRecord) gen.EvidenceRef {
	ref := gen.EvidenceRef{Basis: b, Path: e.Path, Commit: e.CommitOID, Symbol: e.SymbolKey}
	if e.StartLine > 0 {
		ref.LineStart = int64(e.StartLine)
		ref.LineEnd = int64(max(e.EndLine, e.StartLine))
	}
	switch {
	case e.SymbolKey != "":
		ref.Kind = gen.EvidenceKindSymbol
	case e.CommitOID != "" && e.Path == "":
		ref.Kind = gen.EvidenceKindCommit
	case e.Path != "" && e.Path == rec.Subject.Path:
		ref.Kind = gen.EvidenceKindDocument
		if rec.Subject.Kind == engine.NodeDoc {
			ref.DocUID = rec.Subject.ID
		}
	case e.Path != "":
		ref.Kind = gen.EvidenceKindFile
	case e.Kind == engine.EvidenceVerification:
		ref.Kind = gen.EvidenceKindVerification
	default:
		ref.Kind = gen.EvidenceKindFact
	}
	switch {
	case e.Path != "" && e.StartLine > 0:
		ref.Label = fmt.Sprintf("%s:%d", e.Path, e.StartLine)
	case e.Path != "":
		ref.Label = e.Path
	case e.SymbolKey != "":
		ref.Label = e.SymbolKey
	case e.CommitOID != "":
		ref.Label = e.CommitOID
	default:
		ref.Label = string(e.Kind)
	}
	if r := []rune(ref.Label); len(r) > 80 {
		ref.Label = string(r[:79]) + "…"
	}
	return ref
}

// evidenceLines are the finding's evidence lines, strongest first: the stored order is the rule's, whose first row is
// its strongest signal. The strongest line says the rule's summary.
func evidenceLines(rec *store.FindingRecord, ex *explanation) []gen.EvidenceLine {
	b := basis(rec.Basis)
	lines := make([]gen.EvidenceLine, 0, len(rec.Evidence))
	for i := range rec.Evidence {
		e := &rec.Evidence[i]
		ref := evidenceRef(e, b, rec)
		text := e.Excerpt
		if text == "" {
			text = ref.Label
		}
		if i == 0 && ex.Summary != "" {
			text = ex.Summary
		}
		lines = append(lines, gen.EvidenceLine{Basis: b, Text: text, Evidence: []gen.EvidenceRef{ref}})
	}
	return lines
}

// row is the findings.list row of a stored finding in its effective state.
func (v *view) row(repoID string, rec *store.FindingRecord, e *effective) gen.FindingRow {
	ex := parseExplanation(rec.Explanation)
	lines := evidenceLines(rec, &ex)
	row := gen.FindingRow{
		FindingID: makeID(repoID, rec.Fingerprint), RuleID: rec.Rule.Name(), RuleVersion: int64(max(rec.Rule.Version(), 1)),
		Category: category(rec.Category), Severity: severity(rec.Severity), Basis: basis(rec.Basis), Title: v.title(rec),
		Line: int64(max(rec.Subject.Line, 0)), DetectedAt: rec.DetectedAt.UTC(), EvidenceChanged: e.Reopened, Attested: e.Attested,
	}
	row.State, row.StateActor, row.StateReason = e.State, e.Actor, e.Reason
	if d, ok := docRef(&rec.Subject); ok {
		row.Subject = d
	}
	if len(lines) > 0 {
		row.StrongestEvidence = lines[0]
	} else {
		row.StrongestEvidence = gen.EvidenceLine{Basis: row.Basis, Text: ex.Summary, Evidence: []gen.EvidenceRef{}}
	}
	return row
}

// peeks are the excerpts of the evidence that has any (at most 4, the schema's bound).
func peeks(rec *store.FindingRecord) []gen.PeekExcerpt {
	out := []gen.PeekExcerpt{}
	for i := range rec.Evidence {
		e := &rec.Evidence[i]
		if e.Excerpt == "" || len(out) == 4 {
			continue
		}
		first := int64(max(e.StartLine, 1))
		p := gen.PeekExcerpt{Label: evidenceRef(e, basis(rec.Basis), rec).Label, Path: e.Path, StartLine: first, Lines: strings.Split(e.Excerpt, "\n")}
		if e.StartLine > 0 {
			p.Highlight = &gen.LineRange{Start: first, End: int64(max(e.EndLine, e.StartLine))}
		}
		out = append(out, p)
	}
	return out
}

// detail is findings.get's result for a stored finding.
func (v *view) detail(repoID string, rec *store.FindingRecord, e *effective) *gen.FindingDetail {
	ex := parseExplanation(rec.Explanation)
	d := &gen.FindingDetail{
		Finding: v.row(repoID, rec, e), Description: ex.Summary, Evidence: evidenceLines(rec, &ex), FixPrompt: ex.FixPromptTemplate,
		Peeks: peeks(rec), NextStates: nextStates(e.State), EvidenceHash: rec.EvidenceHash,
		Provenance: gen.FindingProvenance{CreatedBy: &gen.ActorInfo{Kind: gen.ActorKindSystem, Name: "Plumb"}},
	}
	if !rec.FirstSeenCommit.IsZero() {
		d.Provenance.Commit = rec.FirstSeenCommit.String()
	}
	if d.Description == "" {
		d.Description = d.Finding.Title
	}
	if len(d.Evidence) == 0 {
		d.Evidence = []gen.EvidenceLine{d.Finding.StrongestEvidence}
	}
	der := gen.Derivation{Basis: d.Finding.Basis, RuleID: d.Finding.RuleID, RuleVersion: d.Finding.RuleVersion, Inputs: []string{}}
	for i := range rec.Evidence {
		if rec.Evidence[i].Path != "" {
			der.Inputs = append(der.Inputs, evidenceRef(&rec.Evidence[i], d.Finding.Basis, rec).Label)
		}
	}
	d.Derivation = der
	if ex.Suggestion != "" {
		d.Suggestion = &gen.Suggestion{Text: ex.Suggestion, Basis: gen.BasisInferred}
	}
	return d
}

// nextStates are the states a human may set now: every judgment but the one the finding is in.
func nextStates(cur gen.FindingState) []gen.FindingJudgment {
	var out []gen.FindingJudgment
	for _, s := range gen.FindingJudgmentValues() {
		if gen.FindingState(s) != cur {
			out = append(out, s)
		}
	}
	return out
}
