package dups

import (
	"cmp"
	"maps"
	"math/bits"
	"slices"
	"strings"
)

// Section is one section of a document that has a SimHash (a section of at least 40 words).
type Section struct {
	// Doc, DocPath and ContentOID name the document holding the section.
	Doc, DocPath, ContentOID string
	// Ordinal is sections.ordinal, Path the section path ("Setup > Install"), Heading its heading.
	Ordinal       int
	Path, Heading string
	// StartLine and EndLine are the 1-based lines of the section.
	StartLine, EndLine int
	// BodySHA256 is sections.body_sha256 and SimHash sections.simhash (0 means none).
	BodySHA256 string
	SimHash    uint64
}

// SectionClass is how close two sections are.
type SectionClass string

// The section classes: a Duplicate section is a relationship for the inspector ("This section also appears in X >
// Y"); a Similar one is shown there only.
const (
	SectionDuplicate SectionClass = "duplicate"
	SectionSimilar   SectionClass = "similar"
)

// SectionMatch is two sections of different documents whose SimHashes are within SectionSimilarMax bits. A is the
// section of the document that sorts first by path (then uid), as Pair.Original.
type SectionMatch struct {
	A, B    Section
	Hamming int
	Class   SectionClass
}

func hamming(a, b uint64) int { return bits.OnesCount64(a ^ b) }

func sectionBefore(a, b *Section) bool {
	return cmp.Or(strings.Compare(a.DocPath, b.DocPath), strings.Compare(a.Doc, b.Doc),
		cmp.Compare(a.Ordinal, b.Ordinal)) < 0
}

// Sections returns the section pairs of different documents that share an LSH band value (4 bands of 16 bits) and
// are within SectionSimilarMax bits. skip, when set, excludes a pair of documents (the exact duplicates, whose
// every section matches). Sections without a SimHash are ignored. The result is sorted by Hamming distance, then by
// the two sections.
func Sections(secs []Section, skip func(docA, docB string) bool) ([]SectionMatch, Stats) {
	var st Stats
	seen := map[[2]int]struct{}{}
	for band := range SimHashBands {
		buckets := map[uint16][]int{}
		for i := range secs {
			if secs[i].SimHash != 0 {
				v := uint16(secs[i].SimHash >> (SimHashBandBits * band)) //nolint:gosec // G115: the low 16 bits are the point.
				buckets[v] = append(buckets[v], i)
			}
		}
		for _, members := range buckets {
			if len(members) > MaxBucket {
				st.SkippedBuckets++
				continue
			}
			for x, i := range members {
				for _, j := range members[x+1:] {
					seen[[2]int{min(i, j), max(i, j)}] = struct{}{}
				}
			}
		}
	}
	var out []SectionMatch
	for _, pair := range slices.SortedFunc(maps.Keys(seen), func(x, y [2]int) int {
		return cmp.Or(cmp.Compare(x[0], y[0]), cmp.Compare(x[1], y[1]))
	}) {
		a, b := &secs[pair[0]], &secs[pair[1]]
		if a.Doc == b.Doc || (skip != nil && skip(a.Doc, b.Doc)) {
			continue
		}
		h := hamming(a.SimHash, b.SimHash)
		if h > SectionSimilarMax {
			continue
		}
		if sectionBefore(b, a) {
			a, b = b, a
		}
		class := SectionSimilar
		if h <= SectionDuplicateMax {
			class = SectionDuplicate
		}
		out = append(out, SectionMatch{A: *a, B: *b, Hamming: h, Class: class})
	}
	st.Candidates = len(seen)
	slices.SortFunc(out, func(x, y SectionMatch) int {
		return cmp.Or(cmp.Compare(x.Hamming, y.Hamming), compareSection(&x.A, &y.A), compareSection(&x.B, &y.B))
	})
	return out, st
}

func compareSection(a, b *Section) int {
	return cmp.Or(strings.Compare(a.DocPath, b.DocPath), strings.Compare(a.Doc, b.Doc), cmp.Compare(a.Ordinal, b.Ordinal))
}

// SharedSections returns the section paths of a that have a section with the same body in b (equal body_sha256),
// sorted and without repeats. Sections with no body hash never match.
func SharedSections(a, b []Section) []string {
	bodies := map[string]struct{}{}
	for i := range b {
		if b[i].BodySHA256 != "" {
			bodies[b[i].BodySHA256] = struct{}{}
		}
	}
	var out []string
	for i := range a {
		if _, ok := bodies[a[i].BodySHA256]; ok && a[i].BodySHA256 != "" {
			out = append(out, a[i].Path)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
