// Package sysgraph is the pure engine behind systems.graph and the decision count of systems.list: it turns the
// systems, their member documents and the references already indexed (the links@1 edges from documents) into the
// connections between systems, each with a plain label, a count, a strength and a few concrete references as
// evidence, and counts the decisions of each system.
//
// The package reads nothing (no store, no git, no clock): the adapter in indexer/derive (eng_sysgraph.go) passes
// plain values. Work is linear in references: one map lookup per reference and a walk up the path's directories.
// Rules and limits: decisions/sys-map-backend.md.
package sysgraph
