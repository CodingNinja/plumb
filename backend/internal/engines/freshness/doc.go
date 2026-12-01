// Package freshness is the pure freshness engine (APP_DESIGN §10.6, score rule freshness@4 and finding rule
// staleness.freshness@4, layer L2). Given one document's baseline, its dependencies with their drift since the
// baseline, its broken links, its changed or superseded linked documents and the frozen as_of, Score returns the
// freshness score, the band, the age and the explanation JSON (§10.6 shape), plus a staleness candidate when the
// band is stale.
//
// It never reads the store, git, the ledger or the clock: the adapter in indexer/derive (eng_freshness.go) builds
// the inputs, and every threshold is a named constant in rules.go. Time is plain Unix milliseconds, so the same
// input always gives the same bytes.
package freshness
