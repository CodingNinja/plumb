package dups

import (
	"cmp"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// Doc is the fingerprint of one document of the snapshot.
type Doc struct {
	// ID is the document uid, Path its path in the snapshot, ContentOID its content.
	ID, Path, ContentOID string
	// NormalizedSHA256 is contents.normalized_sha256 (the exact-duplicate key).
	NormalizedSHA256 string
	// MinHash is the stored 128-value signature (nil when the content has none).
	MinHash []uint32
	// Words is contents.word_count; a document with no words is never a duplicate.
	Words int
}

// Pair is two documents that duplicate each other. Original is the one that sorts first by path (then uid), Copy the
// other: the order is fixed by the input, so the edge direction is stable. "Newer" is decided later by the L2
// engine, from commit times.
type Pair struct{ Copy, Original string }

// Stats reports the work of one pairing, so a test and a log line can show it stays sub-quadratic.
type Stats struct {
	// Candidates is the number of distinct candidate pairs the LSH produced.
	Candidates int
	// SkippedBuckets is the number of buckets over MaxBucket that were not paired.
	SkippedBuckets int
}

// Exempt reports whether a document takes no part in duplicate detection: generated reference pages and LFS
// pointers (§10.17).
func Exempt(intent string, generated, lfsPointer bool) bool {
	return generated || lfsPointer || intent == IntentGeneratedReference || intent == IntentLFSPointer
}

// before orders documents by path, then uid.
func before(a, b *Doc) bool {
	return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.ID, b.ID)) < 0
}

func pairOf(a, b *Doc) Pair {
	if before(a, b) {
		return Pair{Copy: b.ID, Original: a.ID}
	}
	return Pair{Copy: a.ID, Original: b.ID}
}

// ComparePair orders pairs by original, then copy.
func ComparePair(a, b Pair) int {
	return cmp.Or(strings.Compare(a.Original, b.Original), strings.Compare(a.Copy, b.Copy))
}

// Exact returns the exact duplicates: the documents that share a normalized_sha256 form a group, and every member
// other than the group's first (by path) is paired with that original. A group of n documents gives n-1 pairs, not
// n(n-1)/2, so a folder of identical templates stays linear. Documents with no words never match.
func Exact(docs []Doc) []Pair {
	groups := map[string][]*Doc{}
	for i := range docs {
		if d := &docs[i]; d.NormalizedSHA256 != "" && d.Words > 0 {
			groups[d.NormalizedSHA256] = append(groups[d.NormalizedSHA256], d)
		}
	}
	var out []Pair
	for _, g := range groups {
		if len(g) < 2 {
			continue
		}
		slices.SortFunc(g, func(a, b *Doc) int {
			return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.ID, b.ID))
		})
		for _, d := range g[1:] {
			out = append(out, Pair{Copy: d.ID, Original: g[0].ID})
		}
	}
	slices.SortFunc(out, ComparePair)
	return out
}

// bucket is band's LSH bucket of a signature: 64-bit FNV-1a over the band's 4 values as little-endian bytes, the
// layout of the stored minhash_bands table (store/records/index.MinHashBucket).
func bucket(sig []uint32, band int) uint64 {
	const offset, prime = 14695981039346656037, 1099511628211
	h := uint64(offset)
	for _, x := range sig[band*MinHashRows : (band+1)*MinHashRows] {
		for i := range 4 {
			h = (h ^ uint64(x>>(8*i)&0xff)) * prime
		}
	}
	return h
}

// usable reports whether d can be a near-duplicate candidate: it has a full signature built from at least one
// shingle (an empty text gives all 0xFFFFFFFF).
func usable(d *Doc) bool {
	if d.Words == 0 || len(d.MinHash) != MinHashBands*MinHashRows {
		return false
	}
	return slices.ContainsFunc(d.MinHash, func(v uint32) bool { return v != ^uint32(0) })
}

// NearCandidates returns the document pairs that share an LSH bucket in at least one band and are not exact
// duplicates of each other. The pairs are candidates only: Score decides.
func NearCandidates(docs []Doc) ([]Pair, Stats) {
	var st Stats
	seen := map[Pair]struct{}{}
	for band := range MinHashBands {
		buckets := map[uint64][]*Doc{}
		for i := range docs {
			if d := &docs[i]; usable(d) {
				k := bucket(d.MinHash, band)
				buckets[k] = append(buckets[k], d)
			}
		}
		for _, members := range buckets {
			if len(members) > MaxBucket {
				st.SkippedBuckets++
				continue
			}
			for i, a := range members {
				for _, b := range members[i+1:] {
					if a.ID == b.ID || a.NormalizedSHA256 == b.NormalizedSHA256 || a.ContentOID == b.ContentOID {
						continue
					}
					seen[pairOf(a, b)] = struct{}{}
				}
			}
		}
	}
	out := make([]Pair, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	slices.SortFunc(out, ComparePair)
	st.Candidates = len(out)
	return out, st
}

// Similarity is the exact overlap of two shingle sets.
type Similarity struct {
	// Shared, A and B are the sizes of the intersection and of the two sets.
	Shared, A, B int
	// Jaccard is |A and B| / |A or B|; AInB is |A and B| / |A| (how much of A is contained in B) and BInA the
	// reverse.
	Jaccard, AInB, BInA float64
}

// Contained is the larger of the two containments: how much of the smaller document the other one holds.
func (s Similarity) Contained() float64 { return max(s.AInB, s.BInA) }

// Score returns the exact Jaccard and containment of two shingle sets (duplicates inside a set count once).
func Score(a, b []string) Similarity {
	sa := make(map[string]struct{}, len(a))
	for _, s := range a {
		sa[s] = struct{}{}
	}
	sb := make(map[string]struct{}, len(b))
	for _, s := range b {
		sb[s] = struct{}{}
	}
	shared := 0
	for s := range sa {
		if _, ok := sb[s]; ok {
			shared++
		}
	}
	out := Similarity{Shared: shared, A: len(sa), B: len(sb)}
	if union := len(sa) + len(sb) - shared; union > 0 {
		out.Jaccard = float64(shared) / float64(union)
	}
	if len(sa) > 0 {
		out.AInB = float64(shared) / float64(len(sa))
	}
	if len(sb) > 0 {
		out.BInA = float64(shared) / float64(len(sb))
	}
	return out
}

// Class is how much two documents overlap.
type Class string

// The classes: Near is a near duplicate (a finding), Substantial an overlap worth an edge but not a finding.
const (
	ClassNone        Class = ""
	ClassSubstantial Class = "substantial"
	ClassNear        Class = "near"
)

// Classify applies the §10.5 thresholds: near when J >= JaccardNear, or when the smaller document is contained at
// least ContainmentMin in the other, the pair overlaps by at least JaccardContained and both sets have MinShingles
// (m4-32: a lower overlap is a shared section, a shorter set is boilerplate); substantial when J >= JaccardSubstantial.
func Classify(s Similarity) Class {
	switch {
	case s.Jaccard >= JaccardNear:
		return ClassNear
	case s.Contained() >= ContainmentMin && s.Jaccard >= JaccardContained && s.A >= MinShingles && s.B >= MinShingles:
		return ClassNear
	case s.Jaccard >= JaccardSubstantial:
		return ClassSubstantial
	default:
		return ClassNone
	}
}

// LooksAuthoritative is the §10.5 test for "high if both look authoritative": the authority label is
// source_of_truth or current and the authority score is at least AuthorityMin. An empty label (the store holds no
// label for the document yet) is judged by the score alone.
func LooksAuthoritative(label string, authority int) bool {
	if authority < AuthorityMin {
		return false
	}
	return label == "" || label == LabelSourceOfTruth || label == LabelCurrent
}

// ExactSeverity is the severity of an exact duplicate: medium, high when both documents look authoritative.
func ExactSeverity(bothAuthoritative bool) engine.Severity {
	if bothAuthoritative {
		return engine.High
	}
	return engine.Medium
}
