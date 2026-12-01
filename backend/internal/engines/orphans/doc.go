// Package orphans is the pure orphan engine (APP_DESIGN §10.5, layer L2): from the document graph, the root set and
// the documents' intents it proposes the candidates of orphan.no_inbound@1 (low), orphan.unreachable@1 (info) and
// lifecycle.temporary_never_finalised@1 (info).
//
// It never reads the store, git or the clock: the adapter in indexer/derive (eng_orphans.go) passes the edges, the
// roots (refs.Roots), each document's last-change time and the injected as_of. Decisions:
// decisions/m4-22-engine-orphans.md.
package orphans
