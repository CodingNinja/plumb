package tripwires

import (
	"cmp"
	"context"
	"errors"
	"strings"
)

// Decision is a decision's own words, for the judge: the sentences a change might contradict.
type Decision struct {
	Key       string
	Title     string
	Sentences []string
}

// Contradiction is the judge's answer for one change: which sentence of the decision the change contradicts, and
// why, in plain words. A keyword in a document says nothing about this; only the change does.
type Contradiction struct {
	Sentence string
	Why      string
	// Waiting is set by Judged, in place of Sentence and Why, when the judge has no answer for the change yet (Wait):
	// the reason it waits. A waiting hit is never shown as a conflict; Candidates says plainly that it waits.
	Waiting string
}

// Wait is the error a Judge returns when it has no answer for a change yet: the question is queued for the model,
// or no model can answer now. Reason is a judged.Wait* word, or WaitQueued. Judged keeps the hit as waiting.
type Wait struct {
	Reason string
}

func (w *Wait) Error() string { return "tripwires: the judge has no answer yet (" + w.Reason + ")" }

// WaitQueued is the reason of a change whose question is queued and a model is ready to answer it.
const WaitQueued = "queued"

// Judge decides by meaning whether the change a hit points at contradicts the decision. It returns ok=false when
// the change does not (the hit is then dropped). change is the text that was added (the hit's line with its
// surroundings).
type Judge interface {
	Contradicts(ctx context.Context, d Decision, h Hit, change string) (c Contradiction, ok bool, err error)
}

// needsJudge reports whether a hit is decided by meaning: a keyword match is only a word, so it never creates a
// finding alone. Package, import and path hits are the change itself (a dependency or file that was added).
func needsJudge(h *Hit) bool { return h.Kind == KindKeyword }

// waiting reports whether the judge has not answered for the hit yet.
func waiting(h *Hit) bool { return h.Contradicts != nil && h.Contradicts.Waiting != "" }

// isChange reports whether the hit's text is something that changed after the decision (added, or not committed
// yet). Text that was already there, that cannot be dated, or that has no date to compare, is not a change.
func isChange(h *Hit) bool { return h.Since == SinceAfter || h.Since == SinceUncommitted }

// Judged keeps the hits that may become findings. A keyword hit is kept only when it is a change after the decision
// AND the judge says it contradicts one sentence of the decision; the sentence must really be one of the
// decision's (the evidence decides, not the judge's wording). Other hits pass through unchanged. With a nil judge
// every keyword hit is dropped: a match alone is never a finding. The kept keyword hits carry Contradicts. A judge
// that has no answer yet returns a *Wait: the hit is kept with Contradicts.Waiting, so it is shown as waiting to be
// checked instead of silently dropped.
func Judged(ctx context.Context, hits []Hit, decisions map[string]Decision, j Judge) ([]Hit, error) {
	out := hits[:0:0]
	for i := range hits {
		h := hits[i]
		if !needsJudge(&h) {
			out = append(out, h)
			continue
		}
		d, ok := decisions[h.DecisionKey]
		if j == nil || !ok || !isChange(&h) {
			continue
		}
		c, ok, err := j.Contradicts(ctx, d, h, h.Excerpt)
		if w := (*Wait)(nil); errors.As(err, &w) {
			h.Contradicts = &Contradiction{Waiting: cmp.Or(w.Reason, WaitQueued)}
			out = append(out, h)
			continue
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		sentence, found := matchSentence(d.Sentences, c.Sentence)
		if !found || strings.TrimSpace(c.Why) == "" {
			continue
		}
		h.Contradicts = &Contradiction{Sentence: sentence, Why: strings.TrimSpace(c.Why)}
		out = append(out, h)
	}
	return out, nil
}

// matchSentence returns the decision's own sentence that the judge quoted (compared without case or extra spaces).
func matchSentence(sentences []string, quoted string) (string, bool) {
	q := strings.ToLower(strings.Join(strings.Fields(quoted), " "))
	if q == "" {
		return "", false
	}
	for _, s := range sentences {
		if strings.ToLower(strings.Join(strings.Fields(s), " ")) == q {
			return s, true
		}
	}
	return "", false
}
