// Package topics is the pure topic-cluster engine of APP_DESIGN §10.7 (layer L2): it unites the duplicate,
// version-family and same-topic links into clusters, ranks each cluster's documents by authority, decides the
// Source of truth and the Contested state, infers structural supersession candidates (a suggestion, never applied to
// lifecycle) and maps every document to its authority label.
//
// The package reads nothing: the adapter in indexer/derive (eng_topics.go) passes plain values (the authority scores,
// the links, lifecycle_final, the ledger pins) and stores the result. Input.Groups is the documented input for M5's
// subsystem_topic clusters (the member documents of one subsystem in the same intent family): M5 fills it, nothing
// else in this package changes. Decisions: decisions/m4-27-engine-topics.md.
package topics
