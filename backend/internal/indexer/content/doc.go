// Package content is the indexer's content pass (APP_DESIGN §8.6 S1-S5, §10.4; AM1 §12 S10, S14, S26, S27, S33).
// For every effective file of a snapshot whose (content oid, adapter version) is not yet extracted, it reads the
// bytes through repo.Source, selects an adapter, extracts, and writes the contents, sections, links, symbols and
// source parses through the content store, and the snapshot's facts. It also extracts historical blobs on demand
// (lineage pairs) and answers the lineage signals the documents pass asks for.
//
// The pass reads repositories only through repo.Source and the index, never opens an unavailable file (not checked
// out, dataless, offline volume, blob never fetched) and gives adapters bytes and metadata only: no store, clock or
// network (S33). Parse work runs on a bounded pool whose results are written in the order of the snapshot's files,
// so a run is deterministic whatever the scheduling.
package content
