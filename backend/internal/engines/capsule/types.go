package capsule

// Inputs is everything a capsule is built from. Every list is already in scope and in a stable order of the
// caller's choosing; Build sorts where the spec says "top-N". Dates are preformatted strings (no clock here).
type Inputs struct {
	Identity      Identity
	Sources       []SourceDoc
	Refutations   []Refutation
	Constraints   []Constraint
	Decisions     []Decision
	EntryPoints   []EntryPoint
	Directives    []Directive
	Findings      []Finding
	Questions     []Question
	RecentChanges []Change
}

// Identity names the scope.
type Identity struct {
	Name     string // sanitised by Build; falls back to "this repository"
	Roots    []string
	Status   string
	Docs     int
	Files    int
	Snapshot string // "main a83f21d"
	AsOf     string // "2026-11-13T10:02Z"
	// OpenHigh is the number of open high or critical findings in scope.
	OpenHigh int
}

// SourceDoc is a document in scope. Trust says how it is listed: "source" (source of truth) or "distrust".
type SourceDoc struct {
	Path     string
	Intent   string
	Band     string // freshness band
	Verified string // "2026-11-02 @ a83f21d", "" when not verified
	// Distrust is the reason a document is not to be trusted ("superseded", "proposal", "working notes",
	// "contested", "historical"); empty for a source of truth.
	Distrust string
	// ReplacedBy is the path of the document that supersedes it, "" for none.
	ReplacedBy string
	Basis      string
}

// Refutation is one active refutation whose subject falls in scope.
type Refutation struct {
	Subject, Predicate, Object string
	Reason                     string
	Actor, Date                string
	Correct                    string
	// RestatedIn are documents in scope that still restate it.
	RestatedIn []string
}

// Constraint is a supported or verified claim of interface or constant kind.
type Constraint struct {
	Text      string // verbatim, hedges included
	Source    string // path and anchor
	State     string // supported, verified, drifted ...
	Assertion string // asserted, hedged, speculative
	// Investigation marks a claim from an investigation document: at most hedged unless verified.
	Investigation bool
	EvidenceLoc   string
	EvidenceRows  int
	Changed       bool
	// Rank orders the section: the rules of instruction files that name the area (RankRule) first, then statements
	// of documents that name the area's files (RankNamed), then the other claims (RankMined).
	Rank int
	// Rule marks a rule quoted from an agent instruction file; Source is then its path and line.
	Rule bool
}

// The constraint ranks, best first.
const (
	RankRule  = 0
	RankNamed = 1
	RankMined = 2
)

// Decision is one decision in scope. Status "accepted" is listed first, then rejected/deferred with reasons.
type Decision struct {
	Title, Status string
	Reason        string
	Revisit       string
	Source        string
}

// EntryPoint is a symbol with its inbound reference count.
type EntryPoint struct {
	Name    string
	Path    string
	Line    int
	Inbound int
}

// Directive is a directive from an instruction file that applies in scope.
type Directive struct {
	Path     string
	Text     string
	Modality string
	Conflict bool
}

// Finding is an open finding of severity >= medium (unsuppressed, effective state).
type Finding struct {
	Title, Severity, Basis string
	Path                   string
	// ClosedViaCompanion lists the finding as closed from a companion (iPhone), with Reason.
	ClosedViaCompanion bool
	Reason             string
}

// Question is an open question or deferred idea.
type Question struct {
	Text    string
	Basis   string
	Revisit string
}

// Change is one recent change line (a commit or a document change).
type Change struct {
	Ref  string // short commit
	Date string
	Path string
}

// Capsule is Build's result.
type Capsule struct {
	Markdown      string
	JSON          []byte
	TokenEstimate int
	Hash          string
}
