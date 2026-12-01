package factcheck

import "plumb.app/backend/internal/engines/engine"

// Rule ids.
var (
	RuleCommandMismatch   = engine.MustRuleID("instructions.command_mismatch@1")
	RuleToolchainMismatch = engine.MustRuleID("consistency.toolchain_mismatch@1")
)

// Intents the rules look at.
const (
	IntentAgentInstructions = "agent_instructions"
	IntentGuideSetup        = "guide_setup"
	IntentReadme            = "readme"
)

// Reasons a command is a mismatch (evidence detail).
const (
	ReasonWrongPackageManager = "wrong_package_manager"
	ReasonMissingTarget       = "missing_target"
)

// Limits (scale rule: bounded work per document).
const (
	// MaxScanBytes bounds the bytes scanned per document for version claims.
	MaxScanBytes = 1 << 20
	// MaxLineBytes bounds the length of a line a claim is looked for in.
	MaxLineBytes = 2048
	// MaxClaimsPerDoc bounds the version-claim findings per document.
	MaxClaimsPerDoc = 20
)

const (
	cmdTitle   = "{doc_name} tells readers to run `{command}`, which does not work in this repository"
	cmdSummary = "Line {line} of `{doc_path}` says to run `{command}`, but {why}. Anyone following it, a person or an " +
		"AI agent, gets an error.\n" +
		"Fix the command, or add what it needs. This card closes by itself."
	cmdFix = "{doc_path} line {line} tells the reader to run `{command}` ({reason}). {hint} Fix the command or add " +
		"what it needs. When done, the finding will close automatically."
	tcTitle   = "{doc_name} says {tool} {claimed}, but {fact_path} says {fact_value}"
	tcSummary = "Line {line} of `{doc_path}` says {tool} {claimed}, while `{fact_path}` says {fact_value}. Someone who sets " +
		"up from the document installs the wrong version, and builds may fail or behave differently.\n" +
		"Update whichever of the two is out of date. This card closes by itself."
	tcFix = "{doc_path} line {line} claims {tool} {claimed}, while `{fact_key}` in {fact_path} is {fact_value}. " +
		"Update whichever is out of date. When done, the finding will close automatically."
)

// Rules is the engine's catalogue contribution. Severity is medium; agent files get high from the engine.
func Rules() []engine.Rule {
	return []engine.Rule{
		{
			ID: RuleCommandMismatch, Label: "Command that does not work here", Description: "A document tells readers to run a command that does not work in this repository, for example a script or tool that is missing.", Pack: engine.PackCore, Category: engine.CategoryInstructions,
			DefaultSeverity: engine.Medium, Basis: engine.Observed,
			TitleTemplate: cmdTitle, SummaryTemplate: cmdSummary, FixPromptTemplate: cmdFix,
		},
		{
			ID: RuleToolchainMismatch, Label: "Setup names the wrong version", Description: "A document names a tool version that differs from what the project's own files require.", Pack: engine.PackCore, Category: engine.CategoryConsistency,
			DefaultSeverity: engine.Medium, Basis: engine.Observed,
			TitleTemplate: tcTitle, SummaryTemplate: tcSummary, FixPromptTemplate: tcFix,
		},
	}
}
