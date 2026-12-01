// Package subsystems is the pure subsystem engine of APP_DESIGN §10.10 (L1 raw derivation, L2 coverage and human
// overrides). Derive turns the source files, the manifest module roots and the documents' references into
// subsystems and their member documents, each with the derivation reasons that answer "Why is this a system?".
// Coverage grades a subsystem documented, thin or missing from its member documents (after freshness), and
// ApplyOverrides applies the human subsystem_overrides (rename, merge, split, not a system).
//
// The package reads nothing (no git, no store, no clock): the adapter in indexer/derive (eng_subsystems.go) passes
// plain values. Work is linear in files and references: a directory trie of counts, one map lookup per reference.
// Decisions: decisions/m5-16-subsystems.md.
package subsystems
