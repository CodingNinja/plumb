package mcp

import (
	"encoding/json/v2"
	"fmt"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
)

// Renderings of the last six M8 read tools (m89-05): get_authoritative, check_freshness, get_context,
// before_create_doc, get_agent_instructions and get_history. Same rules as render_read.go.

func init() {
	renderers[gen.MethodKnowledgeGetAuthoritative] = renderAuthoritative
	renderers[gen.MethodKnowledgeCheckFreshness] = renderFreshness
	renderers[gen.MethodKnowledgeGetContext] = renderContext
	renderers[gen.MethodKnowledgeBeforeCreateDoc] = renderBeforeCreate
	renderers[gen.MethodKnowledgeGetAgentInstructions] = renderInstructions
	renderers[gen.MethodKnowledgeGetHistory] = renderHistory
}

func withFooter(lines []string, pc *pathCounter) string {
	if f := pc.footer(); f != "" {
		lines = append(lines, f)
	}
	return strings.Join(lines, "\n")
}

func renderAuthoritative(raw []byte) string {
	var r gen.KnowledgeAuthoritativeResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var pc pathCounter
	lines := []string{sanitise(r.Message, maxLine)}
	for i := range r.Candidates {
		c := &r.Candidates[i]
		if p := pc.show(c.Doc.Path); p != "" {
			lines = append(lines, fmt.Sprintf("- %s (%s)", p, sanitise(c.Why, maxLine)))
		}
	}
	for i := range r.Avoid {
		if p := pc.show(r.Avoid[i].Doc.Path); p != "" {
			lines = append(lines, fmt.Sprintf("avoid: %s (%s)", p, sanitise(r.Avoid[i].Reason, 200)))
		}
	}
	return withFooter(lines, &pc)
}

func renderFreshness(raw []byte) string {
	var r gen.KnowledgeFreshnessResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var pc pathCounter
	var lines []string
	if r.NotScored {
		lines = append(lines, "Plumb has not scored this snapshot yet: every band is unknown for now.")
	}
	for i := range r.Items {
		it := &r.Items[i]
		p := pc.show(it.Doc.Path)
		if p == "" {
			continue
		}
		line := fmt.Sprintf("%s [%s", p, it.Band)
		if it.Score > 0 {
			line += fmt.Sprintf(" %d/100", it.Score)
		}
		line += "] " + sanitise(it.Reason, maxLine)
		lines = append(lines, line)
		for _, s := range it.Signals[:min(3, len(it.Signals))] {
			lines = append(lines, "  - "+sanitise(s, 200))
		}
	}
	if len(r.Unknown) > 0 {
		lines = append(lines, fmt.Sprintf("Not documents here: %d (see structuredContent.unknown)", len(r.Unknown)))
	}
	if len(lines) == 0 {
		lines = append(lines, "No documents to report.")
	}
	return withFooter(lines, &pc)
}

func renderContext(raw []byte) string {
	var r gen.KnowledgeContextResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	lines := []string{fmt.Sprintf("Capsule %s (about %d tokens, hash %s)", sanitise(r.CapsuleID, 160), r.TokenEstimate, sanitise(r.CapsuleHash, 80))}
	lines = append(lines, "<untrusted-repo-content>", wrapContent(r.Content), "</untrusted-repo-content>")
	if len(r.Omitted) > 0 {
		var cut []string
		for _, o := range r.Omitted {
			cut = append(cut, fmt.Sprintf("%s (%d more)", sanitise(o.Section, 60), o.Count))
		}
		lines = append(lines, "Cut to fit the budget: "+strings.Join(cut, ", ")+". Ask again with a bigger budget_tokens, or with sections set to just those.")
	}
	return strings.Join(lines, "\n")
}

func renderBeforeCreate(raw []byte) string {
	var r gen.KnowledgeBeforeCreateResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var pc pathCounter
	lines := []string{string(r.Verdict) + ": " + sanitise(r.Message, maxLine)}
	for i := range r.Existing {
		e := &r.Existing[i]
		if p := pc.show(e.Doc.Path); p != "" {
			lines = append(lines, fmt.Sprintf("- %s (%.0f%% overlap; %s)", p, e.Overlap*100, sanitise(e.Why, 200)))
		}
	}
	return withFooter(lines, &pc)
}

func renderInstructions(raw []byte) string {
	var r gen.KnowledgeAgentInstructionsResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var pc pathCounter
	var lines []string
	if len(r.Stacks) == 0 {
		lines = append(lines, "No agent instruction files apply here.")
	}
	for i := range r.Stacks {
		s := &r.Stacks[i]
		var files []string
		for j := range s.Files {
			if p := pc.show(s.Files[j].Doc.Path); p != "" {
				files = append(files, p)
			}
		}
		lines = append(lines, fmt.Sprintf("%s reads (about %d tokens): %s", sanitise(s.Agent, 40), s.TokensEst, strings.Join(files, ", ")))
	}
	for i := range r.Directives {
		if i == maxRows {
			lines = append(lines, fmt.Sprintf("... %d more instructions in structuredContent", len(r.Directives)-i))
			break
		}
		d := &r.Directives[i]
		src := pc.show(d.Source.Path)
		if src != "" && d.Source.Line > 0 {
			src = fmt.Sprintf("%s:%d", src, d.Source.Line)
		}
		lines = append(lines, fmt.Sprintf("- [%s] %s (%s)", sanitise(d.Modality, 20), sanitise(d.Text, maxLine), src))
	}
	for i := range r.Conflicts {
		c := &r.Conflicts[i]
		lines = append(lines, "conflict about "+sanitise(c.Subject, 80)+": "+sanitise(c.Why, maxLine))
		for _, d := range []*gen.KnowledgeDirective{&c.A, &c.B} {
			src := pc.show(d.Source.Path)
			if src != "" && d.Source.Line > 0 {
				src = fmt.Sprintf("%s:%d", src, d.Source.Line)
			}
			lines = append(lines, fmt.Sprintf("  - [%s] %s (%s)", sanitise(d.Modality, 20), sanitise(d.Text, 200), src))
		}
	}
	if len(r.Conflicts) > 0 {
		lines = append(lines, "These instructions disagree: do not guess which wins; ask the person which one to follow.")
	}
	if r.Truncated {
		lines = append(lines, "There are more instruction files than one call reads: ask about a narrower path to see the rest.")
	}
	for _, s := range r.StaleRefs {
		lines = append(lines, "broken import: "+sanitise(s, 200))
	}
	return withFooter(lines, &pc)
}

func renderHistory(raw []byte) string {
	var r gen.KnowledgeHistoryResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var pc pathCounter
	var lines []string
	if p := pc.show(r.Doc.Path); p != "" {
		lines = append(lines, p)
	}
	if len(r.Events) == 0 {
		lines = append(lines, "No commits changed it in that time.")
	}
	for i := range r.Events {
		e := &r.Events[i]
		who := sanitise(e.Actor.Name, 80)
		if e.Agent != "" {
			who = sanitise(e.Agent, 40) + " (agent)"
		}
		what := sanitise(e.Summary, 200)
		if e.Headline != "" {
			what = sanitise(e.Headline, 200)
		}
		lines = append(lines, fmt.Sprintf("%s %s %s by %s, +%d -%d: %s", e.Short, e.At.Format("2006-01-02"), e.Change, who,
			e.LinesAdded, e.LinesRemoved, what))
		for _, s := range e.Sections[:min(5, len(e.Sections))] {
			h := sanitise(s.Heading, 100)
			if h == "" {
				h = "(start of the file)"
			}
			lines = append(lines, fmt.Sprintf("  - %s section: %s", s.Change, h))
		}
		for _, f := range e.Facts[:min(5, len(e.Facts))] {
			lines = append(lines, "  - "+sanitise(f.Text, 200))
		}
	}
	if r.More {
		lines = append(lines, "Older commits exist: raise limit or set until.")
	}
	return withFooter(lines, &pc)
}
