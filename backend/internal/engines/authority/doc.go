// Package authority is the pure authority score of APP_DESIGN §10.7 (layer L2): per document, A = 50 plus the named
// terms, the intent/stance gate, the lifecycle and supersession cap, the ledger pins and a clamp to 0..100. Every
// term appears in the explanation, so a score is never a bare number.
//
// The package reads nothing: the adapter in indexer/derive (eng_authority.go) hands it plain values (the frontmatter
// status, the inbound link counts, the validity and freshness other engines wrote, the ledger's human overrides) and
// stores the score. Ranks, clusters, the Source of truth decision and the labels are the topics engine's (m4-27).
// Decisions: decisions/m4-25-engine-authority.md.
package authority
