package mcp

import (
	"encoding/json/v2"
	"fmt"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
)

// Renderings of the M8 write tools (m89-06). Every one starts by saying nothing was written: the submission waits
// for a person to review it. Prior and refuted matches follow with their static guidance; they inform, never block.

func init() {
	renderers[gen.MethodKnowledgeProposeChange] = renderProposeChange
	renderers[gen.MethodKnowledgeRegisterDecision] = renderRegisterDecision
	renderers[gen.MethodKnowledgeSupersede] = renderSupersede
	renderers[gen.MethodKnowledgeReportSession] = renderReportSession
}

const queuedLine = "Queued for review: nothing was written. A person reviews it in Plumb."

func priorLines(ms []gen.KnowledgePriorMatch) []string {
	var out []string
	for i := range ms {
		m := &ms[i]
		out = append(out, fmt.Sprintf("Prior %s %s (%s): %s. Reasoning: %s", m.Kind, sanitise(m.ID, 60), m.Status,
			sanitise(m.Title, maxLine), sanitise(m.OriginalReasoning, maxLine)))
		if i == len(ms)-1 {
			out = append(out, m.Guidance)
		}
	}
	return out
}

func refutedLines(ms []gen.KnowledgeRefutedMatch) []string {
	var out []string
	for i := range ms {
		m := &ms[i]
		line := fmt.Sprintf("Refuted by a person: %q (%s)", sanitise(m.Statement, maxLine), sanitise(m.Reason, maxLine))
		if m.CorrectStatement != "" {
			line += "; correct: " + sanitise(m.CorrectStatement, maxLine)
		}
		out = append(out, line)
		if i == len(ms)-1 {
			out = append(out, m.Guidance)
		}
	}
	return out
}

func renderProposeChange(raw []byte) string {
	var r gen.KnowledgeProposeChangeResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	lines := []string{queuedLine, "proposal " + r.ProposalID + " · " + r.ReviewURL}
	if r.Duplicate {
		lines = append(lines, "Same idempotency_key as an earlier call: that proposal is returned, no new one queued.")
	}
	if r.AppliesCleanly {
		lines = append(lines, "The change fits the file as it is now.")
	} else {
		lines = append(lines, "The change does NOT fit the file as it is now (the file changed, or the patch context is wrong): re-read the file and propose again.")
	}
	for _, w := range r.AuthorityWarnings {
		lines = append(lines, "Warning: "+sanitise(w, maxLine))
	}
	lines = append(lines, priorLines(r.PriorMatches)...)
	return strings.Join(append(lines, refutedLines(r.RefutedMatches)...), "\n")
}

func renderRegisterDecision(raw []byte) string {
	var r gen.KnowledgeRegisterDecisionResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	lines := []string{queuedLine, fmt.Sprintf("decision %s (basis %s, proposal %s)", r.DecisionKey, r.Basis, r.ProposalID)}
	for _, d := range r.Duplicates {
		lines = append(lines, fmt.Sprintf("Already waiting for review with the same title: %s %q", d.ProposalID, sanitise(d.Title, maxLine)))
	}
	lines = append(lines, priorLines(r.PriorMatches)...)
	return strings.Join(append(lines, refutedLines(r.RefutedMatches)...), "\n")
}

func renderSupersede(raw []byte) string {
	var r gen.KnowledgeSupersedeResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	e := r.EffectPreview
	lines := []string{
		queuedLine, "submission " + r.SubmissionID,
		fmt.Sprintf("If accepted: %d documents link to the old one; %d agent instruction files point to it.",
			e.InboundLinksToOld, len(e.InstructionFilesPointingToOld)),
	}
	var pc pathCounter
	for _, p := range e.InstructionFilesPointingToOld {
		if s := pc.show(p); s != "" {
			lines = append(lines, "  "+s)
		}
	}
	if f := pc.footer(); f != "" {
		lines = append(lines, f)
	}
	return strings.Join(lines, "\n")
}

func renderReportSession(raw []byte) string {
	var r gen.KnowledgeReportSessionResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	lines := []string{"Session report recorded for review (" + r.ProposalID + ").", "Gate: " + r.Gate.Status + ". " + r.Gate.Message}
	return strings.Join(append(lines, refutedLines(r.RefutedMatches)...), "\n")
}
