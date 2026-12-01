package instrules

import "time"

// Token is one subject token of a directive or decision option; Category is its lexicon category
// (directives.Category) or "" for an unknown token.
type Token struct {
	Kind     string
	Value    string
	Category string
}

// Origin values of a directive.
const (
	OriginHuman   = "human"
	OriginAgent   = "agent"
	OriginUnknown = "unknown"
)

// Modality values (store.Modality*).
const (
	ModalityMust    = "must"
	ModalityMustNot = "must_not"
	ModalityShould  = "should"
	ModalityPrefer  = "prefer"
	ModalityAvoid   = "avoid"
	ModalityInfo    = "info"
)

// Directive is one instruction of an agent file, with where it is and who wrote it.
type Directive struct {
	Doc        string // doc uid
	Path       string
	ContentOID string
	Line       int
	Key        string
	Text       string
	Modality   string
	Subject    string
	Tokens     []Token
	// ScopeGlob is the directory or glob the directive applies to ("" is the whole repository).
	ScopeGlob  string
	IsAbsolute bool
	// Origin is OriginAgent only when blame shows an agent-attributed commit as the last one to touch the line.
	Origin       string
	OriginCommit string
	// Time is when the directive's line was last written (blame), or the file's last change; zero if unknown.
	Time time.Time
}

// positive reports whether the directive asks for something.
func (d *Directive) positive() bool {
	switch d.Modality {
	case ModalityMust, ModalityShould, ModalityPrefer:
		return true
	}
	return false
}

// negative reports whether the directive forbids something.
func (d *Directive) negative() bool {
	return d.Modality == ModalityMustNot || d.Modality == ModalityAvoid
}

// RefKind says what is wrong with a reference of an agent file.
type RefKind string

// The reference problems.
const (
	RefMissing    RefKind = "missing"
	RefSuperseded RefKind = "superseded"
)

// Ref is one link or path mention of an agent file that resolved badly (a link resolution of the file's content).
type Ref struct {
	Kind       RefKind
	Doc        string
	Path       string
	ContentOID string
	Line       int
	// Target is the path as written; RenamedTo is where lineage says a missing file went; Successor is the
	// document that supersedes a superseded target.
	Target    string
	RenamedTo string
	Successor string
	Excerpt   string
	// Gone is true when the repository's history shows a missing target was deleted or renamed away
	// (integrity.Deleted). A missing target with neither Gone nor RenamedTo never existed: it is not built yet, and
	// never "no longer exists".
	Gone bool
}

// File is the text of one agent instruction file, for the duplicate-drift rule.
type File struct {
	Doc        string
	Path       string
	ContentOID string
	// Lines are the file's lines (line N is Lines[N-1]).
	Lines []string
}

// Decision is an accepted decision that the stale-versus-decision rule compares directives with.
type Decision struct {
	Key  string
	Path string
	Line int
	// DecidedAt is the decision's date (a value of the record, never the clock).
	DecidedAt time.Time
	Title     string
	// Chosen are the subject tokens of the chosen option(s).
	Chosen []Token
}

// Input is everything Evaluate looks at.
type Input struct {
	Directives []Directive
	Refs       []Ref
	Files      []File
	Decisions  []Decision
}

// Stats counts what Evaluate left out, for the adapter's debug log.
type Stats struct {
	SkippedConflicts int // directives beyond MaxConflictBucket in a category
	SkippedLines     int // boilerplate lines that anchor no block
	Capped           bool
}
