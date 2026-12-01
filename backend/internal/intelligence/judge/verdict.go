package judge

import (
	"strings"
	"time"
	"unicode"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/judged"
)

// Instructions is what a model is told about every candidate. The fields it answers are Answer's.
const Instructions = `A rule in Plumb flagged a possible problem in a repository's documents. Read the quoted passages, the text
around them and the diff, then decide whether a person should act on it.
Answer "real" only when the evidence shows the problem; "not_real" when the evidence shows it is fine (for example
the same thing said in different words, or a rule that already names its scope); "not_sure" when you cannot tell.
Say why in one or two plain sentences a non-technical reader understands. Copy, word for word from the evidence,
the quote that shows the problem and the quote that it conflicts with or that shows it is fine. Say what to change
in one sentence, and pick a severity: critical, high, medium, low or info.`

// Answer is what a model returns for one candidate.
type Answer struct {
	Outcome judged.Outcome `json:"outcome"`
	Why     string         `json:"why"`
	// Quote is the evidence words that show the problem; Counter the words it conflicts with, or that show it is
	// fine ("both quotes").
	Quote    string          `json:"quote"`
	Counter  string          `json:"counter"`
	Fix      string          `json:"fix"`
	Severity engine.Severity `json:"severity"`
}

// Verdict is a checked answer as stored, keyed by the candidate's content hash.
type Verdict struct {
	Answer
	Hash          string    `json:"hash"`
	Rule          string    `json:"rule"`
	Model         string    `json:"model"`
	OnDevice      bool      `json:"on_device"`
	PromptVersion int       `json:"prompt_version"`
	JudgedAt      time.Time `json:"judged_at"`
	// Notes say what the check changed in the model's answer (a quote not found in the evidence, a missing why).
	Notes []string `json:"notes,omitempty"`
}

// MaxText caps every model string.
const MaxText = 600

// Check makes a model's answer safe to show for c: strings are control-stripped, folded and capped; a quote that is
// not in c's evidence is dropped (evidence decides, the model never invents a quote); and an answer that can't stand
// on what is left becomes not sure: "real" needs a why and a quote found in the evidence, "not real" needs a why.
// An unknown outcome is not sure; an unknown severity keeps the rule's.
func Check(a Answer, c *Candidate) (Answer, []string) {
	var notes []string
	a.Why, a.Fix = clean(a.Why), clean(a.Fix)
	// Quotes are matched before they are capped: a capped quote ends in an ellipsis that is never in the evidence.
	a.Quote, a.Counter = tidy(a.Quote), tidy(a.Counter)
	text := fold(c.Text())
	if a.Quote != "" && !strings.Contains(text, fold(a.Quote)) {
		a.Quote, notes = "", append(notes, "quote not found in the evidence: dropped")
	}
	if a.Counter != "" && !strings.Contains(text, fold(a.Counter)) {
		a.Counter, notes = "", append(notes, "second quote not found in the evidence: dropped")
	}
	a.Quote, a.Counter = capText(a.Quote), capText(a.Counter)
	if !a.Severity.Valid() {
		a.Severity = c.Severity
	}
	switch {
	case !a.Outcome.Known():
		a.Outcome, notes = judged.NotSure, append(notes, "unknown answer: not sure")
	case a.Outcome == judged.Real && (a.Why == "" || a.Quote == ""):
		a.Outcome, notes = judged.NotSure, append(notes, "real without a why and a quote from the evidence: not sure")
	case a.Outcome == judged.NotReal && a.Why == "":
		a.Outcome, notes = judged.NotSure, append(notes, "not real without a why: not sure")
	}
	return a, notes
}

// clean strips control characters, folds whitespace and caps s at MaxText characters.
func clean(s string) string { return capText(tidy(s)) }

// tidy strips control characters and folds whitespace.
func tidy(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}

// capText caps s at MaxText characters, adding an ellipsis when it cuts.
func capText(s string) string {
	if r := []rune(s); len(r) > MaxText {
		s = string(r[:MaxText]) + "…"
	}
	return s
}

// fold lower-cases s, folds curly quotes and collapses whitespace, for matching quotes against the evidence.
func fold(s string) string {
	s = strings.NewReplacer("“", `"`, "”", `"`, "‘", "'", "’", "'", "`", "'").Replace(strings.ToLower(s))
	return strings.Join(strings.Fields(s), " ")
}
