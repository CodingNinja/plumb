package changereport

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
)

// Claim is a claim as the report needs it: Key is the claim_key, Sig its value_signature.
type Claim struct {
	Key  string `json:"key"`
	Sig  string `json:"sig"`
	Text string `json:"text"`
}

// Status is a decision or idea with its status.
type Status struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// Version is one side of the comparison.
type Version struct {
	Sections []Section
	Claims   []Claim
	// Links are the identities of the links and mentions ("kind|target#anchor"), duplicates allowed.
	Links     []string
	Decisions []Status
	Ideas     []Status
}

// ClaimChange is a claim whose key is in both versions with a new value signature.
type ClaimChange struct {
	Key string `json:"key"`
	Old string `json:"old"`
	New string `json:"new"`
}

// StatusChange is a decision or idea whose status changed.
type StatusChange struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// Counts are the full numbers behind the (bounded) lists.
type Counts struct {
	SectionsAdded, SectionsRemoved, SectionsModified, SectionsMoved, SectionsUnchanged int
	ClaimsChanged, ClaimsAdded, ClaimsRemoved                                          int
	LinksAdded, LinksRemoved                                                           int
	DecisionChanges, IdeaChanges, TasksCompleted                                       int
}

// Report is the deterministic change report of one (old, new) pair.
type Report struct {
	RuleVersion int    `json:"rule_version"`
	Headline    string `json:"headline"`
	// RewriteRatio is the changed share of the words, in [0, 1].
	RewriteRatio float64        `json:"rewrite_ratio"`
	Alignment    Alignment      `json:"alignment"`
	Counts       Counts         `json:"counts"`
	ClaimChanges []ClaimChange  `json:"claim_changes"`
	LinksAdded   []string       `json:"links_added"`
	LinksRemoved []string       `json:"links_removed"`
	Decisions    []StatusChange `json:"decision_changes"`
	Ideas        []StatusChange `json:"idea_changes"`
}

// Build computes the report of old to new. It is pure and deterministic.
func Build(oldV, newV *Version) Report {
	al := Align(oldV.Sections, newV.Sections)
	r := Report{RuleVersion: RuleVersion, Alignment: al}
	oldS, newS := byOrdinal(oldV.Sections), byOrdinal(newV.Sections)

	var changed, total int
	for i := range oldV.Sections {
		total += oldV.Sections[i].WordCount
	}
	for i := range newV.Sections {
		total += newV.Sections[i].WordCount
	}
	c := &r.Counts
	for _, p := range al.Pairs {
		switch p.Change {
		case Added:
			c.SectionsAdded++
			changed += newS[p.New].WordCount
		case Removed:
			c.SectionsRemoved++
			changed += oldS[p.Old].WordCount
		case Unchanged:
			c.SectionsUnchanged++
		case Modified, Moved, Renamed:
			if p.Change == Modified {
				c.SectionsModified++
			} else {
				c.SectionsMoved++
			}
			if p.Change == Modified || p.BodyChanged {
				changed += oldS[p.Old].WordCount + newS[p.New].WordCount
			}
		}
		if p.Old >= 0 && p.New >= 0 {
			c.TasksCompleted += max(0, newS[p.New].TasksChecked-oldS[p.Old].TasksChecked)
		}
	}
	if total > 0 {
		r.RewriteRatio = min(1, float64(changed)/float64(total))
	}

	r.ClaimChanges = claimDeltas(oldV.Claims, newV.Claims, c)
	r.LinksAdded, r.LinksRemoved = diffMulti(oldV.Links, newV.Links)
	c.LinksAdded, c.LinksRemoved = len(r.LinksAdded), len(r.LinksRemoved)
	r.LinksAdded, r.LinksRemoved = bound(r.LinksAdded), bound(r.LinksRemoved)
	var dc, ic int
	r.Decisions, dc = statusDeltas(oldV.Decisions, newV.Decisions)
	r.Ideas, ic = statusDeltas(oldV.Ideas, newV.Ideas)
	c.DecisionChanges, c.IdeaChanges = dc, ic
	r.Headline = headline(&r)
	return r
}

// JSON returns the report as deterministic JSON.
func (r *Report) JSON() ([]byte, error) { return json.Marshal(r, json.Deterministic(true)) }

func byOrdinal(ss []Section) map[int]*Section {
	m := make(map[int]*Section, len(ss))
	for i := range ss {
		m[ss[i].Ordinal] = &ss[i]
	}
	return m
}

func bound[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	if len(s) > MaxListed {
		return s[:MaxListed]
	}
	return s
}

func claimDeltas(a, b []Claim, c *Counts) []ClaimChange {
	first := func(cs []Claim) map[string]Claim {
		m := make(map[string]Claim, len(cs))
		for _, x := range cs {
			if _, ok := m[x.Key]; !ok {
				m[x.Key] = x
			}
		}
		return m
	}
	ma, mb := first(a), first(b)
	out := []ClaimChange{}
	for k, y := range mb {
		x, ok := ma[k]
		switch {
		case !ok:
			c.ClaimsAdded++
		case x.Sig != y.Sig:
			c.ClaimsChanged++
			out = append(out, ClaimChange{Key: k, Old: x.Text, New: y.Text})
		}
	}
	for k := range ma {
		if _, ok := mb[k]; !ok {
			c.ClaimsRemoved++
		}
	}
	slices.SortFunc(out, func(x, y ClaimChange) int { return cmp.Compare(x.Key, y.Key) })
	return bound(out)
}

// diffMulti returns the sorted distinct entries only in b (added) and only in a (removed).
func diffMulti(a, b []string) (added, removed []string) {
	sa, sb := set(a), set(b)
	for k := range sb {
		if !sa[k] {
			added = append(added, k)
		}
	}
	for k := range sa {
		if !sb[k] {
			removed = append(removed, k)
		}
	}
	slices.Sort(added)
	slices.Sort(removed)
	return added, removed
}

func set(s []string) map[string]bool {
	m := make(map[string]bool, len(s))
	for _, x := range s {
		m[x] = true
	}
	return m
}

func statusDeltas(a, b []Status) ([]StatusChange, int) {
	ma := make(map[string]Status, len(a))
	for _, x := range a {
		if _, ok := ma[x.Key]; !ok {
			ma[x.Key] = x
		}
	}
	out := []StatusChange{}
	seen := map[string]bool{}
	for _, y := range b {
		if seen[y.Key] {
			continue
		}
		seen[y.Key] = true
		if x, ok := ma[y.Key]; ok && x.Status != y.Status {
			out = append(out, StatusChange{Key: y.Key, Title: y.Title, From: x.Status, To: y.Status})
		}
	}
	slices.SortFunc(out, func(x, y StatusChange) int { return cmp.Compare(x.Key, y.Key) })
	return bound(out), len(out)
}

func headline(r *Report) string {
	c := r.Counts
	var parts []string
	add := func(n int, one, many string) {
		switch {
		case n == 1:
			parts = append(parts, "1 "+one)
		case n > 1:
			parts = append(parts, fmt.Sprintf("%d %s", n, many))
		}
	}
	add(c.ClaimsChanged, "fact changed", "facts changed")
	add(c.SectionsAdded, "section added", "sections added")
	add(c.SectionsRemoved, "section removed", "sections removed")
	add(c.TasksCompleted, "task completed", "tasks completed")
	add(c.LinksAdded, "reference added", "references added")
	add(c.LinksRemoved, "reference removed", "references removed")
	add(c.DecisionChanges, "decision status changed", "decision statuses changed")
	add(c.IdeaChanges, "idea status changed", "idea statuses changed")
	if len(parts) == 0 && r.RewriteRatio == 0 {
		return "No substantive change."
	}
	if r.RewriteRatio > 0 {
		parts = append(parts, fmt.Sprintf("%d%% rewritten", int(r.RewriteRatio*100+0.5)))
	}
	return strings.Join(parts, ", ")
}
