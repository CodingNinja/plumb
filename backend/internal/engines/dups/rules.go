package dups

import "plumb.app/backend/internal/engines/engine"

// The finding rules (the L2 engine dups_findings) and the edge rules (the L1 engine dups). A rule id belongs to one
// engine (engine.ErrDuplicateRule), so the DUPLICATES edges carry their own ids: the finding rules keep the ids the
// catalogue and the fixtures name (decisions/m4-19-duplicates.md).
var (
	RuleExact = engine.MustRuleID("duplication.exact@1")
	RuleNear  = engine.MustRuleID("duplication.near@2")

	EdgeExact   = engine.MustRuleID("dups.exact@1")
	EdgeNear    = engine.MustRuleID("dups.near@2")
	EdgeSection = engine.MustRuleID("dups.section@1")
)

// The thresholds of §10.5, one constant each (UI copy references the constants).
const (
	// JaccardSubstantial is the Jaccard of the shingle sets from which two documents overlap substantially.
	JaccardSubstantial = 0.50
	// JaccardNear is the Jaccard from which two documents are near duplicates.
	JaccardNear = 0.80
	// ContainmentMin is the containment ("A is mostly contained in B") from which two documents are near
	// duplicates whatever their Jaccard.
	ContainmentMin = 0.70
	// JaccardContained is the Jaccard a pair must also reach to be a near duplicate by containment: when A is mostly
	// contained in B but the two overlap by less than this, they share a section (reported as a section duplicate),
	// not a document.
	JaccardContained = 0.60
	// MinShingles is the smallest shingle set that can be a near duplicate by containment: short notes made from one
	// template (a session summary, an investigation stub) share their boilerplate, and a short note contained in a
	// long document says nothing.
	MinShingles = 50

	// MinHashBands and MinHashRows are the LSH shape over the 128 stored MinHash values.
	MinHashBands = 32
	MinHashRows  = 4

	// SimHashBands and SimHashBandBits are the LSH shape over a section's 64-bit SimHash.
	SimHashBands    = 4
	SimHashBandBits = 16
	// SectionDuplicateMax is the largest Hamming distance of a duplicate section; SectionSimilarMax the largest of a
	// similar one (inspector only).
	SectionDuplicateMax = 3
	SectionSimilarMax   = 6

	// MaxBucket is the largest LSH bucket that is paired: a bucket shared by more members is boilerplate and would
	// make the pairing quadratic. Stats counts the buckets skipped.
	MaxBucket = 64

	// MaxListed bounds the section lists in an edge's evidence detail.
	MaxListed = 20

	// AuthorityMin is the authority score from which a document looks authoritative (§10.5: "high if both look
	// authoritative").
	AuthorityMin = 60
)

// The intents exempt from duplicates (§10.17: generated reference pages and Git LFS pointers).
const (
	IntentGeneratedReference = "generated_reference"
	IntentLFSPointer         = "lfs_pointer"
)

// The authority labels that make a document look authoritative.
const (
	LabelSourceOfTruth = "source_of_truth"
	LabelCurrent       = "current"
)

const (
	exactTitle   = "{path} is an exact copy of {other}"
	exactSummary = "Both files say exactly the same thing. A fix made in one is easy to miss in the other, and an AI agent " +
		"cannot tell which one to trust.\n" +
		"Keep one and delete the other, or turn the copy into a link. This card closes by itself."
	exactFix = "{path} has the same text as {other} (ignoring front matter and whitespace). Keep one of them: " +
		"delete {path}, or replace it with a link to {other}."
	nearTitle   = "{path} repeats {percent}% of {other}"
	nearSummary = "About {percent}% of their text is the same, and {contained}% of the shorter one also appears in the " +
		"other. Once they say different things, readers and AI agents cannot tell which one is right.\n" +
		"Merge them, or keep the newer one and link to it from the older. This card closes by itself."
	nearFix = "{path} and {other} overlap: {percent}% of their text is shared and {contained}% of the smaller " +
		"is contained in the other. Merge them, or archive the older one and link to the other."
)

// Rules returns the catalogue entries of the two finding rules: an exact duplicate is an observed fact, a near
// duplicate an inference from fingerprints (suspected until a human confirms it).
func Rules() []engine.Rule {
	return []engine.Rule{
		{
			ID: RuleExact, Label: "Exact copy of another file", Description: "Two documents say exactly the same thing.", Pack: engine.PackCore, Category: engine.CategoryDuplication,
			DefaultSeverity: engine.Medium, Basis: engine.Observed, TitleTemplate: exactTitle, SummaryTemplate: exactSummary, FixPromptTemplate: exactFix,
		},
		{
			ID: RuleNear, Label: "Mostly the same as another file", Description: "Two documents share most of their text, so one may be changed and the other forgotten.", Pack: engine.PackCore, Category: engine.CategoryDuplication,
			DefaultSeverity: engine.Medium, Basis: engine.Inferred, TitleTemplate: nearTitle, SummaryTemplate: nearSummary, FixPromptTemplate: nearFix,
		},
	}
}
