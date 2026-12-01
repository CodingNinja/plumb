// Package suppress is the pure suppression matcher (APP_DESIGN §9.2, invariant #12, layer L2): it decides which
// finding a human suppression covers, by rule id or category, doc, path glob and intent, and drops expired ones
// against the injected as_of.
//
// It never reads the store, git or the clock. The adapter in indexer/derive (eng_suppress.go) passes the findings,
// the ledger's human suppressions (doc ids already collapsed through doc_aliases) and as_of. Decisions:
// decisions/m4-29-engine-suppress.md.
package suppress
