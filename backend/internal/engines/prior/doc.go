// Package prior is the pure ranking of the prior-rejection check (APP_DESIGN §10.10, AM1 S2): in-memory BM25 over a
// small corpus of rejected, deferred, superseded or reverted decisions, the rejected or deferred options of other
// decisions, and ideas, normalised to 0..1 (or the title overlap, when higher), with the top MaxMatches at or above
// Threshold (or with a tripwire hit) returned.
//
// The package reads nothing: the corpus and the tripwire hits arrive as values from internal/indexer/query, which
// reads the decision store. Tokenisation and scoring are deterministic (lowercase, camel and snake identifier split,
// light suffix stripping, ties by key). There is no semantic part in M5: Ranked.Semantic is always zero.
package prior
