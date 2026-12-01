// Package validity is the pure validity engine (APP_DESIGN §10.6 "Validity", layer L2): from the human, judged
// verification that applies to a document, the comparison of each of its lockfile entries with the snapshot, and
// the direct dependencies that no longer resolve, Evaluate returns verified_current, drifted, evidence_broken or
// unknown, a one-line reason and the explanation JSON that lists every entry that did not match.
//
// suspected_inaccurate is an AI-only state (an audit or claim judgement with validated citations) and is never
// produced here. The claim part of evidence_broken ("a claim lost all its direct evidence") arrives with M5's claim
// states: Input.LostClaims is its documented input, left empty until then.
//
// It never reads the store, git, the ledger or the clock; the adapter in indexer/derive (eng_validity.go) chooses
// the verification, compares each entry and builds the Input. The decisions are in decisions/m4-24-validity.md.
package validity
