// Package claimev links claims to evidence and derives their states (APP_DESIGN §10.9, rule claims.evidence@1).
//
// Link is the L1 half: the claim's checkable tokens against a symbol index, the snapshot's files, the literal hits
// the adapter found in the document's dependency files, tests and facts, giving evidence rows with a stance
// (supports, contradicts, mentions) and a tier. State is the L2 half: the evidence now, the ledger's newest human
// verification of the claim and its lockfile, giving unevidenced, supported, drifted, contradicted or verified.
//
// The package is pure (engine purity, §8.6): no clock, no git, no file and no store reads. The adapter
// (indexer/derive/eng_claimev.go) reads bytes through RepoSource and hands them in; FindLiteral is the one byte
// search, over bytes the adapter passes.
package claimev
