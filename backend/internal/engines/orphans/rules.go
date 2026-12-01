package orphans

import "plumb.app/backend/internal/engines/engine"

// The rules of §10.5.
var (
	RuleNoInbound              = engine.MustRuleID("orphan.no_inbound@1")
	RuleUnreachable            = engine.MustRuleID("orphan.unreachable@1")
	RuleTemporaryNeverFinalise = engine.MustRuleID("lifecycle.temporary_never_finalised@1")
)

// Thresholds, one constant each (UI copy references the constants).
const (
	// MaxHops is how many links from a root a document may be and still count as reachable (§10.5: 3 hops).
	MaxHops = 3
	// TemporaryMaxAgeDays is how long a session note or investigation may stay unchanged before it counts as never
	// finalised (§10.5: more than 30 days before as_of).
	TemporaryMaxAgeDays = 30
	// MsPerDay converts the day count to Unix milliseconds (L2 arithmetic is in ms).
	MsPerDay = 86_400_000
)

// The intents the engine knows by name (the values of snapshot_documents.intent).
const (
	IntentChangelog          = "changelog"
	IntentAgentInstructions  = "agent_instructions"
	IntentReadme             = "readme"
	IntentGeneratedReference = "generated_reference"
	IntentLFSPointer         = "lfs_pointer"
	IntentSessionNotes       = "session_notes"
	IntentInvestigation      = "investigation"
)

const (
	noInboundTitle   = "{doc_name} isn't linked from anywhere"
	noInboundSummary = "No document, instruction file or code comment points to {doc_path}, so readers will not find it " +
		"and AI agents will not know it exists.\n" +
		"Link it from the page that should lead to it, or archive it if nothing needs it. This card closes by itself."
	noInboundFix = "{doc_path} has no inbound link from any document, instruction file or code comment. Decide what it " +
		"is for: link it from the document that should lead to it (a README, an index or a related guide), or archive " +
		"it if nothing needs it. Don't create a new document. When done, the finding will close automatically."

	unreachableTitle   = "{doc_name} is hard to find from the README"
	unreachableSummary = "Starting from the README, the docs index or the navigation, {distance? \"the shortest route to " +
		"{doc_path} is {distance} links, and more than {hops} is hard to follow\" : \"there is no way to reach {doc_path} " +
		"by following links\"}. Readers and AI agents are unlikely to get there.\n" +
		"Link it from a page closer to the README, or archive it. This card closes by itself."
	unreachableFix = "{doc_path} cannot be reached from the README, the docs index, the navigation or the instruction " +
		"files within {hops} links.{distance? \" The shortest path found is {distance} links long.\" : \" No path from " +
		"them exists.\"} Link it from a document closer to the entry points, or archive it if nothing needs it. " +
		"When done, the finding will close automatically."

	temporaryTitle   = "{doc_name} looks like a forgotten working note"
	temporarySummary = "{doc_path} is a working note that nobody has changed for {days} days and that no document links " +
		"to. Anything useful in it is probably stuck there.\n" +
		"Move what still matters into a lasting document and archive this one, or delete it. This card closes by itself."
	temporaryFix = "{doc_path} is a temporary document ({intent}) that has not changed for {days} days and that no " +
		"document links to. Fold what is still useful into a lasting document and archive this one, or delete it if " +
		"nothing in it is needed. When done, the finding will close automatically."
)

// Rules is the engine's catalogue contribution.
func Rules() []engine.Rule {
	mk := func(id engine.RuleID, cat engine.Category, sev engine.Severity, label, desc, title, summary, fix string) engine.Rule {
		return engine.Rule{
			ID: id, Pack: engine.PackCore, Category: cat, DefaultSeverity: sev, Basis: engine.Observed,
			Label: label, Description: desc, TitleTemplate: title, SummaryTemplate: summary, FixPromptTemplate: fix,
		}
	}
	return []engine.Rule{
		mk(RuleNoInbound, engine.CategoryOrphan, engine.Low, "Document nothing links to", "No document, instruction file or code comment links to it, so readers will not find it.", noInboundTitle, noInboundSummary, noInboundFix),
		mk(RuleUnreachable, engine.CategoryOrphan, engine.Info, "Document that is hard to find", "Following links from the README or the docs index takes many steps, or never gets there.", unreachableTitle, unreachableSummary, unreachableFix),
		mk(RuleTemporaryNeverFinalise, engine.CategoryLifecycle, engine.Info, "Forgotten working note", "A working note has not changed for a long time and no document links to it.", temporaryTitle, temporarySummary, temporaryFix),
	}
}

// The document types a model gives each document, once (stored per content hash).
const (
	DocTypeSpec     = "spec"
	DocTypeDecision = "decision"
	DocTypePlan     = "plan"
	DocTypeLog      = "log"
	DocTypeHandoff  = "handoff"
	DocTypeReadme   = "readme"
	DocTypeNote     = "note"
)

// DocTypes lists every type, in the order shown to the model.
var DocTypes = []string{DocTypeSpec, DocTypeDecision, DocTypePlan, DocTypeLog, DocTypeHandoff, DocTypeReadme, DocTypeNote}
