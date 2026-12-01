// Package dups is the pure duplicates engine (APP_DESIGN §10.5, layers L1 and L2): exact duplicates by
// normalized_sha256, near duplicates by MinHash LSH (32 bands of 4 rows over the stored signatures) followed by the
// exact Jaccard and containment of the 5-word shingle sets of each candidate pair, and duplicate sections by SimHash
// LSH (4 bands of 16 bits, Hamming distance at most 3; 4 to 6 is similar and shown only in the inspector).
//
// It never reads the store, git or the clock; the adapter in indexer/derive (eng_dups.go) builds the inputs and
// writes the DUPLICATES edges and the finding candidates. Output is sorted, so the same input always gives the same
// result. Decisions: decisions/m4-19-duplicates.md.
package dups
