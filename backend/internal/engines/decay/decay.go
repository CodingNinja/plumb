package decay

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

// Commit is one first-parent commit: its time (Unix seconds) and the paths it changed.
type Commit struct {
	Time  int64
	Paths []string
}

// History is the indexed first-parent window, built once per run and shared by every document and scope. Scope
// commit lists are cached by the scope's key, so a subsystem used by many documents is merged once.
type History struct {
	times  []int64
	byPath map[string][]int // path -> ascending commit indexes
	paths  []string         // sorted distinct paths, for prefix lookups
	source []int            // commits that changed at least one non-document path
	cache  map[string][]int
}

// NewHistory indexes commits (oldest first). Paths in docPaths are documents: they are never source, so a
// commit that changed only documents is not a source change ("not doc-only").
func NewHistory(commits []Commit, docPaths map[string]bool) *History {
	h := &History{times: make([]int64, len(commits)), byPath: map[string][]int{}, cache: map[string][]int{}}
	for i := range commits {
		h.times[i] = commits[i].Time
		src := false
		seen := map[string]bool{}
		for _, p := range commits[i].Paths {
			if seen[p] {
				continue
			}
			seen[p] = true
			h.byPath[p] = append(h.byPath[p], i)
			if !docPaths[p] {
				src = true
			}
		}
		if src {
			h.source = append(h.source, i)
		}
	}
	h.paths = make([]string, 0, len(h.byPath))
	for p := range h.byPath {
		h.paths = append(h.paths, p)
	}
	slices.Sort(h.paths)
	return h
}

// Len returns the number of commits in the window.
func (h *History) Len() int { return len(h.times) }

// Scope names a set of source paths: exact paths and directory prefixes (a prefix "a/b" covers "a/b/..." and
// "a/b" itself).
type Scope struct {
	Kind     string
	ID       string
	Paths    []string
	Prefixes []string
}

// changes returns the ascending indexes of the commits that changed a source path of s, excluding docPaths.
func (h *History) changes(s Scope, docPaths map[string]bool) []int {
	key := s.Kind + "\x00" + s.ID
	if c, ok := h.cache[key]; ok {
		return c
	}
	var lists [][]int
	add := func(p string) {
		if !docPaths[p] {
			lists = append(lists, h.byPath[p])
		}
	}
	for _, p := range s.Paths {
		add(p)
	}
	for _, pre := range s.Prefixes {
		pre = strings.TrimSuffix(pre, "/")
		if pre == "" || pre == "." {
			for _, p := range h.paths {
				add(p)
			}
			continue
		}
		add(pre)
		dir := pre + "/"
		for i := sort.SearchStrings(h.paths, dir); i < len(h.paths) && strings.HasPrefix(h.paths[i], dir); i++ {
			add(h.paths[i])
		}
	}
	var out []int
	for _, l := range lists {
		out = append(out, l...)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	h.cache[key] = out
	return out
}

// Stat is the decay statistics of one document and scope.
type Stat struct {
	Kind, ID string
	// N is the number of source changes of the scope since the document first appeared in the window, counting the
	// changes its first change answers (the follow window before it).
	N int
	// K is how many of them were followed by a change of the document (same commit, next WindowCommits commits, or
	// within WindowSeconds).
	K int
	// M is the number of scope changes since the document last changed.
	M int
	// P is (K+1)/(N+4), or the intent prior when N < MinSamples and the intent has one.
	P float64
	// Lift is P over the document's own base rate over all source changes.
	Lift float64
	// Prior is true when P comes from the intent prior.
	Prior bool
}

// Reported reports whether the risk and the monitoring sentence are shown for s: n >= 5 and lift >= 1.5.
func (s Stat) Reported() bool { return s.N >= MinSamples && s.Lift >= MinLift }

// Risk returns 1-(1-p)^m, and whether it is reported.
func (s Stat) Risk() (float64, bool) {
	if !s.Reported() {
		return 0, false
	}
	return 1 - math.Pow(1-s.P, float64(s.M)), true
}

// docState is a document's change indexes within the window.
type docState struct {
	changes []int
	start   int // first index the document counts from
	last    int // index of its last change, -1 for none
}

func (h *History) doc(path string) docState {
	ch := h.byPath[path]
	d := docState{changes: ch, last: -1}
	if len(ch) > 0 {
		d.start = ch[0]
		d.last = ch[len(ch)-1]
		// The document's first change answers the source changes just before it (its follow window): they count,
		// so a doc written in response to a change starts with that change followed.
		for i := ch[0] - 1; i >= 0 && (ch[0]-i <= WindowCommits || h.times[ch[0]]-h.times[i] <= WindowSeconds); i-- {
			d.start = i
		}
	}
	return d
}

// followed reports whether a doc change follows the scope change at index i.
func (h *History) followed(d docState, i int) bool {
	j := sort.SearchInts(d.changes, i)
	if j == len(d.changes) {
		return false
	}
	c := d.changes[j]
	return c-i <= WindowCommits || h.times[c]-h.times[i] <= WindowSeconds
}

func (h *History) count(d docState, idx []int) (n, k, m int) {
	for _, i := range idx {
		if i < d.start {
			continue
		}
		n++
		if h.followed(d, i) {
			k++
		}
		if i > d.last {
			m++
		}
	}
	return n, k, m
}

// BaseRate returns the document's own p over every source change: the p_D that lift is measured against.
func (h *History) BaseRate(docPath string) float64 {
	d := h.doc(docPath)
	n, k, _ := h.count(d, h.source)
	return float64(k+PriorAlpha) / float64(n+PriorAlpha+PriorBeta)
}

// Stats computes the statistics of the document at docPath (intent intent) for each scope. Output follows the
// order of scopes. docPaths is the set of document paths of the snapshot.
func (h *History) Stats(docPath, intent string, scopes []Scope, docPaths map[string]bool) []Stat {
	d := h.doc(docPath)
	pD := h.BaseRate(docPath)
	out := make([]Stat, 0, len(scopes))
	for _, s := range scopes {
		n, k, m := h.count(d, h.changes(s, docPaths))
		st := Stat{Kind: s.Kind, ID: s.ID, N: n, K: k, M: m, P: float64(k+PriorAlpha) / float64(n+PriorAlpha+PriorBeta)}
		if prior, ok := IntentPrior(intent); ok && n < MinSamples {
			st.P, st.Prior = prior, true
		}
		if pD > 0 {
			st.Lift = st.P / pD
		}
		out = append(out, st)
	}
	return out
}

// Sensitivity is the document's decay sensitivity: the highest p over its scopes, or the intent prior when it has
// no scope with changes. ok is false when neither exists.
func Sensitivity(stats []Stat, intent string) (float64, bool) {
	best, ok := 0.0, false
	for _, s := range stats {
		if s.N > 0 && (!ok || s.P > best) {
			best, ok = s.P, true
		}
	}
	if ok {
		return best, true
	}
	return IntentPrior(intent)
}

// MaxRisk is the highest reported risk over the document's scopes, and the scope it comes from.
func MaxRisk(stats []Stat) (risk float64, from Stat, ok bool) {
	for _, s := range stats {
		r, rep := s.Risk()
		if rep && (!ok || r > risk || (r == risk && s.ID < from.ID)) {
			risk, from, ok = r, s, true
		}
	}
	return risk, from, ok
}

// Sentence is the deterministic monitoring sentence (basis inferred): "Updated after 8 of 10 past changes to
// Engine Trim; 3 changes since." It is empty when the statistics are not reported.
func Sentence(s Stat, scopeTitle string) string {
	if !s.Reported() {
		return ""
	}
	past := s.N - s.M // the changes up to the document's last change; the M since it are not answered yet
	return fmt.Sprintf("Updated after %d of %d past %s to %s; %d %s since.",
		s.K, past, plural(past, "change"), scopeTitle, s.M, plural(s.M, "change"))
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}
