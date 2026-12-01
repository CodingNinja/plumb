package attention

import "math"

// The reach terms (decisions/pp-11-reach.md). Reach says how much depends on the item's document, 1 to 100, so
// Today can rank by consequence. It reads facts the derive pass already holds (links@1 edges, intent); nothing is
// computed per request, per commit or from history.
const (
	// ReachBase is the reach of a known document nothing depends on.
	ReachBase = 1
	// ReachInboundFactor and ReachInboundMax shape min(ReachInboundMax, ReachInboundFactor*log2(1+inbound)): the
	// number of other documents that link here, with diminishing returns (7 links give 24, 31 give 40).
	ReachInboundFactor = 8.0
	ReachInboundMax    = 40.0
	// ReachRootLinked is added when a root document (README, docs index, agent instruction file) links here.
	ReachRootLinked = 25
	// ReachAgentContext is added when the document is itself an agent instruction file: agents read it every
	// session.
	ReachAgentContext = 34
	// ReachSystemFactor and ReachSystemMax shape min(ReachSystemMax, ReachSystemFactor*log2(1+dependents)): the
	// number of other systems that depend on the document's system, with diminishing returns (1 system gives 6,
	// 3 give 12, 6 or more give the cap). Deliberately small: a document in a central system matters more, but
	// less than a document many documents point at.
	ReachSystemFactor = 6.0
	ReachSystemMax    = 15.0
	// ReachBriefing is added when the agent briefing names the document (read first, a decision, active work or a
	// system's main document): agents are told to start from it. About what a document with nine inbound links
	// gets, so a briefing document outranks a leaf and stays below a heavily linked one. Agent instruction files
	// are in the briefing too but already have ReachAgentContext, so they do not get both.
	ReachBriefing = 12
	// ReachMax is the clamp.
	ReachMax = 100
)

// IntentAgentInstructions is the intent of the files agents load as their standing context.
const IntentAgentInstructions = "agent_instructions"

// Reach returns the reach of a document, 1 to ReachMax: ReachBase, plus the inbound-link term, plus ReachRootLinked
// when a root document links to it, plus ReachAgentContext for an agent instruction file, plus the system term
// (other systems depend on its system), plus ReachBriefing when the agent briefing names it (not for an agent
// instruction file, which has ReachAgentContext); clamped. A nil document has no reach (0: unknown).
func Reach(d *Doc) int {
	if d == nil {
		return 0
	}
	r := float64(ReachBase) + math.Min(ReachInboundMax, ReachInboundFactor*math.Log2(1+float64(max(d.Inbound, 0))))
	if d.RootLinked {
		r += ReachRootLinked
	}
	if d.Intent == IntentAgentInstructions {
		r += ReachAgentContext
	}
	r += math.Min(ReachSystemMax, ReachSystemFactor*math.Log2(1+float64(max(d.SystemDependents, 0))))
	if d.InBriefing && d.Intent != IntentAgentInstructions {
		r += ReachBriefing
	}
	return min(ReachMax, int(math.Round(r)))
}
