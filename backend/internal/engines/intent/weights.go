package intent

// Evidence weights (§10.7 table).
const (
	// WeightFrontmatter is a frontmatter type/kind/category mapping (decisive).
	WeightFrontmatter = 6.0
	// WeightFilename is an exact filename (README, CHANGELOG, AGENTS, ...) or the agent-instructions adapter.
	WeightFilename = 5.0
	// WeightDirectory is a directory component (adr/, plans/, ...).
	WeightDirectory = 3.0
	// WeightWeakDirectory is a generic working folder (notes/): below WeightToken so a file name that says what the
	// file is wins.
	WeightWeakDirectory = 1.5
	// WeightHeadWord is the tie-break for a file name whose tokens disagree: the last word's intent gains it.
	WeightHeadWord = 0.5
	// WeightTitleReference is a title ending in "reference" on a file whose name carries no intent word.
	WeightTitleReference = 2.0
	// WeightToken is each filename token (PLAN, SPEC, ...).
	WeightToken = 2.0
	// WeightModality is the modality cue.
	WeightModality = 1.0
)

// Structure weights (§10.7 "Structure +1…+3").
const (
	WeightADRHeadings        = 3.0
	WeightTaskDensity        = 2.0
	WeightInvestigationHeads = 2.0
	WeightByteTables         = 2.0
	WeightInstallAndShell    = 2.0
	WeightHTTPEndpoints      = 2.0
	WeightDatedHeadings      = 2.0
	WeightVersionHeadings    = 3.0
)

// Structure thresholds. The spec fixes TaskDensityMin (30%) and FutureModalMin (0.15); the counts are the smallest
// that keep one stray hex literal, one URL-like line or one version heading from deciding a class
// (decisions/m4-17-intent-weights.md).
const (
	TaskDensityMin     = 0.30
	FutureModalMin     = 0.15
	HexLiteralsMin     = 5
	HTTPEndpointsMin   = 2
	DatedHeadingsMin   = 2
	VersionHeadingsMin = 2
)

// ConfidenceQueueBelow is the confidence under which the AI step is queued (later, never in this package).
const ConfidenceQueueBelow = 0.6

// Confidence of the two overrides: the flag is a fact about the bytes, not a score.
const OverrideConfidence = 1.0
