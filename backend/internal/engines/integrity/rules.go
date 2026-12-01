package integrity

import "plumb.app/backend/internal/engines/engine"

// The five finding rules of §10.5.
var (
	RuleBrokenLink       = engine.MustRuleID("integrity.broken_link@1")
	RuleBrokenAnchor     = engine.MustRuleID("integrity.broken_anchor@1")
	RuleCaseMismatch     = engine.MustRuleID("integrity.case_mismatch@1")
	RuleLinkToRenamed    = engine.MustRuleID("integrity.link_to_renamed@1")
	RuleMissingReference = engine.MustRuleID("integrity.missing_reference@1")
)

// Thresholds, one constant each (UI copy references the constants).
const (
	// MaxSuggestionDistanceShare is the largest edit distance, as a share of the longer name, at which an existing
	// path or anchor is offered as the suggestion for a missing one: "hardware-matrix.md" is 7 edits (37%) from
	// "hardware-support.md", a typo is 1.
	MaxSuggestionDistanceShare = 0.5
	// MaxRawChars bounds the link text quoted in a title or fix prompt.
	MaxRawChars = 120
)

// The intents that make a missing reference high severity (§10.5), the intent whose documents are skipped (M5 owns
// them) and the authority label that also makes it high.
const (
	IntentArchitecture      = "architecture"
	IntentSpecification     = "specification"
	IntentAPIReference      = "api_reference"
	IntentAgentInstructions = "agent_instructions"
	AuthoritySourceOfTruth  = "source_of_truth"
)

// The link kinds the engine treats as links (a broken one is broken_link, broken_anchor, case_mismatch or
// link_to_renamed) and as mentions (a missing one is missing_reference). Other kinds (url_mention, command_mention)
// are not this engine's.
const (
	KindPathMention   = "path_mention"
	KindSymbolMention = "symbol_mention"
)

// The link statuses the engine reacts to (the values of link_resolutions.status).
const (
	StatusMissingFile   = "missing_file"
	StatusMissingAnchor = "missing_anchor"
	StatusCaseMismatch  = "case_mismatch"
	StatusMissingSymbol = "missing_symbol"
)

// The copy follows design/copy/finding-cards.md: the title says what is wrong, subject first; the summary says where
// and why it matters, then one "done" line after the newline. The fix prompts are for an AI agent and keep their
// exact positions (bytes) and rule words.
const (
	brokenLinkTitle   = "{doc_name} links to a file that doesn't exist: {target}"
	brokenLinkSummary = "Line {line} links to `{target}`, but there is no such file. Anyone who follows the link, a person " +
		"or an AI agent, hits a dead end.{suggestion? \" The closest existing file is `{suggestion}`.\" : \"\"}\n" +
		"Point the link at the right file, or remove it. This card closes by itself."
	brokenLinkFix = "In {doc_path}:{line} (bytes {start_byte}-{end_byte}), the link `{raw}` points to `{target}`, which " +
		"does not exist. {suggestion? \"The closest existing file is `{suggestion}`: use it if it is the intended " +
		"target.\" : \"No close match exists in the repository: point the link at the right document or remove it.\"} " +
		"Update the link and any text that describes it. Don't create a new document. When done, the finding will close automatically."

	brokenAnchorTitle   = "{doc_name} links to a section that doesn't exist: {target}"
	brokenAnchorSummary = "Line {line} links to `{target}`, but that document has no section with that name, so the link " +
		"lands in the wrong place.{suggestion? \" The closest section is `{suggestion}`.\" : \"\"}\n" +
		"Point the link at a section that exists, or drop the section part. This card closes by itself."
	brokenAnchorFix = "In {doc_path}:{line} (bytes {start_byte}-{end_byte}), the link `{raw}` points to `{target}`, " +
		"but that document has no such heading. {suggestion? \"The closest heading is `{suggestion}`: use it if it is the " +
		"intended section.\" : \"No close heading exists: point the link at the right section or remove the fragment.\"} " +
		"Update the link. When done, the finding will close automatically."

	caseMismatchTitle   = "{doc_name} links to {target} with the wrong capital letters"
	caseMismatchSummary = "Line {line} writes `{target}`, but the file is called `{suggestion}`. The link works on a Mac " +
		"and breaks on GitHub and Linux, where capital letters matter.\n" +
		"Spell it exactly as `{suggestion}`. This card closes by itself."
	caseMismatchFix = "In {doc_path}:{line} (bytes {start_byte}-{end_byte}), the link `{raw}` names `{target}`, but the " +
		"file is `{suggestion}`. The link works on a case-insensitive disk and breaks on GitHub and Linux. Change the " +
		"link to the exact-case path `{suggestion}`. When done, the finding will close automatically."

	linkToRenamedTitle   = "{doc_name} links to a file that was renamed: {target}"
	linkToRenamedSummary = "Line {line} links to `{target}`, which has been renamed to `{suggestion}`. The old link is a " +
		"dead end for anyone who follows it, a person or an AI agent.\n" +
		"Change the link to `{suggestion}`. This card closes by itself."
	linkToRenamedFix = "In {doc_path}:{line} (bytes {start_byte}-{end_byte}), the link `{raw}` points to `{target}`, " +
		"which was renamed. It now lives at `{suggestion}`. Update the link to `{suggestion}` and any text that " +
		"describes it. Don't create a new document. When done, the finding will close automatically."

	// {thing} is "file" or "code name" (a mentioned symbol).
	missingReferenceTitle   = "{doc_name} mentions a {thing} that was deleted: {target}"
	missingReferenceSummary = "Line {line} mentions `{target}`, which was removed from git on {date} (commit {commit}).{more? \" It is also mentioned on {lines}.\" : \"\"}" +
		"{renamed_to? \" It now lives at `{renamed_to}`.\" : \"\"}" +
		"{candidate? \" Its replacement appears to be `{candidate}`.\" : \"\"}" +
		" Anyone following the mention, a person or an AI agent, hits a dead end.\n" +
		"Update or remove the mention. This card closes by itself."
	missingReferenceFix = "In {doc_path}:{line} (bytes {start_byte}-{end_byte}), the document references `{target}`, " +
		"which was deleted in {commit} ({date}).{more? \" It is also mentioned on {lines}.\" : \"\"}" +
		"{renamed_to? \" It now lives at `{renamed_to}`.\" : \"\"}" +
		"{candidate? \" Its replacement appears to be `{candidate}` (a file of the same name in another folder).\" : \"\"}" +
		"{no_replacement? \" No replacement was found.\" : \"\"} Update the reference and any text that describes it. " +
		"Don't create a new document. When done, the finding will close automatically."
)

// Rules returns the catalogue entries of the five rules (§10.5). The severity of missing_reference is the default
// (medium); the engine raises it to high by intent and authority.
func Rules() []engine.Rule {
	mk := func(id engine.RuleID, sev engine.Severity, label, desc, title, summary, fix string) engine.Rule {
		return engine.Rule{
			ID: id, Pack: engine.PackCore, Category: engine.CategoryIntegrity, DefaultSeverity: sev,
			Basis: engine.Observed, Label: label, Description: desc, TitleTemplate: title, SummaryTemplate: summary, FixPromptTemplate: fix,
		}
	}
	return []engine.Rule{
		mk(RuleBrokenLink, engine.Medium, "Link to a missing file", "A link points to a file that does not exist.", brokenLinkTitle, brokenLinkSummary, brokenLinkFix),
		mk(RuleBrokenAnchor, engine.Low, "Link to a missing section", "A link points to a heading that is not in the document it names.", brokenAnchorTitle, brokenAnchorSummary, brokenAnchorFix),
		mk(RuleCaseMismatch, engine.Medium, "Link with the wrong capital letters", "A link spells a file name with different capital letters than the real file, which works on some computers and not on others.", caseMismatchTitle, caseMismatchSummary, caseMismatchFix),
		mk(RuleLinkToRenamed, engine.Medium, "Link to a renamed file", "A link still uses a file's old name after the file was renamed.", linkToRenamedTitle, linkToRenamedSummary, linkToRenamedFix),
		mk(RuleMissingReference, engine.Medium, "Mention of a deleted file", "A document mentions a file or folder that was deleted.", missingReferenceTitle, missingReferenceSummary, missingReferenceFix),
	}
}
