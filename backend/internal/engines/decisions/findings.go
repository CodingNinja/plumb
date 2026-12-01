package decisions

import (
	"cmp"
	"slices"

	"plumb.app/backend/internal/engines/engine"
)

// Decided is one decision with its stored assumptions, as the assumption re-check reads it.
type Decided struct {
	Key, Title, Path string
	Line             int
	Assumptions      []Assumption
}

// FindingsInput is the input of Findings. Current maps a checkable token to the hash of its evidence now (a file's
// content oid); a token that is absent has no evidence now.
type FindingsInput struct {
	Decisions []Decided
	Current   map[string]string
}

// Findings returns one decision.assumption_changed@1 candidate per assumption whose recorded evidence changed or
// vanished (inferred: the evidence changed, which is observed, but that the decision no longer holds is not). The
// evidence of a candidate is the assumption's own location plus the changed token's new content. The output is
// ordered by decision key and assumption text.
func Findings(in *FindingsInput) ([]engine.Candidate, error) {
	rules, err := engine.NewRuleSet(Rules())
	if err != nil {
		return nil, err
	}
	rule, _ := rules.Lookup(RuleAssumptionChanged)
	ds := slices.Clone(in.Decisions)
	slices.SortFunc(ds, func(a, b Decided) int { return cmp.Compare(a.Key, b.Key) })
	var out []engine.Candidate
	for i := range ds {
		d := &ds[i]
		for _, a := range d.Assumptions {
			state, changed := Recheck(a, func(ref string) (string, bool) { h, ok := in.Current[ref]; return h, ok })
			if state != StateChanged {
				continue
			}
			ref := changed[0]
			vals := map[string]string{
				"decision": d.Key, "assumption": a.Text, "ref": ref,
				"decision_title": cmp.Or(d.Title, d.Key), "decision_path": d.Path, "what_changed": "has changed since the decision was recorded",
			}
			if _, ok := in.Current[ref]; !ok {
				vals["what_changed"] = "no longer exists"
			}
			title, err := engine.RenderTemplate(rule.TitleTemplate, vals)
			if err != nil {
				return nil, err
			}
			fix, err := engine.RenderTemplate(rule.FixPromptTemplate, vals)
			if err != nil {
				return nil, err
			}
			summary, err := engine.RenderTemplate(rule.SummaryTemplate, vals)
			if err != nil {
				return nil, err
			}
			ev := []engine.Evidence{{
				Kind: engine.EvidenceLocation, Path: d.Path, StartLine: d.Line, EndLine: d.Line, Excerpt: truncate(a.Text),
			}}
			if h, ok := in.Current[ref]; ok {
				ev = append(ev, engine.Evidence{Kind: engine.EvidencePathMention, Path: ref, ContentOID: h})
			} else {
				ev = append(ev, engine.Evidence{Kind: engine.EvidencePathMention, Path: ref, Excerpt: "no longer present"})
			}
			out = append(out, engine.Candidate{
				Rule:       RuleAssumptionChanged,
				Subject:    engine.Subject{Kind: engine.NodeDecision, ID: d.Key, Path: d.Path, Line: d.Line},
				SubjectKey: d.Key, EvidenceKey: a.Text + "\x00" + ref,
				Evidence: ev, Severity: rule.DefaultSeverity, Basis: engine.Inferred,
				Title:       title,
				Explanation: engine.Explanation{Summary: summary},
				FixPrompt:   fix,
			})
		}
	}
	return out, nil
}

func truncate(s string) string {
	r := []rune(s)
	if len(r) > engine.MaxExcerpt {
		return string(r[:engine.MaxExcerpt])
	}
	return s
}
