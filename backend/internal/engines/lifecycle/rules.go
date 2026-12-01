package lifecycle

import "plumb.app/backend/internal/engines/engine"

// The rule ids. RuleSupersedes is an edge-only rule (it lives in the lifecycle engine's Spec.Rules); the finding
// rule RulePlanCompleted is in the catalogue (Rules).
var (
	RuleSupersedes    = engine.MustRuleID("lifecycle.supersedes@1")
	RulePlanCompleted = engine.MustRuleID("lifecycle.plan_probably_completed@1")
)

// The thresholds of the plan completion rule (§10.6): completion >= CompletionMin and no change for
// UnchangedDaysMin days, measured from the document's last-change commit to the snapshot tip's commit.
const (
	CompletionMin    = 0.9
	UnchangedDaysMin = 30
	secondsPerDay    = 86400
)

// FutureModalMin is the future-modal ratio above which a document with no stronger signal has the future stance
// (the same 0.15 as the intent engine's design_proposal cue, §10.7).
const FutureModalMin = 0.15

// ArchiveDirs are the directory names that make a document archived (§10.7: archive/ old/ deprecated/ attic/
// _archive/), matched against every directory of the path, case-insensitively.
var ArchiveDirs = [...]string{"archive", "old", "deprecated", "attic", "_archive"}

// The stance values (snapshot_documents.stance).
const (
	StanceCurrent = "current"
	StanceFuture  = "future"
	StancePast    = "past"
	StanceMixed   = "mixed"
)

// The lifecycle_base values (snapshot_documents.lifecycle_base).
const (
	Active     = "active"
	Completed  = "completed"
	Superseded = "superseded"
	Archived   = "archived"
	Historical = "historical"
)

// The basis strings of results that carry no detail. A basis with a detail is "<prefix>: <detail>".
const (
	// BasisPlanCompletion is the lifecycle_base_basis of a plan completed by the §10.6 rule; the finding engine
	// emits plan_probably_completed for exactly these documents.
	BasisPlanCompletion = "plan completion"
	BasisDefault        = "default"
	BasisModality       = "modality ratio"
	BasisIntent         = "intent"
	BasisArchivePath    = "archive path"
	BasisFrontmatter    = "frontmatter"
	BasisSupersession   = "supersession"
	BasisStancePast     = "stance past"
)

const (
	titleTemplate   = "{path} looks finished: {checked} of {total} tasks are ticked off"
	summaryTemplate = "Nobody has changed it for {days} days. A finished plan that still sits with the current documents " +
		"looks like live guidance to readers and AI agents.\n" +
		"Archive it or set its status to completed, or add the work that is still left. This card closes by itself."
	fixPromptTemplate = "{path} has {checked} of {total} tasks checked and has not changed for {days} days. If the " +
		"work is done, move it to an archive folder or set its frontmatter status to completed; if not, update the plan."
)

// Rules returns the catalogue entry of lifecycle.plan_probably_completed@1: an observed fact (task counts and a
// commit age), info severity, never automatic (§10.6).
func Rules() []engine.Rule {
	return []engine.Rule{{
		ID: RulePlanCompleted, Label: "Plan that looks finished", Description: "A plan or to-do document has nearly all its tasks ticked off and has not changed for a while.", Pack: engine.PackCore, Category: engine.CategoryLifecycle,
		DefaultSeverity: engine.Info, Basis: engine.Observed,
		TitleTemplate: titleTemplate, SummaryTemplate: summaryTemplate, FixPromptTemplate: fixPromptTemplate,
	}}
}
