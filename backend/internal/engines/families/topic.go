package families

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"
)

// intentFamilies maps an intent to its family: two documents can be the same topic only within one family. The
// exempt intents (generated_reference, lfs_pointer) have none, and "other" is a family of its own.
var intentFamilies = map[string]string{
	"architecture": "design", "design_proposal": "design", "specification": "design", "decision": "design",
	"research": "design", "investigation": "design",
	"readme": "guide", "guide_setup": "guide", "api_reference": "guide", "test_docs": "guide",
	"plan": "planning", "todo": "planning",
	"session_notes": "log", "meeting_notes": "log", "changelog": "log",
	"agent_instructions": "instructions", "policy": "policy", "other": "other",
}

// IntentFamily is the family of an intent, "" for an intent that takes no part in topics.
func IntentFamily(intent string) string { return intentFamilies[intent] }

// TopicPair is two documents that are the same topic. A sorts before B by path.
type TopicPair struct {
	A, B          *Doc
	RefJaccard    float64
	HeadingCosine float64
	SharedRefs    int
	IntentFamily  string
}

// TopicStats reports the work of one pairing.
type TopicStats struct {
	// Candidates is the number of distinct pairs that share an outbound reference.
	Candidates int
	// SkippedBuckets is the number of reference targets over MaxBucket that were not paired.
	SkippedBuckets int
}

// SameTopic returns the pairs of docs whose outbound reference sets have a Jaccard of at least TopicRefJaccard,
// whose heading-term cosine is at least TopicHeadingCosine and whose intents are in one family, sorted by path.
// Candidates come from an inverted index of reference targets (a pair with no shared target has Jaccard 0), so the
// work is not quadratic in the documents. skip, when not nil, drops a pair (the adapter skips documents of one
// version family, which already are a cluster). A document with no references is never the same topic.
func SameTopic(docs []Doc, skip func(a, b *Doc) bool) ([]TopicPair, TopicStats) {
	var st TopicStats
	refs := make([]map[string]bool, len(docs))
	byRef := map[string][]int{}
	for i := range docs {
		d := &docs[i]
		if IntentFamily(d.Intent) == "" || len(d.Refs) == 0 {
			continue
		}
		set := make(map[string]bool, len(d.Refs))
		for _, r := range d.Refs {
			set[r] = true
		}
		refs[i] = set
		for _, r := range slices.Sorted(maps.Keys(set)) {
			byRef[r] = append(byRef[r], i)
		}
	}
	type pair struct{ a, b int }
	seen := map[pair]bool{}
	for _, r := range slices.Sorted(maps.Keys(byRef)) {
		members := byRef[r]
		if len(members) > MaxBucket {
			st.SkippedBuckets++
			continue
		}
		for x, i := range members {
			for _, j := range members[x+1:] {
				seen[pair{i, j}] = true
			}
		}
	}
	st.Candidates = len(seen)
	terms := map[int]map[string]float64{}
	var out []TopicPair
	for _, p := range slices.SortedFunc(maps.Keys(seen), func(x, y pair) int { return cmp.Or(cmp.Compare(x.a, y.a), cmp.Compare(x.b, y.b)) }) {
		a, b := &docs[p.a], &docs[p.b]
		fam := IntentFamily(a.Intent)
		if fam != IntentFamily(b.Intent) || (skip != nil && skip(a, b)) {
			continue
		}
		shared := 0
		for _, r := range slices.Sorted(maps.Keys(refs[p.a])) {
			if refs[p.b][r] {
				shared++
			}
		}
		j := float64(shared) / float64(len(refs[p.a])+len(refs[p.b])-shared)
		if j < TopicRefJaccard {
			continue
		}
		for _, i := range []int{p.a, p.b} {
			if terms[i] == nil {
				terms[i] = HeadingTerms(docs[i].Headings)
			}
		}
		c := Cosine(terms[p.a], terms[p.b])
		if c < TopicHeadingCosine {
			continue
		}
		if cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.ID, b.ID)) > 0 {
			a, b = b, a
		}
		out = append(out, TopicPair{A: a, B: b, RefJaccard: j, HeadingCosine: c, SharedRefs: shared, IntentFamily: fam})
	}
	slices.SortFunc(out, func(x, y TopicPair) int {
		return cmp.Or(cmp.Compare(x.A.Path, y.A.Path), cmp.Compare(x.B.Path, y.B.Path), cmp.Compare(x.A.ID, y.A.ID), cmp.Compare(x.B.ID, y.B.ID))
	})
	return out, st
}

// stopTerms are heading words that carry no topic.
var stopTerms = map[string]bool{"the": true, "and": true, "for": true, "with": true, "from": true, "this": true, "that": true, "how": true}

// HeadingTerms is the term-frequency vector of the words (letters and digits, lower-cased, at least
// MinHeadingTermLen characters, no stop words) of the headings.
func HeadingTerms(headings []string) map[string]float64 {
	tf := map[string]float64{}
	for _, h := range headings {
		for _, w := range strings.FieldsFunc(strings.ToLower(h), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			if len([]rune(w)) >= MinHeadingTermLen && !stopTerms[w] {
				tf[w]++
			}
		}
	}
	return tf
}

// Cosine is the cosine similarity of two term-frequency vectors; 0 when either is empty.
func Cosine(a, b map[string]float64) float64 {
	var dot, na, nb float64
	for _, t := range slices.Sorted(maps.Keys(a)) {
		dot += a[t] * b[t]
		na += a[t] * a[t]
	}
	for _, t := range slices.Sorted(maps.Keys(b)) {
		nb += b[t] * b[t]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}
