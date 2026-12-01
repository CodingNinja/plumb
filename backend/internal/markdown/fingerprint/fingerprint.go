// Package fingerprint computes the persisted content fingerprints of a
// document and of its sections: the exact-duplicate hash, the 128-value
// MinHash (and its 16-value ledger-anchor prefix), and the section SimHash.
//
// Every value here is persisted (contents, sections, ledger doc_anchors) and
// compared across versions of the app, so the parameters are frozen by golden
// vectors; see decisions/m3a-12-fingerprint-params.md before changing any.
//
// The package is pure: it takes plain strings and returns plain values, with
// no dependency on the parser.
package fingerprint

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math/bits"
	"strings"
	"unicode"
)

// Frozen parameters.
const (
	// MinHashSize is the number of MinHash permutations (spec: MinHash 128).
	MinHashSize = 128
	// AnchorSize is the length of the MinHash prefix stored in ledger anchors.
	AnchorSize = 16
	// MinHashShingle is the shingle width, in words, for the MinHash.
	MinHashShingle = 5
	// SimHashShingle is the shingle width, in words, for the section SimHash.
	SimHashShingle = 3
	// SimHashMinWords is the smallest section (in words) that gets a SimHash.
	SimHashMinWords = 40
	// MinHashKeySeed seeds the SplitMix64 stream that yields the mixer keys
	// (0x504C554D4248, "PLUMBH"). It matches the M1 fixture generator.
	MinHashKeySeed uint64 = 0x504C_554D_4248
)

const (
	splitMixGamma = 0x9E37_79B9_7F4A_7C15
	fnvOffset     = 0xCBF2_9CE4_8422_2325
	fnvPrime      = 0x0000_0100_0000_01B3
)

// MinHash is the 128-value signature. Each value is the HIGH 32 bits of the
// 64-bit minimum for that permutation (what the BLOB and anchors store).
type MinHash [MinHashSize]uint32

// splitMix64Mix is the SplitMix64 finaliser, a bijective 64-bit mixer.
func splitMix64Mix(v uint64) uint64 {
	v = (v ^ (v >> 30)) * 0xBF58_476D_1CE4_E5B9
	v = (v ^ (v >> 27)) * 0x94D0_49BB_1331_11EB
	return v ^ (v >> 31)
}

func fnv1a64(s string) uint64 {
	h := uint64(fnvOffset)
	for i := range len(s) {
		h ^= uint64(s[i])
		h *= fnvPrime
	}
	return h
}

// mixerKeys are the per-permutation keys, computed once.
var mixerKeys = func() [MinHashSize]uint64 {
	var keys [MinHashSize]uint64
	state := MinHashKeySeed
	for i := range keys {
		state += splitMixGamma
		keys[i] = splitMix64Mix(state)
	}
	return keys
}()

func isFrontmatterBlank(r rune) bool { return r == '\t' || unicode.Is(unicode.Zs, r) }

// StripFrontmatter removes a leading "---" block: the text must begin with
// "---\n" or "---\r\n", and the block ends at the first later line that is
// "---" after trimming tabs and Zs spaces (a "\r" is not trimmed, so a CRLF
// closing line does not match; callers pass line-ending-normalised text). An
// unclosed block is left in place.
func StripFrontmatter(text string) string {
	if !strings.HasPrefix(text, "---\n") && !strings.HasPrefix(text, "---\r\n") {
		return text
	}
	lines := strings.Split(text, "\n")
	for i := 1; i < len(lines); i++ {
		if strings.TrimFunc(lines[i], isFrontmatterBlank) == "---" {
			return strings.Join(lines[i+1:], "\n")
		}
	}
	return text
}

// CollapseWhitespace joins the whitespace-separated fields with one space.
func CollapseWhitespace(text string) string {
	return strings.Join(strings.FieldsFunc(text, unicode.IsSpace), " ")
}

// NormalizedText is the body minus a leading frontmatter block, whitespace
// runs collapsed to one space, trimmed.
func NormalizedText(text string) string {
	return CollapseWhitespace(StripFrontmatter(text))
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// NormalizedSHA256 is the lowercase hex SHA-256 of NormalizedText(text): the
// exact-duplicate key.
func NormalizedSHA256(text string) string { return sha256Hex(NormalizedText(text)) }

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r)
}

// Words lowercases text and splits it on every non-alphanumeric rune
// (alphanumeric = Unicode letters, marks and numbers). U+0130 lowercases to
// "i" plus a combining dot (the full mapping), as the reference does.
func Words(text string) []string {
	lower := strings.ToLower(text)
	if strings.ContainsRune(text, 'İ') {
		lower = strings.ToLower(strings.ReplaceAll(text, "İ", "i̇"))
	}
	return strings.FieldsFunc(lower, func(r rune) bool { return !isWordRune(r) })
}

// shingles returns the width-word windows of words, space-joined. Fewer than
// width words give one shingle (all the words); no words give none.
func shingles(words []string, width int) []string {
	switch {
	case len(words) == 0:
		return nil
	case len(words) < width:
		return []string{strings.Join(words, " ")}
	}
	out := make([]string, 0, len(words)-width+1)
	for i := 0; i+width <= len(words); i++ {
		out = append(out, strings.Join(words[i:i+width], " "))
	}
	return out
}

// Shingles are the 5-word MinHash shingles of text.
func Shingles(text string) []string { return shingles(Words(text), MinHashShingle) }

// ComputeMinHash is the MinHash of text (already normalised by the caller, or
// not: only word boundaries matter). Text with no words gives all 0xFFFFFFFF.
func ComputeMinHash(text string) MinHash {
	var sig [MinHashSize]uint64
	for i := range sig {
		sig[i] = ^uint64(0)
	}
	for _, sh := range Shingles(text) {
		base := fnv1a64(sh)
		for i := range sig {
			if m := splitMix64Mix(base ^ mixerKeys[i]); m < sig[i] {
				sig[i] = m
			}
		}
	}
	var out MinHash
	for i, v := range &sig {
		out[i] = uint32(v >> 32)
	}
	return out
}

// Anchor is the 16-value prefix stored in ledger doc_anchors.minhash_sig.
func (m *MinHash) Anchor() [AnchorSize]uint32 {
	var a [AnchorSize]uint32
	copy(a[:], m[:AnchorSize])
	return a
}

// Blob is the 128 x UInt32 BLOB for contents.minhash (little-endian).
func (m *MinHash) Blob() []byte { return packUint32s(m[:]) }

// AnchorBlob is the 16 x UInt32 BLOB for doc_anchors.minhash_sig.
func AnchorBlob(a [AnchorSize]uint32) []byte { return packUint32s(a[:]) }

func packUint32s(vs []uint32) []byte {
	b := make([]byte, 4*len(vs))
	for i, v := range vs {
		binary.LittleEndian.PutUint32(b[4*i:], v)
	}
	return b
}

// MinHashFromBlob is the inverse of Blob; ok is false for a wrong length.
func MinHashFromBlob(b []byte) (MinHash, bool) {
	var m MinHash
	if len(b) != 4*MinHashSize {
		return m, false
	}
	for i := range m {
		m[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return m, true
}

// Jaccard estimates the Jaccard similarity of the shingle sets behind a and
// b: the fraction of permutations whose minima agree.
func Jaccard(a, b *MinHash) float64 {
	same := 0
	for i := range a {
		if a[i] == b[i] {
			same++
		}
	}
	return float64(same) / MinHashSize
}

// Document is the document-level fingerprint.
type Document struct {
	NormalizedSHA256 string
	MinHash          MinHash
	Anchor           [AnchorSize]uint32
}

// ForDocument fingerprints a whole document's text (frontmatter included; it
// is stripped for both values).
func ForDocument(text string) Document {
	norm := NormalizedText(text)
	mh := ComputeMinHash(norm)
	return Document{NormalizedSHA256: sha256Hex(norm), MinHash: mh, Anchor: mh.Anchor()}
}

// Section is the fingerprint of one section body.
type Section struct {
	WordCount  int
	BodySHA256 string
	// SimHash is meaningful only when HasSimHash (WordCount >= SimHashMinWords).
	SimHash    uint64
	HasSimHash bool
}

// ForSection fingerprints a section's plain body text. BodySHA256 is the
// SHA-256 of the body with whitespace collapsed and trimmed (no frontmatter
// handling); WordCount counts Words.
func ForSection(body string) Section {
	words := Words(body)
	s := Section{WordCount: len(words), BodySHA256: sha256Hex(CollapseWhitespace(body))}
	if len(words) >= SimHashMinWords {
		s.SimHash, s.HasSimHash = simHash(words), true
	}
	return s
}

// simHash is the 64-bit SimHash of the TF-weighted 3-word shingles: each
// distinct shingle votes on every bit with weight equal to its count, using
// splitMix64Mix(fnv1a64(shingle)) as its 64-bit hash; a bit is set when its
// vote total is positive.
func simHash(words []string) uint64 {
	tf := map[string]int{}
	for _, sh := range shingles(words, SimHashShingle) {
		tf[sh]++
	}
	var votes [64]int
	for sh, w := range tf {
		h := splitMix64Mix(fnv1a64(sh))
		for b := range votes {
			if h>>uint(b)&1 == 1 {
				votes[b] += w
			} else {
				votes[b] -= w
			}
		}
	}
	var out uint64
	for b, v := range &votes {
		if v > 0 {
			out |= 1 << uint(b)
		}
	}
	return out
}

// Hamming is the number of differing bits between two SimHashes.
func Hamming(a, b uint64) int { return bits.OnesCount64(a ^ b) }
