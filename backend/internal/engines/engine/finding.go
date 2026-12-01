package engine

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrCandidate reports a finding candidate that may not become a finding.
var ErrCandidate = errors.New("engine: invalid finding candidate")

// State is a finding's default state (findings.default_state).
type State string

// The default states: Confirmed for observed findings, Suspected for the rest (§10.12).
const (
	Confirmed State = "confirmed"
	Suspected State = "suspected"
)

// DefaultState returns the default state of a finding with basis b.
func DefaultState(b Basis) State {
	if b == Observed {
		return Confirmed
	}
	return Suspected
}

// severityRank orders the severities from least to most severe.
var severityRank = map[Severity]int{Info: 0, Low: 1, Medium: 2, High: 3, Critical: 4}

// bumped maps each severity to the next more severe one; Critical stays Critical.
var bumped = map[Severity]Severity{Info: Low, Low: Medium, Medium: High, High: Critical, Critical: Critical}

// Compare orders severities from least (Info) to most severe (Critical). An unknown severity sorts below Info.
func (s Severity) Compare(t Severity) int {
	rank := func(x Severity) int {
		if r, ok := severityRank[x]; ok {
			return r
		}
		return -1
	}
	return rank(s) - rank(t)
}

// BumpForInstructionFile returns s raised one step, at most Critical (§10.8: all findings on instruction files
// get +1 severity). An unknown severity is returned unchanged.
func BumpForInstructionFile(s Severity) Severity {
	if b, ok := bumped[s]; ok {
		return b
	}
	return s
}

// Validate reports whether c may become a finding under rules: its rule is registered (exact id); it has at least
// one evidence (never-break rule 4) and each is well formed; its basis is Observed or Inferred (never-break rule
// 3: hypothesis, attested and judged never become an engine finding); its severity is valid; its subject, keys,
// title, fix prompt and explanation summary are present; keys hold no KeySeparator; every string is valid UTF-8.
func (c *Candidate) Validate(rules *RuleSet) error {
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: %s %q: %s", ErrCandidate, c.Rule, c.SubjectKey, fmt.Sprintf(format, args...)))
	}
	rule, registered := rules.Lookup(c.Rule)
	if !registered {
		bad("rule %q is not in the catalogue", c.Rule)
	}
	if len(c.Evidence) == 0 {
		bad("no evidence: every finding needs at least one evidence row")
	}
	for i := range c.Evidence {
		if err := checkEvidence(&c.Evidence[i]); err != nil {
			bad("evidence %d: %v", i, err)
		}
	}
	if !c.Basis.Engine() {
		bad("basis %q: an engine finding is observed or inferred only", c.Basis)
	} else if registered && c.Basis == Observed && rule.Basis != Observed {
		// Confirmed is for observed only (§10.12): a candidate may not claim more than its rule does.
		bad("basis %q is stronger than the basis %q of rule %s", c.Basis, rule.Basis, c.Rule)
	}
	if !c.Severity.Valid() {
		bad("severity %q", c.Severity)
	}
	if !c.Subject.Kind.Valid() || c.Subject.ID == "" || c.Subject.Line < 0 {
		bad("subject %+v: want a known kind, an id and a line >= 0", c.Subject)
	}
	if c.SubjectKey == "" {
		bad("empty subject key")
	}
	if strings.ContainsRune(c.SubjectKey, KeySeparator) || strings.ContainsRune(c.EvidenceKey, KeySeparator) {
		bad("a key contains the 0x1F separator")
	}
	if c.Title == "" || c.FixPrompt == "" || c.Explanation.Summary == "" {
		bad("title, fix prompt and explanation summary are required")
	}
	for i, s := range c.Explanation.Signals {
		if s.ID == "" {
			bad("signal %d has no id", i)
		}
		if s.Data != nil && s.Data.Kind() != '{' {
			bad("signal %s: data is not a JSON object", s.ID)
		}
	}
	for _, s := range []string{
		c.Subject.ID, c.Subject.Path, c.SubjectKey, c.EvidenceKey, c.Title, c.FixPrompt, c.Explanation.Summary,
		c.Explanation.Suggestion, c.FirstSeenCommit,
	} {
		if !utf8.ValidString(s) {
			bad("%q is not valid UTF-8", s)
		}
	}
	return errors.Join(errs...)
}

// checkEvidence reports a malformed evidence row.
func checkEvidence(e *Evidence) error {
	switch {
	case !e.Kind.Valid():
		return fmt.Errorf("kind %q", e.Kind)
	case e.StartLine < 0 || e.EndLine < 0 || (e.EndLine > 0 && e.StartLine > e.EndLine):
		return fmt.Errorf("lines %d-%d", e.StartLine, e.EndLine)
	case utf8.RuneCountInString(e.Excerpt) > MaxExcerpt:
		return fmt.Errorf("excerpt longer than %d characters", MaxExcerpt)
	case e.Detail != nil && !e.Detail.IsValid():
		return errors.New("detail is not valid JSON")
	}
	for _, s := range []string{e.Path, e.ContentOID, e.CommitOID, e.SymbolKey, e.Excerpt} {
		if !utf8.ValidString(s) {
			return fmt.Errorf("%q is not valid UTF-8", s)
		}
	}
	return nil
}

// Finding is a validated candidate with the columns the findings engine derives from it: category and default
// state from the rule and basis, fingerprint and evidence hash (§9.1.1, §10.12) and the explanation JSON. The L2
// timestamp (detected_at = as_of) and the instruction-file severity bump are the findings engine's.
type Finding struct {
	Candidate
	Category     Category
	DefaultState State
	Fingerprint  string
	EvidenceHash string
	// ExplanationJSON is findings.explanation (ExplanationJSON).
	ExplanationJSON jsontext.Value
}

// NewFinding validates c (Candidate.Validate) and derives its finding, which owns copies of c's slices.
func NewFinding(cand *Candidate, rules *RuleSet) (Finding, error) {
	c := *cand
	if err := c.Validate(rules); err != nil {
		return Finding{}, err
	}
	rule, _ := rules.Lookup(c.Rule)
	hash, err := EvidenceHash(c.Evidence)
	if err != nil {
		return Finding{}, fmt.Errorf("%w: %s %q: %w", ErrCandidate, c.Rule, c.SubjectKey, err)
	}
	expl, err := ExplanationJSON(c.Explanation, c.FixPrompt)
	if err != nil {
		return Finding{}, fmt.Errorf("%w: %s %q: %w", ErrCandidate, c.Rule, c.SubjectKey, err)
	}
	c.Evidence = cloneEvidence(c.Evidence)
	c.Explanation.Signals = cloneSignals(c.Explanation.Signals)
	return Finding{
		Candidate:       c,
		Category:        rule.Category,
		DefaultState:    DefaultState(c.Basis),
		Fingerprint:     Fingerprint(c.Rule, c.SubjectKey, c.EvidenceKey),
		EvidenceHash:    hash,
		ExplanationJSON: expl,
	}, nil
}

// explanationRecord is the findings.explanation object (index.sql: {summary, signals[], suggestion,
// fix_prompt_template}).
type explanationRecord struct {
	Summary    string         `json:"summary"`
	Signals    []signalRecord `json:"signals"`
	Suggestion string         `json:"suggestion"`
	// FixPromptTemplate is the rule's fix-prompt template rendered for this finding (deterministic).
	FixPromptTemplate string `json:"fix_prompt_template"`
}

type signalRecord struct {
	ID     string         `json:"id"`
	Detail string         `json:"detail"`
	Data   jsontext.Value `json:"data,omitzero"`
}

// ExplanationJSON encodes an explanation and its rendered fix prompt as the findings.explanation JSON object
// {"summary","signals":[{"id","detail","data"?}],"suggestion","fix_prompt_template"}: signals keep their order,
// each data object is in RFC 8785 canonical form (omitted when nil), and the encoding is json/v2 Deterministic,
// so equal inputs give equal bytes.
func ExplanationJSON(e Explanation, fixPrompt string) (jsontext.Value, error) {
	rec := explanationRecord{
		Summary: e.Summary, Signals: make([]signalRecord, 0, len(e.Signals)), Suggestion: e.Suggestion,
		FixPromptTemplate: fixPrompt,
	}
	for _, s := range e.Signals {
		sr := signalRecord{ID: s.ID, Detail: s.Detail}
		if s.Data != nil {
			d, err := canonical(s.Data)
			if err != nil {
				return nil, fmt.Errorf("signal %s: data: %w", s.ID, err)
			}
			sr.Data = d
		}
		rec.Signals = append(rec.Signals, sr)
	}
	b, err := json.Marshal(rec, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	return jsontext.Value(b), nil
}

func cloneEvidence(ev []Evidence) []Evidence {
	out := make([]Evidence, len(ev))
	for i := range ev {
		out[i] = ev[i]
		out[i].Detail = clone(ev[i].Detail)
	}
	return out
}

func cloneSignals(sig []Signal) []Signal {
	if sig == nil {
		return nil
	}
	out := make([]Signal, len(sig))
	for i, s := range sig {
		s.Data = clone(s.Data)
		out[i] = s
	}
	return out
}

func clone(v jsontext.Value) jsontext.Value {
	if v == nil {
		return nil
	}
	return append(jsontext.Value(nil), v...)
}
