package tripwires

import (
	"context"
	"strings"
	"time"
)

// The states of Hit.Since: how a hit relates to its decision's date (decisions/dg-02-after-decision.md). A hit whose
// matching text was already there when the decision was made is not a hit at all, so it has no state.
const (
	// SinceAfter: the text was added after the decision; Hit.AddedAt is the commit's time (zero when the history
	// since the decision is too long to date it).
	SinceAfter = "after"
	// SinceUncommitted: the text is in changes that are not committed yet (so after the decision).
	SinceUncommitted = "uncommitted"
	// SinceUnchecked: the history needed is not read yet (still being indexed, a shallow clone, or the pass's
	// bounds were reached). The hit still counts.
	SinceUnchecked = "unchecked"
	// SinceUndated: the decision has no date, so the hit counts wherever the text is.
	SinceUndated = "undated"
)

// MaxChangesSince is how many changes of a path after a decision SinceDecision reads to date a line.
const MaxChangesSince = 4096

// Change is one commit's change to a path. Blob is empty for a deletion, OldBlob for an addition.
type Change struct {
	Commit        string
	At            time.Time
	Status        string // git's letter: A, M, D, R, C, T
	Blob, OldBlob string
}

// Remembered is the answer for one hit, kept across passes by the History.
type Remembered struct {
	Drop    bool
	Since   string
	AddedAt time.Time
	Line    int
	Excerpt string
}

// History is what SinceDecision reads; the derive engine implements it over the index and the repository source.
type History interface {
	// Decided returns when the decision was made; ok is false when that is not known.
	Decided(key string) (t time.Time, ok bool)
	// Covers reports whether the index holds every commit since t.
	Covers(t time.Time) bool
	// Changes returns the changes to path after t, oldest first (at most MaxChangesSince), and the newest change at
	// or before t (hasBefore false when none).
	Changes(ctx context.Context, path string, t time.Time) (after []Change, before Change, hasBefore bool, err error)
	// Text returns a blob's text; ok is false when it cannot be read now (not present, or the pass's bound).
	Text(ctx context.Context, blob, path string) (text string, ok bool, err error)
	// Recall and Remember keep answers across passes; key fixes everything the answer depends on.
	Recall(key string) (Remembered, bool)
	Remember(key string, r Remembered)
}

// SinceDecision keeps the hits whose matching text was added after their decision's date, with Since and AddedAt
// set, and drops those whose text was already there. A hit that cannot be checked is kept as SinceUnchecked (or
// SinceUndated), never dropped. texts are the Sources.Texts the hits came from (for a document hit, every line with
// the word is looked at, not only the first). At most maxChecked hits are checked against the history.
func SinceDecision(ctx context.Context, h History, hits []Hit, texts []Text, maxChecked int) ([]Hit, error) {
	bodies := map[string]string{}
	for i := range texts {
		if texts[i].Source == SourceDoc && texts[i].Path != "" {
			bodies[texts[i].Path] = texts[i].Body
		}
	}
	out := hits[:0:0]
	checked := 0
	for i := range hits {
		hit := hits[i]
		if hit.Source == SourceProposal || hit.Path == "" {
			out = append(out, hit)
			continue
		}
		docWatch := hit.Source == SourcePath && IsDocWatch(hit.Kind, hit.Pattern)
		d, ok := h.Decided(hit.DecisionKey)
		if !ok {
			if docWatch {
				continue // no date to compare with: a document that merely exists says nothing
			}
			hit.Since = SinceUndated
			out = append(out, hit)
			continue
		}
		if d.Equal(d.Truncate(24 * time.Hour)) { // a day without a time: the whole day is the decision's
			d = d.Add(24*time.Hour - time.Second)
		}
		if checked >= maxChecked || !h.Covers(d) {
			if docWatch {
				continue // not known yet whether it changed; it shows once the history is read
			}
			hit.Since = SinceUnchecked
			out = append(out, hit)
			continue
		}
		checked++
		keep, err := sinceOne(ctx, h, &hit, d, bodies)
		if err != nil {
			return nil, err
		}
		if keep {
			out = append(out, hit)
		}
	}
	return out, nil
}

// sinceOne checks one hit; false means its text was already there at d.
func sinceOne(ctx context.Context, h History, hit *Hit, d time.Time, bodies map[string]string) (bool, error) {
	after, before, hasBefore, err := h.Changes(ctx, hit.Path, d)
	if err != nil {
		return false, err
	}
	last := ""
	if len(after) > 0 {
		last = after[len(after)-1].Commit
	} else if hasBefore {
		last = before.Commit
	}
	body, isDoc := bodies[hit.Path]
	isDoc = isDoc && hit.Source == SourceDoc
	key := strings.Join([]string{hit.Path, hit.Source, hit.Kind, hit.Pattern, hit.Excerpt, hit.ContentOID,
		d.Format(time.RFC3339), last}, "\x00")
	if r, ok := h.Recall(key); ok {
		return applyRemembered(hit, r), nil
	}
	// The version at d: the old side of the first change after it, else the last change at or before it.
	base, absent := "", true
	if len(after) > 0 {
		if f := after[0]; f.Status != "A" && f.OldBlob != "" {
			base, absent = f.OldBlob, false
		}
	} else if hasBefore && before.Status != "D" && before.Blob != "" {
		base, absent = before.Blob, false
	}
	remember := func(r Remembered) bool {
		h.Remember(key, r)
		return applyRemembered(hit, r)
	}
	if hit.Source == SourcePath && IsDocWatch(hit.Kind, hit.Pattern) {
		// A document watch fires when the document's text changed after the decision (a commit that left it present).
		for i := len(after) - 1; i >= 0; i-- {
			if after[i].Blob != "" {
				return remember(Remembered{Since: SinceAfter, AddedAt: after[i].At, Line: hit.Line, Excerpt: hit.Excerpt}), nil
			}
		}
		return remember(Remembered{Drop: true}), nil
	}
	if hit.Source == SourcePath {
		if !absent {
			return remember(Remembered{Drop: true}), nil
		}
		for _, c := range after {
			if c.Blob != "" {
				return remember(Remembered{Since: SinceAfter, AddedAt: c.At, Line: hit.Line, Excerpt: hit.Excerpt}), nil
			}
		}
		return remember(Remembered{Since: SinceUncommitted, Line: hit.Line, Excerpt: hit.Excerpt}), nil
	}
	baseText := ""
	if !absent {
		t, ok, err := h.Text(ctx, base, hit.Path)
		if err != nil || !ok {
			hit.Since = SinceUnchecked
			return true, err
		}
		baseText = t
	}
	line, excerpt := hit.Line, hit.Excerpt
	var has func(text string) bool
	if isDoc {
		old := lineSet(baseText)
		pat := strings.ToLower(hit.Pattern)
		found := false
		for n, l := range strings.Split(body, "\n") {
			t := strings.TrimSpace(l)
			if usesWordUncited(t, pat, hit.cites) && !old[t] {
				line, excerpt, found = n+1, clip(t), true
				has = func(text string) bool { return lineSet(text)[t] }
				break
			}
		}
		if !found {
			return remember(Remembered{Drop: true}), nil
		}
	} else {
		needle := codeNeedle(hit)
		if needle == "" {
			hit.Since = SinceUnchecked
			return true, nil
		}
		has = func(text string) bool { return strings.Contains(strings.ToLower(text), needle) }
		if !absent && has(baseText) {
			return remember(Remembered{Drop: true}), nil
		}
	}
	r := Remembered{Since: SinceAfter, Line: line, Excerpt: excerpt}
	// The versions after d: the newest must have the text, else it is not committed yet.
	text := func(i int) (string, bool, error) {
		if after[i].Status == "D" || after[i].Blob == "" {
			return "", true, nil
		}
		return h.Text(ctx, after[i].Blob, hit.Path)
	}
	if len(after) == 0 {
		r.Since = SinceUncommitted
		return remember(r), nil
	}
	t, ok, err := text(len(after) - 1)
	if err != nil {
		return false, err
	}
	if !ok {
		hit.Line, hit.Excerpt, hit.Since = line, excerpt, SinceAfter // after, but not dated: not remembered
		return true, nil
	}
	if !has(t) {
		r.Since = SinceUncommitted
		return remember(r), nil
	}
	if len(after) >= MaxChangesSince { // too many changes since the decision to date it
		return remember(r), nil
	}
	lo, hi := 0, len(after)-1 // after[hi] has the text
	for lo < hi {
		mid := (lo + hi) / 2
		t, ok, err := text(mid)
		if err != nil {
			return false, err
		}
		if !ok {
			hit.Line, hit.Excerpt, hit.Since = line, excerpt, SinceAfter
			return true, nil
		}
		if has(t) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	r.AddedAt = after[hi].At
	return remember(r), nil
}

func applyRemembered(hit *Hit, r Remembered) bool {
	if r.Drop {
		return false
	}
	hit.Since, hit.AddedAt, hit.Line, hit.Excerpt = r.Since, r.AddedAt, r.Line, r.Excerpt
	return true
}

// codeNeedle is the lower-case text a code hit's line must contain to be the same line: an import line's text
// (without the imported path the engine appends), or a dependency's name.
func codeNeedle(hit *Hit) string {
	ex := hit.Excerpt
	switch hit.Source {
	case SourceDependency:
		if _, name, ok := strings.Cut(ex, ":"); ok {
			ex = name
		}
	case SourceImport:
		ex, _, _ = strings.Cut(ex, "  // \"")
	}
	return strings.ToLower(strings.TrimSpace(ex))
}

// lineSet is the set of a text's lines, trimmed.
func lineSet(text string) map[string]bool {
	out := map[string]bool{}
	for l := range strings.SplitSeq(text, "\n") {
		out[strings.TrimSpace(l)] = true
	}
	return out
}
