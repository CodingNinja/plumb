package instrules

import "plumb.app/backend/internal/engines/engine"

// The rule ids of this engine (one engine per rule).
var (
	RuleDeadReference          = engine.MustRuleID("instructions.dead_reference@2")
	RulePointsToSuperseded     = engine.MustRuleID("instructions.points_to_superseded@1")
	RuleConflict               = engine.MustRuleID("instructions.conflict@1")
	RuleDuplicateDrift         = engine.MustRuleID("instructions.duplicate_drift@1")
	RuleAbsoluteUnscoped       = engine.MustRuleID("instructions.absolute_unscoped@1")
	RuleAgentWrittenUnreviewed = engine.MustRuleID("instructions.agent_written_unreviewed@2")
	RuleStaleVsDecision        = engine.MustRuleID("instructions.stale_vs_decision@1")
	RuleNotBuiltYet            = engine.MustRuleID("instructions.not_built_yet@1")
)

// The thresholds, one named constant each.
const (
	// MinDriftBlockLines is the smallest block (span in lines, from the first to the last shared line) that is a
	// duplicated block.
	MinDriftBlockLines = 6
	// MinDriftAnchors is the fewest shared lines a duplicated block needs.
	MinDriftAnchors = 3
	// MaxDriftGap is the longest run of differing lines that still belongs to one block.
	MaxDriftGap = 3
	// MinAnchorLen is the shortest normalised line that can anchor a block (rules out "---", fences, "- test").
	MinAnchorLen = 12
	// MaxLineFiles is the most files a line may occur in to anchor a pair: a line in more files is boilerplate and
	// would make the pairing quadratic.
	MaxLineFiles = 64
	// MaxConflictBucket is the most directives of one lexicon category that are compared pairwise; beyond it the
	// rest are skipped and Stats.SkippedConflicts counts them.
	MaxConflictBucket = 600
	// MaxPairsPerRule bounds the findings of one rule from pair rules (conflict, drift).
	MaxPairsPerRule = 5000
	// MaxNotBuiltTargets is how many not-built targets a card's title, summary and fix prompt name before "and N
	// more".
	MaxNotBuiltTargets = 5
	// MaxNotBuiltEvidence bounds the evidence rows (one per mention) of one not-built card.
	MaxNotBuiltEvidence = 20
)

const (
	fixDead = "`{path}` line {line} refers to `{target}`, which no longer exists{renamed? \" (it now lives at `{renamed}`)\" : \"\"}. " +
		"Update or remove the reference so agents are not sent to a missing file."
	fixSuperseded = "`{path}` line {line} points to `{target}`, which is superseded{successor? \" by `{successor}`\" : \"\"}. " +
		"Point the instruction at the current document."
	fixConflict = "`{path}` line {line} and `{other}` line {other_line} give opposite instructions about {category}. " +
		"Decide which one is right, then fix or remove the other."
	fixDrift = "`{path}` line {line} and `{other}` repeat the same block, but {drifted} lines differ. " +
		"Keep one copy (import it with @path or link to it) so the two cannot drift further."
	fixAbsolute = "`{path}` line {line} states an absolute rule with no scope. Add where or when it applies " +
		"(a directory, a condition, an expiry) or confirm it is meant to hold everywhere."
	fixAgentWritten = "`{path}` {one? \"line {line} was\" : \"has {count} lines (lines {lines}) that were\"} written by an agent and no human commit has touched {one? \"it\" : \"them\"} since. " +
		"Review {one? \"it\" : \"each\"} and keep, reword or remove it."
	fixNotBuilt = "`{path}` names files that are not in the repository yet: {targets}{more? \" and {more} more\" : \"\"}. " +
		"For each one, either create it as planned or correct the path. Do not remove a path that is part of the plan."
	fixStale = "`{path}` line {line} says {directive}, but decision {decision} (`{decision_path}`) accepted {chosen} later. " +
		"Update the instruction to match the decision, or revisit the decision."
)

// The cards' plain-language title, body and done line (design/copy/finding-cards.md): the body is where and why it
// matters, a line break, then what to do. The fix prompts above are for an AI agent and keep exact positions.
const (
	titleDead = "{doc_name} points agents to a file that no longer exists: {target}"
	sumDead   = "Line {line} of `{path}` points to `{target}`, which is not in the repository{renamed? \" (it now lives at `{renamed}`)\" : \"\"}. " +
		"An AI agent that follows the instruction hits a dead end or guesses.\n" +
		"Update the instruction or remove it. This card closes by itself."
	titleSuperseded = "{doc_name} points agents to a document that was replaced: {target}"
	sumSuperseded   = "Line {line} of `{path}` points to `{target}`, which has been replaced{successor? \" by `{successor}`\" : \"\"}. " +
		"An AI agent that follows it reads outdated guidance.\n" +
		"Point the instruction at the current document. This card closes by itself."
	titleConflict = "{doc_name} and {other_name} give opposite instructions about {category}"
	sumConflict   = "Line {line} of `{path}` and line {other_line} of `{other}` disagree ({why}). An AI agent has to " +
		"guess which one to obey, and different agents may choose differently.\n" +
		"Decide which one is right, then fix or remove the other. This card closes by itself."
	titleDrift = "{doc_name} repeats a block from {other_name}, and the two copies now differ"
	sumDrift   = "Starting at line {line}, `{path}` has a block that also appears in `{other}`, but {differing} of its lines " +
		"no longer match. Agents that read one file get different rules from agents that read the other.\n" +
		"Keep one copy and import or link it from the other. This card closes by itself."
	titleAbsolute = "{doc_name} line {line} gives an always or never rule with no limits"
	sumAbsolute   = "Line {line} of `{path}` is written as a rule with no exception: no place it applies to, no condition and " +
		"no end date. Agents will follow it everywhere, including where it no longer makes sense.\n" +
		"Say where or when it applies, or confirm it is meant to hold everywhere. This card closes by itself once it has a scope."
	titleAgentWritten = "{doc_name} has {one? \"a rule written by an AI agent that nobody has reviewed, on line {line}\" : \"{count} rules written by an AI agent that nobody has reviewed\"}"
	sumAgentWritten   = "{one? \"Line {line} of `{path}` was\" : \"{count} lines of `{path}` were\"} last written by an agent, and no person has changed " +
		"{one? \"it\" : \"them\"} since{one? \"\" : \" (lines {lines})\"}. Agents treat instruction files as orders, so a mistaken line steers every later agent.\n" +
		"Read {one? \"the line\" : \"the file\"} and keep, reword or remove {one? \"it\" : \"each line\"}. This card closes by itself once a person has edited {one? \"it\" : \"them\"}."
	titleNotBuilt = "{doc_name} names {one? \"a file that is not in the repository yet: {target}\" : \"{count} files that are not in the repository yet\"}"
	sumNotBuilt   = "`{path}` tells agents to use {targets}{more? \" and {more} more\" : \"\"}. " +
		"{one? \"It is not in the repository, and it never was.\" : \"None of them is in the repository, and none ever was.\"}\n" +
		"{one? \"If it is planned, there is nothing to do: this card closes by itself once it is created. If it is a mistake, correct it, because an agent that follows it finds nothing.\" : " +
		"\"If they are planned, there is nothing to do: this card closes by itself as they are created. If one is a mistake, correct it, because an agent that follows it finds nothing.\"}"
	titleStale = "{doc_name} line {line} goes against decision {decision}"
	sumStale   = "Line {line} of `{path}` says {directive}, but decision {decision} (`{decision_path}`), made later, chose " +
		"{chosen}. Agents will follow the older instruction instead of the decision.\n" +
		"Update the instruction to match the decision, or revisit the decision. This card closes by itself."
)

// Rules returns the catalogue entries of the eight rules. All are English-only (directives are not extracted from
// other languages).
func Rules() []engine.Rule {
	en := []string{"en"}
	mk := func(id engine.RuleID, sev engine.Severity, basis engine.Basis, label, desc, title, summary, fix string) engine.Rule {
		return engine.Rule{
			ID: id, Pack: engine.PackCore, Category: engine.CategoryInstructions, DefaultSeverity: sev, Basis: basis,
			Languages: en, Label: label, Description: desc, TitleTemplate: title, SummaryTemplate: summary, FixPromptTemplate: fix,
		}
	}
	return []engine.Rule{
		mk(RuleDeadReference, engine.High, engine.Observed, "Instruction that points to a missing file", "An instruction file mentions a file or folder that no longer exists.", titleDead, sumDead, fixDead),
		mk(RulePointsToSuperseded, engine.High, engine.Inferred, "Instruction that points to a replaced document", "An instruction file points to a document that a newer one has replaced.", titleSuperseded, sumSuperseded, fixSuperseded),
		mk(RuleConflict, engine.Medium, engine.Inferred, "Instructions that contradict each other", "Two instruction files give opposite directions about the same thing.", titleConflict, sumConflict, fixConflict),
		mk(RuleDuplicateDrift, engine.Info, engine.Observed, "Copied instructions that now differ", "A block of instructions appears in two files and the copies no longer match.", titleDrift, sumDrift, fixDrift),
		mk(RuleAbsoluteUnscoped, engine.Low, engine.Observed, "Always or never rule with no limits", "An instruction gives an always-or-never rule with no place, condition or end date.", titleAbsolute, sumAbsolute, fixAbsolute),
		mk(RuleAgentWrittenUnreviewed, engine.Low, engine.Observed, "Agent-written instruction nobody reviewed", "An AI agent wrote a line in an instruction file and no person has checked it.", titleAgentWritten, sumAgentWritten, fixAgentWritten),
		mk(RuleStaleVsDecision, engine.Medium, engine.Inferred, "Instruction that goes against a later decision", "An instruction says one thing, but a decision made later chose another.", titleStale, sumStale, fixStale),
		mk(RuleNotBuiltYet, engine.Info, engine.Observed, "Instruction that names a file not created yet", "An instruction file names files or folders that have never been in the repository. This is usual while a project is still being built.", titleNotBuilt, sumNotBuilt, fixNotBuilt),
	}
}
