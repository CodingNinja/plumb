package freshness

import "plumb.app/backend/internal/engines/engine"

// BaselineKind is what a document's age and drift are measured from (doc_scores.baseline_kind).
type BaselineKind string

// The baseline kinds, in the order the baseline is chosen (§10.6): the newest human verification whose commit is
// an ancestor of the tip, else the last change, else creation.
const (
	BaselineVerification BaselineKind = "verification"
	BaselineLastChange   BaselineKind = "last_change"
	BaselineCreation     BaselineKind = "creation"
)

// Band is doc_scores.freshness_band.
type Band string

// The bands.
const (
	BandFresh    Band = "fresh"
	BandDrifting Band = "drifting"
	BandStale    Band = "stale"
	BandUnknown  Band = "unknown"
	BandExempt   Band = "exempt"
)

// Baseline is the chosen baseline b.
type Baseline struct {
	Kind BaselineKind
	// Commit is the baseline commit's oid ("" for a creation with no commit).
	Commit string
	// AtMs is when b happened, Unix ms UTC: the verification's time, or the commit's committer time. HasTime is
	// false when it is unknown (an uncommitted document with no first-seen time): then t = 0.
	AtMs    int64
	HasTime bool
}

// DepKind is the kind of a dependency (the destination node kind of its edge, or a lockfile entry's dep_kind).
type DepKind string

// The scored dependency kinds (§10.6 "outbound doc → file/symbol/config_key/fact edges").
const (
	DepFile      DepKind = "file"
	DepSymbol    DepKind = "symbol"
	DepConfigKey DepKind = "config_key"
	DepFact      DepKind = "fact"
)

// SymbolChange is what happened to a symbol between the baseline and the tip.
type SymbolChange int

// The symbol changes. SymbolUnextracted means the baseline blob's symbols were never extracted: the dependency is
// then scored by its file's drift (File), and the explanation says so.
const (
	SymbolSame SymbolChange = iota
	SymbolBody
	SymbolSignature
	SymbolUnextracted
)

// FileChange is the change of a file between the baseline and the tip: first-parent numstat sums.
type FileChange struct {
	Added, Deleted int
	// BaselineLines is the file's line count at the baseline (0 when unknown, which makes the floor apply).
	BaselineLines int
	// Unsized is set when the file's blob changed but some change had no numstat (a partial clone, which reads
	// trees only, or a binary file): δ = DriftUnsized. PartialClone says which, for the explanation.
	Unsized      bool
	PartialClone bool
}

// Dependency is one element of D: an outbound edge to a file, symbol, config key or fact, or a lockfile entry of
// the baseline verification.
type Dependency struct {
	Kind DepKind
	// ID is the node id (path, symbol key, key); Label is what the explanation shows ("parse_packet_v1()").
	ID, Label string
	// Tier is engine.Direct or engine.Structural; a lockfile entry is weighted WeightLockfile whatever its tier.
	Tier     engine.Tier
	Lockfile bool
	// Missing means the dependency no longer exists at the tip: it counts in P_missing, not in churn.
	Missing bool
	// File is the drift of a file, and of a symbol whose Symbol is SymbolUnextracted.
	File FileChange
	// Symbol is the drift of a symbol.
	Symbol SymbolChange
	// ValueChanged is the drift of a fact or config key.
	ValueChanged bool
	// Ref is the evidence of the reference in the document (the edge's evidence row), used for the finding; nil
	// when there is none.
	Ref *engine.Evidence
	// EvidenceIDs are evidence row ids to list in the explanation, when the caller has them (§10.6 "evidence").
	EvidenceIDs []int64
}

// LinkedDoc is a document linked to this one in either direction, as P_related sees it.
type LinkedDoc struct {
	Path string
	// SectionsChanged of SectionsTotal sections differ between the linked document at the baseline and now.
	SectionsChanged, SectionsTotal int
	// Superseded is true when the linked document's (judged) lifecycle is superseded.
	Superseded bool
}

// Validity is the validity engine's result for the document, echoed in the explanation (§10.6 "validity").
type Validity struct {
	State, Reason string
}

// Input is everything Score needs for one document.
type Input struct {
	Doc, Path string
	// Intent is snapshot_documents.intent; Lifecycle is the judged lifecycle (human override, else lifecycle_base).
	Intent, Lifecycle string
	// AsOf is the frozen clock, Unix ms UTC.
	AsOf int64
	// PastSnapshot is true for a snapshot of a past commit (exempt).
	PastSnapshot bool
	// HumanState is the newest human, at-the-Mac triage state of the document's staleness finding ("" if none).
	HumanState string
	Baseline   Baseline
	// EarlierChangesMs are the commit times of the document's changes before the baseline commit, newest first:
	// when the baseline is dated more than FutureCommitSlackMs after as_of, P_age measures t from the newest of
	// these that is not (§10.17); creation is the last of them.
	EarlierChangesMs []int64
	Dependencies     []Dependency
	// Links is the number of internal links and mentions the document has (resolved or not); BrokenLinks and
	// BrokenAnchors are those that are broken, with their evidence.
	Links, BrokenLinks, BrokenAnchors int
	BrokenRefs                        []engine.Evidence
	Linked                            []LinkedDoc
	// Validity is nil until the validity engine has run for the document.
	Validity *Validity
	// NotConsidered are extra "not considered" lines from the adapter (dependencies it could not compare).
	NotConsidered []string
}

// Result is Score's output for one document.
type Result struct {
	// Score is nil when the band is unknown or exempt.
	Score    *int
	Band     Band
	Baseline Baseline
	// AgeDays is t: days from the age reference to as_of, clamped at 0.
	AgeDays float64
	// FutureCommits is how many changes dated more than FutureCommitSlackMs after as_of were ignored for P_age.
	FutureCommits int
	// Explanation is the §10.6 explanation JSON.
	Explanation []byte
	// Candidate is the staleness finding when Band is stale, else nil.
	Candidate *engine.Candidate
}
