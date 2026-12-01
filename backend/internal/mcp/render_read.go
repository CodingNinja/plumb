package mcp

import (
	"encoding/json/v2"
	"fmt"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
)

// Renderings of the M8 read tools (m89-05). Repository text is sanitised and cut; paths that fail SafePath are
// counted, not shown.

func init() {
	renderers[gen.MethodKnowledgeFindDecisions] = renderFindDecisions
	renderers[gen.MethodKnowledgeCheckPriorDecisions] = renderPrior
	renderers[gen.MethodKnowledgeImpactOfChanges] = renderImpact
	renderers[gen.MethodKnowledgeDocsForPaths] = renderDocsForPaths
}

func sourceText(pc *pathCounter, s []gen.KnowledgeSource) string {
	if len(s) == 0 {
		return ""
	}
	p := pc.show(s[0].Path)
	if p != "" && s[0].Line > 0 {
		p = fmt.Sprintf("%s:%d", p, s[0].Line)
	}
	return p
}

func renderFindDecisions(raw []byte) string {
	var r gen.KnowledgeFindDecisionsResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var pc pathCounter
	lines := []string{fmt.Sprintf("%d decisions match; showing %d", r.Total, len(r.Decisions))}
	for i := range r.Decisions {
		d := &r.Decisions[i]
		line := fmt.Sprintf("%s [%s] %s", sanitise(d.Key, 80), sanitise(d.Status, 20), sanitise(d.Title, 160))
		if src := sourceText(&pc, d.Sources); src != "" {
			line += " (" + src + ")"
		}
		lines = append(lines, line)
		if d.RationaleQuote != "" {
			lines = append(lines, "  why: "+sanitise(d.RationaleQuote, maxLine))
		} else if d.Statement != "" {
			lines = append(lines, "  decided: "+sanitise(d.Statement, maxLine))
		}
		for _, o := range d.Options {
			lines = append(lines, fmt.Sprintf("  - %s: %s %s", sanitise(o.Outcome, 20), sanitise(o.Title, 120), sanitise(o.Reason, 200)))
		}
	}
	if f := pc.footer(); f != "" {
		lines = append(lines, f)
	}
	return strings.Join(lines, "\n")
}

func renderPrior(raw []byte) string {
	var r gen.KnowledgeCheckPriorResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	if r.NoneFound {
		s := "No earlier rejected or deferred decision or idea resembles this proposal."
		if r.Truncated {
			s += " (Only the first 500 of each kind were compared.)"
		}
		return s
	}
	var pc pathCounter
	var lines []string
	for i := range r.PriorMatches {
		m := &r.PriorMatches[i]
		line := fmt.Sprintf("%s %s [%s] %s, similarity %.2f", sanitise(m.Kind, 20), sanitise(m.ID, 80), sanitise(m.Status, 20), sanitise(m.Title, 160), m.Similarity)
		if src := sourceText(&pc, m.Sources); src != "" {
			line += " (" + src + ")"
		}
		lines = append(lines, line, "  original reasoning: "+sanitise(m.OriginalReasoning, maxLine))
		if m.RevisitCondition != "" {
			lines = append(lines, "  revisit when: "+sanitise(m.RevisitCondition, 200))
		}
	}
	if len(r.PriorMatches) > 0 {
		lines = append(lines, r.PriorMatches[0].Guidance, "Match basis: "+r.PriorMatches[0].MatchBasis+".")
	}
	if f := pc.footer(); f != "" {
		lines = append(lines, f)
	}
	return strings.Join(lines, "\n")
}

func renderImpact(raw []byte) string {
	var r gen.KnowledgeImpactResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var pc pathCounter
	lines := []string{fmt.Sprintf("changed: %d source files, %d documents; %d documents affected", len(r.Changed.Source), len(r.Changed.Docs), len(r.Impacted))}
	for i := range r.Impacted {
		d := &r.Impacted[i]
		if i == maxRows {
			lines = append(lines, fmt.Sprintf("... %d more in structuredContent", len(r.Impacted)-i))
			break
		}
		p := pc.show(d.Doc.Path)
		if p == "" {
			continue
		}
		line := fmt.Sprintf("%s %s %.2f", sanitise(string(d.Tier), 12), p, d.Confidence)
		if d.UpdatedInChange {
			line += " (updated in this change)"
		}
		lines = append(lines, line, "  via "+sanitise(d.Via, maxLine))
	}
	if g := r.Gate; g != nil {
		lines = append(lines, "documentation check ("+sanitise(string(g.Status), 20)+"): "+sanitise(g.Message, maxLine))
		for i, d := range g.Docs {
			if i == maxRows {
				lines = append(lines, fmt.Sprintf("... %d more in structuredContent", len(g.Docs)-i))
				break
			}
			if p := pc.show(d.Path); p != "" {
				lines = append(lines, "  needs a look: "+p+": "+sanitise(d.Reason, maxLine))
			}
		}
	}
	if f := pc.footer(); f != "" {
		lines = append(lines, f)
	}
	return strings.Join(lines, "\n")
}

func renderDocsForPaths(raw []byte) string {
	var r gen.KnowledgeDocsForPathsResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var pc pathCounter
	var lines []string
	for i := range r.Items {
		it := &r.Items[i]
		lines = append(lines, sanitise(it.Target, 160)+":")
		for _, d := range it.Docs {
			p := pc.show(d.Doc.Path)
			if p == "" {
				continue
			}
			line := fmt.Sprintf("  %s %s %q", sanitise(string(d.Tier), 12), p, sanitise(d.Doc.Title, 120))
			for _, m := range d.Mentions {
				line += fmt.Sprintf(" line %d", m.Line)
			}
			lines = append(lines, line)
		}
	}
	if len(r.Undocumented) > 0 {
		var u []string
		for _, t := range r.Undocumented {
			u = append(u, sanitise(t, 160))
		}
		lines = append(lines, "no documentation: "+strings.Join(u, ", "))
	}
	if f := pc.footer(); f != "" {
		lines = append(lines, f)
	}
	return strings.Join(lines, "\n")
}
