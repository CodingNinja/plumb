package engine

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrRuleID reports a malformed rule id.
var ErrRuleID = errors.New("engine: malformed rule id")

// RuleID identifies a rule and its version, written "name@N" (§10: rule_id@version), for example
// "integrity.broken_link@1" or "freshness@3". The name is one or more dot-separated lower-case identifiers; the
// first of two or more is the rule's category. N is a positive decimal without leading zeros. The zero RuleID is
// not a valid id.
type RuleID struct {
	name    string
	version int
}

// NewRuleID returns the id of rule name at version, or an error wrapping ErrRuleID.
func NewRuleID(name string, version int) (RuleID, error) {
	if version < 1 {
		return RuleID{}, fmt.Errorf("%w: %q: version %d is not positive", ErrRuleID, name, version)
	}
	for part := range strings.SplitSeq(name, ".") {
		if !isIdent(part) {
			return RuleID{}, fmt.Errorf("%w: %q: name parts are lower-case identifiers", ErrRuleID, name)
		}
	}
	return RuleID{name: name, version: version}, nil
}

// ParseRuleID parses "name@N".
func ParseRuleID(s string) (RuleID, error) {
	name, v, ok := strings.Cut(s, "@")
	if !ok || v == "" || v[0] == '0' || strings.Trim(v, "0123456789") != "" {
		return RuleID{}, fmt.Errorf("%w: %q: want name@N", ErrRuleID, s)
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return RuleID{}, fmt.Errorf("%w: %q: %w", ErrRuleID, s, err)
	}
	return NewRuleID(name, n)
}

// MustRuleID is ParseRuleID for the constant ids engines declare; it panics on a malformed id.
func MustRuleID(s string) RuleID {
	id, err := ParseRuleID(s)
	if err != nil {
		panic(err)
	}
	return id
}

// String returns "name@N", or "" for the zero id.
func (r RuleID) String() string {
	if r.IsZero() {
		return ""
	}
	return r.name + "@" + strconv.Itoa(r.version)
}

// Name returns the rule name without the version (findings.rule_id).
func (r RuleID) Name() string { return r.name }

// Version returns the rule version (findings.rule_version).
func (r RuleID) Version() int { return r.version }

// Category returns the first name part when the name has two or more parts, else "". It is a string because
// edge-only and score rules ("links@1", "freshness@3") have no finding category.
func (r RuleID) Category() string {
	c, _, ok := strings.Cut(r.name, ".")
	if !ok {
		return ""
	}
	return c
}

// IsZero reports whether r is the zero id.
func (r RuleID) IsZero() bool { return r.name == "" }

// Compare orders ids by name, then by version.
func (r RuleID) Compare(s RuleID) int {
	return cmp.Or(strings.Compare(r.name, s.name), cmp.Compare(r.version, s.version))
}

// MarshalText encodes r as "name@N".
func (r RuleID) MarshalText() ([]byte, error) {
	if r.IsZero() {
		return nil, fmt.Errorf("%w: the zero id", ErrRuleID)
	}
	return []byte(r.String()), nil
}

// UnmarshalText decodes "name@N".
func (r *RuleID) UnmarshalText(text []byte) error {
	id, err := ParseRuleID(string(text))
	if err != nil {
		return err
	}
	*r = id
	return nil
}

// Basis says what a finding or a judgment rests on (findings.basis, verifications.basis). An M4/M5 engine emits
// only Observed or Inferred; Hypothesis comes from AI (M9+); Attested (an agent's claim) and Judged (a human's)
// come from the ledger, never from an engine.
type Basis string

// The bases.
const (
	Observed   Basis = "observed"
	Inferred   Basis = "inferred"
	Hypothesis Basis = "hypothesis"
	Attested   Basis = "attested"
	Judged     Basis = "judged"
)

// Valid reports whether b is a known basis.
func (b Basis) Valid() bool {
	switch b {
	case Observed, Inferred, Hypothesis, Attested, Judged:
		return true
	default:
		return false
	}
}

// Engine reports whether a deterministic engine may emit b: only Observed and Inferred.
func (b Basis) Engine() bool { return b == Observed || b == Inferred }

// Severity is a finding's severity (findings.severity).
type Severity string

// The severities, most severe first.
const (
	Critical Severity = "critical"
	High     Severity = "high"
	Medium   Severity = "medium"
	Low      Severity = "low"
	Info     Severity = "info"
)

// Valid reports whether s is a known severity.
func (s Severity) Valid() bool {
	switch s {
	case Critical, High, Medium, Low, Info:
		return true
	default:
		return false
	}
}

// Category is a finding category (the findings.category CHECK).
type Category string

// The 14 categories.
const (
	CategoryIntegrity    Category = "integrity"
	CategoryStaleness    Category = "staleness"
	CategoryDuplication  Category = "duplication"
	CategoryOrphan       Category = "orphan"
	CategoryAuthority    Category = "authority"
	CategoryLifecycle    Category = "lifecycle"
	CategoryConsistency  Category = "consistency"
	CategoryCoverage     Category = "coverage"
	CategoryProvenance   Category = "provenance"
	CategoryAgent        Category = "agent"
	CategoryInstructions Category = "instructions"
	CategoryQuality      Category = "quality"
	CategoryDecision     Category = "decision"
	CategorySafety       Category = "safety"
)

// Categories lists every category in the CHECK's order.
func Categories() []Category {
	return []Category{
		CategoryIntegrity, CategoryStaleness, CategoryDuplication, CategoryOrphan, CategoryAuthority,
		CategoryLifecycle, CategoryConsistency, CategoryCoverage, CategoryProvenance, CategoryAgent,
		CategoryInstructions, CategoryQuality, CategoryDecision, CategorySafety,
	}
}

// Valid reports whether c is a known category.
func (c Category) Valid() bool {
	switch c {
	case CategoryIntegrity, CategoryStaleness, CategoryDuplication, CategoryOrphan, CategoryAuthority,
		CategoryLifecycle, CategoryConsistency, CategoryCoverage, CategoryProvenance, CategoryAgent,
		CategoryInstructions, CategoryQuality, CategoryDecision, CategorySafety:
		return true
	default:
		return false
	}
}

// Rule is the catalogue entry of one finding rule (§10.5): every engine package exports Rules() []engine.Rule.
// Edge-only and score rules (links@1, freshness@3) have no entry: they appear only in Spec.Rules.
// ValidateRules and NewRuleSet check one.
type Rule struct {
	ID RuleID
	// Pack is the contribution the rule comes from (PackCore in v1). Rule names are unique across packs.
	Pack            string
	Category        Category
	DefaultSeverity Severity
	Basis           Basis
	// Languages restricts the rule to documents in these languages; nil means every language.
	Languages []string
	// Label is the check's short name in plain words, for the list of checks in Settings (for example "Link to a
	// missing file"): no rule id, no jargon, sentence case, no full stop. The catalogue test of the rules service
	// requires it and Description of every registered rule.
	Label string
	// Description says in one plain sentence what the rule looks for, as a condition ("A link points to a file that
	// does not exist."). It has no placeholders: it describes the rule, not one finding.
	Description string
	// TitleTemplate is the finding title with {placeholders} the engine fills with RenderTemplate (findings.title).
	TitleTemplate string
	// SummaryTemplate is the finding's explanation summary, the card's body: where the problem is and why it
	// matters, then, after a newline, one "done" line (design/copy/finding-cards.md is the standard every rule
	// follows). It must differ from TitleTemplate; ValidateRules checks its syntax when it is set, and the findings
	// service tests require it of every registered rule.
	SummaryTemplate string
	// FixPromptTemplate is the deterministic fix prompt (§10.12) the engine fills with RenderTemplate; the result
	// is the explanation's fix_prompt_template.
	FixPromptTemplate string
}
