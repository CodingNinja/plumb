package tripwires

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
)

// Sources of a watch (decisions/dw-01-watches.md).
const (
	// WatchSuggested is a watch Plumb derived from a rejected or deferred option; it is on until a person turns it off.
	WatchSuggested = "suggested"
	// WatchPerson is a watch a person added; it is on until a person turns it off.
	WatchPerson = "person"
)

// Limits of the watches of one decision.
const (
	// MaxSuggestedPerDecision bounds the suggested watches kept for one decision (scale: stored once per snapshot).
	MaxSuggestedPerDecision = 12
	// MaxPersonPerDecision bounds the watches a person may add to one decision.
	MaxPersonPerDecision = 8
	// MinPhraseLen is the shortest phrase a person may watch for.
	MinPhraseLen = 2
)

// ErrPhrase is returned for a phrase that cannot be watched.
var ErrPhrase = errors.New("tripwires: this phrase cannot be watched")

// WatchID is the stable id of the watch (repository, decision, kind, pattern): the same phrase on the same decision
// always has the same id, so a person switching a suggested watch off and a person adding that phrase meet on one
// ledger row. The repository is part of it because the ledger keeps the rows of every repository under one key.
func WatchID(repoID, decisionKey, kind, pattern string) string {
	sum := sha256.Sum256([]byte(repoID + "\x1f" + decisionKey + "\x1f" + kind + "\x1f" + pattern))
	return "w_" + hex.EncodeToString(sum[:8])
}

// WatchText says in plain words what the watch does (the words a person sees beside its switch).
func WatchText(kind, pattern string) string {
	switch kind {
	case KindPackage:
		return "Plumb will tell you if " + pattern + " starts being used here"
	case KindImport:
		return "Plumb will tell you if something starts importing " + pattern
	case KindPathGlob:
		if IsDocWatch(kind, pattern) {
			return "Plumb will tell you if " + pattern + ", a document this decision rests on, changes"
		}
		return "Plumb will tell you if a file that matches " + pattern + " turns up"
	default:
		return "Plumb will tell you if “" + pattern + "” comes up in a document"
	}
}

// SuggestedWatch is one watch Plumb derived for a decision. Ordinal keeps the order Suggest gave.
type SuggestedWatch struct {
	ID, DecisionKey, Kind, Pattern, Text string
	Ordinal                              int
}

// Derive turns the suggestions of one decision into its suggested watches: one per distinct (kind, pattern), in the
// order given, at most MaxSuggestedPerDecision. Nothing here reads or writes the ledger.
func Derive(repoID, decisionKey string, opts []Option) []SuggestedWatch {
	var out []SuggestedWatch
	seen := map[string]bool{}
	for i := range opts {
		o := opts[i]
		o.DecisionKey = decisionKey
		for _, s := range Suggest(o) {
			id := WatchID(repoID, decisionKey, s.Kind, s.Pattern)
			if seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, SuggestedWatch{ID: id, DecisionKey: decisionKey, Kind: s.Kind, Pattern: s.Pattern,
				Text: WatchText(s.Kind, s.Pattern), Ordinal: len(out)})
			if len(out) == MaxSuggestedPerDecision {
				return out
			}
		}
	}
	return out
}

// FromPhrase turns the words a person typed into a watch kind and pattern: a glob when it has * or ? or ends in /,
// a package when it is a well-known package name, an import path when it looks like one, otherwise a keyword (a
// whole word or phrase, any case). Letters are lower-cased except in globs. A phrase shorter than MinPhraseLen or
// longer than MaxPatternLen yields ErrPhrase.
func FromPhrase(phrase string) (kind, pattern string, err error) {
	p := strings.Join(strings.Fields(phrase), " ")
	if len([]rune(p)) < MinPhraseLen || len(p) > MaxPatternLen {
		return "", "", ErrPhrase
	}
	switch low := strings.ToLower(p); {
	case !strings.ContainsRune(p, ' ') && (strings.ContainsAny(p, "*?") || strings.HasSuffix(p, "/")):
		if globRegexp(p) == nil {
			return "", "", ErrPhrase
		}
		return KindPathGlob, p, nil
	case lexicon[low]:
		return KindPackage, low, nil
	case importShape.MatchString(p) && !strings.HasSuffix(p, "/") && !looksLikeFile(p):
		return KindImport, p, nil
	default:
		return KindKeyword, low, nil
	}
}

// Override is one human decision_tripwires row: a person's switch for a watch.
type Override struct {
	ID, DecisionKey, Kind, Pattern string
	Enabled                        bool
	// At orders a decision's person watches (oldest first).
	At int64
}

// Watch is one effective watch of a decision.
type Watch struct {
	ID, DecisionKey, Kind, Pattern, Text string
	// Source is WatchSuggested or WatchPerson.
	Source string
	On     bool
}

// Effective is the watches of one decision: its suggested watches, each on unless a person switched it off, then the
// watches a person added (ledger rows no suggestion has the id of), each on as the person left it. Suggested ones
// come first in their derived order; a person's follow by time, then id.
func Effective(suggested []SuggestedWatch, overrides []Override) []Watch {
	byID := make(map[string]*Override, len(overrides))
	for i := range overrides {
		byID[overrides[i].ID] = &overrides[i]
	}
	out := make([]Watch, 0, len(suggested)+len(overrides))
	isSuggested := make(map[string]bool, len(suggested))
	for i := range suggested {
		s := &suggested[i]
		isSuggested[s.ID] = true
		on := true
		if o := byID[s.ID]; o != nil {
			on = o.Enabled
		}
		out = append(out, Watch{ID: s.ID, DecisionKey: s.DecisionKey, Kind: s.Kind, Pattern: s.Pattern, Text: s.Text, Source: WatchSuggested, On: on})
	}
	var persons []Override
	for _, o := range overrides {
		if !isSuggested[o.ID] {
			persons = append(persons, o)
		}
	}
	slices.SortFunc(persons, func(a, b Override) int { return cmp.Or(cmp.Compare(a.At, b.At), cmp.Compare(a.ID, b.ID)) })
	for _, o := range persons {
		out = append(out, Watch{ID: o.ID, DecisionKey: o.DecisionKey, Kind: o.Kind, Pattern: o.Pattern,
			Text: WatchText(o.Kind, o.Pattern), Source: WatchPerson, On: o.Enabled})
	}
	return out
}
