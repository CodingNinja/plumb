package intelligence

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Checked is a worker's output after the evidence validator (§11.1 EvidenceValidator): the cleaned output that may
// be shown, and what was removed.
type Checked struct {
	// Output is the cleaned output JSON of the task's schema.
	Output json.RawMessage
	// Dropped counts the sentences or items removed (an uncited sentence, a citation that did not resolve, a
	// sentence that stated as fact what its source hedges).
	Dropped int
	// Notes say why, one per drop, in plain words (shown in Why?).
	Notes []string
}

// ErrRejected wraps every reason a whole output is refused: nothing of it may be shown.
var ErrRejected = errors.New("intelligence: output rejected")

func reject(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrRejected, fmt.Sprintf(format, a...))
}

// Validate checks raw against in's task schema: every citation must resolve to in's evidence, quotes must be
// exact, and a sentence may not drop the uncertainty words of everything it cites. It returns the cleaned output,
// or an error wrapping ErrRejected.
func Validate(in *Input, raw json.RawMessage) (Checked, error) {
	spec, err := in.Check()
	if err != nil {
		return Checked{}, err
	}
	return spec.validate(in, raw)
}

// maxText caps every model string (§11.13: length-capped, plain text).
const maxText = 600

// clean makes model text safe to show as plain text: control characters removed, whitespace folded, capped.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxText {
		s = string(r[:maxText-1]) + "…"
	}
	return s
}

// hedgeWords are the uncertainty words a source can use (§11.4 prompts: "never state as fact what the source
// hedges"). Matched as whole words, case-insensitively.
var hedgeRE = regexp.MustCompile(`(?i)\b(may|might|could|maybe|perhaps|possibly|probably|likely|unlikely|seems?|appears?|suggests?|proposed?|proposal|tentative(ly)?|unclear|unknown|unverified|assum(e|es|ed|ption)|believe[sd]?|think|expect(s|ed)?|should|would|planned|draft|tbd|todo|not sure|if)\b`)

// hedged reports whether s carries an uncertainty word.
func hedged(s string) bool { return hedgeRE.MatchString(s) }

// upgradesCertainty reports whether text drops the hedge of every evidence item it cites: all cited items hedge
// and text has no uncertainty word of its own (quoting the hedging words keeps them, so a quote passes).
func upgradesCertainty(in *Input, text string, cites []int) bool {
	if len(cites) == 0 || hedged(text) {
		return false
	}
	for _, i := range cites {
		if !hedged(in.Evidence[i].Text) {
			return false
		}
	}
	return true
}

// resolve keeps the indices that name evidence of one of roles (any role when roles is empty), deduplicated in
// order, and reports how many did not.
func resolve(in *Input, idx []int, roles ...string) (kept []int, bad int) {
	for _, i := range idx {
		ok := i >= 0 && i < len(in.Evidence) && (len(roles) == 0 || slices.Contains(roles, in.Evidence[i].Role))
		switch {
		case !ok:
			bad++
		case !slices.Contains(kept, i):
			kept = append(kept, i)
		}
	}
	return kept, bad
}

// normQuote folds case, quotes and whitespace so a quote matches the evidence it was copied from.
func normQuote(s string) string {
	r := strings.NewReplacer("“", `"`, "”", `"`, "‘", "'", "’", "'")
	return strings.Join(strings.Fields(strings.ToLower(r.Replace(s))), " ")
}

// quotes reports whether q is an exact (normalised) quote of one of the cited evidence items.
func quotes(in *Input, q string, cites []int) bool {
	n := normQuote(strings.Trim(q, `"'“”‘’ `))
	if n == "" {
		return false
	}
	for _, i := range cites {
		if strings.Contains(normQuote(in.Evidence[i].Text), n) {
			return true
		}
	}
	return false
}

func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		return v, reject("the output does not match the task's schema: %v", err)
	}
	return v, nil
}

func encode(v any, dropped int, notes []string) (Checked, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return Checked{}, err
	}
	return Checked{Output: b, Dropped: dropped, Notes: notes}, nil
}

// citedSentences keeps the sentences whose citations resolve and that keep their sources' hedges.
func citedSentences(in *Input, ss []CitedSentence, max int) (kept []CitedSentence, dropped int, notes []string) {
	for _, s := range ss {
		s.Text = clean(s.Text)
		cites, bad := resolve(in, s.Sources)
		switch {
		case s.Text == "":
			dropped++
		case len(cites) == 0:
			dropped++
			notes = append(notes, "A sentence that cited nothing in the repository was left out.")
		case upgradesCertainty(in, s.Text, cites):
			dropped++
			notes = append(notes, "A sentence that stated as fact what its source only suggests was left out.")
		case len(kept) >= max:
			dropped++
		default:
			if bad > 0 {
				notes = append(notes, "A citation that pointed at nothing was removed.")
				dropped += bad
			}
			s.Sources = cites
			kept = append(kept, s)
		}
	}
	return kept, dropped, notes
}

func validateSummary(in *Input, raw json.RawMessage) (Checked, error) {
	out, err := decode[DocSummary](raw)
	if err != nil {
		return Checked{}, err
	}
	out.OneLiner, out.Abstract = clean(out.OneLiner), clean(out.Abstract)
	if out.OneLiner == "" {
		return Checked{}, reject("the summary is empty")
	}
	if n := len(strings.Fields(out.OneLiner)); n > 40 {
		return Checked{}, reject("the one-line summary has %d words", n)
	}
	var bad int
	out.KeySentences, bad = resolve(in, out.KeySentences)
	if len(out.KeySentences) == 0 {
		return Checked{}, reject("the summary cites no sentence of the document")
	}
	if len(out.KeySentences) > 5 {
		out.KeySentences = out.KeySentences[:5]
	}
	if upgradesCertainty(in, out.OneLiner, out.KeySentences) {
		return Checked{}, reject("the summary states as fact what the document only suggests")
	}
	var notes []string
	if bad > 0 {
		notes = append(notes, "A citation that pointed at nothing was removed.")
	}
	return encode(out, bad, notes)
}

var changeKinds = []ChangeKind{ChangeAdded, ChangeRemoved, ChangeChangedMeaning, ChangeClarified, ChangeReorganized, ChangeCosmetic}

func validateChange(in *Input, raw json.RawMessage) (Checked, error) {
	out, err := decode[ChangeExplanation](raw)
	if err != nil {
		return Checked{}, err
	}
	var kept []ConceptChange
	dropped, notes := 0, []string(nil)
	for _, c := range out.Changes {
		var badOld, badNew int
		c.Concept, c.Before, c.After = clean(c.Concept), clean(c.Before), clean(c.After)
		c.OldSentences, badOld = resolve(in, c.OldSentences, "old")
		c.NewSentences, badNew = resolve(in, c.NewSentences, "new")
		switch {
		case !slices.Contains(changeKinds, c.Kind) || c.Concept == "":
			dropped++
		case len(c.OldSentences)+len(c.NewSentences) == 0:
			dropped++
			notes = append(notes, "A change that cited neither version was left out.")
		case c.Kind == ChangeAdded && len(c.NewSentences) == 0, c.Kind == ChangeRemoved && len(c.OldSentences) == 0:
			dropped++
			notes = append(notes, "A change that did not cite the version it describes was left out.")
		case upgradesCertainty(in, c.After, c.NewSentences):
			dropped++
			notes = append(notes, "A change that stated as fact what the document only suggests was left out.")
		case len(kept) >= 6:
			dropped++
		default:
			dropped += badOld + badNew
			kept = append(kept, c)
		}
	}
	if len(kept) == 0 && len(out.Changes) > 0 {
		return Checked{}, reject("no change in the explanation cites the document")
	}
	return encode(ChangeExplanation{Changes: kept}, dropped, notes)
}

func validateAnswer(in *Input, raw json.RawMessage) (Checked, error) {
	out, err := decode[CitedAnswer](raw)
	if err != nil {
		return Checked{}, err
	}
	kept, dropped, notes := citedSentences(in, out.Sentences, 8)
	if len(kept) == 0 && !out.Insufficient {
		return Checked{}, reject("no sentence of the answer cites the repository")
	}
	return encode(CitedAnswer{Sentences: kept, Insufficient: out.Insufficient || len(kept) == 0}, dropped, notes)
}

var duplicateVerdicts = []DuplicateVerdict{DuplicateSameContentKeepOne, DuplicateSameTopicDifferentConclusion, DuplicateComplementary, DuplicateNotDuplicates}

func validateDuplicate(in *Input, raw json.RawMessage) (Checked, error) {
	out, err := decode[DuplicateAdjudication](raw)
	if err != nil {
		return Checked{}, err
	}
	var p DuplicatePayload
	if len(in.Payload) > 0 {
		_ = json.Unmarshal(in.Payload, &p)
	}
	if !slices.Contains(duplicateVerdicts, out.Verdict) {
		return Checked{}, reject("unknown verdict %q", out.Verdict)
	}
	if out.LikelyPrimary < -1 || (p.Candidates > 0 && out.LikelyPrimary >= p.Candidates) {
		return Checked{}, reject("the primary candidate %d is not one of the %d candidates", out.LikelyPrimary, p.Candidates)
	}
	var bad int
	out.CitedEvidence, bad = resolve(in, out.CitedEvidence)
	if len(out.CitedEvidence) == 0 {
		return Checked{}, reject("the verdict cites no evidence")
	}
	if len(out.CitedEvidence) > 4 {
		out.CitedEvidence = out.CitedEvidence[:4]
	}
	out.Reasoning = clean(out.Reasoning)
	var divs []string
	for _, d := range out.Divergences {
		if d = clean(d); d != "" && len(divs) < 3 {
			divs = append(divs, d)
		}
	}
	out.Divergences = divs
	return encode(out, bad, nil)
}

var contradictionVerdicts = []ContradictionVerdict{ContradictionContradict, ContradictionCompatible, ContradictionScopeOrTime, ContradictionUnclear}

func validateContradiction(in *Input, raw json.RawMessage) (Checked, error) {
	out, err := decode[ContradictionCheck](raw)
	if err != nil {
		return Checked{}, err
	}
	if !slices.Contains(contradictionVerdicts, out.Verdict) {
		return Checked{}, reject("unknown verdict %q", out.Verdict)
	}
	var bad int
	out.CitedEvidence, bad = resolve(in, out.CitedEvidence)
	if len(out.CitedEvidence) == 0 {
		return Checked{}, reject("the verdict cites no evidence")
	}
	if len(out.CitedEvidence) > 2 {
		out.CitedEvidence = out.CitedEvidence[:2]
	}
	out.DecisiveQuote, out.DistinguishingFactor, out.Reasoning = clean(out.DecisiveQuote), clean(out.DistinguishingFactor), clean(out.Reasoning)
	if out.Verdict != ContradictionUnclear && !quotes(in, out.DecisiveQuote, out.CitedEvidence) {
		return Checked{}, reject("the deciding quote is not an exact quote of the cited evidence")
	}
	if out.Verdict == ContradictionScopeOrTime && out.DistinguishingFactor == "" {
		return Checked{}, reject("a different-scope verdict must say what distinguishes the two")
	}
	return encode(out, bad, nil)
}

func validateFixPrompt(in *Input, raw json.RawMessage) (Checked, error) {
	out, err := decode[FixPromptDraft](raw)
	if err != nil {
		return Checked{}, err
	}
	out.Title = clean(out.Title)
	kept, dropped, notes := citedSentences(in, out.Sentences, 12)
	acc, _, _ := citedSentences(in, []CitedSentence{out.AcceptanceCheck}, 1)
	switch {
	case len(kept) == 0:
		return Checked{}, reject("no sentence of the drafted prompt cites the finding or its evidence")
	case len(acc) == 0:
		return Checked{}, reject("the drafted prompt has no cited acceptance check")
	}
	out.Sentences, out.AcceptanceCheck = kept, acc[0]
	return encode(out, dropped, notes)
}
