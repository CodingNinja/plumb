package engine

import "encoding/json/jsontext"

// Subject is what a finding is about (findings.subject_*). Path and Line are optional (empty and 0 mean NULL).
type Subject struct {
	Kind NodeKind
	ID   string
	Path string
	Line int
}

// Signal is one named contribution to an explanation, for example a freshness penalty or a duplicate's Jaccard
// value. Data carries the rule's own fields as a JSON object (nil means none).
type Signal struct {
	ID     string
	Detail string
	Data   jsontext.Value
}

// Explanation is the "why" an engine returns with its result (§10: every engine returns its explanation alongside
// its result; findings.explanation). The fix prompt travels separately on the Candidate.
type Explanation struct {
	Summary    string
	Signals    []Signal
	Suggestion string
}

// Candidate is one finding a rule engine proposes. Rule engines emit candidates (the virtual column
// "candidates.<rule id>"); the findings engine turns them into findings rows, with fingerprint =
// sha256(rule_id + subject_key + evidence_key) (§9.1.1) and the L2 timestamps set to as_of. Every finding needs
// evidence, so Evidence is never empty.
type Candidate struct {
	Rule    RuleID
	Subject Subject
	// SubjectKey and EvidenceKey are the stable parts of the fingerprint: SubjectKey identifies the subject across
	// rebuilds and renames (a doc uid, not a path); EvidenceKey identifies what was found (for example the broken
	// target), so the same problem keeps its fingerprint and its triage state.
	SubjectKey  string
	EvidenceKey string
	Evidence    []Evidence
	Severity    Severity
	// Basis is Observed or Inferred for an engine (Basis.Engine).
	Basis       Basis
	Title       string
	Explanation Explanation
	FixPrompt   string
	// FirstSeenCommit is the oid of the first commit the problem was seen at ("" when unknown).
	FirstSeenCommit string
}
