// Package docs is the indexer's documents pass (APP_DESIGN §10.2, §9.1.1, §9.2): it rebuilds the default branch's
// first-parent chain and the non-default snapshots from the index, runs the lineage, doc-identity and burst
// engines, and writes documents, paths, revisions, bursts, lineage edges and snapshot documents through the
// document store. It reads repositories only through the index (AM1 §12 S27): no SQL and no git here.
package docs
