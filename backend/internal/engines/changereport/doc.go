// Package changereport is the pure change-report engine (APP_DESIGN §4.5.12, §10.13): section alignment of two
// versions of a document, rewrite ratio, entity deltas (claim value changes, links added and removed, decision and
// idea status changes, task completions) and a headline. Output is deterministic JSON.
//
// The package reads nothing: both versions arrive as plain values from internal/indexer/query (no clock, git, ledger
// or store). Line-level diffs are on demand only and never stored. No AI.
package changereport
