// Package derivetest is the test harness of the derive engine adapters (decisions/m4-05-harness.md): a temporary
// data directory opened through files.Open with one registered repository and its default snapshot, seeding helpers
// that write through the M3b writers, in-memory fakes of the M4 GraphStore, ScoreStore and FindingStore that keep
// the semantics written in the store doc comments, a LedgerSnapshot builder, a fixed L2 context, a capturing
// CandidateSink and a canned Extractor.
//
// Every adapter test builds a Harness with New, seeds what the engine reads, takes an Env from it, runs the engine
// and asserts on the fakes. If a fake and a store contract suite (m4-08..m4-11) disagree, the contract wins and the
// fake is fixed. This is test support: nothing here is used by production code.
package derivetest
