// Package judge is the finding judge stage (design/ideas.finding-quality.md, fq-03): rules only nominate; each
// candidate goes to a model with its evidence (the quoted passages, the text around them and the relevant diff),
// the model answers real / not real / not sure with why, both quotes, the fix and a severity, and the verdict is
// stored keyed by the candidate's content hash so an unchanged candidate is never judged twice. The verdict decides
// where the finding shows (engines/judged: StateFor, OnBriefing, InList); a rejected one stays in the audit.
//
// On-device first: the stronger model is used only for the rules engines/judged.StrongRules names, and only when it
// runs on this Mac or the policy allows hosted models (off until the PO answers the consent question). When no
// model is ready, candidates of rules under 90% precision wait, and the Report says so in plain words.
package judge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// PromptVersion bumps whenever the judge's instructions or verdict fields change; it is part of the content hash,
// so a new prompt judges every candidate again.
const PromptVersion = 1

// Bounds on what one candidate carries, so a judge input stays small.
const (
	ContextLines = 6    // lines of surrounding text kept on each side of a quoted passage
	MaxContext   = 2000 // characters of surrounding text per passage
	MaxDiff      = 4000 // characters of diff per candidate
	MaxPassages  = 8
)

// Passage is one quoted piece of the evidence: the words the rule fired on and the text around them.
type Passage struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	// Quote is the passage itself (the evidence excerpt, or its lines read from the file).
	Quote string `json:"quote"`
	// Context is the surrounding text: up to ContextLines lines either side, the quote included.
	Context string `json:"context,omitempty"`
}

// Candidate is one rule's nomination as the judge sees it.
type Candidate struct {
	// Fingerprint is the finding's fingerprint (stable across runs; ledger states hang on it).
	Fingerprint string `json:"fingerprint"`
	Rule        string `json:"rule"` // name@N
	Title       string `json:"title"`
	Summary     string `json:"summary,omitempty"`
	// Severity is what the rule proposed; the verdict may change it.
	Severity    engine.Severity `json:"severity"`
	SubjectPath string          `json:"subject_path,omitempty"`
	SubjectLine int             `json:"subject_line,omitempty"`
	Passages    []Passage       `json:"passages"`
	// Diff is the change that matters to the claim ("" when there is none, for example a link that was never
	// valid).
	Diff string `json:"diff,omitempty"`
}

// Hash is the candidate's content hash: sha256 over what the judge reads (rule, title, summary, passages, diff)
// and the prompt version. The fingerprint, subject and proposed severity are left out, so the same words in the
// same rule share one verdict, and any change to the evidence asks again.
func (c *Candidate) Hash() string {
	canon := struct {
		Prompt   int
		Rule     string
		Title    string
		Summary  string
		Passages []Passage
		Diff     string
	}{PromptVersion, c.Rule, c.Title, c.Summary, c.Passages, c.Diff}
	b, _ := json.Marshal(canon) // plain struct: cannot fail
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Text is all the evidence text a verdict may quote from: every quote, every context and the diff.
func (c *Candidate) Text() string {
	var b strings.Builder
	for _, p := range c.Passages {
		b.WriteString(p.Quote)
		b.WriteByte('\n')
		b.WriteString(p.Context)
		b.WriteByte('\n')
	}
	b.WriteString(c.Diff)
	return b.String()
}

// Source reads what a candidate needs beyond the rule's own evidence. Nominate works with a nil Source (quotes
// only).
type Source interface {
	// Lines returns the lines of the file at path in the snapshot the rule ran on.
	Lines(path string) ([]string, error)
	// Diff returns the change to path that matters (commit is the evidence's commit, "" when it names none); ""
	// when there is none.
	Diff(path, commit string) (string, error)
}

// Nominate turns a rule's finding into a judge candidate: each evidence item becomes a passage with its surrounding
// text, and the diff of the first evidence that has one is attached. Read errors leave the part out; the candidate
// still carries the rule's own excerpts.
func Nominate(f *engine.Finding, src Source) Candidate {
	c := Candidate{
		Fingerprint: f.Fingerprint, Rule: f.Rule.String(), Title: f.Title, Summary: f.Explanation.Summary,
		Severity: f.Severity, SubjectPath: f.Subject.Path, SubjectLine: f.Subject.Line,
	}
	lines := map[string][]string{}
	read := func(path string) []string {
		if l, ok := lines[path]; ok || src == nil {
			return l
		}
		l, _ := src.Lines(path)
		lines[path] = l
		return l
	}
	for _, e := range f.Evidence {
		if len(c.Passages) == MaxPassages {
			break
		}
		p := Passage{Path: e.Path, StartLine: e.StartLine, EndLine: e.EndLine, Quote: e.Excerpt}
		if e.Path != "" && e.StartLine > 0 {
			l := read(e.Path)
			end := max(e.EndLine, e.StartLine)
			if p.Quote == "" {
				p.Quote = span(l, e.StartLine, end)
			}
			p.Context = clip(span(l, e.StartLine-ContextLines, end+ContextLines), MaxContext)
		}
		if p.Quote == "" && p.Context == "" {
			continue
		}
		c.Passages = append(c.Passages, p)
		if c.Diff == "" && src != nil && e.Path != "" {
			if d, err := src.Diff(e.Path, e.CommitOID); err == nil {
				c.Diff = clip(d, MaxDiff)
			}
		}
	}
	return c
}

// span returns lines from..to (1-based, inclusive, clamped) joined by newlines.
func span(lines []string, from, to int) string {
	from, to = max(from, 1), min(to, len(lines))
	if from > to {
		return ""
	}
	return strings.Join(lines[from-1:to], "\n")
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && (s[cut]&0xC0) == 0x80 { // keep whole UTF-8 characters
		cut--
	}
	return s[:cut] + "…"
}

// DirSource reads files from a checkout on disk; DiffFunc (optional) supplies the diff.
type DirSource struct {
	Root     string
	DiffFunc func(path, commit string) (string, error)
}

var errOutside = errors.New("judge: path is outside the repository")

// Lines reads root/path, refusing a path that leaves root.
func (d DirSource) Lines(path string) ([]string, error) {
	clean := filepath.Clean(filepath.FromSlash(path))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return nil, errOutside
	}
	b, err := os.ReadFile(filepath.Join(d.Root, clean))
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n"), nil
}

// Diff asks DiffFunc; "" without one.
func (d DirSource) Diff(path, commit string) (string, error) {
	if d.DiffFunc == nil {
		return "", nil
	}
	return d.DiffFunc(path, commit)
}
