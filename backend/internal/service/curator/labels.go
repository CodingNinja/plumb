package curator

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"plumb.app/backend/internal/core/attribution"
)

// Answer is what the person did with one suggestion.
type Answer string

const (
	// Accepted: the person took the AI's answer.
	Accepted Answer = "accept"
	// NotThis: the person said the AI's answer is wrong and kept things as they were.
	NotThis Answer = "not_this"
	// Edited: the person chose a different answer of their own.
	Edited Answer = "edit"
)

// Label is one decision, kept: what Plumb guessed, what the AI answered and what the person said.
type Label struct {
	Kind      attribution.Kind `json:"kind"`
	SubjectID string           `json:"subject_id"`
	// Heuristic is Plumb's own guess (nil when it was not sure); AI is the AI's answer (nil for "not sure" or "none").
	Heuristic *attribution.Ref `json:"heuristic,omitempty"`
	AI        *attribution.Ref `json:"ai,omitempty"`
	// Chosen is the person's own answer, set only on Edited.
	Chosen *attribution.Ref `json:"chosen,omitempty"`
	Answer Answer           `json:"answer"`
	// Bulk is true when the label came from Fix Everything rather than a single click.
	Bulk bool      `json:"bulk,omitempty"`
	At   time.Time `json:"at"`
}

// LabelFromSuggestion builds the label for a person's answer to a suggestion.
func LabelFromSuggestion(s Suggestion, a Answer, chosen *attribution.Ref, bulk bool, at time.Time) (Label, error) {
	switch a {
	case Accepted, NotThis:
	case Edited:
		if chosen == nil {
			return Label{}, errors.New("curator: an edit needs the person's answer")
		}
	default:
		return Label{}, fmt.Errorf("curator: unknown answer %q", a)
	}
	return Label{Kind: s.Kind, SubjectID: s.Subject.ID, Heuristic: s.Guess, AI: s.Target, Chosen: chosen, Answer: a, Bulk: bulk, At: at.UTC()}, nil
}

// LabelStore keeps labels as one JSON line each under Dir, never rewritten, so history is only ever added to.
type LabelStore struct{ Dir string }

func (s LabelStore) path(repoID string) (string, error) {
	if s.Dir == "" {
		return "", ErrNoDir
	}
	sum := sha256.Sum256([]byte(repoID))
	return filepath.Join(s.Dir, "curator-labels-"+hex.EncodeToString(sum[:8])+".jsonl"), nil
}

// Add appends labels for a repository.
func (s LabelStore) Add(_ context.Context, repoID string, labels ...Label) error {
	p, err := s.path(repoID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	var buf []byte
	for _, l := range labels {
		b, err := json.Marshal(l)
		if err != nil {
			_ = f.Close()
			return err
		}
		buf = append(append(buf, b...), '\n')
	}
	if _, err := f.Write(buf); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Load returns every label kept for a repository, oldest first.
func (s LabelStore) Load(_ context.Context, repoID string) ([]Label, error) {
	p, err := s.path(repoID)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Label
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<16), 1<<22)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var l Label
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return nil, fmt.Errorf("curator: a kept label is unreadable: %w", err)
		}
		out = append(out, l)
	}
	return out, sc.Err()
}

// Rate is how often one kind of guess was right.
type Rate struct {
	Kind attribution.Kind `json:"kind"`
	// Decisions is how many labels this kind has.
	Decisions int `json:"decisions"`
	// AIRight counts the AI's answers the person accepted; AIAnswered is every decision where the AI gave an answer.
	AIRight    int `json:"ai_right"`
	AIAnswered int `json:"ai_answered"`
	// PlumbRight counts the times Plumb's own guess turned out to be the final answer; PlumbChecked is every decision
	// where it had a guess and the person's answer shows whether it was right (an Accept or an Edit; a Not This only
	// says the AI was wrong, so it is not counted).
	PlumbRight   int `json:"plumb_right"`
	PlumbChecked int `json:"plumb_checked"`
}

// Rates returns the right-rates per kind, kinds in name order. The bar table in ac-02 reads these as data.
func Rates(labels []Label) []Rate {
	by := map[attribution.Kind]*Rate{}
	for _, l := range labels {
		r := by[l.Kind]
		if r == nil {
			r = &Rate{Kind: l.Kind}
			by[l.Kind] = r
		}
		r.Decisions++
		if l.AI != nil {
			r.AIAnswered++
			if l.Answer == Accepted {
				r.AIRight++
			}
		}
		if l.Heuristic == nil {
			continue
		}
		var final *attribution.Ref
		switch l.Answer {
		case Accepted:
			final = l.AI
		case Edited:
			final = l.Chosen
		default:
			continue
		}
		r.PlumbChecked++
		if final != nil && final.ID == l.Heuristic.ID {
			r.PlumbRight++
		}
	}
	out := make([]Rate, 0, len(by))
	for _, r := range by {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

// Sentence says a rate in plain words for the review screen ("Plumb's guesses were right 6 times in 10 here").
func (r Rate) Sentence() string {
	if r.PlumbChecked == 0 {
		return "Not enough answers yet to say how often Plumb's guesses were right."
	}
	return fmt.Sprintf("Plumb's guesses were right %d times in %d here.", r.PlumbRight, r.PlumbChecked)
}
